package bootstrap

import (
	r "control-plane-api/internal/domain/resource"
	"control-plane-api/internal/infrastructure/integration/demo"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
)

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
}

func Load() (Config, error) {
	var c Config
	c.Mode = os.Getenv("CONTROL_MODE")
	if c.Mode != "local-demo" && c.Mode != "local-target" && c.Mode != "identity-pilot" && c.Mode != "task-bff-pilot" {
		return c, errors.New("only explicit CONTROL_MODE=local-demo, local-target, identity-pilot or task-bff-pilot is supported; production startup is disabled")
	}
	if _, ok := os.LookupEnv("CONTROL_DATABASE_URL"); ok {
		return c, errors.New("remove CONTROL_DATABASE_URL: the control plane never connects to databases")
	}
	if value, ok := os.LookupEnv("CONTROL_MOCK_UNKNOWN_RECEIPT"); ok {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return c, errors.New("CONTROL_MOCK_UNKNOWN_RECEIPT must be a boolean")
		}
		c.MockUnknownReceipt = enabled
	}
	c.Scope = r.Scope{Tenant: "local-demo", Environment: "test", Team: "engineering"}
	c.Address = "127.0.0.1:8081"
	if port := os.Getenv("CONTROL_LISTEN_PORT"); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1024 || n > 65535 {
			return c, errors.New("CONTROL_LISTEN_PORT must be 1024–65535")
		}
		c.Address = "127.0.0.1:" + strconv.Itoa(n)
	}
	cert, certSet := os.LookupEnv("CONTROL_LOCAL_TLS_CERT_FILE")
	key, keySet := os.LookupEnv("CONTROL_LOCAL_TLS_KEY_FILE")
	if certSet || keySet {
		if cert == "" || key == "" || (c.Mode != "identity-pilot" && c.Mode != "task-bff-pilot") ||
			os.Getenv("CONTROL_IDENTITY_ENVIRONMENT_REF") != "local-managed" ||
			!localIssuerOrigin(os.Getenv("CONTROL_IDENTITY_ORIGIN")) {
			return c, errors.New("local TLS requires both certificate files and a local-managed loopback managed pilot")
		}
		c.TLSCertFile, c.TLSKeyFile = cert, key
	}
	switch os.Getenv("CONTROL_RESOURCE_READ_PILOT") {
	case "", "0":
	case "1":
		c.ResourceReadPilot = true
		if !localManagedTLSPilotAllowed(c) {
			return c, errors.New("resource read pilot requires a local-managed HTTPS identity or task profile")
		}
	default:
		return c, errors.New("CONTROL_RESOURCE_READ_PILOT must be 0 or 1")
	}
	switch os.Getenv("CONTROL_WORKFLOW_DRAFT_PILOT") {
	case "", "0":
	case "1":
		c.WorkflowDraftPilot = true
		if !localManagedTLSPilotAllowed(c) {
			return c, errors.New("workflow draft pilot requires a local-managed HTTPS identity or task profile")
		}
	default:
		return c, errors.New("CONTROL_WORKFLOW_DRAFT_PILOT must be 0 or 1")
	}
	// 报表是独立的只读试点，不能在 demo 或非隔离环境开启。
	switch os.Getenv("CONTROL_USAGE_REPORT_PILOT") {
	case "", "0":
	case "1":
		c.UsageReportPilot = true
		if !localManagedTLSPilotAllowed(c) {
			return c, errors.New("usage report pilot requires a local-managed HTTPS identity or task profile")
		}
	default:
		return c, errors.New("CONTROL_USAGE_REPORT_PILOT must be 0 or 1")
	}
	if raw := strings.TrimSpace(os.Getenv("CONTROL_DIFY_STUDIO_URL")); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))) {
			return c, errors.New("CONTROL_DIFY_STUDIO_URL must be HTTPS or an explicit loopback HTTP URL, without credentials, query, or fragment")
		}
		c.DifyStudioURL = raw
	}
	return c, nil
}
func (c Config) Auth() (*demo.StaticAuth, error) {
	tokens := map[string]r.Actor{}
	for _, role := range []string{"owner", "reviewer", "publisher"} {
		token := os.Getenv("CONTROL_" + strings.ToUpper(role) + "_TOKEN")
		if len(token) < 24 {
			return nil, errors.New("each development role requires a separate token of at least 24 characters")
		}
		if _, exists := tokens[token]; exists {
			return nil, errors.New("development role tokens must differ")
		}
		tokens[token] = r.Actor{Scope: c.Scope, ID: "demo-" + role, Role: role}
	}
	for _, name := range []string{"employee", "employee_2", "reviewer_2"} {
		token := os.Getenv("CONTROL_" + strings.ToUpper(name) + "_TOKEN")
		if token == "" {
			continue
		}
		if len(token) < 24 {
			return nil, errors.New("employee development token must be at least 24 characters")
		}
		if _, exists := tokens[token]; exists {
			return nil, errors.New("development role tokens must differ")
		}
		role := "employee"
		if name == "reviewer_2" {
			role = "reviewer"
		}
		tokens[token] = r.Actor{Scope: c.Scope, ID: "demo-" + name, Role: role}
	}
	return demo.NewAuth(tokens), nil
}
