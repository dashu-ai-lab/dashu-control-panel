package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/demo"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/httpclient"
	identityclient "github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/identity"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/targetdemo"
)

type O = target.Object

func testRef(id, version string) O {
	b, _ := json.Marshal([]string{id, version})
	return O{"id": id, "version_id": version, "digest": fmt.Sprintf("sha256:%x", sha256.Sum256(b))}
}
func demoHandler(t *testing.T, unknown bool) http.Handler {
	t.Helper()
	scope := r.Scope{Tenant: "local-demo", Environment: "test", Team: "engineering"}
	m, e := targetdemo.New(scope, unknown)
	if e != nil {
		t.Fatal(e)
	}
	auth := demo.NewAuth(map[string]r.Actor{"owner": {Scope: scope, ID: "demo-owner", Role: "owner"}, "reviewer": {Scope: scope, ID: "demo-reviewer", Role: "reviewer"}, "reviewer2": {Scope: scope, ID: "demo-reviewer_2", Role: "reviewer"}, "publisher": {Scope: scope, ID: "demo-publisher", Role: "publisher"}, "employee": {Scope: scope, ID: "demo-employee", Role: "employee"}, "employee2": {Scope: scope, ID: "demo-employee_2", Role: "employee"}, "outsider": {Scope: r.Scope{Tenant: "other", Environment: "test", Team: "engineering"}, ID: "demo-owner", Role: "owner"}})
	h, e := NewTarget(auth, m.Ports())
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func demoCall(t *testing.T, h http.Handler, method, path, who, key string, body O, headers map[string]string, status int) (O, http.Header) {
	t.Helper()
	raw := ""
	if body != nil {
		b, _ := json.Marshal(body)
		raw = string(b)
	}
	q := httptest.NewRequest(method, "/api/v2"+path, strings.NewReader(raw))
	q.Header.Set("Authorization", "Bearer "+who)
	q.Header.Set("Content-Type", "application/json")
	if key != "" {
		q.Header.Set("Idempotency-Key", "test-key-000000-"+key)
	}
	for k, v := range headers {
		q.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != status {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
	}
	var out O
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatal(e)
	}
	return out, w.Header()
}
func data(o O) O    { v, _ := o["data"].(map[string]any); return v }
func id(o O) string { return o["id"].(string) }
func TestTargetAll121MockDispatch(t *testing.T) {
	c, examples := targetExamples(t)
	h := demoHandler(t, false)
	for _, op := range c.Operations {
		t.Run(op.Name, func(t *testing.T) {
			q := targetReq(t, op, examples[op.Name].Body)
			switch op.Name {
			case "decideApproval":
				q.Header.Set("Authorization", "Bearer reviewer")
			case "startPublication", "reconcileOperation", "blockBinding":
				q.Header.Set("Authorization", "Bearer publisher")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, q)
			if w.Code == 500 || w.Code == 502 || w.Code == 405 {
				t.Fatalf("unexpected adapter failure %d: %s", w.Code, w.Body.String())
			}
			var out O
			if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
				t.Fatal(e)
			}
			if w.Code >= 400 {
				code := int(out["code"].(float64))
				found := false
				for _, allowed := range op.Errors {
					if code == allowed {
						found = true
					}
				}
				if !found {
					t.Fatalf("unregistered for operation %d: %s", code, w.Body.String())
				}
			} else if c.Validate(op.Response, data(out)) != 0 {
				t.Fatal("invalid mock response", out)
			}
		})
	}
}
func TestTargetMockContinuation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mismatch bool
	}{
		{"新根与原操作查证", false},
		{"原版本被替换", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := demoHandler(t, false)
			call := func(method, path, key string, body O, status int) O {
				t.Helper()
				out, _ := demoCall(t, h, method, path, "employee", key, body, nil, status)
				return data(out)
			}
			// 取已完成的固定任务及原成果，不能从逻辑成果的最新版本反推。
			items := call("GET", "/tasks", "", nil, 200)["items"].([]any)
			parent := items[0].(map[string]any)["id"].(string)
			path := "/tasks/" + parent
			before := call("GET", path, "", nil, 200)
			refs := before["artifact_refs"]
			input := O{"kind": "OPEN_TASK", "project_ref": "demo-project", "instruction": "续改原文",
				"material_refs": []any{}, "execution_mode": "LOCAL", "runtime_resources": []any{},
				"runtime_config_ref": testRef("demo-model-config", "demo-model-v1")}
			preview := call("POST", "/task-drafts/preview", "", O{"input": input,
				"continuation": O{"parent_task_id": parent, "artifact_refs": refs}}, 200)
			body := O{"artifact_refs": refs, "submission": O{"input": input, "preview_digest": preview["preview_digest"]}}
			if tc.mismatch {
				body["artifact_refs"] = []any{testRef("demo-artifact", "other-version")}
				call("POST", path+"/continuations", "continue", body, 409)
				return
			}
			accepted := call("POST", path+"/continuations", "continue", body, 202)
			child := accepted["task_id"].(string)
			if child == parent || accepted["operation_id"] == before["operation_id"] {
				t.Fatal("续改复用了父任务或原操作")
			}
			// 同键只恢复原回执，另一个键不能再次消费同一预览。
			replay := call("POST", path+"/continuations", "continue", body, 202)
			call("POST", path+"/continuations", "new-key", body, 409)
			if !reflect.DeepEqual(accepted, replay) || !reflect.DeepEqual(before, call("GET", path, "", nil, 200)) {
				t.Fatal("重放改变了原回执或父任务")
			}
			op := call("GET", "/task-operations/"+accepted["operation_id"].(string), "", nil, 200)
			current := call("GET", "/tasks/"+child, "", nil, 200)
			if op["task_id"] != child || current["status"] != "QUEUED" || current["attempt_id"] == before["attempt_id"] {
				t.Fatal("新任务的操作、状态或尝试不符")
			}
		})
	}
}

