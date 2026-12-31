package httpclient

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type taskCredentials func(context.Context, r.Actor, string) (string, string, error)

func (f taskCredentials) Credentials(ctx context.Context, a r.Actor, aud string) (string, string, error) {
	return f(ctx, a, aud)
}

var taskActor = r.Actor{ID: "employee-1", Scope: r.Scope{Tenant: "tenant-1", Environment: "test"}}

func TestManagedTaskPilotMutualTLS(t *testing.T) {
	cert, leaf := taskPilotClientCertificate(t, 1)
	other, _ := taskPilotClientCertificate(t, 2)
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	var calls atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		if req.TLS == nil || len(req.TLS.VerifiedChains) == 0 || req.TLS.Version != tls.VersionTLS13 {
			t.Error("request did not use verified mutual TLS")
		}
		if req.Header.Get("Authorization") != "Bearer service" || req.Header.Get("X-Task-Delegation") != "actor" {
			t.Error("service transport must not replace the actor-bound credentials")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"items":[],"next_cursor":null}}`))
	}))
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, MinVersion: tls.VersionTLS13}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	otherCA := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw})
	credentials := taskCredentials(func(context.Context, r.Actor, string) (string, string, error) {
		return "service", "actor", nil
	})
	for _, tc := range []struct {
		name       string
		ca         []byte
		cert       tls.Certificate
		invalid    bool
		wantPassed bool
	}{
		{"trusted service identity", ca, cert, false, true},
		{"missing client certificate", ca, tls.Certificate{}, true, false},
		{"untrusted client certificate", ca, other, false, false},
		{"untrusted server certificate", otherCA, cert, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls.Load()
			ports, err := NewManagedTaskPilotPorts(srv.URL, tc.ca, tc.cert, credentials)
			if tc.invalid {
				if err == nil || calls.Load() != before {
					t.Fatal("missing certificate must be rejected before any request")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			q := target.Request{Path: map[string]string{"task_id": "task-1"}}
			_, err = ports.ListTaskEvents.ListTaskEvents(context.Background(), taskActor, q)
			if tc.wantPassed {
				if err != nil || calls.Load() != before+1 {
					t.Fatalf("verified transport did not reach Governance exactly once: %v", err)
				}
			} else if err == nil || calls.Load() != before {
				t.Fatal("an untrusted connection reached the Governance handler")
			}
		})
	}
}

func TestManagedTaskPilotResponseDeadline(t *testing.T) {
	const success = `{"code":0,"message":"success","data":{"items":[],"next_cursor":null}}`
	for _, tc := range []struct {
		name string
		body string
		wait bool
		want error
	}{
		{"headers timeout", "", true, r.ErrUpstreamTimeout},
		{"body timeout", `{"code":0,`, true, r.ErrUpstreamTimeout},
		{"incomplete body without timeout", `{"code":0,`, false, r.ErrUpstreamInvalidResponse},
		{"complete body", success, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTaskResponseDeadline(t, tc.body, tc.wait, tc.want)
		})
	}
}

// 通过实际回环双向 TLS 区分响应头等待、已收到部分正文后的截止和正常的协议错误。
func checkTaskResponseDeadline(t *testing.T, body string, wait bool, want error) {
	t.Helper()
	cert, leaf := taskPilotClientCertificate(t, 1)
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	served := make(chan struct{}, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/internal/v1/tasks" {
			t.Errorf("unexpected task probe: %s %s", req.Method, req.URL.Path)
		}
		if body != "" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
			w.(http.Flusher).Flush()
		}
		served <- struct{}{}
		if wait {
			<-req.Context().Done()
		}
	}))
	srv.TLS = &tls.Config{
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, MinVersion: tls.VersionTLS13,
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	credentials := taskCredentials(func(context.Context, r.Actor, string) (string, string, error) {
		return "service", "actor", nil
	})
	ports, err := NewManagedTaskPilotPorts(srv.URL, ca, cert, credentials)
	if err != nil {
		t.Fatal(err)
	}
	budget := 3 * time.Second
	if wait {
		budget = 500 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	q := target.Request{RequestID: "req-deadline-fixture"}
	out, err := ports.ListTasks.ListTasks(ctx, taskActor, q)
	select {
	case <-served:
	default:
		t.Fatal("Governance probe was not served")
	}
	if !errors.Is(err, want) || (want != nil && out.Data != nil) {
		t.Fatalf("task list response: got %v, want %v", err, want)
	}
}

func taskPilotClientCertificate(t *testing.T, serial int64) (tls.Certificate, *x509.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Minute),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, leaf
}

func TestTaskEventSequencePreservesDecimalWireForm(t *testing.T) {
	for _, tc := range []struct {
		sequence float64
		wire     string
	}{{0, "0"}, {1234567, "1234567"}, {9007199254740991, "9007199254740991"}} {
		t.Run(tc.wire, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if got := req.URL.Query().Get("after_sequence"); got != tc.wire {
					t.Errorf("after_sequence = %q, want %q", got, tc.wire)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"items":[],"next_cursor":null}}`))
			}))
			defer srv.Close()
			credentials := taskCredentials(func(context.Context, r.Actor, string) (string, string, error) {
				return "test-service", "test-delegation", nil
			})
			ports, err := newTaskPorts(srv.URL, credentials, srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			q := target.Request{
				Path:  map[string]string{"task_id": "task-1"},
				Query: map[string]any{"after_sequence": tc.sequence},
			}
			if _, err = ports.ListTaskEvents.ListTaskEvents(context.Background(), taskActor, q); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTaskPortsUseReviewedPrivateRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../../application/target/examples_gen.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples []struct {
		Name     string
		Body     target.Object
		Response struct{ Data target.Object }
	}
	if err := json.Unmarshal(raw, &examples); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		name   string
		status int
		key    string
	}{
		"GET /internal/v1/tasks?kind=OPEN_TASK&limit=1":                 {"listTasks", 200, ""},
		"POST /internal/v1/task-drafts/preview":                         {"previewTask", 200, ""},
		"POST /internal/v1/tasks":                                       {"startTask", 202, "original-command-key"},
		"GET /internal/v1/tasks/task:1":                                 {"getTask", 200, ""},
		"GET /internal/v1/task-operations/operation:1":                  {"getTaskOperation", 200, ""},
		"GET /internal/v1/tasks/task:1/events?after_sequence=1&limit=2": {"listTaskEvents", 200, ""},
		"POST /internal/v1/tasks/task:1/cancellations":                  {"cancelTask", 200, "original-command-key"},
		"POST /internal/v1/tasks/task:1/claims":                         {"claimTask", 201, "original-command-key"},
		"GET /internal/v1/tasks/task:1/claims/claim:1":                  {"getClaim", 200, ""},
		"POST /internal/v1/tasks/task:1/claims/claim:1/renewals":        {"renewClaim", 200, "original-command-key"},
		"POST /internal/v1/tasks/task:1/claims/claim:1/events":          {"recordClaimEvent", 200, "original-command-key"},
		"POST /internal/v1/tasks/task:1/claims/claim:1/results":         {"completeClaim", 200, "original-command-key"},
	}
	bodies, data := map[string]target.Object{}, map[string]target.Object{}
	for _, ex := range examples {
		bodies[ex.Name], data[ex.Name] = ex.Body, ex.Response.Data
	}
	data["getTask"]["id"] = "task:1"
	data["getTaskOperation"]["id"] = "operation:1"
	data["startTask"]["task_id"], data["startTask"]["operation_id"] = "task:1", "operation:1"
	for _, name := range []string{"cancelTask", "recordClaimEvent", "completeClaim"} {
		data[name]["id"] = "task:1"
	}
	for _, name := range []string{"claimTask", "getClaim", "renewClaim"} {
		data[name]["task_id"], data[name]["claim_id"] = "task:1", "claim:1"
	}
	event := data["listTaskEvents"]["items"].([]any)[0].(map[string]any)
	event["task_id"], event["sequence"] = "task:1", float64(2)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		c, ok := cases[q.Method+" "+q.URL.RequestURI()]
		if !ok {
			t.Errorf("unexpected private route: %s %s", q.Method, q.URL)
			w.WriteHeader(404)
			return
		}
		if q.Header.Get("Authorization") != "Bearer service-token" || q.Header.Get("X-Task-Delegation") != "employee-delegation" || q.Header.Get("X-Request-ID") != "req-1" || q.Header.Get("Idempotency-Key") != c.key {
			t.Error("incorrect downstream credentials or request metadata")
		}
		if q.Method == "POST" {
			body, err := target.DecodeObject(q.Body)
			if err != nil || !reflect.DeepEqual(body, bodies[c.name]) {
				t.Errorf("private request body changed: %v", err)
			}
		}
		if c.status == 202 {
			w.Header().Set("Location", privateTaskOperations+"operation:1")
		} else if c.status == 201 {
			w.Header().Set("Location", "/internal/v1/tasks/task:1/claims/claim:1")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(c.status)
		_ = json.NewEncoder(w).Encode(target.Object{"code": 0, "message": "success", "data": data[c.name]})
	}))
	defer srv.Close()
	calls := 0
	ports, err := newTaskPorts(srv.URL, taskCredentials(func(_ context.Context, a r.Actor, aud string) (string, string, error) {
		calls++
		if a != taskActor || aud != taskAudience {
			t.Errorf("principal or audience changed: %v %q", a, aud)
		}
		return "service-token", "employee-delegation", nil
	}), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		q := target.Request{RequestID: "req-1", IdempotencyKey: c.key, Body: bodies[c.name], Path: map[string]string{"task_id": "task:1", "operation_id": "operation:1", "claim_id": "claim:1"}}
		switch c.name {
		case "listTaskEvents":
			q.Query = map[string]any{"after_sequence": 1, "limit": 2}
		case "listTasks":
			q.Query = map[string]any{"kind": "OPEN_TASK", "limit": 1}
		}
		if out, err := ports.Endpoint(c.name)(context.Background(), taskActor, q); err != nil || !reflect.DeepEqual(out.Data, data[c.name]) {
			t.Fatalf("%s: %v, %v", c.name, out, err)
		}
	}
	if calls != len(cases) || ports.Endpoint("listTaskMaterials") != nil {
		t.Fatal("unexpected credential reuse or extra port")
	}
}

