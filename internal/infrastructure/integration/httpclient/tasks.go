package httpclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// ActorCredentialSource obtains audience-specific service credentials and a
// principal-bound delegation for the verified actor from the identity authority.
// Inbound headers or a shared service credential cannot vouch for the employee.
type ActorCredentialSource interface {
	Credentials(ctx context.Context, actor r.Actor, audience string) (bearer, delegation string, err error)
}

// TaskCredentialSource is used for the task BFF audience.
type TaskCredentialSource = ActorCredentialSource

const taskAudience = "taskBff"
const privateTaskOperations = "/internal/v1/task-operations/"

// NewTaskPorts wires the implemented Governance task acceptance and local
// lifecycle endpoints. The downstream must enable its claim/result authorities
// before lifecycle calls can succeed. No unsupported port falls back to a mock.
func NewTaskPorts(origin string, source TaskCredentialSource) (target.Ports, error) {
	return newTaskPorts(origin, source, nil)
}

// NewTaskPilotPorts retains server-only TLS for isolated fixture tests.
// Managed wiring must use NewManagedTaskPilotPorts; there is no runtime fallback.
func NewTaskPilotPorts(origin string, ca []byte, source TaskCredentialSource) (target.Ports, error) {
	return newTaskPilotPorts(origin, ca, nil, source, false)
}

// NewContinuationPilotPorts 仅用于回环地址上的 J1 联验，不改变默认受管端口。
func NewContinuationPilotPorts(origin string, ca []byte, source TaskCredentialSource) (target.Ports, error) {
	return newTaskPilotPorts(origin, ca, nil, source, true)
}

// NewManagedTaskPilotPorts authenticates Control Plane to Governance independently
// of the short-lived employee delegation carried on each request.
func NewManagedTaskPilotPorts(
	origin string, ca []byte, certificate tls.Certificate, source TaskCredentialSource,
) (target.Ports, error) {
	if len(certificate.Certificate) == 0 || certificate.PrivateKey == nil {
		return target.Ports{}, errors.New("managed task pilot requires a Governance client certificate and key")
	}
	return newTaskPilotPorts(origin, ca, []tls.Certificate{certificate}, source, false)
}

func newTaskPilotPorts(
	origin string, ca []byte, certificates []tls.Certificate, source TaskCredentialSource, continuation bool,
) (target.Ports, error) {
	u, err := url.Parse(origin)
	roots := x509.NewCertPool()
	if err != nil || !isLoopback(u.Hostname()) || !roots.AppendCertsFromPEM(ca) {
		return target.Ports{}, errors.New("task pilot requires a loopback Governance origin and its CA")
	}
	// Use only the configured Governance roots, not the workstation trust store.
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:   tls.VersionTLS13,
			RootCAs:      roots,
			Certificates: certificates,
		},
		TLSHandshakeTimeout:   2 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
	}
	return taskPorts(origin, source, &http.Client{Transport: transport}, continuation)
}

func newTaskPorts(origin string, source TaskCredentialSource, transportClient *http.Client) (target.Ports, error) {
	return taskPorts(origin, source, transportClient, false)
}

func taskPorts(origin string, source TaskCredentialSource, transportClient *http.Client,
	continuation bool) (target.Ports, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || origin != "https://"+u.Host || source == nil {
		return target.Ports{}, errors.New("task adapter requires an HTTPS origin and actor-bound credential source")
	}
	contract, err := target.Load()
	if err != nil {
		return target.Ports{}, err
	}
	cfg := Config{
		Contract: contract, Audience: taskAudience, Client: transportClient, MaxBodyBytes: 1 << 20,
		Routes: map[string]string{
			"previewTask":      origin + "/internal/v1/task-drafts/preview",
			"startTask":        origin + "/internal/v1/tasks",
			"listTasks":        origin + "/internal/v1/tasks",
			"getTask":          origin + "/internal/v1/tasks/{task_id}",
			"getTaskOperation": origin + privateTaskOperations + "{operation_id}",
			"listTaskEvents":   origin + "/internal/v1/tasks/{task_id}/events",
			"cancelTask":       origin + "/internal/v1/tasks/{task_id}/cancellations",
			"claimTask":        origin + "/internal/v1/tasks/{task_id}/claims",
			"getClaim":         origin + "/internal/v1/tasks/{task_id}/claims/{claim_id}",
			"renewClaim":       origin + "/internal/v1/tasks/{task_id}/claims/{claim_id}/renewals",
			"recordClaimEvent": origin + "/internal/v1/tasks/{task_id}/claims/{claim_id}/events",
			"completeClaim":    origin + "/internal/v1/tasks/{task_id}/claims/{claim_id}/results",
		},
	}
	if continuation {
		cfg.Routes["continueTask"] = origin + "/internal/v1/tasks/{task_id}/continuations"
	}
	client, err := newClient(cfg, source)
	if err != nil {
		return target.Ports{}, err
	}
	ports := target.Ports{PreviewTask: client, StartTask: client, GetTask: client, GetTaskOperation: client,
		ListTasks: client, ListTaskEvents: client, CancelTask: client, ClaimTask: client, GetClaim: client,
		RenewClaim: client, RecordClaimEvent: client, CompleteClaim: client}
	if continuation {
		ports.ContinueTask = client
	}
	return ports, nil
}

