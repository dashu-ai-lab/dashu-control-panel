package targetdemo

import (
	"sort"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func (m *Service) tasks(a r.Actor, n string, q Q) (R, error) {
	tid := q.Path["task_id"]
	id := q.Path["artifact_id"]
	cid := q.Path["claim_id"]
	switch n {
	case "listTasks":
		return m.list(n, a, q, m.rows("tasks", a, ""))
	case "getTask":
		return m.detail("tasks", tid, "", a)
	case "getTaskOperation":
		return m.detail("taskOperations", q.Path["operation_id"], "", a)
	case "listTaskMaterials":
		return m.list(n, a, q, m.rows("materials", a, str(q.Query["project_ref"])))
	case "previewTask":
		return m.taskPreview(a, q.Body)
	case "startTask", "continueTask":
		return m.submitTask(a, tid, q.Body)
	case "cancelTask":
		t, e := m.get("tasks", tid, a, "")
		if e != nil {
			return R{}, e
		}
		if terminal(str(t.data["status"])) || t.data["status"] == "CANCEL_REQUESTED" {
			return view(t)
		}
		claimed := false
		for _, claim := range m.rows("claims", a, tid) {
			if claim.data["attempt_id"] == t.data["attempt_id"] {
				claimed = true
				break
			}
		}
		if t.data["status"] == "QUEUED" && !claimed {
			m.setTask(t, "CANCELLED", "CANCELLED")
			m.event(t, "STATE_CHANGED", "未领取任务已取消")
			return view(t)
		}
		m.setTask(t, "CANCEL_REQUESTED", "取消已请求")
		m.event(t, "CANCEL_REQUESTED", "已请求取消")
		return view(t)
	case "listTaskEvents":
		if _, e := m.get("tasks", tid, a, ""); e != nil {
			return R{}, e
		}
		items := []any{}
		xs := m.rows("events", a, tid)
		sort.Slice(xs, func(i, j int) bool { return number(xs[i].data["sequence"]) < number(xs[j].data["sequence"]) })
		for _, x := range xs {
			items = append(items, clone(x.data))
		}
		return m.eventPage(a, q, items)
	case "claimTask":
		t, e := m.get("tasks", tid, a, "")
		if e != nil {
			return R{}, e
		}
		if t.data["execution_mode"] != "LOCAL" || t.data["attempt_id"] != q.Body["attempt_id"] || t.data["status"] != "QUEUED" && t.data["status"] != "RUNNING" {
			return fault(409001)
		}
		epoch := float64(1)
		for _, x := range m.rows("claims", a, tid) {
			if m.future(x.data["expires_at"]) {
				return fault(409001)
			}
			if number(x.data["epoch"]) >= epoch {
				epoch = number(x.data["epoch"]) + 1
			}
		}
		cid = m.id("claim")
		x := m.put("claims", cid, a.ID, tid, O{"claim_id": cid, "task_id": tid, "attempt_id": t.data["attempt_id"], "epoch": epoch, "expires_at": m.until(60 * time.Second), "delegation_ref": m.id("local-execution")})
		// A lease is permission to run, not evidence that execution started.
		t.data["stage"] = "CLAIMED"
		t.data["updated_at"] = m.at()
		m.bump(t)
		return view(x)
	case "getClaim":
		x, e := m.liveClaim(a, tid, cid, 0)
		if e != nil {
			return R{}, r.ErrNotFound
		}
		return view(x)
	case "renewClaim":
		if number(q.Body["epoch"]) < 1 {
			return fault(400003)
		}
		x, e := m.liveClaim(a, tid, cid, number(q.Body["epoch"]))
		if e != nil {
			return R{}, e
		}
		x.data["expires_at"] = m.until(60 * time.Second)
		m.bump(x)
		return view(x)
	case "recordClaimEvent":
		v := obj(q.Body["event"])
		if number(v["epoch"]) < 1 || number(v["sequence"]) < 1 {
			return fault(400003)
		}
		x, e := m.liveClaim(a, tid, cid, number(v["epoch"]))
		if e != nil {
			return R{}, e
		}
		t, _ := m.get("tasks", tid, a, "")
		eventID := "event:" + str(v["event_id"])
		if old := obj(x.extra[eventID]); old != nil {
			if !equal(old, v) {
				return fault(409002)
			}
			return view(t)
		}
		previous, kind := number(x.extra["sequence"]), str(v["type"])
		if number(v["sequence"]) != previous+1 || (previous == 0) != (kind == "STARTED") || t.data["status"] == "CANCEL_REQUESTED" {
			return fault(409001)
		}
		x.extra[eventID] = clone(v)
		x.extra["sequence"] = v["sequence"]
		m.bump(x)
		m.setTask(t, "RUNNING", "EXECUTING")
		m.event(t, kind, str(v["summary"]))
		return view(t)
	case "completeClaim":
		if number(q.Body["epoch"]) < 1 {
			return fault(400003)
		}
		x, e := m.liveClaim(a, tid, cid, number(q.Body["epoch"]))
		if e != nil {
			return R{}, e
		}
		t, _ := m.get("tasks", tid, a, "")
		if !m.validArtifacts(a, tid, arr(q.Body["artifact_refs"])) {
			return fault(409001)
		}
		outcome := str(q.Body["outcome"])
		failure := q.Body["failure_code"]
		if outcome == "FAILED" {
			if failure == nil || !m.validFailureCode(int(number(failure))) {
				return fault(400003)
			}
		} else if failure != nil {
			return fault(400003)
		}
		if t.data["status"] == "CANCEL_REQUESTED" && outcome != "CANCELLED" {
			return fault(409001)
		}
		t.data["artifact_refs"] = q.Body["artifact_refs"]
		m.setTask(t, outcome, "结果已记录")
		op := m.tables["taskOperations"][str(t.data["operation_id"])]
		op.data["failure_code"] = failure
		m.bump(op)
		x.data["expires_at"] = m.at()
		m.bump(x)
		m.event(t, "STATE_CHANGED", "结果已记录")
		return view(t)
	case "listTaskArtifacts":
		if _, e := m.get("tasks", tid, a, ""); e != nil {
			return R{}, e
		}
		return m.list(n, a, q, m.rows("artifacts", a, tid))
	case "getArtifact":
		return m.detail("artifacts", id, "", a)
	case "issueArtifactTicket":
		x, e := m.get("artifacts", id, a, "")
		if e != nil {
			return R{}, e
		}
		if x.data["version_id"] != q.Body["version_id"] || x.data["digest"] != q.Body["digest"] {
			return fault(409001)
		}
		// No actual artifact read service exists in this process. Never issue a URL
		// that suggests a working, authorized download channel.
		return R{}, r.ErrDependencyUnavailable
	case "delegateHarness":
		context := obj(q.Body["context"])
		target := obj(q.Body["target"])
		config := obj(target["runtime_config_ref"])
		models := empty()
		selected := empty()
		if context["kind"] == "TASK" {
			claim, e := m.liveClaim(a, str(context["task_id"]), str(context["claim_id"]), number(context["epoch"]))
			if e != nil {
				return R{}, e
			}
			t, _ := m.get("tasks", str(context["task_id"]), a, "")
			if claim.data["attempt_id"] != context["attempt_id"] || !equal(config, t.data["runtime_config_ref"]) || t.data["status"] == "CANCEL_REQUESTED" {
				return fault(409001)
			}
			selected = arr(t.extra["runtime_resources"])
		} else {
			if context["session_id"] != "demo-session-"+a.ID {
				return fault(403001)
			}
			if !equal(config, m.tables["configs"][ModelID].data) {
				found := false
				for _, p := range m.previews {
					if !equal(config, p["effective_runtime_config_ref"]) || !m.future(p["expires_at"]) {
						continue
					}
					copy := clone(p)
					delete(copy, "preview_digest")
					if digest([]any{a.ID, copy}) != p["preview_digest"] {
						continue
					}
					selected = arr(obj(p["input"])["runtime_resources"])
					found = true
					break
				}
				if !found {
					return fault(403001)
				}
			}
		}
		audience := "local-demo-model-gateway"
		if target["kind"] == "MCP_GATEWAY" {
			audience = "local-demo-mcp-gateway"
			for _, v := range arr(target["resource_ids"]) {
				permitted := false
				for _, s := range selected {
					selection := obj(s)
					if selection["kind"] == "MCP" && obj(selection["resource_ref"])["id"] == v {
						permitted = true
					}
				}
				if !permitted {
					return fault(403001)
				}
			}
		} else {
			models = append(models, ref("demo-model-resource", "demo-model-version"))
		}
		return result(O{"delegation_ref": m.id("demo-delegation"), "execution_subject": "HARNESS", "audience": audience, "environment_ref": m.scope.Environment, "context": context, "target": target, "model_refs": models, "expires_at": m.until(30 * time.Second), "policy_revision": "local-policy-v1"})
	}
	return R{}, r.ErrDependencyUnavailable
}
func terminal(s string) bool { return s == "SUCCEEDED" || s == "FAILED" || s == "CANCELLED" }
func (m *Service) validFailureCode(code int) bool {
	for _, op := range m.contract.Operations {
		for _, v := range op.Errors {
			if code == v {
				return true
			}
		}
	}
	return false
}
func (m *Service) liveClaim(a r.Actor, tid, cid string, epoch float64) (*row, error) {
	x, e := m.get("claims", cid, a, tid)
	if e != nil {
		return nil, e
	}
	t, e := m.get("tasks", tid, a, "")
	if e != nil {
		return nil, e
	}
	if !m.future(x.data["expires_at"]) || epoch != 0 && number(x.data["epoch"]) != epoch || t.data["attempt_id"] != x.data["attempt_id"] || terminal(str(t.data["status"])) {
		return nil, r.ErrConflict
	}
	return x, nil
}
func (m *Service) validArtifacts(a r.Actor, tid string, refs []any) bool {
	for _, v := range refs {
		o := obj(v)
		x, e := m.get("artifacts", str(o["id"]), a, tid)
		if e != nil || x.data["version_id"] != o["version_id"] || x.data["digest"] != o["digest"] {
			return false
		}
	}
	return true
}
func (m *Service) validMaterials(a r.Actor, refs []any) bool {
	for _, v := range refs {
		o := obj(v)
		x, e := m.get("materials", str(o["id"]), a, "")
		if e != nil || x.data["version_id"] != o["version_id"] || x.data["digest"] != o["digest"] {
			return false
		}
	}
	return true
}

// The local catalog exposes only seeded, explicitly active fixture selections.
func (m *Service) validRuntimeResources(selections []any) bool {
	seen := map[string]bool{}
	for _, raw := range selections {
		s := obj(raw)
		ref := obj(s["resource_ref"])
		id := str(ref["id"])
		if seen[id] {
			return false
		}
		seen[id] = true
		x := m.tables["resources"][id]
		v := m.tables["versions"][str(ref["version_id"])]
		if x == nil || v == nil || v.parent != id || x.data["kind"] != s["kind"] || x.data["access_state"] != "AVAILABLE" || x.data["active_version_id"] != ref["version_id"] || v.data["state"] != "SEALED" || v.data["digest"] != ref["digest"] {
			return false
		}
		details := obj(obj(v.data["manifest"])["details"])
		for _, tool := range arr(s["tool_keys"]) {
			found := false
			for _, allowed := range arr(details["tool_keys"]) {
				if allowed == tool {
					found = true
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}
func (m *Service) taskPreview(a r.Actor, b O) (R, error) {
	in := obj(b["input"])
	if in["kind"] == "REQUIREMENT" && in["project_ref"] == nil {
		return fault(400002)
	}
	if pid := str(in["project_ref"]); pid != "" {
		if _, e := m.get("projects", pid, a, ""); e != nil {
			return R{}, e
		}
	}
	if !equal(in["runtime_config_ref"], m.tables["configs"][ModelID].data) || !m.validRuntimeResources(arr(in["runtime_resources"])) {
		return fault(409001)
	}
	if !m.validMaterials(a, arr(in["material_refs"])) {
		return fault(404001)
	}
	if cont := obj(b["continuation"]); cont != nil {
		t, e := m.get("tasks", str(cont["parent_task_id"]), a, "")
		if e != nil {
			return R{}, e
		}
		if !terminal(str(t.data["status"])) || len(arr(cont["artifact_refs"])) == 0 || !m.validArtifacts(a, str(t.data["id"]), arr(cont["artifact_refs"])) {
			return fault(409001)
		}
	}
	effective := ref("demo-effective-config", digest([]any{in["runtime_config_ref"], in["runtime_resources"]})[7:])
	out := O{"input": in, "input_digest": digest(in), "budget": O{"status": "AVAILABLE", "estimated_units": "1.00", "unit": "demo-unit"}, "allowed_execution_modes": stringsOf("LOCAL", "BACKGROUND"), "missing_permissions": empty(), "blocking_issues": empty(), "expected_outputs": stringsOf("本机模拟成果"), "expires_at": m.until(30 * time.Second), "continuation": b["continuation"], "effective_runtime_config_ref": effective}
	out["preview_digest"] = digest([]any{a.ID, out})
	m.previews[str(out["preview_digest"])] = clone(out)
	return result(out)
}
func (m *Service) submitTask(a r.Actor, tid string, b O) (R, error) {
	sub := obj(b["submission"])
	in := obj(sub["input"])
	p := m.previews[str(sub["preview_digest"])]
	if p == nil || !m.future(p["expires_at"]) || !equal(p["input"], in) {
		return fault(409001)
	}
	copy := clone(p)
	delete(copy, "preview_digest")
	if digest([]any{a.ID, copy}) != sub["preview_digest"] {
		return fault(409001)
	}
	// 预览只绑定原任务和确切版本，不让续改替换已终结的父任务。
	if tid != "" {
		if err := m.checkContinuation(a, tid, in, b, p); err != nil {
			return R{}, err
		}
	} else if p["continuation"] != nil {
		return fault(409001)
	}
	out, err := m.newTask(a, str(in["kind"]), in["project_ref"], str(in["execution_mode"]),
		"MODEL", p["effective_runtime_config_ref"], arr(in["material_refs"]))
	if err != nil {
		return R{}, err
	}
	// 演示服务在同一临界区保存新根与来源。原键重放先查已保存的回执。
	delete(m.previews, str(sub["preview_digest"]))
	child := m.tables["tasks"][str(out.Data["task_id"])]
	child.extra["runtime_resources"] = in["runtime_resources"]
	if tid != "" {
		child.extra["continuation"] = clone(obj(p["continuation"]))
		child.data["stage"] = "等待续改"
	}
	return out, nil
}

// 首次受理重新核对父任务状态、项目及原成果；同键重放不再消耗预览。
func (m *Service) checkContinuation(a r.Actor, tid string, in, b, preview O) error {
	parent, err := m.get("tasks", tid, a, "")
	if err != nil {
		return err
	}
	if !terminal(str(parent.data["status"])) || parent.data["kind"] != in["kind"] ||
		parent.data["project_ref"] != in["project_ref"] {
		return r.ErrConflict
	}
	refs := arr(b["artifact_refs"])
	if len(refs) == 0 || !equal(preview["continuation"], O{"parent_task_id": tid, "artifact_refs": refs}) ||
		!m.validArtifacts(a, tid, refs) {
		return r.ErrConflict
	}
	return nil
}

func (m *Service) newTask(a r.Actor, kind string, project any, mode, profile string, config any, materials []any) (R, error) {
	id := m.id("task")
	x := m.put("tasks", id, a.ID, str(project), O{"id": id, "kind": kind, "project_ref": project, "status": "QUEUED", "stage": "等待执行", "attempt_id": m.id("attempt"), "execution_mode": mode, "operation_id": m.id("task-op"), "material_refs": materials, "artifact_refs": empty(), "snapshot_sequence": 0, "updated_at": m.at(), "allowed_actions": stringsOf("task.read", "task.cancel"), "runtime_profile": profile, "runtime_config_ref": config})
	return m.acceptTask(x)
}
func (m *Service) acceptTask(t *row) (R, error) {
	op := str(t.data["operation_id"])
	m.put("taskOperations", op, t.owner, str(t.data["id"]), O{"id": op, "task_id": t.data["id"], "status": "QUEUED", "failure_code": nil, "updated_at": m.at()})
	return result(O{"task_id": t.data["id"], "operation_id": op, "status": "QUEUED"})
}
func (m *Service) setTask(t *row, state, stage string) {
	t.data["status"] = state
	t.data["stage"] = stage
	t.data["updated_at"] = m.at()
	m.bump(t)
	x := m.tables["taskOperations"][str(t.data["operation_id"])]
	if x != nil && (state == "QUEUED" || state == "RUNNING" || state == "RECONCILING" || terminal(state)) {
		x.data["status"] = state
		x.data["updated_at"] = m.at()
		m.bump(x)
	}
}
func (m *Service) event(t *row, kind, summary string) {
	seq := number(t.data["snapshot_sequence"]) + 1
	t.data["snapshot_sequence"] = seq
	t.data["updated_at"] = m.at()
	m.bump(t)
	id := m.id("event")
	m.put("events", id, t.owner, str(t.data["id"]), O{"event_id": id, "sequence": seq, "task_id": t.data["id"], "attempt_id": t.data["attempt_id"], "type": kind, "occurred_at": m.at(), "summary": summary, "artifact_ref": nil})
}
func (m *Service) eventPage(a r.Actor, q Q, items []any) (R, error) {
	lower := number(q.Query["after_sequence"])
	if lower > 0 {
		start := 0
		for start < len(items) && number(obj(items[start])["sequence"]) <= lower {
			start++
		}
		delete(q.Query, "after_sequence")
		if q.Query["cursor"] != nil {
			return fault(400003)
		}
		if start > 0 {
			filters := O{}
			for k, v := range q.Query {
				if k != "limit" {
					filters[k] = v
				}
			}
			fp := digest([]any{"listTaskEvents", q.Path, filters})
			id, e := r.NewID()
			if e != nil {
				return R{}, e
			}
			m.cursors[id] = cursor{a.ID, fp, m.serial, start, m.now().Add(10 * time.Minute)}
			q.Query["cursor"] = id
		}
	} else {
		delete(q.Query, "after_sequence")
	}
	return m.paginate("listTaskEvents", a, q, items)
}
