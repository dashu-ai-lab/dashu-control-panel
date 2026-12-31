package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 分页列表数量与生成目录同源复验，避免用单个接口代表全量列表语义。
const listOperationCount = 30

type targetExample struct {
	Name     string
	Body     target.Object
	Response struct{ Data target.Object }
}

func targetExamples(t *testing.T) (*target.Contract, map[string]targetExample) {
	t.Helper()
	c, e := target.Load()
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile("../../application/target/examples_gen.json")
	if e != nil {
		t.Fatal(e)
	}
	var xs []targetExample
	if e = json.Unmarshal(b, &xs); e != nil {
		t.Fatal(e)
	}
	out := map[string]targetExample{}
	for _, v := range xs {
		out[v.Name] = v
	}
	return c, out
}
func targetAuth() Authenticator {
	return demo.NewAuth(map[string]r.Actor{"owner": {Scope: r.Scope{Tenant: "local-demo", Environment: "test", Team: "engineering"}, ID: "demo-owner", Role: "owner"}})
}
func targetReq(t *testing.T, op target.Operation, body target.Object) *http.Request {
	t.Helper()
	path := strings.ReplaceAll(op.Path, "{workflow_id}", "10000000-0000-4000-8000-000000000001")
	if target.IsWorkflowDefinitionOperation(op.Name) {
		path = strings.ReplaceAll(path, "{version_id}", "20000000-0000-4000-8000-000000000001")
		path = strings.ReplaceAll(path, "{operation_id}", "30000000-0000-4000-8000-000000000001")
	}
	// 关联校验的路径必须与生成样例同源，不能使用通用 ref_001 占位。
	switch op.Name {
	case "getTaskOperation":
		path = strings.ReplaceAll(path, "{operation_id}", "operation_001")
	case "continueTask", "claimTask", "getClaim", "renewClaim", "recordClaimEvent", "completeClaim":
		path = strings.NewReplacer("{task_id}", "task_001", "{claim_id}", "claim_001").Replace(path)
	case "getTemplateVersion":
		path = strings.NewReplacer("{template_id}", "template_id_001", "{version_id}", "version_id_001").Replace(path)
	case "getTodo":
		path = strings.ReplaceAll(path, "{todo_id}", "todo_id_001")
	case "getApprovalInputs", "getApproval", "decideApproval":
		path = strings.ReplaceAll(path, "{approval_id}", "approval_id_001")
	case "getFlow", "reconcileDispatch":
		path = strings.ReplaceAll(path, "{workflow_instance_id}", "workflow_instance_id_001")
	case "getBinding", "blockBinding":
		path = strings.ReplaceAll(path, "{binding_id}", "binding_id_001")
	case "getOperation", "reconcileOperation":
		path = strings.ReplaceAll(path, "{operation_id}", "operation_id_001")
	case "getArtifact", "issueArtifactTicket":
		path = strings.ReplaceAll(path, "{artifact_id}", "artifact_id_001")
	case "submitResourceVersion":
		path = strings.NewReplacer("{resource_id}", "resource_id_001", "{version_id}", "version_id_001").Replace(path)
	}
	path = locationParam.ReplaceAllString(path, "ref_001")
	v := url.Values{}
	for _, p := range op.Parameters {
		if p.In == "query" && p.Required {
			value := "ref_001"
			if len(p.Schema.Enum) > 0 {
				value = fmt.Sprint(p.Schema.Enum[0])
			}
			switch p.Name {
			case "from":
				value = "2026-12-01T00:00:00Z"
			case "to":
				value = "2026-12-02T00:00:00Z"
			}
			v.Set(p.Name, value)
		}
	}
	if len(v) > 0 {
		path += "?" + v.Encode()
	}
	var raw string
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		raw = string(b)
	}
	q := httptest.NewRequest(op.Method, path, strings.NewReader(raw))
	q.Header.Set("Authorization", "Bearer owner")
	q.Header.Set("X-Request-ID", "test-req")
	if body != nil {
		q.Header.Set("Content-Type", "application/json")
	}
	for _, p := range op.Parameters {
		if p.In == "header" && p.Required {
			switch p.Name {
			case "Idempotency-Key":
				q.Header.Set(p.Name, "test-command-000001")
			case "If-Match":
				q.Header.Set(p.Name, `"rev-1"`)
			case "If-Governance-Revision":
				q.Header.Set(p.Name, "rev-1")
			}
		}
	}
	return q
}
func TestTargetTaskCommandBoundaries(t *testing.T) {
	c, _ := targetExamples(t)
	for _, tc := range []struct {
		name, op, raw string
		valid         bool
	}{
		{"renew_zero_epoch", "renewClaim", `{"epoch":0}`, false},
		{"renew_positive_epoch", "renewClaim", `{"epoch":1}`, true},
		{"event_zero_sequence", "recordClaimEvent", `{"event":{"event_id":"e","epoch":1,"sequence":0,
			"type":"STARTED","summary":"started"}}`, false},
		{"failed_with_code", "completeClaim", `{"epoch":1,"outcome":"FAILED","artifact_refs":[],
			"failure_code":500001}`, true},
		{"failed_without_code", "completeClaim", `{"epoch":1,"outcome":"FAILED","artifact_refs":[]}`, false},
		{"success_with_code", "completeClaim", `{"epoch":1,"outcome":"SUCCEEDED","artifact_refs":[],
			"failure_code":500001}`, false},
		{"success_with_null", "completeClaim", `{"epoch":1,"outcome":"SUCCEEDED","artifact_refs":[],
			"failure_code":null}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, ok := c.Operation(tc.op)
			var b target.Object
			if !ok || json.Unmarshal([]byte(tc.raw), &b) != nil {
				t.Fatal("操作或测试报文无效")
			}
			if code := c.Validate(op.Body, b); (code == 0) != tc.valid {
				t.Fatalf("验证结果 code=%d，预期合法=%v", code, tc.valid)
			}
		})
	}
}

func TestTargetTaskSelectionAndModeBoundaries(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, secondID, mode string
		request, response    int
	}{
		{"distinct_resources", "skill-b", "LOCAL", 0, 0},
		{"same_resource_other_version", "skill-a", "LOCAL", target.InvalidValue, target.InvalidValue},
		{"unknown_execution_mode", "skill-b", "UNDEFINED", 0, target.InvalidValue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation("previewTask")
			var input target.Object
			if err := json.Unmarshal([]byte(`{"input":{
				"kind":"OPEN_TASK","instruction":"check","material_refs":[],"execution_mode":"LOCAL",
				"runtime_config_ref":{"id":"model","version_id":"v1","digest":"sha256:`+
				strings.Repeat("1", 64)+`"},"runtime_resources":[]}}`), &input); err != nil {
				t.Fatal(err)
			}
			pick := func(id, version string) map[string]any {
				return map[string]any{"kind": "SKILL", "tool_keys": []any{}, "resource_ref": map[string]any{
					"id": id, "version_id": version, "digest": "sha256:" + strings.Repeat("1", 64),
				}}
			}
			draft := input["input"].(map[string]any)
			draft["runtime_resources"] = []any{pick("skill-a", "v1"), pick(tc.secondID, "v2")}
			if code := c.Validate(op.Body, input); code != tc.request {
				t.Fatalf("预览请求错误码 %d，预期 %d", code, tc.request)
			}
			preview := make(target.Object)
			for key, value := range examples[op.Name].Response.Data {
				preview[key] = value
			}
			preview["input"], preview["allowed_execution_modes"] = draft, []any{tc.mode}
			if code := c.Validate(op.Response, preview); code != tc.response {
				t.Fatalf("预览响应错误码 %d，预期 %d", code, tc.response)
			}
		})
	}
}

