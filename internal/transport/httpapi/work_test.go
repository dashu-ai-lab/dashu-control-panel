package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	w "control-plane-api/internal/application/work"
	r "control-plane-api/internal/domain/resource"
	"control-plane-api/internal/infrastructure/integration/demo"
	"control-plane-api/internal/transport/httpapi"
)

func TestWorkflowHTTPVersionAndResourceOwnerApproval(t *testing.T) {
	for _, version := range []string{"v1", "v2"} {
		t.Run(version, func(t *testing.T) { testWorkHTTP(t, version) })
	}
}
func testWorkHTTP(t *testing.T, version string) {
	scope := r.Scope{Tenant: "t", Team: "project", Environment: "test"}
	owner := r.Actor{Scope: scope, ID: "employee", Role: "employee"}
	auth := demo.NewAuth(map[string]r.Actor{"employee": owner, "admin": {Scope: scope, ID: "admin", Role: "owner"}, "other": {Scope: scope, ID: "other", Role: "employee"}, "tech": {Scope: scope, ID: "tech", Role: "reviewer"}, "business": {Scope: scope, ID: "business", Role: "reviewer"}, "self": {Scope: scope, ID: owner.ID, Role: "reviewer"}, "unrelated": {Scope: scope, ID: "unrelated", Role: "reviewer"}, "different-env": {Scope: r.Scope{Tenant: "t", Team: "project", Environment: "prod"}, ID: "tech", Role: "reviewer"}, "employee-prod": {Scope: r.Scope{Tenant: "t", Team: "project", Environment: "prod"}, ID: owner.ID, Role: owner.Role}})
	mock := demo.NewWorkWithDispatchScenario(map[string][]string{demo.DemoApprovalResource: {"tech", "business", owner.ID}, "another-resource": {"unrelated"}}, true)
	admin := demo.NewPanel(false)
	environment := httpapi.Environment{Ref: scope.Environment, Issuer: "https://control-plane.local-demo.invalid", Audience: "control-plane-local-demo", APIVersions: []string{"v1", "v2"}}
	h := httpapi.NewWithEnvironment(admin, admin, admin, auth, environment, w.Services{Tasks: mock, ConfirmedTasks: mock, Templates: mock, Workflows: mock, Reviews: mock})
	request := func(method, path, role, key, body string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+role)
		q.Header.Set("Idempotency-Key", key)
		q.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, q)
		return rec
	}
	call := func(method, path, role, key, body string, status int, out any) {
		t.Helper()
		res := request(method, path, role, key, body)
		if res.Code != status {
			t.Fatalf("%s %s: got %d want %d %s", method, path, res.Code, status, res.Body.String())
		}
		if version == "v2" {
			checkV2(t, res, out)
			return
		}
		if out != nil {
			if e := json.Unmarshal(res.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
	}
	decodeResponse := func(rec *httptest.ResponseRecorder, out any) error {
		if version == "v2" {
			checkV2(t, rec, out)
			return nil
		}
		return json.Unmarshal(rec.Body.Bytes(), out)
	}
	get, post := http.MethodGet, http.MethodPost
	base := "/api/" + version
	call(get, base+"/me", "employee", "", "", 200, nil)
	if version == "v2" {
		for _, authorization := range []string{"", "Bearer not-a-demo-token", "Bearer different-env"} {
			q := httptest.NewRequest(get, base+"/environment", nil)
			q.Header.Set("Authorization", authorization)
			q.Header.Set("X-Environment", "untrusted")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, q)
			var fields map[string]json.RawMessage
			checkV2(t, rec, &fields)
			if rec.Code != 200 || len(fields) != 4 || string(fields["environment_ref"]) != `"test"` || string(fields["issuer"]) != `"https://control-plane.local-demo.invalid"` || string(fields["audience"]) != `"control-plane-local-demo"` || string(fields["api_versions"]) != `["v1","v2"]` {
				t.Fatalf("unexpected public environment: %d %s", rec.Code, rec.Body.String())
			}
		}
	} else {
		call(get, base+"/environment", "", "", "", 401, nil)
		call(get, base+"/environment", "employee", "", "", 200, nil)
	}
	call(get, base+"/task-materials", "employee", "", "", 200, nil)
	call(get, base+"/workflow-templates", "employee", "", "", 200, nil)
	call(get, base+"/artifacts/unknown", "employee", "", "", 404, nil)
	if version == "v1" {
		call(post, base+"/tasks/unknown/continuations", "employee", "unknown", `{"instruction":"整理","material_ref":"demo-material-1"}`, 404, nil)
	}
	var link w.WorkspaceLink
	call(get, base+"/workspace-links?kind=DIFY_STUDIO", "employee", "", "", 403, nil)
	call(get, base+"/workspace-links?kind=DIFY_STUDIO", "tech", "", "", 403, nil)
	call(get, base+"/workspace-links?kind=OTHER", "admin", "", "", 400, nil)
	call(get, base+"/workspace-links?kind=DIFY_STUDIO", "admin", "", "", 200, &link)
	if link.State != "UNCONFIGURED" || link.URL != "" {
		t.Fatal("unconfigured studio must not fabricate an endpoint")
	}
	configured := httpapi.New(admin, admin, admin, auth, w.Services{StudioURL: "http://127.0.0.1:3000/apps", Tasks: mock, ConfirmedTasks: mock, Templates: mock, Workflows: mock, Reviews: mock})
	q := httptest.NewRequest(get, base+"/workspace-links?kind=DIFY_STUDIO", nil)
	q.Header.Set("Authorization", "Bearer admin")
	response := httptest.NewRecorder()
	configured.ServeHTTP(response, q)
	if response.Code != 200 || decodeResponse(response, &link) != nil || link.State != "CONFIGURED" || link.URL != "http://127.0.0.1:3000/apps" {
		t.Fatal("configured studio reference missing")
	}
	flows := base + "/workflow-instances"
	decide := func(id string) string { return base + "/approvals/" + id + "/decisions" }
	var templates []w.Template
	call(post, base+"/workflow-templates/recommendations", "employee", "", `{"intent":"联合评审"}`, 200, &templates)
	if len(templates) != 1 {
		t.Fatal("recommendation missing")
	}
	var list []w.Flow
	call(get, flows, "employee", "", "", 200, &list)
	if len(list) != 0 {
		t.Fatal("recommendation created instance")
	}
	var flow w.Flow
	input := `{"template_id":"joint-review","template_version":"v1","material_ref":"demo-material-1","title":"评审"}`
	call(post, flows, "employee", "", input, 400, nil)
	call(post, flows, "employee", "expired", strings.Replace(input, `"v1"`, `"v0"`, 1), 400, nil)
	created := request(post, flows, "employee", "start", input)
	if created.Code != 201 || decodeResponse(created, &flow) != nil || flow.ID == "" || created.Header().Get("Location") != flows+"/"+flow.ID {
		t.Fatalf("missing workflow creation receipt: %d %s", created.Code, created.Body.String())
	}
	id := flow.ID
	call(get, created.Header().Get("Location"), "employee", "", "", 200, nil)
	if len(flow.Reviews) != 1 || flow.ResourceID != demo.DemoApprovalResource {
		t.Fatal("expected one approval bound to the demo resource")
	}
	oldApproval := flow.Reviews[0].ID
	var replay w.Flow
	call(post, flows, "employee", "start", input, 201, &replay)
	if replay.ID != id {
		t.Fatal("start replay changed instance")
	}
	call(get, flows+"/"+id, "other", "", "", 404, nil)
	var todos []w.Todo
	for _, role := range []string{"tech", "business"} {
		call(get, base+"/todos", role, "", "", 200, &todos)
		if len(todos) != 1 || todos[0].ReviewID != oldApproval || todos[0].ResourceID != flow.ResourceID || todos[0].MaterialVersion != 1 {
			t.Fatal("owners must see the same approval request")
		}
	}
	approve1 := `{"action":"APPROVE","material_version":1}`
	call(get, flows+"/"+id, "unrelated", "", "", 404, nil)
	call(post, decide(oldApproval), "unrelated", "wrong-resource", approve1, 403, nil)
	call(post, decide(oldApproval), "different-env", "wrong-environment", approve1, 404, nil)
	call(post, decide(oldApproval), "self", "self-approve", approve1, 403, nil)
	call(post, decide(oldApproval), "business", "empty-return", `{"action":"RETURN","material_version":1}`, 400, nil)
	call(post, decide(oldApproval), "business", "return", `{"action":"RETURN","material_version":1,"reason":"revise"}`, 200, &flow)
	if flow.State != "RETURNED" || flow.DispatchID != "" {
		t.Fatal("returned workflow released")
	}
	call(post, flows+"/"+id+"/resubmissions", "employee", "wrong-version", `{"material_ref":"demo-material-2","expected_version":2}`, 409, nil)
	call(post, flows+"/"+id+"/resubmissions", "employee", "revise", `{"material_ref":"demo-material-2","expected_version":1}`, 200, &flow)
	if flow.MaterialVersion != 2 || len(flow.History) != 1 || flow.History[0].Reviews[0].Reason != "revise" || flow.Reviews[0].ID == oldApproval {
		t.Fatal("revision did not invalidate prior approval")
	}
	newApproval := flow.Reviews[0].ID
	call(post, decide(oldApproval), "tech", "stale-old", approve1, 409, nil)
	call(post, decide(newApproval), "tech", "stale-version", approve1, 409, nil)
	approve2 := `{"action":"APPROVE","material_version":2}`
	var wg sync.WaitGroup
	type result struct {
		role     string
		response *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	for _, role := range []string{"tech", "business"} {
		wg.Add(1)
		go func(role string) {
			defer wg.Done()
			results <- result{role, request(post, decide(newApproval), role, "approve2", approve2)}
		}(role)
	}
	wg.Wait()
	close(results)
	winner := ""
	for r := range results {
		switch r.response.Code {
		case 200:
			var f w.Flow
			if winner != "" || decodeResponse(r.response, &f) != nil || f.DispatchID == "" || f.State != "APPROVED" {
				t.Fatal("only the first valid decision may approve and dispatch")
			}
			winner = r.role
		case 409:
		default:
			t.Fatalf("concurrent approval %d %s", r.response.Code, r.response.Body.String())
		}
	}
	if winner == "" {
		t.Fatal("one resource owner must suffice")
	}
	call(get, flows+"/"+id, "employee", "", "", 200, &flow)
	if flow.State != "APPROVED" || flow.DispatchState != "RECONCILING" || flow.DispatchID == "" || flow.DispatchReceipt != "" {
		t.Fatal("lost response must not be shown as a successful dispatch")
	}
	dispatch := flow.DispatchID
	check := flows + "/" + id + "/dispatch-reconciliations"
	body := `{"operation_id":"` + dispatch + `"}`
	call(post, check, "other", "check", body, 404, nil)
	call(post, check, "employee", "wrong-operation", `{"operation_id":"wrong"}`, 409, nil)
	call(post, check, "employee", "check", body, 200, &flow)
	if flow.DispatchID != dispatch || flow.DispatchState != "DISPATCHED" || flow.DispatchReceipt == "" {
		t.Fatal("reconciliation did not recover the original dispatch")
	}
	call(post, check, "employee", "check-again", body, 200, &replay)
	if replay.DispatchID != dispatch || replay.DispatchReceipt != flow.DispatchReceipt {
		t.Fatal("reconciliation changed the original receipt")
	}
	call(post, decide(newApproval), winner, "approve2", approve2, 200, &replay)
	if replay.DispatchID != dispatch {
		t.Fatal("same key must replay the original dispatch")
	}
	call(post, decide(newApproval), winner, "repeat-different-key", approve2, 409, nil)
	call(get, flows+"/"+id, "employee", "", "", 200, &flow)
	if flow.DispatchID != dispatch {
		t.Fatal("duplicate approval changed dispatch")
	}
	for _, role := range []string{"tech", "business"} {
		call(get, base+"/todos", role, "", "", 200, &todos)
		if len(todos) != 0 {
			t.Fatal("the shared request remains actionable after approval")
		}
	}
	// Preview is read-only, uses trusted actor scope, and never creates a task.
	var tasks []w.Task
	var confirmed w.ConfirmedPreview
	previewPath := base + "/task-drafts/preview"
	taskBody := `{"instruction":"整理","material_ref":"demo-material-1"}`
	key := "task-command-0001"
	if version == "v2" {
		call(post, previewPath, "employee", "", taskBody, 400, nil)
		encode := func(v any) string {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		input := w.ConfirmedInput{Kind: "OPEN_TASK", Instruction: "整理", ExecutionMode: "LOCAL", MaterialRefs: []w.VersionRef{}, RuntimeConfigRef: demo.DemoModelRef("demo-model-a"), RuntimeResources: []w.RuntimeSelection{}}
		body := encode(map[string]any{"input": input})
		call(post, previewPath, "tech", "", body, 403, nil)
		call(post, previewPath, "employee", "", body, 200, &confirmed)
		if confirmed.InputDigest == confirmed.PreviewDigest || confirmed.EffectiveRuntimeConfigRef == nil || confirmed.ExpiresAt.IsZero() {
			t.Fatalf("invalid preview: %+v", confirmed)
		}
		submit := func(in w.ConfirmedInput) string {
			return encode(map[string]any{"submission": map[string]any{"input": in, "preview_digest": confirmed.PreviewDigest}})
		}
		taskBody = submit(input)
		changed := input
		changed.RuntimeConfigRef = demo.DemoModelRef("demo-model-b")
		call(post, base+"/tasks", "employee", key, submit(changed), 409, nil)
		call(post, base+"/tasks", "other", key, taskBody, 409, nil)
		call(post, base+"/tasks", "employee-prod", key, taskBody, 409, nil)
		call(post, base+"/tasks", "employee", "short", taskBody, 400, nil)
		call(post, base+"/tasks/unknown/continuations", "employee", key, `{"artifact_refs":[],`+taskBody[1:], 409, nil)
		withoutAuthority := httpapi.NewWithEnvironment(admin, admin, admin, auth, environment, w.Services{Tasks: mock})
		q := httptest.NewRequest(post, previewPath, strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer employee")
		q.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		withoutAuthority.ServeHTTP(res, q)
		if res.Code != 503 || !strings.Contains(res.Body.String(), `"code":503003`) {
			t.Fatalf("missing authority did not fail closed: %d %s", res.Code, res.Body.String())
		}
	} else {
		var preview w.TaskPreview
		call(post, previewPath, "employee", "", taskBody, 200, &preview)
		if !preview.Mock || preview.ExecutionMode != "local-mock" || preview.EnvironmentRef != "test" || preview.MaterialRef != "demo-material-1" || preview.Instruction != "整理" || preview.MaterialName == "" {
			t.Fatalf("unexpected preview: %+v", preview)
		}
		call(post, previewPath, "employee", "", `{"instruction":"整理","material_ref":"invalid"}`, 400, nil)
		call(post, previewPath, "tech", "", taskBody, 403, nil)
	}
	call(post, base+"/tasks", "tech", key, taskBody, 403, nil)
	call(get, base+"/tasks", "employee", "", "", 200, &tasks)
	if len(tasks) != 0 {
		t.Fatal("preview created a task")
	}
	accept := request(post, base+"/tasks", "employee", key, taskBody)
	type acceptance struct {
		w.Task
		TaskID      string `json:"task_id"`
		OperationID string `json:"operation_id"`
		Status      string `json:"status"`
	}
	var receipt acceptance
	if accept.Code != 202 || decodeResponse(accept, &receipt) != nil || receipt.TaskID == "" || receipt.Status != "QUEUED" {
		t.Fatalf("missing task acceptance receipt: %d %s", accept.Code, accept.Body.String())
	}
	location := accept.Header().Get("Location")
	if base == "/api/v2" {
		if receipt.ID != "" || receipt.OperationID == "" || receipt.OperationID == receipt.TaskID || location != base+"/task-operations/"+receipt.OperationID {
			t.Fatalf("invalid v2 receipt: %+v %s", receipt, location)
		}
		var operation w.TaskOperation
		call(get, location, "employee", "", "", 200, &operation)
		if operation.ID != receipt.OperationID || operation.TaskID != receipt.TaskID || operation.UpdatedAt.IsZero() {
			t.Fatalf("invalid operation: %+v", operation)
		}
		call(get, location, "other", "", "", 404, nil)
		call(get, base+"/task-operations/"+receipt.TaskID, "employee", "", "", 404, nil)
	} else if receipt.ID != receipt.TaskID || receipt.OperationID != "" || location != base+"/tasks/"+receipt.TaskID {
		t.Fatalf("legacy acceptance changed: %+v %s", receipt, location)
	}
	call(get, location, "employee", "", "", 200, nil)
	var task w.Task
	var initial w.TaskSnapshot
	taskPath := base + "/tasks/" + receipt.TaskID
	if version == "v2" {
		call(get, taskPath, "employee", "", "", 200, &initial)
		if initial.ID != receipt.TaskID || initial.OperationID != receipt.OperationID || initial.SnapshotSequence != 1 || initial.Status != "QUEUED" || initial.AttemptID == nil || *initial.AttemptID == receipt.OperationID || initial.UpdatedAt.IsZero() || initial.MaterialRefs == nil || initial.ArtifactRefs == nil || initial.RuntimeProfile != "MODEL" || initial.RuntimeConfigRef == nil || *initial.RuntimeConfigRef != *confirmed.EffectiveRuntimeConfigRef {
			t.Fatalf("invalid snapshot: %+v", initial)
		}
		task.ID = initial.ID
	} else {
		call(get, taskPath, "employee", "", "", 200, &task)
		if task.ID != receipt.TaskID || task.State != "QUEUED" {
			t.Fatalf("legacy task changed: %+v", task)
		}
		call(get, taskPath+"/events", "employee", "", "", 404, nil)
	}
	var taskReplay acceptance
	call(post, base+"/tasks", "employee", key, taskBody, 202, &taskReplay)
	if taskReplay.TaskID != task.ID || taskReplay.OperationID != receipt.OperationID {
		t.Fatal("confirm retry changed the task or operation")
	}
	call(get, base+"/tasks/"+task.ID, "other", "", "", 404, nil)
	call(post, base+"/tasks/"+task.ID+"/cancellations", "employee", "cancel", "{}", 200, &task)
	if task.State != "CANCELLED" {
		t.Fatal("task did not cancel")
	}
	if base == "/api/v2" {
		var operation w.TaskOperation
		call(get, location, "employee", "", "", 200, &operation)
		if operation.Status != "CANCELLED" {
			t.Fatalf("operation lost cancellation: %+v", operation)
		}
		var snapshot w.TaskSnapshot
		call(get, taskPath, "employee", "", "", 200, &snapshot)
		if snapshot.Status != "CANCELLED" || snapshot.SnapshotSequence != 3 {
			t.Fatalf("cancellation snapshot: %+v", snapshot)
		}
		var page w.TaskEventPage
		events := taskPath + "/events"
		call(get, events+"?after_sequence=1&limit=1", "employee", "", "", 200, &page)
		if len(page.Items) != 1 || page.Items[0].Sequence != 2 || page.Items[0].Type != "CANCEL_REQUESTED" || page.NextCursor == nil {
			t.Fatalf("unexpected first page: %+v", page)
		}
		cursor := *page.NextCursor
		call(get, events+"?cursor="+cursor, "other", "", "", 404, nil)
		call(get, events+"?cursor="+cursor, "employee-prod", "", "", 404, nil)
		call(get, events+"?cursor="+cursor, "employee", "", "", 200, &page)
		if len(page.Items) != 1 || page.Items[0].Sequence != snapshot.SnapshotSequence || page.Items[0].AttemptID != *initial.AttemptID || page.Items[0].TaskID != task.ID || page.NextCursor != nil {
			t.Fatalf("unexpected final page: %+v", page)
		}
		call(get, events+"?after_sequence=3", "employee", "", "", 200, &page)
		if page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
			t.Fatalf("expected empty final page: %+v", page)
		}
		for _, query := range []string{"cursor=" + cursor + "&after_sequence=1", "cursor=unknown", "after_sequence=9007199254740992", "limit=0", "limit=101", "limit=1&limit=2", "after_sequence=4"} {
			res := request(get, events+"?"+query, "employee", "", "")
			if res.Code != 400 || !strings.Contains(res.Body.String(), `"code":400003`) {
				t.Fatalf("invalid event query %s: %d %s", query, res.Code, res.Body.String())
			}
		}
		call(post, base+"/tasks", "employee", key, taskBody, 202, &taskReplay)
		if taskReplay.Status != "QUEUED" || taskReplay.OperationID != receipt.OperationID {
			t.Fatal("replay must return original acceptance, not the evolving query state")
		}
	}
}
