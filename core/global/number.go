package global

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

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

func (*Number) IsFinite(_ *runtime.Machine, x value.Value) value.Value { return numberWhere(x, finite) }
func (*Number) IsInteger(_ *runtime.Machine, x value.Value) value.Value {
	return numberWhere(x, isInteger)
}
func (*Number) IsNaN(_ *runtime.Machine, x value.Value) value.Value {
	return numberWhere(x, math.IsNaN)
}
func (*Number) IsSafeInteger(_ *runtime.Machine, x value.Value) value.Value {
	return numberWhere(x, func(n float64) bool { return isInteger(n) && math.Abs(n) <= maxSafeInteger })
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

// numberWhere là test về x khi x là số, false khi không.
func numberWhere(x value.Value, test func(float64) bool) value.Value {
	return value.Boolean(x.IsNumber() && test(x.Number()))
}

func finite(n float64) bool    { return !math.IsNaN(n) && !math.IsInf(n, 0) }
func isInteger(n float64) bool { return !math.IsInf(n, 0) && math.Trunc(n) == n }

// NumberPrototype là chữ của một số, như Number.prototype của JavaScript: (1.5).toFixed(2) là ToFixed, this là 1.5
// (18/12/2026). Máy chọn struct này khi this là số (runtime.Prototypes).
type NumberPrototype struct{}

// ToFixed là n.toFixed(digits): digits từ 0 tới 100; từ 1e21 trở lên viết như String(n).
func (*NumberPrototype) ToFixed(m *runtime.Machine, this, digits value.Value) value.Value {
	count, err := integer(m, digits)
	if err != nil {
		return value.Error(err)
	}
	if count < 0 || count > 100 {
		return value.RangeError("toFixed() digits argument must be between 0 and 100")
	}
	return value.String(fixedText(this.Number(), int(count)))
}

// ToExponential là n.toExponential(fraction): vắng thì ít chữ số nhất đọc lại được n; số không hữu hạn viết thành
// chữ trước khi kiểm khoảng của fraction, như JavaScript.
func (*NumberPrototype) ToExponential(m *runtime.Machine, this, fraction value.Value) value.Value {
	count, err := integer(m, fraction)
	if err != nil {
		return value.Error(err)
	}
	n := this.Number()
	if text, nonFinite := runtime.NonFiniteText(n); nonFinite {
		return value.String(text)
	}
	if count < 0 || count > 100 {
		return value.RangeError("toExponential() argument must be between 0 and 100")
	}
	return value.String(exponentialText(n, int(count), fraction.IsUndefined()))
}

// ToPrecision là n.toPrecision(precision): vắng thì String(n); precision từ 1 tới 100.
func (*NumberPrototype) ToPrecision(m *runtime.Machine, this, precision value.Value) value.Value {
	n := this.Number()
	if precision.IsUndefined() {
		return value.String(runtime.NumberText(n))
	}
	count, err := integer(m, precision)
	if err != nil {
		return value.Error(err)
	}
	if text, nonFinite := runtime.NonFiniteText(n); nonFinite {
		return value.String(text)
	}
	if count < 1 || count > 100 {
		return value.RangeError("toPrecision() argument must be between 1 and 100")
	}
	return value.String(precisionText(n, int(count)))
}

// ToString là n.toString(radix): radix từ 2 tới 36, vắng là 10.
func (*NumberPrototype) ToString(m *runtime.Machine, this, radix value.Value) value.Value {
	n := this.Number()
	base := 10.0
	if !radix.IsUndefined() {
		var err error
		if base, err = integer(m, radix); err != nil {
			return value.Error(err)
		}
	}
	if base < 2 || base > 36 {
		return value.RangeError("toString() radix must be between 2 and 36")
	}
	if base == 10 {
		return value.String(runtime.NumberText(n))
	}
	return value.String(radixText(n, int(base)))
}

// ValueOf là n.valueOf(): chính n.
func (*NumberPrototype) ValueOf(_ *runtime.Machine, this value.Value) value.Value { return this }

// Cách viết một số theo chữ của Number.prototype (toFixed, toExponential, toPrecision, toString(radix)). Dời từ
// core/runtime/number.go, nay convert.go (18/12/2026): chỉ chữ của số dùng; String(n) và NonFiniteText ở lại runtime, máy cần.

// fixedText is JavaScript's n.toFixed(digits) for digits 0 to 100: the number nearest n with that many
// digits after the point, and of two as near the one further from zero, as JavaScript rounds the exact
// value n holds ((1.25).toFixed(1) is "1.3", (2.5).toFixed(0) "3", (1.005).toFixed(2) "1.00", for 1.005
// holds a little less); -0 is "0.00"; from 1e21 up, n as String(n) writes it; NaN and the infinities
// as words.
func fixedText(n float64, digits int) string {
	if text, nonFinite := runtime.NonFiniteText(n); nonFinite {
		return text
	}
	if math.Abs(n) >= 1e21 {
		return runtime.NumberText(n)
	}
	sign := ""
	if n < 0 {
		sign = "-"
	}
	scaled := new(big.Rat).SetFloat64(math.Abs(n))
	scaled.Mul(scaled, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)))
	scaled.Add(scaled, big.NewRat(1, 2))
	text := new(big.Int).Quo(scaled.Num(), scaled.Denom()).String()
	if digits == 0 {
		return sign + text
	}
	for len(text) <= digits {
		text = "0" + text
	}
	return sign + text[:len(text)-digits] + "." + text[len(text)-digits:]
}

