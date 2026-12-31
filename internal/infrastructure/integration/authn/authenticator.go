// Package authn 构造桌面 Bearer 与 Web Cookie 两条独立分支的可信上下文。
// 本包只做凭据核验与主体映射，不注册候选路由、不缓存授权结论。
package authn

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 两条分支的请求头、Cookie 名称与 Bearer 前缀集中登记。
const (
	CookieBrowser       = "__Host-dashu_web_browser"
	HeaderWebContext    = "X-Web-Context"
	HeaderOrigin        = "Origin"
	HeaderCSRF          = "X-CSRF-Token"
	HeaderAuthorization = "Authorization"
	BearerPrefix        = "Bearer "
)

// Principal 只由已核验凭据与可信身份权威给出，客户端声明字段一律不参与构造。
type Principal struct {
	EmployeeID, TenantID, EnvironmentRef, DeviceID string
	Audience, ProjectID, Grant                     string
	ExpiresAt                                      time.Time
}

// Verifier 核验桌面访问令牌；BrowserVerifier 核验浏览器关联与当前 CSRF。
type Verifier interface {
	Verify(ctx context.Context, token string) (Principal, error)
}

type BrowserVerifier interface {
	VerifyBrowser(ctx context.Context, cookie, csrf string) (Principal, error)
}

// Config 保存入口处的受众、环境与页面上下文期望值，不包含客户端可声明的字段。
type Config struct {
	Audience, Environment, WebContext, Origin string
	Verifier                                  Verifier
	BrowserVerifier                           BrowserVerifier
	Now                                       func() time.Time
}

func (c Config) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// 可信主体必须齐备且受众／环境绑定一致；否则不构造上下文，也不推断默认值。
func (c Config) trusted(p Principal) error {
	if p.EmployeeID == "" || p.TenantID == "" || p.EnvironmentRef == "" || p.DeviceID == "" ||
		p.Audience != c.Audience || p.EnvironmentRef != c.Environment {
		return r.ErrInvalidCredential
	}
	if !p.ExpiresAt.After(c.now()) {
		return r.ErrExpiredCredential
	}
	return nil
}

func actor(p Principal) r.Actor {
	return r.Actor{ID: p.EmployeeID, Role: p.Grant,
		Scope: r.Scope{Tenant: p.TenantID, Environment: p.EnvironmentRef, Team: p.ProjectID}}
}

// Desktop 只接受 Authorization: Bearer；/environment 例外由路由层的 public 标记实现。
type Desktop struct{ cfg Config }

func NewDesktop(cfg Config) *Desktop { return &Desktop{cfg: cfg} }

// Authenticate 返回已核验主体；自报 user_id／角色／租户／追踪头一概不读取。
func (a *Desktop) Authenticate(q *http.Request) (r.Actor, error) {
	if q.Header.Get(HeaderWebContext) != "" {
		return r.Actor{}, r.ErrInvalidCredential
	}
	if _, err := q.Cookie(CookieBrowser); err == nil {
		return r.Actor{}, r.ErrInvalidCredential
	}
	values := q.Header.Values(HeaderAuthorization)
	if len(values) == 0 {
		return r.Actor{}, r.ErrMissingCredential
	}
	if len(values) != 1 || !strings.HasPrefix(values[0], BearerPrefix) {
		return r.Actor{}, r.ErrInvalidCredential
	}
	token := strings.TrimPrefix(values[0], BearerPrefix)
	if token == "" || strings.TrimSpace(token) != token || strings.ContainsAny(token, " \t") {
		return r.Actor{}, r.ErrInvalidCredential
	}
	if a.cfg.Verifier == nil {
		return r.Actor{}, r.ErrAuthorizationUnavailable
	}
	p, err := a.cfg.Verifier.Verify(q.Context(), token)
	if err != nil {
		if errors.Is(err, r.ErrExpiredCredential) || errors.Is(err, r.ErrAuthorizationUnavailable) {
			return r.Actor{}, err
		}
		return r.Actor{}, r.ErrInvalidCredential
	}
	if err := a.cfg.trusted(p); err != nil {
		return r.Actor{}, err
	}
	return actor(p), nil
}

// Web 是未冻结的候选分支，只提供独立的 Cookie 关联校验，不注册任何路由。
type Web struct{ cfg Config }

func NewWeb(cfg Config) *Web { return &Web{cfg: cfg} }

// Authenticate 拒绝混用 Bearer，逐项核验页面上下文、精确 Origin、Cookie 与当前 CSRF。
func (a *Web) Authenticate(q *http.Request) (r.Actor, error) {
	if q.Header.Get(HeaderAuthorization) != "" {
		return r.Actor{}, r.ErrInvalidCredential
	}
	page := q.Header.Get(HeaderWebContext)
	if page == "" {
		return r.Actor{}, specconst.Fail(specconst.CodeMissingParameter, "", nil)
	}
	if page != a.cfg.WebContext || q.Header.Get(HeaderOrigin) != a.cfg.Origin {
		return r.Actor{}, specconst.Fail(specconst.CodeInvalidParameter, "", nil)
	}
	cookie, err := q.Cookie(CookieBrowser)
	if err != nil || cookie.Value == "" {
		return r.Actor{}, r.ErrMissingCredential
	}
	csrf := q.Header.Get(HeaderCSRF)
	if csrf == "" {
		return r.Actor{}, specconst.Fail(specconst.CodeMissingParameter, "", nil)
	}
	if a.cfg.BrowserVerifier == nil {
		return r.Actor{}, r.ErrAuthorizationUnavailable
	}
	p, err := a.cfg.BrowserVerifier.VerifyBrowser(q.Context(), cookie.Value, csrf)
	if err != nil {
		if errors.Is(err, r.ErrExpiredCredential) || errors.Is(err, r.ErrAuthorizationUnavailable) {
			return r.Actor{}, err
		}
		return r.Actor{}, specconst.Fail(specconst.CodeStateConflict, "", nil)
	}
	if err := a.cfg.trusted(p); err != nil {
		return r.Actor{}, err
	}
	return actor(p), nil
}
