// 版本口径守卫：状态以 x-implementation-status 为准，按操作号、方法与路径解析。
package target

import "strings"

// 唯一认可的状态字段与正式目录规模；编号与措辞都不参与解析。
const (
	StatusKey    = "x-implementation-status"
	catalogPaths = 103
	invalidState = "HANDOFF_REVIEW_ONLY"
)

// 候选台账只读登记，用于复验隔离，不注册路由、不生成 SDK 输入、不提级门禁。
var (
	candidateNames = []string{"listWorkflowNodeCapabilities", "startWorkflowDebug"}
	candidatePaths = []string{"/workspace-links", "/workflow-node-capabilities", "/debug-runs"}
)

// Resolve 按三元组解析正式目录；缺项或不一致均返回带码错误，不生成第二份目录。
func (c *Catalog) Resolve(operationID, method, path string) (Entry, error) {
	e, ok := c.byName[operationID]
	if !ok || e.Method != method || e.Path != path {
		return Entry{}, catalogFault("操作未按操作号／方法／路径解析：" +
			operationID + " " + method + " " + path)
	}
	return e, nil
}

// ImplementationOf 只接受 StatusKey，并返回同源模型登记的 x-implementation-status。
func (c *Catalog) ImplementationOf(operationID, method, path, statusKey string) (string, error) {
	if statusKey != StatusKey {
		return "", catalogFault("状态字段口径不符：" + statusKey)
	}
	e, err := c.Resolve(operationID, method, path)
	if err != nil {
		return "", err
	}
	return e.Implementation, nil
}

// VerifyIsolation 核对候选不进入正式目录、状态口径唯一且目录规模不漂移。
func (c *Catalog) VerifyIsolation() error {
	paths := map[string]bool{}
	for _, e := range c.entries {
		if e.Implementation != StatusDownstreamGap && e.Implementation != StatusAdapterVerify {
			return catalogFault("未冻结状态进入正式目录：" + e.Implementation)
		}
		for _, marker := range candidatePaths {
			if strings.Contains(e.Path, marker) {
				return catalogFault("候选路径进入正式目录：" + e.Path)
			}
		}
		paths[e.Path] = true
	}
	for _, name := range candidateNames {
		if _, ok := c.byName[name]; ok {
			return catalogFault("候选操作进入正式目录：" + name)
		}
	}
	if len(c.entries) != catalogOperations || len(paths) != catalogPaths {
		return catalogFault("正式目录规模变化")
	}
	return nil
}

// IsReviewOnly 判定候选文档的状态标注，供台账复验而不作为正式目录状态。
func IsReviewOnly(status string) bool { return status == invalidState }
