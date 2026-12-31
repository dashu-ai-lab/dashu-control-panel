package main

import (
	"bytes"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	w "github.com/dashu-ai-lab/dashu-control-panel/internal/application/work"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/authn"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/httpclient"
	identityclient "github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/identity"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/targetdemo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/httppolicy"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/logging"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/tracing"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

// 端口、DNS 与标识符上界集中登记，避免业务魔幻数字散落在装配代码中。
const (
	defaultHTTPSPort           = 443
	maxIssuerDNSHostLength     = 253
	maxAdminNavigationIDLength = 128
	productionIdentityDomain   = "dashu-identity"
)

var issuerDNS = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

func managedIssuer(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err == nil && u != nil {
		host := u.Hostname()
		if raw == "https://"+host && len(host) <= maxIssuerDNSHostLength &&
			issuerDNS.MatchString(host) && !strings.HasSuffix(host, ".localhost") &&
			!strings.HasSuffix(host, ".invalid") {
			return raw, nil
		}
	}
	return "", assemblyFault("task pilot requires CONTROL_IDENTITY_PUBLIC_ISSUER as a canonical HTTPS DNS origin")
}

func taskIssuer(raw, transport, environment string) (string, error) {
	if environment != "local-managed" {
		return managedIssuer(raw)
	}
	// 仅隔离的本地档位允许签发端点与双向 TLS 校验端点完全一致。
	if raw == transport && localIssuerOrigin(raw) {
		return raw, nil
	}
	return "", assemblyFault("local-managed task pilot requires an identical loopback HTTPS " +
		"issuer and Identity transport")
}

func localIssuerOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || raw != "https://"+u.Host {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" {
		return false
	}
	// 与桌面端 URL 序列化保持一致：拒绝显式默认端口与非规范 IP 写法。
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		return err == nil && n != 0 && n != defaultHTTPSPort &&
			u.Host == net.JoinHostPort(ip.String(), strconv.FormatUint(n, 10))
	}
	if ip.Is6() {
		return u.Host == "["+ip.String()+"]"
	}
	return u.Host == ip.String()
}

var adminNavigationID = regexp.MustCompile("^[A-Za-z0-9_.:-]{1," +
	strconv.Itoa(maxAdminNavigationIDLength) + "}$")

func localAdminNavigation(tenant, environment, employee, revision string) (httpapi.AdminNavigation, error) {
	if employee == "" && revision == "" {
		return httpapi.AdminNavigation{}, nil
	}
	if environment != "local-managed" || !adminNavigationID.MatchString(tenant) ||
		!adminNavigationID.MatchString(employee) || !adminNavigationID.MatchString(revision) {
		return httpapi.AdminNavigation{}, assemblyFault("local admin navigation requires local-managed, " +
			"a verified employee ID and a policy revision")
	}
	return httpapi.AdminNavigation{
		Tenant: tenant, Environment: environment, Employee: employee, Revision: revision,
	}, nil
}

func localManagedTLSPilotAllowed(c Config) bool {
	return (c.Mode == modeIdentityPilot || c.Mode == modeTaskPilot) &&
		c.TLSCertFile != "" && c.TLSKeyFile != "" &&
		os.Getenv("CONTROL_IDENTITY_ENVIRONMENT_REF") == "local-managed" &&
		localIssuerOrigin(os.Getenv("CONTROL_IDENTITY_ORIGIN"))
}

func sameClientCertificate(a, b tls.Certificate) bool {
	return len(a.Certificate) > 0 && len(b.Certificate) > 0 && bytes.Equal(a.Certificate[0], b.Certificate[0])
}

