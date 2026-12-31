// Package tracing 只解析与接续 W3C traceparent，不据此推导身份、权限或授权结论。
package tracing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// W3C 版本、十六进制长度与字段数集中登记，避免业务魔幻数字散落。
const (
	TraceVersion  = "00"
	TraceIDBytes  = 16
	SpanIDBytes   = 8
	TraceIDHexLen = 32
	SpanIDHexLen  = 16
	FlagsHexLen   = 2
	FieldCount    = 4
	HexDigits     = "0123456789abcdef"
	UnsampledFlag = "00"
)

// Context 是可接续的追踪上下文；SpanID 是当前跨度，向下游传播时作为 parent-id。
type Context struct {
	TraceID string
	SpanID  string
	Flags   string
}

type contextKey struct{}

// Parse 只接受 version 00 的规范四字段小写十六进制 traceparent。
// 全零 trace-id／parent-id、多余字段、大写与非十六进制字符一律视为无上下文。
func Parse(header string) (Context, bool) {
	fields := strings.Split(header, "-")
	if len(fields) != FieldCount || fields[0] != TraceVersion {
		return Context{}, false
	}
	if !isHex(fields[1], TraceIDHexLen) || !isHex(fields[2], SpanIDHexLen) ||
		!isHex(fields[3], FlagsHexLen) {
		return Context{}, false
	}
	if strings.Trim(fields[1], "0") == "" || strings.Trim(fields[2], "0") == "" {
		return Context{}, false
	}
	return Context{TraceID: fields[1], SpanID: fields[2], Flags: fields[3]}, true
}

func isHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, c := range value {
		if !strings.ContainsRune(HexDigits, c) {
			return false
		}
	}
	return true
}

func randomHex(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

// Child 生成新的当前跨度：合法父上下文保留 trace-id 与 flags，否则新建整条追踪。
func Child(parent Context, valid bool) (Context, error) {
	span, err := randomHex(SpanIDBytes)
	if err != nil {
		return Context{}, err
	}
	if valid {
		return Context{TraceID: parent.TraceID, SpanID: span, Flags: parent.Flags}, nil
	}
	trace, err := randomHex(TraceIDBytes)
	if err != nil {
		return Context{}, err
	}
	return Context{TraceID: trace, SpanID: span, Flags: UnsampledFlag}, nil
}

// Header 产出可传给下游适配器的规范 traceparent，不附加诊断头。
func Header(c Context) string {
	return TraceVersion + "-" + c.TraceID + "-" + c.SpanID + "-" + c.Flags
}

// WithContext 把追踪上下文放进请求上下文，绝不作为可信身份或授权结论。
func WithContext(ctx context.Context, c Context) context.Context {
	return context.WithValue(ctx, contextKey{}, c)
}

// FromContext 取出已核验入口接续的追踪上下文。
func FromContext(ctx context.Context) (Context, bool) {
	c, ok := ctx.Value(contextKey{}).(Context)
	return c, ok
}

// Propagate 接续 W3C 上下文并交给下一个 handler；自定义诊断头不参与传播。
// 随机数不可用时只跳过追踪上下文，不伪造 trace-id 或影响业务响应。
func Propagate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		parent, valid := Parse(q.Header.Get(specconst.HeaderTraceparent))
		child, err := Child(parent, valid)
		if err == nil {
			q = q.WithContext(WithContext(q.Context(), child))
		}
		next.ServeHTTP(w, q)
	})
}
