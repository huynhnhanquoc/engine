package runtime

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Phép chuyển đổi của JavaScript. Hàm viết hoa (ToBoolean, ToNumber, ToString) là cho runtime, trả value.Value (một lỗi
// khi valueOf hay toString riêng của một object ném); hàm viết thường trả kiểu Go và một error, cho các phương thức ở
// đây. Loại JavaScript không có theo luật engine2 đã chốt: thời điểm là số mili giây (như valueOf của Date) nhưng không
// có chữ của riêng nó (JavaScript viết nó theo múi giờ của máy chạy), bytes là chữ của các byte, hàm không có chữ (JavaScript viết mã nguồn, Kitwork không giữ).

// ToBoolean là giá trị đúng sai của v: undefined, null, false, 0, -0, NaN và "" là false; mọi thứ khác là true.
func ToBoolean(v value.Value) bool {
	switch {
	case v.IsNullish(), v.IsInvalid():
		return false
	case v.IsBoolean():
		return v.Boolean()
	case v.IsNumber():
		n := v.Number()
		return n == n && n != 0
	case v.IsString():
		return v.String() != ""
	}
	return true
}

// ToNumber là Number(v).
func ToNumber(run *Machine, v value.Value) value.Value {
	n, err := NumberOf(run, v)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(n)
}

// ToString là String(v).
func ToString(run *Machine, v value.Value) value.Value {
	if v.IsString() {
		return v
	}
	s, err := Text(run, v)
	if err != nil {
		return value.Error(err)
	}
	return value.String(s)
}

// NumberOf là ToNumber(v) dạng Go: số, hay lỗi khi đổi không được (valueOf riêng ném, struct của engine).
func NumberOf(run *Machine, v value.Value) (float64, error) {
	switch {
	case v.IsNumber():
		return v.Number(), nil
	case v.IsUndefined():
		return math.NaN(), nil
	case v.IsNull():
		return 0, nil
	case v.IsBoolean():
		if v.Boolean() {
			return 1, nil
		}
		return 0, nil
	case v.IsString():
		if s := v.String(); len(s) >= SmallText {
			if failure := run.Spend(uint64(len(s)) / numberBytesPerUnit); failure.IsInvalid() {
				return 0, failure.Error()
			}
		}
		return stringToNumber(v.String()), nil
	case v.IsTime():
		return float64(v.Time().UnixMilli()), nil
	case v.IsInvalid():
		return 0, v.Error()
	case v.IsObject(), v.IsArray():
		primitive, err := ToPrimitive(run, v, "number")
		if err != nil {
			return 0, err
		}
		return NumberOf(run, primitive)
	}
	return math.NaN(), nil
}

// Text là ToString(v) dạng Go: chữ, hay lỗi khi đổi không được.
func Text(run *Machine, v value.Value) (string, error) {
	switch {
	case v.IsString():
		return v.String(), nil
	case v.IsNumber():
		return NumberText(v.Number()), nil
	case v.IsUndefined():
		return "undefined", nil
	case v.IsNull():
		return "null", nil
	case v.IsBoolean():
		if v.Boolean() {
			return "true", nil
		}
		return "false", nil
	case v.IsBytes():
		return string(v.Bytes()), nil
	case v.IsInvalid():
		return "", v.Error()
	case v.IsTime():
		return "", value.Errorf(value.TypeCode, `a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()`)
	case v.IsFunction():
		return "", value.Errorf(value.TypeCode, "a function has no text: JavaScript writes its source, which Kitwork does not keep")
	case v.IsStruct():
		return "", value.Errorf(value.TypeCode, "a struct of the engine has no text")
	case v.IsArray():
		return join(run, v, ",", nil)
	}
	primitive, err := ToPrimitive(run, v, "string")
	if err != nil {
		return "", err
	}
	return Text(run, primitive)
}

// ToPrimitive là ToPrimitive của một object hay một mảng; loại khác là chính nó. Mảng là các phần tử nối bằng dấu
// phẩy. Object qua valueOf và toString riêng của nó, theo thứ tự của gợi ý (hint "string": toString trước); không có
// toString riêng thì là "[object Object]" của Object.prototype, còn valueOf của Object.prototype trả chính object, không
// phải giá trị nguyên thuỷ. Một khoá cùng tên không phải hàm thì bị bỏ qua, như JavaScript.
func ToPrimitive(run *Machine, v value.Value, hint string) (value.Value, error) {
	switch {
	case v.IsArray():
		s, err := join(run, v, ",", nil)
		return value.String(s), err
	case !v.IsObject():
		return v, nil
	}
	order := [2]string{"valueOf", "toString"}
	if hint == "string" {
		order = [2]string{"toString", "valueOf"}
	}
	for _, name := range order {
		own, found := v.Get(name)
		if !found {
			if name == "toString" {
				return value.String("[object Object]"), nil
			}
			continue
		}
		if !own.IsFunction() {
			continue
		}
		result := run.Callback(own) // valueOf, toString của chương trình: một lời gọi lại từ code của máy
		if result.IsInvalid() {
			return value.Value{}, result.Error()
		}
		if isPrimitive(result) {
			return result, nil
		}
	}
	return value.Value{}, value.Errorf(value.TypeCode, "cannot convert object to primitive value")
}

// isPrimitive là v là giá trị nguyên thuỷ của JavaScript: undefined, null, số, boolean, chuỗi.
func isPrimitive(v value.Value) bool {
	return v.IsNullish() || v.IsNumber() || v.IsBoolean() || v.IsString()
}

// Join là a.join(separator) của một mảng: chữ của từng phần tử, null và undefined là "", một mảng chứa chính nó là "".
func Join(run *Machine, v value.Value, separator string) (string, error) {
	return join(run, v, separator, nil)
}

// join là các phần tử của mảng v, mỗi cái thành chữ (undefined và null là ""), nối bằng separator: Array.prototype.join.
// seen là các mảng đang được nối ở trên: một mảng chứa chính nó là "" ở chỗ ấy, như V8, không phải vòng lặp mãi.
func join(run *Machine, v value.Value, separator string, seen []value.Value) (string, error) {
	for _, outer := range seen {
		if outer.Identical(v) {
			return "", nil
		}
	}
	seen = append(seen, v)
	var b strings.Builder
	g := Grower{run: run}
	for i := range v.Length() {
		if i > 0 {
			b.WriteString(separator)
		}
		item := v.Index(i)
		var piece string
		var err error
		switch {
		case item.IsNullish():
		case item.IsArray():
			piece, err = join(run, item, ",", seen)
		default:
			piece, err = Text(run, item)
		}
		if err != nil {
			return "", err
		}
		if b.Len()+len(piece) > MaxStringLength {
			return "", TooLong().Error()
		}
		if failure := g.Fits(uint64(b.Len() + len(separator) + len(piece))); failure.IsInvalid() {
			return "", failure.Error()
		}
		b.WriteString(piece)
	}
	return value.TextOf(b.String()).MergeSurrogates().String(), nil
}

// What a number is as text and what text is as a number, as JavaScript says. Carried over from engine2 (number.go,
// itself from the first engine, 15–16/10/2026), where each rule was checked against node.

// AppendNumber writes n as JavaScript's Number::toString does (String(n), `${n}`, "" + n, a key of an
// object): the fewest digits that read back as n, written plain from 1e-7 up to 1e21 ("1234567.5",
// "0.000001", "100000000000000000000") and with an exponent outside ("1e+21", "1e-7", "1.5e-10"); -0 is
// "0"; NaN, Infinity and -Infinity as words. It allocates nothing beyond b.
func AppendNumber(b []byte, n float64) []byte {
	if text, nonFinite := NonFiniteText(n); nonFinite {
		return append(b, text...)
	}
	if n == 0 {
		return append(b, '0')
	}
	if n == math.Trunc(n) && math.Abs(n) < 1<<53 {
		return strconv.AppendInt(b, int64(n), 10)
	}
	if n < 0 {
		b = append(b, '-')
		n = -n
	}
	// the shortest digits that read back as n, as d.ddde±x; JavaScript's k digits and point n - k
	var scratch [32]byte
	written := strconv.AppendFloat(scratch[:0], n, 'e', -1, 64)
	mark := 0
	for written[mark] != 'e' {
		mark++
	}
	exponent, negativeExponent := 0, written[mark+1] == '-'
	for _, digit := range written[mark+2:] {
		exponent = exponent*10 + int(digit-'0')
	}
	if negativeExponent {
		exponent = -exponent
	}
	var digitScratch [24]byte
	digits := append(digitScratch[:0], written[0])
	if mark > 2 {
		digits = append(digits, written[2:mark]...)
	}
	k, point := len(digits), exponent+1
	switch {
	case k <= point && point <= 21:
		b = append(b, digits...)
		for i := k; i < point; i++ {
			b = append(b, '0')
		}
	case 0 < point && point <= 21:
		b = append(append(append(b, digits[:point]...), '.'), digits[point:]...)
	case -6 < point && point <= 0:
		b = append(b, "0."...)
		for i := point; i < 0; i++ {
			b = append(b, '0')
		}
		b = append(b, digits...)
	default:
		b = append(b, digits[0])
		if k > 1 {
			b = append(append(b, '.'), digits[1:]...)
		}
		b = append(b, 'e')
		if point > 0 {
			b = append(b, '+')
		}
		b = strconv.AppendInt(b, int64(point-1), 10)
	}
	return b
}

// NumberText is AppendNumber as a string: the text JavaScript gives a number, one allocation.
func NumberText(n float64) string {
	if n >= 0 && n < float64(len(smallNumbers)) && n == math.Trunc(n) { // -0 cũng là "0", như String(-0)
		return smallNumbers[int(n)]
	}
	var scratch [32]byte
	return string(AppendNumber(scratch[:0], n))
}

// smallNumbers là chữ của các số nguyên 0 tới 1023, dựng một lần: chỉ số của một vòng lặp, một độ dài, một mã ký tự
// nối vào chuỗi ("item " + i) không cấp phát chữ của số.
var smallNumbers = func() (table [1024]string) {
	for i := range table {
		table[i] = strconv.Itoa(i)
	}
	return
}()

// NonFiniteText is the text JavaScript gives NaN, Infinity and -Infinity, and false for a finite number.
func NonFiniteText(n float64) (string, bool) {
	switch {
	case n != n:
		return "NaN", true
	case math.IsInf(n, 1):
		return "Infinity", true
	case math.IsInf(n, -1):
		return "-Infinity", true
	}
	return "", false
}

// stringToNumber is JavaScript's StringToNumber: white space around the text dropped, "" is 0,
// "Infinity" with or without a sign, 0x 0o 0b integers, else a decimal literal or NaN.
func stringToNumber(text string) float64 {
	text = value.TextOf(text).TrimSpace().String()
	if text == "" {
		return 0
	}
	switch text {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(text) > 2 && text[0] == '0' {
		base := 0
		switch text[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			return IntegerText(text[2:], base)
		}
	}
	if !decimalLiteral(text) {
		return math.NaN()
	}
	// ParseFloat reads every decimal literal the check lets through; past the largest number it gives
	// ±Infinity with ErrRange, and JavaScript gives the same
	n, _ := strconv.ParseFloat(text, 64)
	return n
}

// decimalLiteral reports [+-]? (digits [. digits?] | . digits) ([eE] [+-]? digits)?.
func decimalLiteral(text string) bool {
	end := DecimalPrefix(text)
	return end > 0 && end == len(text)
}

// DecimalPrefix is the length of the longest beginning of text that is a decimal literal, 0 when none
// is. An e without digits after it ends the number before the e ("1e" is "1", "1e+x" is "1").
func DecimalPrefix(text string) int {
	at := 0
	if at < len(text) && (text[at] == '+' || text[at] == '-') {
		at++
	}
	digits := func() int {
		start := at
		for at < len(text) && text[at] >= '0' && text[at] <= '9' {
			at++
		}
		return at - start
	}
	whole := digits()
	fraction := 0
	if at < len(text) && text[at] == '.' {
		at++
		fraction = digits()
	}
	if whole == 0 && fraction == 0 {
		return 0
	}
	end := at
	if at < len(text) && (text[at] == 'e' || text[at] == 'E') {
		at++
		if at < len(text) && (text[at] == '+' || text[at] == '-') {
			at++
		}
		if digits() > 0 {
			end = at
		}
	}
	return end
}

// IntegerText reads digits in a base from 2 to 36, of any length: the nearest number to the integer
// they write. No digit, or one the base does not have, is NaN.
func IntegerText(digits string, base int) float64 {
	if digits == "" {
		return math.NaN()
	}
	for at := 0; at < len(digits); at++ {
		if DigitValue(digits[at]) >= base {
			return math.NaN()
		}
	}
	if n, err := strconv.ParseUint(digits, base, 64); err == nil {
		return float64(n)
	}
	whole, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return math.NaN()
	}
	n, _ := new(big.Float).SetInt(whole).Float64()
	return n
}

// DigitValue is the value of one digit character in bases up to 36 (0-9, a-z, A-Z), 99 for any other byte.
func DigitValue(character byte) int {
	switch {
	case character >= '0' && character <= '9':
		return int(character - '0')
	case character >= 'a' && character <= 'z':
		return int(character-'a') + 10
	case character >= 'A' && character <= 'Z':
		return int(character-'A') + 10
	}
	return 99
}

// Các phép toán của JavaScript cho runtime: a + b, a - b…, a < b…, -a, +a. Mỗi phép theo đặc tả: ToPrimitive, rồi
// chuỗi hay số. Một vế là lỗi thì lỗi ấy là kết quả.

// add là a + b: sau ToPrimitive, một vế là chuỗi thì nối chữ của hai vế, không thì cộng số.
func add(run *Machine, a, b value.Value) value.Value {
	if a.IsNumber() && b.IsNumber() {
		return value.Number(a.Number() + b.Number())
	}
	if a.IsString() && b.IsString() {
		return concatenate(a.String(), b.String())
	}
	pa, err := ToPrimitive(run, a, "number")
	if err != nil {
		return value.Error(err)
	}
	pb, err := ToPrimitive(run, b, "number")
	if err != nil {
		return value.Error(err)
	}
	if pa.IsString() || pb.IsString() {
		sa, err := Text(run, pa)
		if err != nil {
			return value.Error(err)
		}
		sb, err := Text(run, pb)
		if err != nil {
			return value.Error(err)
		}
		return concatenate(sa, sb)
	}
	na, err := NumberOf(run, pa)
	if err != nil {
		return value.Error(err)
	}
	nb, err := NumberOf(run, pb)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(na + nb)
}

// concatenate nối hai chuỗi, gộp một nửa cặp cuối a với nửa cặp đầu b thành một ký tự, như mọi chuỗi của Kitwork.
func concatenate(a, b string) value.Value {
	if len(a)+len(b) > MaxStringLength {
		return TooLong()
	}
	return value.TextOf(a).Concat(value.TextOf(b))
}

// arithmetic là a - b, a * b, a / b, a % b, a ** b (op là "-", "*", "/", "%", "**"): ToNumber của hai vế, rồi phép số
// của JavaScript (% giữ dấu của số bị chia như math.Mod; ** của ±1 với vô cực, và của mũ NaN, là NaN).
func arithmetic(run *Machine, op string, a, b value.Value) value.Value {
	x, err := NumberOf(run, a)
	if err != nil {
		return value.Error(err)
	}
	y, err := NumberOf(run, b)
	if err != nil {
		return value.Error(err)
	}
	switch op {
	case "-":
		return value.Number(x - y)
	case "*":
		return value.Number(x * y)
	case "/":
		return value.Number(x / y)
	case "%":
		return value.Number(remainder(x, y))
	case "**":
		if y != y || (math.Abs(x) == 1 && math.IsInf(y, 0)) {
			return value.Number(math.NaN())
		}
		return value.Number(math.Pow(x, y))
	}
	return value.TypeError("no operator %q", op)
}

// remainder là x % y của JavaScript. Hai số nguyên dương dưới 2^53 (i % 7 của một vòng lặp) lấy phần dư nguyên: đúng
// từng bit với math.Mod ở đó, mà math.Mod chạy một vòng frexp/ldexp cho mọi số thực, 54% thời gian của vòng lặp trần
// đo 19/12/2026 (engine2 có đường này, engine3 thì chưa). Số âm, số lẻ, 0, NaN, Infinity và từ 2^53 đi math.Mod.
func remainder(x, y float64) float64 {
	if x > 0 && y > 0 && x < 1<<53 && y < 1<<53 {
		if dividend, divisor := int64(x), int64(y); float64(dividend) == x && float64(divisor) == y {
			return float64(dividend % divisor)
		}
	}
	return math.Mod(x, y)
}

// Relation là a < b, a > b, a <= b, a >= b (op là "<", ">", "<=", ">="): sau ToPrimitive, hai chuỗi so theo đơn vị
// UTF-16, như JavaScript; không thì so số, và NaN cho false.
func Relation(run *Machine, op string, a, b value.Value) value.Value {
	pa, err := ToPrimitive(run, a, "number")
	if err != nil {
		return value.Error(err)
	}
	pb, err := ToPrimitive(run, b, "number")
	if err != nil {
		return value.Error(err)
	}
	var order int
	if pa.IsString() && pb.IsString() {
		sa, sb := pa.String(), pb.String()
		// phần đầu chung đọc tám byte một bước như ===, tính trước theo chuỗi ngắn hơn; từ chỗ khác, các byte đọc từng đơn vị
		// tính sau, theo số đã đọc: thường vài byte; hai chuỗi dài chỉ dài khi chúng khác nhau ở những byte hỏng (mọi byte
		// hỏng là U+FFFD), đọc từng byte (≈7 ns/B)
		if n := min(len(sa), len(sb)); n >= SmallText {
			if failure := run.Spend(uint64(n) / EqualBytesPerUnit); failure.IsInvalid() {
				return failure
			}
		}
		var walked int
		order, walked = value.TextOf(sa).Compare(value.TextOf(sb))
		if walked >= SmallText {
			if failure := run.Spend(uint64(walked) / textBytesPerUnit); failure.IsInvalid() {
				return failure
			}
		}
	} else {
		x, err := NumberOf(run, pa)
		if err != nil {
			return value.Error(err)
		}
		y, err := NumberOf(run, pb)
		if err != nil {
			return value.Error(err)
		}
		if x != x || y != y {
			return value.Boolean(false)
		}
		switch {
		case x < y:
			order = -1
		case x > y:
			order = 1
		}
	}
	switch op {
	case "<":
		return value.Boolean(order < 0)
	case ">":
		return value.Boolean(order > 0)
	case "<=":
		return value.Boolean(order <= 0)
	case ">=":
		return value.Boolean(order >= 0)
	}
	return value.TypeError("no operator %q", op)
}

// negate là -a: ToNumber rồi đổi dấu (-0 của 0, như JavaScript).
func negate(run *Machine, a value.Value) value.Value {
	n, err := NumberOf(run, a)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(-n)
}

// StrictEquals là a === b, dựng trên value.Identical (cùng loại, cùng bit, cùng chỗ sau con trỏ): số so như số (NaN
// khác mọi thứ, 0 bằng -0); thời điểm là giá trị, hai cái cùng một mốc là bằng nhau. SameValueZero (includes) và
// SameValue (Object.is) chỉ chữ của loại dùng, ở core/global/global_helper.go.
func StrictEquals(a, b value.Value) bool {
	if a.IsNumber() && b.IsNumber() {
		return a.Number() == b.Number()
	}
	return a.Identical(b)
}