// taskPageItems 同时检查实际单页大小和游标前进，避免把超范围或停滞的页交给调用方。
func taskPageItems(q target.Request, data target.Object) ([]any, bool) {
	const defaultPageSize = 50
	limit := defaultPageSize
	if supplied, present := q.Query["limit"]; present {
		n, err := strconv.Atoi(queryValue(supplied))
		if err != nil || n < 1 || n > 100 {
			return nil, false
		}
		limit = n
	}
	items, ok := data["items"].([]any)
	cursor, supplied := q.Query["cursor"].(string)
	return items, ok && len(items) <= limit && (!supplied || data["next_cursor"] != cursor)
}

// validTaskEventPage 按排他下界验序；游标内部位置仍由任务中心权威判断，控制面不解析游标。
func validTaskEventPage(q target.Request, data target.Object) bool {
	items, ok := taskPageItems(q, data)
	if !ok {
		return false
	}
	var last float64
	if supplied, present := q.Query["after_sequence"]; present {
		n, err := strconv.ParseInt(queryValue(supplied), 10, 64)
		if err != nil || n < 0 || n > 1<<53-1 {
			return false
		}
		last = float64(n)
	}
	for _, item := range items {
		event, ok := item.(map[string]any)
		if !ok || event["task_id"] != q.Path["task_id"] {
			return false
		}
		seq, ok := event["sequence"].(float64)
		if !ok || seq <= last {
			return false
		}
		last = seq
	}
	return true
}

func validTaskReceipt(name string, q target.Request, data target.Object, headers http.Header) bool {
	switch name {
	case "getTask", "cancelTask", "recordClaimEvent", "completeClaim":
		return data["id"] == q.Path["task_id"]
	case "claimTask":
		claim, ok := data["claim_id"].(string)
		locations := headers.Values("Location")
		return ok && safeSegment(claim) && data["task_id"] == q.Path["task_id"] && data["attempt_id"] == q.Body["attempt_id"] && len(locations) == 1 && locations[0] == "/internal/v1/tasks/"+q.Path["task_id"]+"/claims/"+claim
	case "getClaim":
		return data["task_id"] == q.Path["task_id"] && data["claim_id"] == q.Path["claim_id"]
	case "renewClaim":
		body, err := target.Normalize(q.Body)
		return err == nil && data["task_id"] == q.Path["task_id"] && data["claim_id"] == q.Path["claim_id"] && data["epoch"] == body["epoch"]
	case "listTasks":
		items, ok := taskPageItems(q, data)
		if !ok {
			return false
		}
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			row, ok := item.(map[string]any)
			if !ok {
				return false
			}
			id, ok := row["id"].(string)
			if !ok || seen[id] {
				return false
			}
			seen[id] = true
			for _, filter := range []string{"project_ref", "status", "kind"} {
				if v, ok := q.Query[filter].(string); ok && row[filter] != v {
					return false
				}
			}
		}
		return true
	case "listTaskEvents":
		return validTaskEventPage(q, data)
	case "getTaskOperation":
		return data["id"] == q.Path["operation_id"]
	case "previewTask":
		// 续改预览必须原样回显父任务及所选版本，缺省和显式 null 不混用。
		return reflect.DeepEqual(q.Body["continuation"], data["continuation"])
	case "startTask", "continueTask":
		if name == "continueTask" && data["task_id"] == q.Path["task_id"] {
			return false
		}
		operation, ok := data["operation_id"].(string)
		locations := headers.Values("Location")
		return ok && safeSegment(operation) && data["task_id"] != operation && len(locations) == 1 && locations[0] == privateTaskOperations+operation
	default:
		return true
	}
}
