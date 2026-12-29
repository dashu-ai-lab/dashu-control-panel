package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	p "control-plane-api/internal/application/panel"
	"control-plane-api/internal/application/work"
	r "control-plane-api/internal/domain/resource"
	"control-plane-api/internal/infrastructure/integration/demo"
	"control-plane-api/internal/transport/httpapi"
)

type verifyPilotFunc func(*http.Request) (r.VerifiedPrincipal, error)

func (f verifyPilotFunc) Verify(q *http.Request) (r.VerifiedPrincipal, error) { return f(q) }

func TestIdentityPilotAdminNavigationIsPresentationOnly(t *testing.T) {
	for _, tt := range []struct {
		name, tenant, environment, employee string
		want                                bool
	}{
		{"configured employee", "tenant-a", "local-managed", "employee-42", true},
		{"account name is not a grant", "tenant-a", "local-managed", "admin", false},
		{"different tenant", "tenant-b", "local-managed", "employee-42", false},
		{"different environment", "tenant-a", "test", "employee-42", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			verifier := verifyPilotFunc(func(q *http.Request) (r.VerifiedPrincipal, error) {
				return r.VerifiedPrincipal{TenantID: tt.tenant, EnvironmentRef: tt.environment, EmployeeID: tt.employee}, nil
			})
			env := httpapi.Environment{Ref: "local-managed"}
			grant := httpapi.AdminNavigation{Tenant: "tenant-a", Environment: "local-managed", Employee: "employee-42", Revision: "rev-1"}
			h := httpapi.NewIdentityPilotWithAdminNavigation(verifier, env, grant)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v2/me", nil))
			if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"platform.admin.navigation"`) != tt.want {
				t.Fatalf("unexpected /me response: %d %s", w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil))
			if w.Code != http.StatusNotFound {
				t.Fatalf("identity pilot unexpectedly exposed a business route: %d", w.Code)
			}
		})
	}
}

func TestPanelThroughHTTPWithoutDatabase(t *testing.T) {
	for _, version := range []string{"v1", "v2"} {
		t.Run(version, func(t *testing.T) { testPanelHTTP(t, version) })
	}
}

func testPanelHTTP(t *testing.T, version string) {
	scope := r.Scope{Tenant: "test", Environment: "test", Team: "platform"}
	auth := demo.NewAuth(map[string]r.Actor{
		"owner":         {Scope: scope, ID: "owner", Role: "owner"},
		"reviewer":      {Scope: scope, ID: "reviewer", Role: "reviewer"},
		"same-reviewer": {Scope: scope, ID: "owner", Role: "reviewer"},
		"publisher":     {Scope: scope, ID: "publisher", Role: "publisher"},
		"outsider":      {Scope: r.Scope{Tenant: "other", Environment: "test", Team: "platform"}, ID: "outsider", Role: "owner"},
	})
	m := demo.NewPanel(true)
	h := httpapi.New(m, m, m, auth)
	call := func(method, path, who, key, body string, status int, out any) *httptest.ResponseRecorder {
		t.Helper()
		q := httptest.NewRequest(method, strings.Replace(path, "/api/v1/", "/api/"+version+"/", 1), strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+who)
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if version == "v2" {
			checkV2(t, w, out)
			if status == 201 {
				loc := w.Header().Get("Location")
				if !strings.HasPrefix(loc, "/api/v2/") {
					t.Fatal("invalid creation location", loc)
				}
				q := httptest.NewRequest("GET", loc, nil)
				q.Header.Set("Authorization", "Bearer "+who)
				detail := httptest.NewRecorder()
				h.ServeHTTP(detail, q)
				if detail.Code != 200 {
					t.Fatal("location not readable", loc, detail.Code, detail.Body.String())
				}
				checkV2(t, detail, nil)
			}
			return w
		}
		if status >= 400 {
			var problem struct {
				Status    int    `json:"status"`
				ID        int    `json:"error_id"`
				Type      string `json:"error_type"`
				Code      string `json:"code"`
				RequestID string `json:"request_id"`
				Detail    string `json:"detail"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil || w.Header().Get("Content-Type") != "application/problem+json" || problem.Status != status || problem.RequestID == "" || problem.RequestID != w.Header().Get("X-Request-ID") || problem.Detail == "" || problem.Type != "BUSINESS" || problem.ID < 30000 || problem.ID >= 40000 {
				t.Fatalf("invalid problem contract: %s (%v)", w.Body.String(), err)
			}
			ids := map[string]int{"INVALID_INPUT": 30001, "INVALID_FORMAT": 30002, "MISSING_PARAMETER": 30003, "INVALID_PARAMETER": 30004, "UNAUTHENTICATED": 30101, "FORBIDDEN": 30102, "NOT_FOUND": 30201, "STATE_CONFLICT": 30202, "IDEMPOTENCY_CONFLICT": 30203}
			if ids[problem.Code] != problem.ID {
				t.Fatalf("unexpected error code registry entry: %+v", problem)
			}
		}
		if out != nil {
			if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		return w
	}
	get, post := http.MethodGet, http.MethodPost
	call(get, "/api/v1/resources", "", "", "", 401, nil)
	var res, same p.Resource
	input := `{"kind":"MCP","name":"订单查询","description":"Read only"}`
	call(post, "/api/v1/resources", "owner", "", input, 400, nil)
	for _, tc := range []struct{ key, body, code string }{
		{"format", `{"kind":1}`, "INVALID_FORMAT"},
		{"null", `null`, "INVALID_FORMAT"},
		{"unknown", `{"kind":"MCP","secret":"do-not-echo"}`, "INVALID_FORMAT"},
		{"trailing", input + `{}`, "INVALID_FORMAT"},
		{"missing", `{"kind":"MCP"}`, "MISSING_PARAMETER"},
		{strings.Repeat("x", 129), input, "INVALID_PARAMETER"},
	} {
		w := call(post, "/api/v1/resources", "owner", tc.key, tc.body, 400, nil)
		want := `"code":"` + tc.code + `"`
		if version == "v2" {
			want = map[string]string{"INVALID_FORMAT": `"code":400001`, "MISSING_PARAMETER": `"code":400002`, "INVALID_PARAMETER": `"code":400003`}[tc.code]
		}
		if !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "do-not-echo") {
			t.Fatalf("bad validation error: %s", w.Body.String())
		}
	}
	call(post, "/api/v1/resources", "reviewer", "wrong-role", input, 403, nil)
	call(post, "/api/v1/resources", "owner", "register", input, 201, &res)
	call(post, "/api/v1/resources", "owner", "register", input, 201, &same)
	if res.ID == "" || res.ID != same.ID {
		t.Fatal("register replay must retain ID")
	}
	call(post, "/api/v1/resources", "owner", "register", `{"kind":"MCP","name":"库存查询","description":"Read only"}`, 409, nil)
	var list []p.Resource
	call(get, "/api/v1/resources", "outsider", "", "", 200, &list)
	if list == nil || len(list) != 0 {
		t.Fatal("scope isolation failed")
	}
	var b p.Binding
	call(post, "/api/v1/delivery-bindings", "owner", "wrong-env", `{"resource_id":"`+res.ID+`","environment_ref":"prod","lane_key":"default"}`, 400, nil)
	call(post, "/api/v1/delivery-bindings", "owner", "binding", `{"resource_id":"`+res.ID+`","environment_ref":"test","lane_key":"default"}`, 201, &b)
	path := "/api/v1/delivery-bindings/" + b.ID
	var preview p.Plan
	plan := `{"revision_ref":"v2","endpoint":"https://example.invalid/mcp"}`
	call(post, path+"/plans/preview", "owner", "", plan, 200, &preview)
	if preview.BindingID != b.ID || preview.Revision != "v2" {
		t.Fatalf("wrong preview: %+v", preview)
	}
	var pending []p.Approval
	call(get, "/api/v1/approvals", "reviewer", "", "", 200, &pending)
	if len(pending) != 0 {
		t.Fatal("preview wrote approval")
	}
	var ap, decision p.Approval
	call(post, path+"/submissions", "owner", "submit", plan, 201, &ap)
	start := `{"approval_id":"` + ap.ID + `"}`
	call(post, path+"/operations", "publisher", "start", start, 409, nil)
	approvals := "/api/v1/approvals/" + ap.ID
	call(post, approvals+"/decisions", "same-reviewer", "self", `{"action":"APPROVE"}`, 403, nil)
	call(post, approvals+"/decisions", "reviewer", "decide", `{"action":"APPROVE"}`, 200, &decision)
	if decision.Plan != preview || decision.State != "APPROVED" {
		t.Fatal("approval changed the preview or failed")
	}
	var oldApproval p.Approval
	call(post, path+"/submissions", "owner", "submit-old", `{"revision_ref":"v1-late","endpoint":"https://example.invalid/mcp"}`, 201, &oldApproval)
	call(post, "/api/v1/approvals/"+oldApproval.ID+"/decisions", "reviewer", "approve-old", `{"action":"APPROVE"}`, 200, nil)
	var op, after p.Operation
	w := call(post, path+"/operations", "publisher", "start", start, 202, &op)
	opPath := "/api/v1/operations/" + op.ID
	if w.Header().Get("Location") != strings.Replace(opPath, "/api/v1/", "/api/"+version+"/", 1) || op.State != "QUEUED" || op.Receipts[0].State != "PENDING" {
		t.Fatal("publish admission must return queued, not execution result")
	}
	// Deterministically drain the simulated worker without depending on scheduling.
	m.RunQueued(r.Actor{Scope: scope, ID: "publisher", Role: "publisher"}, op.ID)
	call(get, opPath, "publisher", "", "", 200, &after)
	if after.State != "RECONCILING" || after.Receipts[0].State != "UNKNOWN" {
		t.Fatal("unknown publish must stay unconfirmed")
	}
	var binds []p.Binding
	call(get, "/api/v1/delivery-bindings", "publisher", "", "", 200, &binds)
	if len(binds) != 1 || binds[0].ActiveApprovalID != "" {
		t.Fatal("unconfirmed operation activated binding")
	}
	call(post, path+"/operations", "publisher", "different-start", start, 409, nil)
	call(post, opPath+"/reconciliations", "publisher", "reconcile", "{}", 200, &after)
	if after.ID != op.ID || after.State != "SUCCEEDED" || after.Receipts[0].State != "VERIFIED" {
		t.Fatal("reconcile did not resolve original operation")
	}
	call(get, opPath, "publisher", "", "", 200, &after)
	call(get, "/api/v1/delivery-bindings", "publisher", "", "", 200, &binds)
	if binds[0].ActiveApprovalID != ap.ID || binds[0].Generation != oldApproval.Plan.ExpectedGeneration+1 {
		t.Fatal("verified plan not activated at next generation")
	}
	call(post, path+"/operations", "publisher", "late-start", `{"approval_id":"`+oldApproval.ID+`"}`, 409, nil)
	call(post, path+"/submissions", "owner", "stale-preview", `{"revision_ref":"new","endpoint":"https://example.invalid/mcp","expected_generation":0}`, 409, nil)
	call(get, "/api/v1/delivery-bindings", "publisher", "", "", 200, &binds)
	if binds[0].ActiveApprovalID != ap.ID {
		t.Fatal("late approval overwrote active plan")
	}
	call(post, path+"/operations", "publisher", "start", start, 202, &sameOperationReceipt{want: op.ID, t: t})
	call(post, "/api/v1/resources/"+res.ID+"/grants", "owner", "old", "{}", 404, nil)
	call(get, "/api/v1/mcp/"+res.ID, "publisher", "", "", 404, nil)

	var withdrawn p.Approval
	call(post, path+"/submissions", "owner", "submit3", `{"revision_ref":"v3","endpoint":"https://example.invalid/mcp"}`, 201, &ap)
	call(post, "/api/v1/approvals/"+ap.ID+"/withdrawals", "owner", "withdraw", "{}", 200, &withdrawn)
	if withdrawn.State != "WITHDRAWN" {
		t.Fatal("withdraw did not close approval")
	}

	// Code and service are first-class resources; candidate deployments never
	// establish access to a repository or an active production binding.
	var code1, code2, service, otherCode p.Resource
	call(post, "/api/v1/resources", "owner", "missing-path", `{"kind":"CODE","name":"missing","description":"description"}`, 400, nil)
	call(post, "/api/v1/resources", "owner", "secret-path", `{"kind":"CODE","name":"unsafe","description":"description","code_path":"https://user:secret@example.invalid/repo"}`, 400, nil)
	call(post, "/api/v1/resources", "owner", "code1", `{"kind":"CODE","name":"订单主应用","description":"订单业务","code_path":"https://git.example.invalid/team/order"}`, 201, &code1)
	call(post, "/api/v1/resources", "owner", "code2", `{"kind":"CODE","name":"订单契约","description":"接口契约","code_path":"team/order-contracts"}`, 201, &code2)
	call(post, "/api/v1/resources", "outsider", "external-code", `{"kind":"CODE","name":"外部代码","description":"其他租户","code_path":"team/private"}`, 201, &otherCode)
	serviceBody := func(refs string, prod string) string {
		return `{"kind":"SERVICE","name":"订单服务","description":"管理订单生命周期","related_code_ids":[` + refs + `],"test_deployment_ref":"test/orders","production_deployment_ref":"` + prod + `"}`
	}
	refs := `"` + code1.ID + `","` + code2.ID + `"`
	call(post, "/api/v1/resources", "owner", "bad-kind", serviceBody(`"`+res.ID+`"`, "prod/orders"), 404, nil)
	call(post, "/api/v1/resources", "owner", "other-scope", serviceBody(`"`+otherCode.ID+`"`, "prod/orders"), 404, nil)
	call(post, "/api/v1/resources", "owner", "duplicate", serviceBody(`"`+code1.ID+`","`+code1.ID+`"`, "prod/orders"), 400, nil)
	call(post, "/api/v1/resources", "owner", "same-env", serviceBody(refs, "test/orders"), 400, nil)
	call(post, "/api/v1/resources", "owner", "service", serviceBody(refs, "prod/orders"), 201, &service)
	if len(service.RelatedCodeIDs) != 2 || service.TestDeploymentRef != "test/orders" || service.ProductionDeploymentRef != "prod/orders" || code1.CodePath == "" {
		t.Fatalf("missing resource data: %+v", service)
	}
	call(post, "/api/v1/resources", "owner", "service", serviceBody(`"`+code2.ID+`","`+code1.ID+`"`, "prod/orders"), 201, &same)
	if same.ID != service.ID {
		t.Fatal("replay changed service ID")
	}
	call(post, "/api/v1/resources", "owner", "service", serviceBody(refs, "prod/other"), 409, nil)
	call(post, "/api/v1/delivery-bindings", "owner", "service-prod", `{"resource_id":"`+service.ID+`","environment_ref":"prod","lane_key":"default"}`, 400, nil)
	var serviceBinding p.Binding
	call(post, "/api/v1/delivery-bindings", "owner", "service-test", `{"resource_id":"`+service.ID+`","environment_ref":"test","lane_key":"default"}`, 201, &serviceBinding)
	if serviceBinding.DeploymentRef != "test/orders" || serviceBinding.ActiveApprovalID != "" {
		t.Fatal("candidate binding incorrectly activated or selected production")
	}
	call(post, "/api/v1/delivery-bindings/"+serviceBinding.ID+"/plans/preview", "owner", "", `{"revision_ref":"build-01"}`, 200, &preview)
	if preview.DeploymentRef != "test/orders" {
		t.Fatal("preview must pin the test deployment reference")
	}
	var flow p.Resource
	call(post, "/api/v1/resources", "owner", "flow-no-ref", `{"kind":"WORKFLOW","name":"评审流程","description":"评审"}`, 400, nil)
	call(post, "/api/v1/resources", "owner", "flow-ref", `{"kind":"WORKFLOW","name":"评审流程","description":"评审","workflow_ref":"dify-app-01"}`, 201, &flow)
	if flow.WorkflowRef != "dify-app-01" {
		t.Fatal("workflow reference missing")
	}
	var plugin p.Resource
	call(post, "/api/v1/resources", "owner", "plugin-missing", `{"kind":"PLUGIN","name":"扩展","description":"测试"}`, 400, nil)
	call(post, "/api/v1/resources", "owner", "plugin-invalid-scope", `{"kind":"PLUGIN","name":"扩展","description":"测试","plugin_host":"DIFY","plugin_scope":"SESSION","plugin_package_ref":"packages/demo/v1","plugin_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","plugin_compatibility":"1.0"}`, 400, nil)
	call(post, "/api/v1/resources", "owner", "plugin-invalid-digest", `{"kind":"PLUGIN","name":"扩展","description":"测试","plugin_host":"HARNESS","plugin_scope":"SESSION","plugin_package_ref":"packages/demo/v1","plugin_digest":"sha256:bad","plugin_compatibility":"1.0"}`, 400, nil)
	call(post, "/api/v1/resources", "owner", "plugin-valid", `{"kind":"PLUGIN","name":"扩展","description":"测试","plugin_host":"HARNESS","plugin_scope":"SESSION","plugin_package_ref":"packages/demo/v1","plugin_digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","plugin_compatibility":"1.0"}`, 201, &plugin)
	if plugin.PluginHost != "HARNESS" || plugin.PluginScope != "SESSION" || plugin.PluginPackageRef != "packages/demo/v1" {
		t.Fatal("plugin metadata missing")
	}
}

