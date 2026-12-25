package global

import (
	"errors"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// safe và error (25/12/2026, engine2/docs/language.md mục 5): Kitwork không có throw, try, catch. Một hàm báo hỏng bằng
// return error("…"), người gọi thu lỗi thành một kết quả bằng safe(() => …).

// program là các tên chỉ code .work có. Chúng không ở table: một trang (render) đọc tên của table trước tên của dữ
// liệu, và { error } là tên một trang hay nhận.
var program = map[string]value.Value{
	"safe":  runtime.NewCallable(value.Struct(&Safe{})),
	"error": runtime.NewCallable(value.Struct(&Error{})),
}

// Program là các tên thuần chỉ code .work có, cho vm thêm vào Table. Bảng dùng chung: không ghi vào nó.
func Program() map[string]value.Value { return program }

// Safe là safe(f): gọi f một lần, không đối số, và trả { value, error }. f chạy xong thì error là null; f hỏng thì
// value là undefined và error là { code, message, at }, cùng hình với lỗi router đưa cho hàm error của nó (code hay at
// là null khi lỗi không có). Không có ok (owner 25/12/2026): error đã nói điều ấy. Lỗi dừng cả lượt chạy thì đi thẳng qua (final).
type Safe struct{}

func (*Safe) Library() string { return "safe" }

var (
	resultShape  = value.NewShape([]string{"value", "error"})
	failureShape = value.NewShape([]string{"code", "message", "at"})
)

// failureUnits là giá một lỗi thu được, ngoài lời gọi lại: dựng lời báo, chỗ, và object lỗi (0,6–0,9 µs). Trước safe một
// lượt chạy chỉ có một lỗi; giờ một vòng lặp thu được hàng nghìn.
const failureUnits = 200

func (*Safe) Call(m *value.Execution, f value.Value) value.Value {
	if !f.IsFunction() {
		return value.TypeError("safe takes a function: write safe(() => …)")
	}
	result := m.Callback(f)
	if !result.IsInvalid() {
		return value.ObjectFrom(resultShape, []value.Value{result, value.Null()})
	}
	if final(result) {
		return result
	}
	if stopped := m.Spend(failureUnits); stopped.IsInvalid() {
		return stopped
	}
	message := result.Message()
	// cửa của struct chỉ đếm object ngoài: object lỗi nằm trong nó đếm ở đây
	if stopped := m.Made(value.MadeBytes + 3*value.ItemBytes + uint64(len(message))); stopped.IsInvalid() {
		return stopped
	}
	failure := value.ObjectFrom(failureShape, []value.Value{textOrNull(result.Code()), value.String(message), textOrNull(result.Location())})
	return value.ObjectFrom(resultShape, []value.Value{{}, failure})
}

// final là một lỗi dừng cả lượt chạy, safe không giữ: hết năng lượng, quá trần byte, bị huỷ, gọi lồng quá sâu.
func final(failure value.Value) bool {
	switch failure.Code() {
	case value.EnergyCode, value.MemoryCode, value.CancelledCode:
		return true
	}
	return errors.Is(failure.Error(), value.ErrTooDeep)
}

func textOrNull(text string) value.Value {
	if text == "" {
		return value.Null()
	}
	return value.String(text)
}

// Error là error(message): một lỗi mã FAIL, đi lên ngay từ lời gọi ấy tới safe gần nhất hay tới mép của lượt chạy; at của
// nó là chỗ gọi. message đổi thành chữ, "error" khi không có.
type Error struct{}

func (*Error) Library() string { return "error" }

func (*Error) Call(m *value.Execution, message value.Value) value.Value {
	if message.IsUndefined() {
		return value.Fail(value.FailCode, "error")
	}
	text, err := m.TextOf(message)
	if err != nil {
		return value.Error(err)
	}
	return value.Fail(value.FailCode, "%s", text)
}
