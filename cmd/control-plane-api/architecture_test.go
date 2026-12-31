package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 本机夹具地址集中登记，避免表驱动用例反复书写同一远端源。
const (
	localTLSOrigin       = "https://127.0.0.1:18443"
	remoteIdentityOrigin = "https://identity.example.test"
)

// 控制面 API 有意只依赖标准库，依赖图须由静态断言持续守护。
// 引入任何额外传输依赖前必须单独评审。
func TestControlAPIHasNoDatabaseDependency(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{.Standard}}", "./cmd/control-plane-api")
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("list dependencies: %v\n%s", err, out)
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
			t.Errorf("forbidden control API dependency: %s", path)
		}
	}
	t.Setenv("CONTROL_MODE", "local-demo")
	t.Setenv("CONTROL_DATABASE_URL", "not-allowed")
	if _, err := Load(); err == nil {
		t.Fatal("accepted database connection configuration")
	}
}

func TestLocalTLSRequiresCompleteIsolatedConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, mode, environment, origin, cert, key string
		valid                                      bool
	}{
		{"complete", "identity-pilot", "local-managed", localTLSOrigin, "cert.pem", "key.pem", true},
		{"task pilot", "task-bff-pilot", "local-managed", localTLSOrigin, "cert.pem", "key.pem", true},
		{"remote task pilot", "task-bff-pilot", "production", localTLSOrigin, "cert.pem", "key.pem", false},
		{"missing key", "identity-pilot", "local-managed", localTLSOrigin, "cert.pem", "", false},
		{"wrong scope", "identity-pilot", "production", localTLSOrigin, "cert.pem", "key.pem", false},
		{"remote Identity", "identity-pilot", "local-managed", remoteIdentityOrigin,
			"cert.pem", "key.pem", false},
		{"wrong mode", "local-demo", "local-managed", localTLSOrigin, "cert.pem", "key.pem", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CONTROL_MODE", tc.mode)
			t.Setenv("CONTROL_IDENTITY_ENVIRONMENT_REF", tc.environment)
			t.Setenv("CONTROL_IDENTITY_ORIGIN", tc.origin)
			t.Setenv("CONTROL_LOCAL_TLS_CERT_FILE", tc.cert)
			t.Setenv("CONTROL_LOCAL_TLS_KEY_FILE", tc.key)
			cfg, err := Load()
			if (err == nil) != tc.valid ||
				tc.valid && (cfg.TLSCertFile != tc.cert || cfg.TLSKeyFile != tc.key) {
				t.Fatal("unexpected local TLS configuration result")
			}
		})
	}
}

func TestResourceReadPilotRequiresExplicitManagedTLS(t *testing.T) {
	for _, tc := range []struct {
		name, flag, mode, cert, key string
		valid, enabled              bool
	}{
		{"default off", "", "identity-pilot", "", "", true, false},
		{"explicit off", "0", "identity-pilot", "", "", true, false},
		{"identity only", "1", "identity-pilot", "cert.pem", "key.pem", true, true},
		{"task coexists", "1", "task-bff-pilot", "cert.pem", "key.pem", true, true},
		{"reject plaintext", "1", "identity-pilot", "", "", false, false},
		{"reject fixture mode", "1", "local-target", "", "", false, false},
		{"invalid switch", "yes", "identity-pilot", "", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CONTROL_MODE", tc.mode)
			t.Setenv("CONTROL_RESOURCE_READ_PILOT", tc.flag)
			t.Setenv("CONTROL_IDENTITY_ENVIRONMENT_REF", "local-managed")
			t.Setenv("CONTROL_IDENTITY_ORIGIN", localTLSOrigin)
			for key, value := range map[string]string{
				"CONTROL_LOCAL_TLS_CERT_FILE": tc.cert,
				"CONTROL_LOCAL_TLS_KEY_FILE":  tc.key,
			} {
				t.Setenv(key, value)
				if value == "" {
					if err := os.Unsetenv(key); err != nil {
						t.Fatal(err)
					}
				}
			}
			cfg, err := Load()
			if (err == nil) != tc.valid || (err == nil && cfg.ResourceReadPilot != tc.enabled) {
				t.Fatalf("unexpected catalog switch result: enabled=%v err=%v",
					cfg.ResourceReadPilot, err)
			}
		})
	}
	if h, err := assemble(Config{Mode: "local-target", ResourceReadPilot: true}); h != nil || err == nil {
		t.Fatal("programmatic config bypassed the managed TLS gate")
	}
}

