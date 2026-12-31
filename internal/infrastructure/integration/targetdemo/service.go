// Package targetdemo simulates authoritative domains only inside an explicit
// loopback-only development process. No real credentials, source calls, database,
// durable-acceptance guarantee, or production authorization is implemented here.
package targetdemo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

type O = target.Object
type Q = target.Request
type R = target.Response
type row struct {
	data          O
	owner, parent string
	revision      uint64
	extra         O
}
type replay struct {
	fingerprint string
	response    R
	fault       *target.Fault
}
type cursor struct {
	subject, fingerprint string
	revision             uint64
	offset               int
	expires              time.Time
}
type Service struct {
	mu             sync.Mutex
	scope          r.Scope
	contract       *target.Contract
	now            func() time.Time
	serial         uint64
	started        time.Time
	tables         map[string]map[string]*row
	replays        map[string]replay
	cursors        map[string]cursor
	previews       map[string]O
	unknownReceipt bool
}

const ProjectID = "demo-project"
const ResourceID = "demo-resource"
const ModelID = "demo-model-config"
const MaterialID = "demo-material"
const TemplateID = "demo-template"
const RepositoryID = "demo-repository"
const RequirementID = "demo-requirement"

func New(scope r.Scope, unknown bool) (*Service, error) {
	c, e := target.Load()
	if e != nil {
		return nil, e
	}
	m := &Service{scope: scope, contract: c, now: time.Now, started: time.Now(), tables: map[string]map[string]*row{}, replays: map[string]replay{}, cursors: map[string]cursor{}, previews: map[string]O{}, unknownReceipt: unknown}
	m.seed()
	return m, nil
}
func obj(v any) O          { o, _ := v.(map[string]any); return o }
func arr(v any) []any      { a, _ := v.([]any); return a }
func str(v any) string     { s, _ := v.(string); return s }
func number(v any) float64 { n, _ := v.(float64); return n }
func empty() []any         { return []any{} }
func stringsOf(s ...string) []any {
	v := empty()
	for _, x := range s {
		v = append(v, x)
	}
	return v
}
func clone(o O) O {
	v, e := target.Normalize(o)
	if e != nil {
		panic(e)
	}
	return v
}
func digest(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}
func equal(x, y any) bool                       { return digest(x) == digest(y) }
func iso(t time.Time) string                    { return t.UTC().Format(time.RFC3339Nano) }
func (m *Service) at() string                   { return iso(m.now()) }
func (m *Service) until(d time.Duration) string { return iso(m.now().Add(d)) }
func (m *Service) future(v any) bool {
	t, e := time.Parse(time.RFC3339, str(v))
	return e == nil && t.After(m.now())
}
func (m *Service) id(prefix string) string {
	m.serial++
	return fmt.Sprintf("%s-%06d", prefix, m.serial)
}
func (m *Service) bump(x *row) { m.serial++; x.revision = m.serial }
func (m *Service) put(table, id, owner, parent string, data O) *row {
	if m.tables[table] == nil {
		m.tables[table] = map[string]*row{}
	}
	x := &row{data: clone(data), owner: owner, parent: parent, extra: O{}}
	m.bump(x)
	m.tables[table][id] = x
	return x
}
func (m *Service) get(table, id string, a r.Actor, parent string) (*row, error) {
	x := m.tables[table][id]
	if x == nil || !visible(x, a) || parent != "" && x.parent != parent {
		return nil, r.ErrNotFound
	}
	return x, nil
}
func visible(x *row, a r.Actor) bool { return x.owner == "" || x.owner == a.ID }
func (m *Service) rows(table string, a r.Actor, parent string) []*row {
	xs := []*row{}
	for _, x := range m.tables[table] {
		if visible(x, a) && (parent == "" || x.parent == parent) {
			xs = append(xs, x)
		}
	}
	sort.Slice(xs, func(i, j int) bool { return rowID(xs[i].data) < rowID(xs[j].data) })
	return xs
}
func rowID(o O) string {
	for _, k := range []string{"id", "invocation_id", "event_id", "claim_id", "account_id", "version_id"} {
		if s := str(o[k]); s != "" {
			return s
		}
	}
	return digest(o)
}
func result(o O) (R, error) { return R{Data: clone(o)}, nil }
func rev(x *row) string     { return fmt.Sprintf("rev-%d", x.revision) }
func etag(x *row) string    { return `"` + rev(x) + `"` }
func view(x *row) (R, error) {
	return R{Data: clone(x.data), ETag: etag(x), GovernanceRevision: rev(x)}, nil
}
func fault(code int) (R, error) { return R{}, target.Fault{Code: code} }
func (m *Service) detail(table, id, parent string, a r.Actor) (R, error) {
	x, e := m.get(table, id, a, parent)
	if e != nil {
		return R{}, e
	}
	return view(x)
}
func match(x *row, q Q) bool           { return q.IfMatch == etag(x) }
func governanceMatch(x *row, q Q) bool { return q.GovernanceRevision == rev(x) }
func (m *Service) list(name string, a r.Actor, q Q, xs []*row) (R, error) {
	items := []any{}
	for _, x := range xs {
		projection := clone(x.data)
		if name == "listTaskMaterials" || name == "listFlows" {
			projection["project_ref"] = x.parent
		}
		if name == "listFlows" {
			projection["template_id"] = obj(x.data["template"])["id"]
		}
		if name == "listQuotaAccounts" {
			projection["project_ref"] = obj(x.data["scope"])["project_ref"]
		}
		if !filter(projection, q.Query) {
			continue
		}
		items = append(items, clone(x.data))
	}
	return m.paginate(name, a, q, items)
}
func filter(o O, q O) bool {
	for k, v := range q {
		switch k {
		case "limit", "cursor", "after_sequence", "from", "to":
			continue
		case "q":
			if !strings.Contains(strings.ToLower(str(o["name"])+" "+str(o["description"])), strings.ToLower(str(v))) {
				return false
			}
		case "available":
			if o["access_state"] != nil {
				if (o["access_state"] == "AVAILABLE") != v {
					return false
				}
			} else if v == false {
				return false
			}
		case "runtime_ref":
			found := false
			for _, r := range arr(o["runtime_refs"]) {
				if r == v {
					found = true
				}
			}
			if !found {
				return false
			}
		case "subject_ref":
			if o["subject_ref"] != v && o["employee_id"] != v {
				return false
			}
		default:
			if o[k] != v {
				return false
			}
		}
	}
	if f, ok := q["from"]; ok {
		at, e := time.Parse(time.RFC3339, str(o["occurred_at"]))
		lo, _ := time.Parse(time.RFC3339, str(f))
		hi, _ := time.Parse(time.RFC3339, str(q["to"]))
		if e != nil || at.Before(lo) || !at.Before(hi) {
			return false
		}
	}
	return true
}
func (m *Service) paginate(name string, a r.Actor, q Q, items []any) (R, error) {
	limit := 50
	if n, ok := q.Query["limit"].(float64); ok {
		limit = int(n)
	}
	if limit < 1 || limit > 100 {
		return fault(400003)
	}
	filters := O{}
	for k, v := range q.Query {
		if k != "cursor" && k != "limit" {
			filters[k] = v
		}
	}
	fp := digest([]any{name, q.Path, filters})
	offset := 0
	if token := str(q.Query["cursor"]); token != "" {
		c, ok := m.cursors[token]
		if !ok || !c.expires.After(m.now()) {
			return fault(specconst.CodeInvalidParameter)
		}
		// 跨身份游标不解析内部标识，也不返回上一身份可见项。
		if c.subject != a.ID {
			return fault(specconst.CodeForbidden)
		}
		// 筛选、排序键或授权修订变化要求从首页重查。
		if c.fingerprint != fp || c.revision != m.serial {
			return fault(specconst.CodeInvalidParameter)
		}
		offset = c.offset
	}
	if offset > len(items) {
		return fault(400003)
	}
	end := offset + limit
	var next any
	if end < len(items) {
		id, e := r.NewID()
		if e != nil {
			return R{}, e
		}
		m.cursors[id] = cursor{a.ID, fp, m.serial, end, m.now().Add(10 * time.Minute)}
		next = id
	} else {
		end = len(items)
	}
	return result(O{"items": items[offset:end], "next_cursor": next})
}
func (m *Service) allowed(a r.Actor, name string) bool {
	// Fixture roles only; never used as production policy. Employee writes are
	// scoped to their own tasks; approval and publication identities are separate.
	if target.IsWorkflowDefinitionOperation(name) {
		return false // no Definition source is installed in this fixture
	}
	switch name {
	case "getEnvironment":
		return true
	case "getMe", "listTasks", "getTask", "getTaskOperation", "listTaskMaterials", "listTaskEvents", "previewTask", "startTask", "cancelTask", "continueTask", "claimTask", "getClaim", "renewClaim", "recordClaimEvent", "completeClaim", "delegateHarness", "listTaskArtifacts", "getArtifact", "issueArtifactTicket", "listProjects", "getProject", "listProjectTasks", "listProjectServices", "requestRequirementReview", "getTraceability", "startIndexRun", "startDevTask", "listTemplates", "getTemplateVersion", "recommendTemplates", "listFlows", "startFlow", "getFlow", "confirmMaterials", "resubmitFlow", "reconcileDispatch", "listTodos", "getTodo", "getTodoCount", "listResources", "getResource", "listResourceVersions", "getResourceVersion", "listRelations", "getReviewContext", "listApprovals", "getApproval", "getApprovalInputs", "withdrawApproval", "requestAccess", "listGrants", "fulfillAccess", "listQuotaAccounts", "getQuotaBalance", "fulfillQuotaChange", "getUsageSummary", "listUsage", "getUsage", "listChats", "getChatBinding", "getDecision", "notifyTask", "getNotification", "retrieveKnowledge", "readCitation":
		return true
	case "decideApproval":
		return a.Role == "reviewer"
	case "startPublication", "reconcileOperation", "blockBinding":
		return a.Role == "publisher"
	case "listBindings", "getBinding", "listBindingVersions", "getBindingVersion", "listPipelineCandidates", "previewPlan", "listOperations", "getOperation":
		return a.Role == "owner" || a.Role == "publisher" || a.Role == "reviewer"
	default:
		return a.Role == "owner"
	}
}
func (m *Service) invoke(ctx context.Context, a r.Actor, name string, q Q) (R, error) {
	if e := ctx.Err(); e != nil {
		return R{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return R{}, e
	}
	if name != "getEnvironment" && (a.Scope != m.scope || a.ID == "") {
		return R{}, r.ErrForbidden
	}
	if target.IsWorkflowDefinitionOperation(name) {
		return R{}, r.ErrDependencyUnavailable
	}
	if !m.allowed(a, name) {
		return R{}, r.ErrForbidden
	}
	if env := str(q.Query["environment_ref"]); env != "" && env != m.scope.Environment {
		return R{}, r.ErrForbidden
	}
	// Re-evaluate current resource ownership before looking up an old write key.
	switch name {
	case "submitPlan":
		binding, err := m.get("bindings", q.Path["binding_id"], a, "")
		if err != nil {
			return R{}, err
		}
		resource, err := m.get("resources", str(binding.data["resource_id"]), a, "")
		if err != nil {
			return R{}, err
		}
		if resource.data["owner_ref"] != a.ID {
			return R{}, r.ErrForbidden
		}
	case "editResource", "transferResource", "fulfillTransfer", "createResourceVersion", "editResourceVersion", "submitResourceVersion":
		x, err := m.get("resources", q.Path["resource_id"], a, "")
		if err != nil {
			return R{}, err
		}
		if x.data["owner_ref"] != a.ID {
			return R{}, r.ErrForbidden
		}
	}
	fingerprint := digest([]any{q.Path, q.Query, q.Body, q.IfMatch, q.GovernanceRevision})
	// 键域固定为租户、原环境、可信调用者、操作与目标，跨环境或换身份不共用回执。
	key := digest([]any{a.Scope.Tenant, a.Scope.Environment, a.ID, name,
		q.Path, q.IdempotencyKey})
	if q.IdempotencyKey != "" {
		if old, ok := m.replays[key]; ok {
			if old.fingerprint != fingerprint {
				return fault(409002)
			}
			if e := m.replayAllowed(a, name, q, old.response); e != nil {
				return R{}, e
			}
			if old.fault != nil {
				return R{}, *old.fault
			}
			out := old.response
			out.Data = clone(out.Data)
			return out, nil
		}
	}
	op, _ := m.contract.Operation(name)
	trace := ""
	if q.IdempotencyKey != "" {
		trace = m.id("audit-trace")
		m.audit(a, op, q, trace, "INTENT")
	}
	out, e := m.dispatch(a, name, q)
	if e != nil {
		var f target.Fault
		if q.IdempotencyKey != "" && errors.As(e, &f) && f.OperationID != "" {
			m.replays[key] = replay{fingerprint: fingerprint, fault: &f}
			m.audit(a, op, q, trace, "UNKNOWN")
		} else if trace != "" {
			m.audit(a, op, q, trace, "FAILED")
		}
		return R{}, e
	}
	data, e := target.Normalize(out.Data)
	if e != nil || m.contract.Validate(op.Response, data) != 0 {
		return R{}, r.ErrUpstreamInvalidResponse
	}
	out.Data = data
	if q.IdempotencyKey != "" {
		saved := out
		saved.Data = clone(out.Data)
		m.replays[key] = replay{fingerprint: fingerprint, response: saved}
		m.audit(a, op, q, trace, "OBSERVED")
	}
	return out, nil
}
func (m *Service) audit(a r.Actor, op target.Operation, q Q, trace, outcome string) {
	objectID := trace
	keys := make([]string, 0, len(q.Path))
	for k := range q.Path {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		objectID = q.Path[keys[0]]
	}
	id := m.id("audit")
	m.put("audit", id, "", trace, O{"id": id, "trace_id": trace, "action": op.Action, "object_id": objectID, "actor_ref": a.ID, "occurred_at": m.at(), "outcome": outcome})
}
func (m *Service) replayAllowed(a r.Actor, name string, q Q, out R) error {
	// 演示环境只核对当前可见的任务和确切版本，不把旧租约当成查证权限。
	if name == "completeClaim" && out.Data != nil {
		tid := q.Path["task_id"]
		if _, err := m.get("tasks", tid, a, ""); err != nil {
			return err
		}
		if !m.validArtifacts(a, tid, arr(out.Data["artifact_refs"])) {
			return r.ErrNotFound
		}
	}
	// 票据和委托重放只核验当前范围与有效期，不续期。
	if name == "issueArtifactTicket" || name == "delegateHarness" {
		if !m.future(out.Data["expires_at"]) {
			return r.ErrConflict
		}
	}
	if name == "delegateHarness" && obj(out.Data["context"])["kind"] == "TASK" {
		c := obj(out.Data["context"])
		if _, e := m.liveClaim(a, str(c["task_id"]), str(c["claim_id"]), number(c["epoch"])); e != nil {
			return e
		}
	}
	if name == "claimTask" || name == "renewClaim" {
		if _, e := m.liveClaim(a, str(out.Data["task_id"]), str(out.Data["claim_id"]), number(out.Data["epoch"])); e != nil {
			return e
		}
	}
	return nil
}
func (m *Service) dispatch(a r.Actor, n string, q Q) (R, error) {
	switch n {
	case "getEnvironment":
		return result(O{"environment_ref": m.scope.Environment, "issuer": "https://control-plane.local-target.invalid", "audience": "control-plane-local-target", "api_versions": stringsOf("v2")})
	case "getMe":
		caps := []any{}
		for _, o := range m.contract.Operations {
			if m.allowed(a, o.Name) && !o.Public {
				caps = append(caps, o.Action)
			}
		}
		if len(caps) > 100 {
			caps = caps[:100]
		}
		return result(O{"employee_id": a.ID, "tenant_id": a.Scope.Tenant, "environment_ref": a.Scope.Environment, "display_name": a.ID, "expires_at": iso(m.started.Add(24 * time.Hour)), "policy_revision": "local-policy-v1", "capabilities": caps})
	case "getOverview":
		return m.overview(a)
	case "listTasks", "getTask", "getTaskOperation", "listTaskMaterials", "listTaskEvents", "previewTask", "startTask", "cancelTask", "continueTask", "claimTask", "getClaim", "renewClaim", "recordClaimEvent", "completeClaim", "delegateHarness", "listTaskArtifacts", "getArtifact", "issueArtifactTicket":
		return m.tasks(a, n, q)
	case "listProjects", "getProject", "listProjectTasks", "listProjectServices", "requestRequirementReview", "getTraceability", "startIndexRun", "startDevTask", "listChats", "bindChat", "getChatBinding", "recordDecision", "getDecision", "notifyTask", "getNotification", "retrieveKnowledge", "readCitation":
		return m.projects(a, n, q)
	case "listTemplates", "getTemplateVersion", "recommendTemplates", "listFlows", "startFlow", "getFlow", "confirmMaterials", "resubmitFlow", "reconcileDispatch", "listTodos", "getTodo", "getTodoCount":
		return m.flows(a, n, q)
	case "listResources", "createResource", "getResource", "editResource", "transferResource", "fulfillTransfer", "listResourceVersions", "createResourceVersion", "getResourceVersion", "editResourceVersion", "submitResourceVersion", "listRelations", "getReviewContext", "listConnections", "createConnection", "getConnection", "editConnection", "checkConnection":
		return m.resources(a, n, q)
	case "listBindings", "createBinding", "getBinding", "listBindingVersions", "createBindingVersion", "getBindingVersion", "editBindingVersion", "listPipelineCandidates", "previewPlan", "submitPlan", "startPublication", "listOperations", "getOperation", "reconcileOperation", "blockBinding":
		return m.delivery(a, n, q)
	case "listApprovals", "getApproval", "getApprovalInputs", "decideApproval", "withdrawApproval", "listRoles", "createRole", "getRole", "editRole", "listRoleBindings", "createRoleBinding", "getRoleBinding", "revokeRoleBinding", "requestAccess", "listGrants", "fulfillAccess", "revokeGrant", "listQuotaAccounts", "getQuotaBalance", "requestQuotaChange", "fulfillQuotaChange", "getUsageSummary", "listUsage", "getUsage", "listAudit", "getAuditTrace":
		return m.governance(a, n, q)
	default:
		return R{}, r.ErrDependencyUnavailable
	}
}
func (m *Service) overview(a r.Actor) (R, error) {
	count := func(table, key, state string) int {
		n := 0
		for _, x := range m.rows(table, a, "") {
			if key == "" || x.data[key] == state {
				n++
			}
		}
		return n
	}
	shards := []any{}
	for _, name := range []string{"resources", "approvals", "delivery"} {
		shards = append(shards, O{"source": name, "status": "AVAILABLE", "as_of": m.at(), "code": 0})
	}
	return result(O{"resource_count": count("resources", "", ""), "pending_review_count": count("approvals", "status", "PENDING"), "pending_release_count": count("operations", "status", "QUEUED"), "reconciling_count": count("operations", "status", "RECONCILING"), "published_count": count("operations", "status", "SUCCEEDED"), "shards": shards})
}
func ref(id, version string) O {
	return O{"id": id, "version_id": version, "digest": digest([]string{id, version})}
}
func (m *Service) seed() {
	m.put("projects", ProjectID, "", "", O{"id": ProjectID, "name": "本机演示项目", "description": "仅本地固定测试数据", "allowed_actions": stringsOf("project.read")})
	mat := ref(MaterialID, "demo-material-v1")
	mat["name"] = "测试材料"
	mat["source_ref"] = "demo-source"
	m.put("materials", MaterialID, "", ProjectID, mat)
	revised := ref("demo-material-revised", "demo-material-v2")
	revised["name"] = "修订测试材料"
	revised["source_ref"] = "demo-source"
	m.put("materials", "demo-material-revised", "", ProjectID, revised)
	template := ref(TemplateID, "demo-template-v1")
	template["name"] = "演示模板"
	template["description"] = "本地模板"
	m.put("templates", TemplateID, "", "", template)
	tv := ref(TemplateID, "demo-template-v1")
	tv["name"] = template["name"]
	tv["inputs"] = empty()
	tv["approval_policy_ref"] = "demo-single-owner"
	tv["execution_mode"] = "BACKGROUND"
	// 演示模板只要求项目；不把固定策略、预算和期限作为写入字段。
	tv["launch"] = demoLaunch()
	m.put("templateVersions", "demo-template-v1", "", TemplateID, tv)
	m.put("requirements", RequirementID, "", ProjectID, O{"requirement_id": RequirementID, "spec": ref("demo-spec", "demo-spec-v1"), "evidence": empty(), "task_ids": empty(), "approval_ids": empty()})
	m.put("repositories", RepositoryID, "", ProjectID, O{"id": RepositoryID, "commit_sha": "demo-commit"})
	manifest := O{"origin_ref": "demo-source", "content_ref": ref("demo-content", "demo-content-v1"), "description": "本机服务资源", "relations": empty(), "details": O{"kind": "SERVICE", "service_key": "demo-service", "function_description": "本机服务", "code_relations": empty()}}
	m.put("resources", ResourceID, "", "", O{"id": ResourceID, "kind": "SERVICE", "key": "demo-service", "name": "本机服务", "description": manifest["description"], "owner_ref": "demo-owner", "group_ref": nil, "project_ref": ProjectID, "origin_ref": "demo-source", "risk_level": "LOW", "status": "REGISTERED", "allowed_actions": stringsOf("resource.read", "resource.edit"), "active_version_id": nil, "access_state": "BLOCKED", "compatibility": "COMPATIBLE", "runtime_refs": empty()})
	m.put("versions", "demo-resource-v1", "", ResourceID, O{"id": "demo-resource-v1", "resource_id": ResourceID, "state": "SEALED", "digest": digest(manifest), "manifest": manifest, "registration_approval_id": nil})
	m.put("connections", "demo-connection", "", "", O{"id": "demo-connection", "environment_ref": m.scope.Environment, "provider": "demo", "endpoint": "https://demo.invalid/service", "purpose": "本机模拟目标", "enabled": true})
	m.put("configs", ModelID, "", "", ref(ModelID, "demo-model-v1"))
	// Fixed fixture catalog, already active in the isolated mock domain.
	for _, kind := range []string{"MCP", "SKILL", "PLUGIN"} {
		id := "demo-" + strings.ToLower(kind)
		version := id + "-v1"
		var details O
		switch kind {
		case "MCP":
			details = O{"kind": kind, "protocol_version": "demo-v1", "endpoint_ref": "demo-connection", "tool_keys": stringsOf("search", "read")}
		case "SKILL":
			details = O{"kind": kind, "package_ref": ref("demo-skill-package", "v1"), "runtime_ref": "demo-runtime", "dependency_refs": empty()}
		case "PLUGIN":
			details = O{"kind": kind, "package_ref": ref("demo-plugin-package", "v1"), "host_ref": "demo-host", "interface_version": "v1", "dependency_refs": empty()}
		}
		manifest := O{"origin_ref": "demo-source", "content_ref": ref("demo-content", "demo-content-v1"), "description": "本机模拟运行资源", "relations": empty(), "details": details}
		m.put("resources", id, "", "", O{"id": id, "kind": kind, "key": id, "name": id, "description": manifest["description"], "owner_ref": "demo-owner", "group_ref": nil, "project_ref": ProjectID, "origin_ref": "demo-source", "risk_level": "LOW", "status": "REGISTERED", "allowed_actions": stringsOf("resource.read"), "active_version_id": version, "access_state": "AVAILABLE", "compatibility": "COMPATIBLE", "runtime_refs": stringsOf("demo-runtime")})
		m.put("versions", version, "", id, O{"id": version, "resource_id": id, "state": "SEALED", "digest": digest(manifest), "manifest": manifest, "registration_approval_id": nil})
	}
	// Existing immutable artifact from a completed simulated desktop task.
	a := r.Actor{ID: "demo-employee", Scope: m.scope, Role: "employee"}
	task, _ := m.newTask(a, "OPEN_TASK", ProjectID, "LOCAL", "MODEL", ref("demo-effective-config", "fixture-v1"), empty())
	x := m.tables["tasks"][str(task.Data["task_id"])]
	artifact := ref("demo-artifact", "demo-artifact-v1")
	x.data["artifact_refs"] = []any{clone(artifact)}
	artifact["name"] = "本机模拟成果"
	artifact["media_type"] = "text/plain"
	artifact["size_bytes"] = 15
	m.put("artifacts", "demo-artifact", a.ID, str(x.data["id"]), artifact)
	m.setTask(x, "SUCCEEDED", "本机固定样例已完成")
	m.event(x, "STATE_CHANGED", "本机模拟成果已记录")
	m.put("knowledge", "demo-knowledge", "", "", O{"id": "demo-knowledge"})
	m.put("citations", "demo-citation", "", "demo-knowledge", O{"id": "demo-citation", "document": ref("demo-doc", "demo-doc-v1"), "title": "本机知识样例", "excerpt": "这是本机测试知识，不来自真实知识库。", "source_ref": "demo-source", "fragment_ref": "demo-fragment", "position": "1", "updated_at": m.at()})
}