// Assert the actual wire envelope, then decode business data for the shared tests.
func checkV2(t *testing.T, w *httptest.ResponseRecorder, out any) {
	t.Helper()
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || len(envelope) != 3 || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("X-Request-ID") == "" {
		t.Fatalf("invalid v2 response: %s", w.Body.String())
	}
	var code int
	var message string
	data := envelope["data"]
	if json.Unmarshal(envelope["code"], &code) != nil || json.Unmarshal(envelope["message"], &message) != nil || len(data) == 0 || message == "" {
		t.Fatal("missing required response field", w.Body.String())
	}
	if w.Code >= 400 {
		registered := map[int]bool{400001: true, 400002: true, 400003: true, 400004: true, 401001: true, 401002: true, 403001: true, 404001: true, 409001: true, 409002: true, 500001: true, 502001: true, 503001: true, 503002: true, 503003: true, 504001: true}
		if !registered[code] || code/1000 != w.Code || string(data) != "null" {
			t.Fatal("invalid error code or data", w.Body.String())
		}
		return
	}
	if code != 0 || message != "success" || data[0] != '{' {
		t.Fatal("invalid success", w.Body.String())
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(data, &object) != nil {
		t.Fatal("invalid data")
	}
	if w.Code == 202 && (len(object["operation_id"]) == 0 || len(object["status"]) == 0 || !strings.HasPrefix(w.Header().Get("Location"), "/api/v2/")) {
		t.Fatal("invalid acceptance", w.Body.String())
	}
	if items, ok := object["items"]; ok {
		cursor := object["next_cursor"]
		if len(items) == 0 || items[0] != '[' || len(cursor) == 0 {
			t.Fatal("invalid list", w.Body.String())
		}
		if _, paginated := out.(*work.TaskEventPage); paginated {
			var next *string
			if err := json.Unmarshal(cursor, &next); err != nil || (next != nil && *next == "") {
				t.Fatal("invalid cursor", w.Body.String())
			}
		} else {
			if string(cursor) != "null" {
				t.Fatal("unexpected demo list cursor", w.Body.String())
			}
			data = items
		}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
}

type failedCatalog struct {
	p.Catalog
	failure error
}

func (f failedCatalog) ListResources(ctx context.Context, actor r.Actor) ([]p.Resource, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("missing request deadline")
	}
	return nil, f.failure
}
func TestSystemErrorContract(t *testing.T) {
	a := r.Actor{ID: "owner", Role: "owner", Scope: r.Scope{Tenant: "test", Environment: "test", Team: "platform"}}
	auth := demo.NewAuth(map[string]r.Actor{"owner": a})
	m := demo.NewPanel(false)
	for _, tc := range []struct {
		err        error
		status, id int
		code       string
	}{
		{errors.New("internal secret must never appear"), 503, 10002, "DEPENDENCY_UNAVAILABLE"},
		{context.DeadlineExceeded, 504, 10004, "UPSTREAM_TIMEOUT"},
	} {
		h := httpapi.New(failedCatalog{m, tc.err}, m, m, auth)
		q := httptest.NewRequest(http.MethodGet, "/api/v1/resources", nil)
		q.Header.Set("Authorization", "Bearer owner")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		var body struct {
			ID        int    `json:"error_id"`
			Type      string `json:"error_type"`
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
			Status    int    `json:"status"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != tc.status || body.Status != tc.status || body.ID != tc.id || body.Type != "SYSTEM" || body.Code != tc.code || body.RequestID == "" || body.RequestID != w.Header().Get("X-Request-ID") || strings.Contains(w.Body.String(), "internal secret") {
			t.Fatalf("invalid system response: %d %s (%v)", w.Code, w.Body.String(), err)
		}
		q = httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
		q.Header.Set("Authorization", "Bearer owner")
		w = httptest.NewRecorder()
		h.ServeHTTP(w, q)
		checkV2(t, w, nil)
		if w.Code != 500 || !strings.Contains(w.Body.String(), `"code":500001`) || strings.Contains(w.Body.String(), "internal secret") {
			t.Fatal("wrong v2 system failure", w.Code, w.Body.String())
		}
	}
}

func TestV2ReturnRequiresReason(t *testing.T) {
	a := r.Actor{ID: "reviewer", Role: "reviewer", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	m := demo.NewPanel(false)
	h := httpapi.New(m, m, m, demo.NewAuth(map[string]r.Actor{"reviewer": a}))
	q := httptest.NewRequest(http.MethodPost, "/api/v2/approvals/a1/decisions", strings.NewReader(`{"action":"RETURN","reason":" "}`))
	q.Header.Set("Authorization", "Bearer reviewer")
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Idempotency-Key", "return-1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	checkV2(t, w, nil)
	if w.Code != 400 || !strings.Contains(w.Body.String(), `"code":400002`) {
		t.Fatalf("missing return reason incorrectly classified: %d %s", w.Code, w.Body)
	}
}

func TestV2BindingDefaultsOnlyOmittedLane(t *testing.T) {
	a := r.Actor{ID: "owner", Role: "owner", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	m := demo.NewPanel(false)
	res, err := m.Register(context.Background(), a, "register", p.ResourceInput{Kind: "MCP", Name: "inventory", Description: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	h := httpapi.New(m, m, m, demo.NewAuth(map[string]r.Actor{"owner": a}))
	base := `{"resource_id":"` + res.ID + `","environment_ref":"test"`
	call := func(version, key, suffix string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(http.MethodPost, "/api/"+version+"/delivery-bindings", strings.NewReader(base+suffix+"}"))
		q.Header.Set("Authorization", "Bearer owner")
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		return w
	}
	if w := call("v1", "legacy", ""); w.Code != 400 || !strings.Contains(w.Body.String(), `"code":"MISSING_PARAMETER"`) {
		t.Fatalf("unexpected v1 compatibility response: %d %s", w.Code, w.Body)
	}
	for _, suffix := range []string{`,"lane_key":null`, `,"lane_key":""`, `,"lane_key":"` + strings.Repeat("x", 41) + `"`} {
		w := call("v2", "invalid", suffix)
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"code":400003`) {
			t.Fatalf("invalid lane accepted: %d %s", w.Code, w.Body)
		}
	}
	first := call("v2", "same-intent", "")
	second := call("v2", "same-intent", `,"lane_key":"default"`)
	checkV2(t, first, nil)
	if first.Code != 201 || second.Code != 201 || first.Header().Get("Location") != second.Header().Get("Location") || first.Body.String() != second.Body.String() || !strings.Contains(first.Body.String(), `"lane_key":"default"`) {
		t.Fatalf("default not canonicalized for replay: %d %s; %d %s", first.Code, first.Body, second.Code, second.Body)
	}
}

func TestV2ClassifiesOnlyVerifiedCauses(t *testing.T) {
	a := r.Actor{ID: "owner", Role: "owner", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	auth := demo.NewAuth(map[string]r.Actor{"owner": a})
	m := demo.NewPanel(false)
	for _, tc := range []struct {
		cause error
		code  int
	}{
		{r.ErrDatabaseUnavailable, 503001},
		{r.ErrAuthorizationUnavailable, 503002},
		{r.ErrDependencyUnavailable, 503003},
		{r.ErrUpstreamInvalidResponse, 502001},
		{errors.Join(context.DeadlineExceeded, r.ErrUpstreamTimeout), 504001},
		{r.ErrStale, 409001},
	} {
		h := httpapi.New(failedCatalog{m, errors.Join(errors.New("private diagnostic"), tc.cause)}, m, m, auth)
		q := httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
		q.Header.Set("Authorization", "Bearer owner")
		q.Header.Set("X-Request-ID", "audit:example-001")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		checkV2(t, w, nil)
		var out struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Code != tc.code || w.Code != tc.code/1000 || w.Header().Get("X-Request-ID") != "audit:example-001" || strings.Contains(w.Body.String(), "private diagnostic") {
			t.Fatalf("cause %v: status=%d headers=%v body=%s err=%v", tc.cause, w.Code, w.Header(), w.Body, err)
		}
	}
}

func TestV2RequestIDRegeneratesInvalidValues(t *testing.T) {
	a := r.Actor{ID: "owner", Role: "owner", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	m := demo.NewPanel(false)
	h := httpapi.New(m, m, m, demo.NewAuth(map[string]r.Actor{"owner": a}))
	for _, values := range [][]string{nil, {strings.Repeat("a", 129)}, {"not valid"}, {"dup1", "dup2"}} {
		q := httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
		q.Header.Set("Authorization", "Bearer owner")
		for _, v := range values {
			q.Header.Add("X-Request-ID", v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if got := w.Header().Get("X-Request-ID"); w.Code != 200 || len(got) != 32 {
			t.Fatalf("values %v: response ID=%q status=%d", values, got, w.Code)
		}
	}
}

type incompleteDelivery struct{ p.Delivery }

func (incompleteDelivery) Start(context.Context, r.Actor, string, string, string) (p.Operation, error) {
	return p.Operation{State: "QUEUED"}, nil
}

func TestV2IncompleteAcceptanceDoesNotReturn202(t *testing.T) {
	a := r.Actor{ID: "publisher", Role: "publisher", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	m := demo.NewPanel(false)
	h := httpapi.New(m, m, incompleteDelivery{m}, demo.NewAuth(map[string]r.Actor{"publisher": a}))
	q := httptest.NewRequest(http.MethodPost, "/api/v2/delivery-bindings/b1/operations", strings.NewReader(`{"approval_id":"a1"}`))
	q.Header.Set("Authorization", "Bearer publisher")
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Idempotency-Key", "intent-1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	checkV2(t, w, nil)
	if w.Code != 502 || w.Header().Get("Location") != "" || !strings.Contains(w.Body.String(), `"code":502001`) {
		t.Fatalf("invalid receipt was reported accepted: %d %v %s", w.Code, w.Header(), w.Body)
	}
}

type panicCatalog struct{ p.Catalog }

func (panicCatalog) ListResources(context.Context, r.Actor) ([]p.Resource, error) {
	panic("private diagnostic")
}
func TestV2PanicIsSafeError(t *testing.T) {
	a := r.Actor{ID: "owner", Role: "owner", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	m := demo.NewPanel(false)
	h := httpapi.New(panicCatalog{m}, m, m, demo.NewAuth(map[string]r.Actor{"owner": a}))
	q := httptest.NewRequest("GET", "/api/v2/resources", nil)
	q.Header.Set("Authorization", "Bearer owner")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	checkV2(t, w, nil)
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"code":500001`) || strings.Contains(w.Body.String(), "private diagnostic") {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestV2ProtocolExceptions(t *testing.T) {
	a := r.Actor{ID: "owner", Role: "owner", Scope: r.Scope{Tenant: "t", Team: "p", Environment: "test"}}
	m := demo.NewPanel(false)
	h := httpapi.New(m, m, m, demo.NewAuth(map[string]r.Actor{"owner": a}))
	for _, tc := range []struct {
		method string
		status int
	}{{"HEAD", 200}, {"PUT", 405}} {
		q := httptest.NewRequest(tc.method, "/api/v2/resources", nil)
		if tc.method == http.MethodHead {
			q.Header.Set("Authorization", "Bearer owner")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != tc.status || w.Body.Len() != 0 || w.Header().Get("X-Request-ID") == "" {
			t.Fatal("invalid protocol response", tc.method, w.Code, w.Body.String())
		}
		if tc.status == 405 {
			if got := w.Header().Get("Allow"); got != "GET, HEAD, POST" {
				t.Fatalf("unexpected Allow: %q", got)
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "" {
				t.Fatal("405 must be an uncached, bodyless protocol response", w.Header())
			}
		}
	}
}

type failingAuthenticator struct{ err error }

func (a failingAuthenticator) Authenticate(q *http.Request) (r.Actor, error) {
	if _, bounded := q.Context().Deadline(); !bounded {
		return r.Actor{}, errors.New("authentication lacks request deadline")
	}
	return r.Actor{}, a.err
}

func TestV2AuthenticationFacts(t *testing.T) {
	m := demo.NewPanel(false)
	for _, tc := range []struct {
		name      string
		auth      httpapi.Authenticator
		status    int
		code      string
		challenge string
	}{
		{"invalid", demo.NewAuth(nil), 401, "401001", `Bearer error="invalid_token"`},
		{"expired", failingAuthenticator{r.ErrExpiredCredential}, 401, "401002", `Bearer error="invalid_token"`},
		{"unavailable", failingAuthenticator{r.ErrAuthorizationUnavailable}, 503, "503002", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
			q.Header.Set("Authorization", "Bearer rejected-fixture")
			w := httptest.NewRecorder()
			httpapi.New(m, m, m, tc.auth).ServeHTTP(w, q)
			if w.Code != tc.status || w.Header().Get("WWW-Authenticate") != tc.challenge || !strings.Contains(w.Body.String(), `"code":`+tc.code) || strings.Contains(w.Body.String(), "rejected-fixture") {
				t.Fatalf("invalid authentication response: %d %v %s", w.Code, w.Header(), w.Body)
			}
			checkV2(t, w, nil)
		})
	}
}

func TestV2BearerChallenge(t *testing.T) {
	m := demo.NewPanel(false)
	h := httpapi.New(m, m, m, demo.NewAuth(nil))
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/api/v2/resources", nil))
		if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("%s: invalid Bearer challenge: status=%d headers=%v", method, w.Code, w.Header())
		}
		if method == http.MethodHead {
			if w.Body.Len() != 0 {
				t.Fatal("HEAD must not return a body")
			}
			continue
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body) != 3 || string(body["code"]) != "401001" || len(body["message"]) == 0 || string(body["data"]) != "null" {
			t.Fatalf("invalid 401 response envelope: %s", w.Body.String())
		}
	}
}

type sameOperationReceipt struct {
	want string
	t    *testing.T
}

func (v *sameOperationReceipt) UnmarshalJSON(data []byte) error {
	var op p.Operation
	if e := json.Unmarshal(data, &op); e != nil {
		return e
	}
	if op.ID != v.want {
		v.t.Fatal("publish replay changed operation id")
	}
	return nil
}
