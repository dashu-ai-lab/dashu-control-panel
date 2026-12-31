// 表驱动核对结构化日志白名单字段、敏感值脱敏与跨跳点关联不泄露凭据。
package logging_test

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/logging"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/tracing"
)

const parentTrace = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestLineContainsOnlyAllowedFields(t *testing.T) {
	line := logging.Fields{
		Service: "control-plane-api", Environment: "test",
		RequestID: "audit:example-001", TraceID: "4bf92f3577b34da6a3ce929d0e0e4736",
		SpanID: "00f067aa0ba902b7", Status: http.StatusOK, Duration: 12 * time.Millisecond,
	}.Line()
	for _, want := range []string{
		"control_plane_request", "service=control-plane-api", "environment=test",
		"request_id=audit:example-001", "trace_id=4bf92f3577b34da6a3ce929d0e0e4736",
		"span_id=00f067aa0ba902b7", "status=200", "duration_ms=12",
	} {
		if !strings.Contains(line, want) {
			t.Fatal("缺少关联字段", want, line)
		}
	}
	if strings.Count(line, "=") != 7 || strings.ContainsAny(line, "\n\r\"") {
		t.Fatal("出现白名单外字段或未转义内容", line)
	}
}

func TestSensitiveValuesAreRedacted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields logging.Fields
		secret string
	}{
		{"请求号夹带令牌", logging.Fields{RequestID: "Bearer super-secret-token"}, "super-secret-token"},
		{"服务名夹带提示词", logging.Fields{Service: "prompt body"}, "prompt body"},
		{"环境夹带密钥", logging.Fields{Environment: "secret=abc"}, "secret=abc"},
		{"跨度号夹带凭据", logging.Fields{SpanID: "credential-value"}, "credential-value"},
		{"日志注入", logging.Fields{RequestID: "id\nstatus=999"}, "status=999\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := tc.fields.Line()
			if strings.Contains(line, tc.secret) || strings.ContainsAny(line, "\n\r\"") {
				t.Fatal("敏感值或控制字符进入日志", line)
			}
			if tc.name != "日志注入" && !strings.Contains(line, "[redacted]") {
				t.Fatal("敏感值未被脱敏", line)
			}
		})
	}
}

func TestMiddlewareLogsCorrelationWithoutSecrets(t *testing.T) {
	var buffer bytes.Buffer
	log.SetOutput(&buffer)
	defer log.SetOutput(os.Stderr)
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(specconst.HeaderRequestID, "audit:example-001")
		w.WriteHeader(http.StatusAccepted)
	})
	handler := tracing.Propagate(logging.Middleware("control-plane-api", "test", inner))
	q := httptest.NewRequest(http.MethodPost, "/api/v2/tasks",
		strings.NewReader(`{"prompt":"敏感提示词正文"}`))
	q.Header.Set("Authorization", "Bearer super-secret-token")
	q.Header.Set(specconst.HeaderTraceparent, parentTrace)
	handler.ServeHTTP(httptest.NewRecorder(), q)
	out := buffer.String()
	for _, want := range []string{
		"control_plane_request", "service=control-plane-api", "environment=test",
		"request_id=audit:example-001", "trace_id=4bf92f3577b34da6a3ce929d0e0e4736",
		"span_id=", "status=202", "duration_ms=",
	} {
		if !strings.Contains(out, want) {
			t.Fatal("结构化关联字段缺失", want, out)
		}
	}
	for _, forbidden := range []string{
		"super-secret-token", "敏感提示词正文", "Authorization", "prompt", "span_id=00f067aa0ba902b7",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatal("日志泄露凭据、正文或未接续的父跨度", forbidden, out)
		}
	}
}

// 并发验证同一输出器上的关联字段不串号，敏感头与正文不进入任何一行。
func TestConcurrentCorrelationStaysIsolated(t *testing.T) {
	const workerCount = 8
	const parentTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	for _, tc := range []struct {
		name        string
		traceparent func(int) string
		traceID     func(int) string
		withSecret  bool
	}{
		{
			name: "不同追踪号并发",
			traceparent: func(index int) string {
				return fmt.Sprintf("00-%032x-%016x-01", index+1, index+1)
			},
			traceID: func(index int) string { return fmt.Sprintf("%032x", index+1) },
		},
		{
			name:        "同一追踪号并发",
			traceparent: func(int) string { return parentTrace },
			traceID:     func(int) string { return parentTraceID },
		},
		{
			name:        "敏感头并发",
			traceparent: func(int) string { return parentTrace },
			traceID:     func(int) string { return parentTraceID },
			withSecret:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buffer bytes.Buffer
			log.SetOutput(&buffer)
			defer log.SetOutput(os.Stderr)
			serveConcurrent(workerCount, tc.traceparent, tc.withSecret)
			out := buffer.String()
			lines := strings.Split(strings.TrimSpace(out), "\n")
			if len(lines) != workerCount {
				t.Fatal("并发请求日志条数不符", len(lines), out)
			}
			for index := 0; index < workerCount; index++ {
				assertConcurrentLine(t, lines, index, tc.traceID(index))
			}
			if tc.withSecret {
				for _, forbidden := range []string{
					"super-secret-token", "敏感提示词正文", "Authorization", "prompt",
				} {
					if strings.Contains(out, forbidden) {
						t.Fatal("并发日志泄露敏感值", forbidden, out)
					}
				}
			}
		})
	}
}

// serveConcurrent 并发提交请求并等待全部结构化日志写完，供关联字段复核。
func serveConcurrent(count int, traceparent func(int) string, withSecret bool) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set(specconst.HeaderRequestID, "audit:"+q.URL.Path)
		w.WriteHeader(http.StatusAccepted)
	})
	handler := tracing.Propagate(logging.Middleware("control-plane-api", "test", inner))
	var wg sync.WaitGroup
	wg.Add(count)
	for index := 0; index < count; index++ {
		go func(index int) {
			defer wg.Done()
			serveOne(handler, index, traceparent, withSecret)
		}(index)
	}
	wg.Wait()
}

// serveOne 构造单个请求；敏感分支只加请求头与正文，不参与日志字段。
func serveOne(handler http.Handler, index int, traceparent func(int) string, withSecret bool) {
	path := "/api/v2/tasks/" + strconv.Itoa(index)
	body := strings.NewReader("")
	if withSecret {
		body = strings.NewReader(`{"prompt":"敏感提示词正文"}`)
	}
	q := httptest.NewRequest(http.MethodPost, path, body)
	q.Header.Set(specconst.HeaderTraceparent, traceparent(index))
	if withSecret {
		q.Header.Set("Authorization", "Bearer super-secret-token")
	}
	handler.ServeHTTP(httptest.NewRecorder(), q)
}

// assertConcurrentLine 校验某一条并发日志只带自己的请求号、追踪号与接续后的跨度。
func assertConcurrentLine(t *testing.T, lines []string, index int, traceID string) {
	t.Helper()
	marker := "request_id=audit:/api/v2/tasks/" + strconv.Itoa(index)
	line := ""
	for _, candidate := range lines {
		if !strings.Contains(candidate, marker) {
			continue
		}
		if line != "" {
			t.Fatal("请求号重复出现", marker)
		}
		line = candidate
	}
	if line == "" {
		t.Fatal("请求号丢失或串号", marker)
	}
	for _, want := range []string{"trace_id=" + traceID, "span_id=", "status=202"} {
		if !strings.Contains(line, want) {
			t.Fatal("并发关联字段不符", want, line)
		}
	}
	if strings.Contains(line, "span_id=00f067aa0ba902b7") {
		t.Fatal("并发请求沿用了父跨度", line)
	}
}
