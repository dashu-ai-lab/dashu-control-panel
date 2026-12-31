package demo

import (
	"crypto/subtle"
	"net/http"
	"strings"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// StaticAuth is scoped to local development; no identity is taken from request headers other than the credential.
type StaticAuth struct{ tokens map[string]r.Actor }

func NewAuth(tokens map[string]r.Actor) *StaticAuth { return &StaticAuth{tokens} }
func (a *StaticAuth) Authenticate(q *http.Request) (r.Actor, error) {
	values := q.Header.Values("Authorization")
	if len(values) == 0 {
		return r.Actor{}, r.ErrMissingCredential
	}
	scheme, v, ok := strings.Cut(values[0], " ")
	if len(values) != 1 || !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(v) == "" {
		return r.Actor{}, r.ErrMissingCredential
	}
	for token, actor := range a.tokens {
		if subtle.ConstantTimeCompare([]byte(v), []byte(token)) == 1 {
			return actor, nil
		}
	}
	return r.Actor{}, r.ErrInvalidCredential
}