// exponentialText is JavaScript's n.toExponential(fraction) for a finite n: one digit, a point and
// fraction more when fraction > 0, then e and the exponent with its sign ("1.25e+1", "4.941e-324");
// shortest (no argument given) writes the fewest digits that read back as n. -0 is "0e+0".
func exponentialText(n float64, fraction int, shortest bool) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	var digits string
	exponent := 0
	switch {
	case n == 0 && shortest:
		digits = "0"
	case n == 0:
		digits = strings.Repeat("0", fraction+1)
	case shortest:
		digits, exponent = shortestDigits(n)
	default:
		exact, at := exactDigits(n)
		digits, exponent = roundDigits(exact, at, fraction+1)
	}
	return sign + scientificText(digits, exponent)
}

// precisionText is JavaScript's n.toPrecision(precision) for a finite n: precision significant digits,
// with an exponent when it is below -6 or not below the precision ("1.2e+5", "1e-7"), plain otherwise
// ("12.5", "0.00012", "100"). -0 writes as 0.
func precisionText(n float64, precision int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	digits, exponent := strings.Repeat("0", precision), 0
	if n != 0 {
		exact, at := exactDigits(n)
		digits, exponent = roundDigits(exact, at, precision)
	}
	switch {
	case exponent < -6 || exponent >= precision:
		return sign + scientificText(digits, exponent)
	case exponent == precision-1:
		return sign + digits
	case exponent >= 0:
		return sign + digits[:exponent+1] + "." + digits[exponent+1:]
	}
	return sign + "0." + strings.Repeat("0", -exponent-1) + digits
}

// scientificText writes digits d₁d₂… and an exponent as d₁.d₂…e±x, the way toExponential and
// toPrecision do: no point after a single digit, the exponent's sign always written.
func scientificText(digits string, exponent int) string {
	text := digits[:1]
	if len(digits) > 1 {
		text += "." + digits[1:]
	}
	if exponent < 0 {
		return text + "e-" + strconv.Itoa(-exponent)
	}
	return text + "e+" + strconv.Itoa(exponent)
}

// exactDigits is the decimal digits of n > 0 exactly as the float64 holds it, without trailing zeros,
// and the exponent of the first: n = d₁.d₂… × 10^exponent. Every float64 has a finite decimal
// expansion of at most 767 significant digits, and strconv writes it exactly when asked for more.
func exactDigits(n float64) (string, int) {
	written := strconv.FormatFloat(n, 'e', 780, 64)
	mark := strings.IndexByte(written, 'e')
	exponent, _ := strconv.Atoi(written[mark+1:])
	digits := strings.TrimRight(written[:1]+written[2:mark], "0")
	return digits, exponent
}

