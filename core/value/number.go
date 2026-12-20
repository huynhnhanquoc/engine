package value

import "math"

// Số của chương trình: một float64, NaN và vô cực gồm cả, như JavaScript. File này là cửa duy nhất tới luật của số
// (digits.go): tạo, hỏi loại, đọc ra Go, rồi Numeric với các chữ của số. ToNumber, ToString của một giá trị bất kỳ
// (gọi valueOf, tính năng lượng) là việc của core/runtime; phép toán (+, %, <) cũng vậy.

// Number là một số: float64, NaN và Infinity gồm cả.
func Number(f float64) Value { return Value{kind: _number_, number: math.Float64bits(f)} }

func (v Value) IsNumber() bool { return v.kind == _number_ }

// Number là số của v; 0 khi v không phải số.
func (v Value) Number() float64 {
	if v.kind != _number_ {
		return 0
	}
	return math.Float64frombits(v.number)
}

// ---- Numeric: chữ của số ----

// Numeric là một số của chương trình, nhìn như một struct, như Text với chuỗi. Phép của nó có hai loại:
//   - phép đọc trả kiểu Go (Float, String, Integer, Int32, Uint32, IsFinite…): engine dùng giữa chừng, như một chỉ số;
//   - chữ trả Value (ToString, ToFixed, ToExponential, ToPrecision, ToRadix): cái chương trình nhận được. Một đối số
//     ngoài khoảng JavaScript cho là RangeError, với lời báo của JavaScript.
//
// Đối số của chữ đã là số (ToIntegerOrInfinity làm trước, ở core/global, vì nó gọi valueOf).
type Numeric struct{ n float64 }

// NumericOf là Numeric của f.
func NumericOf(f float64) Numeric { return Numeric{f} }

// Numeric là Numeric của v; số 0 khi v không phải số, như v.Number().
func (v Value) Numeric() Numeric { return Numeric{v.Number()} }

// ---- phép đọc ----

// Float là số Numeric giữ.
func (x Numeric) Float() float64 { return x.n }

// IsFinite là x không phải NaN hay vô cực.
func (x Numeric) IsFinite() bool { return !math.IsNaN(x.n) && !math.IsInf(x.n, 0) }

// IsInteger là x là một số nguyên hữu hạn.
func (x Numeric) IsInteger() bool { return !math.IsInf(x.n, 0) && math.Trunc(x.n) == x.n }

// IsSafeInteger là x là một số nguyên mà số kế nó cũng viết đúng được: |x| ≤ 2^53 − 1.
func (x Numeric) IsSafeInteger() bool { return x.IsInteger() && math.Abs(x.n) <= 1<<53-1 }

// Integer là ToIntegerOrInfinity của JavaScript: NaN là 0, vô cực giữ nguyên, số khác bỏ phần lẻ (-0 là 0).
func (x Numeric) Integer() float64 {
	if x.n != x.n {
		return 0
	}
	return math.Trunc(x.n) + 0
}

// Int32 là ToInt32 của JavaScript: NaN và vô cực là 0, số khác bỏ phần lẻ rồi quấn vào -2^31 tới 2^31 − 1 (16.9 là
// 16, 2^32 + 16 là 16, -1 là -1).
func (x Numeric) Int32() int32 {
	n := x.n
	if n != n || math.IsInf(n, 0) {
		return 0
	}
	n = math.Mod(math.Trunc(n), 1<<32)
	if n < 0 {
		n += 1 << 32
	}
	return int32(uint32(n))
}

// Uint32 là ToUint32 của JavaScript: như Int32, quấn vào 0 tới 2^32 − 1.
func (x Numeric) Uint32() uint32 { return uint32(x.Int32()) }

// String là chữ JavaScript viết cho x, như String(x): ít chữ số nhất đọc lại được x, có số mũ ngoài 1e-7 tới 1e21;
// -0 là "0". Số nguyên 0 tới 1023 tra bảng, không cấp phát. Engine cần chữ Go (khoá, lời báo) đọc ở đây.
func (x Numeric) String() string { return numberText(x.n) }

// Append viết x vào b như String(x), không cấp phát ngoài b (JSON.stringify viết thẳng vào bộ đệm của nó).
func (x Numeric) Append(b []byte) []byte { return appendNumber(b, x.n) }

// ---- chữ ----

// ToString là String(x) cho chương trình.
func (x Numeric) ToString() Value { return String(numberText(x.n)) }

// ToFixed là x.toFixed(digits): digits từ 0 tới 100; từ 1e21 trở lên viết như String(x).
func (x Numeric) ToFixed(digits float64) Value {
	if digits < 0 || digits > 100 {
		return RangeError("toFixed() digits argument must be between 0 and 100")
	}
	return String(fixedText(x.n, int(digits)))
}

// ToExponential là x.toExponential(fraction); shortest khi đối số vắng: ít chữ số nhất đọc lại được x. Số không hữu
// hạn viết thành chữ trước khi kiểm khoảng của fraction, như JavaScript.
func (x Numeric) ToExponential(fraction float64, shortest bool) Value {
	if text, nonFinite := nonFiniteText(x.n); nonFinite {
		return String(text)
	}
	if fraction < 0 || fraction > 100 {
		return RangeError("toExponential() argument must be between 0 and 100")
	}
	return String(exponentialText(x.n, int(fraction), shortest))
}

// ToPrecision là x.toPrecision(precision) khi có đối số (vắng là ToString): precision từ 1 tới 100.
func (x Numeric) ToPrecision(precision float64) Value {
	if text, nonFinite := nonFiniteText(x.n); nonFinite {
		return String(text)
	}
	if precision < 1 || precision > 100 {
		return RangeError("toPrecision() argument must be between 1 and 100")
	}
	return String(precisionText(x.n, int(precision)))
}

// ToRadix là x.toString(radix): radix từ 2 tới 36; 10 là ToString.
func (x Numeric) ToRadix(radix float64) Value {
	if radix < 2 || radix > 36 {
		return RangeError("toString() radix must be between 2 and 36")
	}
	if radix == 10 {
		return x.ToString()
	}
	return String(radixText(x.n, int(radix)))
}

// ---- chữ đọc thành số (trên Text) ----

// ToNumber là StringToNumber của JavaScript (Number("…"), "5" * 2): khoảng trắng hai đầu bỏ đi, "" là 0, Infinity có
// dấu hay không, số nguyên 0x 0o 0b, còn lại là một số thập phân hay NaN.
func (t Text) ToNumber() Value { return Number(stringToNumber(t.s)) }

// ParseFloat là parseFloat(t): số thập phân dài nhất ở đầu (khoảng trắng đầu bỏ đi), hay Infinity; không có là NaN.
func (t Text) ParseFloat() Value { return Number(parseFloatText(t.s)) }

// ParseInt là parseInt(t, radix): radix đã là số (vắng là NaN, nghĩa là 10). Chỗ Kitwork khác JavaScript: một số quá
// 2^53 ở cơ số không phải 10 và không phải luỹ thừa của 2 là RangeError, vì JavaScript để mỗi engine tự làm tròn các
// chữ số cuối của nó.
func (t Text) ParseInt(radix float64) Value {
	n, base := parseIntText(t.s, radix)
	if math.Abs(n) >= 1<<53 && base != 10 && base&(base-1) != 0 {
		return RangeError("parseInt: a number past 2^53 in base %d is not exact, JavaScript leaves its last digits to each engine: read it in base 10 or a power of 2", base)
	}
	return Number(n)
}
