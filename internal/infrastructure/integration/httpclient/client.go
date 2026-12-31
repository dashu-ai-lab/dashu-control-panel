// Package httpclient provides the production-side control-plane adapter core.
// It deliberately does not invent authority routes: every operation URL must be
// supplied by the reviewed private-domain contract before it can be enabled.
package httpclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type TokenSource interface {
	Token(context.Context, string) (string, error)
}

// WorkflowDraftCredentialSource must issue a Definition-specific bearer bound
// to the verified employee session and this operation. Service-only credentials
// and catalog/task delegations are not accepted as substitutes.
type WorkflowDraftCredentialSource interface {
	WorkflowDraftCredential(context.Context, r.Actor, string) (string, error)
}

const workflowDraftAudience = "workflow-definition-management"

// 传输隔离上界与重定向状态区间集中登记，避免业务魔幻数字散落在适配器代码中。
const (
	defaultHandshakeTimeout = 2 * time.Second
	defaultHeaderTimeout    = 10 * time.Second
	redirectStatusMin       = 300
	redirectStatusMax       = 400
)

func NewManagedWorkflowDraftPorts(origin string, ca []byte, cert tls.Certificate, source WorkflowDraftCredentialSource) (target.Ports, error) {
	u, err := url.Parse(origin)
	roots := x509.NewCertPool()
	if err != nil || origin != "https://"+u.Host || u.Port() == "" || !isLoopback(u.Hostname()) || source == nil ||
		len(cert.Certificate) == 0 || cert.PrivateKey == nil || !roots.AppendCertsFromPEM(ca) {
		return target.Ports{}, errors.New("workflow drafts require a loopback HTTPS Definition origin, dedicated mTLS and employee credentials")
	}
	hc := &http.Client{Transport: &http.Transport{
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{cert}},
		TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 10 * time.Second,
	}}
	return newWorkflowDraftPorts(origin, hc, source)
}

func newWorkflowDraftPorts(origin string, hc *http.Client, source WorkflowDraftCredentialSource) (target.Ports, error) {
	contract, err := target.Load()
	if err != nil {
		return target.Ports{}, err
	}
	collection := origin + "/internal/v1/workflow-definitions"
	draft := collection + "/{workflow_id}/draft"
	c, err := newClient(Config{Contract: contract, Audience: workflowDraftAudience, Client: hc,
		MaxBodyBytes: 2 << 20, Timeout: 15 * time.Second, workflowCredentials: source,
		Routes: map[string]string{"listWorkflowDefinitions": collection, "getWorkflowDraft": draft, "replaceWorkflowDraft": draft}}, nil)
	if err != nil {
		return target.Ports{}, err
	}
	return target.Ports{ListWorkflowDefinitions: c, GetWorkflowDraft: c, ReplaceWorkflowDraft: c}, nil
}

type Config struct {
	Contract *target.Contract
	Routes   map[string]string
	Audience string
	// EnvironmentRef 只登记可信环境引用；登记后禁止把请求重发到其他环境。
	EnvironmentRef      string
	TokenSource         TokenSource
	Client              *http.Client
	MaxBodyBytes        int64
	Timeout             time.Duration
	workflowCredentials WorkflowDraftCredentialSource
}
type Client struct {
	contract            *target.Contract
	routes              map[string]*url.URL
	audience            string
	environment         string
	tokens              TokenSource
	http                *http.Client
	maxBody             int64
	timeout             time.Duration
	delegations         ActorCredentialSource
	workflowCredentials WorkflowDraftCredentialSource
}

func New(c Config) (*Client, error) { return newClient(c, nil) }

