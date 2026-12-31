// 表驱动复验三元组解析、状态口径唯一与候选台账隔离。
package target_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

func TestImplementationOfUsesTripleAndStatusKey(t *testing.T) {
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, operation, method, path, statusKey, want string
		rejected                                       bool
	}{
		{"正式操作", "getEnvironment", "GET", "/api/v2/environment",
			target.StatusKey, target.StatusAdapterVerify, false},
		{"交接稿操作仍按正式目录解析", "startIndexRun", "POST",
			"/api/v2/repositories/{repository_id}/index-runs",
			target.StatusKey, target.StatusDownstreamGap, false},
		{"废弃兼容操作仍按正式目录解析", "listPipelineCandidates", "GET",
			"/api/v2/delivery-bindings/{binding_id}/pipeline-candidates",
			target.StatusKey, target.StatusDownstreamGap, false},
		{"措辞冒充状态字段", "getEnvironment", "GET", "/api/v2/environment", "x-contract-status", "", true},
		{"正式版编号冒充状态字段", "getEnvironment", "GET", "/api/v2/environment", "77A", "", true},
		{"生成协议重编号冒充状态字段", "getEnvironment", "GET", "/api/v2/environment", "98A", "", true},
		{"方法不符", "getEnvironment", "POST", "/api/v2/environment", target.StatusKey, "", true},
		{"路径不符", "getEnvironment", "GET", "/api/v2/workspace-links", target.StatusKey, "", true},
		{"W3 候选操作未登记", "startWorkflowDebug", "POST",
			"/api/v2/workflow-definitions/{workflow_id}/versions/{version_id}/debug-runs",
			target.StatusKey, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, got := catalog.ImplementationOf(tc.operation, tc.method, tc.path, tc.statusKey)
			if tc.rejected {
				assertCodedFault(t, got)
				if status != "" {
					t.Fatal("被拒解析仍返回状态", status)
				}
				return
			}
			if got != nil || status != tc.want {
				t.Fatal("状态解析不符", status, got)
			}
			if target.IsReviewOnly(status) {
				t.Fatal("正式目录混入评审稿状态", status)
			}
		})
	}
}

// assertCodedFault 拒绝必须同时带登记码、安全描述与原因链。
func assertCodedFault(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("候选或错误口径未被拒绝")
	}
	code, message, ok := specconst.CodeOf(err)
	if !ok || code != specconst.CodeManagedConfigError || message == "" ||
		!strings.Contains(err.Error(), "500002") || errors.Unwrap(err) == nil {
		t.Fatal("异常缺少登记码、描述或原因链", err)
	}
}

// 候选只在台账登记，正式目录保持 103 路径／121 操作且不出现候选字段。
func TestCandidateIsolationKeepsSingleCatalog(t *testing.T) {
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.VerifyIsolation(); err != nil {
		t.Fatal(err)
	}
	entries := catalog.Entries()
	paths := map[string]bool{}
	for _, e := range entries {
		paths[e.Path] = true
		if target.IsReviewOnly(e.Implementation) {
			t.Fatal("评审稿状态进入正式目录", e.Name)
		}
	}
	if len(entries) != catalogSize || len(paths) != 103 {
		t.Fatal("正式目录规模变化", len(entries), len(paths))
	}
	for _, name := range []string{"listWorkflowNodeCapabilities", "startWorkflowDebug"} {
		if _, err := catalog.Resolve(name, "GET", "/api/v2/"+name); err == nil {
			t.Fatal("候选操作被解析为正式操作", name)
		}
	}
	raw, err := os.ReadFile("contract_gen.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"entry_confirmation", "recovery_confirmation", "X-Delegation-Expired-At",
		"X-Ticket-Expired-At", "x-contract-status", "HANDOFF_REVIEW_ONLY",
	} {
		if strings.Contains(string(raw), field) {
			t.Fatal("未冻结候选字段进入正式目录", field)
		}
	}
}
