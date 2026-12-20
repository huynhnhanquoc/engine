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
	return value.Boolean(x.IsNumber() && x.Numeric().IsFinite())
}
func (*Number) IsInteger(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && x.Numeric().IsInteger())
}
func (*Number) IsNaN(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && math.IsNaN(x.Number()))
}
func (*Number) IsSafeInteger(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsNumber() && x.Numeric().IsSafeInteger())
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

// NumberPrototype là chữ của một số, như Number.prototype của JavaScript: (1.5).toFixed(2) là ToFixed, this là 1.5
// (18/12/2026). Máy chọn struct này khi this là số (runtime.Prototypes).
type NumberPrototype struct{}

// ToFixed là n.toFixed(digits): digits từ 0 tới 100; từ 1e21 trở lên viết như String(n).
func (*NumberPrototype) ToFixed(m *runtime.Machine, this, digits value.Value) value.Value {
	count, err := integer(m, digits)
	if err != nil {
		return value.Error(err)
	}
	return this.Numeric().ToFixed(count)
}

// ToExponential là n.toExponential(fraction): vắng thì ít chữ số nhất đọc lại được n; số không hữu hạn viết thành
// chữ trước khi kiểm khoảng của fraction, như JavaScript.
func (*NumberPrototype) ToExponential(m *runtime.Machine, this, fraction value.Value) value.Value {
	count, err := integer(m, fraction)
	if err != nil {
		return value.Error(err)
	}
	return this.Numeric().ToExponential(count, fraction.IsUndefined())
}

// ToPrecision là n.toPrecision(precision): vắng thì String(n); precision từ 1 tới 100.
func (*NumberPrototype) ToPrecision(m *runtime.Machine, this, precision value.Value) value.Value {
	if precision.IsUndefined() {
		return this.Numeric().ToString()
	}
	count, err := integer(m, precision)
	if err != nil {
		return value.Error(err)
	}
	return this.Numeric().ToPrecision(count)
}

// ToString là n.toString(radix): radix từ 2 tới 36, vắng là 10.
func (*NumberPrototype) ToString(m *runtime.Machine, this, radix value.Value) value.Value {
	base := 10.0
	if !radix.IsUndefined() {
		var err error
		if base, err = integer(m, radix); err != nil {
			return value.Error(err)
		}
	}
	return this.Numeric().ToRadix(base)
}

// ValueOf là n.valueOf(): chính n.
func (*NumberPrototype) ValueOf(_ *runtime.Machine, this value.Value) value.Value { return this }
