// 表驱动核对桌面 Bearer／Web Cookie 分支分离、可信上下文与拒绝路径均带登记码。
package authn_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/authn"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

var fixedNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

const (
	trustedToken  = "trusted-access-token"
	browserCookie = "browser-binding"
	currentCSRF   = "csrf-current"
)

type staticVerifier struct {
	principal authn.Principal
	err       error
	calls     int
}

func (v *staticVerifier) Verify(_ context.Context, token string) (authn.Principal, error) {
	v.calls++
	if token != trustedToken {
		return authn.Principal{}, r.ErrInvalidCredential
	}
	return v.principal, v.err
}

type browserVerifier struct {
	principal authn.Principal
	err       error
}

func (v *browserVerifier) VerifyBrowser(_ context.Context, cookie, csrf string) (authn.Principal, error) {
	if cookie != browserCookie || csrf != currentCSRF {
		return authn.Principal{}, errors.New("csrf mismatch")
	}
	return v.principal, v.err
}

func principal(expires time.Time) authn.Principal {
	return authn.Principal{
		EmployeeID: "employee-1", TenantID: "tenant-a", EnvironmentRef: "test",
		DeviceID: "device-1", Audience: "control-plane-api", ProjectID: "project-a",
		Grant: "owner", ExpiresAt: expires,
	}
}

func config(v authn.Verifier, b authn.BrowserVerifier) authn.Config {
	return authn.Config{
		Audience: "control-plane-api", Environment: "test", WebContext: "admin",
		Origin: "https://admin.dashu-ai.yoodo.live", Verifier: v, BrowserVerifier: b,
		Now: func() time.Time { return fixedNow },
	}
}

func codeOf(err error) int {
	code, _, ok := specconst.CodeOf(err)
	if !ok {
		return 0
	}
	return code
}

func desktopRequest(headers map[string][]string) *http.Request {
	q := httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
	for name, values := range headers {
		for _, value := range values {
			q.Header.Add(name, value)
		}
	}
	return q
}

func TestDesktopAuthenticatesTrustedBearer(t *testing.T) {
	v := &staticVerifier{principal: principal(fixedNow.Add(time.Hour))}
	for _, tc := range []struct {
		name    string
		headers map[string][]string
		code    int
	}{
		{"可信令牌", map[string][]string{"Authorization": {"Bearer " + trustedToken}}, 0},
		{"自报身份与追踪头不改变上下文", map[string][]string{
			"Authorization": {"Bearer " + trustedToken},
			"user_id":       {"attacker"}, "X-Tenant-ID": {"tenant-b"},
			"X-Role": {"owner"}, "allowed_callers": {"any"},
			"traceparent": {"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"},
			"X-Trace-ID":  {"attacker-trace"}}, 0},
		{"缺凭据", nil, specconst.CodeUnauthenticated},
		{"重复 Authorization", map[string][]string{
			"Authorization": {"Bearer " + trustedToken, "Bearer other"}}, specconst.CodeUnauthenticated},
		{"非 Bearer 前缀", map[string][]string{
			"Authorization": {"Basic abc"}}, specconst.CodeUnauthenticated},
		{"非法令牌", map[string][]string{
			"Authorization": {"Bearer wrong"}}, specconst.CodeUnauthenticated},
		{"Web 上下文头不得进入桌面分支", map[string][]string{
			"Authorization":        {"Bearer " + trustedToken},
			authn.HeaderWebContext: {"admin"}}, specconst.CodeUnauthenticated},
		{"浏览器 Cookie 不得进入桌面分支", map[string][]string{
			"Authorization": {"Bearer " + trustedToken},
			"Cookie":        {authn.CookieBrowser + "=" + browserCookie}}, specconst.CodeUnauthenticated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authn.NewDesktop(config(v, nil)).Authenticate(desktopRequest(tc.headers))
			if tc.code != 0 {
				if codeOf(err) != tc.code || got.ID != "" {
					t.Fatal("桌面拒绝未带登记码或构造了主体", codeOf(err), got)
				}
				return
			}
			if err != nil || got.ID != "employee-1" || got.Role != "owner" ||
				got.Scope.Tenant != "tenant-a" || got.Scope.Environment != "test" ||
				got.Scope.Team != "project-a" || strings.Contains(got.ID, "attacker") {
				t.Fatal("可信上下文不符或被自报字段污染", got, err)
			}
		})
	}
}

