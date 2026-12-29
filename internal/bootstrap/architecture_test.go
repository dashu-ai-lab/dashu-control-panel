package bootstrap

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
)

// A standard-library-only dependency graph is intentional for the control API.
// Explicit review is required before adopting any additional transport dependency.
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
		if strings.HasPrefix(path, "database/sql") || (!standard && !strings.HasPrefix(path, "control-plane-api/")) || strings.Contains(path, "/persistence/") || strings.HasSuffix(path, "/migrations") {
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
		{"complete", "identity-pilot", "local-managed", "https://127.0.0.1:18443", "cert.pem", "key.pem", true},
		{"task pilot", "task-bff-pilot", "local-managed", "https://127.0.0.1:18443", "cert.pem", "key.pem", true},
		{"remote task pilot", "task-bff-pilot", "production", "https://127.0.0.1:18443", "cert.pem", "key.pem", false},
		{"missing key", "identity-pilot", "local-managed", "https://127.0.0.1:18443", "cert.pem", "", false},
		{"wrong scope", "identity-pilot", "production", "https://127.0.0.1:18443", "cert.pem", "key.pem", false},
		{"remote Identity", "identity-pilot", "local-managed", "https://identity.example.test", "cert.pem", "key.pem", false},
		{"wrong mode", "local-demo", "local-managed", "https://127.0.0.1:18443", "cert.pem", "key.pem", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CONTROL_MODE", tc.mode)
			t.Setenv("CONTROL_IDENTITY_ENVIRONMENT_REF", tc.environment)
			t.Setenv("CONTROL_IDENTITY_ORIGIN", tc.origin)
			t.Setenv("CONTROL_LOCAL_TLS_CERT_FILE", tc.cert)
			t.Setenv("CONTROL_LOCAL_TLS_KEY_FILE", tc.key)
			cfg, err := Load()
			if (err == nil) != tc.valid || tc.valid && (cfg.TLSCertFile != tc.cert || cfg.TLSKeyFile != tc.key) {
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
			t.Setenv("CONTROL_IDENTITY_ORIGIN", "https://127.0.0.1:18443")
			for key, value := range map[string]string{"CONTROL_LOCAL_TLS_CERT_FILE": tc.cert, "CONTROL_LOCAL_TLS_KEY_FILE": tc.key} {
				t.Setenv(key, value)
				if value == "" {
					if err := os.Unsetenv(key); err != nil {
						t.Fatal(err)
					}
				}
			}
			cfg, err := Load()
			if (err == nil) != tc.valid || (err == nil && cfg.ResourceReadPilot != tc.enabled) {
				t.Fatalf("unexpected catalog switch result: enabled=%v err=%v", cfg.ResourceReadPilot, err)
			}
		})
	}
	if h, err := API(Config{Mode: "local-target", ResourceReadPilot: true}); h != nil || err == nil {
		t.Fatal("programmatic config bypassed the managed TLS gate")
	}
}

func TestUsageReportPilotRequiresExplicitManagedTLS(t *testing.T) {
	for _, tc := range []struct {
		name, mode, flag, env, origin string
		tls, valid, enabled           bool
	}{
		{"默认关闭", "identity-pilot", "", "local-managed", "https://127.0.0.1:18443", false, true, false},
		{"独立报表", "identity-pilot", "1", "local-managed", "https://127.0.0.1:18443", true, true, true},
		{"任务共存", "task-bff-pilot", "1", "local-managed", "https://127.0.0.1:18443", true, true, true},
		{"禁止明文", "identity-pilot", "1", "local-managed", "https://127.0.0.1:18443", false, false, false},
		{"禁止模拟", "local-target", "1", "local-managed", "https://127.0.0.1:18443", false, false, false},
		{"禁止远端", "identity-pilot", "1", "local-managed", "https://identity.example.test", true, false, false},
		{"禁止生产", "identity-pilot", "1", "production", "https://127.0.0.1:18443", true, false, false},
		{"非法开关", "identity-pilot", "yes", "local-managed", "https://127.0.0.1:18443", false, false, false},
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
	if h, err := API(Config{Mode: "local-target", UsageReportPilot: true}); h != nil || err == nil {
		t.Fatal("programmatic report configuration bypassed the managed TLS gate")
	}
}

func TestManagedIssuer(t *testing.T) {
	for _, tc := range []struct {
		name, issuer string
		valid        bool
	}{
		{"public origin", "https://identity.example.test", true},
		{"missing", "", false},
		{"private loopback", "https://127.0.0.1", false},
		{"demo marker", "https://control-plane.local-demo.invalid", false},
		{"path", "https://identity.example.test/public", false},
		{"user info", "https://user@identity.example.test", false},
		{"not HTTPS", "http://identity.example.test", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issuer, err := managedIssuer(tc.issuer)
			if tc.valid != (err == nil) || (tc.valid && issuer != tc.issuer) || (!tc.valid && issuer != "") {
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
	const public = "https://identity.example.test"
	for _, tc := range []struct {
		name, issuer, origin, environment string
		valid                             bool
	}{
		{"local exact transport", local, local, "local-managed", true},
		{"IPv6 loopback", "https://[::1]:18443", "https://[::1]:18443", "local-managed", true},
		{"explicit default port", "https://127.0.0.1:443", "https://127.0.0.1:443", "local-managed", false},
		{"local different port", local, "https://127.0.0.1:18443", "local-managed", false},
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
	for _, mode := range []string{"", "production", "task-bff"} {
		t.Run(mode, func(t *testing.T) {
			for _, role := range []string{"OWNER", "REVIEWER", "PUBLISHER"} {
				t.Setenv("CONTROL_"+role+"_TOKEN", "test-only-static-fixture-token-"+role)
			}
			if handler, err := API(Config{Mode: mode}); handler != nil || err == nil {
				t.Fatal("unsupported mode must not construct a demo handler")
			}
		})
	}
}

// Prevent dependency direction regressions without requiring any architectural framework.
func TestLayerDependencies(t *testing.T) {
	const prefix = "control-plane-api/internal/"
	allowed := map[string]map[string]bool{
		"domain":         {"domain": true},
		"application":    {"domain": true, "application": true},
		"transport":      {"domain": true, "application": true, "transport": true},
		"infrastructure": {"domain": true, "application": true, "infrastructure": true},
	}
	for layer, dependencies := range allowed {
		root := filepath.Join("..", layer)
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
					if strings.Contains(strings.SplitN(p, "/", 2)[0], ".") || strings.HasPrefix(p, "control-plane-api/") {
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
