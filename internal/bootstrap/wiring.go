package bootstrap

import (
	"bytes"
	w "control-plane-api/internal/application/work"
	identityclient "control-plane-api/internal/infrastructure/integration/identity"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"control-plane-api/internal/infrastructure/integration/demo"
	"control-plane-api/internal/infrastructure/integration/httpclient"
	"control-plane-api/internal/infrastructure/integration/targetdemo"
	"control-plane-api/internal/transport/httpapi"
)

var issuerDNS = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

func managedIssuer(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err == nil && u != nil {
		host := u.Hostname()
		if raw == "https://"+host && len(host) <= 253 && issuerDNS.MatchString(host) &&
			!strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".invalid") {
			return raw, nil
		}
	}
	return "", errors.New("task pilot requires CONTROL_IDENTITY_PUBLIC_ISSUER as a canonical HTTPS DNS origin")
}

func taskIssuer(raw, transport, environment string) (string, error) {
	if environment != "local-managed" {
		return managedIssuer(raw)
	}
	// Only the isolated local profile advertises the very same endpoint it verifies over mutual TLS.
	if raw == transport && localIssuerOrigin(raw) {
		return raw, nil
	}
	return "", errors.New("local-managed task pilot requires an identical loopback HTTPS issuer and Identity transport")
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
	// Match the desktop URL serializer: no explicit default port or noncanonical IP form.
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		return err == nil && n != 0 && n != 443 &&
			u.Host == net.JoinHostPort(ip.String(), strconv.FormatUint(n, 10))
	}
	if ip.Is6() {
		return u.Host == "["+ip.String()+"]"
	}
	return u.Host == ip.String()
}

var adminNavigationID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

func localAdminNavigation(tenant, environment, employee, revision string) (httpapi.AdminNavigation, error) {
	if employee == "" && revision == "" {
		return httpapi.AdminNavigation{}, nil
	}
	if environment != "local-managed" || !adminNavigationID.MatchString(tenant) ||
		!adminNavigationID.MatchString(employee) || !adminNavigationID.MatchString(revision) {
		return httpapi.AdminNavigation{}, errors.New("local admin navigation requires local-managed, a verified employee ID and a policy revision")
	}
	return httpapi.AdminNavigation{Tenant: tenant, Environment: environment, Employee: employee, Revision: revision}, nil
}

func localManagedTLSPilotAllowed(c Config) bool {
	return (c.Mode == "identity-pilot" || c.Mode == "task-bff-pilot") && c.TLSCertFile != "" && c.TLSKeyFile != "" &&
		os.Getenv("CONTROL_IDENTITY_ENVIRONMENT_REF") == "local-managed" && localIssuerOrigin(os.Getenv("CONTROL_IDENTITY_ORIGIN"))
}

func sameClientCertificate(a, b tls.Certificate) bool {
	return len(a.Certificate) > 0 && len(b.Certificate) > 0 && bytes.Equal(a.Certificate[0], b.Certificate[0])
}

func managedTaskAPI(client *identityclient.Client, origin, environment string, admin httpapi.AdminNavigation, catalogCert, draftCert tls.Certificate) (http.Handler, error) {
	ca, err := os.ReadFile(os.Getenv("CONTROL_GOVERNANCE_CA_FILE"))
	if err != nil {
		return nil, errors.New("task pilot requires a trusted Governance CA file")
	}
	// Governance authenticates the BFF separately from Identity and the desktop.
	certificate, err := tls.LoadX509KeyPair(
		os.Getenv("CONTROL_GOVERNANCE_CLIENT_CERT_FILE"), os.Getenv("CONTROL_GOVERNANCE_CLIENT_KEY_FILE"),
	)
	if err != nil {
		return nil, errors.New("task pilot requires a Governance client certificate and key")
	}
	if sameClientCertificate(certificate, catalogCert) {
		return nil, errors.New("resource read pilot must not reuse the task Governance client certificate")
	}
	if sameClientCertificate(certificate, draftCert) {
		return nil, errors.New("workflow draft pilot must not reuse the task Governance client certificate")
	}
	ports, err := httpclient.NewManagedTaskPilotPorts(
		os.Getenv("CONTROL_GOVERNANCE_ORIGIN"), ca, certificate, client,
	)
	if err != nil {
		return nil, err
	}
	// Outside the isolated local profile, the advertised issuer remains a DNS origin.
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
		return nil, errors.New("usage reports require an Identity client")
	}
	return WithManagedUsageReports(base, client, origin, ca, cert, client.UsageReportCredentials())
}

