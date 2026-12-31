// Package logging 只输出关联字段与状态的结构化日志，绝不记录凭据或敏感正文。
package logging

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/tracing"
)

// 字段长度上界与敏感标记集中登记；日志字段采用白名单，不接受任意键值。
const (
	maxFieldLength = 128
	redactedValue  = "-"
)

var sensitiveMarkers = []string{
	"bearer ", "token", "secret", "password", "prompt", "credential",
	"api-key", "authorization",
}

// Fields 是允许出现在日志中的固定字段集合。
type Fields struct {
	Service, Environment, RequestID, TraceID, SpanID string
	Status                                           int
	Duration                                         time.Duration
}

// sanitize 去掉控制字符、等号与引号，命中敏感标记即替换为占位符。
func sanitize(value string) string {
	lower := strings.ToLower(value)
	for _, marker := range sensitiveMarkers {
		if strings.Contains(lower, marker) {
			return "[redacted]"
		}
	}
	if len(value) > maxFieldLength {
		value = value[:maxFieldLength]
	}
	var builder strings.Builder
	for _, c := range value {
		if c < ' ' || c == 0x7f || c == '=' || c == '"' {
			continue
		}
		builder.WriteRune(c)
	}
	if builder.Len() == 0 {
		return redactedValue
	}
	return builder.String()
}

// Line 生成单行键值日志：关联号、服务、环境、状态与耗时，不含请求头或正文。
func (f Fields) Line() string {
	return "control_plane_request" +
		" service=" + sanitize(f.Service) +
		" environment=" + sanitize(f.Environment) +
		" request_id=" + sanitize(f.RequestID) +
		" trace_id=" + sanitize(f.TraceID) +
		" span_id=" + sanitize(f.SpanID) +
		" status=" + strconv.Itoa(f.Status) +
		" duration_ms=" + strconv.FormatInt(f.Duration.Milliseconds(), 10)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

// Middleware 在请求结束后输出一条结构化日志，不从请求头或正文取任何内容。
func Middleware(service, environment string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		started := time.Now()
		capture := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(capture, q)
		if capture.status == 0 {
			capture.status = http.StatusOK
		}
		fields := Fields{
			Service: service, Environment: environment,
			RequestID: w.Header().Get(specconst.HeaderRequestID),
			Status:    capture.status, Duration: time.Since(started),
		}
		if trace, ok := tracing.FromContext(q.Context()); ok {
			fields.TraceID, fields.SpanID = trace.TraceID, trace.SpanID
		}
		log.Printf("%s", fields.Line())
	})
}