// shortestDigits is as exactDigits, with the fewest digits that read back as n (what String(n) writes).
func shortestDigits(n float64) (string, int) {
	written := strconv.FormatFloat(n, 'e', -1, 64)
	mark := strings.IndexByte(written, 'e')
	exponent, _ := strconv.Atoi(written[mark+1:])
	digits := written[:1]
	if mark > 2 {
		digits += written[2:mark]
	}
	return digits, exponent
}

// roundDigits rounds exact digits to count of them: up when the first digit dropped is 5 or more,
// which, the digits being exact, also takes a tie to the larger one, as JavaScript says ((2.5) to one
// digit is 3, (1.005) to three is 1.00 for it holds 1.00499…). A carry past the first digit raises
// the exponent (9.99 to two digits is 1.0 × 10¹).
func roundDigits(digits string, exponent, count int) (string, int) {
	if len(digits) <= count {
		return digits + strings.Repeat("0", count-len(digits)), exponent
	}
	rounded := []byte(digits[:count])
	if digits[count] >= '5' {
		at := count - 1
		for at >= 0 && rounded[at] == '9' {
			rounded[at] = '0'
			at--
		}
		if at < 0 {
			return "1" + string(rounded[:count-1]), exponent + 1
		}
		rounded[at]++
	}
	return string(rounded), exponent
}

// radixText is (n).toString(radix) for a radix other than 10, as V8 writes it (DoubleToRadixCString), the engine of
// node, which the parity tests hold Kitwork to (18/11/2026): the fraction digit by digit while what is left is past
// half the gap to the next double, the last digit rounded half to even with its carry taken back through the digits
// written; the integer part by division, each digit below a double's 53 bits of precision a 0. It wrote an integer
// part from 2^63 on in decimal ((1e21).toString(16) was "1000000000000000000000") and the fraction to 52 digits
// whatever the number held ((0.1).toString(3) had 52 digits where node writes 34).
func radixText(f float64, radix int) string {
	if text, nonFinite := runtime.NonFiniteText(f); nonFinite {
		return text
	}
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	base := float64(radix)
	negative := f < 0
	if negative {
		f = -f
	}
	integer := math.Floor(f)
	fraction := f - integer
	// the fraction's digits stop at the precision of f: half the gap to the next double, at least the smallest
	delta := math.Max(math.SmallestNonzeroFloat64, 0.5*(math.Nextafter(f, math.Inf(1))-f))
	var tail []byte
	if fraction >= delta {
		tail = append(tail, '.')
		for {
			fraction *= base
			delta *= base
			digit := int(fraction)
			tail = append(tail, digits[digit])
			fraction -= float64(digit)
			if fraction > 0.5 || fraction == 0.5 && digit&1 == 1 {
				if fraction+delta > 1 {
					// round up: the carry goes back through the digits written, past the point into the integer
					for {
						last := len(tail) - 1
						if last == 0 {
							integer++
							tail = tail[:0]
							break
						}
						written := strings.IndexByte(digits, tail[last])
						if written+1 < radix {
							tail[last] = digits[written+1]
							break
						}
						tail = tail[:last]
					}
					break
				}
			}
			if fraction < delta {
				break
			}
		}
	}
	// the integer part, its last digit first: those below a double's precision are 0
	var head []byte
	for integer/base >= 1<<53 {
		integer /= base
		head = append(head, '0')
	}
	for {
		remainder := math.Mod(integer, base)
		head = append(head, digits[int(remainder)])
		integer = (integer - remainder) / base
		if integer <= 0 {
			break
		}
	}
	if negative {
		head = append(head, '-')
	}
	slices.Reverse(head)
	return string(head) + string(tail)
}
