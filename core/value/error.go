package value

import (
	"errors"
	"fmt"
	"strings"
)

// Lỗi: mọi thứ về lỗi của value ở file này. Một lỗi là một Value loại invalid, cất một error của Go (lời báo tiếng
// Anh), nên errors.Is, errors.As vẫn thấy lỗi gốc. Bốn cách tạo, theo hai câu hỏi: trả Value hay error của Go, có mã
// hay không:
//
//	                 không mã                  có mã
//	Value            Invalid(…), Error(err)    Fail(code, …), TypeError(…), RangeError(…)
//	error của Go     fmt.Errorf(…)             Errorf(code, …)
//
// Lỗi có cấu trúc (owner 23/11): ngoài lời báo, một lỗi mang được một mã cho chương trình so (error.code: "TIMEOUT",
// "REFUSED"…) và một chỗ (error.at: đường dẫn trường của bản thiết kế, "application.database.timeout"). Không có type
// lỗi xuất ra: đọc bằng Code, Message, At; Within gắn chỗ; v.Error() trả error của Go.

// Tập mã đóng (owner 23/11: chỉ các mã engine3 đang sinh, thêm một mã khi một việc thật cần, như TIMEOUT khi http tới;
// tên theo engine đầu tiên). test/value/codes_test.go giữ mọi Fail và Errorf của engine3 trong tập này.
const (
	// FailCode là lỗi code .work tự báo: return error("…") (25/12 thêm khi safe tới). Tên của engine2.
	FailCode = "FAIL"
	// TypeCode là một phép trên loại nó không nhận: đọc thuộc tính của undefined, gọi thứ không phải hàm, ghi vào
	// object đã đóng băng. TypeError của JavaScript.
	TypeCode = "TYPE"
	// RangeCode là một số ngoài khoảng một phép nhận: toFixed(101), repeat(-1), độ dài mảng sai, một thời điểm ngoài
	// 1678–2262. RangeError của JavaScript.
	RangeCode = "RANGE"
	// InvalidInputCode là chữ từ ngoài vào không đọc được: JSON.parse của một chuỗi hỏng, decodeURIComponent của một
	// chuỗi hỏng. SyntaxError và URIError của JavaScript.
	InvalidInputCode = "INVALID_INPUT"
	// EnergyCode là một lượt chạy đã dùng hết năng lượng của nó (energy của website mỗi request, trần lúc boot của
	// application.work): lượt chạy dừng ở lệnh ấy. JavaScript không có; tên của engine2 (core/runtime, 23/11 thêm khi
	// runtime của engine3 tới).
	EnergyCode = "ENERGY_LIMIT"
	// MemoryCode là một lượt chạy giữ quá trần byte của nó (memory của website mỗi request, 64 MiB mặc định): lượt
	// chạy dừng ở lệnh ấy, như ENERGY_LIMIT. Tên của engine2 (23/11 thêm khi bộ đếm byte của engine3 tới).
	MemoryCode = "MEMORY_LIMIT"
	// CancelledCode là một lượt chạy dừng vì việc nó làm cho đã dừng (context của nó: request bị huỷ hay hết giờ, engine
	// tắt): lượt chạy dừng ở lệnh ấy, như ENERGY_LIMIT. errors.Is của lỗi thấy context.Canceled hay
	// context.DeadlineExceeded. Tên của engine2 (03/12 thêm khi máy của engine3 xem context).
	CancelledCode = "EXECUTION_CANCELLED"
	// DatabaseCode là một câu lệnh database không chạy được: file chưa có, bảng hay cột struct khai mà file thiếu (migrate
	// thêm), lỗi của SQLite. Tên của engine2 (24/11 thêm khi database của engine3 tới).
	DatabaseCode = "DATABASE"
	// ConflictCode là một dòng ghi vào trùng một dòng đã có ở một cột duy nhất: email đã đăng ký. Tên của engine2 (02/01/2027
	// thêm khi insert của database tới).
	ConflictCode = "CONFLICT"
	// NotInitializedCode là một hàm đọc hay ghi một let, const, một tham số trước khi dòng khai nó chạy. ReferenceError
	// của JavaScript; tên của engine2 (29/12, engine2/docs/language.md mục 5.4).
	NotInitializedCode = "NOT_INITIALIZED"
)

// ErrTooDeep là lỗi của các lời gọi, các giá trị lồng nhau quá sâu (MaxDepth): errors.Is nhận ra nó, vì mã RANGE của nó là
// của JavaScript và nhiều lỗi khác cũng mang.
var ErrTooDeep = errors.New("maximum call stack size exceeded")

// Invalid là một lỗi, lời báo tiếng Anh dựng bằng fmt.Errorf. Chuỗi định dạng luôn là hằng: %q cho chữ người viết,
// %s cho Typeof, %d cho số nguyên, %w để bọc một lỗi của Go (value.Invalid("listen: %w", err)).
func Invalid(format string, arguments ...any) Value {
	return Error(fmt.Errorf(format, arguments...))
}

// Error là lỗi err của Go mang nguyên trong một Value, không viết lại lời báo: lỗi của os, net… đi thẳng ra chương
// trình. Cần thêm ngữ cảnh thì dùng Invalid với %w. nil là không có lỗi: Error(nil) là undefined, nên
// return value.Error(err) viết được ngay sau một lời gọi Go mà không cần if err != nil.
func Error(err error) Value {
	if err == nil {
		return Value{}
	}
	return Value{kind: _invalid_, data: err}
}

