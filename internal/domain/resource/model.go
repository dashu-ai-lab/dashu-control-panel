package resource

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 领域哨兵一律携带已登记六位码与可安全展示描述，不返回裸文案错误。
// 各哨兵仍是独立指针，层间可继续用 errors.Is 判定并保留可诊断原因链。
var (
	ErrInvalid     = specconst.Fail(specconst.CodeInvalidParameter, "", nil)
	ErrForbidden   = specconst.Fail(specconst.CodeForbidden, "", nil)
	ErrNotFound    = specconst.Fail(specconst.CodeNotFound, "", nil)
	ErrConflict    = specconst.Fail(specconst.CodeStateConflict, "", nil)
	ErrStale       = specconst.Fail(specconst.CodeStateConflict, "", nil)
	ErrIdempotency = specconst.Fail(specconst.CodeIdempotencyConflict, "", nil)

	// 适配器只在确认依赖或上游事实后返回已分类原因；裸错误不构成依赖证据。
	ErrDependencyUnavailable    = specconst.Fail(specconst.CodeDependencyUnavailable, "", nil)
	ErrDatabaseUnavailable      = specconst.Fail(specconst.CodeRequiredDatabaseDown, "", nil)
	ErrAuthorizationUnavailable = specconst.Fail(specconst.CodeAuthorizationDown, "", nil)
	ErrCapacityExhausted        = specconst.Fail(specconst.CodeCapacityExhausted, "", nil)
	ErrMissingCredential        = specconst.Fail(specconst.CodeUnauthenticated, "", nil)
	ErrInvalidCredential        = specconst.Fail(specconst.CodeUnauthenticated, "", nil)
	ErrExpiredCredential        = specconst.Fail(specconst.CodeExpiredCredential, "", nil)
	ErrUpstreamInvalidResponse  = specconst.Fail(specconst.CodeUpstreamInvalidResponse, "", nil)
	ErrUpstreamTimeout          = specconst.Fail(specconst.CodeUpstreamTimeout, "", nil)
)

// 技能、工具与标识长度上界集中登记，避免业务魔幻数字散落。
const (
	maxSkillNameLength        = 64
	maxSkillDescriptionLength = 300
	maxSkillBodyBytes         = 48 * 1024
	maxReadOnlyTools          = 64
	maxIdentityKeyLength      = 128
	maxIdentityNameLength     = 256
)

type Scope struct {
	Tenant      string
	Environment string
	Team        string
}

// VerifiedPrincipal 只表示认证结果，不由此推断业务角色或授权结论。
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
		return "", specconst.Wrap(specconst.CodeInternalError, err)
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
		if len(s.SkillName) > maxSkillNameLength || !skillPattern.MatchString(s.SkillName) ||
			strings.TrimSpace(s.SkillDescription) == "" ||
			len(s.SkillDescription) > maxSkillDescriptionLength ||
			strings.TrimSpace(s.SkillBody) == "" || len(s.SkillBody) > maxSkillBodyBytes ||
			s.Endpoint != "" || s.Discovery != "" || len(s.ReadOnlyTools) > 0 {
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
	if len(s.ReadOnlyTools) > maxReadOnlyTools {
		return ErrInvalid
	}
	for _, name := range s.ReadOnlyTools {
		if !toolPattern.MatchString(name) || seen[name] {
			return ErrInvalid
		}
		seen[name] = true
	}
	u, e := url.Parse(s.Endpoint)
	if e != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(s.Discovery != "fixed" && s.Discovery != "nacos") {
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
	if strings.TrimSpace(key) == "" || strings.TrimSpace(name) == "" ||
		len(key) > maxIdentityKeyLength || len(name) > maxIdentityNameLength {
		return ErrInvalid
	}
	return nil
}
