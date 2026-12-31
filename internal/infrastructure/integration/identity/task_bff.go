package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

const taskAudience = "taskBff"
const catalogAudience = "resource-catalog-management"
const workflowDraftAudience = "workflow-definition-management"

// WorkflowDraftCredential transfers only the current verified employee context.
// Definition receives one bearer, then splits it for online verification by Identity.
func (c *Client) WorkflowDraftCredential(ctx context.Context, actor r.Actor, operation string) (string, error) {
	if !target.IsWorkflowDraftOperation(operation) {
		return "", r.ErrAuthorizationUnavailable
	}
	bearer, delegation, err := c.exchangeCredentials(ctx, actor, workflowDraftAudience, "/internal/v1/identity/workflow-draft-credentials", operation)
	if err != nil {
		return "", err
	}
	return bearer + "." + delegation, nil
}

// CatalogCredentialSource is separate from the task credential adapter even
// when both use the same verified platform request and Identity connection.
type CatalogCredentialSource struct{ client *Client }

func (c *Client) CatalogCredentials() CatalogCredentialSource { return CatalogCredentialSource{c} }

func (s CatalogCredentialSource) Credentials(ctx context.Context, actor r.Actor, audience string) (string, string, error) {
	if s.client == nil || audience != catalogAudience {
		return "", "", r.ErrAuthorizationUnavailable
	}
	return s.client.exchangeCredentials(ctx, actor, audience, "/internal/v1/identity/resource-catalog-credentials", "")
}

// UsageReportCredentials 单独绑定报表受众，复用当前已验真的员工会话上下文。
// 不接受客户端透传委托，亦不回退到任务、资源目录或通用服务凭据。
func (c *Client) UsageReportCredentials() UsageReportCredentialSource {
	return UsageReportCredentialSource{client: c}
}

type UsageReportCredentialSource struct{ client *Client }

func (s UsageReportCredentialSource) Credentials(ctx context.Context, a r.Actor,
	audience string) (string, string, error) {
	const scopedAudience = "governance-metering-report"
	const path = "/internal/v1/identity/usage-report-credentials"
	if s.client == nil || audience != scopedAudience {
		return "", "", r.ErrAuthorizationUnavailable
	}
	return s.client.exchangeCredentials(ctx, a, audience, path, "")
}

type taskContextKey struct{}
type taskContext struct {
	client *Client
	actor  r.Actor
	token  string
}

// Authenticate verifies the employee session and binds its credential only to
// this request. No caller-supplied identity or delegation header is retained.
func (c *Client) Authenticate(q *http.Request) (r.Actor, error) {
	p, e := c.Verify(q)
	if e != nil {
		return r.Actor{}, e
	}
	_, token, _ := strings.Cut(q.Header.Get("Authorization"), " ")
	actor := r.Actor{ID: p.EmployeeID, Scope: r.Scope{Tenant: p.TenantID, Environment: p.EnvironmentRef}}
	*q = *q.WithContext(context.WithValue(q.Context(), taskContextKey{}, taskContext{c, actor, token}))
	return actor, nil
}

func (c *Client) Credentials(ctx context.Context, actor r.Actor, audience string) (string, string, error) {
	if audience != taskAudience {
		return "", "", r.ErrAuthorizationUnavailable
	}
	return c.exchangeCredentials(ctx, actor, audience, "/internal/v1/identity/task-bff-credentials", "")
}

func (c *Client) exchangeCredentials(ctx context.Context, actor r.Actor, audience, path, operation string) (string, string, error) {
	binding, ok := ctx.Value(taskContextKey{}).(taskContext)
	if !ok || binding.client != c || binding.actor != actor {
		return "", "", r.ErrAuthorizationUnavailable
	}
	fields := map[string]string{"audience": audience, "access_token": binding.token}
	if operation != "" {
		fields["operation"] = operation
	}
	raw, _ := json.Marshal(fields)
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+path, bytes.NewReader(raw))
	if e != nil {
		return "", "", r.ErrAuthorizationUnavailable
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	resp, e := c.http.Do(req)
	if e != nil {
		return "", "", r.ErrAuthorizationUnavailable
	}
	defer resp.Body.Close()
	media, _, e := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return "", "", r.ErrAuthorizationUnavailable
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 8193))
	if e != nil || len(b) > 8192 {
		return "", "", r.ErrAuthorizationUnavailable
	}
	envelope, e := target.DecodeObject(bytes.NewReader(b))
	if e != nil || len(envelope) != 3 {
		return "", "", r.ErrAuthorizationUnavailable
	}
	code, ok := envelope["code"].(float64)
	data, exists := envelope["data"]
	if !ok || !exists {
		return "", "", r.ErrAuthorizationUnavailable
	}
	if data == nil && ((resp.StatusCode == 403 && code == 403001) || (resp.StatusCode == 401 && (code == 401001 || code == 401002))) {
		return "", "", r.ErrForbidden
	}
	d, ok := data.(target.Object)
	count := 7
	if operation != "" {
		count++
		if d["operation"] != operation {
			return "", "", r.ErrAuthorizationUnavailable
		}
	}
	if resp.StatusCode != 200 || code != 0 || envelope["message"] != "success" || !ok || len(d) != count || d["audience"] != audience || d["employee_id"] != actor.ID || d["tenant_id"] != actor.Scope.Tenant || d["environment_ref"] != actor.Scope.Environment {
		return "", "", r.ErrAuthorizationUnavailable
	}
	bearer, _ := d["service_token"].(string)
	delegation, _ := d["delegation"].(string)
	expiry, _ := d["expires_at"].(string)
	expires, e := time.Parse(time.RFC3339Nano, expiry)
	now := time.Now()
	if e != nil || !expires.After(now) || expires.After(now.Add(31*time.Second)) || !tokenPattern.MatchString(bearer) || delegation == "" || len(delegation) > 4096 {
		return "", "", r.ErrAuthorizationUnavailable
	}
	return bearer, delegation, nil
}