func TestTargetAll121ContractRoutes(t *testing.T) {
	c, examples := targetExamples(t)
	if len(examples) != 121 {
		t.Fatal(len(examples))
	}
	called := ""
	adapter := contractTestAdapter{call: func(name string, q target.Request) (target.Response, error) {
		called = name
		return target.Response{Data: examples[name].Response.Data, ETag: `"rev-1"`, GovernanceRevision: "rev-1"}, nil
	}}
	h, e := NewTarget(targetAuth(), adapter.ports())
	if e != nil {
		t.Fatal(e)
	}
	for _, op := range c.Operations {
		t.Run(op.Name, func(t *testing.T) {
			ex := examples[op.Name]
			if code := c.Validate(op.Body, ex.Body); op.Body != nil && code != 0 {
				t.Fatalf("request schema %d", code)
			}
			if code := c.Validate(op.Response, ex.Response.Data); code != 0 {
				t.Fatalf("response schema %d", code)
			}
			q := targetReq(t, op, ex.Body)
			called = ""
			w := httptest.NewRecorder()
			h.ServeHTTP(w, q)
			if w.Code != op.Status || called != op.Name {
				t.Fatalf("got %d dispatch %s want %d %s: %s", w.Code, called, op.Status, op.Name, w.Body.String())
			}
			var envelope struct {
				Code    int
				Message string
				Data    target.Object
			}
			if e := json.Unmarshal(w.Body.Bytes(), &envelope); e != nil || envelope.Code != 0 || envelope.Message != "success" || c.Validate(op.Response, envelope.Data) != 0 {
				t.Fatalf("invalid envelope %s", w.Body.String())
			}
			for name, header := range op.Headers {
				if header.Required && w.Header().Get(name) == "" {
					t.Fatal("missing response header", name)
				}
			}
			if w.Header().Get("X-Request-ID") != "test-req" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("request headers")
			}
			if !op.Public {
				q = targetReq(t, op, ex.Body)
				q.Header.Del("Authorization")
				called = ""
				w = httptest.NewRecorder()
				h.ServeHTTP(w, q)
				if w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" || called != "" {
					t.Fatalf("authentication failure %d %s", w.Code, called)
				}
			}
			for _, p := range op.Parameters {
				if p.In == "header" && p.Required {
					q = targetReq(t, op, ex.Body)
					q.Header.Del(p.Name)
					called = ""
					w = httptest.NewRecorder()
					h.ServeHTTP(w, q)
					if w.Code != 400 || !strings.Contains(w.Body.String(), `"code":400002`) || called != "" {
						t.Fatalf("missing %s: %d %s", p.Name, w.Code, w.Body.String())
					}
				}
			}
			q = targetReq(t, op, ex.Body)
			q.Method = "OPTIONS"
			called = ""
			w = httptest.NewRecorder()
			h.ServeHTTP(w, q)
			if w.Code != 405 || w.Body.Len() != 0 || !strings.Contains(w.Header().Get("Allow"), op.Method) || called != "" {
				t.Fatalf("405 got %d %s %s", w.Code, w.Header().Get("Allow"), w.Body.String())
			}
		})
	}
}
func TestHandoffRejectsContradictoryResponses(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, operation string
		fields          target.Object
	}{
		{"锁缺少ID", "getBinding", O{"block_id": nil}},
		{"锁与拒绝状态矛盾", "getBinding", O{"enforcement_status": "NOT_BLOCKED"}},
		{"阻断未登记", "blockBinding", O{"blocked": false, "block_id": nil, "enforcement_status": "NOT_BLOCKED"}},
		{"失败缺少错误码", "getOperation", O{"status": "FAILED", "failure_code": nil}},
		{"未决带失败码", "reconcileOperation", O{"status": "RECONCILING", "failure_code": float64(500001)}},
		{"排队暴露成果", "getTask", O{"artifact_refs": examples["completeClaim"].Response.Data["artifact_refs"]}},
		{"待核对暴露成果", "cancelTask", O{"artifact_refs": examples["completeClaim"].Response.Data["artifact_refs"]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			ex := examples[op.Name]
			data, _ := target.Normalize(ex.Response.Data)
			for key, value := range tc.fields {
				data[key] = value
			}
			adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
				return target.Response{Data: data, ETag: `"rev-1"`}, nil
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, targetReq(t, op, ex.Body))
			if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), `"code":502001`) {
				t.Fatalf("矛盾响应未被拒绝: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

// 模拟下游返回结构合法但属于其他对象的回执，验证 HTTP 层不会泄漏成功数据或 ETag。
func TestFlowBindingApprovalResponseCoordinates(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, operation string
		fields          target.Object
	}{
		{"流程查询", "getFlow", O{"id": "other_flow"}},
		{"派发流程", "reconcileDispatch", O{"id": "other_flow"}},
		{"原派发操作", "reconcileDispatch", O{"dispatch_operation_id": "other_op"}},
		{"绑定查询", "getBinding", O{"id": "other_binding"}},
		{"阻断绑定", "blockBinding", O{"id": "other_binding"}},
		{"审批查询", "getApproval", O{"id": "other_approval"}},
		{"决议审批", "decideApproval", O{"id": "other_approval"}},
		{"决议版本", "decideApproval", O{"object_version": "other_version"}},
		{"决议摘要", "decideApproval", O{"input_digest": "sha256:" + strings.Repeat("b", 64)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			ex := examples[op.Name]
			data, err := target.Normalize(ex.Response.Data)
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range tc.fields {
				data[key] = value
			}
			if c.Validate(op.Response, data) != 0 {
				t.Fatal("坐标反例必须先通过单报文校验")
			}
			assertInvalidReceipt(t, op, ex.Body, data)
		})
	}
}

// 操作级约束不能破坏普通快照，也不能把所有审批都假定为单阶段。
func TestDispatchAndDecisionReceiptStates(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, operation, decision string
		fields                    target.Object
		valid                     bool
	}{
		{"未派发不能作为核对回执", "reconcileDispatch", "", O{"dispatch_status": "NOT_STARTED"}, false},
		{"核对缺原操作", "reconcileDispatch", "", O{"dispatch_operation_id": nil}, false},
		{"普通查询未派发", "getFlow", "", O{}, true},
		{"资源移交仍待审", "decideApproval", "APPROVE", O{"status": "PENDING"}, false},
		{"B2 批准仍待审", "decideApproval", "APPROVE", O{"action": "workflow.material.confirm", "status": "PENDING"}, false},
		{"其他类型仍需审批", "decideApproval", "APPROVE", O{"action": "workflow.review", "status": "PENDING"}, true},
		{"批准却退回", "decideApproval", "APPROVE", O{"status": "RETURNED"}, false},
		{"退回却批准", "decideApproval", "RETURN", O{}, false},
		{"退回成功", "decideApproval", "RETURN", O{"status": "RETURNED"}, true},
		{"普通查询待审", "getApproval", "", O{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			ex := examples[op.Name]
			data, err := target.Normalize(ex.Response.Data)
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range tc.fields {
				data[key] = value
			}
			body := O{}
			for key, value := range ex.Body {
				body[key] = value
			}
			if tc.decision != "" {
				body["action"] = tc.decision
			}
			if !tc.valid {
				assertInvalidReceipt(t, op, body, data)
				return
			}
			if c.Validate(op.Response, data) != 0 || (tc.decision != "" && !decisionMatches(body, data)) {
				t.Fatal("合法状态被拒绝")
			}
		})
	}
}

func assertInvalidReceipt(t *testing.T, op target.Operation, body, data target.Object) {
	t.Helper()
	adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
		return target.Response{Data: data, ETag: `"rev-1"`}, nil
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, targetReq(t, op, body))
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), `"code":502001`) ||
		!strings.Contains(w.Body.String(), `"data":null`) || w.Header().Get("ETag") != "" {
		t.Fatalf("矛盾回执未被完整拒绝: %d %s", w.Code, w.Body.String())
	}
}

func TestClaimEventShape(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("recordClaimEvent")
	for _, tc := range []struct {
		name, kind string
		sequence   int
		valid      bool
	}{
		{"首次启动", "STARTED", 1, true},
		{"首条进度", "PROGRESS", 1, false},
		{"重复启动", "STARTED", 2, false},
		{"后续进度", "PROGRESS", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := target.Normalize(examples[op.Name].Body)
			event := body["event"].(target.Object)
			event["type"], event["sequence"] = tc.kind, tc.sequence
			body, _ = target.Normalize(body)
			if (c.Validate(op.Body, body) == 0) != tc.valid {
				t.Fatal("事件类型与序号校验不符")
			}
		})
	}
}

func TestClaimResultOutcome(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("completeClaim")
	for _, tc := range []struct{ name, outcome string }{
		{"失败报告不能确认成功", "FAILED"},
		{"取消报告不能确认成功", "CANCELLED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := target.Normalize(examples[op.Name].Body)
			body["outcome"] = tc.outcome
			if tc.outcome == "FAILED" {
				body["failure_code"] = 500001
			}
			data, _ := target.Normalize(examples[op.Name].Response.Data)
			assertInvalidReceipt(t, op, body, data)
		})
	}
}