func TestLifecycleReceiptFences(t *testing.T) {
	q := target.Request{Path: map[string]string{"task_id": "task-1", "claim_id": "claim-1"}, Body: target.Object{"epoch": float64(2), "attempt_id": "attempt-1"}}
	claim := target.Object{"task_id": "task-1", "claim_id": "claim-1", "attempt_id": "attempt-1", "epoch": float64(2)}
	h := http.Header{"Location": []string{"/internal/v1/tasks/task-1/claims/claim-1"}}
	if !validTaskReceipt("claimTask", q, claim, h) || !validTaskReceipt("renewClaim", q, claim, nil) || !validTaskReceipt("getClaim", q, claim, nil) {
		t.Fatal("valid claim receipt rejected")
	}
	h.Set("Location", "/internal/v1/tasks/task-2/claims/claim-1")
	if validTaskReceipt("claimTask", q, claim, h) {
		t.Fatal("wrong task Location accepted")
	}
	claim["epoch"] = float64(1)
	if validTaskReceipt("renewClaim", q, claim, nil) {
		t.Fatal("wrong renewal epoch accepted")
	}
	claim["claim_id"] = "other"
	if validTaskReceipt("getClaim", q, claim, nil) {
		t.Fatal("wrong claim accepted")
	}
	if validTaskReceipt("listTaskEvents", q, target.Object{"items": []any{target.Object{"task_id": "other"}}}, nil) {
		t.Fatal("cross-task event accepted")
	}
	for _, name := range []string{"cancelTask", "recordClaimEvent", "completeClaim"} {
		if validTaskReceipt(name, q, target.Object{"id": "other"}, nil) {
			t.Fatal("cross-task snapshot accepted", name)
		}
	}
}

