// 表驱动核对公共线规：请求号、诊断头隔离、401／405／未知路径、路径策略与正文边界。
package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/httppolicy"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

func policyHandler() http.Handler {
	actor := r.Actor{ID: "owner", Role: "owner",
		Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	mock := demo.NewPanel(false)
	return httpapi.New(mock, mock, mock, demo.NewAuth(map[string]r.Actor{"owner": actor}))
}

func policyCall(h http.Handler, method, target string, headers map[string][]string,
	body string) *httptest.ResponseRecorder {
	q := httptest.NewRequest(method, target, strings.NewReader(body))
	for name, values := range headers {
		for _, value := range values {
			q.Header.Add(name, value)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	return w
}

func assertCommonHeaders(w *httptest.ResponseRecorder) bool {
	return w.Header().Get(specconst.HeaderRequestID) != "" &&
		w.Header().Get(specconst.HeaderCacheControl) == specconst.CacheNoStore &&
		w.Header().Get(specconst.HeaderCustomTrace) == ""
}

func errorCode(body []byte) (int, int) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return 0, len(fields)
	}
	var code int
	_ = json.Unmarshal(fields["code"], &code)
	return code, len(fields)
}

func TestRequestIDAndCommonHeaders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []string
		want   string
	}{
		{"缺失请求号", nil, ""},
		{"合法请求号", []string{"audit:example-001"}, "audit:example-001"},
		{"重复请求号", []string{"dup1", "dup2"}, ""},
		{"非法请求号", []string{"not valid"}, ""},
		{"超长请求号", []string{strings.Repeat("a", specconst.MaxRequestID+1)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := map[string][]string{"Authorization": {"Bearer owner"}}
			if tc.values != nil {
				headers[specconst.HeaderRequestID] = tc.values
			}
			w := policyCall(policyHandler(), http.MethodGet, "/api/v2/resources", headers, "")
			if w.Code != http.StatusOK || !assertCommonHeaders(w) {
				t.Fatal("公共响应头不符", w.Code, w.Header())
			}
			got := w.Header().Get(specconst.HeaderRequestID)
			if tc.want != "" && got != tc.want {
				t.Fatal("合法请求号未被沿用", got)
			}
			for _, invalid := range tc.values {
				if tc.want == "" && got == invalid {
					t.Fatal("非法请求号未被重新分配", got)
				}
			}
		})
	}
}

func TestCustomTraceHeaderDoesNotReplaceAuthentication(t *testing.T) {
	for _, tc := range []struct {
		name    string
		headers map[string][]string
	}{
		{"自定义诊断头单独出现", map[string][]string{
			specconst.HeaderCustomTrace: {"caller-declared-trace"}}},
		{"自定义诊断头加标准传播", map[string][]string{
			specconst.HeaderCustomTrace: {"caller-declared-trace"},
			specconst.HeaderTraceparent: {"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := policyCall(policyHandler(), http.MethodGet, "/api/v2/resources", tc.headers, "")
			code, fields := errorCode(w.Body.Bytes())
			if w.Code != http.StatusUnauthorized || code != 401001 || fields != specconst.EnvelopeFields ||
				!assertCommonHeaders(w) ||
				w.Header().Get(specconst.HeaderAuthenticate) != specconst.BearerChallenge {
				t.Fatal("诊断头不得替代可信凭据", w.Code, w.Body.String(), w.Header())
			}
			var envelope map[string]json.RawMessage
			_ = json.Unmarshal(w.Body.Bytes(), &envelope)
			if string(envelope["data"]) != "null" || string(envelope["message"]) == `""` {
				t.Fatal("401 信封不符", w.Body.String())
			}
		})
	}
}

func TestMethodAndPathPolicy(t *testing.T) {
	handler := httppolicy.Canonical(policyHandler())
	for _, tc := range []struct {
		name, method, target string
		wantStatus           int
		wantCode             int
	}{
		{"不支持的方法", http.MethodPut, "/api/v2/resources", http.StatusMethodNotAllowed, 0},
		{"未知路径", http.MethodGet, "/api/v2/no-such-path", http.StatusNotFound, 404001},
		{"非规范尾斜杠", http.MethodGet, "/api/v2/resources/", http.StatusBadRequest, 400003},
		{"大小写差异", http.MethodGet, "/API/V2/RESOURCES", http.StatusBadRequest, 400003},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := map[string][]string{"Authorization": {"Bearer owner"}}
			w := policyCall(handler, tc.method, tc.target, headers, "")
			if w.Code != tc.wantStatus || !assertCommonHeaders(w) {
				t.Fatal("状态或公共头不符", w.Code, w.Header())
			}
			if w.Code >= 300 && w.Code < 400 || w.Header().Get("Location") != "" {
				t.Fatal("禁止重定向或补路径", w.Code, w.Header())
			}
			code, fields := errorCode(w.Body.Bytes())
			if tc.wantStatus == http.StatusMethodNotAllowed {
				if w.Body.Len() != 0 ||
					!strings.Contains(w.Header().Get(specconst.HeaderAllow), http.MethodGet) {
					t.Fatal("405 必须无正文且精确列出 Allow", w.Body.String(), w.Header())
				}
				return
			}
			if code != tc.wantCode || fields != specconst.EnvelopeFields || code/1000 != w.Code {
				t.Fatal("登记码与状态等式不符", code, w.Code, w.Body.String())
			}
		})
	}
}

func TestRequestBodyBoundary(t *testing.T) {
	for _, tc := range []struct {
		name     string
		size     int
		wantCode int
	}{
		{"恰为 64 KiB", specconst.MaxRequestBody, 0},
		{"超出 64 KiB", specconst.MaxRequestBody + 1, 400001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "{}" + strings.Repeat(" ", tc.size-2)
			headers := map[string][]string{
				"Authorization":             {"Bearer owner"},
				specconst.HeaderContentType: {specconst.JSONMediaType},
				specconst.HeaderIdempotency: {"test-key-1234567890"},
			}
			w := policyCall(policyHandler(), http.MethodPost,
				"/api/v2/approvals/a/withdrawals", headers, body)
			if !assertCommonHeaders(w) {
				t.Fatal("公共响应头不符", w.Header())
			}
			code, fields := errorCode(w.Body.Bytes())
			if tc.wantCode == 0 {
				if code == 400001 || fields != specconst.EnvelopeFields {
					t.Fatal("边界内的合法正文被误拒", w.Code, w.Body.String())
				}
				return
			}
			if w.Code != http.StatusBadRequest || code != tc.wantCode ||
				fields != specconst.EnvelopeFields || code/1000 != w.Code {
				t.Fatal("超界正文未按登记码拒绝", w.Code, w.Body.String())
			}
		})
	}
}
