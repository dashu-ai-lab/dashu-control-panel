// 表驱动核对校验分面不监听、production 配置缺项被拒且不回落演示模式。
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

func TestCheckModeAcceptsOnlyDeclaredFacets(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
		fail bool
	}{
		{"默认启动", nil, "", false},
		{"仅校验配置", []string{flagCheckConfig}, flagCheckConfig, false},
		{"仅校验装配", []string{flagCheckAssembly}, flagCheckAssembly, false},
		{"未知参数", []string{"--check-all"}, "", true},
		{"两个分面", []string{flagCheckConfig, flagCheckAssembly}, "", true},
		{"附带额外参数", []string{flagCheckConfig, "-v"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkMode(tc.args)
			if (err != nil) != tc.fail || got != tc.want {
				t.Fatal("分面参数判定不符", got, err)
			}
			if err != nil && codeOf(err) != specconst.CodeManagedConfigError {
				t.Fatal("非法分面未登记为托管配置错误", err)
			}
		})
	}
}

func productionConfig() Config {
	return Config{
		Mode: modeProduction,
		Scope: r.Scope{Tenant: localDemoTenant, Environment: localDemoEnv,
			Team: localDemoTeam},
		Address:           loopbackHost + ":" + defaultListenPort,
		Audience:          "control-plane-production",
		EnvironmentRef:    "production",
		IdentityOrigin:    "https://login.dashu-ai.yoodo.live",
		DependencyOrigins: []string{"https://catalog.dashu-ai.yoodo.live"},
		CAFile:            "ca.pem",
		ClientCertFile:    "client.pem",
		ClientKeyFile:     "client.key",
		SecretRefs:        []string{"CONTROL_IDENTITY_SECRET_REF"},
		ActionAllowlist:   []string{"resource:read", "resource:write"},
	}
}

func TestProductionFacetsRejectMissingConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Config)
		fail   bool
	}{
		{"完整配置", nil, false},
		{"缺独立受众", func(c *Config) { c.Audience = "" }, true},
		{"受众与公开相同", func(c *Config) { c.Audience = publicAudience }, true},
		{"缺真实环境", func(c *Config) { c.EnvironmentRef = "" }, true},
		{"环境仍是本机夹具", func(c *Config) { c.EnvironmentRef = localDemoEnv }, true},
		{"缺 Identity 基址", func(c *Config) { c.IdentityOrigin = "" }, true},
		{"非 HTTPS 基址", func(c *Config) {
			c.IdentityOrigin = "http://identity.example.test"
		}, true},
		{"缺领域依赖基址", func(c *Config) { c.DependencyOrigins = nil }, true},
		{"依赖基址重复", func(c *Config) {
			c.DependencyOrigins = []string{"https://catalog.dashu-ai.yoodo.live",
				"https://catalog.dashu-ai.yoodo.live"}
		}, true},
		{"缺 CA 文件", func(c *Config) { c.CAFile = "" }, true},
		{"缺客户端证书", func(c *Config) { c.ClientCertFile = "" }, true},
		{"缺客户端密钥", func(c *Config) { c.ClientKeyFile = "" }, true},
		{"缺秘密引用", func(c *Config) { c.SecretRefs = nil }, true},
		{"缺逐动作白名单", func(c *Config) { c.ActionAllowlist = nil }, true},
		{"白名单重复", func(c *Config) {
			c.ActionAllowlist = []string{"resource:read", "resource:read"}
		}, true},
		{"混入本地试点开关", func(c *Config) { c.ResourceReadPilot = true }, true},
		{"混入演示夹具", func(c *Config) { c.MockUnknownReceipt = true }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := productionConfig()
			if tc.mutate != nil {
				tc.mutate(&c)
			}
			err := c.Validate()
			if (err != nil) != tc.fail {
				t.Fatal("生产分面判定不符", err)
			}
			if err != nil && codeOf(err) != specconst.CodeManagedConfigError {
				t.Fatal("缺项未登记为 500002 托管配置问题", err)
			}
		})
	}
}

func setProductionEnv(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"CONTROL_MODE":                 "production",
		"CONTROL_AUDIENCE":             "control-plane-production",
		"CONTROL_ENVIRONMENT_REF":      "production",
		"CONTROL_IDENTITY_ORIGIN":      "https://login.dashu-ai.yoodo.live",
		"CONTROL_DEPENDENCY_ORIGINS":   "https://catalog.dashu-ai.yoodo.live",
		"CONTROL_TLS_CA_FILE":          "ca.pem",
		"CONTROL_TLS_CLIENT_CERT_FILE": "client.pem",
		"CONTROL_TLS_CLIENT_KEY_FILE":  "client.key",
		"CONTROL_SECRET_REFS":          "CONTROL_IDENTITY_SECRET_REF",
		"CONTROL_ACTION_ALLOWLIST":     "resource:read,resource:write",
	} {
		t.Setenv(key, value)
	}
}

