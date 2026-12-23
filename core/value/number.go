package value

import "math"

// Số của chương trình: một float64, NaN và vô cực gồm cả, như JavaScript. number là kiểu Go của nó
// (22/12/2026): chữ JavaScript của số là phương thức viết hoa của number, bảng tên → chữ dựng từ chúng (wordsOf). Phép
// mà engine dùng ngoài gói (Integer, Int32, NumberText…) ở trên Value. Luật viết và đọc chữ số ở digits.go; phép toán
// (+, %, <) là việc của core/runtime.
type number float64

// NumberWords là chữ của số; không chữ nào cần lượt chạy.
var NumberWords = wordsOf(func(v Value) number { return number(math.Float64frombits(v.number)) }, readingPrice(0), nil)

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

// ---- phép đọc ----

// Các phép đọc trả kiểu Go, cho engine dùng giữa chừng; v không phải số thì như số 0, như v.Number().

// IsFinite là v không phải NaN hay vô cực.
func (v Value) IsFinite() bool {
	n := v.Number()
	return !math.IsNaN(n) && !math.IsInf(n, 0)
}

// IsInteger là v là một số nguyên hữu hạn.
func (v Value) IsInteger() bool {
	n := v.Number()
	return !math.IsInf(n, 0) && math.Trunc(n) == n
}

// IsSafeInteger là v là một số nguyên mà số kế nó cũng viết đúng được: |v| ≤ 2^53 − 1.
func (v Value) IsSafeInteger() bool {
	n := v.Number()
	return math.Trunc(n) == n && math.Abs(n) <= 1<<53-1
}

// Integer là ToIntegerOrInfinity của JavaScript: NaN là 0, vô cực giữ nguyên, số khác bỏ phần lẻ (-0 là 0).
func (v Value) Integer() float64 {
	n := v.Number()
	if n != n {
		return 0
	}
	return math.Trunc(n) + 0
}

