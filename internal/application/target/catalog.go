// 目录登记层：从同源生成元数据复验正式目录与装配唯一性，不注册 handler、不监听。
package target

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 正式目录规模、分组数与两类实施状态数量由目标契约冻结，不随装配提级。
const (
	catalogOperations = 121
	catalogGroups     = 9
	gapStatusCount    = 97
	verifyStatusCount = 24
)

// 实施状态只登记不提级；候选路径不属于正式目录。
const (
	StatusDownstreamGap = "TARGET_DOWNSTREAM_GAP"
	StatusAdapterVerify = "TARGET_ADAPTER_VERIFICATION"
)

// Entry 是单项操作的生成元数据，供宿主按方法、路径与操作号装配。
type Entry struct {
	Name, Method, Path, Group, Action, Authority, Implementation string
	Errors                                                       []int
}

type catalogFile struct {
	Version    string
	Operations []Entry
}

// Catalog 持有生成目录与已认领路由；认领只做静态校验，不承担传输或授权。
type Catalog struct {
	Version string
	entries []Entry
	byName  map[string]Entry
	claimed map[string]string
	mounts  map[string]string
}

// LoadCatalog 复验操作唯一性、9 分组、97/24 状态与登记错误码集合。
func LoadCatalog() (*Catalog, error) {
	var file catalogFile
	if err := json.Unmarshal(contractJSON, &file); err != nil {
		return nil, catalogFault("生成目录无法解析")
	}
	c := &Catalog{
		Version: file.Version, entries: file.Operations,
		byName:  make(map[string]Entry, len(file.Operations)),
		claimed: make(map[string]string, len(file.Operations)),
		mounts:  make(map[string]string, len(file.Operations)),
	}
	groups := map[string]int{}
	states := map[string]int{}
	codes := specconst.RegisteredCodes()
	for _, e := range c.entries {
		if e.Name == "" || e.Method == "" || e.Path == "" || e.Group == "" ||
			e.Action == "" || e.Authority == "" || e.Implementation == "" {
			return nil, catalogFault("生成目录缺少操作、分组、权限动作或实施状态")
		}
		if _, exists := c.byName[e.Name]; exists {
			return nil, catalogFault("操作重复登记 " + e.Name)
		}
		key := catalogKey(e)
		if previous, exists := c.mounts[key]; exists {
			return nil, catalogFault("路由重复登记 " + key + "：" + previous + " 与 " + e.Name)
		}
		if err := checkEntryCodes(e, codes); err != nil {
			return nil, err
		}
		c.byName[e.Name] = e
		c.mounts[key] = e.Name
		groups[e.Group]++
		states[e.Implementation]++
	}
	if len(c.entries) != catalogOperations || len(groups) != catalogGroups ||
		states[StatusDownstreamGap] != gapStatusCount || states[StatusAdapterVerify] != verifyStatusCount {
		return nil, catalogFault("正式目录规模、分组或实施状态与生成元数据不符")
	}
	return c, nil
}

// checkEntryCodes 拒绝未登记错误码，避免目录与三字段信封的号段漂移。
func checkEntryCodes(e Entry, codes map[int]string) error {
	for _, code := range e.Errors {
		if _, ok := codes[code]; !ok {
			return catalogFault(fmt.Sprintf("操作 %s 含未登记错误码 %d", e.Name, code))
		}
	}
	return nil
}

// catalogKey 是目录唯一性判据：方法与路径同时相等才算重复注册。
func catalogKey(e Entry) string {
	return e.Method + " " + e.Path
}

// Entries 返回生成目录副本；调用方不得据此改写目录。
func (c *Catalog) Entries() []Entry {
	out := make([]Entry, len(c.entries))
	copy(out, c.entries)
	return out
}

// Claim 登记某挂载对某操作的占用；重复叠加或候选路径均返回带码错误并指出冲突操作。
func (c *Catalog) Claim(operation, mount string) error {
	e, ok := c.byName[operation]
	if !ok {
		return catalogFault(fmt.Sprintf("挂载 %s 的操作 %s 不在正式目录", mount, operation))
	}
	key := catalogKey(e)
	if previous, exists := c.claimed[key]; exists {
		return catalogFault(fmt.Sprintf("挂载 %s 与 %s 重复注册 %s（%s）",
			previous, mount, key, e.Name))
	}
	c.claimed[key] = mount
	return nil
}

// Claimed 返回按路由键排序的认领记录，供装配分面与契约测试复验。
func (c *Catalog) Claimed() []string {
	keys := make([]string, 0, len(c.claimed))
	for key := range c.claimed {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// catalogFault 统一收敛为托管配置错误，同时带登记码、安全描述与可诊断原因链。
func catalogFault(detail string) error {
	return specconst.Fail(specconst.CodeManagedConfigError,
		"托管配置错误："+detail, errors.New(detail))
}
