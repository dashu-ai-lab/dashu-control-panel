// 表驱动复验目标归属端口表：规模口径、部署单元、企业标记、废弃项与私有入口守卫。
package target_test

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/application/target"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 归属口径与正式目录状态数量集中登记，避免测试内散落魔幻数字。
const (
	ownershipSingle  = 115
	ownershipShared  = 5
	ownershipUnits   = 12
	ownershipMarkers = 3
	gapStatus        = 97
	verifyStatus     = 24
	deprecatedName   = "listPipelineCandidates"
	publicPrefix     = "/api/v2/"
	privatePrefix    = "/internal/v1/"
	enterprisePrefix = "enterprise:"
)

// loadOwnership 统一装载归属表与目录，任何装载失败直接终止子测试。
func loadOwnership(t *testing.T) (*target.Ownership, *target.Catalog) {
	t.Helper()
	o, err := target.LoadOwnership()
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := target.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return o, catalog
}

// assertOwnershipCode 要求异常同时带登记码与安全描述，且码与 HTTP 状态等式一致。
func assertOwnershipCode(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatal("异常未被拒绝")
	}
	code, message, ok := specconst.CodeOf(err)
	var coded *specconst.CodedError
	if !ok || code != want || message == "" || !strings.Contains(err.Error(), strconv.Itoa(want)) ||
		!errors.As(err, &coded) || coded.Status() != specconst.StatusOf(code) {
		t.Fatal("异常缺少登记码、描述或状态等式", err)
	}
}

// TestOwnershipTableAlignsWithTwelveCoreUnits 复验 115/5/12 口径与正式目录同源。
func TestOwnershipTableAlignsWithTwelveCoreUnits(t *testing.T) {
	o, catalog := loadOwnership(t)
	units, markers := o.DeploymentUnits(), o.EnterpriseMarkers()
	if len(units) != ownershipUnits || len(markers) != ownershipMarkers {
		t.Fatal("核心部署单元或企业标记数量变化", len(units), len(markers))
	}
	for _, marker := range markers {
		if !strings.HasPrefix(marker, enterprisePrefix) || slices.Contains(units, marker) {
			t.Fatal("企业能力标记混入核心部署单元", marker)
		}
	}
	single, shared := 0, 0
	states := map[string]int{}
	for _, e := range catalog.Entries() {
		e := e
		states[e.Implementation]++
		if _, ok := o.Private(e.Name); ok {
			single++
		}
		if _, ok := o.Shared(e.Name); ok {
			shared++
		}
		t.Run(e.Name, func(t *testing.T) {
			if !strings.HasPrefix(e.Path, publicPrefix) {
				t.Fatal("正式目录路径不是公开口径", e.Path)
			}
			p, hasPrivate := o.Private(e.Name)
			s, hasShared := o.Shared(e.Name)
			if hasPrivate && hasShared {
				t.Fatal("操作同时登记单一领域与多域归属", e.Name)
			}
			if hasPrivate {
				assertPrivateEntry(t, e, p, units, markers)
			}
			if hasShared {
				assertSharedEntry(t, e, s, units, markers)
			}
		})
	}
	if single != ownershipSingle || shared != ownershipShared ||
		single+shared+1 != catalogSize || len(catalog.Entries()) != catalogSize {
		t.Fatal("归属登记规模变化或新增第 122 项公开操作", single, shared)
	}
	if states[target.StatusDownstreamGap] != gapStatus || states[target.StatusAdapterVerify] != verifyStatus {
		t.Fatal("实施状态被提级", states)
	}
}

// assertPrivateEntry 核对单一领域入口格式、部署单元归属与状态不被提级。
func assertPrivateEntry(t *testing.T, e target.Entry, p target.PrivateEntry,
	units, markers []string) {
	t.Helper()
	parts := strings.Split(p.PrivateOperation, " ")
	if p.Operation != e.Name || p.Status != e.Implementation || p.Service == "" ||
		len(parts) != 2 || !strings.HasPrefix(parts[1], privatePrefix) ||
		!(slices.Contains(units, p.DeploymentUnit) || slices.Contains(markers, p.DeploymentUnit)) {
		t.Fatal("单一领域入口登记漂移", e.Name, p)
	}
}

// assertSharedEntry 核对多域责任域、部署单元与状态不被提级。
func assertSharedEntry(t *testing.T, e target.Entry, s target.SharedEntry,
	units, markers []string) {
	t.Helper()
	if s.Operation != e.Name || s.Status != e.Implementation ||
		len(s.Owners) < 2 || len(s.DeploymentUnits) == 0 {
		t.Fatal("多域归属登记漂移", e.Name, s)
	}
	for _, unit := range s.DeploymentUnits {
		if !slices.Contains(units, unit) && !slices.Contains(markers, unit) {
			t.Fatal("多域归属含未登记部署单元", e.Name, unit)
		}
	}
}

