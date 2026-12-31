// 候选路径、确认头与证据字段只做拒绝登记，不启用候选分支或第二份目录。
package httppolicy

import (
	"net/http"
	"strings"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 未冻结的确认头特征、证据字段与候选路径片段集中登记。
const (
	headerExpiredAt   = "expired-at"
	headerConfirmMark = "-confirmation"
	fieldEntryConfirm = "entry_confirmation"
	fieldRecovery     = "recovery_confirmation"
)

var candidatePathMarkers = []string{
	"/workspace-links", "/workflow-node-capabilities", "/debug-runs", "/admin/access",
}

// CandidateCode 返回候选请求的登记拒绝码：确认头 400003、候选路径 404001、其余 0。
func CandidateCode(q *http.Request) int {
	for name := range q.Header {
		lower := strings.ToLower(name)
		if strings.Contains(lower, headerExpiredAt) || strings.HasSuffix(lower, headerConfirmMark) {
			return specconst.CodeInvalidParameter
		}
	}
	for _, marker := range candidatePathMarkers {
		if strings.Contains(q.URL.Path, marker) {
			return specconst.CodeNotFound
		}
	}
	return 0
}

// CandidateField 判断请求正文字段是否属于未冻结候选，供编排层拒绝而不启用候选分支。
func CandidateField(name string) bool {
	return name == fieldEntryConfirm || name == fieldRecovery
}