func managedTaskAPI(client *identityclient.Client, origin, environment string,
	admin httpapi.AdminNavigation, catalogCert, draftCert tls.Certificate) (http.Handler, error) {
	ca, err := os.ReadFile(os.Getenv("CONTROL_GOVERNANCE_CA_FILE"))
	if err != nil {
		return nil, assemblyFault("task pilot requires a trusted Governance CA file")
	}
	// 治理域对 BFF 的认证与 Identity、桌面端凭据相互独立。
	certificate, err := tls.LoadX509KeyPair(
		os.Getenv("CONTROL_GOVERNANCE_CLIENT_CERT_FILE"), os.Getenv("CONTROL_GOVERNANCE_CLIENT_KEY_FILE"),
	)
	if err != nil {
		return nil, assemblyFault("task pilot requires a Governance client certificate and key")
	}
	if sameClientCertificate(certificate, catalogCert) {
		return nil, assemblyFault("resource read pilot must not reuse the task Governance client certificate")
	}
	if sameClientCertificate(certificate, draftCert) {
		return nil, assemblyFault("workflow draft pilot must not reuse the task Governance client certificate")
	}
	ports, err := httpclient.NewManagedTaskPilotPorts(
		os.Getenv("CONTROL_GOVERNANCE_ORIGIN"), ca, certificate, client,
	)
	if err != nil {
		return nil, err
	}
	// 隔离本地档位之外，对外签发的 issuer 仍必须是 DNS 源。
	issuer, err := taskIssuer(os.Getenv("CONTROL_IDENTITY_PUBLIC_ISSUER"), origin, environment)
	if err != nil {
		return nil, err
	}
	env := httpapi.Environment{
		Ref: environment, Issuer: issuer, Audience: "control-plane-api", APIVersions: []string{"v2"},
	}
	return httpapi.NewManagedTaskPilotWithAdminNavigation(client, env, ports, admin)
}

// WithIdentityUsageReports 用同一个大树 Identity 客户端验证会话并换取报表委托。
// 此显式装配不启用默认监听器上的生产报表；上游与双向 TLS 配置仍由部署注入。
func WithIdentityUsageReports(base http.Handler, client *identityclient.Client, origin string,
	ca []byte, cert tls.Certificate) (http.Handler, error) {
	if client == nil {
		return nil, assemblyFault("usage reports require an Identity client")
	}
	return WithManagedUsageReports(base, client, origin, ca, cert, client.UsageReportCredentials())
}

// WithManagedUsageReports 将报表读显式接到已有控制面，不修改默认启动或身份签发配置。
// origin 必须指向独立报表监听器；生产部署须另行注入报表受众专用员工凭据源。
func WithManagedUsageReports(base http.Handler, auth httpapi.Authenticator, origin string, ca []byte,
	cert tls.Certificate, source httpclient.ActorCredentialSource) (http.Handler, error) {
	if base == nil || auth == nil {
		return nil, assemblyFault("managed usage reports require the base API and " +
			"verified employee authentication")
	}
	ports, err := httpclient.NewManagedUsagePorts(origin, ca, cert, source)
	if err != nil {
		return nil, err
	}
	reports, err := httpapi.NewUsageReadPilot(auth, ports)
	if err != nil {
		return nil, err
	}
	return httpapi.MountUsageReads(base, reports), nil
}

// 报表上游只能是隔离 HTTPS 监听器，调用凭据和 TLS 证书均与其他业务端口分离。
func mountConfiguredUsageReports(base http.Handler, client *identityclient.Client, c Config,
	peers ...tls.Certificate) (http.Handler, error) {
	origin := os.Getenv("CONTROL_USAGE_GOVERNANCE_ORIGIN")
	if !localManagedTLSPilotAllowed(c) || !localIssuerOrigin(origin) ||
		origin == os.Getenv("CONTROL_GOVERNANCE_ORIGIN") ||
		origin == os.Getenv("CONTROL_CATALOG_GOVERNANCE_ORIGIN") ||
		origin == os.Getenv("CONTROL_IDENTITY_ORIGIN") {
		return nil, assemblyFault("usage reports require a distinct loopback HTTPS listener")
	}
	ca, err := os.ReadFile(os.Getenv("CONTROL_USAGE_GOVERNANCE_CA_FILE"))
	if err != nil {
		return nil, assemblyFault("usage report pilot requires a trusted report CA file")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_USAGE_GOVERNANCE_CLIENT_CERT_FILE"),
		os.Getenv("CONTROL_USAGE_GOVERNANCE_CLIENT_KEY_FILE"))
	if err != nil {
		return nil, assemblyFault("usage report pilot requires a dedicated client certificate and key")
	}
	// 任务模式的证书由原启动链路校验，报表仍须拒绝复用它。
	if c.Mode == modeTaskPilot {
		task, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_GOVERNANCE_CLIENT_CERT_FILE"),
			os.Getenv("CONTROL_GOVERNANCE_CLIENT_KEY_FILE"))
		if err != nil {
			return nil, assemblyFault("invalid task Governance client key pair")
		}
		peers = append(peers, task)
	}
	for _, peer := range peers {
		if sameClientCertificate(cert, peer) {
			return nil, assemblyFault("usage report pilot must use a separate client certificate")
		}
	}
	return WithIdentityUsageReports(base, client, origin, ca, cert)
}

