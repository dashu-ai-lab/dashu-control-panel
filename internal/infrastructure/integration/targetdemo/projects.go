package targetdemo

import (
	"path"
	"strings"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func (m *Service) projects(a r.Actor, n string, q Q) (R, error) {
	pid, tid := q.Path["project_id"], q.Path["task_id"]
	b := q.Body
	if pid != "" {
		if _, e := m.get("projects", pid, a, ""); e != nil {
			return R{}, e
		}
	}
	switch n {
	case "listProjects":
		return m.list(n, a, q, m.rows("projects", a, ""))
	case "getProject":
		return m.detail("projects", pid, "", a)
	case "listProjectTasks":
		return m.list(n, a, q, m.rows("tasks", a, pid))
	case "listProjectServices":
		xs := []*row{}
		for _, x := range m.rows("resources", a, "") {
			if x.data["project_ref"] == pid && x.data["kind"] == "SERVICE" {
				xs = append(xs, x)
			}
		}
		return m.list(n, a, q, xs)
	case "requestRequirementReview":
		id := q.Path["requirement_id"]
		x, e := m.get("requirements", id, a, "")
		if e != nil {
			return R{}, e
		}
		if !equal(b["spec"], x.data["spec"]) || len(arr(b["evidence"])) != 0 {
			return fault(409001)
		}
		ap, e := m.newApproval(a, "development.create", id, str(obj(b["spec"])["version_id"]), b)
		if e == nil {
			x.data["approval_ids"] = append(arr(x.data["approval_ids"]), ap.Data["id"])
			m.bump(x)
		}
		return ap, e
	case "getTraceability":
		return m.detail("requirements", q.Path["requirement_id"], "", a)
	case "startIndexRun":
		x, e := m.get("repositories", q.Path["repository_id"], a, "")
		if e != nil {
			return R{}, e
		}
		if b["commit_sha"] != x.data["commit_sha"] || !repoPath(str(b["path"])) {
			return fault(409001)
		}
		return m.newTask(a, "DEVELOPMENT", x.parent, "BACKGROUND", "NO_MODEL", nil, empty())
	case "startDevTask":
		req, e := m.get("requirements", str(b["requirement_id"]), a, "")
		if e != nil {
			return R{}, e
		}
		repo, e := m.get("repositories", str(b["repository_id"]), a, req.parent)
		if e != nil {
			return R{}, e
		}
		if b["base_commit"] != repo.data["commit_sha"] || !equal(req.data["spec"], b["spec"]) || !equal(b["runtime_config_ref"], m.tables["configs"][ModelID].data) || len(arr(b["paths"])) == 0 {
			return fault(409001)
		}
		for _, p := range arr(b["paths"]) {
			if !repoPath(str(p)) {
				return fault(403001)
			}
		}
		ap, e := m.approval(a, str(b["approval_id"]))
		if e != nil {
			return R{}, e
		}
		if ap.data["action"] != "development.create" || ap.data["object_id"] != b["requirement_id"] || ap.data["status"] != "APPROVED" || ap.extra["requester"] != a.ID || !m.future(ap.data["expires_at"]) || !equal(obj(ap.extra["input"])["spec"], b["spec"]) {
			return fault(409001)
		}
		out, e := m.newTask(a, "DEVELOPMENT", req.parent, str(b["execution_mode"]), "MODEL", ref("demo-effective-config", digest(b["runtime_config_ref"])[7:23]), empty())
		if e == nil {
			ap.extra["consumed"] = true
			req.data["task_ids"] = append(arr(req.data["task_ids"]), out.Data["task_id"])
			m.bump(req)
		}
		return out, e
	case "listChats":
		return m.list(n, a, q, m.rows("chats", a, pid))
	case "getChatBinding":
		return m.detail("chats", q.Path["chat_binding_id"], pid, a)
	case "bindChat":
		if b["provider"] != "demo" || b["conversation_ref"] != "demo-conversation" {
			return R{}, r.ErrDependencyUnavailable
		}
		for _, x := range m.rows("chats", a, pid) {
			if x.data["conversation_ref"] == b["conversation_ref"] {
				return fault(409001)
			}
		}
		id := m.id("chat-binding")
		return view(m.put("chats", id, "", pid, O{"id": id, "project_id": pid, "conversation_ref": b["conversation_ref"], "provider": b["provider"]}))
	case "recordDecision":
		if !equal(b["evidence_ref"], ref("demo-message", "demo-message-v1")) {
			return R{}, r.ErrDependencyUnavailable
		}
		id := m.id("decision")
		return view(m.put("decisions", id, "", pid, O{"id": id, "project_id": pid, "evidence_ref": b["evidence_ref"], "summary": b["summary"]}))
	case "getDecision":
		return m.detail("decisions", q.Path["decision_id"], pid, a)
	case "notifyTask":
		t, e := m.get("tasks", tid, a, "")
		if e != nil {
			return R{}, e
		}
		if _, e := m.get("chats", str(b["chat_binding_id"]), a, str(t.data["project_ref"])); e != nil {
			return R{}, e
		}
		if !m.validArtifacts(a, tid, arr(b["artifact_refs"])) {
			return fault(409001)
		}
		id := m.id("notification")
		return view(m.put("notifications", id, a.ID, tid, O{"id": id, "task_id": tid, "status": "PENDING", "receipt_ref": nil}))
	case "getNotification":
		if _, e := m.get("tasks", tid, a, ""); e != nil {
			return R{}, e
		}
		return m.detail("notifications", q.Path["notification_id"], tid, a)
	case "retrieveKnowledge":
		if id := str(b["project_ref"]); id != "" {
			if _, e := m.get("projects", id, a, ""); e != nil {
				return R{}, e
			}
		}
		items := []any{}
		for _, v := range arr(b["resource_ids"]) {
			id := str(v)
			if _, e := m.get("knowledge", id, a, ""); e != nil {
				return R{}, e
			}
			for _, x := range m.rows("citations", a, id) {
				if strings.Contains(str(x.data["excerpt"])+str(x.data["title"]), str(b["query"])) {
					items = append(items, clone(x.data))
				}
			}
		}
		limit := 10
		if b["limit"] != nil {
			limit = int(number(b["limit"]))
		}
		if len(items) > limit {
			items = items[:limit]
		}
		return result(O{"items": items, "next_cursor": nil})
	case "readCitation":
		return m.detail("citations", q.Path["citation_id"], "", a)
	}
	return R{}, r.ErrDependencyUnavailable
}
func repoPath(s string) bool {
	return s != "" && s != "." && !strings.HasPrefix(s, "/") && !strings.Contains(s, "\\") && path.Clean(s) == s && s != ".." && !strings.HasPrefix(s, "../")
}