func TestTargetMockTaskLifecycle(t *testing.T) {
	h := demoHandler(t, false)
	call := func(method, path, who, key string, b O, status int) O {
		v, _ := demoCall(t, h, method, path, who, key, b, nil, status)
		return data(v)
	}
	input := O{"kind": "OPEN_TASK", "project_ref": "demo-project", "instruction": "本机任务", "material_refs": []any{testRef("demo-material", "demo-material-v1")}, "execution_mode": "LOCAL", "runtime_config_ref": testRef("demo-model-config", "demo-model-v1"), "runtime_resources": []any{}}
	preview := call("POST", "/task-drafts/preview", "employee", "", O{"input": input}, 200)
	submission := O{"submission": O{"input": input, "preview_digest": preview["preview_digest"]}}
	receipt := call("POST", "/tasks", "employee", "start", submission, 202)
	tid := receipt["task_id"].(string)
	if tid == receipt["operation_id"] {
		t.Fatal("IDs not independent")
	}
	repeat := call("POST", "/tasks", "employee", "start", submission, 202)
	if repeat["task_id"] != tid {
		t.Fatal("idempotency")
	}
	call("POST", "/tasks", "employee", "reuse-preview", submission, 409)
	changed := O{"submission": O{"input": input, "preview_digest": testRef("a", "b")["digest"]}}
	call("POST", "/tasks", "employee", "start", changed, 409)
	task := call("GET", "/tasks/"+tid, "employee", "", nil, 200)
	call("GET", "/tasks/"+tid, "employee2", "", nil, 404)
	call("GET", "/tasks/"+tid, "outsider", "", nil, 403)
	call("GET", "/task-operations/"+receipt["operation_id"].(string), "employee", "", nil, 200)
	claim := call("POST", "/tasks/"+tid+"/claims", "employee", "claim", O{"attempt_id": task["attempt_id"]}, 201)
	cid := claim["claim_id"].(string)
	base := "/tasks/" + tid + "/claims/" + cid
	call("POST", "/tasks/"+tid+"/claims", "employee", "claim-other", O{"attempt_id": task["attempt_id"]}, 409)
	call("GET", base, "employee", "", nil, 200)
	call("POST", base+"/renewals", "employee", "renew", O{"epoch": claim["epoch"]}, 200)
	if claimed := call("GET", "/tasks/"+tid, "employee", "", nil, 200); claimed["status"] != "QUEUED" || claimed["stage"] != "CLAIMED" {
		t.Fatal("lease alone must not start execution", claimed)
	}
	call("POST", base+"/events", "employee", "early-progress", O{"event": O{"event_id": "progress-1", "epoch": claim["epoch"], "sequence": 1, "type": "PROGRESS", "summary": "正在执行"}}, 400)
	call("POST", base+"/events", "employee", "started", O{"event": O{"event_id": "started-1", "epoch": claim["epoch"], "sequence": 1, "type": "STARTED", "summary": "开始执行"}}, 200)
	call("POST", base+"/events", "employee", "event", O{"event": O{"event_id": "progress-1", "epoch": claim["epoch"], "sequence": 2, "type": "PROGRESS", "summary": "正在执行"}}, 200)
	page := call("GET", "/tasks/"+tid+"/events?limit=1", "employee", "", nil, 200)
	cursor, ok := page["next_cursor"].(string)
	if !ok {
		t.Fatal("expected next cursor", page)
	}
	call("GET", "/tasks/"+tid+"/events?cursor="+cursor, "employee", "", nil, 200)
	report := O{"epoch": claim["epoch"], "outcome": "SUCCEEDED", "artifact_refs": []any{}}
	first := call("POST", base+"/results", "employee", "result", report, 200)
	// 完成后租约已失效，原键只恢复原决定，不能再次写入结果。
	if !reflect.DeepEqual(first, call("POST", base+"/results", "employee", "result", report, 200)) {
		t.Fatal("旧回执未原样恢复")
	}
	call("POST", base+"/results", "employee", "new-result", report, 409)
	call("POST", base+"/renewals", "employee", "old-epoch", O{"epoch": claim["epoch"]}, 409)
	task = call("GET", "/tasks/"+tid, "employee", "", nil, 200)
	if task["status"] != "SUCCEEDED" {
		t.Fatal(task)
	}
	input["instruction"] = "未领取即取消"
	preview = call("POST", "/task-drafts/preview", "employee", "", O{"input": input}, 200)
	submission = O{"submission": O{"input": input, "preview_digest": preview["preview_digest"]}}
	receipt = call("POST", "/tasks", "employee", "start-cancel", submission, 202)
	cancelled := call("POST", "/tasks/"+receipt["task_id"].(string)+"/cancellations", "employee", "cancel", O{"reason": "取消未领取任务"}, 200)
	op := call("GET", "/task-operations/"+receipt["operation_id"].(string), "employee", "", nil, 200)
	if cancelled["status"] != "CANCELLED" || op["status"] != "CANCELLED" {
		t.Fatal("cancellation not reflected on both records", cancelled, op)
	}
}

type fixtureTaskCredentials struct{}

func (fixtureTaskCredentials) Credentials(_ context.Context, actor r.Actor, audience string) (string, string, error) {
	if actor.ID != "employee" || actor.Scope.Tenant != "tenant" || actor.Scope.Environment != "test" || audience != "taskBff" {
		return "", "", r.ErrForbidden
	}
	return "test-only", "test-delegation", nil
}