func TestClaimAndLaunchReceipts(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, operation, field string
		value                  any
	}{
		{"领取错任务", "claimTask", "task_id", "other"},
		{"领取错尝试", "claimTask", "attempt_id", "other"},
		{"读取错领取", "getClaim", "claim_id", "other"},
		{"续租错纪元", "renewClaim", "epoch", 2},
		{"事件错任务", "recordClaimEvent", "id", "other"},
		{"事件退回排队", "recordClaimEvent", "status", "QUEUED"},
		{"结果丢失尝试", "completeClaim", "attempt_id", nil},
		{"结果仍在执行", "completeClaim", "status", "RUNNING"},
		{"结果错执行位置", "completeClaim", "execution_mode", "BACKGROUND"},
		{"模板错版", "getTemplateVersion", "version_id", "other"},
		{"待办错对象", "getTodo", "id", "other"},
		{"普通任务受理状态", "startTask", "status", "ACCEPTED"},
		{"续改受理状态", "continueTask", "status", "ACCEPTED"},
		{"续改复用父任务", "continueTask", "task_id", "task_001"},
		{"查证返回其他操作", "getTaskOperation", "id", "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			ex := examples[tc.operation]
			data, _ := target.Normalize(ex.Response.Data)
			data[tc.field] = tc.value
			assertInvalidReceipt(t, op, ex.Body, data)
		})
	}
}

func TestApprovalHistoryFilter(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("listApprovals")
	for _, tc := range []struct {
		name, query string
		want        int
	}{
		{"其他实例", "object_id=other", 502},
		{"错误审批状态", "status=EXPIRED", 502},
		{"未指定过滤", "limit=10", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 合法页面中混入一条跨实例记录也必须整体拒绝，不能静默截掉。
			data, _ := target.Normalize(examples[op.Name].Response.Data)
			adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
				return target.Response{Data: data}, nil
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			req := targetReq(t, op, nil)
			req.URL.RawQuery = tc.query
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.want || tc.want == 502 && !strings.Contains(w.Body.String(), `"code":502001`) {
				t.Fatalf("历史审批过滤不符: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestWorkflowReadbackCoordinates(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct{ name, op string }{
		{"主责服务键不存在", "getTemplateVersion"},
		{"待办指向新版", "getTodo"},
		{"列表待办指向新版", "listTodos"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.op)
			data, _ := target.Normalize(examples[tc.op].Response.Data)
			if tc.op == "getTemplateVersion" {
				data["launch"] = O{"project_required": true, "service_input_key": "missing", "dependencies": []any{},
					"approval_summary": "单人批准", "deadline": nil, "budget": nil}
			} else {
				item := data
				if tc.op == "listTodos" {
					item = data["items"].([]any)[0].(target.Object)
				}
				item["approval_id"] = "original"
				item["review_target"] = O{"workflow_instance_id": item["object_id"], "material_version_id": "other"}
			}
			if c.Validate(op.Response, data) != 0 {
				t.Fatal("应由跨字段关联校验拒绝")
			}
			assertInvalidReceipt(t, op, nil, data)
		})
	}
}

func TestArtifactAndSealResponseCoordinates(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, operation, field, value string
		schemaRejects                 bool
	}{
		{"票据成果不符", "issueArtifactTicket", "id", "other_id", false},
		{"票据版本不符", "issueArtifactTicket", "version_id", "head_version", false},
		{"票据摘要不符", "issueArtifactTicket", "digest", "sha256:" + strings.Repeat("b", 64), false},
		{"详情逻辑成果不符", "getArtifact", "id", "other_id", false},
		{"封存回执仍是草稿", "submitResourceVersion", "state", "DRAFT", true},
		{"封存资源不符", "submitResourceVersion", "resource_id", "other_resource", false},
		{"封存版本不符", "submitResourceVersion", "id", "other_version", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			ex := examples[op.Name]
			data, err := target.Normalize(ex.Response.Data)
			if err != nil {
				t.Fatal(err)
			}
			fields := data
			if op.Name == "issueArtifactTicket" {
				fields = data["artifact"].(target.Object)
			}
			fields[tc.field] = tc.value
			if rejected := c.Validate(op.Response, data) != 0; rejected != tc.schemaRejects {
				t.Fatalf("Schema 拒绝=%t，期望 %t", rejected, tc.schemaRejects)
			}
			adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
				return target.Response{Data: data, ETag: `"rev-1"`}, nil
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, targetReq(t, op, ex.Body))
			if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), `"code":502001`) ||
				!strings.Contains(w.Body.String(), `"data":null`) || w.Header().Get("ETag") != "" {
				t.Fatalf("矛盾回执未被完整拒绝: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestArtifactHistoryDoesNotUseLogicalHead(t *testing.T) {
	c, examples := targetExamples(t)
	history := O{"id": "artifact_id_001", "version_id": "old_version", "digest": "sha256:" + strings.Repeat("a", 64)}
	head := O{"id": history["id"], "version_id": "new_head", "digest": "sha256:" + strings.Repeat("b", 64)}
	for _, tc := range []struct {
		name, operation string
		ref             O
	}{
		{"任务列表返回历史版本", "listTaskArtifacts", history},
		{"逻辑详情返回新头版本", "getArtifact", head},
		{"历史票据仍绑定原版本", "issueArtifactTicket", history},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			data, _ := target.Normalize(examples[op.Name].Response.Data)
			body := examples[op.Name].Body
			fields := data
			switch op.Name {
			case "listTaskArtifacts":
				fields = data["items"].([]any)[0].(target.Object)
			case "issueArtifactTicket":
				fields = data["artifact"].(target.Object)
				body = O{"version_id": history["version_id"], "digest": history["digest"], "action": "READ"}
			}
			for key, value := range tc.ref {
				fields[key] = value
			}
			adapter := contractTestAdapter{call: func(name string, _ target.Request) (target.Response, error) {
				if name != tc.operation {
					t.Fatalf("不应改查其他权威操作：%s", name)
				}
				return target.Response{Data: data}, nil
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, targetReq(t, op, body))
			wantVersion := `"version_id":"` + tc.ref["version_id"].(string) + `"`
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), wantVersion) {
				t.Fatalf("版本投影与场景不符: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestWorkflowPublicationReceiptBranches(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("getWorkflowDefinitionOperation")
	for _, tc := range []struct {
		title, kind, state string
		downstream         any
		reason             O
		want               int
	}{
		{"拒绝返回脱敏原因", "PUBLISH", "REJECTED", nil, O{"failure_reason": "POLICY_DENIED"}, 200},
		{"拒绝缺少原因", "PUBLISH", "REJECTED", nil, nil, 502},
		{"拒绝原因未知", "PUBLISH", "REJECTED", nil, O{"failure_reason": "UNKNOWN"}, 502},
		{"拒绝带下游引用", "PUBLISH", "REJECTED", "op_001", O{"failure_reason": "POLICY_DENIED"}, 502},
		{"待核对不含下游引用", "PUBLISH", "RECONCILING", nil, nil, 200},
		{"待核对带下游引用", "PUBLISH", "RECONCILING", "op_001", nil, 502},
		{"待处理带下游引用", "PUBLISH", "PENDING", "op_001", nil, 502},
		{"确认带下游引用", "PUBLISH", "CONFIRMED", "op_001", nil, 200},
		{"确认缺少下游引用", "PUBLISH", "CONFIRMED", nil, nil, 502},
		{"确认不能带原因", "PUBLISH", "CONFIRMED", "op_001", O{"failure_reason": "POLICY_DENIED"}, 502},
		{"非发布不返回原因", "SEAL", "REJECTED", nil, O{"failure_reason": "POLICY_DENIED"}, 502},
		{"非发布原回执保留", "SEAL", "REJECTED", nil, nil, 200},
	} {
		t.Run(tc.title, func(t *testing.T) {
			data, err := target.Normalize(examples[op.Name].Response.Data)
			if err != nil {
				t.Fatal(err)
			}
			data["kind"], data["state"], data["downstream_ref"] = tc.kind, tc.state, tc.downstream
			for key, value := range tc.reason {
				data[key] = value
			}
			adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
				return target.Response{Data: data}, nil
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, targetReq(t, op, nil))
			if w.Code != tc.want || tc.want == 502 && !strings.Contains(w.Body.String(), `"code":502001`) {
				t.Fatalf("状态 %d，期望 %d: %s", w.Code, tc.want, w.Body.String())
			}
			const wantReason = `"failure_reason":"POLICY_DENIED"`
			if tc.want == 200 && tc.reason != nil && !strings.Contains(w.Body.String(), wantReason) {
				t.Fatalf("未返回脱敏拒绝原因: %s", w.Body.String())
			}
		})
	}
}

func TestTargetRecoveryAndContinuationRequestShapes(t *testing.T) {
	c, examples := targetExamples(t)
	ref := O{"id": "artifact_001", "version_id": "version_001", "digest": "sha256:" + strings.Repeat("a", 64)}
	for _, tc := range []struct {
		name, operation string
		patch           func(O)
		valid           bool
	}{
		{"新建预览不带续改", "previewTask", func(b O) { delete(b, "continuation") }, true},
		{"续改预览空成果", "previewTask", func(b O) { b["continuation"] = continuationContext([]any{}) }, false},
		{"续改预览有效成果", "previewTask", func(b O) { b["continuation"] = continuationContext([]any{ref}) }, true},
		{"续改提交空成果", "continueTask", func(b O) { b["artifact_refs"] = []any{} }, false},
		{"续改提交有效成果", "continueTask", func(b O) { b["artifact_refs"] = []any{ref} }, true},
		{"发布预览不要求锁", "previewPlan", func(b O) { delete(b["input"].(O), "block_id") }, true},
		{"恢复预览缺少锁", "previewPlan", func(b O) { enableInput(b["input"].(O), nil, false) }, false},
		{"恢复预览传空锁", "previewPlan", func(b O) { enableInput(b["input"].(O), nil, true) }, false},
		{"恢复预览有锁", "previewPlan", func(b O) { enableInput(b["input"].(O), "block_001", true) }, true},
		{"恢复送审缺少锁", "submitPlan", func(b O) { enableInput(submissionPlanInput(b), nil, false) }, false},
		{"恢复送审传空锁", "submitPlan", func(b O) { enableInput(submissionPlanInput(b), "", true) }, false},
		{"恢复送审有锁", "submitPlan", func(b O) { enableInput(submissionPlanInput(b), "block_001", true) }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.operation)
			ex := examples[op.Name]
			body, err := target.Normalize(ex.Body)
			if err != nil {
				t.Fatal(err)
			}
			tc.patch(body)
			called := false
			adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
				called = true
				return target.Response{Data: ex.Response.Data, ETag: `"rev-1"`}, nil
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, targetReq(t, op, body))
			want := http.StatusBadRequest
			if tc.valid {
				want = op.Status
			}
			if called != tc.valid || w.Code != want {
				t.Fatalf("调用下游=%t，状态 %d，期望 %d: %s", called, w.Code, want, w.Body.String())
			}
		})
	}
}

