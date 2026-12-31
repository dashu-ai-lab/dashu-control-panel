package release

import (
	"context"
	"errors"
	"testing"
	"time"

	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/release"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type fakeQueue struct {
	work     Work
	finished d.Operation
	conflict bool
}

func (q *fakeQueue) Claim(context.Context, r.Scope) (*Work, error) { return &q.work, nil }
func (q *fakeQueue) SaveReceipt(_ context.Context, _ r.Scope, _ d.Operation, v d.Receipt) error {
	if q.conflict {
		return r.ErrConflict
	}
	for i := range q.work.Operation.Receipts {
		if q.work.Operation.Receipts[i].Target == v.Target {
			q.work.Operation.Receipts[i] = v
		}
	}
	return nil
}
func (q *fakeQueue) Finish(_ context.Context, _ r.Scope, o d.Operation) error {
	q.finished = o
	return nil
}

type fakeTarget struct {
	applied  map[string]int
	unknown  string
	observed *d.Receipt
}

func (f *fakeTarget) ReadBack(_ context.Context, _ r.Scope, _ d.Operation, _ r.Version, target string) (d.Receipt, error) {
	if f.unknown == target {
		return d.Receipt{}, errors.New("ambiguous remote response")
	}
	if f.observed != nil {
		return *f.observed, nil
	}
	if f.applied[target] > 0 {
		return d.Receipt{Target: target, Status: d.Verified, Evidence: "verified"}, nil
	}
	return d.Receipt{Target: target, Status: d.NotApplied}, nil
}
func (f *fakeTarget) Apply(_ context.Context, _ r.Scope, _ d.Operation, _ r.Version, target string) error {
	f.applied[target]++
	return nil
}
func TestPartialAndReconcile(t *testing.T) {
	q := &fakeQueue{work: Work{Operation: d.Operation{ID: "same", Receipts: d.Plan("fixed")}, Approved: true, ApprovalExpiresAt: time.Now().Add(time.Hour)}}
	f := &fakeTarget{applied: map[string]int{}, unknown: "higress"}
	w := NewWorker(q, f)
	if _, e := w.RunOnce(context.Background(), r.Scope{}); e != nil || q.finished.Status != d.Reconciling || f.applied["himarket"] != 1 || f.applied["higress"] != 0 || f.applied["nacos"] != 0 {
		t.Fatal(q.finished, f.applied, e)
	}
	f.unknown = ""
	if _, e := w.RunOnce(context.Background(), r.Scope{}); e != nil || q.finished.Status != d.Succeeded || q.finished.ID != "same" || f.applied["himarket"] != 1 || f.applied["higress"] != 1 {
		t.Fatal(q.finished, f.applied, e)
	}
}
func TestMismatchedReadBackCannotAuthorizeApply(t *testing.T) {
	q := &fakeQueue{work: Work{
		Operation: d.Operation{ID: "same", Receipts: []d.Receipt{{Target: "deployment", Status: d.Unknown}}},
		Approved:  true, ApprovalExpiresAt: time.Now().Add(time.Hour),
	}}
	f := &fakeTarget{applied: map[string]int{}, observed: &d.Receipt{Target: "other", Status: d.NotApplied}}
	ran, err := NewWorker(q, f).RunOnce(context.Background(), r.Scope{})
	if err != nil || !ran || len(f.applied) != 0 || q.finished.Status != d.Reconciling || q.finished.ID != "same" || q.finished.Receipts[0].Target != "deployment" || q.finished.Receipts[0].Status != d.Unknown {
		t.Fatalf("mismatched observation was not quarantined: %#v; writes=%v err=%v", q.finished, f.applied, err)
	}
}

func TestExpiredApprovalAndFence(t *testing.T) {
	q := &fakeQueue{work: Work{Operation: d.Operation{Receipts: d.Plan("nacos")}, Approved: true, ApprovalExpiresAt: time.Now().Add(-time.Hour)}}
	f := &fakeTarget{applied: map[string]int{}}
	w := NewWorker(q, f)
	if _, e := w.RunOnce(context.Background(), r.Scope{}); e != nil || q.finished.Status != d.Reconciling || len(f.applied) != 0 {
		t.Fatal(q.finished, f.applied, e)
	}
	q.conflict = true
	q.finished = d.Operation{}
	if _, e := w.RunOnce(context.Background(), r.Scope{}); !errors.Is(e, r.ErrConflict) || q.finished.Status != "" {
		t.Fatal(q.finished, e)
	}
}
