package router

import (
	"math"
	"strconv"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Đối số của các chữ của router (11/12/2026). Chữ viết theo ba dạng nền của bảng chữ (core/value/struct.go):
// func(*T, ...Value) Value, func(*T, Value) Value, khoá func(*T) Value. Chữ nhận Value rồi tự kiểm bằng các hàm dưới;
// câu báo lỗi giữ đúng câu bảng chữ từng viết khi nó tự đổi kiểu ("context.text takes a string, got number").
// word là tên đầy đủ của chữ, như "context.text".

// oneText là đối số chuỗi duy nhất của word.
func oneText(word string, arguments []value.Value) (string, value.Value) {
	if len(arguments) == 1 && arguments[0].IsString() {
		return arguments[0].String(), value.Value{}
	}
	if len(arguments) != 1 {
		return "", arity(word, 1, len(arguments))
	}
	return "", value.Fail(value.TypeCode, "%s takes a string, got %s", word, arguments[0].Typeof())
}

// twoTexts là hai đối số chuỗi của word.
func twoTexts(word string, arguments []value.Value) (string, string, value.Value) {
	if len(arguments) != 2 {
		return "", "", arity(word, 2, len(arguments))
	}
	for i, argument := range arguments {
		if !argument.IsString() {
			return "", "", value.Fail(value.TypeCode, "%s takes a string as argument %d, got %s", word, i+1, argument.Typeof())
		}
	}
	return arguments[0].String(), arguments[1].String(), value.Value{}
}

// oneInteger là đối số số nguyên duy nhất của word, từ -2^31 tới 2^31-1.
func oneInteger(word string, arguments []value.Value) (int, value.Value) {
	if len(arguments) != 1 {
		return 0, arity(word, 1, len(arguments))
	}
	v := arguments[0]
	if !v.IsNumber() {
		return 0, value.Fail(value.TypeCode, "%s takes an integer, got %s", word, v.Typeof())
	}
	n := v.Number()
	if i := int32(n); float64(i) == n {
		return int(i), value.Value{}
	}
	if n != math.Trunc(n) {
		return 0, value.Fail(value.TypeCode, "%s takes an integer, got %v", word, n)
	}
	written := strconv.FormatFloat(n, 'f', -1, 64)
	switch {
	case math.IsInf(n, 1):
		written = "Infinity"
	case math.IsInf(n, -1):
		written = "-Infinity"
	case math.Abs(n) >= 1e21:
		written = strconv.FormatFloat(n, 'g', -1, 64)
	}
	return 0, value.Fail(value.RangeCode, "%s: %s is not an integer from %d to %d", word, written, math.MinInt32, math.MaxInt32)
}

func arity(word string, want, got int) value.Value {
	if want == 1 {
		return value.Fail(value.TypeCode, "%s takes 1 argument, got %d", word, got)
	}
	return value.Fail(value.TypeCode, "%s takes %d arguments, got %d", word, want, got)
}
