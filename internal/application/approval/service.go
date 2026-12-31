package approval

import (
	"context"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/command"
	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/approval"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type Tx interface {
	command.Log
	Resource(context.Context, r.Scope, string) (r.Resource, error)
	Version(context.Context, r.Scope, string, string) (r.Version, error)
	UpdateVersion(context.Context, r.Version) error
	Approval(context.Context, r.Scope, string) (d.Approval, error)
	InsertApproval(context.Context, d.Approval) error
	UpdateApproval(context.Context, d.Approval) error
	ListApprovals(context.Context, r.Scope) ([]d.Approval, error)
}
type Store interface {
	WithinApproval(context.Context, func(Tx) error) error
}
type Service struct {
	store Store
	now   func() time.Time
}

func New(s Store) *Service { return &Service{s, time.Now} }

type Submission struct {
	Revision int    `json:"revision"`
	Reason   string `json:"reason"`
}

func (s *Service) Submit(ctx context.Context, a r.Actor, id, vid, key string, in Submission) (out d.Approval, err error) {
	if err = a.Require("owner"); err != nil {
		return
	}
	err = s.store.WithinApproval(ctx, func(tx Tx) error {
		res, e := tx.Resource(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		if res.Owner != a.ID {
			return r.ErrForbidden
		}
		out, e = command.Execute(ctx, tx, a, "POST /resources/"+id+"/versions/"+vid+"/submissions", key, in, func() (d.Approval, error) {
			v, e := tx.Version(ctx, a.Scope, id, vid)
			if e != nil {
				return d.Approval{}, e
			}
			v, e = v.Submit(in.Revision)
			if e != nil {
				return d.Approval{}, e
			}
			aid, e := r.NewID()
			if e != nil {
				return d.Approval{}, e
			}
			ap := d.Approval{ID: aid, ResourceID: id, VersionID: vid, Requester: a.ID, Stage: r.InReview, Reason: in.Reason, ExpiresAt: s.now().UTC().Add(24 * time.Hour), Revision: 1}
			if e = tx.UpdateVersion(ctx, v); e != nil {
				return ap, e
			}
			if e = tx.InsertApproval(ctx, ap); e != nil {
				return ap, e
			}
			return ap, tx.Audit(ctx, a, "approval.submitted", aid)
		})
		return e
	})
	return
}

type Decision struct {
	Revision int    `json:"revision"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (s *Service) Decide(ctx context.Context, a r.Actor, id, key string, in Decision) (out d.Approval, err error) {
	if in.Decision == "withdraw" {
		err = a.Require("owner")
	} else {
		err = a.Require("reviewer")
	}
	if err != nil {
		return
	}
	err = s.store.WithinApproval(ctx, func(tx Tx) error {
		ap, e := tx.Approval(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		if (in.Decision == "withdraw" && ap.Requester != a.ID) || (in.Decision != "withdraw" && ap.Requester == a.ID) {
			return r.ErrForbidden
		}
		out, e = command.Execute(ctx, tx, a, "POST /approvals/"+id+"/decisions", key, in, func() (d.Approval, error) {
			ap, e := ap.Decide(a, in.Revision, in.Decision, in.Reason, s.now())
			if e != nil {
				return ap, e
			}
			v, e := tx.Version(ctx, a.Scope, ap.ResourceID, ap.VersionID)
			if e != nil {
				return ap, e
			}
			v, e = v.Decide(ap.Stage)
			if e != nil {
				return ap, e
			}
			if e = tx.UpdateVersion(ctx, v); e != nil {
				return ap, e
			}
			if e = tx.UpdateApproval(ctx, ap); e != nil {
				return ap, e
			}
			return ap, tx.Audit(ctx, a, "approval."+in.Decision, id)
		})
		return e
	})
	return
}
func (s *Service) Get(ctx context.Context, a r.Actor, id string) (out d.Approval, err error) {
	err = s.store.WithinApproval(ctx, func(tx Tx) error { var e error; out, e = tx.Approval(ctx, a.Scope, id); return e })
	return
}
func (s *Service) List(ctx context.Context, a r.Actor) (out []d.Approval, err error) {
	err = s.store.WithinApproval(ctx, func(tx Tx) error { var e error; out, e = tx.ListApprovals(ctx, a.Scope); return e })
	return
}
