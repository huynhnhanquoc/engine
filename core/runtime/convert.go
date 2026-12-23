package runtime

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Phép chuyển đổi của JavaScript. Hàm viết hoa (ToNumber, ToString) là cho runtime, trả value.Value (một lỗi
// khi valueOf hay toString riêng của một object ném); hàm viết thường trả kiểu Go và một error, cho các phương thức ở
// đây. Loại JavaScript không có theo luật engine2 đã chốt: thời điểm là số mili giây (như valueOf của Date) nhưng không
// có chữ của riêng nó (JavaScript viết nó theo múi giờ của máy chạy), bytes là chữ của các byte, hàm không có chữ (JavaScript viết mã nguồn, Kitwork không giữ).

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

// NumberOf là ToNumber(v) dạng Go, Text là ToString(v) dạng Go, ToPrimitive của một object hay một mảng: việc của lượt
// chạy (value.Execution), máy và core/global gọi qua đây.
func NumberOf(run *Machine, v value.Value) (float64, error) { return run.NumberOf(v) }

func Text(run *Machine, v value.Value) (string, error) { return run.TextOf(v) }

func ToPrimitive(run *Machine, v value.Value, hint string) (value.Value, error) {
	return run.Primitive(v, hint)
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
	if len(a)+len(b) > value.MaxStringLength {
		return value.TooLong()
	}
	return value.String(a).Concat(value.String(b))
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
