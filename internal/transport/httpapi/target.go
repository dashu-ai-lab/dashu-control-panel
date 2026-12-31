package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// NewTarget exposes only the reviewed v2 contract. Legacy local demo and the
// identity pilot remain separate explicit launch modes, never automatic fallback.
func NewTarget(auth Authenticator, ports target.Ports) (http.Handler, error) {
	return newTarget(auth, ports, "local-target", nil)
}

// NewProductionTarget 只注册正式目录，不携带本地夹具或试点端口；
// 未接线的身份与领域依赖分别按 503002／503003 失败关闭。
func NewProductionTarget(auth Authenticator) (http.Handler, error) {
	if auth == nil {
		return nil, specconst.Fail(specconst.CodeManagedConfigError,
			"生产装配需要已核验会话的身份凭据", nil)
	}
	return newTarget(auth, target.Ports{}, "production", nil)
}

func NewTaskPilot(auth Authenticator, ports target.Ports) (http.Handler, error) {
	return newTarget(auth, ports, "task-bff-pilot", nil)
}

// NewResourceReadPilot mounts only the reviewed list and detail operations.
// The caller must supply a verified-session authenticator and actor-bound reads.
func NewResourceReadPilot(auth Authenticator, ports target.Ports) (http.Handler, error) {
	if auth == nil || ports.ListResources == nil || ports.GetResource == nil {
		return nil, errors.New("resource read pilot requires authentication and both catalog read ports")
	}
	return newTarget(auth, ports, "resource-read-pilot", func(o target.Operation) bool {
		return o.Method == http.MethodGet && !o.Public && (o.Name == "listResources" || o.Name == "getResource")
	})
}

// MountResourceReads attaches the two catalog reads without replacing the
// existing identity, task or health routes. A selected read never falls back.
func MountResourceReads(base, reads http.Handler) http.Handler {
	const collection = "/api/v2/resources"
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Method == http.MethodGet || q.Method == http.MethodHead {
			detail, hasPrefix := strings.CutPrefix(q.URL.Path, collection+"/")
			if q.URL.Path == collection || (hasPrefix && detail != "" && !strings.Contains(detail, "/")) {
				reads.ServeHTTP(w, q)
				return
			}
		}
		base.ServeHTTP(w, q)
	})
}

// NewUsageReadPilot 只开放已联通的两项报表读取，认证失败或上游失败时不回退到演示。
func NewUsageReadPilot(auth Authenticator, ports target.Ports) (http.Handler, error) {
	if auth == nil || ports.ListEmployeeUsage == nil || ports.GetUsage == nil {
		return nil, errors.New("usage read pilot requires authentication and both report ports")
	}
	return newTarget(auth, ports, "usage-read-pilot", func(o target.Operation) bool {
		return o.Method == http.MethodGet && !o.Public && (o.Name == "listEmployeeUsage" || o.Name == "getUsage")
	})
}

// MountUsageReads 保留其他 API；同一路径的错误方法也由报表路由返回 405，不能绕过认证或降级。
func MountUsageReads(base, reports http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		id, match := strings.CutPrefix(q.URL.Path, "/api/v2/usage/invocations/")
		if q.URL.Path == "/api/v2/usage/employees" || (match && id != "" && !strings.Contains(id, "/")) {
			reports.ServeHTTP(w, q)
			return
		}
		base.ServeHTTP(w, q)
	})
}

// NewWorkflowDraftPilot only exposes the three existing draft operations; callers must opt in and supply all
// employee-bound ports. It does not register any process or deployment default.
func NewWorkflowDraftPilot(auth Authenticator, ports target.Ports) (http.Handler, error) {
	if auth == nil || ports.ListWorkflowDefinitions == nil || ports.GetWorkflowDraft == nil || ports.ReplaceWorkflowDraft == nil {
		return nil, errors.New("workflow draft pilot requires authentication and all three Definition ports")
	}
	return newTarget(auth, ports, "workflow-draft-pilot", func(o target.Operation) bool {
		return !o.Public && target.IsWorkflowDraftOperation(o.Name)
	})
}

// MountWorkflowDrafts preserves unrelated routes and never falls back for a
// selected W1 route, including unsupported methods on its two path templates.
func MountWorkflowDrafts(base, studio http.Handler) http.Handler {
	const collection = "/api/v2/workflow-definitions"
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		rest, prefixed := strings.CutPrefix(q.URL.Path, collection+"/")
		id, resource, item := strings.Cut(rest, "/")
		if q.URL.Path == collection || (prefixed && item && id != "" && resource == "draft") {
			studio.ServeHTTP(w, q)
			return
		}
		base.ServeHTTP(w, q)
	})
}