// assemble 是唯一组合根：按模式选择受管试点或本地夹具，不监听、不调用工具，
// 因此启动校验分面可以复用同一套安全装配而不产生第二个监听。
func assemble(c Config) (http.Handler, error) {
	if err := validatePilotAssembly(c); err != nil {
		return nil, err
	}
	// 同源目录在装配前复验 121 项操作，并按挂载逐项认领，重复叠加即拒绝。
	catalog, err := target.LoadCatalog()
	if err != nil {
		return nil, err
	}
	// 候选只留在台账；装配前复验正式目录唯一且状态口径不被编号或措辞改写。
	if err := catalog.VerifyIsolation(); err != nil {
		return nil, err
	}
	// 目标归属只作登记核对：115/5/12 口径与正式目录同源，不因此接线或提级。
	if _, err := target.LoadOwnership(); err != nil {
		return nil, err
	}
	if err := validateAssemblyClaims(c, catalog); err != nil {
		return nil, err
	}
	var handler http.Handler
	switch c.Mode {
	case modeIdentityPilot, modeTaskPilot:
		handler, err = assembleIdentityPilot(c)
	case modeLocalDemo, modeLocalTarget:
		handler, err = assembleLocalFixture(c)
	case modeProduction:
		handler, err = assembleProduction(c)
	default:
		return nil, assemblyFault("unsupported control mode; demo requires explicit opt-in")
	}
	if err != nil {
		return nil, err
	}
	// 路径策略、追踪接续与结构化日志只包三层，不新开监听或第二个组合根。
	logged := logging.Middleware("control-plane-api", logEnvironment(c), handler)
	return httppolicy.Canonical(tracing.Propagate(logged)), nil
}

// logEnvironment 只取可信配置中的环境引用，不接受请求头声明的环境。
func logEnvironment(c Config) string {
	if c.Mode == modeProduction {
		return c.EnvironmentRef
	}
	return c.Scope.Environment
}

// validatePilotAssembly 对程序化构造的 Config 做二次校验，杜绝绕过显式开关与证书隔离。
func validatePilotAssembly(c Config) error {
	if !c.ResourceReadPilot && !c.WorkflowDraftPilot && !c.UsageReportPilot {
		return nil
	}
	if !localManagedTLSPilotAllowed(c) {
		return assemblyFault("pilots require a local-managed HTTPS identity or task profile")
	}
	return nil
}

// validateAssemblyClaims 对启用的窄端口逐项认领正式目录操作，候选与重复叠加都不放行。
func validateAssemblyClaims(c Config, catalog *target.Catalog) error {
	for _, group := range []struct {
		mount      string
		enabled    bool
		operations []string
	}{
		{"resource-read-pilot", c.ResourceReadPilot, []string{"listResources", "getResource"}},
		{"workflow-draft-pilot", c.WorkflowDraftPilot,
			[]string{"listWorkflowDefinitions", "getWorkflowDraft", "replaceWorkflowDraft"}},
		{"usage-read-pilot", c.UsageReportPilot, []string{"listEmployeeUsage", "getUsage"}},
	} {
		if !group.enabled {
			continue
		}
		for _, operation := range group.operations {
			if err := catalog.Claim(operation, group.mount); err != nil {
				return err
			}
		}
	}
	return nil
}

// assembleIdentityPilot 以 Identity 客户端为根，按显式开关逐项叠加窄端口与报表试点。
func assembleIdentityPilot(c Config) (http.Handler, error) {
	client, origin, tenant, environment, cert, err := identityPilotClient()
	if err != nil {
		return nil, err
	}
	admin, err := localAdminNavigation(tenant, environment,
		os.Getenv("CONTROL_LOCAL_ADMIN_EMPLOYEE_ID"), os.Getenv("CONTROL_LOCAL_ADMIN_POLICY_REVISION"))
	if err != nil {
		return nil, err
	}
	var catalogCert, draftCert tls.Certificate
	var reads, drafts http.Handler
	if c.ResourceReadPilot {
		reads, catalogCert, err = resourceReadPilot(client, cert)
		if err != nil {
			return nil, err
		}
	}
	if c.WorkflowDraftPilot {
		drafts, draftCert, err = workflowDraftPilot(client, cert, catalogCert)
		if err != nil {
			return nil, err
		}
	}
	base, err := identityPilotBase(c, client, origin, environment, admin, catalogCert, draftCert)
	if err != nil {
		return nil, err
	}
	// 叠加只做 handler 组合，不重注册已有路由；顺序固定为资源读、草稿、报表。
	if reads != nil {
		base = httpapi.MountResourceReads(base, reads)
	}
	if drafts != nil {
		base = httpapi.MountWorkflowDrafts(base, drafts)
	}
	if c.UsageReportPilot {
		return mountConfiguredUsageReports(base, client, c, cert, catalogCert, draftCert)
	}
	return base, nil
}