func continuationContext(refs []any) O {
	return O{"parent_task_id": "task_001", "artifact_refs": refs}
}

func submissionPlanInput(b O) O {
	return b["submission"].(O)["input"].(O)
}

func enableInput(input O, block any, present bool) {
	input["action"] = "ENABLE"
	if present {
		input["block_id"] = block
	} else {
		delete(input, "block_id")
	}
}

func TestUsageInvocationIDExclusions(t *testing.T) {
	c, _ := targetExamples(t)
	op, _ := c.Operation("getUsage")
	var pathID *target.Schema
	for _, p := range op.Parameters {
		if p.In == "path" && p.Name == "invocation_id" {
			pathID = p.Schema
		}
	}
	// 路径与两种响应投影都必须拒绝点段，但不拒绝正常标识中的点。
	cases := []struct {
		name   string
		schema *target.Schema
	}{
		{"path", pathID},
		{"list", c.Schemas["Usage"].Properties["invocation_id"]},
		{"detail", c.Schemas["UsageDetail"].Properties["invocation_id"]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.schema == nil || tc.schema.Not == nil {
				t.Fatal("缺少 invocation_id 排除规则")
			}
			for _, value := range []string{".", "..", "a/b", ""} {
				if c.Validate(tc.schema, value) != target.InvalidValue {
					t.Fatalf("未拒绝非法标识 %q", value)
				}
			}
			if c.Validate(tc.schema, "invocation.001") != 0 {
				t.Fatal("误拒绝合法标识")
			}
		})
	}
}

func TestRuntimeBusinessInvariants(t *testing.T) {
	c, _ := targetExamples(t)
	t.Run("调额周期", func(t *testing.T) {
		op, _ := c.Operation("requestQuotaChange")
		if len(op.Body.BusinessInvariants) == 0 {
			t.Fatal("生成器丢失调额请求的周期约束说明")
		}
	})
	for _, name := range []string{"Balance", "UsageMetrics", "EmployeeUsageList", "InvocationMeasurement",
		"UsageDetail", "QuotaList", "UsageList"} {
		t.Run(name, func(t *testing.T) {
			if len(c.Schemas[name].BusinessInvariants) == 0 {
				t.Fatal("生成器丢失业务约束说明")
			}
		})
	}
}

func TestWorkflowReleaseTargetRef(t *testing.T) {
	c, examples := targetExamples(t)
	read, _ := c.Operation("getApprovalInputs")
	submit, _ := c.Operation("submitWorkflowPublication")
	for _, tc := range []struct {
		name                      string
		value                     any
		present, readOK, submitOK bool
	}{
		{"缺失", nil, false, true, false},
		{"空值", nil, true, false, false},
		{"空串", "", true, false, false},
		{"合法引用", "wrt_001", true, true, true},
		{"最大长度", strings.Repeat("a", 128), true, true, true},
		{"超长", strings.Repeat("a", 129), true, false, false},
		{"错误字符", "wrt/001", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, _ := target.Normalize(examples[read.Name].Response.Data)
			body := target.Object{"reason": "发布"}
			if tc.present {
				data["release_target_ref"], body["release_target_ref"] = tc.value, tc.value
			}
			if (c.Validate(read.Response, data) == 0) != tc.readOK || (c.Validate(submit.Body, body) == 0) != tc.submitOK {
				t.Fatal("工作流发布引用读回与提交约束不一致")
			}
		})
	}
	for _, action := range []string{"ROLLBACK", "DISABLE", "ENABLE"} {
		t.Run(action, func(t *testing.T) {
			data, _ := target.Normalize(examples[read.Name].Response.Data)
			data["plan"].(O)["input"].(O)["action"] = action
			data["release_target_ref"] = "wrt_001"
			if c.Validate(read.Response, data) == 0 {
				t.Fatal("非发布动作不应披露工作流发布引用")
			}
		})
	}
}

