package global

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Number của JavaScript, một struct gọi được (17/12/2026): Call là Number(x); các chữ hỏi về một số mà không đổi đối
// số (Number.isNaN("x") là false, isNaN("x") là true); parseFloat, parseInt là chính hai hàm toàn cục (Number.parseInt
// === parseInt); các hằng là khoá. runtime.NewCallable gói nó thành một hàm: typeof Number là "function",
// arr.map(Number) được.
type Number struct{ value.Functions }

// Library là tên toàn cục của Number (value.Library).
func (*Number) Library() string { return "Number" }

// Call là Number(x): ToNumber của x, 0 khi không có đối số (Number(undefined) là NaN). Khai ...Value để thấy "không
// có đối số", nên f.length là 0, JavaScript cho 1.
func (*Number) Call(m *runtime.Machine, arguments ...value.Value) value.Value {
	if len(arguments) == 0 {
		return value.Number(0)
	}
	return runtime.ToNumber(m, arguments[0])
}

func (*Number) IsFinite(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && x.IsFinite())
}
func (*Number) IsInteger(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && x.IsInteger())
}
func (*Number) IsNaN(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && math.IsNaN(x.Number()))
}
func (*Number) IsSafeInteger(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && x.IsSafeInteger())
}

// ParseFloat, ParseInt là khoá: chính hàm toàn cục, nên Number.parseInt === parseInt như JavaScript.
func (*Number) ParseFloat() value.Value { return parseFloatFunction }
func (*Number) ParseInt() value.Value   { return parseIntFunction }

func (*Number) MAX_VALUE() value.Value         { return value.Number(math.MaxFloat64) }
func (*Number) MIN_VALUE() value.Value         { return value.Number(math.SmallestNonzeroFloat64) }
func (*Number) NaN() value.Value               { return value.Number(math.NaN()) }
func (*Number) NEGATIVE_INFINITY() value.Value { return value.Number(math.Inf(-1)) }
func (*Number) POSITIVE_INFINITY() value.Value { return value.Number(math.Inf(1)) }
func (*Number) MAX_SAFE_INTEGER() value.Value  { return value.Number(maxSafeInteger) }
func (*Number) MIN_SAFE_INTEGER() value.Value  { return value.Number(-maxSafeInteger) }
func (*Number) EPSILON() value.Value           { return value.Number(math.Nextafter(1, 2) - 1) }

// maxSafeInteger là 2^53 − 1: số nguyên lớn nhất mà số kế nó cũng viết đúng được.
const maxSafeInteger = 1<<53 - 1
