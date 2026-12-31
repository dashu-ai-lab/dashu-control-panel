package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func TestUsageReportCredentialSource(t *testing.T) {
	const audience = "governance-metering-report"
	var calls atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		var request map[string]string
		if json.NewDecoder(req.Body).Decode(&request) != nil ||
			req.URL.Path != "/internal/v1/identity/usage-report-credentials" || request["audience"] != audience ||
			request["access_token"] != "verified-session" {
			t.Error("wrong credential exchange request")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "success", "data": map[string]string{
			"employee_id": "employee", "tenant_id": "tenant", "environment_ref": "test", "audience": audience,
			"service_token": strings.Repeat("a", 43), "delegation": "issued-by-identity",
			"expires_at": time.Now().Add(10 * time.Second).UTC().Format(time.RFC3339Nano),
		}})
	}))
	t.Cleanup(upstream.Close)
	c := &Client{origin: upstream.URL, http: upstream.Client()}
	a := r.Actor{ID: "employee", Scope: r.Scope{Tenant: "tenant", Environment: "test"}}
	bound := context.WithValue(context.Background(), taskContextKey{}, taskContext{c, a, "verified-session"})
	for _, tc := range []struct {
		name, aud string
		ctx       context.Context
		who       r.Actor
		want      error
	}{
		{"verified", audience, bound, a, nil},
		{"not verified", audience, context.Background(), a, r.ErrAuthorizationUnavailable},
		{"different employee", audience, bound, r.Actor{ID: "another", Scope: a.Scope},
			r.ErrAuthorizationUnavailable},
		{"task credentials cannot substitute", taskAudience, bound, a, r.ErrAuthorizationUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls.Load()
			_, delegation, err := c.UsageReportCredentials().Credentials(tc.ctx, tc.who, tc.aud)
			if !errors.Is(err, tc.want) || (delegation == "issued-by-identity") != (tc.want == nil) {
				t.Fatalf("unexpected exchange outcome: error=%v", err)
			}
			if tc.want != nil && calls.Load() != before {
				t.Fatal("invalid identity must not hit the exchange endpoint")
			}
		})
	}
}