func TestPublicationReceiptConditions(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("getOperation")
	accepted, _ := c.Operation("startPublication")
	if c.Validate(accepted.Response, O{"operation_id": "op-1", "status": "QUEUED"}) != 0 ||
		c.Validate(accepted.Response, O{"operation_id": "op-1", "status": "ACCEPTED"}) == 0 {
		t.Fatal("publication 202 must represent the durable QUEUED acknowledgement")
	}
	base, _ := target.Normalize(examples[op.Name].Response.Data)
	base["status"], base["consumption_ref"], base["verified_generation"] = "SUCCEEDED", "consumption-1", float64(2)
	base["receipts"] = []any{O{
		"target_ref": "target-1", "required": true, "status": "VERIFIED", "apply_evidence_ref": nil,
		"readback_evidence_ref": "verified-1", "observed_at": "2026-12-20T00:00:00Z",
	}}
	if c.Validate(op.Response, base) != 0 {
		t.Fatal("valid success rejected")
	}
	for _, state := range []string{"QUEUED", "APPLYING", "VERIFYING", "SUCCEEDED"} {
		bad, _ := target.Normalize(base)
		bad["status"], bad["consumption_ref"] = state, nil
		if c.Validate(op.Response, bad) == 0 {
			t.Fatal("unconfirmed consumption permitted", state)
		}
	}
	for _, field := range []string{"verified_generation", "failure_code", "readback_evidence_ref", "status", "receipts"} {
		bad, _ := target.Normalize(base)
		switch field {
		case "receipts":
			bad[field] = []any{}
		case "verified_generation":
			bad[field] = nil
		case "failure_code":
			bad[field] = float64(500001)
		case "readback_evidence_ref":
			bad["receipts"].([]any)[0].(O)[field] = nil
			bad["receipts"].([]any)[0].(O)["apply_evidence_ref"] = "apply-1" // does not prove readback
		case "status":
			bad["receipts"].([]any)[0].(O)[field] = "APPLIED"
		}
		if c.Validate(op.Response, bad) == 0 {
			t.Fatal("unverified success permitted", field)
		}
		adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
			return target.Response{Data: bad}, nil
		}}
		h, err := NewTarget(targetAuth(), adapter.ports())
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, targetReq(t, op, nil))
		if w.Code != 502 || !strings.Contains(w.Body.String(), `"code":502001`) {
			t.Fatalf("unverified publication leaked: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestApprovalProjectionBoundaries(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct {
		name, op, status string
		reason           any
		valid            bool
	}{
		{"可见退回意见", "getApproval", "RETURNED", "补材料", true},
		{"待审不披露", "getApproval", "PENDING", "补材料", false},
		{"退回不传空值", "getApproval", "RETURNED", nil, false},
		{"退回不传空串", "getApproval", "RETURNED", "", false},
		{"写回执不披露", "decideApproval", "RETURNED", "补材料", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation(tc.op)
			data, _ := target.Normalize(examples[tc.op].Response.Data)
			data["status"], data["return_reason"] = tc.status, tc.reason
			if (c.Validate(op.Response, data) == 0) != tc.valid {
				t.Fatal("退回意见投影约束不符")
			}
		})
	}
	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"资源范围错配", "scope", O{"resource_id": "other_resource"}},
		{"环境错配", "scope", O{"environment_ref": "other_env"}},
		{"移交治理修订错配", "governance_revision", "other_revision"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, _ := c.Operation("getApprovalInputs")
			data, _ := target.Normalize(examples[op.Name].Response.Data)
			if tc.field == "governance_revision" {
				delete(data, "plan")
				data["kind"], data["object_id"] = "RESOURCE_TRANSFER", data["resource_id"]
				data["old_owner_ref"], data["new_owner_ref"], data["reason"] = "old", "new", "移交"
			}
			data[tc.field] = tc.value
			if c.Validate(op.Response, data) != 0 {
				t.Fatal("单报文应合法，跨字段错配应由关联校验拒绝")
			}
			assertInvalidReceipt(t, op, nil, data)
		})
	}
}

func TestApprovalInputsRejectsMismatchedReadback(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("getApprovalInputs")
	for _, field := range []string{"approval_id", "input_digest", "object_id"} {
		bad, _ := target.Normalize(examples[op.Name].Response.Data)
		if field == "input_digest" {
			bad[field] = "sha256:" + strings.Repeat("f", 64)
		} else {
			bad[field] = "wrong-ref"
		}
		adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
			return target.Response{Data: bad, ETag: `"rev-1"`}, nil
		}}
		h, err := NewTarget(targetAuth(), adapter.ports())
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, targetReq(t, op, nil))
		if w.Code != 502 || w.Header().Get("ETag") != "" {
			t.Fatalf("mismatched locked readback %s: %d %s", field, w.Code, w.Body.String())
		}
	}
}

func TestDefinitionTargetLocationsAndUnboundPorts(t *testing.T) {
	c, examples := targetExamples(t)
	adapter := contractTestAdapter{call: func(name string, _ target.Request) (target.Response, error) {
		return target.Response{Data: examples[name].Response.Data, ETag: `"rev-1"`}, nil
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ write, read, location string }{
		{"createDefinition", "getWorkflowDraft", "/api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/draft"},
		{"createWorkflowVersion", "getWorkflowVersion", "/api/v2/workflow-definitions/10000000-0000-4000-8000-000000000001/versions/20000000-0000-4000-8000-000000000001"},
		{"submitWorkflowPublication", "getWorkflowDefinitionOperation", "/api/v2/workflow-definition-operations/30000000-0000-4000-8000-000000000001"},
	}
	for _, tc := range cases {
		op, _ := c.Operation(tc.write)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, targetReq(t, op, examples[tc.write].Body))
		if w.Code != op.Status || w.Header().Get("Location") != tc.location {
			t.Fatalf("%s: %d Location=%s body=%s", tc.write, w.Code, w.Header().Get("Location"), w.Body.String())
		}
		read, _ := c.Operation(tc.read)
		q := targetReq(t, read, nil)
		q.URL.Path = tc.location
		w = httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != 200 {
			t.Fatalf("cannot follow %s: %d %s", tc.location, w.Code, w.Body.String())
		}
	}
	unbound, err := NewTarget(targetAuth(), target.Ports{})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range c.Operations {
		if target.IsWorkflowDefinitionOperation(op.Name) && !target.IsWorkflowDraftOperation(op.Name) {
			w := httptest.NewRecorder()
			unbound.ServeHTTP(w, targetReq(t, op, examples[op.Name].Body))
			if w.Code != 503 {
				t.Fatalf("unbound %s: %d", op.Name, w.Code)
			}
		}
	}
	// Definition IDs are assigned by its authority; clients cannot supply a
	// workflow ID inside the initial DSL or choose an unpublished DEBUG mode.
	for _, test := range []struct {
		name, field string
		value       any
	}{
		{"createDefinition", "initial_dsl", O{"workflow_id": "10000000-0000-4000-8000-000000000001"}},
		{"createWorkflowVersion", "purpose", "DEBUG"},
		{"validateWorkflowDraft", "mode", "DEBUG"},
	} {
		op, _ := c.Operation(test.name)
		body, _ := target.Normalize(examples[test.name].Body)
		body[test.field] = test.value
		w := httptest.NewRecorder()
		h.ServeHTTP(w, targetReq(t, op, body))
		if w.Code != 400 {
			t.Fatalf("unexpected accepted Definition input %s: %d", test.name, w.Code)
		}
	}
	q := httptest.NewRequest("GET", "/api/v2/workspace-links?kind=DIFY_STUDIO&resource_id=ref_001", nil)
	q.Header.Set("Authorization", "Bearer owner")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != 404 {
		t.Fatalf("historical Dify deep link still exposed by target: %d", w.Code)
	}
}

func TestTargetRejectsUnboundAndMalformed(t *testing.T) {
	h, e := NewTarget(targetAuth(), target.Ports{})
	if e != nil {
		t.Fatal(e)
	}
	cases := []struct {
		method, path, body string
		code               int
		key                string
	}{{"GET", "/api/v2/projects", "", 503, ""}, {"GET", "/api/v2//projects", "", 400, ""}, {"GET", "/api/v2/projects/", "", 400, ""}, {"GET", "/api/v2/projects%2Fref", "", 400, ""}, {"GET", "/api/v2/projects?limit=0", "", 400, ""}, {"GET", "/api/v2/projects?limit=1&limit=2", "", 400, ""}, {"GET", "/api/v2/projects?unknown=x", "", 400, ""}, {"GET", "/api/v2/no-such-route", "", 404, ""}, {"POST", "/api/v2/roles", `{"name":"a","name":"b","actions":["task.read"]}`, 400, "test-command-000001"}, {"POST", "/api/v2/roles", `{"name":"a","actions":["task.read"],"extra":true}`, 400, "test-command-000001"}, {"POST", "/api/v2/roles", `{"name":"a"}`, 400, "test-command-000001"}}
	for _, c := range cases {
		q := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		q.Header.Set("Authorization", "Bearer owner")
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Idempotency-Key", c.key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != c.code {
			t.Errorf("%s %s: %d %s", c.method, c.path, w.Code, w.Body.String())
		}
	}
}

// 30 项列表接口共用默认 50／1–100 的 limit 与不透明游标响应契约。
func TestListOperationsDeclarePaginationContract(t *testing.T) {
	c, _ := targetExamples(t)
	count := 0
	for _, op := range c.Operations {
		var limit, cursor *target.Schema
		for _, p := range op.Parameters {
			if p.In != "query" {
				continue
			}
			switch p.Name {
			case "limit":
				limit = p.Schema
			case "cursor":
				cursor = p.Schema
			}
		}
		if limit == nil {
			continue
		}
		count++
		t.Run(op.Name, func(t *testing.T) {
			if cursor == nil || limit.Default != float64(50) ||
				limit.Minimum == nil || *limit.Minimum != 1 ||
				limit.Maximum == nil || *limit.Maximum != 100 ||
				cursor.MaxLength == nil || *cursor.MaxLength != 2048 {
				t.Fatal("分页参数口径与 CPR-01 不符", op.Name)
			}
			name := strings.TrimPrefix(op.Response.Ref, "#/components/schemas/")
			s := c.Schemas[name]
			if s == nil || s.Properties["items"] == nil || s.Properties["next_cursor"] == nil ||
				!slices.Contains(s.Required, "items") || !slices.Contains(s.Required, "next_cursor") {
				t.Fatal("列表响应缺少 data.items／next_cursor", op.Name)
			}
		})
	}
	if count != listOperationCount {
		t.Fatal("分页列表操作数量与契约不符", count)
	}
}

