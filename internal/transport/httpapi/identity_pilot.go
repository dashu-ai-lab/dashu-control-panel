package httpapi

import (
	"net/http"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type PrincipalVerifier interface {
	Verify(*http.Request) (r.VerifiedPrincipal, error)
}

// AdminNavigation is a presentation-only assignment loaded from server configuration.
// It never confers a business permission or substitutes for online authorization.
type AdminNavigation struct {
	Tenant, Environment, Employee, Revision string
}

func (grant AdminNavigation) project(p r.VerifiedPrincipal) any {
	if grant.Employee == "" || grant.Revision == "" || p.EmployeeID != grant.Employee ||
		p.TenantID != grant.Tenant || p.EnvironmentRef != grant.Environment {
		return p
	}
	return struct {
		r.VerifiedPrincipal
		DisplayName  string   `json:"display_name"`
		Revision     string   `json:"policy_revision"`
		Capabilities []string `json:"capabilities"`
	}{p, p.EmployeeID, grant.Revision, []string{"platform.admin.navigation"}}
}

// NewIdentityPilot intentionally registers no demo/production business routes.
func NewIdentityPilot(verifier PrincipalVerifier, environment Environment) http.Handler {
	return newIdentityPilot(verifier, environment, AdminNavigation{})
}

func NewIdentityPilotWithAdminNavigation(verifier PrincipalVerifier, environment Environment, grant AdminNavigation) http.Handler {
	return newIdentityPilot(verifier, environment, grant)
}

func newIdentityPilot(verifier PrincipalVerifier, environment Environment, grant AdminNavigation) http.Handler {
	return http.HandlerFunc(func(raw http.ResponseWriter, q *http.Request) {
		w := &version2Writer{ResponseWriter: raw, head: q.Method == http.MethodHead}
		path := q.URL.Path
		if q.URL.EscapedPath() != path || (path != "/api/v2/me" && path != "/api/v2/environment") {
			withRequest(nil, true, func(http.ResponseWriter, *http.Request, r.Actor) error { return r.ErrNotFound })(w, q)
			return
		}
		if q.Method != http.MethodGet {
			id, _ := requestID(w, q)
			w.Header().Set("X-Request-ID", id)
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Allow", "GET")
			w.WriteHeader(405)
			return
		}
		if path == "/api/v2/environment" {
			withRequest(nil, true, func(out http.ResponseWriter, _ *http.Request, _ r.Actor) error {
				write(out, 200, environment)
				return nil
			})(w, q)
			return
		}
		// Reuse the existing 401/403/503 middleware without manufacturing a domain actor.
		var principal r.VerifiedPrincipal
		auth := pilotAuth(func(req *http.Request) (r.Actor, error) {
			if verifier == nil {
				return r.Actor{}, r.ErrAuthorizationUnavailable
			}
			var err error
			principal, err = verifier.Verify(req)
			return r.Actor{}, err
		})
		wrap(auth, func(out http.ResponseWriter, _ *http.Request, _ r.Actor) error {
			write(out, 200, grant.project(principal))
			return nil
		})(w, q)
	})
}

// NewManagedTaskPilot keeps identity and task routes on one origin.
func NewManagedTaskPilot(auth interface {
	PrincipalVerifier
	Authenticator
}, environment Environment, ports target.Ports) (http.Handler, error) {
	return NewManagedTaskPilotWithAdminNavigation(auth, environment, ports, AdminNavigation{})
}

func NewManagedTaskPilotWithAdminNavigation(auth interface {
	PrincipalVerifier
	Authenticator
}, environment Environment, ports target.Ports, grant AdminNavigation) (http.Handler, error) {
	tasks, err := NewTaskPilot(auth, ports)
	if err != nil {
		return nil, err
	}
	return withPilotIdentity(auth, environment, grant, tasks), nil
}

// NewManagedResourceReadPilot composes the shared session and environment routes
// with catalog reads without requiring or enabling the task pilot.
func NewManagedResourceReadPilot(auth interface {
	PrincipalVerifier
	Authenticator
}, environment Environment, ports target.Ports, grant AdminNavigation) (http.Handler, error) {
	reads, err := NewResourceReadPilot(auth, ports)
	if err != nil {
		return nil, err
	}
	return withPilotIdentity(auth, environment, grant, reads), nil
}

func withPilotIdentity(auth PrincipalVerifier, environment Environment, grant AdminNavigation, business http.Handler) http.Handler {
	identity := NewIdentityPilotWithAdminNavigation(auth, environment, grant)
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.EscapedPath() {
		case "/api/v2/environment", "/api/v2/me":
			identity.ServeHTTP(w, q)
		default:
			business.ServeHTTP(w, q)
		}
	})
}

type pilotAuth func(*http.Request) (r.Actor, error)

func (a pilotAuth) Authenticate(q *http.Request) (r.Actor, error) { return a(q) }
