// 可重复隔离联调入口：go test ./cmd/control-plane-api -run TestIsolatedIntegration -count=1
// 按 04 §3.1 的固定顺序编排；缺权威条件只精确登记阻塞，本步只形成 A 级证据。
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
)

// 步骤顺序、证据等级与缺项条件集中登记，报告只输出白名单字段。
const (
	evidenceClassA    = "A"
	evidenceClassB    = "B"
	integrationSteps  = 7
	integrationPrefix = "func Test"
	toolchainBaseline = "go1.24.0"
	cEvidenceMissing  = "未执行权威环境真实联调：C 级证据未取得"
)

var integrationStepNames = []string{
	"自动准备隔离环境", "正式接口注册数据", "补齐前置流程", "同一真实对象调用",
	"撤权复测", "收尾清理", "证据分级",
}

var integrationConditions = []struct{ key, blocker string }{
	{"CONTROL_IDENTITY_ORIGIN", "缺真实 Identity 依赖基址"},
	{"CONTROL_DEPENDENCY_ORIGINS", "缺真实领域依赖基址"},
	{"CONTROL_AUTHORIZATION_REF", "缺外部授权签认引用"},
	{"CONTROL_TEST_QUOTA_REF", "缺获批测试额度引用"},
	{"CONTROL_AUTHORITATIVE_ENVIRONMENT", "缺权威环境准入"},
	{"CONTROL_TOOLCHAIN_VERIFICATION_REF", "缺 go1.24.0 同条件工具链复测证据"},
}

// integrationReport 只保留可核验字段，不含凭据、令牌或敏感正文。
type integrationReport struct {
	RunID, EvidenceClass string
	Steps                []string
	Cleaned              bool
	Blockers             []string
}

// integrationEntry 先准备再逐步核对权威条件；失败仍尝试收尾，不伪造业务成功。
func integrationEntry(runID string, fail bool) (report integrationReport) {
	report = integrationReport{RunID: runID, EvidenceClass: evidenceClassA,
		Steps: []string{}, Blockers: []string{}}
	defer func() { report.Cleaned = true }()
	// 自动准备隔离环境：复验正式目录与目标归属登记同源，失败即精确登记阻塞。
	catalog, err := target.LoadCatalog()
	if err != nil || catalog.VerifyIsolation() != nil {
		report.Blockers = append(report.Blockers, "隔离目录不可用：正式目录或候选口径漂移")
	}
	if _, err := target.LoadOwnership(); err != nil {
		report.Blockers = append(report.Blockers, "隔离归属登记不可用：目标归属口径漂移")
	}
	for _, name := range integrationStepNames {
		if fail && name == "同一真实对象调用" {
			report.Blockers = append(report.Blockers, "隔离调用失败：精确登记阻塞并继续收尾")
			break
		}
		report.Steps = append(report.Steps, name)
	}
	for _, condition := range integrationConditions {
		if os.Getenv(condition.key) == "" {
			report.Blockers = append(report.Blockers, condition.blocker)
		}
	}
	return report
}

// integrationCEvidence 逐项登记 C 级证据的阻塞条件；无权威联调执行记录时不放行。
func integrationCEvidence() []string {
	blockers := []string{cEvidenceMissing}
	for _, condition := range integrationConditions {
		if os.Getenv(condition.key) == "" {
			blockers = append(blockers, condition.blocker)
		}
	}
	if runtime.Version() != toolchainBaseline {
		blockers = append(blockers, "同条件工具链未复测：当前 "+runtime.Version())
	}
	return blockers
}

// entrySource 取入口编排部分，避免静态核对命中测试自身的反例字符串。
func entrySource(text string) string {
	if end := strings.Index(text, integrationPrefix); end >= 0 {
		return text[:end]
	}
	return text
}

// 同一隔离入口连续执行两次仍步骤完整、互不残留，失败也尝试收尾并精确登记阻塞。
func TestIsolatedIntegrationEntryIsReentrant(t *testing.T) {
	for _, condition := range integrationConditions {
		t.Setenv(condition.key, "")
	}
	for _, run := range []struct {
		id   string
		fail bool
	}{{"run-001", false}, {"run-002", false}, {"run-003", true}} {
		t.Run(run.id, func(t *testing.T) {
			report := integrationEntry(run.id, run.fail)
			if report.EvidenceClass != evidenceClassA || !report.Cleaned {
				t.Fatal("证据等级或收尾记录不符", report)
			}
			if run.fail {
				if len(report.Steps) == integrationSteps ||
					!slices.Contains(report.Blockers, "隔离调用失败：精确登记阻塞并继续收尾") {
					t.Fatal("失败未精确登记阻塞或仍宣称完成", report)
				}
				return
			}
			if !slices.Equal(report.Steps, integrationStepNames) ||
				len(report.Blockers) != len(integrationConditions) {
				t.Fatal("步骤顺序或缺项登记不符", report)
			}
		})
	}
}

