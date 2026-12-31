// 表驱动核对领域哨兵与领域拒绝路径都返回「登记码 + 安全描述」。
package resource_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

func TestSentinelErrorsCarryRegisteredCodeAndMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{"输入不合法", resource.ErrInvalid, specconst.CodeInvalidParameter},
		{"权限不足", resource.ErrForbidden, specconst.CodeForbidden},
		{"对象不可见", resource.ErrNotFound, specconst.CodeNotFound},
		{"状态冲突", resource.ErrConflict, specconst.CodeStateConflict},
		{"版本过旧", resource.ErrStale, specconst.CodeStateConflict},
		{"幂等键冲突", resource.ErrIdempotency, specconst.CodeIdempotencyConflict},
		{"必需依赖不可用", resource.ErrDependencyUnavailable, specconst.CodeDependencyUnavailable},
		{"数据库确认不可用", resource.ErrDatabaseUnavailable, specconst.CodeRequiredDatabaseDown},
		{"授权依赖不可用", resource.ErrAuthorizationUnavailable, specconst.CodeAuthorizationDown},
		{"凭据缺失", resource.ErrMissingCredential, specconst.CodeUnauthenticated},
		{"凭据无效", resource.ErrInvalidCredential, specconst.CodeUnauthenticated},
		{"凭据过期", resource.ErrExpiredCredential, specconst.CodeExpiredCredential},
		{"上游坏响应", resource.ErrUpstreamInvalidResponse, specconst.CodeUpstreamInvalidResponse},
		{"上游超时", resource.ErrUpstreamTimeout, specconst.CodeUpstreamTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, message, ok := specconst.CodeOf(tc.err)
			if !ok || code != tc.code || message != specconst.RegisteredCodes()[tc.code] {
				t.Fatal("领域哨兵未携带登记码与描述", tc.err, code, message, ok)
			}
			if !strings.Contains(tc.err.Error(), strconv.Itoa(code)) ||
				!strings.Contains(tc.err.Error(), message) ||
				specconst.StatusOf(code) != code/specconst.StatusScale {
				t.Fatal("错误文本或状态等式不符", tc.err)
			}
			wrapped := fmt.Errorf("领域拒绝: %w", tc.err)
			if !errors.Is(wrapped, tc.err) {
				t.Fatal("原因链未保留", wrapped)
			}
			wrappedCode, _, wrappedOK := specconst.CodeOf(wrapped)
			if !wrappedOK || wrappedCode != tc.code {
				t.Fatal("包装后登记码丢失", wrapped)
			}
		})
	}
}

func TestDomainRejectionsReturnCodedErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{"标识过长", resource.ValidateIdentity(strings.Repeat("a", 129), "name"),
			specconst.CodeInvalidParameter},
		{"角色不匹配", (resource.Actor{}).Require("owner"), specconst.CodeForbidden},
		{"规格不合法", (resource.Spec{}).Validate(), specconst.CodeInvalidParameter},
		{"版本状态冲突", func() error {
			_, err := (resource.Version{}).Edit(0, resource.Spec{})
			return err
		}(), specconst.CodeStateConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, message, ok := specconst.CodeOf(tc.err)
			if !ok || code != tc.code || message == "" ||
				!strings.Contains(tc.err.Error(), strconv.Itoa(code)) {
				t.Fatal("领域拒绝路径返回了无码错误", tc.err)
			}
		})
	}
}
