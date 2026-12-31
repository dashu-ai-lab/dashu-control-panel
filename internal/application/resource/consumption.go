package resource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	d "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type GrantInput struct {
	VersionID  string `json:"version_id"`
	EmployeeID string `json:"employee_id"`
	Hours      int    `json:"hours"`
	Reason     string `json:"reason"`
}
type Grant struct {
	ID         string    `json:"id"`
	ResourceID string    `json:"resource_id"`
	VersionID  string    `json:"version_id"`
	EmployeeID string    `json:"employee_id"`
	ExpiresAt  time.Time `json:"expires_at"`
}
type Available struct {
	Grant    Grant
	Resource d.Resource
	Version  d.Version
}
type ConsumptionTx interface {
	Resource(context.Context, d.Scope, string) (d.Resource, error)
	Version(context.Context, d.Scope, string, string) (d.Version, error)
	InsertGrant(context.Context, d.Actor, Grant) error
	RevokeGrant(context.Context, d.Actor, string, string) error
	Available(context.Context, d.Actor) ([]Available, error)
	InsertLease(context.Context, string, string, string, time.Time) error
	Lease(context.Context, string, string) (Available, d.Actor, error)
	Audit(context.Context, d.Actor, string, string) error
}
type ConsumptionStore interface {
	WithinConsumption(context.Context, func(ConsumptionTx) error) error
}
type Consumption struct{ store ConsumptionStore }

