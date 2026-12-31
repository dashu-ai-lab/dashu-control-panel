// 目标归属登记层：从同源生成元数据复验 115 项单一领域入口、5 项多域归属与
// 12 个核心部署单元；只登记口径，不接线、不解析地址、不注册私有线规。
package target

import (
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 归属规模由目标契约与总体方案 V3.5 §2.0.1 冻结，不随装配或静态核对提级。
const (
	ownershipSingleCount  = 115
	ownershipSharedCount  = 5
	coreUnitCount         = 12
	enterpriseMarkerCount = 3
	enterprisePrefix      = "enterprise:"
	privatePathPrefix     = "/internal/v1/"
	publicPathPrefix      = "/api/v2/"
	deprecatedOperation   = "listPipelineCandidates"
)

// 私有入口动词只用于核对登记格式，不构成可调用的现行领域线规。
var privateMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}

//go:embed ownership_gen.json
var ownershipJSON []byte

// PrivateEntry 是单一领域入口的目标归属登记，不是已接线适配器端口。
type PrivateEntry struct {
	Operation        string `json:"operation"`
	Service          string `json:"service"`
	DeploymentUnit   string `json:"deployment_unit"`
	PrivateOperation string `json:"private_operation"`
	Status           string `json:"status"`
}

// SharedEntry 是多域归属登记，责任域与部署单元分别保留，不合并权威。
type SharedEntry struct {
	Operation       string   `json:"operation"`
	Owners          []string `json:"owners"`
	DeploymentUnits []string `json:"deployment_units"`
	Status          string   `json:"status"`
}

type ownershipFile struct {
	Version           string         `json:"version"`
	DeploymentUnits   []string       `json:"deployment_units"`
	EnterpriseMarkers []string       `json:"enterprise_markers"`
	Single            []PrivateEntry `json:"single"`
	Shared            []SharedEntry  `json:"shared"`
}

// Ownership 持有只读归属表；查询返回副本或值，调用方不得据此改写登记。
type Ownership struct {
	Version string
	units   []string
	markers []string
	single  map[string]PrivateEntry
	shared  map[string]SharedEntry
}

// LoadOwnership 复验归属规模、部署单元、私有入口格式与正式目录状态。
func LoadOwnership() (*Ownership, error) {
	var f ownershipFile
	if err := json.Unmarshal(ownershipJSON, &f); err != nil {
		return nil, ownershipFault("生成归属表无法解析")
	}
	o := &Ownership{
		Version: f.Version, units: f.DeploymentUnits, markers: f.EnterpriseMarkers,
		single: make(map[string]PrivateEntry, len(f.Single)),
		shared: make(map[string]SharedEntry, len(f.Shared)),
	}
	if err := o.verify(f); err != nil {
		return nil, err
	}
	return o, nil
}

// verify 复验生成表与正式目录同源，任一漂移都返回带码错误。
func (o *Ownership) verify(f ownershipFile) error {
	if len(f.Single) != ownershipSingleCount || len(f.Shared) != ownershipSharedCount ||
		len(f.DeploymentUnits) != coreUnitCount || len(f.EnterpriseMarkers) != enterpriseMarkerCount {
		return ownershipFault("目标归属规模或核心部署单元计数变化")
	}
	allowed, err := unitSet(f.DeploymentUnits, f.EnterpriseMarkers)
	if err != nil {
		return err
	}
	catalog, err := LoadCatalog()
	if err != nil {
		return err
	}
	byName := map[string]Entry{}
	for _, e := range catalog.Entries() {
		byName[e.Name] = e
		if !strings.HasPrefix(e.Path, publicPathPrefix) || strings.Contains(e.Path, "/internal/v1/") {
			return ownershipFault("正式目录混入私有线规：" + e.Path)
		}
	}
	if err := o.registerSingle(f.Single, allowed, byName); err != nil {
		return err
	}
	if err := o.registerShared(f.Shared, allowed, byName); err != nil {
		return err
	}
	if len(o.single)+len(o.shared)+1 != catalogOperations || len(byName) != catalogOperations {
		return ownershipFault("目标归属登记新增了公开操作")
	}
	return nil
}

// unitSet 把 12 个核心部署单元与 3 个企业标记合为允许标识集，二者互不重叠。
func unitSet(units, markers []string) (map[string]bool, error) {
	allowed := map[string]bool{}
	for _, unit := range units {
		if unit == "" || strings.HasPrefix(unit, enterprisePrefix) || allowed[unit] {
			return nil, ownershipFault("核心部署单元含企业标记或重复标识：" + unit)
		}
		allowed[unit] = true
	}
	for _, marker := range markers {
		if len(marker) == len(enterprisePrefix) || allowed[marker] ||
			!strings.HasPrefix(marker, enterprisePrefix) {
			return nil, ownershipFault("企业能力标记口径不符：" + marker)
		}
		allowed[marker] = true
	}
	return allowed, nil
}

