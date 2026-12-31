package release

import (
	"context"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/command"
	a "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/approval"
	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/release"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// ReleaseResourceReader is deliberately narrower than the resource service.
type ReleaseResourceReader interface {
	Resource(context.Context, r.Scope, string) (r.Resource, error)
	Version(context.Context, r.Scope, string, string) (r.Version, error)
	Approval(context.Context, r.Scope, string) (a.Approval, error)
}
type Tx interface {
	command.Log
	ReleaseResourceReader
	InsertOperation(context.Context, d.Operation) error
	Operation(context.Context, r.Scope, string) (d.Operation, error)
	Requeue(context.Context, d.Operation) error
}
type Store interface {
	WithinRelease(context.Context, func(Tx) error) error
}
type Service struct {
	store Store
	now   func() time.Time
}

func New(s Store) *Service { return &Service{s, time.Now} }

type PublishInput struct {
	Action     string `json:"action"`
	VersionID  string `json:"version_id"`
	ApprovalID string `json:"approval_id"`
	Reason     string `json:"reason"`
}

func (s *Service) Publish(ctx context.Context, actor r.Actor, id, key string, in PublishInput) (out d.Operation, err error) {
	if err = actor.Require("publisher"); err != nil {
		return
	}
	if in.Action != "publish" || in.Reason == "" {
		return out, r.ErrInvalid
	}
	err = s.store.WithinRelease(ctx, func(tx Tx) error {
		res, e := tx.Resource(ctx, actor.Scope, id)
		if e != nil {
			return e
		}
		out, e = command.Execute(ctx, tx, actor, "POST /resources/"+id+"/operations", key, in, func() (d.Operation, error) {
			v, e := tx.Version(ctx, actor.Scope, id, in.VersionID)
			if e != nil {
				return d.Operation{}, e
			}
			ap, e := tx.Approval(ctx, actor.Scope, in.ApprovalID)
			if e != nil {
				return d.Operation{}, e
			}
			if !ap.ValidFor(v, s.now()) {
				return d.Operation{}, r.ErrConflict
			}
			if res.ActiveVersionID != "" {
				active, e := tx.Version(ctx, actor.Scope, id, res.ActiveVersionID)
				if e != nil {
					return d.Operation{}, e
				}
				if active.Number >= v.Number {
					return d.Operation{}, r.ErrConflict
				}
			}
			oid, e := r.NewID()
			if e != nil {
				return d.Operation{}, e
			}
			receipts := d.Plan(v.Spec.Discovery)
			if res.Kind == r.Skill {
				receipts = []d.Receipt{{Target: "artifact", Status: d.Pending}}
			}
			op := d.Operation{ID: oid, ResourceID: id, VersionID: v.ID, ApprovalID: ap.ID, ActorID: actor.ID, Status: d.Queued, Reason: in.Reason, Receipts: receipts}
			if e = tx.InsertOperation(ctx, op); e != nil {
				return op, e
			}
			return op, tx.Audit(ctx, actor, "release.queued", oid)
		})
		return e
	})
	return
}
func (s *Service) Get(ctx context.Context, actor r.Actor, id string) (out d.Operation, err error) {
	err = s.store.WithinRelease(ctx, func(tx Tx) error { var e error; out, e = tx.Operation(ctx, actor.Scope, id); return e })
	return
}
func (s *Service) Reconcile(ctx context.Context, actor r.Actor, id, key string) (out d.Operation, err error) {
	if err = actor.Require("publisher"); err != nil {
		return
	}
	err = s.store.WithinRelease(ctx, func(tx Tx) error {
		op, e := tx.Operation(ctx, actor.Scope, id)
		if e != nil {
			return e
		}
		out, e = command.Execute(ctx, tx, actor, "POST /operations/"+id+"/reconciliations", key, id, func() (d.Operation, error) {
			if op.Status != d.Reconciling {
				return op, r.ErrConflict
			}
			op.Status = d.Queued
			if e = tx.Requeue(ctx, op); e != nil {
				return op, e
			}
			return op, tx.Audit(ctx, actor, "release.requeued", id)
		})
		return e
	})
	return
}
