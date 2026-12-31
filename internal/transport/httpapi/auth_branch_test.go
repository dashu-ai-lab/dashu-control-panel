// 表驱动核对桌面 Bearer 入口与 /environment 例外在传输层的实际报文。
package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/authn"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

const branchToken = "trusted-access-token"

var branchNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

type branchVerifier struct {
	principal authn.Principal
	err       error
}

func (v branchVerifier) Verify(_ context.Context, token string) (authn.Principal, error) {
	if token != branchToken {
		return authn.Principal{}, r.ErrInvalidCredential
	}
	return v.principal, v.err
}

func branchPrincipal(expires time.Time, environment string) authn.Principal {
	return authn.Principal{
		EmployeeID: "employee-1", TenantID: "tenant-a", EnvironmentRef: environment,
		DeviceID: "device-1", Audience: "control-plane-api", ProjectID: "project-a",
		Grant: "owner", ExpiresAt: expires,
	}
}

func branchConfig(v authn.Verifier) authn.Config {
	return authn.Config{
		Audience: "control-plane-api", Environment: "test", WebContext: "admin",
		Origin: "https://admin.dashu-ai.yoodo.live", Verifier: v,
		Now: func() time.Time { return branchNow },
	}
}

func branchHandler(v authn.Verifier) http.Handler {
	mock := demo.NewPanel(false)
	return httpapi.NewWithEnvironment(mock, mock, mock, authn.NewDesktop(branchConfig(v)),
		httpapi.Environment{Ref: "test", Issuer: "https://identity.example.test",
			Audience: "control-plane-api", APIVersions: []string{"v2"}})
}

func branchCall(v authn.Verifier, target string, headers map[string][]string) *httptest.ResponseRecorder {
	q := httptest.NewRequest(http.MethodGet, target, nil)
	for name, values := range headers {
		for _, value := range values {
			q.Header.Add(name, value)
		}
	}
	w := httptest.NewRecorder()
	branchHandler(v).ServeHTTP(w, q)
	return w
}

func branchEnvelope(body []byte) (int, string, map[string]json.RawMessage) {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(body, &fields)
	var code int
	var message string
	_ = json.Unmarshal(fields["code"], &code)
	_ = json.Unmarshal(fields["message"], &message)
	return code, message, fields
}

func TestDesktopBranchWireResponses(t *testing.T) {
	valid := branchVerifier{principal: branchPrincipal(branchNow.Add(time.Hour), "test")}
	for _, tc := range []struct {
		name, target string
		verifier     authn.Verifier
		headers      map[string][]string
		wantStatus   int
		wantCode     int
		challenge    string
	}{
		{"登录前环境例外", "/api/v2/environment", valid, nil,
			http.StatusOK, specconst.CodeSuccess, ""},
		{"凭据缺失", "/api/v2/resources", valid, nil,
			http.StatusUnauthorized, specconst.CodeUnauthenticated, specconst.BearerChallenge},
		{"确认过期", "/api/v2/resources", branchVerifier{err: r.ErrExpiredCredential},
			map[string][]string{"Authorization": {"Bearer " + branchToken}},
			http.StatusUnauthorized, specconst.CodeExpiredCredential, `Bearer error="invalid_token"`},
		{"跨环境复用凭据", "/api/v2/resources",
			branchVerifier{principal: branchPrincipal(branchNow.Add(time.Hour), "production")},
			map[string][]string{"Authorization": {"Bearer " + branchToken}},
			http.StatusUnauthorized, specconst.CodeUnauthenticated, ""},
		{"页面上下文不得进入桌面分支", "/api/v2/resources", valid,
			map[string][]string{"Authorization": {"Bearer " + branchToken},
				authn.HeaderWebContext: {"admin"}},
			http.StatusUnauthorized, specconst.CodeUnauthenticated, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := branchCall(tc.verifier, tc.target, tc.headers)
			code, message, fields := branchEnvelope(w.Body.Bytes())
			if w.Code != tc.wantStatus || code != tc.wantCode ||
				len(fields) != specconst.EnvelopeFields || message == "" ||
				w.Header().Get(specconst.HeaderRequestID) == "" ||
				w.Header().Get(specconst.HeaderCacheControl) != specconst.CacheNoStore {
				t.Fatal("公共线规或登记码不符", w.Code, w.Body.String(), w.Header())
			}
			if tc.challenge != "" &&
				w.Header().Get(specconst.HeaderAuthenticate) != tc.challenge {
				t.Fatal("401 挑战头不符", w.Header().Get(specconst.HeaderAuthenticate))
			}
			if tc.wantCode != 0 && string(fields["data"]) != "null" {
				t.Fatal("失败响应 data 必须为 null", w.Body.String())
			}
		})
	}
}

func TestSelfReportedIdentityDoesNotConstructContext(t *testing.T) {
	valid := branchVerifier{principal: branchPrincipal(branchNow.Add(time.Hour), "test")}
	headers := map[string][]string{
		"Authorization":             {"Bearer " + branchToken},
		"user_id":                   {"attacker"},
		"X-Tenant-ID":               {"tenant-b"},
		"X-Role":                    {"owner"},
		"allowed_callers":           {"any"},
		specconst.HeaderCustomTrace: {"attacker-trace"},
	}
	w := branchCall(valid, "/api/v2/me", headers)
	code, _, fields := branchEnvelope(w.Body.Bytes())
	if w.Code != http.StatusOK || code != specconst.CodeSuccess {
		t.Fatal("可信凭据未受理", w.Code, w.Body.String())
	}
	data := string(fields["data"])
	if !strings.Contains(data, `"ID":"employee-1"`) ||
		!strings.Contains(data, `"Tenant":"tenant-a"`) ||
		strings.Contains(data, "attacker") || strings.Contains(data, "tenant-b") {
		t.Fatal("可信上下文被自报字段污染", data)
	}
}
