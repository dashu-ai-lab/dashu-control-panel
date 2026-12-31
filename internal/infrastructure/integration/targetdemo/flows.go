package targetdemo

import (
	"unicode/utf8"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// 演示只支持已知的单负责人策略；未知或缺失的条件不能按不适用处理。
func demoLaunch() O {
	return O{"project_required": true, "service_input_key": nil, "dependencies": empty(),
		"approval_summary": "任一有权负责人批准", "budget": nil, "deadline": nil}
}

// 试点只支持单份受控文本；不把多份材料的第一份当成完整原稿。
func completeReview(draft O) bool {
	text := str(draft["review_text"])
	return len(arr(draft["material_refs"])) == 1 && text != "" && utf8.RuneCountInString(text) <= 4096
}

func (m *Service) flows(a r.Actor, n string, q Q) (R, error) {
	fid := q.Path["workflow_instance_id"]
	b := q.Body
	switch n {
	case "listTemplates":
		return m.list(n, a, q, m.rows("templates", a, ""))
	case "getTemplateVersion":
		return m.detail("templateVersions", q.Path["version_id"], q.Path["template_id"], a)
	case "recommendTemplates":
		if !m.validMaterials(a, arr(b["material_refs"])) {
			return fault(404001)
		}
		if pid := str(b["project_ref"]); pid != "" {
			if _, e := m.get("projects", pid, a, ""); e != nil {
				return R{}, e
			}
		}
		items := []any{}
		for _, v := range m.rows("templates", a, "") {
			items = append(items, clone(v.data))
		}
		return result(O{"items": items, "next_cursor": nil})
	case "listFlows":
		return m.list(n, a, q, m.rows("flows", a, str(q.Query["project_ref"])))
	case "getFlow":
		return m.reviewFlow(a, fid)
	case "startFlow":
		in := obj(b["input"])
		t, e := m.get("templateVersions", str(in["template_version_id"]), a, str(in["template_id"]))
		if e != nil {
			return R{}, e
		}
		if !equal(t.data["launch"], demoLaunch()) || str(in["project_ref"]) == "" ||
			len(arr(in["material_refs"])) > 1 {
			return fault(409001)
		}
		if t.data["digest"] != in["template_digest"] || len(arr(in["inputs"])) != 0 || !m.validMaterials(a, arr(in["material_refs"])) {
			return fault(409001)
		}
		if pid := str(in["project_ref"]); pid != "" {
			if _, e := m.get("projects", pid, a, ""); e != nil {
				return R{}, e
			}
		}
		op, e := m.newTask(a, "WORKFLOW", in["project_ref"], str(t.data["execution_mode"]), "TEMPLATE_NODES", nil, arr(in["material_refs"]))
		if e != nil {
			return R{}, e
		}
		task := m.tables["tasks"][str(op.Data["task_id"])]
		m.setTask(task, "WAITING_APPROVAL", "等待材料确认")
		fid = m.id("flow")
		draft := m.draft(fid, arr(in["material_refs"]))
		x := m.put("flows", fid, a.ID, str(in["project_ref"]), O{"id": fid, "task_id": task.data["id"], "template": ref(str(in["template_id"]), str(in["template_version_id"])), "status": "WAITING_MATERIAL_CONFIRMATION", "material_refs": in["material_refs"], "current_approval": nil, "dispatch_status": "NOT_STARTED", "dispatch_operation_id": nil, "receipt_ref": nil, "review_draft": draft})
		return view(x)
	case "confirmMaterials", "resubmitFlow":
		x, e := m.get("flows", fid, a, "")
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		draft := obj(x.data["review_draft"])
		if draft == nil || b["submission_digest"] != draft["submission_digest"] || !equal(b["material_refs"], draft["material_refs"]) || !m.validMaterials(a, arr(b["material_refs"])) {
			return fault(409001)
		}
		if n == "confirmMaterials" {
			if x.data["status"] != "WAITING_MATERIAL_CONFIRMATION" || b["resource_id"] != draft["resource_id"] {
				return fault(409001)
			}
		} else {
			old := obj(x.data["current_approval"])
			if x.data["status"] != "RETURNED" || old["approval_id"] != b["returned_approval_id"] || equal(x.data["material_refs"], b["material_refs"]) {
				return fault(409001)
			}
		}
		if !completeReview(draft) {
			return fault(409001)
		}
		// 原稿及审批坐标一起冻结，重提不修改前一次审批输入。
		version := m.id("material-version")
		locked := clone(draft)
		locked["object_id"], locked["object_version"] = fid, version
		locked["policy_version_ref"] = "demo-single-owner"
		ap, e := m.newApproval(a, "workflow.material.confirm", fid, version, locked)
		if e != nil {
			return R{}, e
		}
		current := O{"approval_id": ap.Data["id"], "resource_id": draft["resource_id"], "material_version_id": version, "policy_version_ref": "demo-single-owner", "status": "PENDING"}
		x.data["current_approval"] = current
		x.data["material_refs"] = draft["material_refs"]
		x.data["review_draft"] = nil
		x.data["status"] = "WAITING_APPROVAL"
		m.bump(x)
		return result(O{"current_approval": current})
	case "reconcileDispatch":
		x, e := m.get("flows", fid, a, "")
		if e != nil {
			return R{}, e
		}
		if x.data["dispatch_operation_id"] != b["operation_id"] || x.data["dispatch_status"] != "RECONCILING" && x.data["dispatch_status"] != "PENDING" {
			return fault(409001)
		}
		return view(x)
	case "listTodos":
		return m.list(n, a, q, m.rows("todos", a, ""))
	case "getTodo":
		return m.detail("todos", q.Path["todo_id"], "", a)
	case "getTodoCount":
		count := 0
		for _, x := range m.rows("todos", a, "") {
			if x.data["status"] == "PENDING" && filter(x.data, q.Query) {
				count++
			}
		}
		return result(O{"count": count, "as_of": m.at()})
	}
	return R{}, r.ErrDependencyUnavailable
}

// 负责人只读取其获准的当前审批关联，不披露申请人的下一版草稿。
func (m *Service) reviewFlow(a r.Actor, fid string) (R, error) {
	x := m.tables["flows"][fid]
	if x == nil || visible(x, a) {
		return m.detail("flows", fid, "", a)
	}
	current := obj(x.data["current_approval"])
	ap := m.tables["approvals"][str(current["approval_id"])]
	if ap == nil || a.Role != "reviewer" || !approvalVisible(ap, a) || ap.data["object_id"] != fid {
		return R{}, r.ErrNotFound
	}
	res, err := view(x)
	if err == nil {
		res.Data = clone(res.Data)
		res.Data["review_draft"] = nil
	}
	return res, err
}

func (m *Service) draft(fid string, refs []any) O {
	d := O{"resource_id": ResourceID, "material_refs": refs, "scope": O{"resource_id": ResourceID, "environment_ref": m.scope.Environment}}
	// 仅演示受控文本，原文参与草稿摘要，不能用当前配置重建。
	d["review_text"] = "演示初稿：核对资源使用范围。"
	if len(refs) > 0 && obj(refs[0])["id"] == "demo-material-revised" {
		d["review_text"] = "演示修订稿：补充资源使用范围及影响。"
	}
	d["submission_digest"] = digest([]any{fid, d})
	return d
}

// 原审批读回与决议共用快照校验；只有首次决议需要当前申请仍匹配。
func (m *Service) validReview(a r.Actor, ap *row, deciding bool) bool {
	in := obj(ap.extra["input"])
	refs := arr(in["material_refs"])
	if in["object_id"] != ap.data["object_id"] || in["object_version"] != ap.data["object_version"] ||
		digest(in) != ap.data["input_digest"] || !completeReview(in) ||
		!m.validMaterials(a, refs) || obj(in["scope"])["resource_id"] != in["resource_id"] {
		return false
	}
	if _, err := m.get("resources", str(in["resource_id"]), a, ""); err != nil {
		return false
	}
	if !deciding {
		return true
	}
	flow := m.tables["flows"][str(in["object_id"])]
	if flow == nil || flow.data["status"] != "WAITING_APPROVAL" {
		return false
	}
	current := obj(flow.data["current_approval"])
	return current["approval_id"] == ap.data["id"] && current["material_version_id"] == in["object_version"] &&
		current["policy_version_ref"] == in["policy_version_ref"] && current["resource_id"] == in["resource_id"] &&
		equal(flow.data["material_refs"], refs)
}

func (m *Service) applyFlowDecision(ap *row) {
	if ap.data["action"] != "workflow.material.confirm" {
		return
	}
	x := m.tables["flows"][str(ap.data["object_id"])]
	if x == nil {
		return
	}
	current := obj(x.data["current_approval"])
	if current == nil || current["approval_id"] != ap.data["id"] {
		return
	}
	current["status"] = ap.data["status"]
	task := m.tables["tasks"][str(x.data["task_id"])]
	switch ap.data["status"] {
	case "APPROVED":
		x.data["status"] = "RECONCILING"
		x.data["dispatch_status"] = "RECONCILING"
		x.data["dispatch_operation_id"] = m.id("dispatch")
		if task != nil {
			m.setTask(task, "RECONCILING", "等待权威派发回执")
		}
	case "RETURNED":
		x.data["status"] = "RETURNED"
		x.data["review_draft"] = m.draft(str(x.data["id"]), []any{ref("demo-material-revised", "demo-material-v2")})
	case "WITHDRAWN":
		x.data["status"] = "CANCELLED"
		if task != nil {
			m.setTask(task, "CANCELLED", "审批已撤回")
		}
	}
	m.bump(x)
}
