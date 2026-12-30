package specconst

import (
	"errors"
	"fmt"
)

// CodedError 是层间传递的具名错误：已登记六位码、可安全展示描述与可诊断原因链。
// Error() 只给码与安全文案，不透传上游原文、凭据或栈信息。
type CodedError struct {
	Code    int
	Message string
	Cause   error
}

func (e *CodedError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

// Unwrap 保留原因链，供 errors.Is／errors.As 诊断与哨兵判定使用。
func (e *CodedError) Unwrap() error {
	return e.Cause
}

// Status 由错误码推导同步 HTTP 状态，不为编号另行改写状态。
func (e *CodedError) Status() int {
	return StatusOf(e.Code)
}

// Fail 构造层间具名错误；未登记编号收敛为 500002，不自行占用编号。
func Fail(code int, message string, cause error) error {
	text, ok := registeredMessages()[code]
	if !ok {
		return &CodedError{Code: CodeManagedConfigError,
			Message: registeredMessages()[CodeManagedConfigError], Cause: ErrUnregisteredCode}
	}
	if message == "" {
		message = text
	}
	return &CodedError{Code: code, Message: message, Cause: cause}
}

// Wrap 把上游原因收敛到登记码并保留原因链；已有具名错误复用其码与描述。
func Wrap(code int, cause error) error {
	var existing *CodedError
	if errors.As(cause, &existing) && existing != nil {
		return &CodedError{Code: existing.Code, Message: existing.Message, Cause: cause}
	}
	return Fail(code, "", cause)
}

// CodeOf 提取层间错误携带的码与安全描述；无码错误返回 ok=false 与收敛值。
func CodeOf(err error) (int, string, bool) {
	var coded *CodedError
	if errors.As(err, &coded) && coded != nil {
		return coded.Code, coded.Message, true
	}
	return CodeInternalError, registeredMessages()[CodeInternalError], false
}
