package targetdemo

import (
	"net/url"
	"strings"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func (m *Service) resources(a r.Actor, n string, q Q) (R, error) {
	rid, vid, cid := q.Path["resource_id"], q.Path["version_id"], q.Path["connection_id"]
	b := q.Body
	switch n {
	case "listResources":
		if a.Role != "owner" {
			for _, k := range []string{"owner_ref", "group_ref", "origin_ref", "status", "runtime_ref"} {
				if q.Query[k] != nil {
					return fault(403001)
				}
			}
		}
		return m.list(n, a, q, m.rows("resources", a, ""))
	case "getResource":
		x, e := m.get("resources", rid, a, "")
		if e != nil {
			return R{}, e
		}
		out, _ := view(x)
		if a.Role != "owner" || x.data["owner_ref"] != a.ID {
			out.GovernanceRevision = ""
		}
		return out, nil
	case "createResource":
		if b["owner_ref"] != a.ID {
			return fault(403001)
		}
		kind := str(b["kind"])
		if kind == "MODEL" || kind == "AGENT" || kind == "KNOWLEDGE_BASE" {
			return R{}, r.ErrDependencyUnavailable
		}
		if pid := str(b["project_ref"]); pid != "" {
			if _, e := m.get("projects", pid, a, ""); e != nil {
				return R{}, e
			}
		}
		manifest := obj(b["initial_manifest"])
		if !m.validManifest(a, kind, manifest) {
			return fault(409001)
		}
		key := strings.ToLower(str(b["key"]))
		for _, x := range m.tables["resources"] {
			if x.data["kind"] == kind && x.data["key"] == key {
				return fault(409001)
			}
		}
		rid = m.id("resource")
		x := m.put("resources", rid, "", "", O{"id": rid, "kind": kind, "key": key, "name": b["name"], "description": manifest["description"], "owner_ref": a.ID, "group_ref": b["group_ref"], "project_ref": b["project_ref"], "origin_ref": manifest["origin_ref"], "risk_level": b["risk_level"], "status": "REGISTERED", "allowed_actions": stringsOf("resource.read", "resource.edit"), "active_version_id": nil, "access_state": "BLOCKED", "compatibility": "UNKNOWN", "runtime_refs": empty()})
		m.addVersion(rid, manifest)
		return view(x)
	case "editResource", "transferResource", "fulfillTransfer":
		x, e := m.get("resources", rid, a, "")
		if e != nil {
			return R{}, e
		}
		if x.data["owner_ref"] != a.ID {
			return fault(403001)
		}
		if !governanceMatch(x, q) {
			return fault(412001)
		}
		switch n {
		case "editResource":
			for _, k := range []string{"name", "risk_level"} {
				if v, ok := b[k]; ok {
					x.data[k] = v
				}
			}
			m.bump(x)
			return view(x)
		case "transferResource":
			newOwner := str(b["new_owner_ref"])
			if newOwner == a.ID || !knownActor(newOwner) {
				return fault(400003)
			}
			// 移交摘要覆盖申请时的归属及治理修订，审批读回不再取现任负责人。
			input := O{
				"resource_id": rid, "governance_revision": rev(x), "old_owner_ref": x.data["owner_ref"],
				"new_owner_ref": newOwner, "reason": b["reason"], "scope": O{"resource_id": rid},
			}
			return m.newApproval(a, "resource.transfer", rid, rev(x), input)
		case "fulfillTransfer":
			ap, e := m.consumeCheck(a, str(b["approval_id"]), "resource.transfer", rid, str(b["input_digest"]))
			if e != nil {
				return R{}, e
			}
			if ap.data["object_version"] != rev(x) {
				return fault(409001)
			}
			x.data["owner_ref"] = obj(ap.extra["input"])["new_owner_ref"]
			m.bump(x)
			ap.extra["consumed"] = true
			return view(x)
		}
	case "listResourceVersions":
		if _, e := m.get("resources", rid, a, ""); e != nil {
			return R{}, e
		}
		return m.list(n, a, q, m.rows("versions", a, rid))
	case "getResourceVersion":
		if _, e := m.get("resources", rid, a, ""); e != nil {
			return R{}, e
		}
		return m.detail("versions", vid, rid, a)
	case "createResourceVersion", "editResourceVersion", "submitResourceVersion":
		parent, e := m.get("resources", rid, a, "")
		if e != nil {
			return R{}, e
		}
		if parent.data["owner_ref"] != a.ID {
			return fault(403001)
		}
		if n == "createResourceVersion" {
			if base := str(b["base_version_id"]); base != "" {
				if _, e := m.get("versions", base, a, rid); e != nil {
					return R{}, e
				}
			}
			manifest := obj(b["manifest"])
			if !m.validManifest(a, str(parent.data["kind"]), manifest) || manifest["origin_ref"] != parent.data["origin_ref"] {
				return fault(409001)
			}
			return view(m.addVersion(rid, manifest))
		}
		x, e := m.get("versions", vid, a, rid)
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		if x.data["state"] != "DRAFT" {
			return fault(409001)
		}
		if n == "editResourceVersion" {
			manifest := obj(b["manifest"])
			if !m.validManifest(a, str(parent.data["kind"]), manifest) || manifest["origin_ref"] != parent.data["origin_ref"] {
				return fault(409001)
			}
			x.data["manifest"] = manifest
			x.data["digest"] = digest(manifest)
		} else {
			x.data["state"] = "SEALED"
		}
		m.bump(x)
		return view(x)
	case "listRelations":
		if _, e := m.get("resources", rid, a, ""); e != nil {
			return R{}, e
		}
		items := []any{}
		for _, v := range m.rows("versions", a, "") {
			for _, rel := range arr(obj(v.data["manifest"])["relations"]) {
				rel := obj(rel)
				local := str(v.data["id"])
				remote := str(rel["version_id"])
				if v.parent == rid && (q.Query["version_id"] == nil || q.Query["version_id"] == local) {
					if _, e := m.get("versions", remote, a, str(rel["resource_id"])); e == nil {
						items = append(items, O{"direction": "OUTBOUND", "local_version_id": local, "resource_id": rel["resource_id"], "version_id": remote, "purpose": rel["purpose"]})
					}
				} else if rel["resource_id"] == rid && (q.Query["version_id"] == nil || q.Query["version_id"] == remote) {
					items = append(items, O{"direction": "INBOUND", "local_version_id": remote, "resource_id": v.parent, "version_id": local, "purpose": rel["purpose"]})
				}
			}
		}
		return m.paginate(n, a, q, items)
	case "getReviewContext":
		if _, e := m.get("resources", rid, a, ""); e != nil {
			return R{}, e
		}
		return R{}, r.ErrDependencyUnavailable // no real Git/CI evidence in the fixture
	case "listConnections":
		if a.Role != "owner" {
			return fault(403001)
		}
		return m.list(n, a, q, m.rows("connections", a, ""))
	case "getConnection":
		return m.detail("connections", cid, "", a)
	case "createConnection":
		if b["environment_ref"] != m.scope.Environment || !managedEndpoint(str(b["endpoint"])) || b["credential_ref"] != "demo-credential" {
			return fault(403001)
		}
		cid = m.id("connection")
		return view(m.put("connections", cid, "", "", O{"id": cid, "environment_ref": b["environment_ref"], "provider": b["provider"], "endpoint": b["endpoint"], "purpose": b["purpose"], "enabled": true}))
	case "editConnection":
		x, e := m.get("connections", cid, a, "")
		if e != nil {
			return R{}, e
		}
		if !match(x, q) {
			return fault(412001)
		}
		if b["credential_ref"] != nil && b["credential_ref"] != "demo-credential" {
			return fault(403001)
		}
		for _, k := range []string{"purpose", "enabled"} {
			if v, ok := b[k]; ok {
				x.data[k] = v
			}
		}
		m.bump(x)
		return view(x)
	case "checkConnection":
		if _, e := m.get("connections", cid, a, ""); e != nil {
			return R{}, e
		}
		return result(O{"status": "UNAVAILABLE", "checked_at": m.at(), "code": 503003})
	}
	return R{}, r.ErrDependencyUnavailable
}
func knownActor(id string) bool {
	switch id {
	case "demo-owner", "demo-reviewer", "demo-reviewer_2", "demo-publisher", "demo-employee", "demo-employee_2":
		return true
	}
	return false
}
func managedEndpoint(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Host == "demo.invalid" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}
func (m *Service) addVersion(rid string, manifest O) *row {
	id := m.id("version")
	return m.put("versions", id, "", rid, O{"id": id, "resource_id": rid, "state": "DRAFT", "digest": digest(manifest), "manifest": manifest, "registration_approval_id": nil})
}
func (m *Service) validManifest(a r.Actor, kind string, manifest O) bool {
	if obj(manifest["details"])["kind"] != kind || manifest["origin_ref"] != "demo-source" || !equal(manifest["content_ref"], ref("demo-content", "demo-content-v1")) {
		return false
	}
	for _, rel := range arr(manifest["relations"]) {
		o := obj(rel)
		if _, e := m.get("versions", str(o["version_id"]), a, str(o["resource_id"])); e != nil {
			return false
		}
	}
	return true
}
