package main

import (
	"net/url"
	"os"
	"strconv"
	"strings"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 配置边界与协议固定值集中登记，避免业务魔幻数字散落在装配代码中。
const (
	modeLocalDemo     = "local-demo"
	modeLocalTarget   = "local-target"
	modeIdentityPilot = "identity-pilot"
	modeTaskPilot     = "task-bff-pilot"
	modeProduction    = "production"
	publicAudience    = "control-plane-api"

	devTokenMinLength = 24
	minListenPort     = 1024
	maxListenPort     = 65535
	defaultListenPort = "8081"
	loopbackHost      = "127.0.0.1"
	localDemoTenant   = "local-demo"
	localDemoEnv      = "test"
	localDemoTeam     = "engineering"
)

// assemblyFault 让配置与装配的内部错误一律携带登记码与可安全展示的描述。
// 启动前校验失败按 500002 托管配置错误收敛，不自行占用未登记编号。
func assemblyFault(message string) error {
	return specconst.Fail(specconst.CodeManagedConfigError, message, nil)
}

// Config 是唯一组合根使用的启动配置，只保存模式、监听地址与显式试点开关。
type Config struct {
	Mode               string
	MockUnknownReceipt bool
	ResourceReadPilot  bool
	WorkflowDraftPilot bool
	UsageReportPilot   bool
	Scope              r.Scope
	Address            string
	DifyStudioURL      string
	TLSCertFile        string
	TLSKeyFile         string

	// production 分面只保存引用与基址，不保存秘密值、证书内容或令牌正文。
	Audience          string
	EnvironmentRef    string
	IdentityOrigin    string
	DependencyOrigins []string
	CAFile            string
	ClientCertFile    string
	ClientKeyFile     string
	SecretRefs        []string
	ActionAllowlist   []string
}

// Load 只从 CONTROL_ 前缀环境变量读取配置，并立即执行静态校验，不监听也不调用外部依赖。
func Load() (Config, error) {
	c := Config{
		Mode:    os.Getenv("CONTROL_MODE"),
		Scope:   r.Scope{Tenant: localDemoTenant, Environment: localDemoEnv, Team: localDemoTeam},
		Address: loopbackHost + ":" + defaultListenPort,
	}
	if value, ok := os.LookupEnv("CONTROL_MOCK_UNKNOWN_RECEIPT"); ok {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, assemblyFault("CONTROL_MOCK_UNKNOWN_RECEIPT must be a boolean")
		}
		c.MockUnknownReceipt = enabled
	}
	if port := os.Getenv("CONTROL_LISTEN_PORT"); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < minListenPort || n > maxListenPort {
			return Config{}, assemblyFault("CONTROL_LISTEN_PORT must be " +
				strconv.Itoa(minListenPort) + "–" + strconv.Itoa(maxListenPort))
		}
		c.Address = loopbackHost + ":" + strconv.Itoa(n)
	}
	c.TLSCertFile, c.TLSKeyFile = os.Getenv("CONTROL_LOCAL_TLS_CERT_FILE"), os.Getenv("CONTROL_LOCAL_TLS_KEY_FILE")
	c.DifyStudioURL = strings.TrimSpace(os.Getenv("CONTROL_DIFY_STUDIO_URL"))
	if err := readPilotSwitches(&c); err != nil {
		return Config{}, err
	}
	readProductionFacets(&c)
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// readPilotSwitches 把三个试点开关收敛为显式 0/1，默认全部关闭。
func readPilotSwitches(c *Config) error {
	for _, item := range []struct {
		name    string
		enabled *bool
	}{
		{"CONTROL_RESOURCE_READ_PILOT", &c.ResourceReadPilot},
		{"CONTROL_WORKFLOW_DRAFT_PILOT", &c.WorkflowDraftPilot},
		{"CONTROL_USAGE_REPORT_PILOT", &c.UsageReportPilot},
	} {
		switch os.Getenv(item.name) {
		case "", "0":
		case "1":
			*item.enabled = true
		default:
			return assemblyFault(item.name + " must be 0 or 1")
		}
	}
	return nil
}