func TestUsageReportPilotRequiresExplicitManagedTLS(t *testing.T) {
	for _, tc := range []struct {
		name, mode, flag, env, origin string
		tls, valid, enabled           bool
	}{
		{"默认关闭", "identity-pilot", "", "local-managed", localTLSOrigin, false, true, false},
		{"独立报表", "identity-pilot", "1", "local-managed", localTLSOrigin, true, true, true},
		{"任务共存", "task-bff-pilot", "1", "local-managed", localTLSOrigin, true, true, true},
		{"禁止明文", "identity-pilot", "1", "local-managed", localTLSOrigin, false, false, false},
		{"禁止模拟", "local-target", "1", "local-managed", localTLSOrigin, false, false, false},
		{"禁止远端", "identity-pilot", "1", "local-managed", remoteIdentityOrigin, true, false, false},
		{"禁止生产", "identity-pilot", "1", "production", localTLSOrigin, true, false, false},
		{"非法开关", "identity-pilot", "yes", "local-managed", localTLSOrigin, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CONTROL_MODE", tc.mode)
			t.Setenv("CONTROL_USAGE_REPORT_PILOT", tc.flag)
			t.Setenv("CONTROL_IDENTITY_ENVIRONMENT_REF", tc.env)
			t.Setenv("CONTROL_IDENTITY_ORIGIN", tc.origin)
			for _, name := range []string{"CONTROL_LOCAL_TLS_CERT_FILE", "CONTROL_LOCAL_TLS_KEY_FILE"} {
				t.Setenv(name, "fixture.pem")
				if !tc.tls {
					if err := os.Unsetenv(name); err != nil {
						t.Fatal(err)
					}
				}
			}
			cfg, err := Load()
			if (err == nil) != tc.valid || (err == nil && cfg.UsageReportPilot != tc.enabled) {
				t.Fatalf("unexpected report switch: enabled=%v err=%v", cfg.UsageReportPilot, err)
			}
		})
	}
	if h, err := assemble(Config{Mode: "local-target", UsageReportPilot: true}); h != nil || err == nil {
		t.Fatal("programmatic report configuration bypassed the managed TLS gate")
	}
}

func TestManagedIssuer(t *testing.T) {
	for _, tc := range []struct {
		name, issuer string
		valid        bool
	}{
		{"public origin", remoteIdentityOrigin, true},
		{"missing", "", false},
		{"private loopback", "https://127.0.0.1", false},
		{"demo marker", "https://control-plane.local-demo.invalid", false},
		{"path", "https://identity.example.test/public", false},
		{"user info", "https://user@identity.example.test", false},
		{"not HTTPS", "http://identity.example.test", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issuer, err := managedIssuer(tc.issuer)
			if tc.valid != (err == nil) || (tc.valid && issuer != tc.issuer) ||
				(!tc.valid && issuer != "") {
				t.Fatal("unexpected issuer validation")
			}
		})
	}
}

func TestLocalAdminNavigationConfiguration(t *testing.T) {
	for _, tt := range []struct {
		environment, employee, revision string
		wantError                       bool
	}{
		{"production", "", "", false},
		{"production", "employee-42", "rev-1", true},
		{"local-managed", "employee-42", "", true},
		{"local-managed", " employee-42", "rev-1", true},
		{"local-managed", "employee-42", "rev-1", false},
	} {
		grant, err := localAdminNavigation("tenant-a", tt.environment, tt.employee, tt.revision)
		if (err != nil) != tt.wantError || err == nil && grant.Employee != tt.employee {
			t.Fatalf("unexpected configuration result for %+v: %+v %v", tt, grant, err)
		}
	}
}

