package identity

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/httpclient"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/transport/httpapi"
)

func TestIdentityPilotOnline(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	var mode atomic.Int32
	var calls atomic.Int32
	token := strings.Repeat("a", 43)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		calls.Add(1)
		const issuePath = "/internal/v1/identity/task-bff-credentials"
		const catalogPath = "/internal/v1/identity/resource-catalog-credentials"
		const workflowPath = "/internal/v1/identity/workflow-draft-credentials"
		if q.Method != "POST" || (q.URL.Path != path && q.URL.Path != issuePath && q.URL.Path != catalogPath && q.URL.Path != workflowPath) || q.TLS == nil || len(q.TLS.VerifiedChains) == 0 {
			t.Error("missing verified service identity")
			w.WriteHeader(403)
			return
		}
		var in map[string]string
		expectedAud := audience
		switch q.URL.Path {
		case issuePath:
			expectedAud = taskAudience
		case catalogPath:
			expectedAud = catalogAudience
		case workflowPath:
			expectedAud = workflowDraftAudience
		}
		if json.NewDecoder(q.Body).Decode(&in) != nil || in["audience"] != expectedAud || in["access_token"] != token {
			t.Error("wrong verification request")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch mode.Load() {
		case 1:
			w.WriteHeader(403)
			w.Write([]byte(`{"code":403001,"message":"denied","data":null}`))
			return
		case 2:
			w.WriteHeader(503)
			w.Write([]byte(`{"code":503002,"message":"unavailable","data":null}`))
			return
		case 3:
			w.WriteHeader(401)
			w.Write([]byte(`{"code":401002,"message":"expired","data":null}`))
			return
		case 4:
			w.Header().Set("Location", "https://example.invalid/")
			w.WriteHeader(302)
			return
		}
		tenant := "tenant"
		if mode.Load() == 5 {
			tenant = "other"
		}
		if q.URL.Path == issuePath || q.URL.Path == catalogPath || q.URL.Path == workflowPath {
			if mode.Load() == 6 {
				tenant = "other"
			}
			data := map[string]any{"service_token": strings.Repeat("b", 43), "delegation": "test-delegation", "employee_id": "employee", "tenant_id": tenant, "environment_ref": "test", "audience": expectedAud, "expires_at": time.Now().Add(15 * time.Second)}
			if q.URL.Path == workflowPath {
				if len(in) != 3 || in["operation"] != "getWorkflowDraft" {
					t.Error("missing workflow operation")
				}
				data["operation"] = in["operation"]
				if mode.Load() == 7 {
					data["operation"] = "replaceWorkflowDraft"
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "success", "data": data})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "success", "data": map[string]any{"session_id": "session", "employee_id": "employee", "tenant_id": tenant, "environment_ref": "test", "audience": audience, "access_expires_at": time.Now().Add(time.Minute)}})
	}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	srv.StartTLS()
	defer srv.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	client, err := New(srv.URL, "tenant", "test", ca, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key})
	if err != nil {
		t.Fatal(err)
	}
	h := httpapi.NewIdentityPilot(client, httpapi.Environment{Ref: "test", Issuer: srv.URL, Audience: audience, APIVersions: []string{"v2"}})
	request := func(method, path, credential string, want int) *httptest.ResponseRecorder {
		t.Helper()
		q := httptest.NewRequest(method, path, nil)
		if credential != "" {
			q.Header.Set("Authorization", "Bearer "+credential)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	request("GET", "/api/v2/environment", "", 200)
	request("GET", "/api/v2/me", "", 401)
	request("GET", "/api/v2/me", "demo-employee", 401)
	if w := request("POST", "/api/v2/me", token, 405); w.Body.Len() != 0 || w.Header().Get("Allow") != "GET" {
		t.Fatal("bad 405")
	}
	request("POST", "/api/v2/tasks", token, 404)
	if calls.Load() != 0 {
		t.Fatal("invalid or business request reached identity")
	}
	w := request("GET", "/api/v2/me", token, 200)
	if !strings.Contains(w.Body.String(), `"employee_id":"employee"`) || strings.Contains(w.Body.String(), `"Role"`) || strings.Contains(w.Body.String(), token) {
		t.Fatal("unexpected principal projection")
	}
	for _, a := range []struct {
		mode   int32
		status int
	}{{1, 403}, {2, 503}, {3, 401}, {4, 503}, {5, 503}} {
		mode.Store(a.mode)
		request("GET", "/api/v2/me", token, a.status)
	}
	if calls.Load() != 6 {
		t.Fatal("verification cached or retried")
	}
	var governanceCalls atomic.Int32
	gov := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		governanceCalls.Add(1)
		if q.URL.Path != "/internal/v1/task-operations/op-1" || q.Header.Get("Authorization") != "Bearer "+strings.Repeat("b", 43) || q.Header.Get("X-Task-Delegation") != "test-delegation" {
			t.Error("Governance did not receive the audience-bound credential pair")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"id":"op-1","task_id":"task-1","status":"QUEUED","failure_code":null,"updated_at":"2099-01-01T00:00:00Z"}}`))
	}))
	defer gov.Close()
	govCA := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: gov.Certificate().Raw})
	ports, err := httpclient.NewTaskPilotPorts(gov.URL, govCA, client)
	if err != nil {
		t.Fatal(err)
	}
	const issuer = "https://identity.example.test"
	env := httpapi.Environment{Ref: "test", Issuer: issuer, Audience: audience, APIVersions: []string{"v2"}}
	h, err = httpapi.NewManagedTaskPilot(client, env, ports)
	if err != nil {
		t.Fatal(err)
	}
	mode.Store(0)
	assertManagedTaskIdentityRoutes(t, h, issuer, token)
	q := httptest.NewRequest("GET", "/api/v2/task-operations/op-1", nil)
	q.Header.Set("Authorization", "Bearer "+token)
	q.Header.Set("X-Task-Delegation", "untrusted-client-header")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, q)
	if rec.Code != 200 {
		t.Fatalf("task pilot HTTP %d: %s", rec.Code, rec.Body.String())
	}
	mode.Store(6)
	request("GET", "/api/v2/task-operations/op-1", token, 503)
	if calls.Load() != 12 || governanceCalls.Load() != 1 {
		t.Fatal("incorrect isolation of cross-tenant issuance or unexpected retries")
	}
	mode.Store(0)
	catalog := client.CatalogCredentials()
	q = httptest.NewRequest("GET", "/api/v2/resources", nil)
	q.Header.Set("Authorization", "Bearer "+token)
	actor, err := client.Authenticate(q)
	if err != nil {
		t.Fatal(err)
	}
	foreign := actor
	foreign.Scope.Tenant = "other"
	if _, _, err = catalog.Credentials(q.Context(), foreign, catalogAudience); err == nil {
		t.Fatal("catalog exchange did not require the authenticated actor")
	}
	if _, _, err = catalog.Credentials(q.Context(), actor, taskAudience); err == nil {
		t.Fatal("catalog source accepted the task audience")
	}
	if _, _, err = client.Credentials(q.Context(), actor, catalogAudience); err == nil || calls.Load() != 13 {
		t.Fatal("task source accepted catalog audience or a denied exchange reached Identity")
	}
	if bearer, delegation, e := catalog.Credentials(q.Context(), actor, catalogAudience); e != nil || bearer == "" || delegation == "" || calls.Load() != 14 {
		t.Fatal("catalog exchange did not reach its dedicated Identity endpoint")
	}
	mode.Store(6)
	if _, _, err = catalog.Credentials(q.Context(), actor, catalogAudience); err == nil || calls.Load() != 15 {
		t.Fatal("catalog source accepted a mismatched tenant or retried")
	}
	mode.Store(0)
	if _, err = client.WorkflowDraftCredential(q.Context(), foreign, "getWorkflowDraft"); err == nil {
		t.Fatal("workflow exchange accepted a different employee scope")
	}
	if _, err = client.WorkflowDraftCredential(q.Context(), actor, "publish"); err == nil || calls.Load() != 15 {
		t.Fatal("out-of-scope request reached Identity")
	}
	if bearer, err := client.WorkflowDraftCredential(q.Context(), actor, "getWorkflowDraft"); err != nil || bearer != strings.Repeat("b", 43)+".test-delegation" || calls.Load() != 16 {
		t.Fatal("workflow credential exchange did not use dedicated endpoint")
	}
	mode.Store(7)
	if _, err = client.WorkflowDraftCredential(q.Context(), actor, "getWorkflowDraft"); err == nil || calls.Load() != 17 {
		t.Fatal("workflow source accepted a mismatched operation or retried")
	}
}

func assertManagedTaskIdentityRoutes(t *testing.T, h http.Handler, issuer, token string) {
	t.Helper()
	for _, tc := range []struct {
		name, path, credential, evidence string
		status                           int
	}{
		{"environment", "/api/v2/environment", "", issuer, 200},
		{"verified identity", "/api/v2/me", token, `"employee_id":"employee"`, 200},
		{"no demo token", "/api/v2/me", "demo-employee", "", 401},
		{"unwired projects", "/api/v2/projects", token, `"data":null`, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.credential != "" {
				q.Header.Set("Authorization", "Bearer "+tc.credential)
			}
			response := httptest.NewRecorder()
			h.ServeHTTP(response, q)
			if response.Code != tc.status || !strings.Contains(response.Body.String(), tc.evidence) {
				t.Fatalf("unexpected response status %d, want %d", response.Code, tc.status)
			}
		})
	}
}
