// Package demo is a durable local simulation. It does not contact real components.
package demo

import (
	"context"

	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/release"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type Effects interface {
	DemoRead(context.Context, r.Scope, d.Operation, string) (string, error)
	DemoApply(context.Context, r.Scope, d.Operation, string) error
}
type Target struct{ effects Effects }

func New(e Effects) *Target { return &Target{e} }
func (t *Target) ReadBack(ctx context.Context, s r.Scope, o d.Operation, v r.Version, target string) (d.Receipt, error) {
	version, e := t.effects.DemoRead(ctx, s, o, target)
	receipt := d.Receipt{Target: target, Status: d.Unknown}
	if e != nil {
		return receipt, e
	}
	if version == "" {
		receipt.Status = d.NotApplied
	} else if version == v.ID {
		receipt.Status = d.Verified
		receipt.Evidence = "DEMO:" + o.ID + ":" + target + ":" + v.ID
	}
	return receipt, nil
}
func (t *Target) Apply(ctx context.Context, s r.Scope, o d.Operation, _ r.Version, target string) error {
	return t.effects.DemoApply(ctx, s, o, target)
}
