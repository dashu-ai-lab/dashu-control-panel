// Package authz 按 default: DENY 逐动作／逐对象验权，并隔离独立受众委托与历史回执。
// 本包不缓存判权结论、不扫描跨域目录，也不接受公开受理状态作为私有验权依据。
package authz

import (
	"context"
	"errors"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// 权威结论只有显式放行／拒绝／不可判定三种；未知结论一律收敛到不可判定。
type Decision string

const (
	DecisionAllow        Decision = "ALLOW"
	DecisionDeny         Decision = "DENY"
	DecisionUnavailable  Decision = "UNAVAILABLE"
	ActionReadHistory             = "history:read"
	ActionDiagnosticRead          = "diagnostic:read"
)

// Check 描述一次验权：服务／受众／动作来自目标契约元数据，对象与页码来自可信请求。
type Check struct {
	Service, Audience, Action, Object, Page string
	Write                                   bool
}

// Authority 由权限权威实现；Links 只返回该域该页已获权的链接，BFF 不做全量扫描。
type Authority interface {
	Decide(ctx context.Context, actor r.Actor, check Check) (Decision, error)
}

type LinkSource interface {
	Links(ctx context.Context, actor r.Actor, check Check) ([]string, error)
}

// Delegation 是独立受众的短期服务身份，公开 202 状态不构成委托。
type Delegation struct {
	Audience, Token, Environment string
	ExpiresAt                    time.Time
}

type Delegator interface {
	Delegate(ctx context.Context, actor r.Actor, audience string) (Delegation, error)
}

// Config 的受众、环境与委托上界由部署注入，不在代码中冻结 SLA。
type Config struct {
	Service, Audience, PrivateAudience, Environment string
	MaxDelegationLifetime                           time.Duration
	Authority                                       Authority
	Links                                           LinkSource
	Delegator                                       Delegator
	Now                                             func() time.Time
}

func (c Config) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

type Authorizer struct{ cfg Config }

func New(cfg Config) *Authorizer { return &Authorizer{cfg: cfg} }

// contextTrusted 先认服务／受众，再认动作，最后认可信租户与环境及对象范围。
func (a *Authorizer) contextTrusted(actor r.Actor, check Check) error {
	if actor.ID == "" || actor.Scope.Tenant == "" || actor.Scope.Environment == "" ||
		actor.Scope.Environment != a.cfg.Environment || check.Service == "" ||
		check.Service != a.cfg.Service || check.Audience != a.cfg.Audience ||
		check.Action == "" || check.Object == "" {
		return r.ErrForbidden
	}
	return nil
}

func (a *Authorizer) decide(ctx context.Context, actor r.Actor, check Check) (Decision, error) {
	if a.cfg.Authority == nil {
		return DecisionUnavailable, r.ErrAuthorizationUnavailable
	}
	decision, err := a.cfg.Authority.Decide(ctx, actor, check)
	if err != nil {
		return DecisionUnavailable, r.ErrAuthorizationUnavailable
	}
	if decision != DecisionAllow && decision != DecisionDeny {
		return DecisionUnavailable, r.ErrAuthorizationUnavailable
	}
	return decision, nil
}

// Authorize 每次都向权限权威在线判权；不确定返回 503002，拒绝或无动作返回 403001。
func (a *Authorizer) Authorize(ctx context.Context, actor r.Actor, check Check) error {
	if err := a.contextTrusted(actor, check); err != nil {
		return err
	}
	decision, err := a.decide(ctx, actor, check)
	if err != nil {
		return err
	}
	if decision != DecisionAllow {
		return r.ErrForbidden
	}
	return nil
}

// Private 让私有接口按自身受众重新验权，不接受公开通过状态或用户凭据充当服务身份。
func (a *Authorizer) Private(ctx context.Context, actor r.Actor, check Check,
	delegation Delegation) error {
	if delegation.Token == "" || delegation.Audience != a.cfg.PrivateAudience ||
		delegation.Environment != a.cfg.Environment ||
		!delegation.ExpiresAt.After(a.cfg.now()) ||
		a.cfg.MaxDelegationLifetime <= 0 ||
		delegation.ExpiresAt.Sub(a.cfg.now()) > a.cfg.MaxDelegationLifetime {
		return r.ErrInvalidCredential
	}
	if a.cfg.Delegator == nil {
		return r.ErrAuthorizationUnavailable
	}
	issued, err := a.cfg.Delegator.Delegate(ctx, actor, a.cfg.PrivateAudience)
	if err != nil || issued.Token != delegation.Token || issued.Audience != delegation.Audience {
		return r.ErrAuthorizationUnavailable
	}
	return a.Authorize(ctx, actor, check)
}

// History 以当前动作与当前可见性验权；历史回执只作为筛选键，不授予新动作。
func (a *Authorizer) History(ctx context.Context, actor r.Actor, object, receipt string) error {
	check := Check{Service: a.cfg.Service, Audience: a.cfg.Audience,
		Action: ActionReadHistory, Object: object, Page: receipt}
	return a.Authorize(ctx, actor, check)
}

// DiagnosticPage 逐域／逐对象／逐页验权后只转发获权链接，权威不可用不返回空列表。
func (a *Authorizer) DiagnosticPage(ctx context.Context, actor r.Actor,
	domain, page string) ([]string, error) {
	check := Check{Service: a.cfg.Service, Audience: a.cfg.Audience,
		Action: ActionDiagnosticRead, Object: domain, Page: page}
	if err := a.Authorize(ctx, actor, check); err != nil {
		return nil, err
	}
	if a.cfg.Links == nil {
		return nil, r.ErrAuthorizationUnavailable
	}
	links, err := a.cfg.Links.Links(ctx, actor, check)
	if err != nil || links == nil {
		return nil, r.ErrAuthorizationUnavailable
	}
	return links, nil
}

// IsUnavailable 供传输层区分权威不可判定与显式拒绝，避免伪造 403001 或空 items。
func IsUnavailable(err error) bool {
	return errors.Is(err, r.ErrAuthorizationUnavailable)
}
