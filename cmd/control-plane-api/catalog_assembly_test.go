// 表驱动核对装配分面按同源目录逐项认领，重复叠加被拒绝而非隐式覆盖。
package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

const claimedPilotOperations = 7

func TestAssemblyClaimsOnlyEnabledPilots(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
		want int
	}{
		{"默认关闭", Config{}, 0},
		{"仅资源读", Config{ResourceReadPilot: true}, 2},
		{"仅工作流草稿", Config{WorkflowDraftPilot: true}, 3},
		{"仅报表", Config{UsageReportPilot: true}, 2},
		{"三项试点全开", Config{ResourceReadPilot: true,
			WorkflowDraftPilot: true, UsageReportPilot: true}, claimedPilotOperations},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog, err := target.LoadCatalog()
			if err != nil {
				t.Fatal(err)
			}
			if err := validateAssemblyClaims(tc.cfg, catalog); err != nil {
				t.Fatal("合法装配认领被拒", err)
			}
			claimed := catalog.Claimed()
			if len(claimed) != tc.want || !slices.IsSorted(claimed) {
				t.Fatal("认领数量或顺序不符", claimed)
			}
			assertClaimedKeysInCatalog(t, catalog, claimed)
		})
	}
}

// 程序化构造 Config 绕过显式开关时，装配层二次校验必须拒绝且不注册候选路由。
func TestAssemblyRejectsProgrammaticPilotBypass(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{"local-target 开资源读", Config{Mode: modeLocalTarget, ResourceReadPilot: true}},
		{"local-target 开工作流草稿", Config{Mode: modeLocalTarget, WorkflowDraftPilot: true}},
		{"local-demo 开报表", Config{Mode: modeLocalDemo, UsageReportPilot: true}},
		{"production 开工作流草稿", Config{Mode: modeProduction, WorkflowDraftPilot: true}},
		{"production 开资源读", Config{Mode: modeProduction, ResourceReadPilot: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := assemble(tc.cfg)
			if handler != nil || err == nil || codeOf(err) != specconst.CodeManagedConfigError {
				t.Fatal("程序化试点绕过未被装配层拒绝", err)
			}
			catalog, err := target.LoadCatalog()
			if err != nil {
				t.Fatal(err)
			}
			if len(catalog.Claimed()) != 0 {
				t.Fatal("拒绝后仍注册了试点路由", catalog.Claimed())
			}
		})
	}
}

// assertClaimedKeysInCatalog 核对每个认领键都属于正式目录，不存在候选路径。
func assertClaimedKeysInCatalog(t *testing.T, catalog *target.Catalog, claimed []string) {
	t.Helper()
	keys := map[string]bool{}
	for _, e := range catalog.Entries() {
		keys[e.Method+" "+e.Path] = true
	}
	for _, key := range claimed {
		if !keys[key] {
			t.Fatal("认领了正式目录之外的路由", key)
		}
	}
}

// 两个 Mount 叠加同一目录时，装配必须带登记码并指出冲突操作。
func TestAssemblyRejectsRepeatedPilotOverlay(t *testing.T) {
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{ResourceReadPilot: true, WorkflowDraftPilot: true, UsageReportPilot: true}
	if err := validateAssemblyClaims(cfg, catalog); err != nil {
		t.Fatal(err)
	}
	err = validateAssemblyClaims(cfg, catalog)
	if err == nil {
		t.Fatal("重复叠加未被拒绝")
	}
	code, message, ok := specconst.CodeOf(err)
	if !ok || code != specconst.CodeManagedConfigError || message == "" {
		t.Fatal("装配异常缺少登记码与描述", err)
	}
	if !strings.Contains(err.Error(), "listResources") ||
		!strings.Contains(err.Error(), "resource-read-pilot") {
		t.Fatal("异常未指出冲突操作与挂载", err)
	}
	if len(catalog.Claimed()) != claimedPilotOperations {
		t.Fatal("拒绝后仍改动了认领状态", catalog.Claimed())
	}
}