// TestCoreUnitsAndEnterpriseMarkersNeverResolveAddresses 复验归属表只登记口径不产地址。
func TestCoreUnitsAndEnterpriseMarkersNeverResolveAddresses(t *testing.T) {
	o, _ := loadOwnership(t)
	type addressCase struct {
		name, unit string
		want       int
	}
	cases := []addressCase{}
	for _, unit := range o.DeploymentUnits() {
		cases = append(cases, addressCase{"核心部署单元未接线", unit, specconst.CodeDependencyUnavailable})
	}
	for _, marker := range o.EnterpriseMarkers() {
		cases = append(cases, addressCase{"企业能力复用标记", marker, specconst.CodeManagedConfigError})
	}
	cases = append(cases, addressCase{"未登记标识", "unregistered-unit", specconst.CodeManagedConfigError})
	for _, tc := range cases {
		t.Run(tc.name+"/"+tc.unit, func(t *testing.T) {
			address, err := o.Address(tc.unit)
			if address != "" || strings.Contains(address, ".dashu-ai.yoodo.live") {
				t.Fatal("目标归属解析出真实地址", address)
			}
			assertOwnershipCode(t, err, tc.want)
			if tc.want == specconst.CodeDependencyUnavailable &&
				!errors.Is(err, r.ErrDependencyUnavailable) {
				t.Fatal("未接线单元未返回正式依赖错误", err)
			}
		})
	}
}

// TestDeprecatedOperationHasNoAdapterPort 复验废弃兼容项不装配目标下游。
func TestDeprecatedOperationHasNoAdapterPort(t *testing.T) {
	o, catalog := loadOwnership(t)
	if _, ok := o.Private(deprecatedName); ok {
		t.Fatal("废弃项产生单一领域端口", deprecatedName)
	}
	if _, ok := o.Shared(deprecatedName); ok {
		t.Fatal("废弃项产生多域归属端口", deprecatedName)
	}
	if _, err := catalog.Resolve(deprecatedName, "GET",
		"/api/v2/delivery-bindings/{binding_id}/pipeline-candidates"); err != nil {
		t.Fatal("废弃兼容操作应仍按正式目录解析", err)
	}
	status, err := o.CheckPrivateCall(deprecatedName)
	if status != "" {
		t.Fatal("废弃项被登记为私有入口", status)
	}
	assertOwnershipCode(t, err, specconst.CodeManagedConfigError)
	raw, err := os.ReadFile("ownership_gen.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), deprecatedName) {
		t.Fatal("归属端口表登记了废弃项", deprecatedName)
	}
}

// TestUnfrozenPrivateCallReturnsFormalDependencyError 复验未冻结私有入口只登记目标缺口。
func TestUnfrozenPrivateCallReturnsFormalDependencyError(t *testing.T) {
	o, _ := loadOwnership(t)
	for _, tc := range []struct {
		name, operation, want string
	}{
		{"企业审批复用入口", "listApprovals", target.StatusDownstreamGap},
		{"企业审计复用入口", "getAuditTrace", target.StatusDownstreamGap},
		{"企业权限复用入口", "listRoles", target.StatusDownstreamGap},
		{"核心单元缺口入口", "listTasks", target.StatusDownstreamGap},
		{"适配器待验入口", "getApproval", target.StatusAdapterVerify},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := o.DeploymentUnits()
			status, err := o.CheckPrivateCall(tc.operation)
			if status != tc.want {
				t.Fatal("目标缺口登记不符", status, tc.want)
			}
			assertOwnershipCode(t, err, specconst.CodeDependencyUnavailable)
			if !errors.Is(err, r.ErrDependencyUnavailable) {
				t.Fatal("未返回正式依赖错误", err)
			}
			p, ok := o.Private(tc.operation)
			if !ok {
				t.Fatal("私有入口未登记", tc.operation)
			}
			address, addressErr := o.Address(p.DeploymentUnit)
			if address != "" || addressErr == nil {
				t.Fatal("私有调用解析出真实地址", address)
			}
			if !slices.Equal(before, o.DeploymentUnits()) || len(o.DeploymentUnits()) != ownershipUnits {
				t.Fatal("私有调用改写了部署单元计数")
			}
		})
	}
}

// TestPrivateInterfacesAreNotCurrentLineProtocol 复验私有线规不进入端口与正式目录。
func TestPrivateInterfacesAreNotCurrentLineProtocol(t *testing.T) {
	o, catalog := loadOwnership(t)
	raw, err := os.ReadFile("contract_gen.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), privatePrefix) {
		t.Fatal("私有线规进入生成目录")
	}
	for _, e := range catalog.Entries() {
		if strings.Contains(e.Path, privatePrefix) {
			t.Fatal("正式目录混入私有线规", e.Path)
		}
		p, ok := o.Private(e.Name)
		if !ok {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			if (target.Ports{}).Endpoint(p.PrivateOperation) != nil {
				t.Fatal("未冻结私有入口注册为适配器端口", p.PrivateOperation)
			}
		})
	}
}