func NewConsumption(s ConsumptionStore) *Consumption { return &Consumption{s} }
func (s *Consumption) Grant(ctx context.Context, a d.Actor, id string, in GrantInput) (out Grant, err error) {
	if err = a.Require("owner"); err != nil {
		return
	}
	if in.Hours < 1 || in.Hours > 168 || len(in.EmployeeID) > 128 || strings.TrimSpace(in.EmployeeID) == "" || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 512 {
		return out, d.ErrInvalid
	}
	err = s.store.WithinConsumption(ctx, func(tx ConsumptionTx) error {
		r, e := tx.Resource(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		if r.Owner != a.ID {
			return d.ErrForbidden
		}
		if r.ActiveVersionID != in.VersionID || in.VersionID == "" {
			return d.ErrConflict
		}
		v, e := tx.Version(ctx, a.Scope, id, in.VersionID)
		if e != nil {
			return e
		}
		if !usable(r, v) {
			return d.ErrConflict
		}
		gid, e := d.NewID()
		if e != nil {
			return e
		}
		out = Grant{gid, id, v.ID, in.EmployeeID, time.Now().UTC().Add(time.Duration(in.Hours) * time.Hour)}
		if e = tx.InsertGrant(ctx, a, out); e != nil {
			return e
		}
		return tx.Audit(ctx, a, "grant.created", gid)
	})
	return
}
func (s *Consumption) Revoke(ctx context.Context, a d.Actor, id, gid string) error {
	if e := a.Require("owner"); e != nil {
		return e
	}
	return s.store.WithinConsumption(ctx, func(tx ConsumptionTx) error {
		r, e := tx.Resource(ctx, a.Scope, id)
		if e != nil {
			return e
		}
		if r.Owner != a.ID {
			return d.ErrForbidden
		}
		if e = tx.RevokeGrant(ctx, a, id, gid); e != nil {
			return e
		}
		return tx.Audit(ctx, a, "grant.revoked", gid)
	})
}

// The local-demo adapter only consumes versioned text skills and explicitly declared read-only loopback MCP tools.
func usable(r d.Resource, v d.Version) bool {
	if r.ActiveVersionID != v.ID || v.Stage != d.Approved || v.Spec.ValidateFor(r.Kind) != nil {
		return false
	}
	if r.Kind == d.Skill {
		return true
	}
	if r.Kind != d.MCP || v.Spec.Discovery != "fixed" || len(v.Spec.ReadOnlyTools) == 0 {
		return false
	}
	u, e := url.Parse(v.Spec.Endpoint)
	return e == nil && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1") && u.Port() != "" && u.Port() != "8081"
}

type CatalogItem struct {
	ID          string   `json:"id"`
	ResourceID  string   `json:"resource_id"`
	VersionID   string   `json:"version_id"`
	Kind        d.Kind   `json:"kind"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Tools       []string `json:"tools,omitempty"`
}

func item(x Available) CatalogItem {
	label := x.Resource.Name
	description := "已发布只读 MCP"
	if x.Resource.Kind == d.Skill {
		label = x.Version.Spec.SkillName
		description = x.Version.Spec.SkillDescription
	}
	return CatalogItem{"enterprise:" + x.Grant.ID, x.Resource.ID, x.Version.ID, x.Resource.Kind, label, description, x.Version.Spec.ReadOnlyTools}
}
func (s *Consumption) Catalog(ctx context.Context, a d.Actor) (out []CatalogItem, err error) {
	out = []CatalogItem{}
	if e := a.Require("employee"); e != nil {
		return out, e
	}
	err = s.store.WithinConsumption(ctx, func(tx ConsumptionTx) error {
		xs, e := tx.Available(ctx, a)
		if e != nil {
			return e
		}
		now := time.Now()
		for _, x := range xs {
			if now.Before(x.Grant.ExpiresAt) && usable(x.Resource, x.Version) {
				out = append(out, item(x))
			}
		}
		return nil
	})
	return
}

type ContextInput struct {
	IDs        []string `json:"ids"`
	HistoryIDs []string `json:"history_ids"`
}
type ContextItem struct {
	CatalogItem
	Contents string `json:"contents,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Lease    string `json:"lease,omitempty"`
}
type ExecutionContext struct {
	ID        string        `json:"context_id"`
	ExpiresAt time.Time     `json:"expires_at"`
	Items     []ContextItem `json:"items"`
}

func hash(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func (s *Consumption) Context(ctx context.Context, a d.Actor, in ContextInput) (out ExecutionContext, err error) {
	if err = a.Require("employee"); err != nil {
		return
	}
	if len(in.IDs)+len(in.HistoryIDs) < 1 || len(in.IDs) > 32 || len(in.HistoryIDs) > 128 {
		return out, d.ErrInvalid
	}
	out.ID, err = d.NewID()
	if err != nil {
		return
	}
	out.ExpiresAt = time.Now().UTC().Add(3 * time.Minute)
	out.Items = []ContextItem{}
	err = s.store.WithinConsumption(ctx, func(tx ConsumptionTx) error {
		xs, e := tx.Available(ctx, a)
		if e != nil {
			return e
		}
		byID := map[string]Available{}
		now := time.Now()
		for _, x := range xs {
			if now.Before(x.Grant.ExpiresAt) && usable(x.Resource, x.Version) {
				byID[item(x).ID] = x
			}
		}
		for _, id := range in.HistoryIDs {
			if _, ok := byID[id]; !ok {
				return d.ErrForbidden
			}
		}
		seen := map[string]bool{}
		for _, id := range in.IDs {
			if seen[id] {
				return d.ErrInvalid
			}
			seen[id] = true
			x, ok := byID[id]
			if !ok {
				return d.ErrForbidden
			}
			if x.Grant.ExpiresAt.Before(out.ExpiresAt) {
				out.ExpiresAt = x.Grant.ExpiresAt
			}
			ci := ContextItem{CatalogItem: item(x)}
			if x.Resource.Kind == d.Skill {
				// JSON-quoted YAML scalar values keep metadata from altering the frontmatter structure.
				q, _ := json.Marshal(x.Version.Spec.SkillDescription)
				ci.Contents = "---\nname: " + x.Version.Spec.SkillName + "\ndescription: " + string(q) + "\n---\n" + x.Version.Spec.SkillBody
				ci.Digest = hash(ci.Contents)
			} else {
				token, e := d.NewID()
				if e != nil {
					return e
				}
				ci.Lease = token
			}
			out.Items = append(out.Items, ci)
		}
		for _, ci := range out.Items {
			if ci.Lease != "" {
				if e := tx.InsertLease(ctx, hash(ci.Lease), byID[ci.ID].Grant.ID, out.ID, out.ExpiresAt); e != nil {
					return e
				}
			}
		}
		return tx.Audit(ctx, a, "context.issued", out.ID)
	})
	return
}
func (s *Consumption) AuthorizeMCP(ctx context.Context, token, resourceID, tool string) (out d.Spec, err error) {
	if len(token) != 32 {
		return out, d.ErrForbidden
	}
	err = s.store.WithinConsumption(ctx, func(tx ConsumptionTx) error {
		x, a, e := tx.Lease(ctx, hash(token), resourceID)
		if e != nil {
			if errors.Is(e, d.ErrNotFound) || errors.Is(e, d.ErrForbidden) {
				return d.ErrForbidden
			}
			// Fail closed without turning an unavailable authority into an ACL denial.
			return e
		}
		if !time.Now().Before(x.Grant.ExpiresAt) || !usable(x.Resource, x.Version) || x.Resource.Kind != d.MCP {
			return d.ErrForbidden
		}
		if tool != "" {
			allowed := false
			for _, t := range x.Version.Spec.ReadOnlyTools {
				if t == tool {
					allowed = true
				}
			}
			if !allowed {
				return d.ErrForbidden
			}
			if e = tx.Audit(ctx, a, "mcp.call.authorized", x.Resource.ID+":"+tool); e != nil {
				return e
			}
		}
		out = x.Version.Spec
		return nil
	})
	return
}
