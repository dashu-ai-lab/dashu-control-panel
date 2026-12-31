package targetdemo

import (
	"sort"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// Two named fixture reviewers are authorized for demo resources. This is an
// explicit test policy, not a claim that a real reviewer role grants ownership.
func approvalVisible(x *row, a r.Actor) bool {
	return x.extra["requester"] == a.ID || a.Role == "reviewer" || a.Role == "publisher" && x.data["action"] == "release.execute"
}
func (m *Service) approval(a r.Actor, id string) (*row, error) {
	x := m.tables["approvals"][id]
	if x == nil || !approvalVisible(x, a) {
		return nil, r.ErrNotFound
	}
	if x.data["status"] == "PENDING" && !m.future(x.data["expires_at"]) {
		x.data["status"] = "EXPIRED"
		x.data["allowed_actions"] = empty()
		m.bump(x)
		m.closeTodos(id, "INVALIDATED")
	}
	return x, nil
}
func (m *Service) newApproval(a r.Actor, action, id, version string, input O) (R, error) {
	aid := m.id("approval")
	x := m.put("approvals", aid, "", "", O{"id": aid, "object_id": id, "object_version": version, "input_digest": digest(input), "action": action, "status": "PENDING", "expires_at": m.until(24 * time.Hour), "allowed_actions": stringsOf("approval.decide", "approval.withdraw")})
	x.extra = O{"input": clone(input), "requester": a.ID, "consumed": false}
	for _, reviewer := range []string{"demo-reviewer", "demo-reviewer_2"} {
		if reviewer == a.ID {
			continue
		}
		todo := m.id("todo")
		// 待办仅保存原坐标，不存原稿或可直接执行的链接。
		item := O{
			"id": todo, "kind": "APPROVAL", "object_id": id, "object_version": version,
			"approval_id": aid, "title": "本机审批", "project_ref": nil, "requester_ref": a.ID,
			"status": "PENDING", "due_at": x.data["expires_at"], "allowed_actions": stringsOf("approval.decide"),
		}
		if action == "workflow.material.confirm" {
			item["review_target"] = O{"workflow_instance_id": id, "material_version_id": version}
		}
		m.put("todos", todo, reviewer, aid, item)
	}
	return view(x)
}
func (m *Service) closeTodos(aid, status string) {
	for _, t := range m.tables["todos"] {
		if t.parent == aid && t.data["status"] == "PENDING" {
			t.data["status"] = status
			t.data["allowed_actions"] = empty()
			m.bump(t)
		}
	}
}
func (m *Service) consumeCheck(a r.Actor, id, action, objectID, inputDigest string) (*row, error) {
	x, e := m.approval(a, id)
	if e != nil {
		return nil, e
	}
	if x.data["action"] != action || objectID != "" && x.data["object_id"] != objectID || x.data["input_digest"] != inputDigest || x.data["status"] != "APPROVED" || !m.future(x.data["expires_at"]) || x.extra["consumed"] == true {
		return nil, r.ErrConflict
	}
	if x.extra["requester"] != a.ID && !(action == "release.execute" && a.Role == "publisher") {
		return nil, r.ErrForbidden
	}
	return x, nil
}

const (
	grantEmployee     = "EMPLOYEE"
	grantOrganization = "ORGANIZATION"
)

// 授权对象与操作者是不同主体。这里仅解析本机夹具已知的账号和组织。
func (m *Service) grantSubject(a r.Actor, in O) (string, bool) {
	kind, ref := str(in["subject_kind"]), str(in["subject_ref"])
	switch kind {
	case "", grantEmployee:
		return grantEmployee, knownActor(ref)
	case grantOrganization:
		return grantOrganization, ref != "" && ref == a.Scope.Team
	default:
		return "", false
	}
}

// 清单按当前组织过滤；不把组织授权拆为多个个人授权记录。
func (m *Service) subjectGrants(a r.Actor) []*row {
	out := []*row{}
	for _, x := range m.tables["grants"] {
		if x.data["subject_kind"] == grantOrganization {
			if a.Scope.Team != "" && x.data["subject_ref"] == a.Scope.Team {
				out = append(out, x)
			}
		} else if visible(x, a) {
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return rowID(out[i].data) < rowID(out[j].data) })
	return out
}

func (m *Service) governance(a r.Actor, n string, q Q) (R, error) {
	b := q.Body
	aid := q.Path["approval_id"]
	switch n {
	case "listApprovals":
		xs := []*row{}
		for _, x := range m.rows("approvals", a, "") {
			if approvalVisible(x, a) {
				v, _ := m.approval(a, str(x.data["id"]))
				xs = append(xs, v)
			}
		}
		return m.list(n, a, q, xs)
	case "getApproval":
		x, e := m.approval(a, aid)
		if e != nil {
			return R{}, e
		}
		// 演示策略仅允许原申请人和实际退回人读取意见，不写入列表共用对象。
		res, err := view(x)
		if err == nil && x.data["status"] == "RETURNED" &&
			(x.extra["requester"] == a.ID || x.extra["returned_by"] == a.ID) {
			if reason, ok := x.extra["return_reason"]; ok {
				res.Data = clone(res.Data)
				res.Data["return_reason"] = reason
			}
		}
		return res, err
	case "getApprovalInputs":
		x, e := m.approval(a, aid)
		if e != nil {
			return R{}, e
		}
		// Only the fixture's authorized reviewers and separate publishers
		// can inspect these inputs; approval visibility alone is insufficient.
		// 原申请人仅有本流程材料读权，不取得审批资格。
		ownReview := x.data["action"] == "workflow.material.confirm" && x.extra["requester"] == a.ID
		publisher := a.Role == "publisher" && x.data["action"] == "release.execute"
		if !ownReview && (x.extra["requester"] == a.ID || a.Role != "reviewer" && !publisher) {
			return fault(403001)
		}
		projection := O{"approval_id": aid, "object_id": x.data["object_id"], "object_version": x.data["object_version"], "input_digest": x.data["input_digest"]}
		in := obj(x.extra["input"])
		if in == nil {
			return R{}, r.ErrDependencyUnavailable
		}
		switch x.data["action"] {
		case "workflow.material.confirm":
			if !m.validReview(a, x, false) {
				return fault(409001)
			}
			projection["kind"] = "WORKFLOW_REVIEW"
			for _, key := range []string{"resource_id", "scope", "material_refs", "review_text",
				"submission_digest", "policy_version_ref"} {
				projection[key] = in[key]
			}
		case "release.execute":
			if in["binding_id"] != x.data["object_id"] || in["input_digest"] != x.data["input_digest"] || x.extra["resource_id"] == nil || x.extra["scope"] == nil {
				return R{}, r.ErrDependencyUnavailable
			}
			if _, e := m.get("resources", str(x.extra["resource_id"]), a, ""); e != nil {
				return R{}, e
			}
			projection["kind"], projection["resource_id"], projection["scope"], projection["plan"] = "PUBLICATION", x.extra["resource_id"], x.extra["scope"], in
		case "resource.transfer":
			// 仅核验原快照，当前资源读取只用于验权，不替换原负责人。
			if digest(in) != x.data["input_digest"] || in["resource_id"] != x.data["object_id"] ||
				in["governance_revision"] != x.data["object_version"] {
				return R{}, r.ErrDependencyUnavailable
			}
			if _, e := m.get("resources", str(in["resource_id"]), a, ""); e != nil {
				return R{}, e
			}
			projection["kind"] = "RESOURCE_TRANSFER"
			for _, key := range []string{"resource_id", "governance_revision", "old_owner_ref", "new_owner_ref", "scope", "reason"} {
				projection[key] = in[key]
			}
		case "grant.fulfill":
			if digest(in) != x.data["input_digest"] || in["resource_id"] != x.data["object_id"] {
				return R{}, r.ErrDependencyUnavailable
			}
			if _, e := m.get("resources", str(in["resource_id"]), a, ""); e != nil {
				return R{}, e
			}
			projection["kind"], projection["grant_action"] = "RESOURCE_ACCESS", in["action"]
			for _, k := range []string{"subject_kind", "subject_ref", "resource_id", "resource_version_id", "scope", "tool_key", "expires_at", "reason"} {
				projection[k] = in[k]
			}
		default:
			return fault(409001)
		}
		return R{Data: clone(projection), ETag: etag(x)}, nil
	case "decideApproval", "withdrawApproval":
		x, e := m.approval(a, aid)
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		if x.data["status"] != "PENDING" {
			return fault(409001)
		}
		if n == "withdrawApproval" {
			if x.extra["requester"] != a.ID {
				return fault(403001)
			}
			x.data["status"] = "WITHDRAWN"
		} else {
			if x.extra["requester"] == a.ID || a.Role != "reviewer" {
				return fault(403001)
			}
			if b["object_version"] != x.data["object_version"] || b["input_digest"] != x.data["input_digest"] {
				return fault(409001)
			}
			if x.data["action"] == "workflow.material.confirm" && !m.validReview(a, x, true) {
				return fault(409001)
			}
			if b["action"] == "APPROVE" {
				x.data["status"] = "APPROVED"
			} else {
				x.data["status"] = "RETURNED"
				// 决议意见与原审批一起保存，重提不覆盖原记录。
				x.extra["return_reason"], x.extra["returned_by"] = b["reason"], a.ID
			}
		}
		x.data["allowed_actions"] = empty()
		m.bump(x)
		m.closeTodos(aid, "COMPLETED")
		m.applyFlowDecision(x)
		return view(x)
	case "listRoles":
		return m.list(n, a, q, m.rows("roles", a, ""))
	case "getRole":
		return m.detail("roles", q.Path["role_id"], "", a)
	case "createRole":
		if !m.validActions(arr(b["actions"])) {
			return fault(400003)
		}
		for _, x := range m.tables["roles"] {
			if x.data["name"] == b["name"] {
				return fault(409001)
			}
		}
		id := m.id("role")
		return view(m.put("roles", id, "", "", O{"id": id, "name": b["name"], "actions": b["actions"]}))
	case "editRole":
		x, e := m.get("roles", q.Path["role_id"], a, "")
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		if b["actions"] != nil && !m.validActions(arr(b["actions"])) {
			return fault(400003)
		}
		for _, k := range []string{"name", "actions"} {
			if v, ok := b[k]; ok {
				x.data[k] = v
			}
		}
		m.bump(x)
		return view(x)
	case "listRoleBindings":
		return m.list(n, a, q, m.rows("roleBindings", a, ""))
	case "getRoleBinding":
		return m.detail("roleBindings", q.Path["role_binding_id"], "", a)
	case "createRoleBinding":
		if _, e := m.get("roles", str(b["role_id"]), a, ""); e != nil {
			return R{}, e
		}
		kind, valid := m.grantSubject(a, b)
		if !valid || !m.validScope(a, obj(b["scope"])) || !m.future(b["expires_at"]) {
			return fault(400003)
		}
		id := m.id("role-binding")
		return view(m.put("roleBindings", id, "", "", O{
			"id": id, "role_id": b["role_id"], "subject_kind": kind, "subject_ref": b["subject_ref"],
			"scope": b["scope"], "expires_at": b["expires_at"], "status": "ACTIVE",
		}))
	case "revokeRoleBinding":
		x, e := m.get("roleBindings", q.Path["role_binding_id"], a, "")
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		if x.data["status"] != "ACTIVE" {
			return fault(409001)
		}
		x.data["status"] = "REVOKED"
		m.bump(x)
		return view(x)
	case "requestAccess":
		kind, valid := m.grantSubject(a, b)
		self := kind == grantEmployee && b["subject_ref"] == a.ID
		organizationManager := kind == grantOrganization && a.Role == "owner"
		if !valid || !(self || organizationManager) || !m.validScope(a, obj(b["scope"])) || !m.future(b["expires_at"]) {
			return fault(403001)
		}
		rid := str(b["resource_id"])
		x, e := m.get("resources", rid, a, "")
		if e != nil {
			return R{}, e
		}
		if scope := obj(b["scope"]); scope["resource_id"] != rid {
			return fault(400003)
		}
		if v := str(b["resource_version_id"]); v != "" {
			if _, e := m.get("versions", v, a, rid); e != nil {
				return R{}, e
			}
		}
		if b["tool_key"] != nil {
			return R{}, r.ErrDependencyUnavailable
		}
		if !m.validActions([]any{b["action"]}) {
			return fault(400003)
		}
		input := clone(b)
		input["subject_kind"] = kind
		return m.newApproval(a, "grant.fulfill", rid, rev(x), input)
	case "listGrants":
		return m.list(n, a, q, m.subjectGrants(a))
	case "fulfillAccess":
		x, e := m.consumeCheck(a, aid, "grant.fulfill", "", str(b["input_digest"]))
		if e != nil {
			return R{}, e
		}
		in := obj(x.extra["input"])
		resource, e := m.get("resources", str(in["resource_id"]), a, "")
		if e != nil {
			return R{}, e
		}
		if _, valid := m.grantSubject(a, in); !valid {
			return fault(403001)
		}
		if rev(resource) != x.data["object_version"] || !m.future(in["expires_at"]) {
			return fault(409001)
		}
		id := m.id("grant")
		out := m.put("grants", id, str(in["subject_ref"]), "", O{
			"id": id, "subject_kind": in["subject_kind"], "subject_ref": in["subject_ref"],
			"resource_id": in["resource_id"], "resource_version_id": in["resource_version_id"],
			"action": in["action"], "tool_key": in["tool_key"], "scope": in["scope"],
			"approval_id": aid, "expires_at": in["expires_at"], "status": "ACTIVE",
		})
		x.extra["consumed"] = true
		return view(out)
	case "revokeGrant":
		x := m.tables["grants"][q.Path["grant_id"]]
		if x == nil || x.data["subject_kind"] == grantOrganization && x.data["subject_ref"] != a.Scope.Team {
			return fault(404001)
		}
		if x.data["status"] != "ACTIVE" {
			return fault(409001)
		}
		x.data["status"] = "REVOKED"
		m.bump(x)
		return view(x)
	case "listQuotaAccounts":
		return m.list(n, a, q, m.rows("quotas", a, ""))
	case "getQuotaBalance":
		return m.detail("balances", q.Path["account_id"], "", a)
	case "requestQuotaChange":
		if !knownActor(str(b["subject_ref"])) || !m.validScope(a, obj(b["scope"])) {
			return fault(400003)
		}
		start, e := time.Parse(time.RFC3339, str(b["period_start"]))
		end, e2 := time.Parse(time.RFC3339, str(b["period_end"]))
		if e != nil || e2 != nil || !end.After(start) {
			return fault(400003)
		}
		id := str(b["account_id"])
		version := "new-account"
		if id != "" {
			x := m.tables["balances"][id]
			old := m.tables["quotas"][id]
			if x == nil || old == nil {
				return fault(404001)
			}
			if b["baseline_config_revision"] != x.data["config_revision"] {
				return fault(409001)
			}
			for _, k := range []string{"scope", "subject_ref", "unit", "period_start", "period_end"} {
				if !equal(old.data[k], b[k]) {
					return fault(409001)
				}
			}
			version = str(x.data["config_revision"])
		} else {
			if b["baseline_config_revision"] != nil {
				return fault(400003)
			}
			id = m.id("quota")
		}
		return m.newApproval(a, "quota.fulfill", id, version, b)
	case "fulfillQuotaChange":
		x, e := m.consumeCheck(a, aid, "quota.fulfill", "", str(b["input_digest"]))
		if e != nil {
			return R{}, e
		}
		in := obj(x.extra["input"])
		id := str(x.data["object_id"])
		balance := m.tables["balances"][id]
		if balance != nil && balance.data["config_revision"] != x.data["object_version"] || balance == nil && x.data["object_version"] != "new-account" {
			return fault(409001)
		}
		owner := str(in["subject_ref"])
		limit := in["absolute_limit"]
		m.put("quotas", id, owner, "", O{"id": id, "scope": in["scope"], "subject_ref": owner, "unit": in["unit"], "period_start": in["period_start"], "period_end": in["period_end"], "limit": limit})
		y := m.put("balances", id, owner, "", O{"account_id": id, "unit": in["unit"], "limit": limit, "settled": "0", "reserved": "0", "remaining": limit, "as_of": m.at(), "config_revision": m.id("quota-config")})
		x.extra["consumed"] = true
		return view(y)
	case "getUsageSummary":
		if subject := str(q.Query["subject_ref"]); subject != "" && subject != a.ID {
			return fault(403001)
		}
		return result(O{"unit": q.Query["unit"], "settled": "0", "reserved": "0", "unknown_count": 0, "as_of": m.at()}) // explicit empty local fixture; no external invocations
	case "listUsage":
		if subject := str(q.Query["subject_ref"]); subject != "" && subject != a.ID {
			return fault(403001)
		}
		return m.list(n, a, q, m.rows("usage", a, ""))
	case "getUsage":
		return m.detail("usage", q.Path["invocation_id"], "", a)
	case "listAudit":
		return m.list(n, a, q, m.rows("audit", a, ""))
	case "getAuditTrace":
		xs := m.rows("audit", a, q.Path["trace_id"])
		if len(xs) == 0 {
			return fault(404001)
		}
		return m.list(n, a, q, xs)
	}
	return R{}, r.ErrDependencyUnavailable
}
func (m *Service) validActions(xs []any) bool {
	if len(xs) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range xs {
		s := str(v)
		if seen[s] {
			return false
		}
		seen[s] = true
		ok := false
		for _, op := range m.contract.Operations {
			if op.Action == s {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
func (m *Service) validScope(a r.Actor, s O) bool {
	if len(s) == 0 || s["environment_ref"] != m.scope.Environment {
		return false
	}
	if id := str(s["resource_id"]); id != "" {
		if _, e := m.get("resources", id, a, ""); e != nil {
			return false
		}
	}
	if id := str(s["project_ref"]); id != "" {
		if _, e := m.get("projects", id, a, ""); e != nil {
			return false
		}
	}
	return s["data_scope_ref"] == nil
}
