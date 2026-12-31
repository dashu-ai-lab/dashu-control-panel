package httpclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

type fixedToken string

func (t fixedToken) Token(context.Context, string) (string, error) { return string(t), nil }
func contractForTest(t *testing.T) *target.Contract {
	t.Helper()
	c, err := target.Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClientCallsReviewedRouteAndValidatesResponse(t *testing.T) {
	c := contractForTest(t)
	scope := r.Scope{Tenant: "tenant", Environment: "test", Team: "team"}
	actor := r.Actor{Scope: scope, ID: "employee-1", Role: "employee"}
	var got *http.Request
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		got = q
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"rev-1"`)
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"employee_id":"employee-1","tenant_id":"tenant","environment_ref":"test","display_name":"employee-1","expires_at":"2099-01-01T00:00:00Z","policy_revision":"policy-1","capabilities":["task.read"]}}`))
	}))
	defer s.Close()
	client, err := New(Config{Contract: c, Routes: map[string]string{"getMe": s.URL + "/internal/v1/identity/me"}, Audience: "identity", TokenSource: fixedToken("token-value"), Client: s.Client()})
	if err != nil {
		t.Fatal(err)
	}
	out, err := client.GetMe(context.Background(), actor, target.Request{RequestID: "req-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Data["employee_id"] != "employee-1" || out.ETag != `"rev-1"` {
		t.Fatal(out)
	}
	if got == nil || got.Method != "GET" || got.Header.Get("Authorization") != "Bearer token-value" || got.Header.Get("X-Control-Plane-Audience") != "identity" || got.Header.Get("X-Request-ID") != "req-1" {
		t.Fatalf("bad downstream request: %#v", got)
	}
}

func TestClientMapsDomainFailureAndRejectsMalformedEnvelope(t *testing.T) {
	c := contractForTest(t)
	scope := r.Scope{Tenant: "tenant", Environment: "test", Team: "team"}
	actor := r.Actor{Scope: scope, ID: "employee-1"}
	cases := map[string]struct {
		body         string
		status, want int
	}{
		"failure":   {`{"code":403001,"message":"forbidden","data":null}`, 403, 403001},
		"malformed": {`{"code":0,"message":"success","data":{"wrong":true}}`, 200, 502001},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer s.Close()
			client, err := New(Config{Contract: c, Routes: map[string]string{"getMe": s.URL + "/me"}, Audience: "identity", TokenSource: fixedToken("token"), Client: s.Client()})
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.GetMe(context.Background(), actor, target.Request{})
			if err == nil {
				t.Fatal("expected error")
			}
			if tc.want == 502001 {
				if !errors.Is(err, r.ErrUpstreamInvalidResponse) {
					t.Fatalf("%T %v", err, err)
				}
			} else if f, ok := err.(target.Fault); !ok || f.Code != tc.want {
				t.Fatalf("%T %v", err, err)
			}
		})
	}
}

func TestClientRequiresHTTPSAndAllowsOnlyExplicitLoopbackHTTP(t *testing.T) {
	c := contractForTest(t)
	for _, raw := range []string{"http://example.invalid/me", "file:///tmp/me", "https://example.invalid/me"} {
		_, err := New(Config{Contract: c, Routes: map[string]string{"getMe": raw}, Audience: "identity", TokenSource: fixedToken("token")})
		if raw == "https://example.invalid/me" {
			if err != nil {
				t.Fatal(raw, err)
			}
		} else if err == nil {
			t.Fatal("accepted", raw)
		}
	}
	if _, err := New(Config{Contract: c, Routes: map[string]string{"getMe": "http://127.0.0.1:18080/me"}, Audience: "identity", TokenSource: fixedToken("token")}); err != nil {
		t.Fatal(err)
	}
}

type resourceCredentials func(context.Context, r.Actor, string) (string, string, error)

func (f resourceCredentials) Credentials(ctx context.Context, actor r.Actor, audience string) (string, string, error) {
	return f(ctx, actor, audience)
}