// 非法分页参数按 400003 拒绝，不回落默认页或扩大可见范围。
func TestListPaginationRejectsInvalidParameters(t *testing.T) {
	h := demoHandler(t, false)
	for _, tc := range []struct{ name, path string }{
		{"limit 为零", "/roles?limit=0"},
		{"limit 超过上限", "/roles?limit=101"},
		{"超长游标", "/roles?cursor=" + strings.Repeat("a", 2049)},
		{"不支持分页的读取", "/roles/demo-role?cursor=abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := demoCall(t, h, http.MethodGet, tc.path, "owner", "", nil, nil,
				specconst.StatusOf(specconst.CodeInvalidParameter))
			if out["code"] != float64(specconst.CodeInvalidParameter) || out["data"] != nil {
				t.Fatal("非法分页参数未被登记码拒绝", out)
			}
		})
	}
}

// 列表按稳定 ID 升序翻页，末页 next_cursor 为 null 且公共响应头齐全。
func TestListPaginationStableOrderAndLastPage(t *testing.T) {
	h := demoHandler(t, false)
	for i, name := range []string{"游标角色甲", "游标角色乙", "游标角色丙"} {
		demoCall(t, h, http.MethodPost, "/roles", "owner", fmt.Sprintf("page-%d", i),
			O{"name": name, "actions": []any{"task.read"}}, nil, 201)
	}
	seen := []string{}
	cursor := ""
	for page := 0; page < 5; page++ {
		path := "/roles?limit=1"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		out, head := demoCall(t, h, http.MethodGet, path, "owner", "", nil, nil, 200)
		if head.Get(specconst.HeaderRequestID) == "" ||
			head.Get(specconst.HeaderCacheControl) != specconst.CacheNoStore {
			t.Fatal("列表缺少公共响应头", head)
		}
		items, _ := data(out)["items"].([]any)
		if len(items) > 1 {
			t.Fatal("limit 未生效", out)
		}
		for _, item := range items {
			seen = append(seen, item.(O)["id"].(string))
		}
		next, _ := data(out)["next_cursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	for i, value := range seen {
		if i > 0 && value <= seen[i-1] {
			t.Fatal("稳定 ID 未升序或重复", seen)
		}
	}
	if len(seen) != 3 || cursor == "" {
		t.Fatal("翻页未覆盖全部对象或缺少中间页", seen)
	}
}

// 事件成功翻页只传 cursor，末页后只传排他的 after_sequence。
func TestEventPageRejectsConflictingPagination(t *testing.T) {
	h := demoHandler(t, false)
	for _, query := range []string{
		"?cursor=abc&after_sequence=1", "?after_sequence=1&cursor=abc",
	} {
		t.Run(query, func(t *testing.T) {
			out, _ := demoCall(t, h, http.MethodGet, "/tasks/task_001/events"+query,
				"employee", "", nil, nil, specconst.StatusOf(specconst.CodeInvalidParameter))
			if out["code"] != float64(specconst.CodeInvalidParameter) {
				t.Fatal("游标与序号下界同传未被拒绝", out)
			}
		})
	}
}

// 事件按 sequence 升序且以任务快照的 snapshot_sequence 为续读下界。
func TestEventSequenceAndSnapshotSequenceResume(t *testing.T) {
	h := demoHandler(t, false)
	list, _ := demoCall(t, h, http.MethodGet, "/tasks", "employee", "", nil, nil, 200)
	items, _ := data(list)["items"].([]any)
	if len(items) != 1 {
		t.Fatal("夹具任务数量不符", list)
	}
	tid := items[0].(O)["id"].(string)
	task, _ := demoCall(t, h, http.MethodGet, "/tasks/"+tid, "employee", "", nil, nil, 200)
	snapshot := data(task)["snapshot_sequence"].(float64)
	page, _ := demoCall(t, h, http.MethodGet, "/tasks/"+tid+"/events",
		"employee", "", nil, nil, 200)
	events, _ := data(page)["items"].([]any)
	if len(events) == 0 || data(page)["next_cursor"] != nil {
		t.Fatal("事件首页或末页游标不符", page)
	}
	previous := float64(0)
	for _, item := range events {
		event := item.(O)
		seq := event["sequence"].(float64)
		if seq <= previous || seq > snapshot || event["task_id"] != tid {
			t.Fatal("事件序号未升序或越过快照下界", events)
		}
		previous = seq
	}
	resumed, _ := demoCall(t, h, http.MethodGet,
		"/tasks/"+tid+"/events?after_sequence="+fmt.Sprintf("%.0f", previous),
		"employee", "", nil, nil, 200)
	rest, _ := data(resumed)["items"].([]any)
	if len(rest) != 0 || data(resumed)["next_cursor"] != nil {
		t.Fatal("排他序号下界返回了历史事件", resumed)
	}
}

// 生成同一任务的两个连续事件，用于复验游标失效后的快照续读。
func eventTaskFixture(t *testing.T, h http.Handler) string {
	t.Helper()
	input := taskInput()
	preview, _ := demoCall(t, h, http.MethodPost, "/task-drafts/preview", "employee", "",
		O{"input": input}, nil, 200)
	submission := O{"submission": O{"input": input,
		"preview_digest": data(preview)["preview_digest"]}}
	accepted, _ := demoCall(t, h, http.MethodPost, "/tasks", "employee", "event-flow",
		submission, nil, 202)
	tid := data(accepted)["task_id"].(string)
	task, _ := demoCall(t, h, http.MethodGet, "/tasks/"+tid, "employee", "", nil, nil, 200)
	claim, _ := demoCall(t, h, http.MethodPost, "/tasks/"+tid+"/claims", "employee",
		"event-claim", O{"attempt_id": data(task)["attempt_id"]}, nil, 201)
	base := "/tasks/" + tid + "/claims/" + data(claim)["claim_id"].(string)
	for i, kind := range []string{"STARTED", "PROGRESS"} {
		demoCall(t, h, http.MethodPost, base+"/events", "employee",
			fmt.Sprintf("event-%d", i),
			O{"event": O{"event_id": fmt.Sprintf("event-%d", i), "epoch": data(claim)["epoch"],
				"sequence": i + 1, "type": kind, "summary": "事件续读复验"}}, nil, 200)
	}
	return tid
}

// 游标失效后按 400003 拒绝，并重读获权快照从 snapshot_sequence 续读。
func TestEventCursorInvalidationRequiresSnapshotReread(t *testing.T) {
	h := demoHandler(t, false)
	tid := eventTaskFixture(t, h)
	path := "/tasks/" + tid + "/events"
	page, _ := demoCall(t, h, http.MethodGet, path+"?limit=1", "employee", "", nil, nil, 200)
	cursor, ok := data(page)["next_cursor"].(string)
	if !ok || len(data(page)["items"].([]any)) != 1 {
		t.Fatal("事件分页未给出游标", page)
	}
	demoCall(t, h, http.MethodPost, "/roles", "owner", "cursor-invalidate",
		O{"name": "游标失效角色", "actions": []any{"task.read"}}, nil, 201)
	out, _ := demoCall(t, h, http.MethodGet, path+"?cursor="+url.QueryEscape(cursor),
		"employee", "", nil, nil, specconst.StatusOf(specconst.CodeInvalidParameter))
	if out["code"] != float64(specconst.CodeInvalidParameter) {
		t.Fatal("失效游标未被拒绝", out)
	}
	task, _ := demoCall(t, h, http.MethodGet, "/tasks/"+tid, "employee", "", nil, nil, 200)
	snapshot := fmt.Sprintf("%.0f", data(task)["snapshot_sequence"].(float64))
	resumed, _ := demoCall(t, h, http.MethodGet, path+"?after_sequence="+snapshot,
		"employee", "", nil, nil, 200)
	rest, _ := data(resumed)["items"].([]any)
	if len(rest) != 0 || data(resumed)["next_cursor"] != nil {
		t.Fatal("快照续读返回了历史事件", resumed)
	}
}

// 异步业务失败码留在 data 内，不改 HTTP 200 或成功信封。
func TestAsyncFailureCodeStaysInData(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("getTaskOperation")
	receipt, _ := target.Normalize(examples[op.Name].Response.Data)
	receipt["status"] = "FAILED"
	receipt["failure_code"] = float64(specconst.CodeInternalError)
	adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
		return target.Response{Data: receipt}, nil
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, targetReq(t, op, nil))
	if w.Code != http.StatusOK {
		t.Fatal("业务失败码被反写为 HTTP 状态", w.Code, w.Body.String())
	}
	var envelope struct {
		Code int
		Data O
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil ||
		envelope.Code != specconst.CodeSuccess ||
		envelope.Data["failure_code"] != float64(specconst.CodeInternalError) {
		t.Fatal("异步失败码未留在 data", w.Body.String())
	}
}

// 正式目录不注册 SSE 路由，事件流请求按未知路径拒绝。
func TestNoSSERoute(t *testing.T) {
	c, _ := targetExamples(t)
	for _, op := range c.Operations {
		if strings.Contains(strings.ToLower(op.Path), "stream") ||
			strings.Contains(strings.ToLower(op.Name), "sse") {
			t.Fatal("正式目录出现事件流路由", op.Name, op.Path)
		}
	}
	h := demoHandler(t, false)
	out, head := demoCall(t, h, http.MethodGet, "/task-events/stream", "employee", "", nil,
		map[string]string{"Accept": "text/event-stream"},
		specconst.StatusOf(specconst.CodeNotFound))
	if out["code"] != float64(specconst.CodeNotFound) ||
		strings.Contains(head.Get("Content-Type"), "text/event-stream") {
		t.Fatal("事件流请求未被按未知路径拒绝", out, head)
	}
}

// 跨身份复用游标按 403001 拒绝，不返回上一身份可见项。
func TestCrossIdentityCursorIsForbidden(t *testing.T) {
	h := demoHandler(t, false)
	eventTaskFixture(t, h)
	page, _ := demoCall(t, h, http.MethodGet, "/tasks?limit=1", "employee", "", nil, nil, 200)
	cursor, ok := data(page)["next_cursor"].(string)
	if !ok {
		t.Fatal("未生成可用于跨身份复用的游标", page)
	}
	out, _ := demoCall(t, h, http.MethodGet, "/tasks?limit=1&cursor="+url.QueryEscape(cursor),
		"employee2", "", nil, nil, specconst.StatusOf(specconst.CodeForbidden))
	if out["code"] != float64(specconst.CodeForbidden) || out["data"] != nil {
		t.Fatal("跨身份游标未按 403001 拒绝", out)
	}
	first, _ := demoCall(t, h, http.MethodGet, "/tasks", "employee2", "", nil, nil, 200)
	items, _ := data(first)["items"].([]any)
	if len(items) != 0 {
		t.Fatal("另一身份首页泄漏了上一身份可见项", first)
	}
}

// 筛选条件被改写时按 400003 拒绝，不忽略筛选扩大可见范围。
func TestCursorIsBoundToFilters(t *testing.T) {
	h := demoHandler(t, false)
	eventTaskFixture(t, h)
	page, _ := demoCall(t, h, http.MethodGet, "/tasks?limit=1", "employee", "", nil, nil, 200)
	cursor, ok := data(page)["next_cursor"].(string)
	if !ok {
		t.Fatal("未生成可绑定筛选的游标", page)
	}
	out, _ := demoCall(t, h, http.MethodGet,
		"/tasks?limit=1&kind=OPEN_TASK&cursor="+url.QueryEscape(cursor),
		"employee", "", nil, nil, specconst.StatusOf(specconst.CodeInvalidParameter))
	if out["code"] != float64(specconst.CodeInvalidParameter) || out["data"] != nil {
		t.Fatal("筛选改写后的游标未被拒绝", out)
	}
}

// 可见汇总变化后旧游标被拒，并要求从首页重新读取当前结果。
func TestCursorRequiresFirstPageAfterSummaryChange(t *testing.T) {
	h := demoHandler(t, false)
	for i := 0; i < 3; i++ {
		demoCall(t, h, http.MethodPost, "/roles", "owner", fmt.Sprintf("rev-%d", i),
			O{"name": fmt.Sprintf("修订角色%d", i), "actions": []any{"task.read"}}, nil, 201)
	}
	page, _ := demoCall(t, h, http.MethodGet, "/roles?limit=1", "owner", "", nil, nil, 200)
	cursor, ok := data(page)["next_cursor"].(string)
	if !ok {
		t.Fatal("未生成可复核授权修订的游标", page)
	}
	demoCall(t, h, http.MethodPost, "/roles", "owner", "rev-change",
		O{"name": "修订后角色", "actions": []any{"task.read"}}, nil, 201)
	out, _ := demoCall(t, h, http.MethodGet, "/roles?limit=1&cursor="+url.QueryEscape(cursor),
		"owner", "", nil, nil, specconst.StatusOf(specconst.CodeInvalidParameter))
	if out["code"] != float64(specconst.CodeInvalidParameter) {
		t.Fatal("可见汇总变化后仍沿用旧游标", out)
	}
	first, _ := demoCall(t, h, http.MethodGet, "/roles?limit=100", "owner", "", nil, nil, 200)
	items, _ := data(first)["items"].([]any)
	if len(items) != 4 || data(first)["next_cursor"] != nil {
		t.Fatal("首页未返回当前可见汇总", first)
	}
}

// 授权权威不可用返回 503002，不返回 200 加空 items。
func TestAuthorizationUnavailableDoesNotReturnEmptyItems(t *testing.T) {
	c, _ := targetExamples(t)
	op, _ := c.Operation("listRoles")
	adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
		return target.Response{}, r.ErrAuthorizationUnavailable
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, targetReq(t, op, nil))
	assertCodedEnvelope(t, w, specconst.CodeAuthorizationDown)
	if strings.Contains(w.Body.String(), "items") {
		t.Fatal("授权不可用却返回了列表正文", w.Body.String())
	}
}

