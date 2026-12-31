// 表驱动核对非规范路径拒绝、三字段信封与禁止重定向。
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

func TestCanonicalRejectsNonCanonicalPaths(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, tc := range []struct {
		name   string
		target string
		want   int
	}{
		{"规范路径", "/api/v2/resources", http.StatusOK},
		{"未知路径交给业务路由", "/api/v2/unknown", http.StatusOK},
		{"尾斜杠", "/api/v2/resources/", http.StatusBadRequest},
		{"大小写差异", "/API/V2/RESOURCES", http.StatusBadRequest},
		{"点段", "/api/v2/../v2/resources", http.StatusBadRequest},
		{"重复编码", "/api/v2/resources%2Fextra", http.StatusBadRequest},
		{"反斜杠", `/api/v2/resources\extra`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := httptest.NewRequest(http.MethodGet, tc.target, nil)
			w := httptest.NewRecorder()
			httppolicy.Canonical(next).ServeHTTP(w, q)
			if w.Code != tc.want {
				t.Fatalf("状态不符: %d %s", w.Code, w.Body.String())
			}
			if w.Code != http.StatusBadRequest {
				return
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil ||
				len(fields) != specconst.EnvelopeFields {
				t.Fatal("三字段信封不符", w.Body.String())
			}
			if string(fields["code"]) != "400003" || string(fields["data"]) != "null" ||
				string(fields["message"]) == `""` {
				t.Fatal("登记码或描述不符", w.Body.String())
			}
			if w.Header().Get(specconst.HeaderRequestID) == "" ||
				w.Header().Get(specconst.HeaderCacheControl) != specconst.CacheNoStore ||
				w.Header().Get(specconst.HeaderContentType) != specconst.JSONMediaType ||
				w.Header().Get("Location") != "" || strings.HasPrefix(w.Header().Get("Location"), "/") {
				t.Fatal("公共头不符或出现重定向", w.Header())
			}
		})
	}
}