// registerSingle 核对单一领域入口格式、部署单元归属与目录状态，不生成地址。
func (o *Ownership) registerSingle(rows []PrivateEntry, allowed map[string]bool,
	byName map[string]Entry) error {
	for _, e := range rows {
		parts := strings.Split(e.PrivateOperation, " ")
		if e.Operation == deprecatedOperation || e.Service == "" || !allowed[e.DeploymentUnit] ||
			len(parts) != 2 || !slices.Contains(privateMethods, parts[0]) ||
			!strings.HasPrefix(parts[1], privatePathPrefix) {
			return ownershipFault("单一领域入口登记不合法：" + e.Operation)
		}
		if err := checkRegistered(e.Operation, e.Status, byName); err != nil {
			return err
		}
		if _, exists := o.single[e.Operation]; exists {
			return ownershipFault("单一领域入口重复登记：" + e.Operation)
		}
		o.single[e.Operation] = e
	}
	return nil
}

// registerShared 核对多域责任域、部署单元与目录状态，不与单一领域入口重叠。
func (o *Ownership) registerShared(rows []SharedEntry, allowed map[string]bool,
	byName map[string]Entry) error {
	for _, e := range rows {
		if len(e.Owners) < 2 || len(e.DeploymentUnits) == 0 {
			return ownershipFault("多域归属登记不合法：" + e.Operation)
		}
		for _, unit := range e.DeploymentUnits {
			if !allowed[unit] {
				return ownershipFault("多域归属含未登记部署单元：" + unit)
			}
		}
		if err := checkRegistered(e.Operation, e.Status, byName); err != nil {
			return err
		}
		if _, exists := o.single[e.Operation]; exists {
			return ownershipFault("多域归属与单一领域入口重叠：" + e.Operation)
		}
		if _, exists := o.shared[e.Operation]; exists {
			return ownershipFault("多域归属重复登记：" + e.Operation)
		}
		o.shared[e.Operation] = e
	}
	return nil
}

// checkRegistered 要求操作在正式目录内且实施状态不被提级，废弃项不得产生端口。
func checkRegistered(name, status string, byName map[string]Entry) error {
	if name == deprecatedOperation {
		return ownershipFault("废弃项产生目标下游端口：" + name)
	}
	entry, ok := byName[name]
	if !ok || status != entry.Implementation {
		return ownershipFault("目标归属操作不在正式目录或状态被提级：" + name)
	}
	return nil
}

// DeploymentUnits 返回 12 个核心部署单元副本，企业标记不在其中。
func (o *Ownership) DeploymentUnits() []string { return slices.Clone(o.units) }

// EnterpriseMarkers 返回企业能力复用或缺口待评标记副本，不是部署地址。
func (o *Ownership) EnterpriseMarkers() []string { return slices.Clone(o.markers) }

// Private 查询单一领域入口登记；废弃项与未登记操作返回 false。
func (o *Ownership) Private(operation string) (PrivateEntry, bool) {
	e, ok := o.single[operation]
	return e, ok
}

// Shared 查询多域归属登记；责任域与部署单元保持各自列表。
func (o *Ownership) Shared(operation string) (SharedEntry, bool) {
	e, ok := o.shared[operation]
	return e, ok
}

// CheckPrivateCall 是未冻结私有入口的唯一守卫：只返回目标缺口登记与正式依赖错误，
// 不改部署单元计数，不把 enterprise:* 解析为已部署地址，也不注册现行线规。
func (o *Ownership) CheckPrivateCall(operation string) (string, error) {
	e, ok := o.single[operation]
	if !ok {
		return "", ownershipFault("私有入口未登记：" + operation)
	}
	return e.Status, r.ErrDependencyUnavailable
}

// Address 对任何部署单元都不解析真实地址：企业标记按托管配置错误拒绝，
// 核心单元按目标缺口依赖错误拒绝，二者都不宣称已部署或已接线。
func (o *Ownership) Address(unit string) (string, error) {
	if strings.HasPrefix(unit, enterprisePrefix) {
		return "", ownershipFault("企业能力标记不是部署地址：" + unit)
	}
	if !slices.Contains(o.units, unit) {
		return "", ownershipFault("部署单元未登记：" + unit)
	}
	return "", r.ErrDependencyUnavailable
}

// ownershipFault 统一收敛为托管配置错误，同时带登记码、安全描述与可诊断原因链。
func ownershipFault(detail string) error {
	return specconst.Fail(specconst.CodeManagedConfigError,
		"托管配置错误："+detail, errors.New(detail))
}
