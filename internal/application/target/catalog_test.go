// 表驱动复验同源目录、契约示例、错误集合与重复装配拒绝。
package target_test

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

const catalogSize = 121

type claim struct {
	operation string
	mount     string
}

// 目录条目与运行时契约必须逐项同源，不能出现手写漂移。
func TestCatalogMatchesGeneratedContract(t *testing.T) {
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	contract, err := target.Load()
	if err != nil {
		t.Fatal(err)
	}
	entries := catalog.Entries()
	if len(entries) != catalogSize || len(entries) != len(contract.Operations) {
		t.Fatal("目录与运行时契约规模不符", len(entries), len(contract.Operations))
	}
	if catalog.Version != contract.Version {
		t.Fatal("生成版本不一致", catalog.Version, contract.Version)
	}
	byName := map[string]target.Operation{}
	for _, op := range contract.Operations {
		byName[op.Name] = op
	}
	groups := map[string]int{}
	states := map[string]int{}
	codes := specconst.RegisteredCodes()
	for _, e := range entries {
		groups[e.Group]++
		states[e.Implementation]++
		t.Run(e.Name, func(t *testing.T) {
			op, ok := byName[e.Name]
			if !ok {
				t.Fatal("运行时契约缺少操作", e.Name)
			}
			assertCatalogEntry(t, e, op, codes)
		})
	}
	if len(groups) != 9 || states[target.StatusDownstreamGap] != 97 ||
		states[target.StatusAdapterVerify] != 24 {
		t.Fatal("分组或实施状态数量不符", len(groups), states)
	}
}

// assertCatalogEntry 核对方法、路径、权限动作、权威域与错误集合一致。
func assertCatalogEntry(t *testing.T, e target.Entry, op target.Operation, codes map[int]string) {
	t.Helper()
	if e.Method != op.Method || e.Path != op.Path ||
		e.Action != op.Action || e.Authority != op.Authority {
		t.Fatal("目录元数据与运行时契约漂移", e.Name, e.Method, e.Path, e.Action, e.Authority)
	}
	if e.Group == "" || !strings.HasPrefix(e.Path, "/api/v2/") {
		t.Fatal("分组或正式路径不合法", e.Name, e.Group, e.Path)
	}
	switch e.Implementation {
	case target.StatusDownstreamGap, target.StatusAdapterVerify:
	default:
		t.Fatal("未登记的实施状态", e.Name, e.Implementation)
	}
	if !slices.Equal(e.Errors, op.Errors) {
		t.Fatal("错误集合漂移", e.Name, e.Errors, op.Errors)
	}
	for _, code := range e.Errors {
		if _, ok := codes[code]; !ok {
			t.Fatal("目录含未登记错误码", e.Name, code)
		}
	}
}

// 生成的示例集合必须与正式目录的 121 项操作一一对应。
func TestCatalogExamplesMatchOperations(t *testing.T) {
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("examples_gen.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []struct{ Name string }
	if err := json.Unmarshal(raw, &examples); err != nil {
		t.Fatal(err)
	}
	if len(examples) != catalogSize {
		t.Fatal("示例数量不符", len(examples))
	}
	seen := map[string]bool{}
	for _, e := range catalog.Entries() {
		seen[e.Name] = false
	}
	for _, ex := range examples {
		if _, ok := seen[ex.Name]; !ok {
			t.Fatal("示例指向候选或未知操作", ex.Name)
		}
		seen[ex.Name] = true
	}
	for name, matched := range seen {
		if !matched {
			t.Fatal("操作缺少生成示例", name)
		}
	}
}

// 重复叠加、未知候选都必须带登记码并指出冲突操作，不得隐式覆盖。
func TestClaimRejectsDuplicateAndCandidateMounts(t *testing.T) {
	for _, tc := range []struct {
		name       string
		claims     []claim
		wantDetail string
	}{
		{"同一挂载重复", []claim{{"listResources", "resource-read-pilot"},
			{"listResources", "resource-read-pilot"}}, "listResources"},
		{"两个挂载叠加", []claim{{"listResources", "resource-read-pilot"},
			{"listResources", "usage-read-pilot"}}, "listResources"},
		{"候选操作不在目录", []claim{{"workspace-links", "candidate"}}, "workspace-links"},
		{"不同操作不同挂载", []claim{{"listResources", "resource-read-pilot"},
			{"getUsage", "usage-read-pilot"}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog, err := target.LoadCatalog()
			if err != nil {
				t.Fatal(err)
			}
			var got error
			for _, c := range tc.claims {
				if got = catalog.Claim(c.operation, c.mount); got != nil {
					break
				}
			}
			if tc.wantDetail == "" {
				if got != nil || len(catalog.Claimed()) != len(tc.claims) {
					t.Fatal("合法认领被拒", got, catalog.Claimed())
				}
				return
			}
			if got == nil {
				t.Fatal("重复或候选装配未被拒绝")
			}
			code, message, ok := specconst.CodeOf(got)
			if !ok || code != specconst.CodeManagedConfigError || message == "" {
				t.Fatal("异常缺少登记码与描述", got)
			}
			if !strings.Contains(got.Error(), tc.wantDetail) || errors.Unwrap(got) == nil {
				t.Fatal("异常未指出冲突操作或缺少原因链", got)
			}
		})
	}
}
