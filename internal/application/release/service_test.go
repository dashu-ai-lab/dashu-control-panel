package release

import (
	"context"
	"errors"
	"testing"
	"time"

	a "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/approval"
	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/release"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type fakeStore struct{ tx *fakeTx }

func (s fakeStore) WithinRelease(_ context.Context, fn func(Tx) error) error { return fn(s.tx) }

type fakeTx struct {
	Tx
	resource r.Resource
	version  r.Version
	approval a.Approval
	op       d.Operation
	hash     string
	result   []byte
}

func (t *fakeTx) Resource(context.Context, r.Scope, string) (r.Resource, error) {
	return t.resource, nil
}
func (t *fakeTx) Version(context.Context, r.Scope, string, string) (r.Version, error) {
	return t.version, nil
}
func (t *fakeTx) Approval(context.Context, r.Scope, string) (a.Approval, error) {
	return t.approval, nil
}
func (t *fakeTx) InsertOperation(_ context.Context, o d.Operation) error {
	if t.op.ID != "" {
		return r.ErrConflict
	}
	t.op = o
	return nil
}
func (t *fakeTx) LockReplay(_ context.Context, _ r.Actor, _, _, hash string) ([]byte, error) {
	if t.result != nil && t.hash != hash {
		return nil, r.ErrIdempotency
	}
	return t.result, nil
}
func (t *fakeTx) SaveResult(_ context.Context, _ r.Actor, _, _, hash string, result []byte) error {
	t.hash = hash
	t.result = result
	return nil
}
func (t *fakeTx) Audit(context.Context, r.Actor, string, string) error { return nil }
func TestPublishApprovalAndIdempotency(t *testing.T) {
	tx := &fakeTx{resource: r.Resource{ID: "r"}, version: r.Version{ResourceID: "r", ID: "v", Stage: r.InReview, Spec: r.Spec{Discovery: "fixed"}}, approval: a.Approval{ID: "a", ResourceID: "r", VersionID: "v", Stage: r.InReview, ExpiresAt: time.Now().Add(time.Hour)}}
	s := New(fakeStore{tx})
	actor := r.Actor{ID: "p", Role: "publisher", Scope: r.Scope{Tenant: "t", Environment: "test", Team: "x"}}
	in := PublishInput{Action: "publish", VersionID: "v", ApprovalID: "a", Reason: "test"}
	ctx := context.Background()
	if _, e := s.Publish(ctx, actor, "r", "k", in); !errors.Is(e, r.ErrConflict) || tx.op.ID != "" {
		t.Fatal(e)
	}
	tx.version.Stage = r.Approved
	tx.approval.Stage = r.Approved
	op, e := s.Publish(ctx, actor, "r", "k", in)
	if e != nil || op.Status != d.Queued {
		t.Fatal(op, e)
	}
	again, e := s.Publish(ctx, actor, "r", "k", in)
	if e != nil || again.ID != op.ID {
		t.Fatal(again, e)
	}
	in.Reason = "different"
	if _, e = s.Publish(ctx, actor, "r", "k", in); !errors.Is(e, r.ErrIdempotency) {
		t.Fatal(e)
	}
}
