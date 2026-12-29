package runtime

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Phép chuyển đổi của JavaScript là của lượt chạy (value.Execution: NumberOf, TextOf, Primitive, ToNumber, ToString); ở
// đây là các phép toán dùng chúng. Loại JavaScript không có theo luật engine2 đã chốt: thời điểm là số mili giây (như valueOf của Date) nhưng không
// có chữ của riêng nó (JavaScript viết nó theo múi giờ của máy chạy), bytes là chữ của các byte, hàm không có chữ (JavaScript viết mã nguồn, Kitwork không giữ).

// Các phép toán của JavaScript cho runtime: a + b, a - b…, a < b…, -a, +a. Mỗi phép theo đặc tả: ToPrimitive, rồi
// chuỗi hay số. Một vế là lỗi thì lỗi ấy là kết quả.

// add là a + b: sau ToPrimitive, một vế JavaScript đọc bằng chữ (textual) thì nối chữ của hai vế, không thì cộng số. Hàm,
// thời điểm, struct không có chữ, nên f + 1 là lỗi TYPE của TextOf: không lặng lẽ là NaN, hay là số mili giây.
func add(run *Machine, a, b value.Value) value.Value {
	if a.IsNumber() && b.IsNumber() {
		return value.Number(a.Number() + b.Number())
	}
	if a.IsString() && b.IsString() {
		return run.Join(a, b)
	}
	pa, err := run.Primitive(a, "number")
	if err != nil {
		return value.Error(err)
	}
	pb, err := run.Primitive(b, "number")
	if err != nil {
		return value.Error(err)
	}
	if textual(pa) || textual(pb) {
		sa, err := run.TextOf(pa)
		if err != nil {
			return value.Error(err)
		}
		sb, err := run.TextOf(pb)
		if err != nil {
			return value.Error(err)
		}
		return run.Join(value.String(sa), value.String(sb))
	}
	na, err := run.NumberOf(pa)
	if err != nil {
		return value.Error(err)
	}
	nb, err := run.NumberOf(pb)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(na + nb)
}

// arithmetic là a - b, a * b, a / b, a % b, a ** b (op là "-", "*", "/", "%", "**"): ToNumber của hai vế, rồi phép số
// của JavaScript (% giữ dấu của số bị chia như math.Mod; ** của ±1 với vô cực, và của mũ NaN, là NaN).
func arithmetic(run *Machine, op string, a, b value.Value) value.Value {
	x, err := run.NumberOf(a)
	if err != nil {
		return value.Error(err)
	}
	y, err := run.NumberOf(b)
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

// Relation là a < b, a > b, a <= b, a >= b (op là "<", ">", "<=", ">="): sau ToPrimitive, hai vế cùng là chữ (textual) thì
// so theo đơn vị UTF-16, như JavaScript; không thì so số, và NaN cho false. Thời điểm ở đây là số mili giây; f < "x" cần
// chữ của hàm nên là lỗi TYPE, còn f < 1 là false như JavaScript.
func Relation(run *Machine, op string, a, b value.Value) value.Value {
	pa, err := run.Primitive(a, "number")
	if err != nil {
		return value.Error(err)
	}
	pb, err := run.Primitive(b, "number")
	if err != nil {
		return value.Error(err)
	}
	var order int
	if textual(pa) && textual(pb) && !pa.IsTime() && !pb.IsTime() {
		sa, err := run.TextOf(pa)
		if err != nil {
			return value.Error(err)
		}
		sb, err := run.TextOf(pb)
		if err != nil {
			return value.Error(err)
		}
		// phần đầu chung đọc tám byte một bước như ===, tính trước theo chuỗi ngắn hơn; từ chỗ khác, các byte đọc từng đơn vị
		// tính sau, theo số đã đọc: thường vài byte; hai chuỗi dài chỉ dài khi chúng khác nhau ở những byte hỏng (mọi byte
		// hỏng là U+FFFD), đọc từng byte (≈7 ns/B)
		if n := min(len(sa), len(sb)); n >= value.SmallText {
			if failure := run.Spend(uint64(n) / value.EqualBytesPerUnit); failure.IsInvalid() {
				return failure
			}
		}
		var walked int
		order, walked = value.String(sa).Compare(value.String(sb))
		if walked >= value.SmallText {
			if failure := run.Spend(value.TextReading(walked, false)); failure.IsInvalid() {
				return failure
			}
		}
	} else {
		x, err := run.NumberOf(pa)
		if err != nil {
			return value.Error(err)
		}
		y, err := run.NumberOf(pb)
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
	n, err := run.NumberOf(a)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(-n)
}

// StrictEquals là a === b, dựng trên value.Identical (cùng loại, cùng bit, cùng chỗ sau con trỏ): số so như số (NaN
// khác mọi thứ, 0 bằng -0). Hai thời điểm không tới đây: nơi gọi báo value.ErrTimesCompared. SameValueZero (includes) và
// SameValue (Object.is) chỉ chữ của loại dùng, ở core/global/global_helper.go.
func StrictEquals(a, b value.Value) bool {
	if a.IsNumber() && b.IsNumber() {
		return a.Number() == b.Number()
	}
	return a.Identical(b)
}

// looseEquals là a == b của JavaScript: null và undefined chỉ bằng nhau; hai object (mảng, hàm, thời điểm… cũng vậy) so
// như ===, và hai thời điểm là lỗi như ở ===; một object với một giá trị nguyên thuỷ thì đổi object trước; rồi hai chuỗi
// so chữ, còn lại so số. Thời điểm và hàm không có chữ, nên so chúng với một chuỗi, số hay boolean là lỗi TYPE của phép đổi ấy.
func looseEquals(run *Machine, a, b value.Value) value.Value {
	if a.IsNullish() || b.IsNullish() {
		return value.Boolean(a.IsNullish() && b.IsNullish())
	}
	if !primitive(a) && !primitive(b) {
		if a.IsTime() && b.IsTime() {
			return value.Error(value.ErrTimesCompared)
		}
		return value.Boolean(StrictEquals(a, b))
	}
	for _, side := range [2]*value.Value{&a, &b} {
		if primitive(*side) {
			continue
		}
		p, err := run.Primitive(*side, "number")
		if err != nil {
			return value.Error(err)
		}
		if p.IsNullish() { // valueOf riêng trả null: không bằng gì
			return value.Boolean(false)
		}
		if !primitive(p) { // thời điểm, bytes, hàm, struct
			if p = run.ToString(p); p.IsInvalid() {
				return p
			}
		}
		*side = p
	}
	if a.IsString() && b.IsString() {
		if failure := run.Spend(equalWork(a, b)); failure.IsInvalid() {
			return failure
		}
		return value.Boolean(StrictEquals(a, b))
	}
	x, err := run.NumberOf(a)
	if err != nil {
		return value.Error(err)
	}
	y, err := run.NumberOf(b)
	if err != nil {
		return value.Error(err)
	}
	return value.Boolean(x == y)
}

// primitive là v là một chuỗi, một số hay một boolean.
func primitive(v value.Value) bool { return v.IsString() || v.IsNumber() || v.IsBoolean() }

// textual là v, sau ToPrimitive, JavaScript đọc bằng chữ: chuỗi, và mọi object (hàm, thời điểm, bytes, struct); số,
// boolean, null và undefined thì không.
func textual(v value.Value) bool { return !v.IsNumber() && !v.IsBoolean() && !v.IsNullish() }
