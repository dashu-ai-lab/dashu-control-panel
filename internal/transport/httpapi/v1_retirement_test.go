// 表驱动核对旧版过渡路径一律按 404001 拒绝，且不重定向、不生成第二份目录。
package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

// 过渡版本由拼接构造，避免源码中出现旧版路由注册字面量。
const retiredVersion = "v1"

const (
	formalOperations = 121
	formalPaths      = 103
)

func TestRetiredPathsReturnRegisteredNotFound(t *testing.T) {
	actor := r.Actor{ID: "owner", Role: "owner",
		Scope: r.Scope{Tenant: "test", Environment: "test", Team: "platform"}}
	m := demo.NewPanel(true)
	h := httpapi.New(m, m, m, demo.NewAuth(map[string]r.Actor{"owner": actor}))
	for _, tc := range []struct{ method, suffix string }{
		{http.MethodGet, "/resources"},
		{http.MethodPost, "/resources"},
		{http.MethodGet, "/me"},
		{http.MethodGet, "/environment"},
		{http.MethodPost, "/tasks"},
		{http.MethodGet, "/tasks/task_001"},
		{http.MethodPost, "/task-drafts/preview"},
		{http.MethodGet, ""},
	} {
		t.Run(tc.method+tc.suffix, func(t *testing.T) {
			q := httptest.NewRequest(tc.method, "/api/"+retiredVersion+tc.suffix, strings.NewReader("{}"))
			q.Header.Set("Authorization", "Bearer owner")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, q)
			if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"code":404001`) {
				t.Fatal("过渡路径未按登记码拒绝", w.Code, w.Body.String())
			}
			if w.Header().Get("Location") != "" || w.Header().Get("Allow") != "" {
				t.Fatal("过渡路径被重定向或声明了允许方法", w.Header())
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Request-ID") == "" {
				t.Fatal("缺少公共响应头", w.Header())
			}
			checkV2(t, w, nil)
		})
	}
}

// 正式目录只含 v2 的 103 路径／121 操作，不因过渡路由增删而漂移。
func TestFormalCatalogRemainsV2Only(t *testing.T) {
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	entries := catalog.Entries()
	paths := map[string]bool{}
	for _, e := range entries {
		if !strings.HasPrefix(e.Path, "/api/v2/") {
			t.Fatal("正式目录混入非 v2 路径", e.Name, e.Path)
		}
		paths[e.Path] = true
	}
	if len(entries) != formalOperations || len(paths) != formalPaths {
		t.Fatal("正式目录规模变化", len(entries), len(paths))
	}
}