func TestResourceReadPorts(t *testing.T) {
	const row = `{"id":"r1","kind":"MCP","key":null,"name":"name","description":"reviewed summary","owner_ref":null,"group_ref":null,"project_ref":null,"origin_ref":null,"risk_level":null,"status":"REGISTERED","allowed_actions":["resource.access.request"],"active_version_id":null,"access_state":"REQUESTABLE","compatibility":"UNKNOWN","runtime_refs":[]}`
	actor := r.Actor{ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	source := resourceCredentials(func(_ context.Context, got r.Actor, audience string) (string, string, error) {
		if got != actor || audience != resourceReadAudience {
			t.Errorf("wrong credential binding: %v %q", got, audience)
			return "", "", r.ErrForbidden
		}
		return "resource-bearer", "employee-delegation", nil
	})
	list := func(items, next string) string { return `{"items":[` + items + `],"next_cursor":` + next + `}` }
	for _, tc := range []struct {
		name, payload, revision string
		detail, invalid         bool
		status, fault           int
	}{
		{name: "list", payload: list(row, `"next"`)},
		{name: "empty authorized list", payload: list("", "null")},
		{name: "detail", detail: true, payload: row},
		{name: "detail with authorized revision", detail: true, payload: strings.Replace(row, "resource.access.request", "resource.edit", 1), revision: "rev-1"},
		{name: "wrong detail id", detail: true, payload: strings.Replace(row, `"r1"`, `"r2"`, 1), invalid: true},
		{name: "revision on discovery projection", detail: true, payload: row, revision: "rev-1", invalid: true},
		{name: "legacy raw shape", detail: true, payload: `{"resource_id":"r1","spec":{"source_ref":"not-for-panel"}}`, invalid: true},
		{name: "non-advancing cursor", payload: list(row, `"prev+page"`), invalid: true},
		{name: "duplicate row", payload: list(row+","+row, "null"), invalid: true},
		{name: "filter mismatch", payload: list(strings.Replace(row, "REQUESTABLE", "BLOCKED", 1), "null"), invalid: true},
		{name: "hidden detail", detail: true, status: 404, fault: 404001},
		{name: "policy unavailable", status: 503, fault: 503002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				path := "/reviewed/resources"
				wantQuery := "access_state=REQUESTABLE&available=false&compatibility=UNKNOWN&cursor=prev%2Bpage&lane_key=lane-1&limit=2"
				if tc.detail {
					path += "/r1"
					wantQuery = "environment_ref=test&lane_key=lane-1"
				}
				if req.URL.Path != path || req.URL.RawQuery != wantQuery || req.Method != http.MethodGet ||
					req.Header.Get("Authorization") != "Bearer resource-bearer" || req.Header.Get("X-Task-Delegation") != "employee-delegation" {
					t.Errorf("unexpected downstream request: %s %s", req.Method, req.URL)
				}
				w.Header().Set("Content-Type", "application/json")
				if tc.revision != "" {
					w.Header().Set("X-Governance-Revision", tc.revision)
				}
				if tc.fault != 0 {
					w.WriteHeader(tc.status)
					_ = json.NewEncoder(w).Encode(target.Object{"code": tc.fault, "message": "authority rejected request", "data": nil})
					return
				}
				_, _ = w.Write([]byte(`{"code":0,"message":"success","data":` + tc.payload + `}`))
			}))
			defer s.Close()
			ports, err := newResourceReadPorts(s.URL+"/reviewed/resources", source, s.Client())
			if err != nil || ports.Endpoint("registerResource") != nil || ports.Endpoint("listTasks") != nil {
				t.Fatal("invalid read-only assembly", err)
			}
			name := "listResources"
			q := target.Request{Query: target.Object{"access_state": "REQUESTABLE", "available": false, "compatibility": "UNKNOWN", "cursor": "prev+page", "lane_key": "lane-1", "limit": 2.0, "unreviewed_ref": "not-forwarded"}}
			if tc.detail {
				name = "getResource"
				q = target.Request{Path: map[string]string{"resource_id": "r1"}, Query: target.Object{"environment_ref": "test", "lane_key": "lane-1", "owner_ref": "not-forwarded"}}
			}
			out, err := ports.Endpoint(name)(context.Background(), actor, q)
			switch {
			case tc.invalid:
				if !errors.Is(err, r.ErrUpstreamInvalidResponse) || out.Data != nil {
					t.Fatal(out, err)
				}
			case tc.fault != 0:
				var fault target.Fault
				if !errors.As(err, &fault) || fault.Code != tc.fault || out.Data != nil {
					t.Fatal(out, err)
				}
			default:
				if err != nil || out.Data == nil || out.GovernanceRevision != tc.revision {
					t.Fatal(out, err)
				}
			}
		})
	}
	for _, address := range []string{"", "http://127.0.0.1/resources", "https://example.invalid/resources?", "https://example.invalid/resources/", "https://example.invalid/{resource_id}"} {
		if _, err := NewResourceReadPorts(address, source); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
	if _, err := NewResourceReadPorts("https://example.invalid/resources", nil); err == nil {
		t.Fatal("accepted missing identity authority")
	}
}