// WithManagedUsageReports 将报表读显式接到已有控制面，不修改默认启动或身份签发配置。
// origin 必须指向独立报表监听器；生产部署须另行注入报表受众专用员工凭据源。
func WithManagedUsageReports(base http.Handler, auth httpapi.Authenticator, origin string, ca []byte,
	cert tls.Certificate, source httpclient.ActorCredentialSource) (http.Handler, error) {
	if base == nil || auth == nil {
		return nil, errors.New("managed usage reports require the base API and verified employee authentication")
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
		origin == os.Getenv("CONTROL_GOVERNANCE_ORIGIN") || origin == os.Getenv("CONTROL_CATALOG_GOVERNANCE_ORIGIN") ||
		origin == os.Getenv("CONTROL_IDENTITY_ORIGIN") {
		return nil, errors.New("usage reports require a distinct loopback HTTPS listener")
	}
	ca, err := os.ReadFile(os.Getenv("CONTROL_USAGE_GOVERNANCE_CA_FILE"))
	if err != nil {
		return nil, errors.New("usage report pilot requires a trusted report CA file")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_USAGE_GOVERNANCE_CLIENT_CERT_FILE"),
		os.Getenv("CONTROL_USAGE_GOVERNANCE_CLIENT_KEY_FILE"))
	if err != nil {
		return nil, errors.New("usage report pilot requires a dedicated client certificate and key")
	}
	// 任务模式的证书由原启动链路校验，报表仍须拒绝复用它。
	if c.Mode == "task-bff-pilot" {
		task, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_GOVERNANCE_CLIENT_CERT_FILE"),
			os.Getenv("CONTROL_GOVERNANCE_CLIENT_KEY_FILE"))
		if err != nil {
			return nil, errors.New("invalid task Governance client key pair")
		}
		peers = append(peers, task)
	}
	for _, peer := range peers {
		if sameClientCertificate(cert, peer) {
			return nil, errors.New("usage report pilot must use a separate client certificate")
		}
	}
	return WithIdentityUsageReports(base, client, origin, ca, cert)
}

