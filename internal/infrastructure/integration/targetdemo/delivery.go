package targetdemo

import (
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func (m *Service) delivery(a r.Actor, n string, q Q) (R, error) {
	bid, vid := q.Path["binding_id"], q.Path["binding_version_id"]
	b := q.Body
	switch n {
	case "listBindings":
		return m.list(n, a, q, m.rows("bindings", a, ""))
	case "getBinding":
		return m.detail("bindings", bid, "", a)
	case "createBinding":
		res, e := m.get("resources", str(b["resource_id"]), a, "")
		if e != nil {
			return R{}, e
		}
		if res.data["owner_ref"] != a.ID || b["environment_ref"] != m.scope.Environment {
			return fault(403001)
		}
		lane := b["lane_key"]
		if lane == nil {
			lane = "default"
		}
		for _, x := range m.tables["bindings"] {
			if x.data["resource_id"] == b["resource_id"] && x.data["environment_ref"] == b["environment_ref"] && x.data["lane_key"] == lane {
				return fault(409001)
			}
		}
		bid = m.id("binding")
		return view(m.put("bindings", bid, "", "", O{"id": bid, "resource_id": b["resource_id"], "environment_ref": b["environment_ref"], "lane_key": lane, "generation": 0, "active_version_id": nil, "blocked": false, "block_id": nil, "enforcement_status": "NOT_BLOCKED"}))
	case "listBindingVersions":
		if _, e := m.get("bindings", bid, a, ""); e != nil {
			return R{}, e
		}
		return m.list(n, a, q, m.rows("bindingVersions", a, bid))
	case "getBindingVersion":
		return m.detail("bindingVersions", vid, bid, a)
	case "createBindingVersion", "editBindingVersion":
		x, e := m.get("bindings", bid, a, "")
		if e != nil {
			return R{}, e
		}
		res, e := m.get("resources", str(x.data["resource_id"]), a, "")
		if e != nil {
			return R{}, e
		}
		if res.data["owner_ref"] != a.ID {
			return fault(403001)
		}
		config := obj(b["config"])
		if !m.validBindingConfig(a, config) {
			return fault(409001)
		}
		if n == "createBindingVersion" {
			if base := str(b["base_version_id"]); base != "" {
				if _, e := m.get("bindingVersions", base, a, bid); e != nil {
					return R{}, e
				}
			}
			vid = m.id("binding-version")
			return view(m.put("bindingVersions", vid, "", bid, O{"id": vid, "binding_id": bid, "state": "DRAFT", "digest": digest(config), "config": config}))
		}
		v, e := m.get("bindingVersions", vid, a, bid)
		if e != nil {
			return R{}, e
		}
		if !match(v, q) {
			return fault(412001)
		}
		if v.data["state"] != "DRAFT" {
			return fault(409001)
		}
		v.data["config"] = config
		v.data["digest"] = digest(config)
		m.bump(v)
		return view(v)
	case "listPipelineCandidates":
		if _, e := m.get("bindings", bid, a, ""); e != nil {
			return R{}, e
		}
		return R{}, r.ErrDependencyUnavailable
	case "previewPlan":
		return m.plan(a, bid, obj(b["input"]))
	case "submitPlan":
		x, e := m.get("bindings", bid, a, "")
		if e != nil {
			return R{}, e
		}
		s := obj(b["submission"])
		p := m.previews[str(s["preview_digest"])]
		if p == nil || !m.future(p["expires_at"]) || p["binding_id"] != bid || !equal(p["input"], s["input"]) || p["input_digest"] != s["input_digest"] || p["expected_generation"] != s["expected_generation"] || x.data["generation"] != s["expected_generation"] {
			return fault(409001)
		}
		old := clone(p)
		delete(old, "preview_digest")
		if digest([]any{a.Scope, a.ID, old}) != s["preview_digest"] {
			return fault(409001)
		}
		v := m.tables["bindingVersions"][str(obj(p["input"])["binding_version_id"])]
		res := m.tables["versions"][str(obj(p["input"])["resource_version_id"])]
		if v == nil || res == nil || v.parent != bid || res.parent != str(x.data["resource_id"]) || res.data["state"] != "SEALED" || v.data["digest"] != p["binding_digest"] || res.data["digest"] != p["resource_digest"] || !m.validBindingConfig(a, obj(v.data["config"])) {
			return fault(409001)
		}
		v.data["state"] = "SEALED"
		m.bump(v)
		approval, err := m.newApproval(a, "release.execute", bid, rev(x), p)
		if err != nil {
			return R{}, err
		}
		locked := m.tables["approvals"][str(approval.Data["id"])]
		locked.data["input_digest"] = p["input_digest"]
		// Store the reviewed resource and scope alongside the immutable plan,
		// not as a pointer to a later resource/connection configuration.
		locked.extra["resource_id"] = x.data["resource_id"]
		locked.extra["scope"] = O{"resource_id": x.data["resource_id"], "environment_ref": p["environment_ref"]}
		m.bump(locked)
		return view(locked)
	case "startPublication":
		x, e := m.get("bindings", bid, a, "")
		if e != nil {
			return R{}, e
		}
		p := obj(b["publication"])
		ap, e := m.consumeCheck(a, str(p["approval_id"]), "release.execute", bid, str(p["input_digest"]))
		if e != nil {
			return R{}, e
		}
		plan := obj(ap.extra["input"])
		in := obj(plan["input"])
		if plan["expected_generation"] != p["expected_generation"] || x.data["generation"] != p["expected_generation"] || p["input_digest"] != plan["input_digest"] || p["action"] != in["action"] || p["resource_version_id"] != in["resource_version_id"] || p["binding_version_id"] != in["binding_version_id"] || ap.data["object_version"] != rev(x) {
			return fault(409001)
		}
		if x.data["blocked"] == true && p["action"] != "DISABLE" && !(p["action"] == "ENABLE" && in["block_id"] == x.data["block_id"]) {
			return fault(409001)
		}
		id := m.id("release-op")
		receipts := []any{}
		for _, t := range arr(plan["targets"]) {
			v := obj(t)
			receipts = append(receipts, O{"target_ref": v["target_ref"], "required": v["required"], "status": "PENDING", "apply_evidence_ref": nil, "readback_evidence_ref": nil, "observed_at": nil})
		}
		m.put("operations", id, "", bid, O{"id": id, "binding_id": bid, "action": in["action"], "resource_id": ap.extra["resource_id"], "resource_version_id": in["resource_version_id"], "resource_digest": plan["resource_digest"], "binding_version_id": in["binding_version_id"], "binding_digest": plan["binding_digest"], "status": "QUEUED", "expected_generation": p["expected_generation"], "verified_generation": nil, "approval_id": p["approval_id"], "consumption_ref": m.id("consumption"), "input_digest": p["input_digest"], "receipts": receipts, "failure_code": nil})
		ap.extra["consumed"] = true
		if m.unknownReceipt {
			operation := m.tables["operations"][id]
			operation.data["status"] = "RECONCILING"
			m.bump(operation)
			return R{}, target.Fault{Code: 503003, OperationID: id}
		}
		return result(O{"operation_id": id, "status": "QUEUED"})
	case "listOperations":
		return m.list(n, a, q, m.rows("operations", a, ""))
	case "getOperation":
		return m.detail("operations", q.Path["operation_id"], "", a)
	case "reconcileOperation":
		x, e := m.get("operations", q.Path["operation_id"], a, "")
		if e != nil {
			return R{}, e
		}
		if x.data["status"] == "SUCCEEDED" || x.data["status"] == "FAILED" {
			return view(x)
		}
		x.data["status"] = "RECONCILING"
		for _, v := range arr(x.data["receipts"]) {
			obj(v)["status"] = "UNKNOWN"
		}
		m.bump(x)
		return view(x)
	case "blockBinding":
		x, e := m.get("bindings", bid, a, "")
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		if x.data["blocked"] == true {
			return fault(409001)
		}
		x.data["blocked"] = true
		x.data["generation"] = number(x.data["generation"]) + 1
		x.data["block_id"] = m.id("block")
		x.data["enforcement_status"] = "PENDING_CONFIRMATION"
		m.bump(x)
		return view(x)
	}
	return R{}, r.ErrDependencyUnavailable
}
func (m *Service) validBindingConfig(a r.Actor, c O) bool {
	if len(arr(c["targets"])) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range arr(c["targets"]) {
		t := obj(v)
		id := str(t["target_ref"])
		if seen[id] || id != "demo-target" {
			return false
		}
		seen[id] = true
		x, e := m.get("connections", str(t["connection_id"]), a, "")
		if e != nil || x.data["enabled"] != true {
			return false
		}
	}
	for _, k := range []string{"pipeline_ref", "test_pipeline_ref", "rollback_pipeline_ref", "entry_ref"} {
		if c[k] != nil {
			return false
		}
	}
	return true
}
func (m *Service) plan(a r.Actor, bid string, in O) (R, error) {
	x, e := m.get("bindings", bid, a, "")
	if e != nil {
		return R{}, e
	}
	v, e := m.get("bindingVersions", str(in["binding_version_id"]), a, bid)
	if e != nil {
		return R{}, e
	}
	res, e := m.get("versions", str(in["resource_version_id"]), a, str(x.data["resource_id"]))
	if e != nil {
		return R{}, e
	}
	if res.data["state"] != "SEALED" || !m.validBindingConfig(a, obj(v.data["config"])) {
		return fault(409001)
	}
	if in["action"] == "PUBLISH" || in["action"] == "ROLLBACK" {
		return R{}, r.ErrDependencyUnavailable
	}
	if in["action"] == "ENABLE" && (x.data["blocked"] != true || in["block_id"] != x.data["block_id"]) {
		return fault(409001)
	}
	// In this isolated domain fixture the record is in-memory, not a BFF
	// production table. Hash the entire locked input and independently bind
	// the original deadline and verified caller scope to the preview proof.
	out := O{"input": in, "expected_generation": x.data["generation"], "resource_digest": res.data["digest"], "binding_digest": v.data["digest"], "binding_id": bid, "environment_ref": x.data["environment_ref"], "lane_key": x.data["lane_key"], "targets": obj(v.data["config"])["targets"]}
	out["input_digest"] = digest(out)
	out["expires_at"] = m.until(30 * time.Second)
	out["preview_digest"] = digest([]any{a.Scope, a.ID, out})
	for k, p := range m.previews {
		if p["binding_id"] != nil && !m.future(p["expires_at"]) {
			delete(m.previews, k)
		}
	}
	m.previews[str(out["preview_digest"])] = clone(out)
	return result(out)
}