// csvRefs 只接受逗号分隔的非空标识符或基址，拒绝等号与内嵌空白。
func csvRefs(raw string) []string {
	out := []string{}
	for _, item := range strings.Split(raw, ",") {
		value := strings.TrimSpace(item)
		if value != "" && !strings.ContainsAny(value, "= \t\r\n") {
			out = append(out, value)
		}
	}
	return out
}

// readProductionFacets 只读取引用与基址，不触碰秘密值、证书内容或令牌正文。
func readProductionFacets(c *Config) {
	if c.Mode != modeProduction {
		return
	}
	c.Audience = strings.TrimSpace(os.Getenv("CONTROL_AUDIENCE"))
	c.EnvironmentRef = strings.TrimSpace(os.Getenv("CONTROL_ENVIRONMENT_REF"))
	c.IdentityOrigin = strings.TrimSpace(os.Getenv("CONTROL_IDENTITY_ORIGIN"))
	c.DependencyOrigins = csvRefs(os.Getenv("CONTROL_DEPENDENCY_ORIGINS"))
	c.CAFile = os.Getenv("CONTROL_TLS_CA_FILE")
	c.ClientCertFile = os.Getenv("CONTROL_TLS_CLIENT_CERT_FILE")
	c.ClientKeyFile = os.Getenv("CONTROL_TLS_CLIENT_KEY_FILE")
	c.SecretRefs = csvRefs(os.Getenv("CONTROL_SECRET_REFS"))
	c.ActionAllowlist = csvRefs(os.Getenv("CONTROL_ACTION_ALLOWLIST"))
}

// httpsOrigin 只接受不含凭据、查询或片段的规范 HTTPS 基址。
func httpsOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
		u.RawQuery == "" && u.Fragment == "" && raw == "https://"+u.Host
}

func validateAllowlist(actions []string) error {
	if len(actions) == 0 {
		return assemblyFault("production requires a per-action allowlist")
	}
	seen := map[string]bool{}
	for _, action := range actions {
		if seen[action] {
			return assemblyFault("production requires unique per-action allowlist entries")
		}
		seen[action] = true
	}
	return nil
}

// validateProduction 逐项校验受众、环境、真实依赖基址、CA／客户端证书、
// 秘密引用与逐动作白名单；缺项即拒绝启动，不回落演示夹具或试点适配器。
func (c Config) validateProduction() error {
	if c.Mode != modeProduction {
		return nil
	}
	if c.MockUnknownReceipt || c.ResourceReadPilot || c.WorkflowDraftPilot ||
		c.UsageReportPilot || c.TLSCertFile != "" || c.TLSKeyFile != "" || c.DifyStudioURL != "" {
		return assemblyFault("production must not enable local fixtures or pilot switches")
	}
	if c.Audience == "" || c.Audience == publicAudience {
		return assemblyFault("production requires a distinct service audience")
	}
	if c.EnvironmentRef == "" || c.EnvironmentRef == localDemoEnv ||
		c.EnvironmentRef == "local-managed" {
		return assemblyFault("production requires a real environment reference")
	}
	if !httpsOrigin(c.IdentityOrigin) {
		return assemblyFault("production requires an HTTPS Identity origin")
	}
	if len(c.DependencyOrigins) == 0 {
		return assemblyFault("production requires real domain dependency origins")
	}
	seen := map[string]bool{}
	for _, origin := range c.DependencyOrigins {
		if !httpsOrigin(origin) || seen[origin] || origin == c.IdentityOrigin {
			return assemblyFault("production requires distinct HTTPS domain dependency origins")
		}
		seen[origin] = true
	}
	if c.CAFile == "" || c.ClientCertFile == "" || c.ClientKeyFile == "" {
		return assemblyFault("production requires a CA file and a client certificate/key pair")
	}
	if len(c.SecretRefs) == 0 {
		return assemblyFault("production requires secret references, never secret values")
	}
	return validateAllowlist(c.ActionAllowlist)
}

