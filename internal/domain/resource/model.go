package resource

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalid     = errors.New("invalid input")
	ErrForbidden   = errors.New("forbidden")
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("state conflict")
	ErrStale       = errors.New("stale version")
	ErrIdempotency = errors.New("idempotency conflict")

	// Infrastructure adapters return a classified cause only after identifying
	// the dependency or upstream failure. Raw errors are not dependency evidence.
	ErrDependencyUnavailable    = errors.New("required dependency unavailable")
	ErrDatabaseUnavailable      = errors.New("database unavailable")
	ErrAuthorizationUnavailable = errors.New("authorization dependency unavailable")
	ErrMissingCredential        = errors.New("bearer credential missing")
	ErrInvalidCredential        = errors.New("bearer credential rejected")
	ErrExpiredCredential        = errors.New("bearer credential confirmed expired")
	ErrUpstreamInvalidResponse  = errors.New("invalid upstream response")
	ErrUpstreamTimeout          = errors.New("upstream response timed out")
)

type Scope struct {
	Tenant      string
	Environment string
	Team        string
}

// VerifiedPrincipal is authentication only; no business role or grant is inferred.
type VerifiedPrincipal struct {
	EmployeeID     string    `json:"employee_id"`
	TenantID       string    `json:"tenant_id"`
	EnvironmentRef string    `json:"environment_ref"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type Actor struct {
	Scope Scope
	ID    string
	Role  string
}

func (a Actor) Require(role string) error {
	if a.ID == "" || a.Scope.Tenant == "" || a.Scope.Environment == "" || a.Scope.Team == "" || a.Role != role {
		return ErrForbidden
	}
	return nil
}
func NewID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type Kind string

const (
	MCP     Kind = "MCP"
	Skill   Kind = "SKILL"
	Service Kind = "SERVICE"
	Code    Kind = "CODE"
)

type Stage string

const (
	Draft     Stage = "DRAFT"
	InReview  Stage = "IN_REVIEW"
	Approved  Stage = "APPROVED"
	Returned  Stage = "RETURNED"
	Withdrawn Stage = "WITHDRAWN"
)

type Spec struct {
	Endpoint         string   `json:"endpoint,omitempty"`
	Discovery        string   `json:"discovery,omitempty"`
	ReadOnlyTools    []string `json:"read_only_tools,omitempty"`
	SkillName        string   `json:"skill_name,omitempty"`
	SkillDescription string   `json:"skill_description,omitempty"`
	SkillBody        string   `json:"skill_body,omitempty"`
}

var skillPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var toolPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (s Spec) ValidateFor(kind Kind) error {
	if kind == Skill {
		if len(s.SkillName) > 64 || !skillPattern.MatchString(s.SkillName) || strings.TrimSpace(s.SkillDescription) == "" || len(s.SkillDescription) > 300 || strings.TrimSpace(s.SkillBody) == "" || len(s.SkillBody) > 48*1024 || s.Endpoint != "" || s.Discovery != "" || len(s.ReadOnlyTools) > 0 {
			return ErrInvalid
		}
		return nil
	}
	if kind != MCP || s.SkillName != "" || s.SkillDescription != "" || s.SkillBody != "" {
		return ErrInvalid
	}
	return s.Validate()
}
func (s Spec) Validate() error {
	if s.SkillName != "" {
		return s.ValidateFor(Skill)
	}
	if s.SkillDescription != "" || s.SkillBody != "" {
		return ErrInvalid
	}
	seen := map[string]bool{}
	if len(s.ReadOnlyTools) > 64 {
		return ErrInvalid
	}
	for _, name := range s.ReadOnlyTools {
		if !toolPattern.MatchString(name) || seen[name] {
			return ErrInvalid
		}
		seen[name] = true
	}
	u, e := url.Parse(s.Endpoint)
	if e != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (s.Discovery != "fixed" && s.Discovery != "nacos") {
		return ErrInvalid
	}
	return nil
}

type Resource struct {
	ID              string    `json:"id"`
	Kind            Kind      `json:"kind"`
	Key             string    `json:"key"`
	Name            string    `json:"name"`
	Owner           string    `json:"owner_id"`
	ActiveVersionID string    `json:"active_version_id"`
	CreatedAt       time.Time `json:"created_at"`
}
type Version struct {
	ID         string `json:"id"`
	ResourceID string `json:"resource_id"`
	Number     int    `json:"number"`
	BaseID     string `json:"base_version_id"`
	Revision   int    `json:"revision"`
	Stage      Stage  `json:"stage"`
	Spec       Spec   `json:"spec"`
}

func (v Version) Edit(revision int, spec Spec) (Version, error) {
	if v.Stage != Draft {
		return v, ErrConflict
	}
	if v.Revision != revision {
		return v, ErrStale
	}
	if err := spec.Validate(); err != nil {
		return v, err
	}
	v.Spec = spec
	v.Revision++
	return v, nil
}
func (v Version) Submit(revision int) (Version, error) {
	if v.Stage != Draft {
		return v, ErrConflict
	}
	if v.Revision != revision {
		return v, ErrStale
	}
	if err := v.Spec.Validate(); err != nil {
		return v, err
	}
	v.Stage = InReview
	v.Revision++
	return v, nil
}
func (v Version) Decide(stage Stage) (Version, error) {
	if v.Stage != InReview || (stage != Approved && stage != Returned && stage != Withdrawn) {
		return v, ErrConflict
	}
	v.Stage = stage
	v.Revision++
	return v, nil
}
func ValidateIdentity(key, name string) error {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(name) == "" || len(key) > 128 || len(name) > 256 {
		return ErrInvalid
	}
	return nil
}