func newTarget(auth Authenticator, ports target.Ports, mode string, include func(target.Operation) bool) (http.Handler, error) {
	contract, err := target.Load()
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	methods := map[string]bool{}
	for _, o := range contract.Operations {
		if include != nil && !include(o) {
			continue
		}
		methods[o.Method] = true
		if o.Method == http.MethodGet {
			methods[http.MethodHead] = true
		}
		mux.HandleFunc(o.Method+" "+o.Path, withRequest(auth, o.Public, targetAction(contract, o, ports.Endpoint(o.Name))))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		write(w, 200, map[string]string{"status": "ok", "mode": mode})
	})
	return http.HandlerFunc(func(raw http.ResponseWriter, q *http.Request) {
		w := &version2Writer{ResponseWriter: raw, head: q.Method == http.MethodHead}
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("target API panic request_id=%s", w.Header().Get("X-Request-ID"))
				if w.committed {
					panic(http.ErrAbortHandler)
				}
				problem(w, internalError, w.Header().Get("X-Request-ID"))
			}
		}()
		id, e := requestID(w, q)
		if e != nil {
			problem(w, internalError, "")
			return
		}
		q.Header = q.Header.Clone()
		q.Header.Set("X-Request-ID", id)
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		// All declared IDs have a canonical ASCII representation. Never redirect or
		// normalize paths, including encoded delimiters and alternate encodings.
		if q.URL.EscapedPath() != q.URL.Path || path.Clean(q.URL.Path) != q.URL.Path || strings.Contains(q.URL.Path, "\\") {
			problem(w, targetError(400003), id)
			return
		}
		if _, pattern := mux.Handler(q); pattern != "" {
			mux.ServeHTTP(w, q)
			return
		}
		allowed := []string{}
		for method := range methods {
			probe := q.Clone(q.Context())
			probe.Method = method
			if _, pattern := mux.Handler(probe); pattern != "" {
				allowed = append(allowed, method)
			}
		}
		if len(allowed) > 0 {
			sort.Strings(allowed)
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		// Unknown routes are not authorization or method failures.
		problem(w, targetError(404001), id)
	}), nil
}

func targetAction(c *target.Contract, op target.Operation, endpoint target.Endpoint) action {
	return func(w http.ResponseWriter, q *http.Request, a r.Actor) error {
		req, code := targetRequest(c, op, w, q)
		if code != 0 {
			problem(w, targetError(code), req.RequestID)
			return nil
		}
		if endpoint == nil {
			return r.ErrDependencyUnavailable
		}
		resp, e := endpoint(q.Context(), a, req)
		if e != nil {
			var f target.Fault
			if errors.As(e, &f) {
				if !slices.Contains(op.Errors, f.Code) {
					return r.ErrUpstreamInvalidResponse
				}
				if f.OperationID != "" && taskIDPattern.MatchString(f.OperationID) {
					w.Header().Set("X-Operation-ID", f.OperationID)
				}
				problem(w, targetError(f.Code), req.RequestID)
				return nil
			}
			return e
		}
		var data target.Object
		if target.IsWorkflowDefinitionOperation(op.Name) {
			var raw []byte
			raw, e = json.Marshal(resp.Data)
			if e == nil {
				data, e = target.DecodeWorkflowObject(bytes.NewReader(raw))
			}
		} else {
			data, e = target.Normalize(resp.Data)
		}
		if e != nil || data == nil || c.Validate(op.Response, data) != 0 {
			return r.ErrUpstreamInvalidResponse
		}
		if !targetResponseMatches(op.Name, req, data) {
			return r.ErrUpstreamInvalidResponse
		}
		headers := map[string]string{"ETag": resp.ETag, "X-Governance-Revision": resp.GovernanceRevision}
		if op.Location != "" {
			location, valid := targetResponseLocation(op, req, data)
			if !valid {
				return r.ErrUpstreamInvalidResponse
			}
			headers["Location"] = location
		}
		// 写响应前先完成校验，只透传契约声明的头。
		for name, h := range op.Headers {
			v := headers[name]
			if v == "" {
				if h.Required {
					return r.ErrUpstreamInvalidResponse
				}
				continue
			}
			if strings.ContainsAny(v, "\r\n") || c.Validate(h.Schema, v) != 0 {
				return r.ErrUpstreamInvalidResponse
			}
		}
		for name := range op.Headers {
			if v := headers[name]; v != "" {
				w.Header().Set(name, v)
			}
		}
		write(w, op.Status, data)
		return nil
	}
}