// Int32 là ToInt32 của JavaScript: NaN và vô cực là 0, số khác bỏ phần lẻ rồi quấn vào -2^31 tới 2^31 − 1 (16.9 là
// 16, 2^32 + 16 là 16, -1 là -1).
func (v Value) Int32() int32 {
	n := v.Number()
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
func (v Value) Uint32() uint32 { return uint32(v.Int32()) }

// NumberText là chữ JavaScript viết cho số, như String(n): ít chữ số nhất đọc lại được n, có số mũ ngoài 1e-7 tới
// 1e21; -0 là "0". Số nguyên 0 tới 1023 tra bảng, không cấp phát. Engine cần chữ Go (khoá, lời báo) đọc ở đây;
// v.String() là chuỗi của một Value chuỗi.
func (v Value) NumberText() string { return numberText(v.Number()) }

// AppendNumber viết số vào b như NumberText, không cấp phát ngoài b (JSON.stringify viết thẳng vào bộ đệm của nó).
func (v Value) AppendNumber(b []byte) []byte { return appendNumber(b, v.Number()) }

// ---- chữ ----

// Đối số đổi thành số nguyên ở trong chữ (integerOf), không gọi chương trình: object hay mảng là TypeError. Một đối số
// ngoài khoảng là RangeError, với lời báo của JavaScript.

// ToString là n.toString(radix): radix từ 2 tới 36, vắng là 10.
func (n number) ToString(arguments ...Value) Value {
	radix := 10.0
	if a := argument(arguments, 0); a.kind != _undefined_ {
		r := integerOf("toString", a)
		if r.kind == _invalid_ {
			return r
		}
		radix = r.Number()
	}
	if radix < 2 || radix > 36 {
		return RangeError("toString() radix must be between 2 and 36")
	}
	if radix == 10 {
		return String(numberText(float64(n)))
	}
	return String(radixText(float64(n), int(radix)))
}

// ToFixed là n.toFixed(digits): digits từ 0 tới 100, vắng là 0; từ 1e21 trở lên viết như String(n).
func (n number) ToFixed(arguments ...Value) Value {
	digits := integerOf("toFixed", argument(arguments, 0))
	if digits.kind == _invalid_ {
		return digits
	}
	if d := digits.Number(); d < 0 || d > 100 {
		return RangeError("toFixed() digits argument must be between 0 and 100")
	}
	return String(fixedText(float64(n), int(digits.Number())))
}

// ToExponential là n.toExponential(fraction): vắng thì ít chữ số nhất đọc lại được n. Số không hữu hạn viết thành
// chữ trước khi kiểm khoảng của fraction, như JavaScript.
func (n number) ToExponential(arguments ...Value) Value {
	a := argument(arguments, 0)
	fraction := integerOf("toExponential", a)
	if fraction.kind == _invalid_ {
		return fraction
	}
	if text, nonFinite := nonFiniteText(float64(n)); nonFinite {
		return String(text)
	}
	if f := fraction.Number(); f < 0 || f > 100 {
		return RangeError("toExponential() argument must be between 0 and 100")
	}
	return String(exponentialText(float64(n), int(fraction.Number()), a.kind == _undefined_))
}

// ToPrecision là n.toPrecision(precision): vắng là String(n); precision từ 1 tới 100.
func (n number) ToPrecision(arguments ...Value) Value {
	a := argument(arguments, 0)
	if a.kind == _undefined_ {
		return String(numberText(float64(n)))
	}
	precision := integerOf("toPrecision", a)
	if precision.kind == _invalid_ {
		return precision
	}
	if text, nonFinite := nonFiniteText(float64(n)); nonFinite {
		return String(text)
	}
	if p := precision.Number(); p < 1 || p > 100 {
		return RangeError("toPrecision() argument must be between 1 and 100")
	}
	return String(precisionText(float64(n), int(precision.Number())))
}

// argument là đối số thứ i, undefined khi vắng.
func argument(arguments []Value, i int) Value {
	if i < len(arguments) {
		return arguments[i]
	}
	return Value{}
}

// integerOf là ToIntegerOrInfinity của một đối số mà không gọi chương trình: undefined, null là 0, boolean là 0 hay 1,
// chuỗi đọc như Number("…"), thời điểm là số mili giây; object, mảng là TypeError (JavaScript gọi valueOf của nó),
// loại khác là NaN tức 0. Kết quả là Number, hay lỗi.
func integerOf(word string, a Value) Value {
	n := numberOf(word, a)
	if n.kind == _invalid_ {
		return n
	}
	return Number(n.Integer())
}

// numberOf là đối số a của chữ word đổi thành số, chưa bỏ phần lẻ: không đọc ra số thì NaN; object hay mảng là
// TypeError.
func numberOf(word string, a Value) Value {
	n := math.NaN()
	switch a.kind {
	case _invalid_, _number_:
		return a
	case _null_:
		n = 0
	case _boolean_:
		n = 0
		if a.Boolean() {
			n = 1
		}
	case _text_:
		n = stringToNumber(a.rawText())
	case _datetime_:
		n = float64(a.Time().UnixMilli())
	case _object_, _array_:
		return TypeError("%s: the argument is %s, not a number: Kitwork does not call its valueOf, pass a number", word, a.Describe())
	}
	return Number(n)
}

// ---- chữ đọc thành số (trên chuỗi) ----

// ToNumber là StringToNumber của JavaScript (Number("…"), "5" * 2): khoảng trắng hai đầu bỏ đi, "" là 0, Infinity có
// dấu hay không, số nguyên 0x 0o 0b, còn lại là một số thập phân hay NaN.
func (v Value) ToNumber() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return Number(stringToNumber(v.rawText()))
	}
	return notText("ToNumber", v)
}

// ParseFloat là parseFloat(s): số thập phân dài nhất ở đầu (khoảng trắng đầu bỏ đi), hay Infinity; không có là NaN.
func (v Value) ParseFloat() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return Number(parseFloatText(v.rawText()))
	}
	return notText("ParseFloat", v)
}

// ParseInt là parseInt(s, radix): radix đã là số (vắng là NaN, nghĩa là 10). Chỗ Kitwork khác JavaScript: một số quá
// 2^53 ở cơ số không phải 10 và không phải luỹ thừa của 2 là RangeError, vì JavaScript để mỗi engine tự làm tròn các
// chữ số cuối của nó.
func (v Value) ParseInt(radix float64) Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		n, base := parseIntText(v.rawText(), radix)
		if math.Abs(n) >= 1<<53 && base != 10 && base&(base-1) != 0 {
			return RangeError("parseInt: a number past 2^53 in base %d is not exact, JavaScript leaves its last digits to each engine: read it in base 10 or a power of 2", base)
		}
		return Number(n)
	}
	return notText("ParseInt", v)
}
