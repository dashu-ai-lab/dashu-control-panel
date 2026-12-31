// 表驱动复验写命令条件、受理回执、审批消费与阻断／恢复分离编排。
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

const (
	weakETag       = `W/"rev-1"`
	unquotedETag   = "rev-1"
	strongETag     = `"rev-1"`
	conditionalOps = 13
	governanceOps  = 3
)

// 条件写必须携带强 ETag；弱标记、未加引号与缺失分别按登记码拒绝。
func TestConditionalWritesRequireStrongIfMatch(t *testing.T) {
	c, examples := targetExamples(t)
	adapter := contractTestAdapter{call: func(name string, _ target.Request) (target.Response, error) {
		return target.Response{Data: examples[name].Response.Data}, nil
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, op := range c.Operations {
		if !hasRequiredParameter(op, "If-Match") {
			continue
		}
		count++
		t.Run(op.Name, func(t *testing.T) {
			for _, tc := range []struct {
				name, value string
				code        int
			}{
				{"缺条件头", "", specconst.CodeMissingParameter},
				{"弱 ETag", weakETag, specconst.CodeInvalidParameter},
				{"未加引号", unquotedETag, specconst.CodeInvalidParameter},
			} {
				t.Run(tc.name, func(t *testing.T) {
					q := targetReq(t, op, examples[op.Name].Body)
					q.Header.Del("If-Match")
					if tc.value != "" {
						q.Header.Set("If-Match", tc.value)
					}
					w := httptest.NewRecorder()
					h.ServeHTTP(w, q)
					assertCodedEnvelope(t, w, tc.code)
				})
			}
		})
	}
	if count != conditionalOps {
		t.Fatal("条件写操作数量与契约不符", count)
	}
}

func hasRequiredParameter(op target.Operation, name string) bool {
	for _, p := range op.Parameters {
		if p.Name == name && p.Required {
			return true
		}
	}
	return false
}

// 治理修订是独立字段，不接受 ETag 形态或缺失值。
func TestGovernanceRevisionRejectsETagShapes(t *testing.T) {
	c, examples := targetExamples(t)
	adapter := contractTestAdapter{call: func(name string, _ target.Request) (target.Response, error) {
		return target.Response{Data: examples[name].Response.Data}, nil
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, op := range c.Operations {
		if !hasRequiredParameter(op, "If-Governance-Revision") {
			continue
		}
		count++
		t.Run(op.Name, func(t *testing.T) {
			for _, tc := range []struct {
				name, value string
				code        int
			}{
				{"缺治理修订", "", specconst.CodeMissingParameter},
				{"ETag 冒充修订", strongETag, specconst.CodeInvalidParameter},
			} {
				t.Run(tc.name, func(t *testing.T) {
					q := targetReq(t, op, examples[op.Name].Body)
					q.Header.Del("If-Governance-Revision")
					if tc.value != "" {
						q.Header.Set("If-Governance-Revision", tc.value)
					}
					w := httptest.NewRecorder()
					h.ServeHTTP(w, q)
					assertCodedEnvelope(t, w, tc.code)
				})
			}
		})
	}
	if count != governanceOps {
		t.Fatal("治理修订操作数量与契约不符", count)
	}
}

// 资源读回的 ETag 与治理修订必须分离；不匹配修订按 412001 拒绝且不推进版本。
func TestETagAndGovernanceRevisionAreSeparate(t *testing.T) {
	h := demoHandler(t, false)
	_, resourceHead := demoCall(t, h, http.MethodGet, "/resources/demo-resource", "owner", "", nil, nil, 200)
	revision := resourceHead.Get("X-Governance-Revision")
	if revision == "" || resourceHead.Get("ETag") != "" || strings.Contains(revision, `"`) {
		t.Fatal("资源读回应只暴露治理修订", resourceHead)
	}
	created, _ := demoCall(t, h, http.MethodPost, "/roles", "owner", "separation",
		O{"name": "修订隔离角色", "actions": []any{"task.read"}}, nil, 201)
	_, roleHead := demoCall(t, h, http.MethodGet, "/roles/"+id(data(created)),
		"owner", "", nil, nil, 200)
	if !strings.HasPrefix(roleHead.Get("ETag"), `"`) ||
		roleHead.Get("X-Governance-Revision") != "" {
		t.Fatal("ETag 与治理修订出现在同一响应", roleHead)
	}
	wrong := O{"name": "不应改名"}
	out, _ := demoCall(t, h, http.MethodPatch, "/resources/demo-resource", "owner", "revision",
		wrong, map[string]string{"If-Governance-Revision": "rev-999"},
		specconst.StatusOf(specconst.CodePreconditionFailed))
	if out["code"] != float64(specconst.CodePreconditionFailed) {
		t.Fatal("修订不匹配未返回 412001", out)
	}
	_, after := demoCall(t, h, http.MethodGet, "/resources/demo-resource", "owner", "", nil, nil, 200)
	if after.Get("X-Governance-Revision") != revision || after.Get("ETag") != "" {
		t.Fatal("拒绝后版本被推进", after)
	}
}

// 强 ETag 不匹配时按 412001 拒绝，且不推进对象版本。
func TestIfMatchMismatchReturnsPreconditionFailed(t *testing.T) {
	h := demoHandler(t, false)
	created, _ := demoCall(t, h, http.MethodPost, "/roles", "owner", "etag",
		O{"name": "条件写角色", "actions": []any{"task.read"}}, nil, 201)
	path := "/roles/" + id(data(created))
	_, head := demoCall(t, h, http.MethodGet, path, "owner", "", nil, nil, 200)
	etag := head.Get("ETag")
	out, _ := demoCall(t, h, http.MethodPatch, path, "owner", "mismatch",
		O{"name": "不应生效"}, map[string]string{"If-Match": `"rev-999"`},
		specconst.StatusOf(specconst.CodePreconditionFailed))
	if out["code"] != float64(specconst.CodePreconditionFailed) || out["data"] != nil {
		t.Fatal("条件写不匹配未按 412001 拒绝", out)
	}
	_, after := demoCall(t, h, http.MethodGet, path, "owner", "", nil, nil, 200)
	if after.Get("ETag") != etag {
		t.Fatal("条件写拒绝后版本被推进", after)
	}
}

// 调额请求体只使用契约字段；已有账户另附当前配置修订。
func quotaRequestBody(account, baseline string) O {
	b := O{
		"scope":          O{"environment_ref": "test"},
		"subject_ref":    "demo-owner",
		"unit":           "token",
		"period_start":   "2026-12-01T00:00:00Z",
		"period_end":     "2027-01-01T00:00:00Z",
		"absolute_limit": "100.25",
		"reason":         "条件写复验额度",
	}
	if account != "" {
		b["account_id"] = account
	}
	if baseline != "" {
		b["baseline_config_revision"] = baseline
	}
	return b
}

func approvalDecision(p O) O {
	return O{"action": "APPROVE", "object_version": p["object_version"],
		"input_digest": p["input_digest"], "reason": "批准"}
}

func wrongDigest() string { return "sha256:" + strings.Repeat("f", 64) }

// 完成一次调额流程，得到已有账户、配置修订与审批读回的强 ETag。
func seedQuotaAccount(t *testing.T, h http.Handler) (string, string, string) {
	t.Helper()
	created, _ := demoCall(t, h, http.MethodPost, "/quota-change-requests", "owner",
		"quota-seed", quotaRequestBody("", ""), nil, 201)
	p := data(created)
	aid := id(p)
	_, tag := demoCall(t, h, http.MethodGet, "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	demoCall(t, h, http.MethodPost, "/approvals/"+aid+"/decisions", "reviewer",
		"quota-seed-approve", approvalDecision(p),
		map[string]string{"If-Match": tag.Get("ETag")}, 200)
	balance, _ := demoCall(t, h, http.MethodPost, "/quota-change-requests/"+aid+"/fulfillments",
		"owner", "quota-seed-fulfill", O{"input_digest": p["input_digest"]}, nil, 200)
	b := data(balance)
	return b["account_id"].(string), b["config_revision"].(string), tag.Get("ETag")
}

func balanceRevision(t *testing.T, h http.Handler, account string) string {
	t.Helper()
	out, _ := demoCall(t, h, http.MethodGet, "/quota-accounts/"+account+"/balance",
		"owner", "", nil, nil, 200)
	return data(out)["config_revision"].(string)
}

func approvalCount(t *testing.T, h http.Handler) int {
	t.Helper()
	out, _ := demoCall(t, h, http.MethodGet, "/approvals", "reviewer", "", nil, nil, 200)
	items, _ := data(out)["items"].([]any)
	return len(items)
}

// HTTP ETag 不得充当账户配置修订；拒绝后不生成审批也不推进配置修订。
func TestETagCannotMasqueradeAsConfigRevision(t *testing.T) {
	h := demoHandler(t, false)
	account, revision, etag := seedQuotaAccount(t, h)
	count := approvalCount(t, h)
	for _, tc := range []struct {
		name, value string
		code        int
	}{
		{"强 ETag 冒充配置修订", etag, specconst.CodeInvalidParameter},
		{"弱 ETag 冒充配置修订", weakETag, specconst.CodeInvalidParameter},
		{"错误治理修订冒充配置修订", "rev-999", specconst.CodeStateConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := demoCall(t, h, http.MethodPost, "/quota-change-requests", "owner",
				"reject-"+tc.value, quotaRequestBody(account, tc.value), nil,
				specconst.StatusOf(tc.code))
			if out["code"] != float64(tc.code) || out["data"] != nil {
				t.Fatal("ETag 或错误修订未被登记码拒绝", out)
			}
		})
	}
	if approvalCount(t, h) != count {
		t.Fatal("拒绝后生成了审批")
	}
	if after := balanceRevision(t, h, account); after != revision {
		t.Fatal("拒绝后账户配置修订被推进", after, revision)
	}
}

// 预览与办理的输入摘要不一致按 409001 拒绝，不生成审批也不推进绑定代次。
func TestInputDigestMismatchRejectsPlanAndKeepsApproval(t *testing.T) {
	h := demoHandler(t, false)
	base, p := planPreview(t, h)
	before, _ := demoCall(t, h, http.MethodGet, base, "owner", "", nil, nil, 200)
	count := approvalCount(t, h)
	out, _ := demoCall(t, h, http.MethodPost, base+"/submissions", "owner", "plan-wrong-digest",
		planSubmission(p, wrongDigest()), nil, specconst.StatusOf(specconst.CodeStateConflict))
	if out["code"] != float64(specconst.CodeStateConflict) || out["data"] != nil {
		t.Fatal("预览摘要不一致未按 409001 拒绝", out)
	}
	after, _ := demoCall(t, h, http.MethodGet, base, "owner", "", nil, nil, 200)
	if data(after)["generation"] != data(before)["generation"] || approvalCount(t, h) != count {
		t.Fatal("拒绝后推进了代次或生成了审批", before, after)
	}
	created, _ := demoCall(t, h, http.MethodPost, base+"/submissions", "owner", "plan-correct",
		planSubmission(p, p["input_digest"].(string)), nil, 201)
	if id(data(created)) == "" || approvalCount(t, h) != count+1 {
		t.Fatal("正确摘要无法办理或审批数量不符", created)
	}
}

// 准备绑定、绑定版本与预览摘要，作为计划提交的唯一事实来源。
func planPreview(t *testing.T, h http.Handler) (string, O) {
	t.Helper()
	binding, _ := demoCall(t, h, http.MethodPost, "/delivery-bindings", "owner", "plan-binding",
		O{"resource_id": "demo-resource", "environment_ref": "test", "lane_key": "default"}, nil, 201)
	base := "/delivery-bindings/" + id(data(binding))
	version, _ := demoCall(t, h, http.MethodPost, base+"/versions", "owner", "plan-version",
		O{"config": O{"targets": []any{O{"target_ref": "demo-target",
			"connection_id": "demo-connection", "required": true}}}}, nil, 201)
	vid := id(data(version))
	plan, _ := demoCall(t, h, http.MethodPost, base+"/plans/preview", "owner", "",
		O{"input": O{"action": "DISABLE", "resource_version_id": "demo-resource-v1",
			"binding_version_id": vid, "evidence_refs": []any{}, "reason": "模拟停用"}}, nil, 200)
	return base, data(plan)
}

func planSubmission(p O, digest string) O {
	return O{"submission": O{"input": p["input"], "input_digest": digest,
		"expected_generation": p["expected_generation"], "preview_digest": p["preview_digest"]}}
}

// 办理摘要与审批锁定摘要不一致时，审批保持未消费且账户配置修订不推进。
func TestQuotaFulfillmentDigestMismatchDoesNotConsumeApproval(t *testing.T) {
	h := demoHandler(t, false)
	account, revision, _ := seedQuotaAccount(t, h)
	created, _ := demoCall(t, h, http.MethodPost, "/quota-change-requests", "owner",
		"quota-next", quotaRequestBody(account, revision), nil, 201)
	p := data(created)
	aid := id(p)
	_, tag := demoCall(t, h, http.MethodGet, "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	demoCall(t, h, http.MethodPost, "/approvals/"+aid+"/decisions", "reviewer",
		"quota-next-approve", approvalDecision(p),
		map[string]string{"If-Match": tag.Get("ETag")}, 200)
	out, _ := demoCall(t, h, http.MethodPost, "/quota-change-requests/"+aid+"/fulfillments",
		"owner", "quota-wrong-digest", O{"input_digest": wrongDigest()}, nil,
		specconst.StatusOf(specconst.CodeStateConflict))
	if out["code"] != float64(specconst.CodeStateConflict) || out["data"] != nil {
		t.Fatal("办理摘要不一致未按 409001 拒绝", out)
	}
	if balanceRevision(t, h, account) != revision {
		t.Fatal("拒绝后账户配置修订被推进")
	}
	balance, _ := demoCall(t, h, http.MethodPost, "/quota-change-requests/"+aid+"/fulfillments",
		"owner", "quota-correct-digest", O{"input_digest": p["input_digest"]}, nil, 200)
	if data(balance)["config_revision"] == revision {
		t.Fatal("正确摘要未能消费原审批")
	}
}

func taskInput() O {
	return O{"kind": "OPEN_TASK", "project_ref": "demo-project", "instruction": "本机任务",
		"material_refs":  []any{testRef("demo-material", "demo-material-v1")},
		"execution_mode": "LOCAL", "runtime_config_ref": testRef("demo-model-config", "demo-model-v1"),
		"runtime_resources": []any{}}
}

// 任务受理 202 只是排队回执，操作 ID 与任务 ID 分离且查询位置指向操作。
func TestTaskAcceptanceIsNotSuccess(t *testing.T) {
	h := demoHandler(t, false)
	input := taskInput()
	preview, _ := demoCall(t, h, http.MethodPost, "/task-drafts/preview", "employee", "",
		O{"input": input}, nil, 200)
	submission := O{"submission": O{"input": input,
		"preview_digest": data(preview)["preview_digest"]}}
	accepted, head := demoCall(t, h, http.MethodPost, "/tasks", "employee", "accept",
		submission, nil, 202)
	receipt := data(accepted)
	opID, taskID := receipt["operation_id"].(string), receipt["task_id"].(string)
	if opID == "" || taskID == "" || opID == taskID || receipt["status"] != "QUEUED" {
		t.Fatal("任务受理把 202 展示为成功或混淆标识", receipt)
	}
	if head.Get("Location") != "/api/v2/task-operations/"+opID {
		t.Fatal("受理位置未指向操作查询", head)
	}
	op, _ := demoCall(t, h, http.MethodGet, "/task-operations/"+opID,
		"employee", "", nil, nil, 200)
	if data(op)["status"] != "QUEUED" || data(op)["task_id"] != taskID {
		t.Fatal("原操作查询展示了非排队状态", op)
	}
	task, _ := demoCall(t, h, http.MethodGet, "/tasks/"+taskID, "employee", "", nil, nil, 200)
	if data(task)["status"] != "QUEUED" {
		t.Fatal("任务快照把受理当执行成功", task)
	}
}

func approvePlan(t *testing.T, h http.Handler, aid string) {
	t.Helper()
	a, tag := demoCall(t, h, http.MethodGet, "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	demoCall(t, h, http.MethodPost, "/approvals/"+aid+"/decisions", "reviewer",
		"plan-approve", approvalDecision(data(a)),
		map[string]string{"If-Match": tag.Get("ETag")}, 200)
}

func submitPlan(t *testing.T, h http.Handler, base string, p O) string {
	t.Helper()
	created, _ := demoCall(t, h, http.MethodPost, base+"/submissions", "owner", "plan-submit",
		planSubmission(p, p["input_digest"].(string)), nil, 201)
	return id(data(created))
}

func publicationBody(aid, action string, p O) O {
	in := p["input"].(O)
	return O{"publication": O{"approval_id": aid, "action": action,
		"resource_version_id": "demo-resource-v1", "binding_version_id": in["binding_version_id"],
		"input_digest": p["input_digest"], "expected_generation": p["expected_generation"]}}
}

func operationCount(t *testing.T, h http.Handler) int {
	t.Helper()
	out, _ := demoCall(t, h, http.MethodGet, "/operations", "publisher", "", nil, nil, 200)
	items, _ := data(out)["items"].([]any)
	return len(items)
}

// 审批通过但无消费确认不得自动发布，消费受理仍返回排队的 202。
func TestApprovedButUnconsumedApprovalDoesNotPublish(t *testing.T) {
	h := demoHandler(t, false)
	base, p := planPreview(t, h)
	aid := submitPlan(t, h, base, p)
	if count := operationCount(t, h); count != 0 {
		t.Fatal("未消费审批已生成发布操作", count)
	}
	approvePlan(t, h, aid)
	a, _ := demoCall(t, h, http.MethodGet, "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	if data(a)["status"] != "APPROVED" || operationCount(t, h) != 0 {
		t.Fatal("审批通过但未消费却自动发布", a)
	}
	accepted, head := demoCall(t, h, http.MethodPost, base+"/operations", "publisher",
		"publish", publicationBody(aid, "DISABLE", p), nil, 202)
	receipt := data(accepted)
	if receipt["status"] != "QUEUED" ||
		head.Get("Location") != "/api/v2/operations/"+receipt["operation_id"].(string) {
		t.Fatal("消费受理未按排队回执与操作查询位置返回", accepted, head)
	}
	if count := operationCount(t, h); count != 1 {
		t.Fatal("消费后发布操作数量不符", count)
	}
}

// 阻断回执必须登记锁；同一受理命令混合阻断与恢复按 409001 拒绝。
func TestBlockAndRestoreCannotBeBatched(t *testing.T) {
	h := demoHandler(t, false)
	base, p := planPreview(t, h)
	aid := submitPlan(t, h, base, p)
	approvePlan(t, h, aid)
	_, tag := demoCall(t, h, http.MethodGet, base, "publisher", "", nil, nil, 200)
	blocked, _ := demoCall(t, h, http.MethodPost, base+"/blocks", "publisher", "block",
		O{"reason": "紧急阻断"}, map[string]string{"If-Match": tag.Get("ETag")}, 200)
	b := data(blocked)
	if b["blocked"] != true || b["block_id"] == nil || b["block_id"] == "" ||
		b["enforcement_status"] != "PENDING_CONFIRMATION" {
		t.Fatal("紧急阻断回执未登记锁", b)
	}
	for _, action := range []string{"DISABLE", "ENABLE"} {
		t.Run(action, func(t *testing.T) {
			out, head := demoCall(t, h, http.MethodPost, base+"/operations", "publisher",
				"mixed-"+action, publicationBody(aid, action, p), nil,
				specconst.StatusOf(specconst.CodeStateConflict))
			if out["code"] != float64(specconst.CodeStateConflict) || head.Get("Location") != "" {
				t.Fatal("阻断与恢复合批未按 409001 拒绝", out, head)
			}
		})
	}
	if operationCount(t, h) != 0 {
		t.Fatal("拒绝后仍生成发布操作")
	}
	current, _ := demoCall(t, h, http.MethodGet, base, "publisher", "", nil, nil, 200)
	if data(current)["blocked"] != true || data(current)["block_id"] != b["block_id"] {
		t.Fatal("锁状态未由权威域读回", current)
	}
}

// 临时登记错误不缓存为永久结果；同一原键查证仍返回原受理回执。
func TestTransientFaultsAreNotCachedAsPermanentResult(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("createRole")
	for _, code := range []int{
		specconst.CodeUpstreamInvalidResponse, specconst.CodeRequiredDatabaseDown,
		specconst.CodeAuthorizationDown, specconst.CodeDependencyUnavailable,
		specconst.CodeCapacityExhausted, specconst.CodeUpstreamTimeout,
	} {
		t.Run(specconst.RegisteredCodes()[code], func(t *testing.T) {
			calls := 0
			adapter := contractTestAdapter{
				call: func(name string, _ target.Request) (target.Response, error) {
					calls++
					if calls == 1 {
						return target.Response{}, target.Fault{Code: code}
					}
					return target.Response{
						Data: examples[name].Response.Data, ETag: strongETag,
					}, nil
				},
			}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			first := httptest.NewRecorder()
			h.ServeHTTP(first, targetReq(t, op, examples[op.Name].Body))
			assertCodedEnvelope(t, first, code)
			again := httptest.NewRecorder()
			h.ServeHTTP(again, targetReq(t, op, examples[op.Name].Body))
			if again.Code != op.Status || calls != 2 {
				t.Fatal("临时错误被缓存为永久结果", again.Code, calls)
			}
		})
	}
}

// 发布窗口未知只按原操作标识保留待核对状态，原键重放不换操作。
func TestUnknownPublicationWindowKeepsReconciling(t *testing.T) {
	h := demoHandler(t, true)
	base, p := planPreview(t, h)
	aid := submitPlan(t, h, base, p)
	approvePlan(t, h, aid)
	body := publicationBody(aid, "DISABLE", p)
	status := specconst.StatusOf(specconst.CodeDependencyUnavailable)
	out, head := demoCall(t, h, http.MethodPost, base+"/operations", "publisher",
		"publish-unknown", body, nil, status)
	if out["code"] != float64(specconst.CodeDependencyUnavailable) || out["data"] != nil {
		t.Fatal("未知回执未按登记依赖错误返回", out)
	}
	opID := head.Get("X-Operation-ID")
	if opID == "" {
		t.Fatal("未知回执未给出原操作标识", head)
	}
	op, _ := demoCall(t, h, http.MethodGet, "/operations/"+opID,
		"publisher", "", nil, nil, 200)
	if data(op)["status"] != "RECONCILING" {
		t.Fatal("窗口未知未保留待核对状态", op)
	}
	_, replay := demoCall(t, h, http.MethodPost, base+"/operations", "publisher",
		"publish-unknown", body, nil, status)
	if replay.Get("X-Operation-ID") != opID || operationCount(t, h) != 1 {
		t.Fatal("原键重放换了操作标识或产生新提交", replay)
	}
}

// 刷新、断链与自动换键都不触发第二次受理；换环境拒绝另由键域测试复验。
func TestNoNewSubmissionOnRefreshOrKeyChange(t *testing.T) {
	h := demoHandler(t, false)
	input := taskInput()
	preview, _ := demoCall(t, h, http.MethodPost, "/task-drafts/preview", "employee", "",
		O{"input": input}, nil, 200)
	submission := O{"submission": O{"input": input,
		"preview_digest": data(preview)["preview_digest"]}}
	first, _ := demoCall(t, h, http.MethodPost, "/tasks", "employee", "original",
		submission, nil, 202)
	tid := data(first)["task_id"]
	again, _ := demoCall(t, h, http.MethodPost, "/tasks", "employee", "original",
		submission, nil, 202)
	if data(again)["task_id"] != tid || data(again)["operation_id"] != data(first)["operation_id"] {
		t.Fatal("刷新或断链后按原键未返回原回执", first, again)
	}
	out, _ := demoCall(t, h, http.MethodPost, "/tasks", "employee", "auto-rotated",
		submission, nil, specconst.StatusOf(specconst.CodeStateConflict))
	if out["code"] != float64(specconst.CodeStateConflict) {
		t.Fatal("自动换键未被拒绝", out)
	}
	list, _ := demoCall(t, h, http.MethodGet, "/tasks", "employee", "", nil, nil, 200)
	items, _ := data(list)["items"].([]any)
	created := 0
	for _, item := range items {
		if item.(O)["operation_id"] == data(first)["operation_id"] {
			created++
		}
	}
	if created != 1 || len(items) != 2 {
		t.Fatal("刷新、断链或换键产生了新提交", list)
	}
}

// 写命令按登记码做语义映射；额度与并发只返回首要耗尽主体，不产生部分副作用。
func TestWriteCommandErrorMappingAndNoPartialSideEffects(t *testing.T) {
	c, examples := targetExamples(t)
	op, _ := c.Operation("startTask")
	for _, tc := range []struct {
		name string
		code int
	}{
		{"上游超时", specconst.CodeUpstreamTimeout},
		{"坏响应", specconst.CodeUpstreamInvalidResponse},
		{"托管配置", specconst.CodeManagedConfigError},
		{"额度同时耗尽按项目主体", specconst.CodeProjectQuotaExhausted},
		{"额度同时耗尽按其他主体", specconst.CodeOtherQuotaExhausted},
		{"并发限制", specconst.CodeConcurrencyLimit},
		{"频率限制", specconst.CodeRateLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			adapter := contractTestAdapter{call: func(_ string, _ target.Request) (target.Response, error) {
				calls++
				return target.Response{}, target.Fault{Code: tc.code}
			}}
			h, err := NewTarget(targetAuth(), adapter.ports())
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, targetReq(t, op, examples[op.Name].Body))
			assertCodedEnvelope(t, w, tc.code)
			if calls != 1 || w.Header().Get("Location") != "" ||
				w.Header().Get("X-Operation-ID") != "" {
				t.Fatal("同步错误产生了受理标识或额外下传", calls, w.Header())
			}
		})
	}
}