// targetResponseMatches 在 Schema 校验后检查请求与回执的关联，不代替源服务验权。
func targetResponseMatches(name string, req target.Request, data target.Object) bool {
	switch name {
	case "continueTask":
		// 目标提案中路径定位父任务，不能用父任务的回执冒充新根受理。
		return data["task_id"] != req.Path["task_id"]
	case "getTaskOperation":
		// 先核对原操作，再由客户端按回执给出的根任务 ID 读取快照。
		return data["id"] == req.Path["operation_id"]
	case "claimTask", "getClaim", "renewClaim":
		// 领取由服务端分配 ID，续租只延长期限，不能切换任务、领取或纪元。
		if data["task_id"] != req.Path["task_id"] {
			return false
		}
		if name == "claimTask" {
			return data["attempt_id"] == req.Body["attempt_id"]
		}
		return data["claim_id"] == req.Path["claim_id"] &&
			(name != "renewClaim" || data["epoch"] == req.Body["epoch"])
	case "recordClaimEvent", "completeClaim":
		// 原尝试由任务中心按领取校验；公开回执不能归到另一根任务。
		if data["id"] != req.Path["task_id"] {
			return false
		}
		// 非成功报告不能作为成功证据；成功报告也不保证终态已经成立。
		return name != "completeClaim" || data["status"] != "SUCCEEDED" || req.Body["outcome"] == "SUCCEEDED"
	case "getTemplateVersion":
		return data["id"] == req.Path["template_id"] && data["version_id"] == req.Path["version_id"] &&
			launchMatches(data)
	case "getTodo":
		return data["id"] == req.Path["todo_id"] && reviewTargetMatches(data)
	case "listTodos":
		items, _ := data["items"].([]any)
		for _, item := range items {
			todo, ok := item.(target.Object)
			if !ok || !reviewTargetMatches(todo) {
				return false
			}
		}
		return true
	case "issueArtifactTicket":
		// 必须逐项匹配确切 Ref，不能以逻辑成果当前 head 替换历史版本。
		ref, ok := data["artifact"].(target.Object)
		return ok && ref["id"] == req.Path["artifact_id"] &&
			ref["version_id"] == req.Body["version_id"] && ref["digest"] == req.Body["digest"]
	case "getArtifact":
		// BFF 核对逻辑对象，获准 head 的选择与可见性仍由成果服务裁决。
		return data["id"] == req.Path["artifact_id"]
	case "submitResourceVersion":
		// SEALED 已由该操作的 Schema 校验；再拒绝其他资源或版本的封存回执。
		return data["resource_id"] == req.Path["resource_id"] && data["id"] == req.Path["version_id"]
	case "getOperation", "reconcileOperation":
		return data["id"] == req.Path["operation_id"]
	case "getBinding", "blockBinding":
		// 锁已登记不代表已生效，且其他绑定的锁不能证明本次阻断成功。
		return data["id"] == req.Path["binding_id"]
	case "getFlow", "reconcileDispatch":
		// 核对只针对原派发，不用流程当前快照替代原操作回执。
		return data["id"] == req.Path["workflow_instance_id"] &&
			(name == "getFlow" || data["dispatch_operation_id"] == req.Body["operation_id"])
	case "listApprovals":
		// 历史页只核对调用方实际指定的筛选条件，不把当前审批替换成历史审批。
		items, _ := data["items"].([]any)
		for _, raw := range items {
			item, ok := raw.(target.Object)
			if !ok {
				return false
			}
			for _, key := range []string{"object_id", "status"} {
				if filter, present := req.Query[key]; present && item[key] != filter {
					return false
				}
			}
		}
		return true
	case "getApproval", "decideApproval":
		return data["id"] == req.Path["approval_id"] &&
			(name == "getApproval" || decisionMatches(req.Body, data))
	case "getApprovalInputs":
		if data["approval_id"] != req.Path["approval_id"] {
			return false
		}
		// 只核对显式范围，不把省略的范围解释为通配授权。
		scope, _ := data["scope"].(target.Object)
		if id, present := scope["resource_id"]; present && id != data["resource_id"] {
			return false
		}
		if data["kind"] == "PUBLICATION" {
			plan, _ := data["plan"].(target.Object)
			if env, present := scope["environment_ref"]; present && env != plan["environment_ref"] {
				return false
			}
			return plan["input_digest"] == data["input_digest"] && plan["binding_id"] == data["object_id"]
		}
		if data["kind"] == "WORKFLOW_REVIEW" {
			// B2 对象是流程实例，资源是锁定输入的一部分，二者不能混用。
			return true
		}
		if data["kind"] == "RESOURCE_TRANSFER" && data["governance_revision"] != data["object_version"] {
			return false
		}
		return data["resource_id"] == data["object_id"]
	case "getWorkflowDefinition", "getWorkflowVersion":
		if data["workflow_id"] != req.Path["workflow_id"] {
			return false
		}
		if name == "getWorkflowVersion" {
			dsl, _ := data["dsl"].(target.Object)
			return data["version_id"] == req.Path["version_id"] && dsl["workflow_id"] == req.Path["workflow_id"]
		}
	case "getWorkflowDefinitionOperation":
		return data["operation_id"] == req.Path["operation_id"]
	}
	return true
}

