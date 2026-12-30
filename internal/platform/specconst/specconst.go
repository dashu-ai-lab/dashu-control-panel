// Package specconst 集中登记公开契约的三字段信封、23 个已登记六位错误码与同步状态等式。
// 本包只做静态登记与映射校验，不承担 HTTP 传输、授权判断或下游调用。
package specconst

import "errors"

// 成功信封与状态等式、登记号段的边界固定值集中声明，避免业务魔幻数字散落。
const (
	CodeSuccess    = 0
	MessageSuccess = "success"

	StatusScale       = 1000
	MinRegisteredCode = 100000
	MaxRegisteredCode = 999999
	EnvelopeFields    = 3
)

// 公共头名称、固定取值与请求正文边界集中登记，避免各处硬编码字符串。
const (
	HeaderRequestID    = "X-Request-ID"
	HeaderCacheControl = "Cache-Control"
	HeaderAuthenticate = "WWW-Authenticate"
	HeaderTraceparent  = "traceparent"
	HeaderAllow        = "Allow"
	HeaderContentType  = "Content-Type"
	HeaderIdempotency  = "Idempotency-Key"
	HeaderCustomTrace  = "X-Trace-ID"
	CacheNoStore       = "no-store"
	JSONMediaType      = "application/json"
	BearerChallenge    = "Bearer"
	MaxRequestBody     = 64 << 10
	MaxRequestID       = 128
)

// 23 个登记六位码以权威协议的中文描述命名；未登记编号不得自行占用。
const (
	CodeInvalidStructure        = 400001
	CodeMissingParameter        = 400002
	CodeInvalidParameter        = 400003
	CodeUnauthenticated         = 401001
	CodeExpiredCredential       = 401002
	CodeForbidden               = 403001
	CodeNotFound                = 404001
	CodeDisclosedVersionMissing = 404002
	CodeStateConflict           = 409001
	CodeIdempotencyConflict     = 409002
	CodePreconditionFailed      = 412001
	CodeConcurrencyLimit        = 429001
	CodeRateLimit               = 429002
	CodeProjectQuotaExhausted   = 429003
	CodeOtherQuotaExhausted     = 429004
	CodeInternalError           = 500001
	CodeManagedConfigError      = 500002
	CodeUpstreamInvalidResponse = 502001
	CodeRequiredDatabaseDown    = 503001
	CodeAuthorizationDown       = 503002
	CodeDependencyUnavailable   = 503003
	CodeCapacityExhausted       = 503004
	CodeUpstreamTimeout         = 504001
)

var (
	// ErrUnregisteredCode 表示试图占用未登记编号或沿用旧五位号段。
	ErrUnregisteredCode = errors.New("未登记的六位错误码")
	// ErrStatusMismatch 表示为已登记编号改写 HTTP 状态。
	ErrStatusMismatch = errors.New("错误码与 HTTP 状态等式不符")
)

// registeredMessages 是 23 个登记码唯一的可安全展示描述来源。
func registeredMessages() map[int]string {
	return map[int]string{
		CodeInvalidStructure:        "请求结构不合法",
		CodeMissingParameter:        "缺必填参数或请求头",
		CodeInvalidParameter:        "参数值不合法",
		CodeUnauthenticated:         "凭据缺失或无效",
		CodeExpiredCredential:       "凭据已确认过期",
		CodeForbidden:               "对象或动作权限不足",
		CodeNotFound:                "对象不存在或不可见",
		CodeDisclosedVersionMissing: "允许披露的资源版本不存在",
		CodeStateConflict:           "当前业务状态或确认输入不允许操作",
		CodeIdempotencyConflict:     "同一幂等键对应的请求内容不一致",
		CodePreconditionFailed:      "If-Match与当前版本不一致",
		CodeConcurrencyLimit:        "用户并发达到限制",
		CodeRateLimit:               "请求频率超限",
		CodeProjectQuotaExhausted:   "项目周期额度耗尽",
		CodeOtherQuotaExhausted:     "其他额度主体耗尽",
		CodeInternalError:           "服务内部异常",
		CodeManagedConfigError:      "托管配置错误",
		CodeUpstreamInvalidResponse: "上游响应不符合契约",
		CodeRequiredDatabaseDown:    "所需数据库确认不可用",
		CodeAuthorizationDown:       "身份或权限依赖不可用",
		CodeDependencyUnavailable:   "必需依赖不可用",
		CodeCapacityExhausted:       "服务容量耗尽",
		CodeUpstreamTimeout:         "等待上游超时",
	}
}

// RegisteredCodes 返回登记码与描述的副本，供目录核对和表驱动测试使用。
func RegisteredCodes() map[int]string {
	messages := make(map[int]string, len(registeredMessages()))
	for code, message := range registeredMessages() {
		messages[code] = message
	}
	return messages
}

// StatusOf 给出同步错误状态等式 floor(code/1000)；405 与 HEAD 等无正文例外由传输层处理。
func StatusOf(code int) int {
	return code / StatusScale
}

// Envelope 是业务响应顶层严格三字段，失败时 Data 必须为 nil。
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// Success 构造成功信封；异步查询的业务失败码留在 data 中，不改变 HTTP 状态。
func Success(data any) Envelope {
	return Envelope{Code: CodeSuccess, Message: MessageSuccess, Data: data}
}

// Failure 是统一异常映射：返回三字段失败信封、实际 HTTP 状态与内部诊断错误。
// 未登记编号或状态等式被改写时收敛为 500002，不新增正式码、不改登记码映射。
func Failure(code, status int) (Envelope, int, error) {
	message, ok := registeredMessages()[code]
	if !ok {
		return managedConfigEnvelope(), StatusOf(CodeManagedConfigError),
			Fail(CodeManagedConfigError, "", ErrUnregisteredCode)
	}
	if status != StatusOf(code) {
		return managedConfigEnvelope(), StatusOf(CodeManagedConfigError),
			Fail(CodeManagedConfigError, "", ErrStatusMismatch)
	}
	return Envelope{Code: code, Message: message, Data: nil}, status, nil
}

// managedConfigEnvelope 只用于拒绝非法映射，失败响应仍带码、描述与 data:null。
func managedConfigEnvelope() Envelope {
	return Envelope{Code: CodeManagedConfigError,
		Message: registeredMessages()[CodeManagedConfigError], Data: nil}
}
