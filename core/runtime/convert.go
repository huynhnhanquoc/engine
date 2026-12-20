package runtime

import (
	"math"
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
		return value.TextOf(v.String()).ToNumber().Number(), nil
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
		return value.NumericOf(v.Number()).String(), nil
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