// 主责服务键必须指向当前模板中的唯一输入，不能从名称或其他版本推断。
func launchMatches(data target.Object) bool {
	launch, _ := data["launch"].(target.Object)
	key := launch["service_input_key"]
	if key == nil {
		return true
	}
	inputs, _ := data["inputs"].([]any)
	matches := 0
	for _, raw := range inputs {
		input, _ := raw.(target.Object)
		if input["key"] == key {
			matches++
		}
	}
	return matches == 1
}

// 仅校验显式 B2 定位，不把其他审批的对象 ID 当作工作流实例。
func reviewTargetMatches(todo target.Object) bool {
	link, ok := todo["review_target"].(target.Object)
	return !ok || link["workflow_instance_id"] == todo["object_id"] &&
		link["material_version_id"] == todo["object_version"]
}

// decisionMatches 核对本次锁定输入；回执 action 是业务动作，不是请求中的决议动词。
func decisionMatches(body, data target.Object) bool {
	if data["object_version"] != body["object_version"] || data["input_digest"] != body["input_digest"] {
		return false
	}
	switch body["action"] {
	case "APPROVE":
		// 资源移交和 B2 首个有效批准即通过；其他类型由审批域按策略裁决。
		if data["action"] == "resource.transfer" || data["action"] == "workflow.material.confirm" {
			return data["status"] == "APPROVED"
		}
		return data["status"] == "APPROVED" || data["status"] == "PENDING"
	case "RETURN":
		return data["status"] == "RETURNED"
	}
	return false
}

// targetResponseLocation 仅使用已校验的坐标构造公开 Location，不透传下游地址。
func targetResponseLocation(op target.Operation, req target.Request, data target.Object) (string, bool) {
	if op.Status == 202 && data["task_id"] != nil && data["task_id"] == data["operation_id"] {
		return "", false
	}
	// 定义域回执把创建对象包在 draft 或 version 内，需先核对嵌套对象归属。
	locationData := data
	switch op.Name {
	case "createDefinition":
		locationData, _ = data["draft"].(target.Object)
		dsl, _ := locationData["dsl"].(target.Object)
		if dsl["workflow_id"] != locationData["workflow_id"] {
			return "", false
		}
	case "createWorkflowVersion":
		locationData, _ = data["version"].(target.Object)
		if locationData["workflow_id"] != req.Path["workflow_id"] ||
			locationData["purpose"] != req.Body["purpose"] || locationData["source_revision"] != req.Body["revision"] {
			return "", false
		}
	}
	loc := op.Location
	for _, part := range locationParam.FindAllStringSubmatch(loc, -1) {
		name := part[1]
		value := req.Path[name]
		if name == "id" || value == "" {
			value, _ = locationData[name].(string)
		}
		if !taskIDPattern.MatchString(value) {
			return "", false
		}
		loc = strings.ReplaceAll(loc, part[0], url.PathEscape(value))
	}
	return "/api/v2" + loc, true
}

var locationParam = regexp.MustCompile(`\{([^}]+)\}`)

