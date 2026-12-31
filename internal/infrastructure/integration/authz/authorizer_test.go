// 表驱动核对 default: DENY、权威不可用语义、独立受众委托、当前授权与逐页验权。
package authz_test

import (
	"context"
	"errors"
	"testing"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/infrastructure/integration/authz"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

var fixed = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

var trustedActor = r.Actor{ID: "employee-1", Role: "owner",
	Scope: r.Scope{Tenant: "tenant-a", Environment: "test", Team: "project-a"}}

type authority struct {
	decision  authz.Decision
	err       error
	grants    map[string]bool
	calls     int
	lastCheck authz.Check
}

func (a *authority) Decide(_ context.Context, _ r.Actor, check authz.Check) (authz.Decision, error) {
	a.calls++
	a.lastCheck = check
	if a.err != nil {
		return authz.DecisionUnavailable, a.err
	}
	if a.grants != nil {
		if a.grants[check.Action] {
			return authz.DecisionAllow, nil
		}
		return authz.DecisionDeny, nil
	}
	return a.decision, nil
}

type linkSource struct {
	out []string
	err error
}

func (l linkSource) Links(_ context.Context, _ r.Actor, _ authz.Check) ([]string, error) {
	return l.out, l.err
}

type delegator struct {
	delegation authz.Delegation
	err        error
}

func (d delegator) Delegate(_ context.Context, _ r.Actor, _ string) (authz.Delegation, error) {
	return d.delegation, d.err
}

func config(a authz.Authority, l authz.LinkSource, d authz.Delegator) authz.Config {
	return authz.Config{
		Service: "control-plane", Audience: "control-plane-api",
		PrivateAudience: "governance-diagnostics", Environment: "test",
		MaxDelegationLifetime: 5 * time.Minute, Authority: a, Links: l, Delegator: d,
		Now: func() time.Time { return fixed },
	}
}

func check(action string) authz.Check {
	return authz.Check{Service: "control-plane", Audience: "control-plane-api",
		Action: action, Object: "resource-1"}
}

func validDelegation() authz.Delegation {
	return authz.Delegation{Audience: "governance-diagnostics", Token: "short-lived-service-token",
		Environment: "test", ExpiresAt: fixed.Add(time.Minute)}
}

func codeOf(err error) int {
	if err == nil {
		return 0
	}
	code, _, ok := specconst.CodeOf(err)
	if !ok {
		return 0
	}
	return code
}

func TestDefaultDenyAndAuthoritySemantics(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    authz.Authority
		c    authz.Check
		code int
	}{
		{"显式放行", &authority{decision: authz.DecisionAllow}, check("resource:read"), 0},
		{"显式拒绝", &authority{decision: authz.DecisionDeny}, check("resource:write"),
			specconst.CodeForbidden},
		{"权威报错", &authority{err: errors.New("down")}, check("resource:read"),
			specconst.CodeAuthorizationDown},
		{"权威缺失", nil, check("resource:read"), specconst.CodeAuthorizationDown},
		{"结论不确定", &authority{decision: "UNKNOWN"}, check("resource:read"),
			specconst.CodeAuthorizationDown},
		{"缺动作", &authority{decision: authz.DecisionAllow},
			func() authz.Check { c := check(""); return c }(), specconst.CodeForbidden},
		{"服务不符", &authority{decision: authz.DecisionAllow},
			func() authz.Check { c := check("resource:read"); c.Service = "other"; return c }(),
			specconst.CodeForbidden},
		{"受众不符", &authority{decision: authz.DecisionAllow},
			func() authz.Check { c := check("resource:read"); c.Audience = "other"; return c }(),
			specconst.CodeForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := authz.New(config(tc.a, nil, nil)).Authorize(context.Background(), trustedActor, tc.c)
			if codeOf(err) != tc.code {
				t.Fatal("验权结论不符", codeOf(err), tc.code, err)
			}
			if authz.IsUnavailable(err) != (tc.code == specconst.CodeAuthorizationDown) {
				t.Fatal("权威不可用语义不符", err)
			}
		})
	}
}

func TestContextIsNeverInferredFromMissingTrustedFields(t *testing.T) {
	for _, tc := range []struct {
		name  string
		actor r.Actor
	}{
		{"缺可信员工", r.Actor{Scope: trustedActor.Scope}},
		{"缺可信租户", func() r.Actor {
			a := trustedActor
			a.Scope.Tenant = ""
			return a
		}()},
		{"跨环境主体", func() r.Actor {
			a := trustedActor
			a.Scope.Environment = "production"
			return a
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := authz.New(config(&authority{decision: authz.DecisionAllow}, nil, nil)).
				Authorize(context.Background(), tc.actor, check("resource:read"))
			if codeOf(err) != specconst.CodeForbidden {
				t.Fatal("缺可信上下文未按 default DENY 拒绝", codeOf(err))
			}
		})
	}
}