func newClient(c Config, delegations ActorCredentialSource) (*Client, error) {
	if c.Contract == nil {
		return nil, errors.New("target contract is required")
	}
	if strings.TrimSpace(c.Audience) == "" {
		return nil, errors.New("downstream audience is required")
	}
	if c.TokenSource == nil && delegations == nil && c.workflowCredentials == nil {
		return nil, errors.New("downstream token source is required")
	}
	if c.MaxBodyBytes == 0 {
		c.MaxBodyBytes = 64 << 10
	}
	maxResponse := int64(1 << 20)
	if c.workflowCredentials != nil {
		maxResponse = 2 << 20 // allows the stored DSL and layout plus response envelope
	}
	if c.MaxBodyBytes < 1024 || c.MaxBodyBytes > maxResponse {
		return nil, errors.New("max body bytes are outside the adapter limit")
	}
	if c.Timeout == 0 {
		c.Timeout = 10 * time.Second
	}
	if c.Timeout <= 0 || c.Timeout > 30*time.Second {
		return nil, errors.New("timeout must be 1..30 seconds")
	}
	routes := map[string]*url.URL{}
	for name, raw := range c.Routes {
		if target.IsWorkflowDefinitionOperation(name) && !target.IsWorkflowDraftOperation(name) {
			return nil, errors.New("new Definition routes require a verified dedicated adapter; only the existing draft pilot is wired")
		}
		if target.IsWorkflowDraftOperation(name) != (c.workflowCredentials != nil) {
			return nil, errors.New("workflow draft routes require the dedicated employee credential adapter")
		}
		_, ok := c.Contract.Operation(name)
		if !ok {
			return nil, fmt.Errorf("route has unknown operation %q", name)
		}
		u, e := url.Parse(raw)
		if e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path == "" {
			return nil, fmt.Errorf("invalid route for %s", name)
		}
		if err := validateURL(u); err != nil {
			return nil, fmt.Errorf("route %s: %w", name, err)
		}
		if u.ForceQuery || strings.Contains(raw, "%") || !validRoutePath(u.Path) {
			return nil, fmt.Errorf("invalid path for %s", name)
		}
		routes[name] = u
	}
	hc := c.Client
	if hc == nil {
		hc = &http.Client{Timeout: c.Timeout, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13},
			MaxIdleConns:    64, MaxIdleConnsPerHost: 16, IdleConnTimeout: 60 * time.Second,
			TLSHandshakeTimeout: defaultHandshakeTimeout, ResponseHeaderTimeout: c.Timeout,
		}}
	}
	// 注入的传输不能被用来放开重定向、降级 TLS 或取消握手与响应头超时。
	return &Client{contract: c.Contract, routes: routes, audience: c.Audience,
		environment: c.EnvironmentRef,
		tokens:      c.TokenSource, http: isolateHTTPClient(hc), maxBody: c.MaxBodyBytes,
		timeout: c.Timeout, delegations: delegations, workflowCredentials: c.workflowCredentials}, nil
}