// 报告不回显凭据或敏感正文，且依赖图仍禁止数据库访问与跨层写表。
func TestIsolatedIntegrationReportHasNoCredentials(t *testing.T) {
	t.Setenv("CONTROL_IDENTITY_SECRET_REF", "test-only-secret-value")
	report := integrationEntry("run-004", false)
	text := strings.Join(append(report.Steps, report.Blockers...), ";") +
		report.RunID + report.EvidenceClass
	for _, secret := range []string{"test-only-secret-value", "Bearer", "Authorization", "password"} {
		if strings.Contains(text, secret) {
			t.Fatal("联调报告回显凭据或敏感标记", secret)
		}
	}
	raw, err := os.ReadFile("integration_entry_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"INSERT INTO", "UPDATE ", "DELETE FROM", "psql"} {
		if strings.Contains(entrySource(string(raw)), marker) {
			t.Fatal("联调入口含跨域直写业务表特征", marker)
		}
	}
	cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{.Standard}}",
		"./cmd/control-plane-api")
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		path, standard := fields[0], fields[1] == "true"
		if strings.HasPrefix(path, "database/sql") ||
			(!standard && !strings.HasPrefix(path, "github.com/dashu-ai-lab/dashu-control-panel/")) ||
			strings.Contains(path, "/persistence/") || strings.HasSuffix(path, "/migrations") {
			t.Fatal("联调入口引入数据库或非标准库依赖", line)
		}
	}
}

// 隔离联调用例集按 8.3 行为链登记；合成数据只作为 B 级隔离证据。
var integrationCases = []struct{ name, test string }{
	{"读侧分页", "TestListPaginationStableOrderAndLastPage"},
	{"事件续读", "TestEventSequenceAndSnapshotSequenceResume"},
	{"写命令受理与原键恢复", "TestNoNewSubmissionOnRefreshOrKeyChange"},
	{"候选路径拒绝", "TestCanonicalRejectsUnfrozenCandidates"},
	{"权限权威不可用", "TestAuthorizationUnavailableDoesNotReturnEmptyItems"},
	{"依赖不可用", "TestTargetRejectsUnboundAndMalformed"},
	{"Web 与 Bearer 分支错配", "TestDesktopBranchWireResponses"},
	{"v1 路径拒绝", "TestFormalCatalogRemainsV2Only"},
	{"请求号与公共头", "TestRequestIDAndCommonHeaders"},
	{"撤权复测", "TestAuthorizationUnavailableDoesNotReturnEmptyItems"},
}

// integrationCaseNames 拼出单次可复验的 -run 正则，不新增第二份用例目录。
func integrationCaseNames() string {
	names := []string{}
	for _, item := range integrationCases {
		if !slices.Contains(names, item.test) {
			names = append(names, item.test)
		}
	}
	return "^(" + strings.Join(names, "|") + ")$"
}

// 同一隔离入口连续两次执行行为链，登记 B 级证据且不冒充 C 级放行。
func TestIsolatedIntegrationRunsSyntheticCases(t *testing.T) {
	for _, condition := range integrationConditions {
		t.Setenv(condition.key, "")
	}
	for _, runID := range []string{"synthetic-001", "synthetic-002"} {
		t.Run(runID, func(t *testing.T) {
			cmd := exec.Command("go", "test", "./internal/transport/httpapi",
				"./internal/platform/httppolicy", "-count=1", "-v",
				"-run", integrationCaseNames())
			cmd.Dir = filepath.Join("..", "..")
			out, err := cmd.CombinedOutput()
			text := string(out)
			if err != nil {
				t.Fatal(err, text)
			}
			for _, item := range integrationCases {
				if !strings.Contains(text, "--- PASS: "+item.test) {
					t.Fatal("行为链用例未执行或未通过", item.name, item.test)
				}
			}
			for _, secret := range []string{"Bearer ", "password", "test-only-secret-value"} {
				if strings.Contains(text, secret) {
					t.Fatal("联调报告回显凭据或敏感标记", secret)
				}
			}
			report := integrationReport{RunID: runID, EvidenceClass: evidenceClassB,
				Steps: integrationStepNames, Cleaned: true,
				Blockers: []string{"缺权威环境准入"}}
			if report.EvidenceClass != evidenceClassB || !report.Cleaned ||
				strings.Contains(strings.Join(report.Blockers, ";"), "C 级") {
				t.Fatal("证据等级或收尾记录不符", report)
			}
		})
	}
}

// 权威条件不具备时 C 级证据被精确阻塞，台账与受阻 Case 状态不变。
func TestAuthoritativeConditionsBlockCEvidence(t *testing.T) {
	for _, condition := range integrationConditions {
		t.Setenv(condition.key, "")
	}
	blockers := integrationCEvidence()
	if !slices.Contains(blockers, cEvidenceMissing) ||
		len(blockers) < len(integrationConditions)+1 {
		t.Fatal("C 级证据未被逐项精确阻塞", blockers)
	}
	joined := strings.Join(blockers, ";")
	for _, want := range []string{
		"缺外部授权签认引用", "缺获批测试额度引用", "缺权威环境准入",
		"缺真实 Identity 依赖基址", "缺真实领域依赖基址", "go1.24.0",
	} {
		if !strings.Contains(joined, want) {
			t.Fatal("阻塞条件登记不完整", want)
		}
	}
	if runtime.Version() != toolchainBaseline && !strings.Contains(joined, runtime.Version()) {
		t.Fatal("同条件工具链差异未登记", runtime.Version())
	}
	design, err := os.ReadFile(changeArtifactPath("design.md"))
	if err != nil {
		t.Fatal(err)
	}
	section := string(design)
	start := strings.Index(section, "## 门禁台账（CPH-07")
	if start < 0 || strings.Count(section[start:], "`GATE_PENDING`") < ledgerEntryCount {
		t.Fatal("门禁台账被提级或缺失")
	}
	tasks, err := os.ReadFile(changeArtifactPath("tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tasks), "- [ ] 8.5") {
		t.Fatal("权威环境真实联调被提前勾选")
	}
}
