package httpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

const testUsageID = "aa000000-0000-0000-0000-000000000001"
const testUsageQuery = "?from=2026-12-20T00:00:00Z&to=2026-12-21T00:00:00Z&limit=1&subject_ref=employee"
const testEmployeeMetrics = `{"invocation_count":1,"physical_call_count":1,"unknown_count":0,` +
	`"tokens":null,"token_unknown_count":1,"costs":[],"cost_unknown_count":1}`
const testDetailMeasurement = `{"resource_version_id":"v1","provider_ref":"vendor","price_version":"p1",` +
	`"org_ref":null,"session_id":null,"workflow_run_id":null,"node_id":null,"receipt_ref":null,` +
	`"ledger_ref":null,"latency_ms":null,"result_status":"UNKNOWN","token_state":"UNKNOWN",` +
	`"tokens":null,"cost_state":"UNKNOWN","costs":[]}`

type reportAuthFunc func(*http.Request) (r.Actor, error)

func (f reportAuthFunc) Authenticate(q *http.Request) (r.Actor, error) { return f(q) }

// 使用真实 HTTP 路由与 TLS 上游，测试夹具只代替报表源和员工凭据签发。
func testUsageBFF(t *testing.T, upstream http.Handler) http.Handler {
	t.Helper()
	server := httptest.NewTLSServer(upstream)
	t.Cleanup(server.Close)
	actor := r.Actor{ID: "operator", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	creds := taskCredentials(func(_ context.Context, a r.Actor, aud string) (string, string, error) {
		if a != actor || aud != "governance-metering-report" {
			t.Errorf("unexpected actor or audience: %v %q", a, aud)
			return "", "", r.ErrAuthorizationUnavailable
		}
		return "bff-service-token", "employee-delegation", nil
	})
	ports, err := newUsagePorts(server.URL, creds, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	auth := reportAuthFunc(func(*http.Request) (r.Actor, error) { return actor, nil })
	report, err := httpapi.NewUsageReadPilot(auth, ports)
	if err != nil {
		t.Fatal(err)
	}
	return httpapi.MountUsageReads(http.NotFoundHandler(), report)
}

func TestUsageBFF(t *testing.T) {
	for _, tc := range []struct {
		name, path, data, want       string
		upstreamStatus, code, status int
		mismatch                     bool
	}{
		{"employees", "employees" + testUsageQuery,
			`{"items":[{"employee_id":"employee","display_name":null,"metrics":` + testEmployeeMetrics +
				`}],"next_cursor":null,"as_of":"2026-12-21T00:05:00Z"}`, `"employee_id":"employee"`,
			200, 0, 200, false},
		{"details", "invocations/" + testUsageID, testUsageDetail("test"), `"cost_state":"UNKNOWN"`,
			200, 0, 200, false},
		{"wrong environment", "invocations/" + testUsageID, testUsageDetail("other"), `"code":502001`,
			200, 0, 502, false},
		{"uncorrelated result", "invocations/" + testUsageID, testUsageDetail("test"), `"code":502001`,
			200, 0, 502, true},
		{"object invisible", "invocations/" + testUsageID, "null", `"code":404001`, 404, 404001, 404, false},
		{"internal credential rejected", "invocations/" + testUsageID, "null", `"code":503002`,
			401, 401001, 503, false},
		{"metering unavailable", "employees" + testUsageQuery, "null", `"code":503003`,
			503, 503003, 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := testUsageBFF(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if !strings.HasPrefix(req.URL.Path, "/internal/v1/usage/") ||
					req.Header.Get("Authorization") != "Bearer bff-service-token" ||
					req.Header.Get("X-Task-Delegation") != "employee-delegation" {
					t.Error("incorrect report origin or employee credentials")
				}
				employeeFilter := req.URL.Query().Get("subject_ref")
				if strings.HasSuffix(req.URL.Path, "/employees") && employeeFilter != "employee" {
					t.Error("employee filter was not forwarded")
				}
				correlation := req.Header.Get("X-Request-ID")
				if tc.mismatch {
					correlation = "unrelated"
				}
				w.Header().Set("X-Request-ID", correlation)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.upstreamStatus)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"code": tc.code, "message": "success", "data": json.RawMessage(tc.data),
				})
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/v2/usage/"+tc.path, nil)
			req.Header.Set("Authorization", "Bearer desktop-session")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}

func testUsageDetail(environment string) string {
	return `{"invocation_id":"` + testUsageID + `","employee_id":"employee","execution_subject_ref":"worker",` +
		`"task_id":null,"project_ref":null,"resource_id":"resource","model_ref":null,"channel":null,` +
		`"environment_ref":"` + environment + `","unit":"TOKEN","reserved":"0","settled":"5",` +
		`"state":"SETTLED","occurred_at":"2026-12-20T02:04:00Z","measurement":` + testDetailMeasurement + `}`
}
