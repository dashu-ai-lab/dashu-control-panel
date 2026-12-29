package resource

import (
	"errors"
	"testing"
)

func TestFrozenVersionAndRevision(t *testing.T) {
	s := Spec{Endpoint: "https://example.invalid/mcp", Discovery: "fixed"}
	v := Version{Stage: Draft, Revision: 1, Spec: s}
	if _, e := v.Edit(0, s); !errors.Is(e, ErrStale) {
		t.Fatalf("stale: %v", e)
	}
	v, e := v.Submit(1)
	if e != nil || v.Stage != InReview {
		t.Fatal(v, e)
	}
	if _, e = v.Edit(v.Revision, s); !errors.Is(e, ErrConflict) {
		t.Fatalf("frozen: %v", e)
	}
	v, e = v.Decide(Approved)
	if e != nil || v.Stage != Approved {
		t.Fatal(v, e)
	}
	if _, e = v.Decide(Returned); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}
func TestSpec(t *testing.T) {
	for _, u := range []string{"file:///tmp/a", "https://u:p@example.invalid", "https://example.invalid?secret=x", "https://"} {
		if (Spec{Endpoint: u, Discovery: "fixed"}).Validate() == nil {
			t.Fatal("accepted invalid endpoint")
		}
	}
}