// Validate 在启动前静态校验模式、数据库红线、TLS、试点隔离与生产分面；缺项一律失败关闭。
func (c Config) Validate() error {
	if c.Mode != modeLocalDemo && c.Mode != modeLocalTarget &&
		c.Mode != modeIdentityPilot && c.Mode != modeTaskPilot && c.Mode != modeProduction {
		return assemblyFault("only explicit local, pilot or production CONTROL_MODE is supported")
	}
	if _, ok := os.LookupEnv("CONTROL_DATABASE_URL"); ok {
		return assemblyFault("remove CONTROL_DATABASE_URL: the control plane never connects to databases")
	}
	if err := c.validateTLS(); err != nil {
		return err
	}
	if err := c.validatePilots(); err != nil {
		return err
	}
	if err := c.validateProduction(); err != nil {
		return err
	}
	return validateStudioURL(c.DifyStudioURL)
}

// validateTLS 要求本地证书成对出现，且只允许隔离的受管 loopback 试点。
func (c Config) validateTLS() error {
	certSet, keySet := c.TLSCertFile != "", c.TLSKeyFile != ""
	if !certSet && !keySet {
		return nil
	}
	if c.TLSCertFile == "" || c.TLSKeyFile == "" ||
		(c.Mode != modeIdentityPilot && c.Mode != modeTaskPilot) ||
		os.Getenv("CONTROL_IDENTITY_ENVIRONMENT_REF") != "local-managed" ||
		!localIssuerOrigin(os.Getenv("CONTROL_IDENTITY_ORIGIN")) {
		return assemblyFault("local TLS requires both certificate files and " +
			"a local-managed loopback managed pilot")
	}
	return nil
}

// validatePilots 拒绝以程序化配置绕过显式开关与证书隔离的装配。
func (c Config) validatePilots() error {
	if !c.ResourceReadPilot && !c.WorkflowDraftPilot && !c.UsageReportPilot {
		return nil
	}
	if !localManagedTLSPilotAllowed(c) {
		return assemblyFault("pilots require a local-managed HTTPS identity or task profile")
	}
	return nil
}

// validateStudioURL 只接受不含凭据、查询或片段的 HTTPS 或显式 loopback HTTP 地址。
func validateStudioURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return assemblyFault("CONTROL_DIFY_STUDIO_URL must be HTTPS or an explicit loopback HTTP URL")
	}
	loopback := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return assemblyFault("CONTROL_DIFY_STUDIO_URL must be HTTPS or an explicit loopback HTTP URL")
	}
	return nil
}

// Auth 只为本地夹具构造静态开发凭据，生产装配 MUST NOT 调用该方法。
func (c Config) Auth() (*demo.StaticAuth, error) {
	tokens := map[string]r.Actor{}
	for _, role := range []string{"owner", "reviewer", "publisher"} {
		token := os.Getenv("CONTROL_" + strings.ToUpper(role) + "_TOKEN")
		if len(token) < devTokenMinLength {
			return nil, assemblyFault("each development role requires a separate token of at least " +
				strconv.Itoa(devTokenMinLength) + " characters")
		}
		if _, exists := tokens[token]; exists {
			return nil, assemblyFault("development role tokens must differ")
		}
		tokens[token] = r.Actor{Scope: c.Scope, ID: "demo-" + role, Role: role}
	}
	if err := readEmployeeTokens(c, tokens); err != nil {
		return nil, err
	}
	return demo.NewAuth(tokens), nil
}

// readEmployeeTokens 补充可选的员工夹具凭据，并继续拒绝重复或过短的令牌。
func readEmployeeTokens(c Config, tokens map[string]r.Actor) error {
	for _, name := range []string{"employee", "employee_2", "reviewer_2"} {
		token := os.Getenv("CONTROL_" + strings.ToUpper(name) + "_TOKEN")
		if token == "" {
			continue
		}
		if len(token) < devTokenMinLength {
			return assemblyFault("employee development token must be at least " +
				strconv.Itoa(devTokenMinLength) + " characters")
		}
		if _, exists := tokens[token]; exists {
			return assemblyFault("development role tokens must differ")
		}
		role := "employee"
		if name == "reviewer_2" {
			role = "reviewer"
		}
		tokens[token] = r.Actor{Scope: c.Scope, ID: "demo-" + name, Role: role}
	}
	return nil
}