func TestTaskIssuerLocalScope(t *testing.T) {
	const local = "https://127.0.0.1:18083"
	const public = remoteIdentityOrigin
	for _, tc := range []struct {
		name, issuer, origin, environment string
		valid                             bool
	}{
		{"local exact transport", local, local, "local-managed", true},
		{"IPv6 loopback", "https://[::1]:18443", "https://[::1]:18443", "local-managed", true},
		{"explicit default port", "https://127.0.0.1:443", "https://127.0.0.1:443", "local-managed", false},
		{"local different port", local, localTLSOrigin, "local-managed", false},
		{"nonloopback in local scope", public, public, "local-managed", false},
		{"loopback outside local scope", local, local, "production", false},
		{"public HTTPS in production", public, local, "production", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issuer, err := taskIssuer(tc.issuer, tc.origin, tc.environment)
			if (err == nil) != tc.valid || (tc.valid && issuer != tc.issuer) {
				t.Fatal("unexpected task issuer validation")
			}
		})
	}
}

func TestInvalidModeDoesNotFallBackToDemo(t *testing.T) {
	for _, mode := range []string{"", "task-bff"} {
		t.Run(mode, func(t *testing.T) {
			for _, role := range []string{"OWNER", "REVIEWER", "PUBLISHER"} {
				t.Setenv("CONTROL_"+role+"_TOKEN", "test-only-static-fixture-token-"+role)
			}
			if handler, err := assemble(Config{Mode: mode}); handler != nil || err == nil {
				t.Fatal("unsupported mode must not construct a demo handler")
			}
		})
	}
	// production 是已登记模式，但缺完整隔离配置时仍失败关闭，不回落演示夹具。
	t.Run("production", func(t *testing.T) {
		for _, role := range []string{"OWNER", "REVIEWER", "PUBLISHER"} {
			t.Setenv("CONTROL_"+role+"_TOKEN", "test-only-static-fixture-token-"+role)
		}
		if handler, err := assemble(Config{Mode: modeProduction}); handler != nil || err == nil ||
			codeOf(err) != specconst.CodeManagedConfigError {
			t.Fatal("production must not construct a demo handler without full configuration")
		}
	})
}

// CPH-07 台账的列数与条目数由设计文档冻结，避免遗漏或静默提级。
const (
	ledgerColumns    = 6
	ledgerEntryCount = 33
)

// changeArtifactPath 兼容归档前后位置；归档后静态台账仍复验归档制品。
func changeArtifactPath(name string) string {
	active := filepath.Join("..", "..", "..", "openspec", "changes",
		"dashu-control-panel-dev", name)
	if _, err := os.Stat(active); err == nil {
		return active
	}
	return filepath.Join("..", "..", "..", "openspec", "changes", "archive",
		"2026-12-30-dashu-control-panel-dev", name)
}

// 台账逐条含承接位置、默认阻断、责任域与证据类型，且无条目被提级或勾选。
func TestGateLedgerKeepsPendingEntries(t *testing.T) {
	raw, err := os.ReadFile(changeArtifactPath("design.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	start := strings.Index(text, "## 门禁台账（CPH-07")
	if start < 0 {
		t.Fatal("缺少 CPH-07 门禁台账")
	}
	section := text[start:]
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}
	for _, forbidden := range []string{"[x]", "已放行", "已验收", "已联签", "已冻结", "已部署"} {
		if strings.Contains(section, forbidden) {
			t.Fatal("台账出现提级或勾选", forbidden)
		}
	}
	seen := map[string]bool{}
	count := 0
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.Contains(line, "|---") {
			continue
		}
		parts := strings.Split(line, "|")
		cells := []string{}
		for _, part := range parts[1 : len(parts)-1] {
			cells = append(cells, strings.TrimSpace(part))
		}
		if len(cells) != ledgerColumns || cells[0] == "条目" {
			continue
		}
		count++
		t.Run(cells[0], func(t *testing.T) {
			for index, field := range []string{"承接位置", "默认阻断行为", "责任域", "所需证据类型"} {
				if cells[index+1] == "" {
					t.Fatal("台账条目缺少", field)
				}
			}
			if cells[ledgerColumns-1] != "`GATE_PENDING`" {
				t.Fatal("台账条目被提级", cells[0])
			}
		})
		if seen[cells[0]] {
			t.Fatal("台账条目重复", cells[0])
		}
		seen[cells[0]] = true
	}
	if count != ledgerEntryCount {
		t.Fatal("台账条目数量不符", count)
	}
	for _, id := range []string{
		"C-协议", "C-门禁", "J1", "J4", "D1", "D5", "CPDB-G1", "CPDB-G5",
		"Q1", "Q6", "M0", "M3", "P0-BG", "P0-LOCAL", "P1-MCP",
	} {
		if !seen[id] {
			t.Fatal("台账缺少条目", id)
		}
	}
	if !strings.Contains(section, "不替代联签、真实联验与上线门禁证据") {
		t.Fatal("未登记严格校验不作放行证据")
	}
}