func TestLoadRejectsProductionConfigWithoutFacets(t *testing.T) {
	for _, tc := range []struct {
		name, key, value string
		fail             bool
	}{
		{"完整环境分面", "", "", false},
		{"缺受众", "CONTROL_AUDIENCE", "", true},
		{"缺依赖基址", "CONTROL_DEPENDENCY_ORIGINS", "", true},
		{"缺客户端证书", "CONTROL_TLS_CLIENT_CERT_FILE", "", true},
		{"缺逐动作白名单", "CONTROL_ACTION_ALLOWLIST", "", true},
		{"秘密值不得直接写入引用", "CONTROL_SECRET_REFS", "secret=abc", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setProductionEnv(t)
			if tc.key != "" {
				t.Setenv(tc.key, tc.value)
			}
			_, err := Load()
			if (err != nil) != tc.fail {
				t.Fatal("启动校验分面判定不符", err)
			}
			if err != nil && codeOf(err) != specconst.CodeManagedConfigError {
				t.Fatal("缺项未登记为 500002", err)
			}
		})
	}
}

// 批准基域与 §11.1 登记的 12 个核心部署单元服务标识；地址本身仍按环境配置。
const approvedBaseDomain = ".dashu-ai.yoodo.live"

var registeredServiceLabels = []string{
	"control", "login", "task", "catalog", "workflow-definition", "workflow-engine",
	"harness-worker", "metering", "integration", "knowledge", "rd", "artifact",
}

// TestProductionOriginsUseRegisteredServiceLabels 静态复验生产基址不沿用历史术语或未登记标识。
func TestProductionOriginsUseRegisteredServiceLabels(t *testing.T) {
	setProductionEnv(t)
	c := productionConfig()
	origins := []string{c.IdentityOrigin, os.Getenv("CONTROL_IDENTITY_ORIGIN")}
	origins = append(origins, c.DependencyOrigins...)
	origins = append(origins, strings.Split(os.Getenv("CONTROL_DEPENDENCY_ORIGINS"), ",")...)
	for _, raw := range origins {
		t.Run(raw, func(t *testing.T) {
			u, err := url.Parse(raw)
			if err != nil || u.Scheme != "https" || raw != "https://"+u.Host ||
				!strings.HasSuffix(u.Hostname(), approvedBaseDomain) {
				t.Fatal("生产基址不是批准基域下的规范 HTTPS 源", raw)
			}
			label := strings.TrimSuffix(u.Hostname(), approvedBaseDomain)
			if !slices.Contains(registeredServiceLabels, label) {
				t.Fatal("生产基址使用未登记服务标识", raw)
			}
		})
	}
}

func TestCheckFacetsDoNotListen(t *testing.T) {
	for _, flag := range []string{flagCheckConfig, flagCheckAssembly} {
		t.Run(flag, func(t *testing.T) {
			cmd := exec.Command("go", "run", "./cmd/control-plane-api", flag)
			cmd.Dir = filepath.Join("..", "..")
			cmd.Env = append(os.Environ(),
				"CONTROL_MODE=local-demo",
				"CONTROL_OWNER_TOKEN=test-only-owner-token-00000001",
				"CONTROL_REVIEWER_TOKEN=test-only-reviewer-token-00000001",
				"CONTROL_PUBLISHER_TOKEN=test-only-publisher-token-0000001",
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatal(err, string(out))
			}
			text := string(out)
			if !strings.Contains(text, strings.TrimPrefix(flag, "--")+" OK") ||
				strings.Contains(text, "LOCAL ONLY") {
				t.Fatal("校验分面启动了监听或未复用安全装配", text)
			}
		})
	}
}

// productionTLSFiles 生成本次测试专用的临时自签凭据，不写入真实 CA 或客户端密钥。
func productionTLSFiles(t *testing.T, c *Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-only-production"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	// 固定文件名写在已存在的包目录：隔离环境不允许测试进程写新建目录。
	const prefix = "test-only-production-tls-"
	files := map[string][]byte{
		prefix + "ca.txt": certPEM, prefix + "client.txt": certPEM, prefix + "key.txt": keyPEM,
	}
	for name, body := range files {
		if err := os.WriteFile(name, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for name := range files {
			_ = os.Remove(name)
		}
	})
	abs, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	c.CAFile = filepath.Join(abs, prefix+"ca.txt")
	c.ClientCertFile = filepath.Join(abs, prefix+"client.txt")
	c.ClientKeyFile = filepath.Join(abs, prefix+"key.txt")
}

// productionAssemblySource 截取生产装配函数正文，供静态门禁单独复验。
func productionAssemblySource(text string) (string, bool) {
	start := strings.Index(text, "func assembleProduction(")
	if start < 0 {
		return "", false
	}
	rest := text[start:]
	if end := strings.Index(rest, "\nfunc "); end >= 0 {
		return rest[:end], true
	}
	return rest, true
}

