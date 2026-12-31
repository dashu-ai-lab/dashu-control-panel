// 表驱动核对三字段信封、23 个登记码、同步状态等式与非法映射反例。
package specconst_test

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

// marshalEnvelope 返回报文与字段名集合，用于断言顶层不出现第四字段。
func marshalEnvelope(t *testing.T, e specconst.Envelope) ([]byte, map[string]json.RawMessage) {
	t.Helper()
	payload, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	return payload, fields
}

// assertNoExtraFields 同时拒绝英文错误标识、旧 problem 字段与诊断头混入顶层。
func assertNoExtraFields(t *testing.T, fields map[string]json.RawMessage) {
	t.Helper()
	if len(fields) != specconst.EnvelopeFields {
		t.Fatalf("顶层字段数错误: %d %v", len(fields), fields)
	}
	for _, key := range []string{"code", "message", "data"} {
		if _, ok := fields[key]; !ok {
			t.Fatal("缺少必填字段", key)
		}
	}
	for _, key := range []string{"request_id", "error_id", "error_type", "detail", "title", "status"} {
		if _, ok := fields[key]; ok {
			t.Fatal("出现额外字段", key)
		}
	}
}

func TestSuccessEnvelopeHasExactlyThreeFields(t *testing.T) {
	for _, tc := range []struct {
		name     string
		data     any
		wantData string
	}{
		{"对象数据", map[string]any{"id": "op-1"}, `{"id":"op-1"}`},
		{"列表数据", []string{"a"}, `["a"]`},
		{"空对象", map[string]any{}, `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := specconst.Success(tc.data)
			_, fields := marshalEnvelope(t, e)
			assertNoExtraFields(t, fields)
			if e.Code != specconst.CodeSuccess || e.Message != specconst.MessageSuccess || e.Data == nil {
				t.Fatal("成功信封内容不符", e)
			}
			if string(fields["code"]) != "0" || string(fields["message"]) != `"success"` ||
				string(fields["data"]) != tc.wantData {
				t.Fatalf("成功报文不符: %v", fields)
			}
		})
	}
}

func TestRegisteredFailureCodesSatisfyStatusEquality(t *testing.T) {
	codes := specconst.RegisteredCodes()
	if len(codes) != 23 {
		t.Fatalf("登记码数量错误: %d", len(codes))
	}
	for code, message := range codes {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			if code < specconst.MinRegisteredCode || code > specconst.MaxRegisteredCode {
				t.Fatal("登记码超出六位号段", code)
			}
			status := specconst.StatusOf(code)
			if status != code/specconst.StatusScale {
				t.Fatal("状态等式不成立", code, status)
			}
			e, gotStatus, err := specconst.Failure(code, status)
			if err != nil || gotStatus != status || e.Code != code ||
				e.Message != message || e.Data != nil {
				t.Fatalf("登记码映射不符: %+v status=%d err=%v", e, gotStatus, err)
			}
			_, fields := marshalEnvelope(t, e)
			assertNoExtraFields(t, fields)
			if string(fields["code"]) != strconv.Itoa(code) || string(fields["data"]) != "null" ||
				string(fields["message"]) == `""` {
				t.Fatalf("失败报文不符: %v", fields)
			}
		})
	}
}

func TestFailureRejectsUnregisteredCodeSegments(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
	}{
		{"旧五位请求结构", 30002},
		{"旧五位内部异常", 10001},
		{"未登记六位编号", 400004},
		{"Web 候选编号", 409003},
		{"405 不自行登记", 405001},
		{"428 不自行登记", 428001},
		{"成功码不作失败码", 0},
		{"超出登记号段", 1000000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, status, err := specconst.Failure(tc.code, specconst.StatusOf(tc.code))
			if err == nil || !errors.Is(err, specconst.ErrUnregisteredCode) {
				t.Fatal("未登记编号必须被拒绝", err)
			}
			assertRejectedMapping(t, e, status, err)
		})
	}
}

func TestFailureRejectsStatusRewrite(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code       int
		wrongState int
	}{
		{"400 编号改成 503", 400001, 503},
		{"503 编号包成 200", 503003, 200},
		{"401 编号改成 403", 401001, 403},
		{"500 编号改成 503", 500001, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, status, err := specconst.Failure(tc.code, tc.wrongState)
			if err == nil || !errors.Is(err, specconst.ErrStatusMismatch) {
				t.Fatal("改状态必须被拒绝", err)
			}
			assertRejectedMapping(t, e, status, err)
			// 反例不得改写 23 个登记码的原有 HTTP 映射。
			original, gotStatus, originalErr := specconst.Failure(tc.code, specconst.StatusOf(tc.code))
			if originalErr != nil || gotStatus != specconst.StatusOf(tc.code) || original.Code != tc.code {
				t.Fatal("登记码映射被改写", original, gotStatus, originalErr)
			}
		})
	}
}

// assertRejectedMapping 确认拒绝响应收敛为 500002，且仍带码、描述与 data:null。
func assertRejectedMapping(t *testing.T, e specconst.Envelope, status int, err error) {
	t.Helper()
	if status != specconst.StatusOf(specconst.CodeManagedConfigError) ||
		e.Code != specconst.CodeManagedConfigError || e.Data != nil ||
		e.Message != specconst.RegisteredCodes()[specconst.CodeManagedConfigError] {
		t.Fatalf("未收敛为托管配置错误: %+v status=%d", e, status)
	}
	var coded *specconst.CodedError
	if !errors.As(err, &coded) || coded.Code != specconst.CodeManagedConfigError ||
		!strings.Contains(coded.Error(), strconv.Itoa(specconst.CodeManagedConfigError)) ||
		coded.Message == "" || coded.Cause == nil ||
		coded.Status() != specconst.StatusOf(specconst.CodeManagedConfigError) {
		t.Fatal("内部异常未同时携带错误码与描述", err)
	}
	_, fields := marshalEnvelope(t, e)
	assertNoExtraFields(t, fields)
	if string(fields["data"]) != "null" {
		t.Fatal("失败响应 data 必须为 null")
	}
}

func TestFailCarriesCodeDescriptionAndCause(t *testing.T) {
	cause := errors.New("仅内部诊断使用")
	for _, tc := range []struct {
		name        string
		code        int
		message     string
		wantCode    int
		wantMessage string
	}{
		{"已登记码与自定义描述", 503003, "必需依赖未就绪", 503003, "必需依赖未就绪"},
		{"已登记码用登记描述", 400001, "", 400001, "请求结构不合法"},
		{"未登记候选编号", 409003, "候选分支不可用", 500002, "托管配置错误"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := specconst.Fail(tc.code, tc.message, cause)
			code, message, ok := specconst.CodeOf(err)
			if !ok || code != tc.wantCode || message != tc.wantMessage ||
				!strings.Contains(err.Error(), strconv.Itoa(tc.wantCode)) ||
				strings.Contains(err.Error(), cause.Error()) {
				t.Fatal("层间异常缺少登记码或描述", err)
			}
			if tc.wantCode == tc.code && !errors.Is(err, cause) {
				t.Fatal("原因链未保留", err)
			}
		})
	}
}

func TestWrapReusesExistingCodeAndPreservesCause(t *testing.T) {
	cause := errors.New("仅内部诊断使用")
	for _, tc := range []struct {
		name     string
		code     int
		inner    error
		wantCode int
	}{
		{"无码上游原因", 503003, cause, 503003},
		{"已具名上游原因", 400001, specconst.Fail(401002, "", nil), 401002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := specconst.Wrap(tc.code, tc.inner)
			code, message, ok := specconst.CodeOf(err)
			if !ok || code != tc.wantCode || message == "" ||
				!strings.Contains(err.Error(), strconv.Itoa(tc.wantCode)) ||
				!errors.Is(err, tc.inner) {
				t.Fatal("包装后未保留登记码或原因链", err)
			}
		})
	}
}

func TestCodeOfRejectsUncodedError(t *testing.T) {
	err := errors.New("仅描述无码")
	code, message, ok := specconst.CodeOf(err)
	if ok || code != specconst.CodeInternalError || message != specconst.RegisteredCodes()[code] {
		t.Fatal("无码错误必须被识别并收敛", code, message, ok)
	}
}