type panelSessionFixture struct{ actor r.Actor }

func (f panelSessionFixture) Authenticate(q *http.Request) (r.Actor, error) {
	if q.Header.Get("Authorization") != "Bearer desktop-session" {
		return r.Actor{}, r.ErrMissingCredential
	}
	return f.actor, nil
}

func (f panelSessionFixture) Verify(q *http.Request) (r.VerifiedPrincipal, error) {
	a, err := f.Authenticate(q)
	return r.VerifiedPrincipal{EmployeeID: a.ID, TenantID: a.Scope.Tenant, EnvironmentRef: a.Scope.Environment}, err
}

func TestResourceReadAgainstGovernanceFixture(t *testing.T) {
	raw := os.Getenv("PANEL_WIRE_URL")
	if raw == "" {
		t.Skip("started by Governance's panel wire test")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !isLoopback(u.Hostname()) {
		t.Fatal("wire fixture must use loopback HTTPS")
	}
	der, err := base64.StdEncoding.DecodeString(os.Getenv("PANEL_WIRE_CERT"))
	if err != nil {
		t.Fatal(err)
	}
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	leaf, err := base64.StdEncoding.DecodeString(os.Getenv("PANEL_WIRE_CLIENT_CERT"))
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := base64.StdEncoding.DecodeString(os.Getenv("PANEL_WIRE_CLIENT_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	defer clear(keyDER)
	key, err := x509.ParsePKCS8PrivateKey(keyDER)
	if err != nil {
		t.Fatal(err)
	}
	cert := tls.Certificate{Certificate: [][]byte{leaf}, PrivateKey: key}
	actor := r.Actor{ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	exchanges := 0
	source := resourceCredentials(func(_ context.Context, got r.Actor, audience string) (string, string, error) {
		exchanges++
		if got != actor || audience != resourceReadAudience {
			return "", "", r.ErrForbidden
		}
		return "service", "employee-token", nil
	})
	if _, err := NewManagedResourceReadPorts(raw, ca, tls.Certificate{}, source); err == nil {
		t.Fatal("managed catalog requires a client certificate")
	}
	if _, err := NewManagedResourceReadPorts(raw+"/wrong-path", ca, cert, source); err == nil {
		t.Fatal("managed catalog must pin the panel path")
	}
	ports, err := NewManagedResourceReadPorts(raw, ca, cert, source)
	if err != nil {
		t.Fatal(err)
	}
	auth := panelSessionFixture{actor}
	env := httpapi.Environment{Ref: "test", Issuer: "https://identity.example", Audience: "control-plane-api", APIVersions: []string{"v2"}}
	admin := httpapi.AdminNavigation{Tenant: "tenant", Environment: "test", Employee: "employee", Revision: "rev1"}
	reads, err := httpapi.NewResourceReadPilot(auth, ports)
	if err != nil {
		t.Fatal(err)
	}
	base := httpapi.NewIdentityPilotWithAdminNavigation(auth, env, admin)
	h := httpapi.MountResourceReads(base, reads)
	call := func(method, path string, authenticated bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		q := httptest.NewRequest(method, path, nil)
		if authenticated {
			q.Header.Set("Authorization", "Bearer desktop-session")
		}
		q.Header.Set("X-Task-Delegation", "caller-supplied")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: status=%d headers=%v body=%s", method, path, w.Code, w.Header(), w.Body.String())
		}
		return w
	}
	body := func(w *httptest.ResponseRecorder, code float64) target.Object {
		t.Helper()
		root, err := target.DecodeObject(w.Body)
		if err != nil || root["code"] != code {
			t.Fatalf("expected code %v: %v %v", code, root, err)
		}
		data, _ := root["data"].(target.Object)
		return data
	}

	const path = "/api/v2/resources"
	if me := body(call("GET", "/api/v2/me", true, 200), 0); me["policy_revision"] != "rev1" {
		t.Fatal(me)
	}
	call("GET", "/api/v2/environment", false, 200)
	call("GET", path, false, 401)
	call("POST", path, true, 404)
	call("PATCH", path+"/r1", true, 404)
	call("GET", path+"/r1/versions", true, 404)
	call("GET", "/api/v2/tasks", true, 404)
	call("GET", path+"?limit=101", true, 400)
	if exchanges != 0 {
		t.Fatalf("non-catalog or rejected request exchanged a credential: %d", exchanges)
	}
	page := body(call("GET", path+"?available=false&lane_key=lane-1&compatibility=UNKNOWN&access_state=REQUESTABLE&cursor=p%2B1&limit=1", true, 200), 0)
	if page["next_cursor"] != "p+2" {
		t.Fatal(page)
	}
	w := call("GET", path+"/r1?environment_ref=test", true, 200)
	detail := body(w, 0)
	if detail["id"] != "r1" || detail["description"] != "reviewed summary" || detail["owner_ref"] != nil || w.Header().Get("X-Governance-Revision") != "" {
		t.Fatal(detail, w.Header())
	}
	if denied := body(call("GET", path+"?owner_ref=owner-1", true, 403), 403001); denied != nil || exchanges != 3 {
		t.Fatal(denied, exchanges)
	}
}

type draftCredentialFixture func(context.Context, r.Actor, string) (string, error)

func (f draftCredentialFixture) WorkflowDraftCredential(ctx context.Context, a r.Actor, op string) (string, error) {
	return f(ctx, a, op)
}

func TestWorkflowDraftWire(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const path = "/api/v2/workflow-definitions"
	const internal = "/internal/v1/workflow-definitions"
	const number = "9007199254740993"
	const payload = `{"dsl":{"workflow_id":"` + id + `","example":` + number + `},"layout":{}}`
	summary := target.Object{"workflow_id": id, "name": "Example", "owner_ref": "employee", "status": "ACTIVE", "updated_at": "2026-12-20T04:02:00Z"}
	actor := r.Actor{ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	var (
		mode          string
		calls, writes int
		revision      = "1"
		stored        = target.Object{"workflow_id": id}
	)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		if req.Header.Get("Authorization") != "Bearer definition-employee" || req.Header.Get("X-Task-Delegation") != "" ||
			req.Header.Get("X-Employee-ID") != "" || req.Header.Get("X-Control-Plane-Audience") != workflowDraftAudience {
			t.Error("forwarded caller auth or wrong Definition credential")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-ID", req.Header.Get("X-Request-ID"))
		reply := func(status, code int, data any) {
			msg := "success"
			if code != 0 {
				msg = "fixture denial"
			}
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(target.Object{"code": code, "message": msg, "data": data})
		}
		if req.URL.Path == internal && req.Method == http.MethodGet {
			if req.URL.Query().Get("limit") != "1" || req.URL.Query().Get("cursor") != "opaque+1" {
				t.Error(req.URL)
			}
			reply(200, 0, target.Object{"items": []any{summary}, "next_cursor": "opaque+2"})
			return
		}
		if req.URL.Path != internal+"/"+id+"/draft" {
			t.Error(req.URL)
			return
		}
		tag := `"rev-` + revision + `"`
		if mode == "invalid-delegation" {
			reply(401, 401001, nil)
			return
		}
		if req.Method == http.MethodGet {
			w.Header().Set("ETag", tag)
			if mode == "duplicate-tag" {
				w.Header().Add("ETag", tag)
			}
			draft := target.Object{"dsl": stored, "layout": target.Object{}, "revision": revision, "draft_digest": "sha256:" + strings.Repeat("1", 64)}
			for k, v := range summary {
				draft[k] = v
			}
			reply(200, 0, draft)
			return
		}
		writes++
		if mode == "read-only" {
			reply(403, 403001, nil)
			return
		}
		if mode == "unknown" {
			http.Error(w, "invalid receipt", 502)
			return
		}
		if req.Method != http.MethodPut || req.Header.Get("Idempotency-Key") != "test-command-000001" {
			t.Error("incorrect write handoff")
		}
		if req.Header.Get("If-Match") != tag {
			reply(412, 412001, nil)
			return
		}
		body, err := target.DecodeWorkflowObject(req.Body)
		if err != nil {
			t.Error(err)
			return
		}
		stored, _ = body["dsl"].(target.Object)
		if stored["example"] != json.Number(number) {
			t.Error("BFF rounded a DSL number")
		}
		revision = "2"
		w.Header().Set("ETag", `"rev-2"`)
		reply(200, 0, target.Object{"revision": revision, "draft_digest": "sha256:" + strings.Repeat("1", 64), "operation_id": id})
	}))
	defer upstream.Close()
	exchanges := 0
	source := draftCredentialFixture(func(_ context.Context, got r.Actor, op string) (string, error) {
		exchanges++
		if got != actor || !target.IsWorkflowDraftOperation(op) {
			t.Error("wrong delegation scope", got, op)
		}
		if mode == "unavailable" {
			return "", errors.New("issuer unavailable")
		}
		return "definition-employee", nil
	})
	if _, err := New(Config{Contract: contractForTest(t), Routes: map[string]string{"getWorkflowDraft": upstream.URL + internal}, Audience: workflowDraftAudience, TokenSource: fixedToken("service-only")}); err == nil {
		t.Fatal("generic service token must not wire Definition routes")
	}
	if _, err := NewManagedWorkflowDraftPorts(upstream.URL, nil, tls.Certificate{}, source); err == nil {
		t.Fatal("managed constructor accepted missing mTLS")
	}
	ports, err := newWorkflowDraftPorts(upstream.URL, upstream.Client(), source)
	if err != nil {
		t.Fatal(err)
	}
	pilot, err := httpapi.NewWorkflowDraftPilot(panelSessionFixture{actor}, ports)
	if err != nil {
		t.Fatal(err)
	}
	h := httpapi.MountWorkflowDrafts(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), pilot)
	call := func(method, route, tag, authorization string, want int) *httptest.ResponseRecorder {
		t.Helper()
		var body string
		if method == http.MethodPut {
			body = payload
		}
		q := httptest.NewRequest(method, route, strings.NewReader(body))
		q.Header.Set("Authorization", authorization)
		q.Header.Set("X-Task-Delegation", "caller-supplied")
		q.Header.Set("X-Employee-ID", "caller-supplied")
		if method == http.MethodPut {
			q.Header.Set("Content-Type", "application/json")
			q.Header.Set("Idempotency-Key", "test-command-000001")
			if tag != "" {
				q.Header.Set("If-Match", tag)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, route, w.Code, want, w.Body.String())
		}
		return w
	}
	const session = "Bearer desktop-session"
	draft := path + "/" + id + "/draft"
	call("GET", "/api/v2/me", "", session, 204)
	call("GET", path+"/"+id+"/versions", "", session, 204)
	call("POST", path, "", session, 405)
	call("GET", draft, "", "", 401)
	call("PUT", draft, "", session, 400)
	call("PUT", draft, `"a,b"`, session, 400)
	if calls != 0 || exchanges != 0 {
		t.Fatal("invalid requests reached Definition")
	}
	call("GET", path+"?cursor=opaque%2B1&limit=1", "", session, 200)
	first := call("GET", draft, "", session, 200).Header().Get("ETag")
	mode = "read-only"
	call("GET", draft, "", session, 200)
	call("PUT", draft, first, session, 403)
	mode = ""
	if tag := call("PUT", draft, first, session, 200).Header().Get("ETag"); tag != `"rev-2"` {
		t.Fatal(tag)
	}
	if w := call("GET", draft, "", session, 200); !strings.Contains(w.Body.String(), number) {
		t.Fatal("rounding on reopening", w.Body.String())
	}
	call("PUT", draft, first, session, 412)
	mode = "duplicate-tag"
	call("GET", draft, "", session, 502)
	mode = "invalid-delegation"
	call("GET", draft, "", session, 503)
	mode = "unavailable"
	before := calls
	call("GET", draft, "", session, 503)
	if calls != before {
		t.Fatal("issuer failure reached Definition")
	}
	mode = "unknown"
	before = writes
	call("PUT", draft, `"rev-2"`, session, 502)
	if writes != before+1 {
		t.Fatal("save sent more than once")
	}
}

func TestClientRequiresAllExplicitRoutesBeforeEnable(t *testing.T) {
	c := contractForTest(t)
	client, err := New(Config{Contract: c, Routes: map[string]string{"getMe": "http://127.0.0.1:18080/me"}, Audience: "identity", TokenSource: fixedToken("token")})
	if err != nil {
		t.Fatal(err)
	}
	if len(client.MissingRoutes()) != len(c.Operations)-1 {
		t.Fatal(len(client.MissingRoutes()))
	}
	if err := client.Complete(); err == nil || !strings.Contains(err.Error(), "routes missing") {
		t.Fatal(err)
	}
	b, _ := json.Marshal(client.MissingRoutes())
	if len(b) == 0 {
		t.Fatal("empty missing route report")
	}
}

// assertManagedFault 复验 500002 拒绝同时带登记码、安全描述与可诊断原因链。
func assertManagedFault(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("越权改写或跨环境重发未被拒绝")
	}
	code, message, ok := specconst.CodeOf(err)
	if !ok || code != specconst.CodeManagedConfigError || message == "" ||
		!strings.Contains(err.Error(), "500002") || errors.Unwrap(err) == nil {
		t.Fatal("异常缺少登记码、描述或原因链", err)
	}
}

