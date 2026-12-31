// 表驱动核对 W3C traceparent 解析、接续与自定义诊断头隔离。
package tracing_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/tracing"
)

const validParent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestParseAcceptsOnlyCanonicalTraceparent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		valid  bool
	}{
		{"规范采样上下文", validParent, true},
		{"不采样标记", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00", true},
		{"缺失", "", false},
		{"全零 trace-id", "00-00000000000000000000000000000000-00f067aa0ba902b7-01", false},
		{"全零 parent-id", "00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01", false},
		{"大写十六进制", "00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01", false},
		{"多余字段", validParent + "-extra", false},
		{"短 trace-id", "00-4bf92f3577b34da6a3ce929d0e0e473-00f067aa0ba902b7-01", false},
		{"非法字符", "00-4bf92f3577b34da6a3ce929d0e0e473g-00f067aa0ba902b7-01", false},
		{"未来版本不自行解释", "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, ok := tracing.Parse(tc.header)
			if ok != tc.valid {
				t.Fatal("解析结果与预期不符", tc.header, ok)
			}
			if ok && (len(c.TraceID) != tracing.TraceIDHexLen ||
				len(c.SpanID) != tracing.SpanIDHexLen || len(c.Flags) != tracing.FlagsHexLen) {
				t.Fatal("字段长度不符", c)
			}
		})
	}
}

func TestChildContinuesTraceAndRotatesSpan(t *testing.T) {
	parent, ok := tracing.Parse(validParent)
	if !ok {
		t.Fatal("父上下文未通过解析")
	}
	for _, tc := range []struct {
		name      string
		parent    tracing.Context
		valid     bool
		wantTrace string
		wantFlags string
	}{
		{"合法父上下文", parent, true, parent.TraceID, parent.Flags},
		{"无父上下文", tracing.Context{}, false, "", tracing.UnsampledFlag},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child, err := tracing.Child(tc.parent, tc.valid)
			if err != nil || len(child.SpanID) != tracing.SpanIDHexLen {
				t.Fatal("未生成当前跨度", child, err)
			}
			if tc.valid && (child.TraceID != tc.wantTrace || child.Flags != tc.wantFlags ||
				child.SpanID == tc.parent.SpanID) {
				t.Fatal("未接续 trace-id／flags 或未轮换 span-id", child)
			}
			if !tc.valid && (child.TraceID == tc.parent.TraceID ||
				strings.Trim(child.TraceID, "0") == "") {
				t.Fatal("新追踪未生成有效 trace-id", child)
			}
			roundTrip, ok := tracing.Parse(tracing.Header(child))
			if !ok || roundTrip != child {
				t.Fatal("下游 traceparent 不可复验", tracing.Header(child))
			}
		})
	}
}

func TestPropagateIgnoresCustomTraceHeader(t *testing.T) {
	for _, tc := range []struct {
		name        string
		traceparent string
		wantTrace   string
	}{
		{"接续合法上下文", validParent, "4bf92f3577b34da6a3ce929d0e0e4736"},
		{"自定义头不能替代标准传播", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got tracing.Context
			var present bool
			handler := tracing.Propagate(http.HandlerFunc(func(_ http.ResponseWriter, q *http.Request) {
				got, present = tracing.FromContext(q.Context())
			}))
			q := httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
			q.Header.Set(specconst.HeaderCustomTrace, "caller-declared-trace")
			if tc.traceparent != "" {
				q.Header.Set(specconst.HeaderTraceparent, tc.traceparent)
			}
			handler.ServeHTTP(httptest.NewRecorder(), q)
			if !present || strings.Trim(got.TraceID, "0") == "" || got.SpanID == "00f067aa0ba902b7" {
				t.Fatal("追踪上下文未接续", got, present)
			}
			if tc.wantTrace != "" && got.TraceID != tc.wantTrace {
				t.Fatal("自定义诊断头影响了 trace-id", got)
			}
			if tc.wantTrace == "" && got.TraceID == "caller-declared-trace" {
				t.Fatal("自定义诊断头被当作 trace-id", got)
			}
			if _, ok := tracing.FromContext(context.Background()); ok {
				t.Fatal("空白上下文不应带追踪结论")
			}
		})
	}
}