func TestReadDoesNotInheritWriteAndDecisionIsNotCached(t *testing.T) {
	a := &authority{grants: map[string]bool{"resource:read": true}}
	authorizer := authz.New(config(a, nil, nil))
	read := check("resource:read")
	write := check("resource:write")
	write.Write = true
	if err := authorizer.Authorize(context.Background(), trustedActor, read); err != nil {
		t.Fatal("读权限未被显式授予", err)
	}
	err := authorizer.Authorize(context.Background(), trustedActor, write)
	if codeOf(err) != specconst.CodeForbidden {
		t.Fatal("读权限不应继承写权限", codeOf(err))
	}
	before := a.calls
	if err := authorizer.Authorize(context.Background(), trustedActor, read); err != nil || a.calls != before+1 {
		t.Fatal("判权结论被缓存或未在线复核", err, a.calls, before)
	}
	a.grants["resource:read"] = false
	err = authorizer.Authorize(context.Background(), trustedActor, read)
	if codeOf(err) != specconst.CodeForbidden {
		t.Fatal("撤权后旧结论仍授予许可", codeOf(err))
	}
}

func TestPrivateDelegationRejectsPublicAcceptance(t *testing.T) {
	for _, tc := range []struct {
		name       string
		delegation authz.Delegation
		delegator  authz.Delegator
		code       int
	}{
		{"公开 202 受理状态不构成委托", authz.Delegation{}, nil, specconst.CodeUnauthenticated},
		{"受众错配", func() authz.Delegation {
			d := validDelegation()
			d.Audience = "control-plane-api"
			return d
		}(), nil, specconst.CodeUnauthenticated},
		{"委托过期", func() authz.Delegation {
			d := validDelegation()
			d.ExpiresAt = fixed.Add(-time.Minute)
			return d
		}(), nil, specconst.CodeUnauthenticated},
		{"超出短期上界", func() authz.Delegation {
			d := validDelegation()
			d.ExpiresAt = fixed.Add(time.Hour)
			return d
		}(), nil, specconst.CodeUnauthenticated},
		{"委托源不可用", validDelegation(), nil, specconst.CodeAuthorizationDown},
		{"委托与权威签发不一致", validDelegation(),
			delegator{delegation: authz.Delegation{Audience: "governance-diagnostics",
				Token: "another"}}, specconst.CodeAuthorizationDown},
		{"独立受众有效委托", validDelegation(),
			delegator{delegation: validDelegation()}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &authority{decision: authz.DecisionAllow}
			cfg := config(a, nil, tc.delegator)
			if tc.name == "委托源不可用" {
				cfg.Delegator = delegator{err: errors.New("identity down")}
			}
			err := authz.New(cfg).Private(context.Background(), trustedActor,
				check("diagnostic:read"), tc.delegation)
			if codeOf(err) != tc.code {
				t.Fatal("私有接口验权不符", codeOf(err), tc.code, err)
			}
			if tc.code == 0 && a.calls != 1 {
				t.Fatal("私有接口未重新逐动作验权", a.calls)
			}
		})
	}
}

func TestHistoryUsesCurrentAuthorizationOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    authz.Authority
		code int
	}{
		{"撤权后旧回执不授予新许可", &authority{decision: authz.DecisionDeny},
			specconst.CodeForbidden},
		{"权威不可判定不返回空历史", &authority{err: errors.New("down")},
			specconst.CodeAuthorizationDown},
		{"当前可见性允许只读历史", &authority{decision: authz.DecisionAllow}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := authz.New(config(tc.a, nil, nil)).History(context.Background(),
				trustedActor, "resource-1", "old-operation-receipt")
			if codeOf(err) != tc.code {
				t.Fatal("历史回执验权不符", codeOf(err), tc.code, err)
			}
			if typed, ok := tc.a.(*authority); ok && typed.calls == 1 {
				if typed.lastCheck.Action != authz.ActionReadHistory ||
					typed.lastCheck.Page != "old-operation-receipt" {
					t.Fatal("回执未被当作当前动作的筛选键", typed.lastCheck)
				}
			}
		})
	}
}

func TestDiagnosticPageRequiresPerPageAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    authz.Authority
		l    authz.LinkSource
		code int
		want int
	}{
		{"该页未获权", &authority{decision: authz.DecisionDeny},
			linkSource{out: []string{"link"}}, specconst.CodeForbidden, 0},
		{"权威不可判定不伪造空列表", &authority{err: errors.New("down")},
			linkSource{out: []string{}}, specconst.CodeAuthorizationDown, 0},
		{"链接源不可用", &authority{decision: authz.DecisionAllow},
			linkSource{err: errors.New("down")}, specconst.CodeAuthorizationDown, 0},
		{"逐页只转发获权链接", &authority{decision: authz.DecisionAllow},
			linkSource{out: []string{"link-a", "link-b"}}, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			links, err := authz.New(config(tc.a, tc.l, nil)).DiagnosticPage(
				context.Background(), trustedActor, "domain-a", "page-2")
			if codeOf(err) != tc.code || len(links) != tc.want {
				t.Fatal("逐页验权不符", codeOf(err), links, err)
			}
			if typed, ok := tc.a.(*authority); ok && typed.calls == 1 {
				if typed.lastCheck.Action != authz.ActionDiagnosticRead ||
					typed.lastCheck.Object != "domain-a" || typed.lastCheck.Page != "page-2" {
					t.Fatal("未按逐域／逐对象／逐页验权", typed.lastCheck)
				}
			}
		})
	}
}