func TestTaskPortsFailClosed(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		calls.Add(1)
		if q.URL.Path == privateTaskOperations+"redirect" {
			http.Redirect(w, q, "/unexpected", http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.URL.Path {
		case privateTaskOperations + "mismatch":
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"id":"other","task_id":"task-1","status":"QUEUED","failure_code":null,"updated_at":"2099-01-01T00:00:00Z"}}`))
		case privateTaskOperations + "duplicate":
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"code":403001,"code":403001,"message":"forbidden","data":null}`))
		case "/internal/v1/tasks":
			w.Header().Set("Location", privateTaskOperations+"other")
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"operation_id":"op-1","task_id":"task-1","status":"QUEUED"}}`))
		default:
			t.Error("unexpected request", q.URL.Path)
		}
	}))
	defer srv.Close()
	source := taskCredentials(func(_ context.Context, a r.Actor, _ string) (string, string, error) {
		if a.ID != taskActor.ID {
			return "", "", errors.New("revoked")
		}
		return "service-token", "employee-delegation", nil
	})
	if _, err := NewTaskPorts(srv.URL, nil); err == nil {
		t.Fatal("accepted missing credential source")
	}
	ports, err := newTaskPorts(srv.URL, source, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	get := func(a r.Actor, id string) error {
		_, err := ports.GetTaskOperation.GetTaskOperation(context.Background(), a, target.Request{Path: map[string]string{"operation_id": id}})
		return err
	}
	for _, id := range []string{"", "..", "a/b", "a%2Fb"} {
		if err := get(taskActor, id); !errors.Is(err, r.ErrInvalid) {
			t.Fatalf("invalid path %q: %v", id, err)
		}
	}
	revoked := taskActor
	revoked.ID = "revoked"
	if err := get(revoked, "redirect"); !errors.Is(err, r.ErrAuthorizationUnavailable) || calls.Load() != 0 {
		t.Fatal("request sent without actor authorization", err)
	}
	for _, id := range []string{"redirect", "mismatch", "duplicate"} {
		if err := get(taskActor, id); !errors.Is(err, r.ErrUpstreamInvalidResponse) {
			t.Fatalf("invalid receipt %q: %v", id, err)
		}
	}
	if _, err := ports.StartTask.StartTask(context.Background(), taskActor, target.Request{Body: target.Object{}, IdempotencyKey: "original-command-key"}); !errors.Is(err, r.ErrUpstreamInvalidResponse) {
		t.Fatal("accepted wrong Location", err)
	}
	if calls.Load() != 4 {
		t.Fatal("redirect or retry sent another request", calls.Load())
	}
}