func targetRequest(c *target.Contract, op target.Operation, w http.ResponseWriter, q *http.Request) (target.Request, int) {
	req := target.Request{Path: map[string]string{}, Query: target.Object{}, RequestID: w.Header().Get("X-Request-ID")}
	qs, e := url.ParseQuery(q.URL.RawQuery)
	if e != nil {
		return req, 400003
	}
	known := map[string]bool{}
	for _, p := range op.Parameters {
		var raw string
		var present bool
		switch p.In {
		case "path":
			raw = q.PathValue(p.Name)
			present = raw != ""
			req.Path[p.Name] = raw
		case "query":
			known[p.Name] = true
			values, ok := qs[p.Name]
			present = ok
			if ok {
				if len(values) != 1 {
					return req, 400003
				}
				raw = values[0]
			}
		case "header":
			// W3C context from an untrusted desktop is never forwarded as parent identity.
			if p.Name == "traceparent" {
				continue
			}
			values := q.Header.Values(p.Name)
			present = len(values) > 0
			if present {
				if len(values) != 1 {
					return req, 400003
				}
				raw = values[0]
			}
		default:
			return req, 500001
		}
		if !present {
			if p.Required {
				return req, 400002
			}
			if p.In == "query" && p.Schema.Default != nil {
				req.Query[p.Name] = p.Schema.Default
			}
			continue
		}
		var value any = raw
		if p.In == "query" {
			switch p.Schema.Type {
			case "integer":
				if raw == "" || strings.Trim(raw, "0123456789") != "" {
					return req, 400003
				}
				n, e := strconv.ParseUint(raw, 10, 53)
				if e != nil {
					return req, 400003
				}
				value = float64(n)
			case "boolean":
				if raw != "true" && raw != "false" {
					return req, 400003
				}
				value = raw == "true"
			}
		}
		if c.Validate(p.Schema, value) != 0 {
			return req, 400003
		}
		if p.In == "query" {
			req.Query[p.Name] = value
		}
		switch p.Name {
		case "Idempotency-Key":
			req.IdempotencyKey = raw
		case "If-Match":
			req.IfMatch = raw
		case "If-Governance-Revision":
			req.GovernanceRevision = raw
		}
	}
	for name := range qs {
		if !known[name] {
			return req, 400003
		}
	}
	if req.Query["cursor"] != nil && req.Query["after_sequence"] != nil {
		return req, 400003
	}
	if from, ok := req.Query["from"].(string); ok {
		f, _ := time.Parse(time.RFC3339, from)
		t, _ := time.Parse(time.RFC3339, req.Query["to"].(string))
		if !t.After(f) || t.Sub(f) > 31*24*time.Hour {
			return req, 400003
		}
	}
	if op.Body != nil {
		media, _, e := mime.ParseMediaType(q.Header.Get("Content-Type"))
		if e != nil || media != "application/json" {
			return req, 400001
		}
		if op.Name == "replaceWorkflowDraft" {
			req.Body, e = target.DecodeWorkflowObject(http.MaxBytesReader(w, q.Body, 1<<20))
		} else if op.Name == "createDefinition" {
			req.Body, e = target.DecodeWorkflowObject(http.MaxBytesReader(w, q.Body, 64<<10))
		} else {
			req.Body, e = target.DecodeObject(http.MaxBytesReader(w, q.Body, 64<<10))
		}
		if e != nil {
			return req, 400001
		}
		if code := c.Validate(op.Body, req.Body); code != 0 {
			return req, code
		}
		if op.Name == "replaceWorkflowDraft" {
			dsl, _ := req.Body["dsl"].(target.Object)
			if dsl["workflow_id"] != req.Path["workflow_id"] {
				return req, 400001
			}
		} else if op.Name == "createDefinition" {
			dsl, _ := req.Body["initial_dsl"].(target.Object)
			if _, supplied := dsl["workflow_id"]; supplied {
				return req, 400001
			}
		}
	} else if q.ContentLength != 0 || len(q.TransferEncoding) > 0 {
		return req, 400003
	}
	return req, 0
}

func targetError(code int) errorDefinition {
	messages := map[int]string{400001: "Invalid request structure.", 400002: "Required parameter or header missing.", 400003: "Invalid parameter value.", 403001: "Current identity is not authorized.", 404001: "Object unavailable in current scope.", 404002: "Version unavailable.", 409001: "Current business state does not allow this operation.", 409002: "Idempotency key conflicts with the original request.", 412001: "Current revision does not match.", 429001: "Concurrent task limit reached.", 429002: "Request rate exceeded.", 429003: "Project quota exhausted.", 429004: "Quota exhausted.", 500001: "Internal service error.", 500002: "Managed configuration error.", 502001: "Upstream response could not be verified.", 503001: "Required database unavailable.", 503002: "Authorization cannot be verified.", 503003: "Required dependency unavailable.", 503004: "Service capacity exhausted.", 504001: "Upstream deadline exceeded."}
	message, ok := messages[code]
	if !ok {
		return internalError
	}
	return errorDefinition{id: code, status: code / 1000, detail: fmt.Sprint(message)}
}