func TestDesktopRejectsUntrustedPrincipals(t *testing.T) {
	for _, tc := range []struct {
		name      string
		principal authn.Principal
		err       error
		code      int
	}{
		{"确认过期", principal(fixedNow.Add(-time.Minute)), nil, specconst.CodeExpiredCredential},
		{"权威返回过期", principal(fixedNow.Add(time.Hour)), r.ErrExpiredCredential,
			specconst.CodeExpiredCredential},
		{"受众不符", func() authn.Principal {
			p := principal(fixedNow.Add(time.Hour))
			p.Audience = "other-audience"
			return p
		}(), nil, specconst.CodeUnauthenticated},
		{"跨环境复用凭据", func() authn.Principal {
			p := principal(fixedNow.Add(time.Hour))
			p.EnvironmentRef = "production"
			return p
		}(), nil, specconst.CodeUnauthenticated},
		{"缺可信设备", func() authn.Principal {
			p := principal(fixedNow.Add(time.Hour))
			p.DeviceID = ""
			return p
		}(), nil, specconst.CodeUnauthenticated},
		{"权限权威不可用", principal(fixedNow.Add(time.Hour)), r.ErrAuthorizationUnavailable,
			specconst.CodeAuthorizationDown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &staticVerifier{principal: tc.principal, err: tc.err}
			_, err := authn.NewDesktop(config(v, nil)).Authenticate(desktopRequest(
				map[string][]string{"Authorization": {"Bearer " + trustedToken}}))
			if codeOf(err) != tc.code {
				t.Fatal("拒绝码不符", codeOf(err), tc.code, err)
			}
		})
	}
}

func webRequest(headers map[string][]string) *http.Request {
	q := httptest.NewRequest(http.MethodGet, "/api/v2/admin/access", nil)
	for name, values := range headers {
		for _, value := range values {
			q.Header.Add(name, value)
		}
	}
	return q
}

func webHeaders() map[string][]string {
	return map[string][]string{
		authn.HeaderWebContext: {"admin"},
		authn.HeaderOrigin:     {"https://admin.dashu-ai.yoodo.live"},
		"Cookie":               {authn.CookieBrowser + "=" + browserCookie},
		authn.HeaderCSRF:       {currentCSRF},
	}
}

func TestWebBranchIsSeparatedFromDesktop(t *testing.T) {
	b := &browserVerifier{principal: principal(fixedNow.Add(time.Hour))}
	for _, tc := range []struct {
		name   string
		mutate func(map[string][]string)
		code   int
	}{
		{"合法 Cookie 分支", nil, 0},
		{"Web 分支携 Bearer", func(h map[string][]string) {
			h["Authorization"] = []string{"Bearer " + trustedToken}
		}, specconst.CodeUnauthenticated},
		{"缺页面上下文", func(h map[string][]string) {
			delete(h, authn.HeaderWebContext)
		}, specconst.CodeMissingParameter},
		{"页面上下文不符", func(h map[string][]string) {
			h[authn.HeaderWebContext] = []string{"other"}
		}, specconst.CodeInvalidParameter},
		{"Origin 不匹配", func(h map[string][]string) {
			h[authn.HeaderOrigin] = []string{"https://evil.example.test"}
		}, specconst.CodeInvalidParameter},
		{"缺浏览器关联", func(h map[string][]string) {
			delete(h, "Cookie")
		}, specconst.CodeUnauthenticated},
		{"缺当前 CSRF", func(h map[string][]string) {
			delete(h, authn.HeaderCSRF)
		}, specconst.CodeMissingParameter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := webHeaders()
			if tc.mutate != nil {
				tc.mutate(headers)
			}
			got, err := authn.NewWeb(config(nil, b)).Authenticate(webRequest(headers))
			if tc.code != 0 {
				if codeOf(err) != tc.code || got.ID != "" || codeOf(err) == 409003 {
					t.Fatal("Web 拒绝码不符或启用了未获准编号", codeOf(err), got)
				}
				return
			}
			if err != nil || got.ID != "employee-1" || got.Scope.Environment != "test" {
				t.Fatal("Cookie 分支未构造可信上下文", got, err)
			}
		})
	}
}

func TestWebRejectsStaleCSRFAndUnavailableAuthority(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    authn.BrowserVerifier
		code int
	}{
		{"CSRF 不匹配", &browserVerifier{err: errors.New("stale")}, specconst.CodeStateConflict},
		{"权限权威不可用", nil, specconst.CodeAuthorizationDown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := webHeaders()
			got, err := authn.NewWeb(config(nil, tc.b)).Authenticate(webRequest(headers))
			if codeOf(err) != tc.code || got.ID != "" || codeOf(err) == 409003 {
				t.Fatal("Web 失败路径不符", codeOf(err), got, err)
			}
		})
	}
}