// 员工用量聚合由计量权威给出，BFF 不分页后聚合、不合并币种、不追加字段。
func TestEmployeeUsageAggregationBoundary(t *testing.T) {
	c, _ := targetExamples(t)
	op, _ := c.Operation("listEmployeeUsage")
	if op.Authority != "计量域" || op.Method != http.MethodGet {
		t.Fatal("员工用量归属或方法不符", op.Authority, op.Method)
	}
	page := c.Schemas["EmployeeUsageList"]
	if page == nil || len(page.BusinessInvariants) == 0 ||
		page.Properties["items"] == nil || !page.Properties["items"].UniqueItems ||
		page.Properties["as_of"] == nil || page.AdditionalProperties == nil ||
		*page.AdditionalProperties {
		t.Fatal("员工用量列表缺少权威聚合边界", page)
	}
	cost := c.Schemas["UsageCost"]
	if cost == nil || cost.Properties["currency"] == nil ||
		cost.Properties["confirmed_amount"] == nil || cost.Properties["estimated_amount"] == nil {
		t.Fatal("成本未按币种分项登记", cost)
	}
}

// 无可信计量数据源时按 503003 显式失败，不返回 200 加空 items。
func TestMissingTrustedMeteringSourceFailsClosed(t *testing.T) {
	h := demoHandler(t, false)
	out, _ := demoCall(t, h, http.MethodGet,
		"/usage/employees?from=2026-12-01T00:00:00Z&to=2026-12-02T00:00:00Z",
		"owner", "", nil, nil, specconst.StatusOf(specconst.CodeDependencyUnavailable))
	if out["code"] != float64(specconst.CodeDependencyUnavailable) || out["data"] != nil ||
		strings.Contains(fmt.Sprint(out), "items") {
		t.Fatal("缺少可信数据源却返回了空列表", out)
	}
}