// 交付证据台账登记制品、规格链接、目录口径与证据等级，受阻 Case 保持未勾选。
func TestDeliveryEvidenceLedgerKeepsBlockedCaseUnchecked(t *testing.T) {
	raw, err := os.ReadFile(changeArtifactPath("design.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	start := strings.Index(text, "## 交付证据台账（8.4）")
	if start < 0 {
		t.Fatal("缺少交付证据台账")
	}
	section := text[start:]
	for _, want := range []string{
		"dashu-control-panel-dev", "4/4", "specs/control-plane-auth-context/spec.md",
		"specs/control-plane-contract-api/spec.md", "specs/control-plane-command-orchestration/spec.md",
		"specs/control-plane-read-projection/spec.md", "specs/control-plane-downstream-adapters/spec.md",
		"specs/control-plane-host-assembly/spec.md", "103 路径／121 操作／9 分组",
		"115 项私有入口", "97 项", "24 项", "33 条", "openspec validate",
		"generate_control_protocol.py --check", "generate_target_runtime.py --check",
		"A 级静态证据", "B 级隔离证据", "C 级证据未取得", "8.5 精确阻塞登记",
	} {
		if !strings.Contains(section, want) {
			t.Fatal("交付证据台账缺少", want)
		}
	}
	for _, forbidden := range []string{"[x] 8.5", "C 级放行", "生产放行已通过"} {
		if strings.Contains(section, forbidden) {
			t.Fatal("交付证据台账出现越级结论", forbidden)
		}
	}
	tasks, err := os.ReadFile(changeArtifactPath("tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tasks), "- [ ] 8.5") {
		t.Fatal("受阻的权威环境联调 Case 被勾选")
	}
}

// 不引入架构框架，直接用导入解析阻止分层方向回退。
func TestLayerDependencies(t *testing.T) {
	const prefix = "github.com/dashu-ai-lab/dashu-control-panel/internal/"
	// platform 是不依赖任何业务层的共享常量叶包，各层只可读取常量与带码错误。
	allowed := map[string]map[string]bool{
		"domain":      {"domain": true, "platform": true},
		"application": {"domain": true, "application": true, "platform": true},
		"transport":   {"domain": true, "application": true, "transport": true, "platform": true},
		"infrastructure": {"domain": true, "application": true,
			"infrastructure": true, "platform": true},
	}
	for layer, dependencies := range allowed {
		root := filepath.Join("..", "..", "internal", layer)
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range file.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				if strings.HasPrefix(p, prefix) {
					target := strings.SplitN(strings.TrimPrefix(p, prefix), "/", 2)[0]
					if !dependencies[target] {
						t.Errorf("%s must not import %s", path, p)
					}
				} else if layer == "domain" || layer == "application" {
					if strings.Contains(strings.SplitN(p, "/", 2)[0], ".") ||
						strings.HasPrefix(p, "github.com/dashu-ai-lab/dashu-control-panel/") {
						t.Errorf("%s must not import external dependency %s", path, p)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
