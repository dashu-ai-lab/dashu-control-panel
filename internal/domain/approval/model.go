package approval

import (
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type Approval struct {
	ID         string         `json:"id"`
	ResourceID string         `json:"resource_id"`
	VersionID  string         `json:"version_id"`
	Requester  string         `json:"requester_id"`
	Decider    string         `json:"decider_id"`
	Stage      resource.Stage `json:"stage"`
	Reason     string         `json:"reason"`
	ExpiresAt  time.Time      `json:"expires_at"`
	Revision   int            `json:"revision"`
}

func (a Approval) Decide(actor resource.Actor, revision int, decision, reason string, now time.Time) (Approval, error) {
	if a.Stage != resource.InReview {
		return a, resource.ErrConflict
	}
	if a.Revision != revision {
		return a, resource.ErrStale
	}
	if !now.Before(a.ExpiresAt) {
		return a, resource.ErrConflict
	}
	switch decision {
	case "approve", "return":
		if actor.Require("reviewer") != nil || actor.ID == a.Requester {
			return a, resource.ErrForbidden
		}
		if decision == "approve" {
			a.Stage = resource.Approved
		} else {
			if reason == "" {
				return a, resource.ErrInvalid
			}
			a.Stage = resource.Returned
		}
	case "withdraw":
		if actor.Require("owner") != nil || actor.ID != a.Requester {
			return a, resource.ErrForbidden
		}
		a.Stage = resource.Withdrawn
	default:
		return a, resource.ErrInvalid
	}
	a.Decider = actor.ID
	a.Reason = reason
	a.Revision++
	return a, nil
}
func (a Approval) ValidFor(v resource.Version, now time.Time) bool {
	return a.Stage == resource.Approved && v.Stage == resource.Approved && a.ResourceID == v.ResourceID && a.VersionID == v.ID && now.Before(a.ExpiresAt)
}
