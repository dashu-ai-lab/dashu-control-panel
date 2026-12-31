// Package httppolicy 在业务路由之前执行公共线规策略，只做拒绝，不做归一化或重定向。
package httppolicy

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"path"
	"strings"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// 追踪与请求号的随机字节数与正式路径前缀集中登记。
const (
	idBytes     = 16
	apiV2Prefix = "/api/v2"
)

// Canonical 拒绝非规范路径：不补尾斜杠、不改大小写、不重复解码、不重定向。
// 未知路径仍交给业务路由按 404001 处理，不把未知路径当 405。
func Canonical(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if code := CandidateCode(q); code != 0 {
			reject(w, code)
			return
		}
		if !canonical(q) {
			reject(w, specconst.CodeInvalidParameter)
			return
		}
		next.ServeHTTP(w, q)
	})
}

func canonical(q *http.Request) bool {
	p := q.URL.Path
	if strings.Contains(p, "\\") || path.Clean(p) != p || q.URL.EscapedPath() != p {
		return false
	}
	lower := strings.ToLower(p)
	return !strings.HasPrefix(lower, apiV2Prefix) || strings.HasPrefix(p, apiV2Prefix)
}

// reject 用登记码与三字段信封拒绝，并补齐公共响应头，不重定向到候选或旧版路径。
func reject(w http.ResponseWriter, code int) {
	envelope, status, err := specconst.Failure(code, specconst.StatusOf(code))
	if err != nil {
		envelope, status, _ = specconst.Failure(specconst.CodeInternalError,
			specconst.StatusOf(specconst.CodeInternalError))
	}
	if id := newRequestID(); id != "" {
		w.Header().Set(specconst.HeaderRequestID, id)
	}
	w.Header().Set(specconst.HeaderCacheControl, specconst.CacheNoStore)
	w.Header().Set(specconst.HeaderContentType, specconst.JSONMediaType)
	w.Header().Del("Location")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope)
}

// newRequestID 由可信入口分配诊断号，不接受调用方声明的追踪头或身份。
func newRequestID() string {
	buffer := make([]byte, idBytes)
	if _, err := rand.Read(buffer); err != nil {
		return ""
	}
	return hex.EncodeToString(buffer)
}