func TestTaskBFFResponseFailureCode(t *testing.T) {
	for _, tc := range []struct {
		name         string
		wait         bool
		status, code int
	}{
		{"body exceeds deadline", true, 504, 504001},
		{"incomplete body without timeout", false, 502, 502001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			served := make(chan struct{}, 1)
			h := taskBFFFixtureHandler(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"code":0,`))
				w.(http.Flusher).Flush()
				served <- struct{}{}
				if tc.wait {
					<-req.Context().Done()
				}
			})
			bounded := http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				ctx, cancel := context.WithTimeout(q.Context(), 500*time.Millisecond)
				defer cancel()
				h.ServeHTTP(w, q.WithContext(ctx))
			})
			out, headers := demoCall(t, bounded, http.MethodGet,
				"/tasks", "employee", "", nil, nil, tc.status)
			select {
			case <-served:
			default:
				t.Fatal("upstream did not send a partial response")
			}
			if out["code"] != float64(tc.code) || out["data"] != nil || headers.Get("X-Request-ID") == "" {
				t.Fatalf("HTTP %d: invalid error envelope or missing request ID: %v", tc.status, out)
			}
		})
	}
}

func TestTaskBFFPaginationContract(t *testing.T) {
	_, examples := targetExamples(t)
	task := examples["listTasks"].Response.Data["items"].([]any)[0].(O)
	event := O{
		"event_id": "event-1", "sequence": 2, "task_id": "fixture-task",
		"attempt_id": "attempt-1", "type": "STARTED", "occurred_at": "2026-12-19T12:00:00Z",
		"summary": "test", "artifact_ref": nil,
	}
	later := O{}
	for k, v := range event {
		later[k] = v
	}
	later["event_id"], later["sequence"] = "event-2", 3
	otherTask := O{}
	for k, v := range task {
		otherTask[k] = v
	}
	otherTask["id"] = "fixture-other-task"
	otherTask["project_ref"] = "fixture-project"
	const eventPath = "/tasks/fixture-task/events"
	for _, tc := range []struct {
		name, path string
		items      []any
		next       any
		want       int
	}{
		{"list within requested limit", "/tasks?limit=1", []any{task}, "next", 200},
		{"list exceeds requested limit", "/tasks?limit=1", []any{task, otherTask}, nil, 502},
		{"list matches project ID", "/tasks?project_ref=fixture-project", []any{otherTask}, nil, 200},
		{"list rejects other project", "/tasks?project_ref=different-project", []any{otherTask}, nil, 502},
		{"list rejects missing project", "/tasks?project_ref=fixture-project", []any{task}, nil, 502},
		{"events ascending above lower bound", eventPath + "?after_sequence=1", []any{event, later}, nil, 200},
		{"event at exclusive lower bound", eventPath + "?after_sequence=2", []any{event}, nil, 502},
		{"events out of order", eventPath, []any{later, event}, nil, 502},
		{"events exceed requested limit", eventPath + "?limit=1", []any{event, later}, nil, 502},
		{"events repeat incoming cursor", eventPath + "?cursor=incoming", []any{later}, "incoming", 502},
		{"events advance incoming cursor", eventPath + "?cursor=incoming", []any{later}, "next", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expected := taskFixtureUpstreamURI(t, tc.path)
			h := taskBFFFixtureHandler(t, func(w http.ResponseWriter, req *http.Request) {
				if req.URL.RequestURI() != expected {
					t.Errorf("unexpected upstream request %s, want %s",
						req.URL.RequestURI(), expected)
				}
				w.Header().Set("Content-Type", "application/json")
				page := O{"items": tc.items, "next_cursor": tc.next}
				_ = json.NewEncoder(w).Encode(O{"code": 0, "message": "success", "data": page})
			})
			out, _ := demoCall(t, h, http.MethodGet, tc.path, "employee", "", nil, nil, tc.want)
			if tc.want == 502 && (out["code"] != float64(502001) || out["data"] != nil) {
				t.Fatalf("invalid page must not be exposed: %v", out)
			}
		})
	}
}

func taskFixtureUpstreamURI(t *testing.T, path string) string {
	t.Helper()
	u, err := url.ParseRequestURI("/internal/v1" + path)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	if query.Get("limit") == "" {
		query.Set("limit", "50")
	}
	u.RawQuery = query.Encode()
	return u.RequestURI()
}

// 只替换隔离测试的任务下游和认证输入，保留 Control Plane 对外路由及实际 HTTPS 转发。
func taskBFFFixtureHandler(t *testing.T, downstream http.HandlerFunc) http.Handler {
	t.Helper()
	srv := httptest.NewTLSServer(downstream)
	t.Cleanup(srv.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	ports, err := httpclient.NewTaskPilotPorts(srv.URL, ca, fixtureTaskCredentials{})
	if err != nil {
		t.Fatal(err)
	}
	scope := r.Scope{Tenant: "tenant", Environment: "test"}
	auth := demo.NewAuth(map[string]r.Actor{"employee": {ID: "employee", Scope: scope, Role: "employee"}})
	h, err := NewTarget(auth, ports)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// The Governance integration test starts the actual coordinator and invokes
// this test in a separate process. Only identity and business facts are fixtures.
func taskWireFixture(t *testing.T) (func() http.Handler, string, string) {
	t.Helper()
	origin := os.Getenv("TASK_WIRE_FIXTURE_ORIGIN")
	if origin == "" {
		t.Skip("run through Governance TestPostgresControlTaskWire")
	}
	ca, rest := pem.Decode([]byte(os.Getenv("TASK_WIRE_FIXTURE_CA")))
	if ca == nil || ca.Type != "CERTIFICATE" || len(rest) != 0 {
		t.Fatal("invalid task fixture CA")
	}
	var credentials httpclient.TaskCredentialSource = fixtureTaskCredentials{}
	var auth Authenticator = demo.NewAuth(map[string]r.Actor{
		"employee": {ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}, Role: "employee"},
	})
	who := "employee"
	mode, tenant, env := "LOCAL", "tenant", "test"
	if os.Getenv("TASK_WIRE_BACKGROUND") == "1" {
		mode, tenant, env = "BACKGROUND", "fixture-platform", "local-managed"
		if os.Getenv("TASK_WIRE_PASSWORD") == "1" {
			tenant = "local-test"
		}
	}
	if os.Getenv("TASK_WIRE_PASSWORD") == "1" {
		if mode != "BACKGROUND" || os.Getenv("TASK_WIRE_IDENTITY_ORIGIN") == "" {
			t.Fatal("password process wire requires live Identity and BACKGROUND")
		}
		token, err := os.ReadFile(os.Getenv("TASK_WIRE_ACCESS_FILE"))
		if err != nil || len(token) == 0 {
			t.Fatal("missing isolated access token")
		}
		return startTaskWireControl(t, origin, tenant, env), string(token), mode
	}
	if identityOrigin := os.Getenv("TASK_WIRE_IDENTITY_ORIGIN"); identityOrigin != "" {
		roots, err := os.ReadFile(os.Getenv("TASK_WIRE_IDENTITY_CA"))
		if err != nil {
			t.Fatal(err)
		}
		cert, err := tls.LoadX509KeyPair(os.Getenv("TASK_WIRE_CONTROL_CERT"), os.Getenv("TASK_WIRE_CONTROL_KEY"))
		if err != nil {
			t.Fatal(err)
		}
		client, err := identityclient.New(identityOrigin, tenant, env, roots, cert)
		if err != nil {
			t.Fatal(err)
		}
		token, err := os.ReadFile(os.Getenv("TASK_WIRE_ACCESS_FILE"))
		if err != nil || len(token) == 0 {
			t.Fatal("missing isolated access token", err)
		}
		auth, credentials, who = client, client, string(token)
	}
	return func() http.Handler {
		ports, err := httpclient.NewTaskPilotPorts(origin, pem.EncodeToMemory(ca), credentials)
		if err != nil {
			t.Fatal(err)
		}
		h, err := NewTaskPilot(auth, ports)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}, who, mode
}

type taskWireHTTPS struct {
	http.Handler
	origin, caFile string
}

// The password wire runs the shipped command, not an in-process substitute.
// Its proxy only lets the existing harness discard a completed response.
func startTaskWireControl(t *testing.T, governanceOrigin, tenant, environment string) func() http.Handler {
	t.Helper()
	work := t.TempDir()
	binary := filepath.Join(work, "control-plane-api")
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/control-plane-api")
	build.Dir = "../../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build actual task pilot: %v\n%s", err, out)
	}
	caFile := filepath.Join(work, "governance.pem")
	if err := os.WriteFile(caFile, []byte(os.Getenv("TASK_WIRE_FIXTURE_CA")), 0600); err != nil {
		t.Fatal(err)
	}
	certFile, keyFile, roots := taskWireServerCertificate(t, work)
	var stopPrevious func()
	return func() http.Handler {
		if stopPrevious != nil {
			stopPrevious()
		}
		reservation, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := reservation.Addr().(*net.TCPAddr)
		if err := reservation.Close(); err != nil {
			t.Fatal(err)
		}
		process, stop := context.WithCancel(context.Background())
		cmd := exec.CommandContext(process, binary)
		idOrigin := os.Getenv("TASK_WIRE_IDENTITY_ORIGIN")
		cmd.Env = []string{"CONTROL_MODE=task-bff-pilot", "CONTROL_LISTEN_PORT=" + strconv.Itoa(addr.Port),
			"CONTROL_LOCAL_TLS_CERT_FILE=" + certFile, "CONTROL_LOCAL_TLS_KEY_FILE=" + keyFile,
			"CONTROL_IDENTITY_ORIGIN=" + idOrigin, "CONTROL_IDENTITY_PUBLIC_ISSUER=" + idOrigin,
			"CONTROL_IDENTITY_TENANT_ID=" + tenant, "CONTROL_IDENTITY_ENVIRONMENT_REF=" + environment,
			"CONTROL_IDENTITY_CA_FILE=" + os.Getenv("TASK_WIRE_IDENTITY_CA"),
			"CONTROL_IDENTITY_CLIENT_CERT_FILE=" + os.Getenv("TASK_WIRE_CONTROL_CERT"),
			"CONTROL_IDENTITY_CLIENT_KEY_FILE=" + os.Getenv("TASK_WIRE_CONTROL_KEY"),
			"CONTROL_GOVERNANCE_ORIGIN=" + governanceOrigin, "CONTROL_GOVERNANCE_CA_FILE=" + caFile,
			"CONTROL_GOVERNANCE_CLIENT_CERT_FILE=" + os.Getenv("TASK_WIRE_CONTROL_GOV_CERT"),
			"CONTROL_GOVERNANCE_CLIENT_KEY_FILE=" + os.Getenv("TASK_WIRE_CONTROL_GOV_KEY")}
		logFile, err := os.CreateTemp(work, "control-log-")
		if err != nil {
			stop()
			t.Fatal(err)
		}
		cmd.Stdout, cmd.Stderr = logFile, logFile
		err = cmd.Start()
		_ = logFile.Close()
		if err != nil {
			stop()
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		stopPrevious = func() { stop(); <-done }
		t.Cleanup(stopPrevious)
		origin := &url.URL{Scheme: "https", Host: addr.String()}
		transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}}
		t.Cleanup(transport.CloseIdleConnections)
		client := &http.Client{Transport: transport, Timeout: time.Second}
		ready, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		tick := time.NewTicker(25 * time.Millisecond)
		defer tick.Stop()
		for {
			req, err := http.NewRequestWithContext(ready, http.MethodGet, origin.String()+"/healthz", nil)
			if err != nil {
				t.Fatal(err)
			}
			if response, err := client.Do(req); err == nil {
				var body struct {
					Data map[string]string `json:"data"`
				}
				err = json.NewDecoder(response.Body).Decode(&body)
				_ = response.Body.Close()
				if response.StatusCode != http.StatusOK || err != nil || body.Data["mode"] != "task-bff-pilot" {
					t.Fatal("unexpected actual task pilot health response")
				}
				t.Log("actual task-bff-pilot HTTPS process ready")
				proxy := &httputil.ReverseProxy{Transport: transport, Rewrite: func(req *httputil.ProxyRequest) { req.SetURL(origin) }}
				return &taskWireHTTPS{Handler: proxy, origin: origin.String(), caFile: certFile}
			}
			select {
			case <-done:
				out, _ := os.ReadFile(logFile.Name())
				t.Fatalf("actual task pilot exited before HTTPS readiness: %s", out)
			case <-ready.Done():
				out, _ := os.ReadFile(logFile.Name())
				t.Fatalf("actual task pilot did not become HTTPS ready: %s", out)
			case <-tick.C:
			}
		}
	}
}

func taskWireServerCertificate(t *testing.T, work string) (string, string, *x509.CertPool) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(work, "public.pem"), filepath.Join(work, "public.key")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(certFile, certPEM, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("invalid test HTTPS server trust root")
	}
	return certFile, keyFile, roots
}

func TestTaskListThroughGovernancePilot(t *testing.T) {
	want := os.Getenv("TASK_WIRE_LIST_EXPECT")
	if want == "" {
		t.Skip("run from the isolated password task-list probe")
	}
	if os.Getenv("TASK_WIRE_PASSWORD") != "1" {
		t.Fatal("requires an actual password session")
	}
	factory, token, mode := taskWireFixture(t)
	if mode != "BACKGROUND" {
		t.Fatal("unexpected fixture lane")
	}
	h := factory()
	if want == "visible" || want == "revoked" || want == "list-revoked" {
		probeNativeTaskRead(t, h, want, os.Getenv("TASK_WIRE_LIST_TASK"))
	}
	if want == "denied" || want == "list-revoked" {
		res, _ := demoCall(t, h, http.MethodGet, "/tasks", token, "", nil, nil, http.StatusForbidden)
		if res["code"] != float64(403001) {
			t.Fatal("wrong authorization failure code")
		}
		t.Logf("%s: HTTP 403/403001", want)
		return
	}
	if want != "empty" && want != "revoked" && want != "visible" {
		t.Fatal("unexpected assertion mode")
	}
	res, _ := demoCall(t, h, http.MethodGet, "/tasks", token, "", nil, nil, http.StatusOK)
	page := data(res)
	items, ok := page["items"].([]any)
	if !ok || page["next_cursor"] != nil {
		t.Fatal("invalid list response")
	}
	if want == "visible" {
		if len(items) != 1 {
			t.Fatalf("expected one task, got %d", len(items))
		}
		item, ok := items[0].(map[string]any)
		if !ok || item["id"] != os.Getenv("TASK_WIRE_LIST_TASK") || item["status"] != "QUEUED" || item["execution_mode"] != "BACKGROUND" {
			t.Fatal("list did not return the exact persisted task")
		}
	} else if len(items) != 0 {
		t.Fatal("list leaked a task without an active grant")
	}
	t.Logf("%s: HTTP 200, task count=%d", want, len(items))
}

func probeNativeTaskRead(t *testing.T, handler http.Handler, want, taskID string) {
	t.Helper()
	manifest := os.Getenv("TASK_WIRE_DESKTOP_MANIFEST")
	if manifest == "" {
		return
	}
	wire, ok := handler.(*taskWireHTTPS)
	if !ok || !filepath.IsAbs(manifest) || filepath.Base(manifest) != "Cargo.toml" {
		t.Fatal("native task probe requires an actual HTTPS process and explicit desktop manifest")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 85*time.Second)
	defer cancel()
	const name = "managed_login::https::tests::isolated_task_list_uses_native_https"
	cmd := exec.CommandContext(ctx, "cargo", "test", "--locked", "--manifest-path", manifest,
		"--features", "managed-login-ui", name, "--", "--ignored", "--exact")
	cmd.Dir = filepath.Dir(manifest)
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "TMP", "TEMP"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	cmd.Env = append(cmd.Env, "WB_TEST_TASK_CONTROL_ORIGIN="+wire.origin, "WB_TEST_TASK_CONTROL_CA="+wire.caFile,
		"WB_TEST_TASK_ACCESS_FILE="+os.Getenv("TASK_WIRE_ACCESS_FILE"),
		"WB_TEST_TASK_LIST_ID="+taskID, "WB_TEST_TASK_LIST_EXPECT="+want)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "1 passed; 0 failed") {
		t.Fatalf("native task read %s: %v\n%s", want, err, out)
	}
	t.Logf("native HTTPS task read %s passed", want)
}

// 原会话通过实际控制面 HTTPS 读取原任务，不接受临时生成的第二个任务。
func TestTaskTerminalThroughGovernanceFixture(t *testing.T) {
	tid := os.Getenv("TASK_WIRE_TERMINAL_TASK")
	if tid == "" {
		t.Skip("requires the isolated completed task wire")
	}
	newHandler, who, mode := taskWireFixture(t)
	if mode != "BACKGROUND" || os.Getenv("TASK_WIRE_PASSWORD") != "1" {
		t.Fatal("terminal wire requires original password session")
	}
	h := newHandler()
	phase := os.Getenv("TASK_WIRE_TERMINAL_EXPECT")
	for _, tc := range []struct {
		phase  string
		status int
	}{{"completed", 200}, {"artifact-revoked", 403}} {
		if phase != tc.phase {
			continue
		}
		t.Run(tc.phase, func(t *testing.T) {
			res, _ := demoCall(t, h, http.MethodGet, "/tasks/"+tid, who, "", nil, nil, tc.status)
			if tc.status == 200 {
				task := data(res)
				refs, ok := task["artifact_refs"].([]any)
				if task["id"] != tid || task["status"] != "SUCCEEDED" || !ok || len(refs) != 1 {
					t.Fatal("original task or result reference missing")
				}
				ref := refs[0].(map[string]any)
				if ref["id"] != "fixture-model-result" || ref["version_id"] != "v1" {
					t.Fatal("unexpected result reference")
				}
				op, _ := demoCall(t, h, http.MethodGet, "/task-operations/"+task["operation_id"].(string),
					who, "", nil, nil, 200)
				if data(op)["status"] != "SUCCEEDED" || data(op)["task_id"] != tid {
					t.Fatal("operation terminal state differs from task")
				}
			} else if res["data"] != nil || res["code"] != float64(403001) {
				t.Fatal("revoked artifacts leaked data")
			}
			probeNativeTaskRead(t, h, phase, tid)
		})
		return
	}
	t.Fatal("unknown terminal assertion phase")
}

func TestContinuationPilotWire(t *testing.T) {
	origin := os.Getenv("J1_FIXTURE_ORIGIN")
	if origin == "" {
		t.Skip("由任务中心隔离数据库夹具启动")
	}
	ports, err := httpclient.NewContinuationPilotPorts(origin, []byte(os.Getenv("J1_FIXTURE_CA")),
		fixtureTaskCredentials{})
	if err != nil {
		t.Fatal(err)
	}
	auth := demo.NewAuth(map[string]r.Actor{
		"employee": {ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}, Role: "employee"},
	})
	h, err := NewTaskPilot(auth, ports)
	if err != nil {
		t.Fatal(err)
	}
	if native := os.Getenv("J1_DESKTOP_NATIVE_BIN"); native != "" {
		runDesktopContinuationWire(t, h, native, os.Getenv("J1_FIXTURE_PARENT"), os.Getenv("J1_FIXTURE_KEY"))
		return
	}
	call := func(method, path, key string, body O, status int) O {
		t.Helper()
		res, _ := demoCall(t, h, method, path, "employee", key, body, nil, status)
		return data(res)
	}
	// 从权威任务快照取得确切版本，不从逻辑成果的最新版本推断。
	parent := os.Getenv("J1_FIXTURE_PARENT")
	path := "/tasks/" + parent
	before := call("GET", path, "", nil, 200)
	refs := before["artifact_refs"]
	input := O{"kind": "OPEN_TASK", "instruction": "续改原稿", "execution_mode": "LOCAL",
		"material_refs": []any{testRef("material", "v1")}, "runtime_config_ref": testRef("base", "v1"),
		"runtime_resources": []any{}}
	preview := call("POST", "/task-drafts/preview", "", O{"input": input,
		"continuation": O{"parent_task_id": parent, "artifact_refs": refs}}, 200)
	body := O{"artifact_refs": refs, "submission": O{"input": input, "preview_digest": preview["preview_digest"]}}
	call("POST", "/tasks", "wrong-route", O{"submission": body["submission"]}, 409)
	call("POST", path+"/continuations", "wrong-version", O{"artifact_refs": []any{testRef("artifact", "v2")},
		"submission": body["submission"]}, 409)
	// 首次提交已受理但响应丢失，必须以原键恢复而非再次建单。
	committed, location := dropTaskWireReceipt(t, h, "employee", path+"/continuations", "j1", body)
	accepted, headers := demoCall(t, h, "POST", path+"/continuations", "employee", "j1", body, nil, 202)
	child, op := data(accepted)["task_id"].(string), data(accepted)["operation_id"].(string)
	if parent == child || headers.Get("Location") != "/api/v2/task-operations/"+op ||
		location != headers.Get("Location") || !reflect.DeepEqual(committed, data(accepted)) {
		t.Fatal("续改原键恢复的根任务或操作定位错误")
	}
	call("POST", path+"/continuations", "j1", O{"artifact_refs": []any{testRef("artifact", "v2")},
		"submission": body["submission"]}, 409)
	call("POST", path+"/continuations", "different-key", body, 409)
	if !reflect.DeepEqual(before, call("GET", path, "", nil, 200)) ||
		call("GET", "/task-operations/"+op, "", nil, 200)["task_id"] != child ||
		call("GET", "/tasks/"+child, "", nil, 200)["status"] != "QUEUED" {
		t.Fatal("父任务历史或新任务查证不符")
	}
}

func TestTaskPilotAgainstGovernanceFixture(t *testing.T) {
	newHandler, who, mode := taskWireFixture(t)
	h := newHandler()
	call := func(method, path, key string, b O, status int) (O, http.Header) {
		t.Helper()
		v, headers := demoCall(t, h, method, path, who, key, b, nil, status)
		return data(v), headers
	}
	input := O{"kind": "OPEN_TASK", "project_ref": "test-project", "instruction": "任务链路测试",
		"material_refs": []any{testRef("material", "v1")}, "execution_mode": mode,
		"runtime_config_ref": testRef("base", "v1"), "runtime_resources": []any{}}
	if mode == "BACKGROUND" {
		input["material_refs"] = []any{} // 单模型任务不依赖知识库或材料服务。
	}
	preview, _ := call("POST", "/task-drafts/preview", "", O{"input": input}, 200)
	submission := O{"submission": O{"input": input, "preview_digest": preview["preview_digest"]}}
	start := func(key string) (string, string) {
		t.Helper()
		receipt, headers := call("POST", "/tasks", key, submission, 202)
		taskID, opID := receipt["task_id"].(string), receipt["operation_id"].(string)
		if taskID == opID || headers.Get("Location") != "/api/v2/task-operations/"+opID {
			t.Fatal("invalid acceptance receipt", receipt, headers.Get("Location"))
		}
		return taskID, opID
	}
	committedData, location := dropTaskWireReceipt(t, h, who, "/tasks", "start", submission)
	h = newHandler()
	tid, oid := start("start")
	if tid != committedData["task_id"] || oid != committedData["operation_id"] ||
		location != "/api/v2/task-operations/"+oid {
		t.Fatal("acceptance replay after response loss did not return the original IDs and Location")
	}
	t.Log("complete HTTP response loss followed by original acceptance replay verified")
	base := "/tasks/" + tid
	opPath := "/task-operations/" + oid
	op, _ := call("GET", opPath, "", nil, 200)
	if op["task_id"] != tid || op["status"] != "QUEUED" {
		t.Fatal("unexpected acceptance state", op)
	}
	task, _ := call("GET", base, "", nil, 200)
	if mode == "BACKGROUND" {
		if task["id"] != tid || task["operation_id"] != oid || task["status"] != "QUEUED" ||
			task["execution_mode"] != "BACKGROUND" {
			t.Fatal("background task does not match the persisted acceptance")
		}
		// 使用本次受理的任务和原平台会话，经实际 HTTPS 控制面走桌面原生详情适配器。
		if os.Getenv("TASK_WIRE_PASSWORD") == "1" {
			probeNativeTaskRead(t, h, "detail", tid)
		}
		return // 不复用桌面领取来证明后台任务可执行。
	}
	verifyLocalTaskWireExecution(t, call, base, opPath, tid, task)
	call("POST", "/tasks", "reuse-preview", submission, 409)
	input["instruction"] = "待取消的链路测试任务"
	preview, _ = call("POST", "/task-drafts/preview", "", O{"input": input}, 200)
	submission = O{"submission": O{"input": input, "preview_digest": preview["preview_digest"]}}
	cancelID, cancelOp := start("start-cancel")
	verifyLocalTaskWireCancellation(t, call, tid, cancelID, cancelOp)
}

// 请求照常提交，仅丢弃完整 HTTP 响应；测试观察端保留查证基准。
func dropTaskWireReceipt(t *testing.T, h http.Handler, who, path, key string, submission O) (O, string) {
	t.Helper()
	type droppedReceipt struct {
		status   int
		body     []byte
		location string
	}
	observed := make(chan droppedReceipt, 1)
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		buffer := httptest.NewRecorder()
		h.ServeHTTP(buffer, req)
		observed <- droppedReceipt{buffer.Code, buffer.Body.Bytes(), buffer.Header().Get("Location")}
		panic(http.ErrAbortHandler) // net/http closes the connection without a response.
	}))
	defer first.Close()
	raw, err := json.Marshal(submission)
	if err != nil {
		t.Fatal(err)
	}
	requestCtx, cancelRequest := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelRequest()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, first.URL+"/api/v2"+path,
		strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	req.GetBody = nil // No transport-level replay; recovery is an explicit second call.
	req.Header.Set("Authorization", "Bearer "+who)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "test-key-000000-"+key)
	resp, err := first.Client().Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if resp != nil || !errors.Is(err, io.EOF) {
		t.Fatalf("expected complete response loss, got response=%t err=%v", resp != nil, err)
	}
	first.Close()
	var committed O
	var original droppedReceipt
	select {
	case original = <-observed:
	default:
		t.Fatal("request did not reach the acceptance handler")
	}
	if original.status != http.StatusAccepted || json.Unmarshal(original.body, &committed) != nil {
		t.Fatalf("submission was not accepted before disconnect: %d", original.status)
	}
	return data(committed), original.location
}

type taskWireCall func(method, path, key string, body O, status int) (O, http.Header)

func verifyLocalTaskWireExecution(t *testing.T, call taskWireCall, base, opPath, tid string, task O) {
	t.Helper()
	claim, headers := call("POST", base+"/claims", "claim", O{"attempt_id": task["attempt_id"]}, 201)
	claimPath := base + "/claims/" + claim["claim_id"].(string)
	if headers.Get("Location") != "/api/v2"+claimPath {
		t.Fatal("invalid claim Location", headers.Get("Location"))
	}
	read, _ := call("GET", claimPath, "", nil, 200)
	for _, field := range []string{"task_id", "claim_id", "attempt_id", "epoch", "delegation_ref"} {
		if read[field] != claim[field] {
			t.Fatalf("claim read differs from receipt in %s", field)
		}
	}
	readAt, readErr := time.Parse(time.RFC3339Nano, read["expires_at"].(string))
	claimAt, claimErr := time.Parse(time.RFC3339Nano, claim["expires_at"].(string))
	if readErr != nil || claimErr != nil || !readAt.Equal(claimAt) {
		t.Fatal("claim expiry changed on read", readAt, claimAt, readErr, claimErr)
	}
	call("POST", claimPath+"/renewals", "stale-epoch", O{"epoch": claim["epoch"].(float64) + 1}, 409)
	call("POST", claimPath+"/renewals", "renew", O{"epoch": claim["epoch"]}, 200)
	if claimed, _ := call("GET", base, "", nil, 200); claimed["status"] != "QUEUED" || claimed["stage"] != "CLAIMED" {
		t.Fatal("lease alone must not start execution", claimed)
	}
	call("POST", claimPath+"/events", "early-progress", O{"event": O{
		"event_id": "wire-progress-1", "epoch": claim["epoch"], "sequence": 1, "type": "PROGRESS", "summary": "正在执行",
	}}, 400)
	call("POST", claimPath+"/events", "started", O{"event": O{
		"event_id": "wire-started", "epoch": claim["epoch"], "sequence": 1, "type": "STARTED", "summary": "开始执行",
	}}, 200)
	event := O{"event": O{
		"event_id": "wire-progress-1", "epoch": claim["epoch"], "sequence": 2, "type": "PROGRESS", "summary": "正在执行",
	}}
	call("POST", claimPath+"/events", "event", event, 200)
	call("POST", claimPath+"/events", "event", event, 200)
	page, _ := call("GET", base+"/events?limit=1", "", nil, 200)
	items := page["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["task_id"] != tid ||
		items[0].(map[string]any)["type"] != "STARTED" {
		t.Fatal("first event missing or bound to wrong task", page)
	}
	cursor, ok := page["next_cursor"].(string)
	if !ok || cursor == "" {
		t.Fatal("missing event cursor", page)
	}
	page, _ = call("GET", base+"/events?cursor="+url.QueryEscape(cursor), "", nil, 200)
	items = page["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["type"] != "PROGRESS" || page["next_cursor"] != nil {
		t.Fatal("unexpected events after the cursor or duplicate persisted", page)
	}
	result, _ := call("POST", claimPath+"/results", "result",
		O{"epoch": claim["epoch"], "outcome": "SUCCEEDED", "artifact_refs": []any{}}, 200)
	op, _ := call("GET", opPath, "", nil, 200)
	if result["status"] != "SUCCEEDED" || op["status"] != "SUCCEEDED" {
		t.Fatal("completion not visible on task and operation", result, op)
	}
}

func verifyLocalTaskWireCancellation(t *testing.T, call taskWireCall, tid, cancelID, cancelOp string) {
	t.Helper()
	listPath := "/tasks?kind=OPEN_TASK&limit=1"
	firstPage, _ := call("GET", listPath, "", nil, 200)
	listCursor, ok := firstPage["next_cursor"].(string)
	if !ok || listCursor == "" {
		t.Fatal("missing task-list cursor", firstPage)
	}
	secondPage, _ := call("GET", listPath+"&cursor="+listCursor, "", nil, 200)
	firstItems, secondItems := firstPage["items"].([]any), secondPage["items"].([]any)
	if len(firstItems) != 1 || len(secondItems) != 1 || secondPage["next_cursor"] != nil {
		t.Fatal("invalid task-list paging", firstPage, secondPage)
	}
	listed := map[any]bool{firstItems[0].(map[string]any)["id"]: true, secondItems[0].(map[string]any)["id"]: true}
	if !listed[tid] || !listed[cancelID] {
		t.Fatal("task list did not return both stored tasks", firstPage, secondPage)
	}
	call("GET", listPath+"&status=QUEUED&cursor="+listCursor, "", nil, 400)
	queued, _ := call("GET", "/tasks?status=QUEUED", "", nil, 200)
	queuedItems := queued["items"].([]any)
	if len(queuedItems) != 1 || queuedItems[0].(map[string]any)["id"] != cancelID {
		t.Fatal("task status filter did not select the queued task", queued)
	}
	cancelled, _ := call("POST", "/tasks/"+cancelID+"/cancellations", "cancel", O{"reason": "取消尚未领取的任务"}, 200)
	op, _ := call("GET", "/task-operations/"+cancelOp, "", nil, 200)
	if cancelled["status"] != "CANCELLED" || op["status"] != "CANCELLED" {
		t.Fatal("cancellation not visible on task and operation", cancelled, op)
	}
}

func TestTargetMockTransferReview(t *testing.T) {
	for _, tc := range []struct {
		name, actor string
		visible     bool
	}{
		{"原申请人", "owner", true},
		{"退回人", "reviewer", true},
		{"仅能看审批", "reviewer2", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := demoHandler(t, false)
			const path = "/resources/demo-resource"
			res, head := demoCall(t, h, "GET", path, "owner", "", nil, nil, 200)
			base := head.Get("X-Governance-Revision")
			request := O{"new_owner_ref": "demo-employee", "reason": "测试移交"}
			created, _ := demoCall(t, h, "POST", path+"/transfers", "owner", "transfer", request,
				map[string]string{"If-Governance-Revision": base}, 201)
			ap := data(created)
			url := "/approvals/" + id(ap)
			_, detail := demoCall(t, h, "GET", url, "reviewer", "", nil, nil, 200)
			locked, tag := demoCall(t, h, "GET", url+"/inputs", "reviewer", "", nil, nil, 200)
			in := data(locked)
			if in["kind"] != "RESOURCE_TRANSFER" || in["old_owner_ref"] != data(res)["owner_ref"] ||
				in["new_owner_ref"] != request["new_owner_ref"] || in["governance_revision"] != base ||
				in["input_digest"] != ap["input_digest"] || tag.Get("ETag") != detail.Get("ETag") {
				t.Fatal("移交原输入或修订不一致")
			}
			demoCall(t, h, "GET", url+"/inputs", "owner", "", nil, nil, 403)
			decision := O{"action": "RETURN", "reason": "请补充交接安排", "object_version": base,
				"input_digest": in["input_digest"]}
			result, _ := demoCall(t, h, "POST", url+"/decisions", "reviewer", "return", decision,
				map[string]string{"If-Match": tag.Get("ETag")}, 200)
			if _, exists := data(result)["return_reason"]; exists {
				t.Fatal("写回执不应返回意见正文")
			}
			read, _ := demoCall(t, h, "GET", url, tc.actor, "", nil, nil, 200)
			reason, exists := data(read)["return_reason"]
			if exists != tc.visible || (exists && reason != decision["reason"]) {
				t.Fatal("原退回意见的披露不符合权限")
			}
		})
	}
}

func TestTargetMockResourceAndSingleApproval(t *testing.T) {
	h := demoHandler(t, false)
	resource, head := demoCall(t, h, "GET", "/resources/demo-resource", "owner", "", nil, nil, 200)
	rev := head.Get("X-Governance-Revision")
	if rev == "" || data(resource)["name"] == nil {
		t.Fatal("missing governance revision")
	}
	b := O{"name": "新名称"}
	headers := map[string]string{"If-Governance-Revision": rev}
	_, newHead := demoCall(t, h, "PATCH", "/resources/demo-resource", "owner", "edit", b, headers, 200)
	if newHead.Get("X-Governance-Revision") == rev {
		t.Fatal("revision not advanced")
	}
	demoCall(t, h, "PATCH", "/resources/demo-resource", "owner", "edit", b, headers, 200)
	demoCall(t, h, "PATCH", "/resources/demo-resource", "owner", "stale", b, headers, 412)
	// Create, approve and fulfill an explicit resource transfer. Any one reviewer
	// is sufficient; the other reviewer cannot decide again.
	a, h1 := demoCall(t, h, "POST", "/resources/demo-resource/transfers", "owner", "transfer", O{"new_owner_ref": "demo-employee", "reason": "测试移交"}, map[string]string{"If-Governance-Revision": newHead.Get("X-Governance-Revision")}, 201)
	ap := data(a)
	aid := id(ap)
	_, h2 := demoCall(t, h, "GET", "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	if h1.Get("Location") != "/api/v2/approvals/"+aid {
		t.Fatal(h1)
	}
	decision := O{"action": "APPROVE", "object_version": ap["object_version"], "input_digest": ap["input_digest"], "reason": "批准"}
	_, h3 := demoCall(t, h, "POST", "/approvals/"+aid+"/decisions", "reviewer", "approve", decision, map[string]string{"If-Match": h2.Get("ETag")}, 200)
	demoCall(t, h, "POST", "/approvals/"+aid+"/decisions", "reviewer2", "approve2", decision, map[string]string{"If-Match": h3.Get("ETag")}, 409)
	result, _ := demoCall(t, h, "POST", "/resources/demo-resource/transfer-fulfillments", "owner", "fulfill", O{"approval_id": aid, "input_digest": ap["input_digest"]}, map[string]string{"If-Governance-Revision": newHead.Get("X-Governance-Revision")}, 200)
	if data(result)["owner_ref"] != "demo-employee" {
		t.Fatal(result)
	}
	demoCall(t, h, "PATCH", "/resources/demo-resource", "owner", "edit", b, headers, 403)
}
func TestTargetMockReviewHistory(t *testing.T) {
	for _, action := range []string{"RETURN", "APPROVE"} {
		t.Run(action, func(t *testing.T) {
			h := demoHandler(t, false)
			tpl, _ := demoCall(t, h, "GET", "/workflow-templates/demo-template/versions/demo-template-v1",
				"employee", "", nil, nil, 200)
			version := data(tpl)
			if version["launch"].(map[string]any)["project_required"] != true {
				t.Fatal("未披露项目必填条件")
			}
			input := O{"template_id": version["id"], "template_version_id": version["version_id"],
				"template_digest": version["digest"], "inputs": []any{},
				"material_refs": []any{testRef("demo-material", "demo-material-v1")}}
			demoCall(t, h, "POST", "/workflow-instances", "employee", "no-project", O{"input": input}, nil, 409)
			input["project_ref"] = "demo-project"
			// 演示模板只支持单份完整原稿，不能把第一份材料当成全部内容。
			originalRefs := input["material_refs"]
			input["material_refs"] = []any{testRef("demo-material", "demo-material-v1"),
				testRef("demo-material-revised", "demo-material-v2")}
			demoCall(t, h, "POST", "/workflow-instances", "employee", "multiple", O{"input": input}, nil, 409)
			input["material_refs"] = originalRefs
			flow, _ := demoCall(t, h, "POST", "/workflow-instances", "employee", "flow", O{"input": input}, nil, 201)
			fid := id(data(flow))
			base := "/workflow-instances/" + fid
			// 送审使用详情的当前强 ETag，不从创建回执推断修订。
			flow, tag := demoCall(t, h, "GET", base, "employee", "", nil, nil, 200)
			draft := data(flow)["review_draft"].(map[string]any)
			confirm := O{"material_refs": draft["material_refs"], "submission_digest": draft["submission_digest"],
				"resource_id": draft["resource_id"], "reason": "确认"}
			first, _ := demoCall(t, h, "POST", base+"/material-confirmations", "employee", "confirm", confirm,
				map[string]string{"If-Match": tag.Get("ETag")}, 200)
			current := data(first)["current_approval"].(map[string]any)
			aid := current["approval_id"].(string)
			url := "/approvals/" + aid
			list, _ := demoCall(t, h, "GET", "/todos", "reviewer", "", nil, nil, 200)
			item := data(list)["items"].([]any)[0].(map[string]any)
			todo, _ := demoCall(t, h, "GET", "/todos/"+id(item), "reviewer", "", nil, nil, 200)
			link := data(todo)["review_target"].(map[string]any)
			if link["workflow_instance_id"] != fid || link["material_version_id"] != current["material_version_id"] {
				t.Fatal("待办定位与申请不一致")
			}
			demoCall(t, h, "GET", base, "reviewer", "", nil, nil, 200)
			ap, at := demoCall(t, h, "GET", url, "reviewer", "", nil, nil, 200)
			original, it := demoCall(t, h, "GET", url+"/inputs", "reviewer", "", nil, nil, 200)
			locked := data(original)
			if at.Get("ETag") != it.Get("ETag") || locked["review_text"] != draft["review_text"] ||
				locked["input_digest"] != data(ap)["input_digest"] || locked["object_version"] != link["material_version_id"] {
				t.Fatal("审批和原稿不一致")
			}
			demoCall(t, h, "GET", url+"/inputs", "employee2", "", nil, nil, 404)
			decision := O{"action": action, "object_version": locked["object_version"],
				"input_digest": locked["input_digest"], "reason": "核对原稿"}
			_, decided := demoCall(t, h, "POST", url+"/decisions", "reviewer", "decide", decision,
				map[string]string{"If-Match": it.Get("ETag")}, 200)
			if action == "APPROVE" {
				return
			}
			newFlow, et := demoCall(t, h, "GET", base, "employee", "", nil, nil, 200)
			newDraft := data(newFlow)["review_draft"].(map[string]any)
			resubmit := O{"returned_approval_id": aid, "material_refs": newDraft["material_refs"],
				"submission_digest": newDraft["submission_digest"], "reason": "修订"}
			demoCall(t, h, "POST", base+"/resubmissions", "employee", "resubmit", resubmit,
				map[string]string{"If-Match": et.Get("ETag")}, 200)
			history, _ := demoCall(t, h, "GET", "/approvals?object_id="+fid, "employee", "", nil, nil, 200)
			old, _ := demoCall(t, h, "GET", url+"/inputs", "employee", "", nil, nil, 200)
			if len(data(history)["items"].([]any)) != 2 || data(old)["review_text"] != draft["review_text"] ||
				data(old)["review_text"] == newDraft["review_text"] {
				t.Fatal("重提后原稿被覆盖或历史缺失")
			}
			demoCall(t, h, "POST", url+"/decisions", "reviewer", "old", decision,
				map[string]string{"If-Match": decided.Get("ETag")}, 409)
		})
	}
}

func TestTargetMockWorkflowQuotaAndAccess(t *testing.T) {
	h := demoHandler(t, false)
	flow, _ := demoCall(t, h, "POST", "/workflow-instances", "employee", "flow", O{"input": O{"template_id": "demo-template", "template_version_id": "demo-template-v1", "template_digest": testRef("demo-template", "demo-template-v1")["digest"], "project_ref": "demo-project", "material_refs": []any{testRef("demo-material", "demo-material-v1")}, "inputs": []any{}}}, nil, 201)
	fid := id(data(flow))
	base := "/workflow-instances/" + fid
	f, tag := demoCall(t, h, "GET", base, "employee", "", nil, nil, 200)
	draft := data(f)["review_draft"].(map[string]any)
	confirm, _ := demoCall(t, h, "POST", base+"/material-confirmations", "employee", "confirm", O{"resource_id": draft["resource_id"], "material_refs": draft["material_refs"], "submission_digest": draft["submission_digest"], "reason": "材料确认"}, map[string]string{"If-Match": tag.Get("ETag")}, 200)
	approve := func(aid, key string) {
		t.Helper()
		a, tag := demoCall(t, h, "GET", "/approvals/"+aid, "reviewer", "", nil, nil, 200)
		p := data(a)
		demoCall(t, h, "POST", "/approvals/"+aid+"/decisions", "reviewer", key, O{"action": "APPROVE", "object_version": p["object_version"], "input_digest": p["input_digest"], "reason": "批准"}, map[string]string{"If-Match": tag.Get("ETag")}, 200)
	}
	approve(data(confirm)["current_approval"].(map[string]any)["approval_id"].(string), "flow-approve")
	f, _ = demoCall(t, h, "GET", base, "employee", "", nil, nil, 200)
	if data(f)["dispatch_status"] != "RECONCILING" {
		t.Fatal(f)
	}
	quota, _ := demoCall(t, h, "POST", "/quota-change-requests", "owner", "quota", O{"scope": O{"environment_ref": "test"}, "subject_ref": "demo-owner", "unit": "token", "period_start": "2026-12-01T00:00:00Z", "period_end": "2027-01-01T00:00:00Z", "absolute_limit": "100.25", "reason": "测试额度"}, nil, 201)
	p := data(quota)
	aid := id(p)
	approve(aid, "quota-approve")
	balance, _ := demoCall(t, h, "POST", "/quota-change-requests/"+aid+"/fulfillments", "owner", "quota-fulfill", O{"input_digest": p["input_digest"]}, nil, 200)
	if data(balance)["remaining"] != "100.25" {
		t.Fatal(balance)
	}
	demoCall(t, h, "GET", "/quota-accounts/"+data(balance)["account_id"].(string)+"/balance", "owner", "", nil, nil, 200)
	grant, _ := demoCall(t, h, "POST", "/access-requests", "employee", "grant", O{"subject_ref": "demo-employee", "resource_id": "demo-resource", "scope": O{"resource_id": "demo-resource", "environment_ref": "test"}, "action": "resource.read", "expires_at": "2099-01-01T00:00:00Z", "reason": "测试授权"}, nil, 201)
	p = data(grant)
	aid = id(p)
	_, baseTag := demoCall(t, h, "GET", "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	inputs, inputTag := demoCall(t, h, "GET", "/approvals/"+aid+"/inputs", "reviewer", "", nil, nil, 200)
	locked := data(inputs)
	if inputTag.Get("ETag") != baseTag.Get("ETag") || locked["kind"] != "RESOURCE_ACCESS" || locked["approval_id"] != aid || locked["object_version"] != p["object_version"] || locked["input_digest"] != p["input_digest"] || locked["grant_action"] != "resource.read" || locked["reason"] != "测试授权" || locked["subject_ref"] != "demo-employee" {
		t.Fatal(inputs, inputTag)
	}
	demoCall(t, h, "GET", "/approvals/"+aid+"/inputs", "employee2", "", nil, nil, 404)
	demoCall(t, h, "GET", "/approvals/"+aid+"/inputs", "publisher", "", nil, nil, 404)
	approve(aid, "grant-approve")
	g, _ := demoCall(t, h, "POST", "/access-requests/"+aid+"/fulfillments", "employee", "grant-fulfill", O{"input_digest": p["input_digest"]}, nil, 200)
	demoCall(t, h, "POST", "/grants/"+id(data(g))+"/revocations", "owner", "grant-revoke", O{"reason": "撤权"}, nil, 200)
}

// 覆盖组织授权请求直至审批落地，确保授权对象不是提交者，也不能在审批后改写。
func TestTargetMockOrganizationGrant(t *testing.T) {
	for _, tc := range []struct {
		name, actor, kind, ref string
		status                 int
	}{
		{"管理者申请本组织", "owner", "ORGANIZATION", "engineering", 201},
		{"普通成员不能代表组织", "employee", "ORGANIZATION", "engineering", 403},
		{"未知组织不退回个人", "owner", "ORGANIZATION", "demo-owner", 403},
		{"兼容无类型的个人自助请求", "employee", "", "demo-employee", 201},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := demoHandler(t, false)
			body := O{
				"subject_ref": tc.ref, "resource_id": "demo-resource", "action": "resource.read",
				"scope":      O{"resource_id": "demo-resource", "environment_ref": "test"},
				"expires_at": "2099-01-01T00:00:00Z", "reason": "测试授权主体",
			}
			if tc.kind != "" {
				body["subject_kind"] = tc.kind
			}
			ap, _ := demoCall(t, h, "POST", "/access-requests", tc.actor, "request", body, nil, tc.status)
			if tc.status != 201 {
				return
			}
			p := data(ap)
			aid := id(p)
			base := "/approvals/" + aid
			inputs, tag := demoCall(t, h, "GET", base+"/inputs", "reviewer", "", nil, nil, 200)
			kind := tc.kind
			if kind == "" {
				kind = "EMPLOYEE"
			}
			if data(inputs)["subject_kind"] != kind || data(inputs)["subject_ref"] != tc.ref {
				t.Fatal("审批输入未锁定主体", inputs)
			}
			decision := O{"action": "APPROVE", "object_version": p["object_version"],
				"input_digest": p["input_digest"], "reason": "批准"}
			demoCall(t, h, "POST", base+"/decisions", "reviewer", "approve", decision,
				map[string]string{"If-Match": tag.Get("ETag")}, 200)
			grant, _ := demoCall(t, h, "POST", "/access-requests/"+aid+"/fulfillments", tc.actor, "fulfill",
				O{"input_digest": p["input_digest"]}, nil, 200)
			if data(grant)["subject_kind"] != kind || data(grant)["subject_ref"] != tc.ref {
				t.Fatal("正式授权的主体与审批不一致", grant)
			}
			grantee := "employee"
			listed, _ := demoCall(t, h, "GET", "/grants?subject_kind="+kind, grantee, "", nil, nil, 200)
			if items, ok := data(listed)["items"].([]any); !ok || len(items) != 1 {
				t.Fatal("授权清单未返回唯一授权", listed)
			}
		})
	}
}

func TestTargetMockRoleAndKnowledge(t *testing.T) {
	h := demoHandler(t, false)
	created, head := demoCall(t, h, "POST", "/roles", "owner", "role", O{"name": "测试角色", "actions": []any{"task.read"}}, nil, 201)
	rid := id(data(created))
	demoCall(t, h, "GET", "/roles/"+rid, "owner", "", nil, nil, 200)
	demoCall(t, h, "PATCH", "/roles/"+rid, "owner", "role-edit", O{"name": "新角色"}, map[string]string{"If-Match": head.Get("ETag")}, 200)
	demoCall(t, h, "POST", "/roles", "employee", "denied", O{"name": "不允许", "actions": []any{"task.read"}}, nil, 403)
	demoCall(t, h, "POST", "/knowledge/retrievals", "employee", "", O{"resource_ids": []any{"demo-knowledge"}, "query": "本机"}, nil, 200)
	demoCall(t, h, "POST", "/knowledge/retrievals", "employee", "", O{"resource_ids": []any{"missing"}, "query": "本机"}, nil, 404)
	demoCall(t, h, "GET", "/knowledge/citations/demo-citation", "employee", "", nil, nil, 200)
}
func TestTargetMockPublicationUnknownReceipt(t *testing.T) {
	h := demoHandler(t, true)
	binding, _ := demoCall(t, h, "POST", "/delivery-bindings", "owner", "binding", O{"resource_id": "demo-resource", "environment_ref": "test", "lane_key": "default"}, nil, 201)
	bid := id(data(binding))
	base := "/delivery-bindings/" + bid
	version, _ := demoCall(t, h, "POST", base+"/versions", "owner", "binding-version", O{"config": O{"targets": []any{O{"target_ref": "demo-target", "connection_id": "demo-connection", "required": true}}}}, nil, 201)
	vid := id(data(version))
	plan, _ := demoCall(t, h, "POST", base+"/plans/preview", "owner", "", O{"input": O{"action": "DISABLE", "resource_version_id": "demo-resource-v1", "binding_version_id": vid, "evidence_refs": []any{}, "reason": "模拟停用"}}, nil, 200)
	p := data(plan)
	planSubmission := O{"submission": O{"input": p["input"], "input_digest": p["input_digest"], "expected_generation": p["expected_generation"], "preview_digest": p["preview_digest"]}}
	bad, _ := target.Normalize(planSubmission)
	bad["submission"].(O)["preview_digest"] = "sha256:" + strings.Repeat("f", 64)
	demoCall(t, h, "POST", base+"/submissions", "owner", "missing-preview", bad, nil, 409)
	approval, _ := demoCall(t, h, "POST", base+"/submissions", "owner", "plan-submit", planSubmission, nil, 201)
	ap := data(approval)
	aid := id(ap)
	_, etag := demoCall(t, h, "GET", "/approvals/"+aid, "reviewer", "", nil, nil, 200)
	for _, who := range []string{"reviewer", "publisher"} {
		inputs, tag := demoCall(t, h, "GET", "/approvals/"+aid+"/inputs", who, "", nil, nil, 200)
		locked := data(inputs)
		lockedPlan := locked["plan"].(O)
		if tag.Get("ETag") != etag.Get("ETag") || locked["approval_id"] != aid || locked["object_version"] != ap["object_version"] || locked["input_digest"] != ap["input_digest"] || locked["kind"] != "PUBLICATION" || lockedPlan["expires_at"] != p["expires_at"] || lockedPlan["preview_digest"] != p["preview_digest"] || lockedPlan["resource_digest"] != p["resource_digest"] || lockedPlan["binding_digest"] != p["binding_digest"] {
			t.Fatal(inputs, tag)
		}
	}
	demoCall(t, h, "GET", "/approvals/"+aid+"/inputs", "employee", "", nil, nil, 404)
	demoCall(t, h, "POST", "/approvals/"+aid+"/decisions", "reviewer", "plan-approve", O{"action": "APPROVE", "object_version": ap["object_version"], "input_digest": ap["input_digest"], "reason": "批准"}, map[string]string{"If-Match": etag.Get("ETag")}, 200)
	body := O{"publication": O{"approval_id": aid, "action": "DISABLE", "resource_version_id": "demo-resource-v1", "binding_version_id": vid, "input_digest": p["input_digest"], "expected_generation": p["expected_generation"]}}
	_, head := demoCall(t, h, "POST", base+"/operations", "publisher", "publish", body, nil, 503)
	op := head.Get("X-Operation-ID")
	if op == "" {
		t.Fatal("missing original operation")
	}
	_, head = demoCall(t, h, "POST", base+"/operations", "publisher", "publish", body, nil, 503)
	if head.Get("X-Operation-ID") != op {
		t.Fatal("changed original operation")
	}
	demoCall(t, h, "POST", base+"/operations", "publisher", "new-key", body, nil, 409)
	out, _ := demoCall(t, h, "GET", "/operations/"+op, "publisher", "", nil, nil, 200)
	receipt := data(out)
	if receipt["status"] != "RECONCILING" || receipt["action"] != "DISABLE" || receipt["resource_id"] != "demo-resource" || receipt["resource_version_id"] != "demo-resource-v1" || receipt["resource_digest"] != p["resource_digest"] || receipt["binding_version_id"] != vid || receipt["binding_digest"] != p["binding_digest"] {
		t.Fatal(out)
	}
	targetReceipt := receipt["receipts"].([]any)[0].(O)
	if targetReceipt["apply_evidence_ref"] != nil || targetReceipt["readback_evidence_ref"] != nil {
		t.Fatal("fixture fabricated target evidence", targetReceipt)
	}
	demoCall(t, h, "POST", "/operations/"+op+"/reconciliations", "publisher", "reconcile", O{"reason": "核对", "evidence_refs": []any{}}, nil, 200)
	// A changed generation invalidates a fresh submission, not the original
	// accepted command replay (after current authorization).
	_, bindingTag := demoCall(t, h, "GET", base, "publisher", "", nil, nil, 200)
	demoCall(t, h, "POST", base+"/blocks", "publisher", "block", O{"reason": "推进代次"}, map[string]string{"If-Match": bindingTag.Get("ETag")}, 200)
	replayed, _ := demoCall(t, h, "POST", base+"/submissions", "owner", "plan-submit", planSubmission, nil, 201)
	if id(data(replayed)) != aid {
		t.Fatal("accepted submission not recovered", replayed)
	}
	demoCall(t, h, "POST", base+"/submissions", "owner", "fresh-drift", planSubmission, nil, 409)
}