// 历史审批批准不标注当前绑定已生效，当前事实需另按获权详情读取。
func TestApprovalHistoryDoesNotMarkBindingEffective(t *testing.T) {
	h := demoHandler(t, false)
	base, p := planPreview(t, h)
	aid := submitPlan(t, h, base, p)
	approvePlan(t, h, aid)
	approval, _ := demoCall(t, h, http.MethodGet, "/approvals/"+aid,
		"reviewer", "", nil, nil, 200)
	if data(approval)["status"] != "APPROVED" {
		t.Fatal("历史审批回执不符", approval)
	}
	binding, _ := demoCall(t, h, http.MethodGet, base, "owner", "", nil, nil, 200)
	if data(binding)["active_version_id"] != nil || data(binding)["generation"] != float64(0) {
		t.Fatal("审批历史被当作当前绑定已生效", binding)
	}
}

// UTC 左闭右开窗口、引用列表与正文指令边界都按 400003 拒绝。
func TestQueryWindowAndBodyBounds(t *testing.T) {
	h := demoHandler(t, false)
	for _, tc := range []struct{ name, path string }{
		{"超过 31 天", "/usage/employees?from=2026-01-01T00:00:00Z&to=2026-03-01T00:00:00Z"},
		{"起止相等", "/usage/employees?from=2026-12-01T00:00:00Z&to=2026-12-01T00:00:00Z"},
		{"倒序窗口", "/usage/employees?from=2026-12-02T00:00:00Z&to=2026-12-01T00:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := demoCall(t, h, http.MethodGet, tc.path, "owner", "", nil, nil,
				specconst.StatusOf(specconst.CodeInvalidParameter))
			if out["code"] != float64(specconst.CodeInvalidParameter) {
				t.Fatal("超窗口未被拒绝", out)
			}
		})
	}
	input := taskInput()
	input["instruction"] = strings.Repeat("a", 4097)
	out, _ := demoCall(t, h, http.MethodPost, "/task-drafts/preview", "employee", "",
		O{"input": input}, nil, specconst.StatusOf(specconst.CodeInvalidParameter))
	if out["code"] != float64(specconst.CodeInvalidParameter) {
		t.Fatal("超长正文指令未被拒绝", out)
	}
	input = taskInput()
	refs := []any{}
	for i := 0; i < 101; i++ {
		refs = append(refs, testRef(fmt.Sprintf("material-%d", i), "v1"))
	}
	input["material_refs"] = refs
	out, _ = demoCall(t, h, http.MethodPost, "/task-drafts/preview", "employee", "",
		O{"input": input}, nil, specconst.StatusOf(specconst.CodeInvalidParameter))
	if out["code"] != float64(specconst.CodeInvalidParameter) {
		t.Fatal("超长引用列表未被拒绝", out)
	}
}

// 建议预算只保留 -proposed 标注，不写成运行时冻结 SLA。
func TestProposedBudgetsRemainAdvisory(t *testing.T) {
	raw, err := os.ReadFile("../../../openapi.control-v2-target.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Count(text, "x-deadline-ms-proposed") != 121 ||
		strings.Count(text, "x-body-max-bytes-proposed") != 121 ||
		strings.Count(text, "x-idempotency-retention-proposed") != 50 {
		t.Fatal("建议预算标注数量与正式目录不符")
	}
	if strings.Contains(text, "x-sla-") || strings.Contains(text, "x-deadline-ms:") {
		t.Fatal("建议预算被写成冻结 SLA")
	}
	config, err := os.ReadFile("../../../cmd/control-plane-api/config.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(config), "10000") || strings.Contains(string(config), "30000") {
		t.Fatal("建议预算被硬编码为运行时 SLA")
	}
}

// 写命令不套用无副作用读的重试；失败后只按原键查证。
func TestWriteCommandsAreNotRetried(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("createRole")
	calls := 0
	adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
		calls++
		return target.Response{}, r.ErrUpstreamTimeout
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, targetReq(t, op, examples[op.Name].Body))
	assertCodedEnvelope(t, w, specconst.CodeUpstreamTimeout)
	if calls != 1 || w.Header().Get("Location") != "" {
		t.Fatal("写命令被自动重试或产生了受理标识", calls, w.Header())
	}
}

// 技术追踪号只用于日志关联，不作为业务审计链的读取凭据或对象标识。
const technicalTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"

// technicalTraceHeader 给出规范的 W3C 父上下文，仅用于复验追踪头不进入领域请求。
func technicalTraceHeader() string {
	return "00-" + technicalTraceID + "-00f067aa0ba902b7-01"
}

// domainCarriesTechnicalTrace 检查领域请求的业务字段是否混入技术追踪号。
func domainCarriesTechnicalTrace(req target.Request, trace string) bool {
	for _, value := range req.Path {
		if strings.Contains(value, trace) {
			return true
		}
	}
	for _, value := range req.Query {
		if strings.Contains(fmt.Sprint(value), trace) {
			return true
		}
	}
	for _, value := range []string{req.IdempotencyKey, req.IfMatch, req.GovernanceRevision, req.RequestID} {
		if strings.Contains(value, trace) {
			return true
		}
	}
	return false
}

// TestTechnicalTraceGrantsNoAuditChain 复验技术 Trace 不授予审计链读取，也不补齐跨环境数据。
func TestTechnicalTraceGrantsNoAuditChain(t *testing.T) {
	c, _ := targetExamples(t)
	for _, tc := range []struct {
		name, operation string
		fault           int
	}{
		{"审计链逐对象拒绝", "getAuditTrace", specconst.CodeForbidden},
		{"审计链对象不在当前范围", "getAuditTrace", specconst.CodeNotFound},
		{"审计事件权限权威不可用", "listAudit", specconst.CodeAuthorizationDown},
		{"额度余额权限权威不可用", "getQuotaBalance", specconst.CodeAuthorizationDown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, ok := c.Operation(tc.operation)
			if !ok {
				t.Fatal("目标目录缺少操作", tc.operation)
			}
			var seen target.Request
			calls := 0
			call := func(_ string, req target.Request) (target.Response, error) {
				calls++
				seen = req
				return target.Response{}, target.Fault{Code: tc.fault}
			}
			adapter := contractTestAdapter{call: call}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			q := targetReq(t, op, nil)
			q.Header.Set(specconst.HeaderTraceparent, technicalTraceHeader())
			w := httptest.NewRecorder()
			h.ServeHTTP(w, q)
			assertCodedEnvelope(t, w, tc.fault)
			if calls != 1 {
				t.Fatal("BFF 绕过权威域自行扫描或补齐审计数据", calls)
			}
			if domainCarriesTechnicalTrace(seen, technicalTraceID) {
				t.Fatal("技术追踪号被当作业务字段下传", seen)
			}
			if value, ok := seen.Path["trace_id"]; ok && value != "ref_001" {
				t.Fatal("技术追踪号被当作业务 trace_id", seen.Path)
			}
			if _, ok := seen.Query["trace_id"]; ok {
				t.Fatal("BFF 自行补齐审计链查询键", seen.Query)
			}
		})
	}
}

// TestTraceparentNeverEntersDomainRequest 复验各操作的追踪头只用于技术接续。
func TestTraceparentNeverEntersDomainRequest(t *testing.T) {
	c, examples := targetExamples(t)
	for _, tc := range []struct{ name, operation string }{
		{"公共环境读取", "getEnvironment"},
		{"审计链读取", "getAuditTrace"},
		{"审计事件列表", "listAudit"},
		{"写命令受理", "createRole"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, ok := c.Operation(tc.operation)
			if !ok {
				t.Fatal("目标目录缺少操作", tc.operation)
			}
			q := targetReq(t, op, examples[op.Name].Body)
			q.Header.Set(specconst.HeaderTraceparent, technicalTraceHeader())
			for _, p := range op.Parameters {
				if p.In == "path" {
					q.SetPathValue(p.Name, "ref_001")
				}
			}
			w := httptest.NewRecorder()
			w.Header().Set(specconst.HeaderRequestID, "test-req")
			req, code := targetRequest(c, op, w, q)
			if code != 0 {
				t.Fatal("技术追踪头影响了正式请求解析", code)
			}
			if domainCarriesTechnicalTrace(req, technicalTraceID) ||
				strings.Contains(fmt.Sprint(req.Body), technicalTraceID) {
				t.Fatal("技术追踪号进入领域请求", req)
			}
		})
	}
	// 反例：混入真实技术追踪号时侦测必须命中，避免守卫空转。
	probe := target.Request{Query: target.Object{"trace_id": technicalTraceID}}
	if !domainCarriesTechnicalTrace(probe, technicalTraceID) {
		t.Fatal("技术追踪号混入侦测失效")
	}
}