// identityPilotClient 读取独立 CA 与客户端证书后构造 Identity 客户端；失败即拒绝装配。
func identityPilotClient() (*identityclient.Client, string, string, string, tls.Certificate, error) {
	origin := os.Getenv("CONTROL_IDENTITY_ORIGIN")
	tenant := os.Getenv("CONTROL_IDENTITY_TENANT_ID")
	environment := os.Getenv("CONTROL_IDENTITY_ENVIRONMENT_REF")
	ca, err := os.ReadFile(os.Getenv("CONTROL_IDENTITY_CA_FILE"))
	if err != nil {
		return nil, "", "", "", tls.Certificate{},
			assemblyFault("identity pilot requires a trusted identity CA file")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_IDENTITY_CLIENT_CERT_FILE"),
		os.Getenv("CONTROL_IDENTITY_CLIENT_KEY_FILE"))
	if err != nil {
		return nil, "", "", "", tls.Certificate{},
			assemblyFault("identity pilot requires a client certificate and key")
	}
	client, err := identityclient.New(origin, tenant, environment, ca, cert)
	if err != nil {
		return nil, "", "", "", tls.Certificate{}, err
	}
	return client, origin, tenant, environment, cert, nil
}

// resourceReadPilot 使用独立的目录域证书与 CA，避免与 Identity 或任务证书复用。
func resourceReadPilot(client *identityclient.Client, identityCert tls.Certificate) (
	http.Handler, tls.Certificate, error) {
	ca, err := os.ReadFile(os.Getenv("CONTROL_CATALOG_GOVERNANCE_CA_FILE"))
	if err != nil {
		return nil, tls.Certificate{}, assemblyFault("resource read pilot requires a trusted " +
			"catalog Governance CA file")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_CATALOG_GOVERNANCE_CLIENT_CERT_FILE"),
		os.Getenv("CONTROL_CATALOG_GOVERNANCE_CLIENT_KEY_FILE"))
	if err != nil || sameClientCertificate(cert, identityCert) {
		return nil, tls.Certificate{}, assemblyFault("resource read pilot requires its own " +
			"Governance client certificate and key")
	}
	ports, err := httpclient.NewManagedResourceReadPorts(os.Getenv("CONTROL_CATALOG_GOVERNANCE_ORIGIN"),
		ca, cert, client.CatalogCredentials())
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	reads, err := httpapi.NewResourceReadPilot(client, ports)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	return reads, cert, nil
}

// workflowDraftPilot 使用独立的 Definition 域证书，且不得与目录域证书重复。
func workflowDraftPilot(client *identityclient.Client, identityCert, catalogCert tls.Certificate) (
	http.Handler, tls.Certificate, error) {
	ca, err := os.ReadFile(os.Getenv("CONTROL_WORKFLOW_DEFINITION_CA_FILE"))
	if err != nil {
		return nil, tls.Certificate{},
			assemblyFault("workflow draft pilot requires a trusted Definition CA file")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_WORKFLOW_DEFINITION_CLIENT_CERT_FILE"),
		os.Getenv("CONTROL_WORKFLOW_DEFINITION_CLIENT_KEY_FILE"))
	if err != nil || sameClientCertificate(cert, identityCert) || sameClientCertificate(cert, catalogCert) {
		return nil, tls.Certificate{}, assemblyFault("workflow draft pilot requires its own " +
			"Definition client certificate and key")
	}
	ports, err := httpclient.NewManagedWorkflowDraftPorts(
		os.Getenv("CONTROL_WORKFLOW_DEFINITION_ORIGIN"), ca, cert, client)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	drafts, err := httpapi.NewWorkflowDraftPilot(client, ports)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	return drafts, cert, nil
}