// isolateHTTPClient 复制注入客户端并强制 TLS 1.3、握手与响应头超时、禁止重定向。
func isolateHTTPClient(hc *http.Client) *http.Client {
	isolated := *hc
	isolated.Jar = nil
	isolated.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	transport, ok := hc.Transport.(*http.Transport)
	if hc.Transport != nil && !ok {
		return &isolated
	}
	if !ok {
		transport = &http.Transport{}
	}
	copied := transport.Clone()
	cfg := transport.TLSClientConfig
	if cfg == nil {
		cfg = &tls.Config{}
	} else {
		cfg = cfg.Clone()
	}
	cfg.MinVersion = tls.VersionTLS13
	copied.TLSClientConfig = cfg
	if copied.TLSHandshakeTimeout <= 0 {
		copied.TLSHandshakeTimeout = defaultHandshakeTimeout
	}
	if copied.ResponseHeaderTimeout <= 0 {
		copied.ResponseHeaderTimeout = defaultHeaderTimeout
	}
	isolated.Transport = copied
	return &isolated
}
func validateURL(u *url.URL) error {
	if u.Scheme == "https" && u.Hostname() != "" {
		return nil
	}
	if u.Scheme == "http" && isLoopback(u.Hostname()) {
		return nil
	}
	return errors.New("downstream route must use HTTPS; HTTP is allowed only on loopback")
}
func isLoopback(host string) bool { ip := net.ParseIP(host); return ip != nil && ip.IsLoopback() }
func (c *Client) MissingRoutes() []string {
	out := []string{}
	for _, o := range c.contract.Operations {
		if c.routes[o.Name] == nil {
			out = append(out, o.Name)
		}
	}
	return out
}
func (c *Client) Complete() error {
	if missing := c.MissingRoutes(); len(missing) > 0 {
		return fmt.Errorf("downstream routes missing: %s", strings.Join(missing, ", "))
	}
	return nil
}
func (c *Client) Call(ctx context.Context, actor r.Actor, name string, q target.Request) (target.Response, error) {
	op, ok := c.contract.Operation(name)
	if !ok {
		return target.Response{}, fmt.Errorf("unknown operation %s", name)
	}
	base := c.routes[name]
	if base == nil {
		return target.Response{}, r.ErrDependencyUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	endpoint := *base
	p, ok := expand(endpoint.Path, q.Path)
	if !ok {
		return target.Response{}, r.ErrInvalid
	}
	endpoint.Path, endpoint.RawPath = p, ""
	values := url.Values{}
	for _, param := range op.Parameters {
		if v, present := q.Query[param.Name]; param.In == "query" && present {
			values.Set(param.Name, queryValue(v))
		}
	}
	endpoint.RawQuery = values.Encode()
	req, err := c.request(ctx, op.Method, endpoint.String(), q)
	if err != nil {
		return target.Response{}, err
	}
	if err = c.authenticate(ctx, req, actor, name); err != nil {
		return target.Response{}, err
	}
	// 下传前复验原键、原始条件头与可信环境，改写或跨环境重发按 500002 拒绝。
	if err = c.verifyPassthrough(req, q, actor, base); err != nil {
		return target.Response{}, err
	}
	return c.send(req, op, name, q)
}

// request builds the forwarded contract headers without copying caller credentials.
func (c *Client) request(ctx context.Context, method, endpoint string, q target.Request) (*http.Request, error) {
	var body io.Reader
	if q.Body != nil {
		b, e := json.Marshal(q.Body)
		if e != nil {
			return nil, r.ErrInvalid
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil {
		return nil, r.ErrInvalid
	}
	if q.Body != nil {
		req.Header.Set("Content-Type", "application/json")
		// Keep retries under the caller's control; a nonempty write is not replayable by Transport.
		req.GetBody = nil
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Request-ID", q.RequestID)
	req.Header.Set("X-Control-Plane-Audience", c.audience)
	if q.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", q.IdempotencyKey)
	}
	if q.IfMatch != "" {
		req.Header.Set("If-Match", q.IfMatch)
	}
	if q.GovernanceRevision != "" {
		req.Header.Set("If-Governance-Revision", q.GovernanceRevision)
	}
	return req, nil
}

// verifyPassthrough 复验适配器只原样下传稳定键、原始条件头与可信上下文。
// 不缓存键或回执、不改写受众、不把请求重发到其他环境或依赖基址。
func (c *Client) verifyPassthrough(req *http.Request, q target.Request, actor r.Actor,
	base *url.URL) error {
	for _, head := range []struct{ name, want string }{
		{"Idempotency-Key", q.IdempotencyKey},
		{"If-Match", q.IfMatch},
		{"If-Governance-Revision", q.GovernanceRevision},
		{"X-Request-ID", q.RequestID},
		{"X-Control-Plane-Audience", c.audience},
	} {
		if len(req.Header.Values(head.name)) > 1 || req.Header.Get(head.name) != head.want {
			return domainFault("适配器改写或去除稳定键／条件头：" + head.name)
		}
	}
	if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
		return domainFault("适配器把请求重发到其他依赖基址")
	}
	if c.environment == "" {
		return nil
	}
	if actor.Scope.Environment != c.environment {
		return domainFault("可信环境与适配器登记环境不一致，不得跨环境重发")
	}
	if ref, ok := q.Query["environment_ref"]; ok && ref != c.environment {
		return domainFault("环境引用与可信环境不一致，不得跨环境重发")
	}
	return nil
}

// authenticate exchanges only verified employee scope for downstream credentials.
func (c *Client) authenticate(ctx context.Context, req *http.Request, actor r.Actor, operation string) error {
	var token string
	var e error
	if c.workflowCredentials != nil {
		if !safeSegment(actor.ID) || !safeSegment(actor.Scope.Tenant) || !safeSegment(actor.Scope.Environment) {
			return r.ErrAuthorizationUnavailable
		}
		token, e = c.workflowCredentials.WorkflowDraftCredential(ctx, actor, operation)
		if errors.Is(e, r.ErrForbidden) {
			return r.ErrForbidden
		}
	} else if c.delegations != nil {
		if !safeSegment(actor.ID) || !safeSegment(actor.Scope.Tenant) || !safeSegment(actor.Scope.Environment) {
			return r.ErrAuthorizationUnavailable
		}
		var delegation string
		token, delegation, e = c.delegations.Credentials(ctx, actor, c.audience)
		if errors.Is(e, r.ErrForbidden) {
			return r.ErrForbidden
		}
		if e != nil || !credentialValue(delegation) {
			return r.ErrAuthorizationUnavailable
		}
		req.Header.Set("X-Task-Delegation", delegation)
	} else {
		token, e = c.tokens.Token(ctx, c.audience)
	}
	if e != nil || !credentialValue(token) {
		return r.ErrAuthorizationUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

// transportFault 把握手、响应头与请求截止统一按上游超时处理，其余按依赖不可用收敛。
func transportFault(e error) error {
	var netErr net.Error
	if errors.Is(e, context.DeadlineExceeded) || errors.As(e, &netErr) && netErr.Timeout() {
		return r.ErrUpstreamTimeout
	}
	return r.ErrDependencyUnavailable
}

// send validates the upstream status, envelope and receipt before returning data.
func (c *Client) send(req *http.Request, op target.Operation, name string, q target.Request) (target.Response, error) {
	resp, e := c.http.Do(req)
	if e != nil {
		return target.Response{}, transportFault(e)
	}
	defer resp.Body.Close()
	// 3xx 一律按坏响应收敛：不跟随重定向、不采纳 Location 或重定向正文。
	if resp.StatusCode >= redirectStatusMin && resp.StatusCode < redirectStatusMax {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	// 响应头不能证明已取得完整回执；读取正文超时仍按上游截止处理，不采纳部分数据。
	if errors.Is(e, context.DeadlineExceeded) {
		return target.Response{}, r.ErrUpstreamTimeout
	}
	if e != nil || int64(len(raw)) > c.maxBody {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	media, _, e := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	var envelope target.Object
	var code float64
	var numeric bool
	if target.IsWorkflowDraftOperation(name) {
		envelope, e = target.DecodeWorkflowObject(bytes.NewReader(raw))
		if n, ok := envelope["code"].(json.Number); ok {
			v, err := n.Int64()
			code, numeric = float64(v), err == nil && v >= 0 && v <= 599999
		}
	} else {
		envelope, e = target.DecodeObject(bytes.NewReader(raw))
		code, numeric = envelope["code"].(float64)
	}
	msg, text := envelope["message"].(string)
	payload, present := envelope["data"]
	if e != nil || len(envelope) != 3 || !numeric || !text || msg == "" || !present {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	if code != 0 {
		if code < 400000 || code > 599999 || code != float64(int(code)) || int(code)/1000 != resp.StatusCode ||
			payload != nil || !slices.Contains(op.Errors, int(code)) {
			return target.Response{}, r.ErrUpstreamInvalidResponse
		}
		if usageReadOperation(name) && resp.StatusCode == http.StatusUnauthorized {
			// 报表域拒绝的是服务委托，不表示桌面登录态失效。
			return target.Response{}, r.ErrAuthorizationUnavailable
		}
		if target.IsWorkflowDraftOperation(name) {
			// Definition rejected the internal credential, not the desktop session.
			if resp.StatusCode == http.StatusUnauthorized {
				return target.Response{}, r.ErrAuthorizationUnavailable
			}
			return target.Response{}, target.Fault{Code: int(code)}
		}
		return target.Response{}, target.Fault{Code: int(code), OperationID: resp.Header.Get("X-Operation-ID")}
	}
	data, ok := payload.(target.Object)
	if !ok || msg != "success" || resp.StatusCode != op.Status || c.contract.Validate(op.Response, data) != 0 {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	if usageReadOperation(name) {
		ids := resp.Header.Values("X-Request-ID")
		if len(ids) != 1 || ids[0] != q.RequestID {
			return target.Response{}, r.ErrUpstreamInvalidResponse
		}
	}
	if !validWorkflowDraft(name, q, data, resp.Header) || !validResourceRead(name, q, data, resp.Header) || (c.delegations != nil && !validTaskReceipt(name, q, data, resp.Header)) {
		return target.Response{}, r.ErrUpstreamInvalidResponse
	}
	return target.Response{
		Data: data, ETag: resp.Header.Get("ETag"), GovernanceRevision: resp.Header.Get("X-Governance-Revision"),
	}, nil
}

func validWorkflowDraft(name string, q target.Request, data target.Object, headers http.Header) bool {
	if !target.IsWorkflowDraftOperation(name) {
		return true
	}
	ids := headers.Values("X-Request-ID")
	if len(ids) != 1 || ids[0] != q.RequestID {
		return false
	}
	switch name {
	case "getWorkflowDraft":
		dsl, _ := data["dsl"].(target.Object)
		if data["workflow_id"] != q.Path["workflow_id"] || dsl["workflow_id"] != q.Path["workflow_id"] {
			return false
		}
	case "listWorkflowDefinitions":
		items, _ := data["items"].([]any)
		limit, ok := q.Query["limit"].(float64)
		if !ok {
			limit = 50
		}
		if float64(len(items)) > limit || (q.Query["cursor"] != nil && q.Query["cursor"] == data["next_cursor"]) {
			return false
		}
		seen := map[string]bool{}
		status := q.Query["status"]
		if status == nil {
			status = "ACTIVE"
		}
		for _, item := range items {
			row, _ := item.(target.Object)
			id, _ := row["workflow_id"].(string)
			if seen[id] || row["status"] != status || (q.Query["owner_ref"] != nil && q.Query["owner_ref"] != row["owner_ref"]) {
				return false
			}
			seen[id] = true
		}
		return len(headers.Values("ETag")) == 0
	}
	return len(headers.Values("ETag")) == 1
}

// The target validator stores integer query parameters as float64. Keep the
// decimal wire form expected by downstream integer parsers, even at large values.
func queryValue(v any) string {
	if n, ok := v.(float64); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

var segment = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
var placeholder = regexp.MustCompile(`^\{([a-z][a-z0-9_]*)\}$`)

func safeSegment(s string) bool { return s != "." && s != ".." && segment.MatchString(s) }

func validRoutePath(path string) bool {
	if !strings.HasPrefix(path, "/") {
		return false
	}
	for _, s := range strings.Split(path[1:], "/") {
		if !safeSegment(s) && !placeholder.MatchString(s) {
			return false
		}
	}
	return true
}

func expand(raw string, params map[string]string) (string, bool) {
	parts := strings.Split(raw, "/")
	for i, s := range parts {
		if match := placeholder.FindStringSubmatch(s); match != nil {
			v := params[match[1]]
			if !safeSegment(v) {
				return "", false
			}
			parts[i] = v
		}
	}
	return strings.Join(parts, "/"), true
}

func credentialValue(s string) bool {
	if len(s) == 0 || len(s) > 8192 {
		return false
	}
	for i := range s {
		if s[i] <= ' ' || s[i] >= 127 || s[i] == ',' {
			return false
		}
	}
	return true
}