// 完整配置的校验分面不监听；生产装配不含夹具、静态凭据或试点适配器，且失败关闭。
func TestProductionAssemblyFailsClosed(t *testing.T) {
	c := productionConfig()
	productionTLSFiles(t, &c)
	if err := c.Validate(); err != nil {
		t.Fatal("完整生产配置未通过静态校验", err)
	}
	raw, err := os.ReadFile("wiring.go")
	if err != nil {
		t.Fatal(err)
	}
	body, ok := productionAssemblySource(string(raw))
	if !ok {
		t.Fatal("缺少生产装配分支")
	}
	for _, marker := range []string{
		"demo.NewPanel", "targetdemo.New", "c.Auth()", "demo.NewAuth",
		"NewIdentityPilotWithAdminNavigation", "NewResourceReadPilot",
		"NewUsageReadPilot", "NewWorkflowDraftPilot", "identityclient.New",
		"CONTROL_OWNER_TOKEN",
	} {
		if strings.Contains(body, marker) {
			t.Fatal("生产装配混入夹具、静态凭据或试点适配器", marker)
		}
	}
	for _, want := range []string{
		"c.Validate()", "httpclient.NewDomainRegistry", "authn.NewDesktop",
		"httpapi.NewProductionTarget",
	} {
		if !strings.Contains(body, want) {
			t.Fatal("生产装配缺少真实依赖校验或失败关闭构造", want)
		}
	}
	h, err := assemble(c)
	if err != nil {
		t.Fatal("完整生产配置未通过装配分面", err)
	}
	for _, tc := range []struct{ name, path, want string }{
		{"健康检查标注生产模式", "/healthz", `"mode":"production"`},
		{"公开环境读取依赖未接线", "/api/v2/environment", `"code":503003`},
		{"私有目录身份权威未接线", "/api/v2/roles", `"code":503002`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := httptest.NewRequest(http.MethodGet, tc.path, nil)
			q.Header.Set("X-Request-ID", "production-check")
			q.Header.Set("Authorization", "Bearer test-only-production-token")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, q)
			if !strings.Contains(w.Body.String(), tc.want) {
				t.Fatal("生产装配未失败关闭", tc.want, w.Code, w.Body.String())
			}
		})
	}
}

// 完整生产配置的 --check-config／--check-assembly 只校验不监听。
func TestProductionFacetsDoNotListen(t *testing.T) {
	c := productionConfig()
	productionTLSFiles(t, &c)
	setProductionEnv(t)
	t.Setenv("CONTROL_TLS_CA_FILE", c.CAFile)
	t.Setenv("CONTROL_TLS_CLIENT_CERT_FILE", c.ClientCertFile)
	t.Setenv("CONTROL_TLS_CLIENT_KEY_FILE", c.ClientKeyFile)
	for _, flag := range []string{flagCheckConfig, flagCheckAssembly} {
		t.Run(flag, func(t *testing.T) {
			cmd := exec.Command("go", "run", "./cmd/control-plane-api", flag)
			cmd.Dir = filepath.Join("..", "..")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatal(err, string(out))
			}
			text := string(out)
			if !strings.Contains(text, strings.TrimPrefix(flag, "--")+" OK") ||
				strings.Contains(text, "LOCAL ONLY") {
				t.Fatal("生产校验分面启动了监听或未复用安全装配", text)
			}
		})
	}
}

// 缺证据的生产放行逐项阻断并精确登记阻塞项；模式可用不等于目标缺口提级。
func TestProductionReleaseBlockersArePreciselyRegistered(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		mutate     func(*Config)
	}{
		{"缺独立受众", "distinct service audience", func(c *Config) { c.Audience = "" }},
		{"缺真实环境", "real environment reference", func(c *Config) { c.EnvironmentRef = "" }},
		{"缺 Identity 基址", "HTTPS Identity origin", func(c *Config) { c.IdentityOrigin = "" }},
		{"缺领域依赖基址", "real domain dependency origins", func(c *Config) {
			c.DependencyOrigins = nil
		}},
		{"缺 CA 文件", "CA file and a client certificate/key pair", func(c *Config) { c.CAFile = "" }},
		{"缺秘密引用", "secret references, never secret values", func(c *Config) {
			c.SecretRefs = nil
		}},
		{"缺逐动作白名单", "per-action allowlist", func(c *Config) { c.ActionAllowlist = nil }},
		{"混入演示夹具", "must not enable local fixtures", func(c *Config) {
			c.MockUnknownReceipt = true
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := productionConfig()
			tc.mutate(&c)
			err := c.Validate()
			code, message, ok := specconst.CodeOf(err)
			if !ok || code != specconst.CodeManagedConfigError || message == "" ||
				!strings.Contains(err.Error(), tc.want) {
				t.Fatal("缺证据放行未精确登记阻塞项", err)
			}
		})
	}
	// 完整装配分面通过后，97/24 项目标标注仍是目标状态，不因静态校验提级。
	if err := productionConfig().Validate(); err != nil {
		t.Fatal("完整生产分面未通过静态校验", err)
	}
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]int{}
	for _, e := range catalog.Entries() {
		states[e.Implementation]++
	}
	if states[target.StatusDownstreamGap] != 97 || states[target.StatusAdapterVerify] != 24 ||
		len(states) != 2 {
		t.Fatal("目标缺口状态被提级或改写", states)
	}
}

func codeOf(err error) int {
	if err == nil {
		return 0
	}
	code, _, _ := specconst.CodeOf(err)
	return code
}
