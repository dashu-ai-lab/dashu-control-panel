package approval

import (
	"errors"
	"testing"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func TestDecision(t *testing.T) {
	now := time.Now()
	a := Approval{Requester: "owner", Stage: r.InReview, Revision: 1, ExpiresAt: now.Add(time.Hour), VersionID: "v", ResourceID: "r"}
	actor := r.Actor{Scope: r.Scope{Tenant: "t", Environment: "test", Team: "team"}, ID: "owner", Role: "reviewer"}
	if _, e := a.Decide(actor, 1, "approve", "", now); !errors.Is(e, r.ErrForbidden) {
		t.Fatal(e)
	}
	actor.ID = "other"
	if _, e := a.Decide(actor, 1, "return", "", now); !errors.Is(e, r.ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := a.Decide(actor, 1, "approve", "", now.Add(2*time.Hour)); !errors.Is(e, r.ErrConflict) {
		t.Fatal(e)
	}
	b, e := a.Decide(actor, 1, "approve", "ok", now)
	if e != nil || !b.ValidFor(r.Version{ID: "v", ResourceID: "r", Stage: r.Approved}, now) || b.ValidFor(r.Version{ID: "v2", ResourceID: "r", Stage: r.Approved}, now) {
		t.Fatal(b, e)
	}
}
