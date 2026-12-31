package release

import (
	"context"
	"time"

	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/release"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// The durable operation table doubles as the work queue. Claim increments a fencing epoch.
type Work struct {
	Operation         d.Operation
	Version           r.Version
	ApprovalExpiresAt time.Time
	Approved          bool
}
type Queue interface {
	Claim(context.Context, r.Scope) (*Work, error)
	SaveReceipt(context.Context, r.Scope, d.Operation, d.Receipt) error
	Finish(context.Context, r.Scope, d.Operation) error
}
type Target interface {
	// ReadBack must return NotApplied only when absence of the exact generation is proven.
	ReadBack(context.Context, r.Scope, d.Operation, r.Version, string) (d.Receipt, error)
	Apply(context.Context, r.Scope, d.Operation, r.Version, string) error
}
type Worker struct {
	queue  Queue
	target Target
	now    func() time.Time
}

func NewWorker(q Queue, t Target) *Worker { return &Worker{q, t, time.Now} }
func (w *Worker) RunOnce(ctx context.Context, scope r.Scope) (bool, error) {
	work, e := w.queue.Claim(ctx, scope)
	if e != nil || work == nil {
		return false, e
	}
	op := work.Operation
	// Keep execution shorter than the lease. Persist UNKNOWN on transport errors; never blindly retry Apply.
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for i, receipt := range op.Receipts {
		if receipt.Status == d.Verified {
			continue
		}
		observed, e := w.target.ReadBack(callCtx, scope, op, work.Version, receipt.Target)
		observed = normalizeReadBack(receipt.Target, observed, e)
		// Only a trusted observation for this exact target may allow a write.
		if observed.Status == d.NotApplied && callCtx.Err() == nil && work.Approved && w.now().Before(work.ApprovalExpiresAt) {
			_ = w.target.Apply(callCtx, scope, op, work.Version, receipt.Target)
			observed, e = w.target.ReadBack(callCtx, scope, op, work.Version, receipt.Target)
			observed = normalizeReadBack(receipt.Target, observed, e)
		}
		if e = w.queue.SaveReceipt(ctx, scope, op, observed); e != nil {
			return true, e
		}
		op.Receipts[i] = observed
		// Stop sending further changes when one required target is not confirmed.
		if observed.Status != d.Verified {
			break
		}
	}
	op.Status = d.Reconciling
	if op.AllVerified() {
		op.Status = d.Succeeded
	}
	return true, w.queue.Finish(ctx, scope, op)
}

func normalizeReadBack(target string, observed d.Receipt, err error) d.Receipt {
	if err == nil && observed.Target == target {
		switch observed.Status {
		case d.NotApplied, d.Unknown:
			return observed
		case d.Verified:
			if observed.Evidence != "" {
				return observed
			}
		}
	}
	return d.Receipt{Target: target, Status: d.Unknown}
}