// identityPilotBase 按模式选择 Identity 或任务 BFF 基础 handler，受众与版本不混用。
func identityPilotBase(c Config, client *identityclient.Client, origin, environment string,
	admin httpapi.AdminNavigation, catalogCert, draftCert tls.Certificate) (http.Handler, error) {
	if c.Mode == modeTaskPilot {
		return managedTaskAPI(client, origin, environment, admin, catalogCert, draftCert)
	}
	env := httpapi.Environment{
		Ref: environment, Issuer: origin, Audience: "control-plane-api", APIVersions: []string{"v2"},
	}
	return httpapi.NewIdentityPilotWithAdminNavigation(client, env, admin), nil
}

// assembleProduction 只装配失败关闭的正式目录骨架：真实依赖引用与专用凭据
// 经二次校验后按域隔离登记，不注入本机夹具、静态开发凭据或试点适配器，
// 也不把未冻结私有入口注册为现行线规；模式可用不等于生产放行。
func assembleProduction(c Config) (http.Handler, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	ca, err := os.ReadFile(c.CAFile)
	if err != nil {
		return nil, assemblyFault("production requires a readable TLS CA file")
	}
	cert, err := tls.LoadX509KeyPair(c.ClientCertFile, c.ClientKeyFile)
	if err != nil {
		return nil, assemblyFault("production requires a readable client certificate/key pair")
	}
	domains := httpclient.NewDomainRegistry()
	if err := domains.Register(httpclient.DomainConfig{
		Name: productionIdentityDomain, Origin: c.IdentityOrigin,
		CA: ca, Certificate: cert}); err != nil {
		return nil, err
	}
	if _, err := domains.Client(productionIdentityDomain); err != nil {
		return nil, err
	}
	// 身份核验与领域端口未接线时分别按 503002／503003 失败关闭，不回落演示成功。
	auth := authn.NewDesktop(authn.Config{Audience: c.Audience, Environment: c.EnvironmentRef})
	return httpapi.NewProductionTarget(auth)
}

// assembleLocalFixture 只允许两种显式本机夹具模式注入内存服务与静态开发凭据。
func assembleLocalFixture(c Config) (http.Handler, error) {
	auth, err := c.Auth()
	if err != nil {
		return nil, err
	}
	if c.Mode == modeLocalTarget {
		return localTargetFixture(c, auth)
	}
	return localDemoFixture(c, auth)
}

// localTargetFixture 生成的夹具 MUST NOT 声称保存过编排草稿，故显式置空三个端口。
func localTargetFixture(c Config, auth *demo.StaticAuth) (http.Handler, error) {
	if c.Scope.Tenant != localDemoTenant || c.Scope.Environment != localDemoEnv || c.Scope.Team != localDemoTeam {
		return nil, assemblyFault("local-target requires the isolated local demo scope")
	}
	mock, err := targetdemo.New(c.Scope, c.MockUnknownReceipt)
	if err != nil {
		return nil, err
	}
	ports := mock.Ports()
	ports.ListWorkflowDefinitions = nil
	ports.GetWorkflowDraft = nil
	ports.ReplaceWorkflowDraft = nil
	return httpapi.NewTarget(auth, ports)
}

// localDemoFixture 使用保留的 .invalid issuer 标识本机夹具，不代表真实 SSO 端点。
func localDemoFixture(c Config, auth *demo.StaticAuth) (http.Handler, error) {
	downstream := demo.NewPanel(c.MockUnknownReceipt)
	employee := demo.NewWorkWithDispatchScenario(
		map[string][]string{
			demo.DemoApprovalResource: {"demo-reviewer", "demo-reviewer_2"},
		}, c.MockUnknownReceipt)
	environment := httpapi.Environment{
		Ref: c.Scope.Environment, Issuer: "https://control-plane.local-demo.invalid",
		Audience: "control-plane-local-demo", APIVersions: []string{"v1", "v2"},
	}
	services := w.Services{
		StudioURL: c.DifyStudioURL, Tasks: employee, ConfirmedTasks: employee,
		Templates: employee, Workflows: employee, Reviews: employee,
	}
	return httpapi.NewWithEnvironment(downstream, downstream, downstream, auth, environment, services), nil
}
