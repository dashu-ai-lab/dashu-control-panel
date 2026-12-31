package resource

import (
	"context"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/command"
	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// Tx is owned by the use case; it never exposes driver or SQL types.
type Tx interface {
	command.Log
	Resource(context.Context, d.Scope, string) (d.Resource, error)
	List(context.Context, d.Scope, int) ([]d.Resource, error)
	Versions(context.Context, d.Scope, string) ([]d.Version, error)
	Version(context.Context, d.Scope, string, string) (d.Version, error)
	InsertResource(context.Context, d.Scope, d.Resource) error
	InsertVersion(context.Context, d.Version) error
	UpdateVersion(context.Context, d.Version) error
}
type Store interface {
	WithinResource(context.Context, func(Tx) error) error
}
type Service struct{ store Store }

func New(s Store) *Service { return &Service{store: s} }

type CreateInput struct {
	Kind d.Kind `json:"kind"`
	Key  string `json:"key"`
	Name string `json:"name"`
	Spec d.Spec `json:"spec"`
}
type Detail struct {
	Resource d.Resource  `json:"resource"`
	Versions []d.Version `json:"versions"`
}

func (s *Service) Create(ctx context.Context, a d.Actor, key string, in CreateInput) (out Detail, err error) {
	if err = a.Require("owner"); err != nil {
		return
	}
	if in.Kind != d.MCP && in.Kind != d.Skill {
		return out, d.ErrInvalid
	}
	if err = d.ValidateIdentity(in.Key, in.Name); err != nil {
		return
	}
	if err = in.Spec.ValidateFor(in.Kind); err != nil {
		return
	}
	err = s.store.WithinResource(ctx, func(tx Tx) error {
		var e error
		out, e = command.Execute(ctx, tx, a, "POST /resources", key, in, func() (Detail, error) {
			rid, e := d.NewID()
			if e != nil {
				return Detail{}, e
			}
			vid, e := d.NewID()
			if e != nil {
				return Detail{}, e
			}
			r := d.Resource{ID: rid, Kind: in.Kind, Key: in.Key, Name: in.Name, Owner: a.ID, CreatedAt: time.Now().UTC()}
			v := d.Version{ID: vid, ResourceID: rid, Number: 1, Revision: 1, Stage: d.Draft, Spec: in.Spec}
			if e = tx.InsertResource(ctx, a.Scope, r); e != nil {
				return Detail{}, e
			}
			if e = tx.InsertVersion(ctx, v); e != nil {
				return Detail{}, e
			}
			return Detail{r, []d.Version{v}}, tx.Audit(ctx, a, "resource.created", rid)
		})
		return e
	})
	return
}
func (s *Service) List(ctx context.Context, a d.Actor, limit int) (out []d.Resource, err error) {
	if limit < 1 || limit > 100 {
		return nil, d.ErrInvalid
	}
	err = s.store.WithinResource(ctx, func(tx Tx) error { var e error; out, e = tx.List(ctx, a.Scope, limit); return e })
	return
}
func (s *Service) Get(ctx context.Context, a d.Actor, id string) (out Detail, err error) {
	err = s.store.WithinResource(ctx, func(tx Tx) error {
		var e error
		out.Resource, e = tx.Resource(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		out.Versions, e = tx.Versions(ctx, a.Scope, id)
		return e
	})
	return
}
func (s *Service) Edit(ctx context.Context, a d.Actor, id, vid string, revision int, spec d.Spec) (out d.Version, err error) {
	if err = a.Require("owner"); err != nil {
		return
	}
	err = s.store.WithinResource(ctx, func(tx Tx) error {
		r, e := tx.Resource(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		if r.Owner != a.ID {
			return d.ErrForbidden
		}
		v, e := tx.Version(ctx, a.Scope, id, vid)
		if e != nil {
			return e
		}
		if e = spec.ValidateFor(r.Kind); e != nil {
			return e
		}
		out, e = v.Edit(revision, spec)
		if e != nil {
			return e
		}
		if e = tx.UpdateVersion(ctx, out); e != nil {
			return e
		}
		return tx.Audit(ctx, a, "version.edited", vid)
	})
	return
}
func (s *Service) Fork(ctx context.Context, a d.Actor, id, key, base string) (out d.Version, err error) {
	if err = a.Require("owner"); err != nil {
		return
	}
	err = s.store.WithinResource(ctx, func(tx Tx) error {
		r, e := tx.Resource(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		if r.Owner != a.ID {
			return d.ErrForbidden
		}
		out, e = command.Execute(ctx, tx, a, "POST /resources/"+id+"/versions", key, base, func() (d.Version, error) {
			v, e := tx.Version(ctx, a.Scope, id, base)
			if e != nil {
				return v, e
			}
			vs, e := tx.Versions(ctx, a.Scope, id)
			if e != nil {
				return v, e
			}
			vid, e := d.NewID()
			if e != nil {
				return v, e
			}
			v.ID = vid
			v.BaseID = base
			v.Number = vs[0].Number + 1
			v.Revision = 1
			v.Stage = d.Draft
			if e = tx.InsertVersion(ctx, v); e != nil {
				return v, e
			}
			return v, tx.Audit(ctx, a, "version.forked", vid)
		})
		return e
	})
	return
}