// fault là lỗi Fail tạo và Within gắn chỗ. Lời báo của nó trong Go có chỗ đứng trước ("at: message"); Message thì không.
type fault struct {
	code, message, at string
	cause             error // lỗi Go gốc (%w, hay error của Invalid/Error): errors.Is, errors.As đi tiếp vào nó
}

func (f *fault) Error() string {
	if f.at == "" {
		return f.message
	}
	return f.at + ": " + f.message
}

func (f *fault) Unwrap() error { return f.cause }

// Fail là một lỗi có mã: value.Fail(value.RangeCode, "invalid count value: %s", n). %w trong format giữ lỗi gốc cho
// errors.Is như Invalid.
func Fail(code, format string, arguments ...any) Value {
	return Value{kind: _invalid_, data: Errorf(code, format, arguments...)}
}

// Errorf là lỗi có mã cho code Go trả error chứ không phải Value (một bước đọc, một hàm chuyển): khi nó thành Value
// bằng Error, kể cả sau khi được bọc bằng %w, mã vẫn còn.
func Errorf(code, format string, arguments ...any) error {
	err := fmt.Errorf(format, arguments...)
	return &fault{code: code, message: err.Error(), cause: errors.Unwrap(err)}
}

// TypeError và RangeError là lỗi mã TYPE và RANGE, hai lỗi các luật của JavaScript hay báo nhất (runtime, global,
// value dùng chung; 18/12/2026).
func TypeError(format string, arguments ...any) Value  { return Fail(TypeCode, format, arguments...) }
func RangeError(format string, arguments ...any) Value { return Fail(RangeCode, format, arguments...) }

// Error là lỗi v mang, đúng error mà Invalid hay Error đã cất (errors.Is, errors.As vẫn thấy lỗi gốc); nil khi v
// không phải lỗi. Trả error chứ không phải string: một phương thức Error() string sẽ biến mọi Value thành một error
// của Go, và fmt sẽ in mọi Value bằng nó.
func (v Value) Error() error {
	if v.kind != _invalid_ {
		return nil
	}
	return v.data.(error)
}

// Within gắn chỗ của lỗi v, đặt trước chỗ nó đã có: lỗi ở "timeout" Within("application.database") là ở
// "application.database.timeout", lỗi ở "listen[1]" Within("application.website") là ở
// "application.website.listen[1]". Mỗi tầng chỉ nói tên của nó, tầng ngoài thêm phần của mình. v không phải lỗi, hay
// path rỗng, thì trả nguyên v; v không bị đổi.
func (v Value) Within(path string) Value {
	if v.kind != _invalid_ || path == "" {
		return v
	}
	f := *v.fault()
	switch {
	case f.at == "":
		f.at = path
	case strings.HasPrefix(f.at, "["):
		f.at = path + f.at
	default:
		f.at = path + "." + f.at
	}
	return Value{kind: _invalid_, data: &f}
}

// Code, Message, At đọc thẳng lỗi v mang, không dựng một fault để đọc một trường của nó (26/11/2026): với một lỗi của
// Invalid hay Error, mỗi lần đọc qua v.fault() là hai lần cấp phát và 91 ns, và runtime hỏi At ở mỗi khung một lỗi đi
// qua. Ba hàm trả đúng thứ v.fault() trả.

// Code là mã của lỗi v: "" khi lỗi không có mã (Invalid, Error), hay v không phải lỗi. Một lỗi của Invalid hay Error bọc
// một lỗi có mã (%w) mang mã ấy.
func (v Value) Code() string {
	if v.kind != _invalid_ {
		return ""
	}
	err := v.data.(error)
	if f, ok := err.(*fault); ok {
		return f.code
	}
	return wrappedCode(err)
}

// wrappedCode là mã của lỗi có mã mà err bọc, "" khi không có. Để ngoài Code: con trỏ errors.As ghi vào nằm trên heap,
// và chỉ lỗi không phải fault mới tới đây.
func wrappedCode(err error) string {
	var inner *fault
	if errors.As(err, &inner) {
		return inner.code
	}
	return ""
}

// Message là lời báo của lỗi v, không có chỗ (error.message); "" khi v không phải lỗi.
func (v Value) Message() string {
	if v.kind != _invalid_ {
		return ""
	}
	err := v.data.(error)
	if f, ok := err.(*fault); ok {
		return f.message
	}
	return err.Error() // lỗi của Invalid hay Error: không có chỗ, lời báo là cả lỗi
}

// Location là chỗ của lỗi v (error.at): "" khi chưa gắn, hay v không phải lỗi. Chỉ Within gắn chỗ, và nó luôn cất một fault.
func (v Value) Location() string {
	if v.kind != _invalid_ {
		return ""
	}
	if f, ok := v.data.(*fault); ok {
		return f.at
	}
	return ""
}

// fault là lỗi v mang, ở dạng có cấu trúc: lỗi của Invalid hay Error thành một fault không chỗ, lỗi gốc là chính nó,
// mã là mã của lỗi có mã nó bọc (fmt.Errorf("JSON.stringify: %w", Errorf(TypeCode, …)) giữ TYPE), hay không có.
func (v Value) fault() *fault {
	err := v.data.(error)
	if f, ok := err.(*fault); ok {
		return f
	}
	f := &fault{message: err.Error(), cause: err}
	var inner *fault
	if errors.As(err, &inner) {
		f.code = inner.code
	}
	return f
}
