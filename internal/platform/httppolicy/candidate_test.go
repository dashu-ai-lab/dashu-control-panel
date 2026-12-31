// 表驱动核对未冻结候选头、候选路径与证据字段只被拒绝，不启用候选分支。
package httppolicy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/httppolicy"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

func TestCanonicalRejectsUnfrozenCandidates(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, tc := range []struct {
		name, path, header, code string
		want                     int
	}{
		{"正式路径放行", "/api/v2/resources", "", "", http.StatusOK},
		{"正式确认路径放行", "/api/v2/workflow-instances/w1/material-confirmations", "", "", http.StatusOK},
		{"委托过期候选头", "/api/v2/environment", "X-Delegation-Expired-At", "400003", http.StatusBadRequest},
		{"票据过期候选头", "/api/v2/environment", "X-Ticket-Expired-At", "400003", http.StatusBadRequest},
		{"申请办理确认头", "/api/v2/environment", "X-Entry-Confirmation", "400003", http.StatusBadRequest},
		{"历史草案路径", "/api/v2/workspace-links", "", "404001", http.StatusNotFound},
		{"W3 能力候选路径", "/api/v2/workflow-node-capabilities", "", "404001", http.StatusNotFound},
		{"W3 调试候选路径", "/api/v2/workflow-definitions/w1/versions/v1/debug-runs", "",
			"404001", http.StatusNotFound},
		{"Web 管理准入候选路径", "/api/v2/admin/access", "", "404001", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.header != "" {
				q.Header.Set(tc.header, "2026-12-30T00:00:00Z")
			}
			w := httptest.NewRecorder()
			httppolicy.Canonical(next).ServeHTTP(w, q)
			if w.Code != tc.want {
				t.Fatal("候选拒绝状态不符", w.Code, w.Body.String())
			}
			if tc.code == "" {
				return
			}
			assertCandidateRejection(t, w, tc.code)
		})
	}
}

// assertCandidateRejection 核对三字段信封、登记码、公共头与禁止重定向。
func assertCandidateRejection(t *testing.T, w *httptest.ResponseRecorder, code string) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil ||
		len(fields) != specconst.EnvelopeFields {
		t.Fatal("三字段信封不符", w.Body.String())
	}
	if string(fields["code"]) != code || string(fields["data"]) != "null" ||
		string(fields["message"]) == `""` {
		t.Fatal("登记码或描述不符", w.Body.String())
	}
	if w.Header().Get("Location") != "" ||
		w.Header().Get(specconst.HeaderRequestID) == "" ||
		w.Header().Get(specconst.HeaderCacheControl) != specconst.CacheNoStore {
		t.Fatal("候选响应被重定向或缺少公共头", w.Header())
	}
}

func TestCandidateFieldsAreOnlyRegistered(t *testing.T) {
	for _, tc := range []struct {
		name      string
		candidate bool
	}{
		{"entry_confirmation", true},
		{"recovery_confirmation", true},
		{"operation_id", false},
		{"status", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := httppolicy.CandidateField(tc.name); got != tc.candidate {
				t.Fatal("候选字段判定不符", tc.name, got)
			}
			if !tc.candidate && strings.Contains(tc.name, "confirmation") {
				t.Fatal("正式字段被误判为候选", tc.name)
			}
		})
	}
}
