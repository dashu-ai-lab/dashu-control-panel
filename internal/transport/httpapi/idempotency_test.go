// 表驱动复验 50 项写命令的键必填、键域、规范化摘要与失败回执不夹带 ID。
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/targetdemo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

const writeOperationCount = 50

// 生成目录里所有写操作都必须声明必填幂等键；缺键与非法取值分别按登记码拒绝。
func TestWriteOperationsRequireIdempotencyKey(t *testing.T) {
	c, examples := targetExamples(t)
	adapter := contractTestAdapter{call: func(name string, _ target.Request) (target.Response, error) {
		return target.Response{Data: examples[name].Response.Data}, nil
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	for _, op := range c.Operations {
		if !requiresKey(op) {
			continue
		}
		writes++
		t.Run(op.Name, func(t *testing.T) {
			for _, tc := range []struct {
				name, key string
				code      int
			}{
				{"缺键", "", specconst.CodeMissingParameter},
				{"键过短", "short", specconst.CodeInvalidParameter},
				{"非 ASCII", "test-command-密令-0001", specconst.CodeInvalidParameter},
				{"超长", strings.Repeat("a", 129), specconst.CodeInvalidParameter},
			} {
				t.Run(tc.name, func(t *testing.T) {
					q := targetReq(t, op, examples[op.Name].Body)
					q.Header.Del("Idempotency-Key")
					if tc.key != "" {
						q.Header.Set("Idempotency-Key", tc.key)
					}
					w := httptest.NewRecorder()
					h.ServeHTTP(w, q)
					assertCodedEnvelope(t, w, tc.code)
				})
			}
		})
	}
	if writes != writeOperationCount {
		t.Fatal("写操作数量与契约不符", writes)
	}
}

func requiresKey(op target.Operation) bool {
	for _, p := range op.Parameters {
		if p.Name == "Idempotency-Key" && p.Required {
			return true
		}
	}
	return false
}

// assertCodedEnvelope 核对三字段信封、登记码、data:null 与公共响应头。
func assertCodedEnvelope(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	var envelope struct {
		Code    int
		Message string
		Data    json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil ||
		len(w.Body.Bytes()) == 0 {
		t.Fatal("响应不是三字段信封", w.Body.String())
	}
	if envelope.Code != code || envelope.Message == "" ||
		string(envelope.Data) != "null" || w.Code != specconst.StatusOf(code) {
		t.Fatal("登记码或状态等式不符", code, w.Code, w.Body.String())
	}
	if w.Header().Get(specconst.HeaderRequestID) == "" ||
		w.Header().Get(specconst.HeaderCacheControl) != specconst.CacheNoStore {
		t.Fatal("缺少公共响应头", w.Header())
	}
}

// 追踪号、请求号与令牌不进入规范化摘要；条件头与业务字段进入摘要。
func TestCanonicalDigestExcludesTransientHeaders(t *testing.T) {
	h := demoHandler(t, false)
	body := O{"name": "摘要角色", "actions": []any{"task.read"}}
	created, head := demoCall(t, h, http.MethodPost, "/roles", "owner", "digest", body, nil, 201)
	replayed, replayHeaders := demoCall(t, h, http.MethodPost, "/roles", "owner", "digest",
		body, map[string]string{"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
			"X-Trace-ID": "diagnostic-only", "X-Request-ID": "another-request"}, 201)
	if id(data(created)) != id(data(replayed)) || head.Get("Location") != replayHeaders.Get("Location") {
		t.Fatal("原键重放未返回原回执", created, replayed)
	}
	changed := O{"name": "另一个角色", "actions": []any{"task.read"}}
	out, _ := demoCall(t, h, http.MethodPost, "/roles", "owner", "digest", changed, nil, 409)
	if out["code"] != float64(specconst.CodeIdempotencyConflict) {
		t.Fatal("同键异参未按 409002 拒绝", out)
	}
	assertCodedEnvelope(t, replayFailureRecorder(t, h, changed), specconst.CodeIdempotencyConflict)
}

// replayFailureRecorder 复用同键异参请求，补做三字段信封与状态等式断言。
func replayFailureRecorder(t *testing.T, h http.Handler, body O) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	q := httptest.NewRequest(http.MethodPost, "/api/v2/roles", strings.NewReader(string(raw)))
	q.Header.Set("Authorization", "Bearer owner")
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Idempotency-Key", "test-key-000000-digest")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	return w
}

// 权威域摘要包含原始条件头，键域含租户与原环境，不因跨环境复用放行李回执。
func TestAuthorityKeyDomainAndDigest(t *testing.T) {
	scope := r.Scope{Tenant: "local-demo", Environment: "test", Team: "engineering"}
	service, err := targetdemo.New(scope, false)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := service.Ports().Endpoint("createRole")
	actor := r.Actor{Scope: scope, ID: "demo-owner", Role: "owner"}
	q := target.Request{IdempotencyKey: "test-key-000000-domain",
		Body: O{"name": "域内角色", "actions": []any{"task.read"}}, IfMatch: `"rev-1"`}
	first, err := endpoint(context.Background(), actor, q)
	if err != nil {
		t.Fatal(err)
	}
	q.RequestID = "another-request"
	again, err := endpoint(context.Background(), actor, q)
	if err != nil || first.Data["id"] != again.Data["id"] {
		t.Fatal("仅诊断号变化却未按原键恢复", err, first, again)
	}
	q.IfMatch = `"rev-2"`
	_, err = endpoint(context.Background(), actor, q)
	if !isFaultCode(err, specconst.CodeIdempotencyConflict) {
		t.Fatal("条件头变化未判为同键异参", err)
	}
	other, err := targetdemo.New(r.Scope{Tenant: "local-demo", Environment: "prod"}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = other.Ports().Endpoint("createRole")(context.Background(), actor, q)
	if !errors.Is(err, r.ErrForbidden) {
		t.Fatal("跨环境复用原键未被拒绝", err)
	}
}

func isFaultCode(err error, code int) bool {
	var f target.Fault
	return errors.As(err, &f) && f.Code == code
}

// 失败响应的 data 必须为 null；已分配且可见的操作 ID 只放在响应头。
func TestFailureEnvelopeKeepsOperationIDInHeader(t *testing.T) {
	c, examples := targetExamples(t)
	adapter := contractTestAdapter{call: func(name string, _ target.Request) (target.Response, error) {
		_ = examples[name]
		return target.Response{}, target.Fault{Code: specconst.CodeStateConflict,
			OperationID: "operation_001"}
	}}
	h, err := NewTarget(targetAuth(), adapter.ports())
	if err != nil {
		t.Fatal(err)
	}
	op, ok := c.Operation("createRole")
	if !ok {
		t.Fatal("缺少正式操作")
	}
	q := targetReq(t, op, examples[op.Name].Body)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	assertCodedEnvelope(t, w, specconst.CodeStateConflict)
	if w.Header().Get("X-Operation-ID") != "operation_001" ||
		strings.Contains(w.Body.String(), "operation_001") {
		t.Fatal("操作 ID 未只由响应头承载", w.Header(), w.Body.String())
	}
}