func API(c Config) (http.Handler, error) {
	if c.UsageReportPilot && !localManagedTLSPilotAllowed(c) {
		return nil, errors.New("usage report pilot requires a local-managed HTTPS identity or task profile")
	}
	if c.WorkflowDraftPilot && !localManagedTLSPilotAllowed(c) {
		return nil, errors.New("workflow draft pilot requires a local-managed HTTPS identity or task profile")
	}
	if c.ResourceReadPilot && !localManagedTLSPilotAllowed(c) {
		return nil, errors.New("resource read pilot requires a local-managed HTTPS identity or task profile")
	}
	if c.Mode == "identity-pilot" || c.Mode == "task-bff-pilot" {
		origin := os.Getenv("CONTROL_IDENTITY_ORIGIN")
		tenant := os.Getenv("CONTROL_IDENTITY_TENANT_ID")
		environment := os.Getenv("CONTROL_IDENTITY_ENVIRONMENT_REF")
		ca, err := os.ReadFile(os.Getenv("CONTROL_IDENTITY_CA_FILE"))
		if err != nil {
			return nil, errors.New("identity pilot requires a trusted identity CA file")
		}
		cert, err := tls.LoadX509KeyPair(os.Getenv("CONTROL_IDENTITY_CLIENT_CERT_FILE"), os.Getenv("CONTROL_IDENTITY_CLIENT_KEY_FILE"))
		if err != nil {
			return nil, errors.New("identity pilot requires a client certificate and key")
		}
		client, err := identityclient.New(origin, tenant, environment, ca, cert)
		if err != nil {
			return nil, err
		}
		admin, err := localAdminNavigation(tenant, environment, os.Getenv("CONTROL_LOCAL_ADMIN_EMPLOYEE_ID"), os.Getenv("CONTROL_LOCAL_ADMIN_POLICY_REVISION"))
		if err != nil {
			return nil, err
		}
		var reads http.Handler
		var catalogCert tls.Certificate
		if c.ResourceReadPilot {
			ca, err := os.ReadFile(os.Getenv("CONTROL_CATALOG_GOVERNANCE_CA_FILE"))
			if err != nil {
				return nil, errors.New("resource read pilot requires a trusted catalog Governance CA file")
			}
			catalogCert, err = tls.LoadX509KeyPair(os.Getenv("CONTROL_CATALOG_GOVERNANCE_CLIENT_CERT_FILE"), os.Getenv("CONTROL_CATALOG_GOVERNANCE_CLIENT_KEY_FILE"))
			if err != nil || sameClientCertificate(catalogCert, cert) {
				return nil, errors.New("resource read pilot requires its own Governance client certificate and key")
			}
			ports, err := httpclient.NewManagedResourceReadPorts(os.Getenv("CONTROL_CATALOG_GOVERNANCE_ORIGIN"), ca, catalogCert, client.CatalogCredentials())
			if err != nil {
				return nil, err
			}
			reads, err = httpapi.NewResourceReadPilot(client, ports)
			if err != nil {
				return nil, err
			}
		}
		var drafts http.Handler
		var draftCert tls.Certificate
		if c.WorkflowDraftPilot {
			ca, err := os.ReadFile(os.Getenv("CONTROL_WORKFLOW_DEFINITION_CA_FILE"))
			if err != nil {
				return nil, errors.New("workflow draft pilot requires a trusted Definition CA file")
			}
			draftCert, err = tls.LoadX509KeyPair(os.Getenv("CONTROL_WORKFLOW_DEFINITION_CLIENT_CERT_FILE"), os.Getenv("CONTROL_WORKFLOW_DEFINITION_CLIENT_KEY_FILE"))
			if err != nil || sameClientCertificate(draftCert, cert) || sameClientCertificate(draftCert, catalogCert) {
				return nil, errors.New("workflow draft pilot requires its own Definition client certificate and key")
			}
			ports, err := httpclient.NewManagedWorkflowDraftPorts(os.Getenv("CONTROL_WORKFLOW_DEFINITION_ORIGIN"), ca, draftCert, client)
			if err != nil {
				return nil, err
			}
			drafts, err = httpapi.NewWorkflowDraftPilot(client, ports)
			if err != nil {
				return nil, err
			}
		}
		var base http.Handler
		if c.Mode == "task-bff-pilot" {
			base, err = managedTaskAPI(client, origin, environment, admin, catalogCert, draftCert)
			if err != nil {
				return nil, err
			}
		} else {
			base = httpapi.NewIdentityPilotWithAdminNavigation(client, httpapi.Environment{Ref: environment, Issuer: origin, Audience: "control-plane-api", APIVersions: []string{"v2"}}, admin)
		}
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
	if c.Mode != "local-demo" && c.Mode != "local-target" {
		return nil, errors.New("unsupported control mode; demo requires explicit opt-in")
	}
	// Only explicitly selected local fixture modes can construct demo services.
	auth, err := c.Auth()
	if err != nil {
		return nil, err
	}
	if c.Mode == "local-target" {
		if c.Scope.Tenant != "local-demo" || c.Scope.Environment != "test" || c.Scope.Team != "engineering" {
			return nil, errors.New("local-target requires the isolated local demo scope")
		}
		mock, err := targetdemo.New(c.Scope, c.MockUnknownReceipt)
		if err != nil {
			return nil, err
		}
		ports := mock.Ports()
		// A generated fixture must never report a persisted authoring save.
		ports.ListWorkflowDefinitions = nil
		ports.GetWorkflowDraft = nil
		ports.ReplaceWorkflowDraft = nil
		return httpapi.NewTarget(auth, ports)
	}
	downstream := demo.NewPanel(c.MockUnknownReceipt)
	employee := demo.NewWorkWithDispatchScenario(map[string][]string{demo.DemoApprovalResource: {"demo-reviewer", "demo-reviewer_2"}}, c.MockUnknownReceipt)
	// A reserved .invalid issuer identifies the local fixture; it is not a real SSO endpoint.
	environment := httpapi.Environment{Ref: c.Scope.Environment, Issuer: "https://control-plane.local-demo.invalid", Audience: "control-plane-local-demo", APIVersions: []string{"v1", "v2"}}
	return httpapi.NewWithEnvironment(downstream, downstream, downstream, auth, environment, w.Services{StudioURL: c.DifyStudioURL, Tasks: employee, ConfirmedTasks: employee, Templates: employee, Workflows: employee, Reviews: employee}), nil
}