// 稳定键、原始条件头与可信环境复验：只接受原样下传，改写与跨环境重发按 500002 拒绝。
func TestPassthroughRejectsKeyRewriteAndEnvironmentChange(t *testing.T) {
	client, err := New(Config{Contract: contractForTest(t), Audience: "identity",
		EnvironmentRef: "test", TokenSource: fixedToken("token"),
		Routes: map[string]string{"getMe": "https://test-identity.example.test/internal/v1/identity/me"}})
	if err != nil {
		t.Fatal(err)
	}
	base := client.routes["getMe"]
	actor := r.Actor{ID: "employee-1", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	original := target.Request{RequestID: "req-1", IdempotencyKey: "test-command-000001",
		IfMatch: `"rev-1"`, GovernanceRevision: "rev-1",
		Query: target.Object{"environment_ref": "test"}}
	for _, tc := range []struct {
		name   string
		mutate func(*http.Request, *target.Request, *r.Actor)
		fault  bool
	}{
		{"原键与条件头一致", nil, false},
		{"适配器改写键", func(req *http.Request, _ *target.Request, _ *r.Actor) {
			req.Header.Set("Idempotency-Key", "bff-generated-000002")
		}, true},
		{"适配器去除条件头", func(req *http.Request, _ *target.Request, _ *r.Actor) {
			req.Header.Del("If-Match")
		}, true},
		{"适配器改写治理修订", func(req *http.Request, _ *target.Request, _ *r.Actor) {
			req.Header.Set("If-Governance-Revision", "rev-2")
		}, true},
		{"适配器改写受众", func(req *http.Request, _ *target.Request, _ *r.Actor) {
			req.Header.Set("X-Control-Plane-Audience", "other")
		}, true},
		{"环境引用被改写", func(_ *http.Request, q *target.Request, _ *r.Actor) {
			q.Query["environment_ref"] = "production"
		}, true},
		{"可信环境被换", func(_ *http.Request, _ *target.Request, a *r.Actor) {
			a.Scope.Environment = "production"
		}, true},
		{"依赖基址被换", func(req *http.Request, _ *target.Request, _ *r.Actor) {
			req.URL.Host = "production-identity.example.test"
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := original
			q.Query = target.Object{"environment_ref": "test"}
			a := actor
			req, err := client.request(context.Background(), http.MethodGet, base.String(), q)
			if err != nil {
				t.Fatal(err)
			}
			if tc.mutate != nil {
				tc.mutate(req, &q, &a)
			}
			err = client.verifyPassthrough(req, q, a, base)
			if !tc.fault {
				if err != nil {
					t.Fatal("原样下传被误拒", err)
				}
				return
			}
			assertManagedFault(t, err)
		})
	}
}

// 同键重放保持原键与原始条件头；跨环境重发在发往上游前按 500002 阻断。
func TestReplayForwardsOriginalKeyAndConditionalHeaders(t *testing.T) {
	var seen []http.Header
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		seen = append(seen, q.Header.Clone())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":` +
			`{"employee_id":"employee-1","tenant_id":"tenant","environment_ref":"test",` +
			`"display_name":"employee-1","expires_at":"2099-01-01T00:00:00Z",` +
			`"policy_revision":"policy-1","capabilities":["task.read"]}}`))
	}))
	defer s.Close()
	client, err := New(Config{Contract: contractForTest(t), Audience: "identity",
		EnvironmentRef: "test", TokenSource: fixedToken("token"), Client: s.Client(),
		Routes: map[string]string{"getMe": s.URL + "/internal/v1/identity/me"}})
	if err != nil {
		t.Fatal(err)
	}
	actor := r.Actor{ID: "employee-1", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	q := target.Request{RequestID: "req-1", IdempotencyKey: "test-command-000001",
		IfMatch: `"rev-1"`, GovernanceRevision: "rev-1"}
	for i := 0; i < 2; i++ {
		if _, err := client.GetMe(context.Background(), actor, q); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 2 {
		t.Fatal("同键重放次数不符", len(seen))
	}
	for _, head := range []struct{ name, want string }{
		{"Idempotency-Key", q.IdempotencyKey}, {"If-Match", q.IfMatch},
		{"If-Governance-Revision", q.GovernanceRevision}, {"X-Request-ID", q.RequestID},
		{"X-Control-Plane-Audience", "identity"},
	} {
		if seen[0].Get(head.name) != head.want || seen[1].Get(head.name) != head.want {
			t.Fatal("同键重放未原样下传", head.name, seen)
		}
	}
	other := actor
	other.Scope.Environment = "production"
	_, err = client.GetMe(context.Background(), other, q)
	assertManagedFault(t, err)
	if len(seen) != 2 {
		t.Fatal("跨环境重发已到达上游")
	}
}
