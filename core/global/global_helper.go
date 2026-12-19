package global

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Phần chung của các chữ (global.go là mặt tiền của gói): đối số, lỗi, năng lượng, chỉ số, độ dài, phép so bằng mà
// chữ của nhiều loại cùng dùng. Phần của riêng một tên ở <tên>.go của nó.

// argument là đối số thứ i, undefined khi vắng.
func argument(arguments []value.Value, i int) value.Value {
	if i < len(arguments) {
		return arguments[i]
	}
	return value.Undefined()
}

// notAFunction là TypeError của một hàm gọi lại (map, sort, Object.groupBy…) không phải hàm.
func notAFunction(v value.Value) error {
	return value.Errorf(value.TypeCode, "%s is not a function", v.Describe())
}

// spend tính units năng lượng cho việc một chữ đã làm rồi trả result, hay lỗi ENERGY_LIMIT khi hết; result là lỗi thì
// trả nó, không tính.
func spend(m *runtime.Machine, units uint64, result value.Value) value.Value {
	if units == 0 || result.IsInvalid() {
		return result
	}
	if failure := m.Spend(units); failure.IsInvalid() {
		return failure
	}
	return result
}

// integer là ToIntegerOrInfinity(v): v đổi thành số, NaN là 0, vô cực giữ nguyên, số khác bỏ phần lẻ. Chỉ số và đếm
// của chữ chuỗi, mảng, số đọc qua nó.
func integer(m *runtime.Machine, v value.Value) (float64, error) {
	n, err := runtime.NumberOf(m, v)
	if err != nil {
		return 0, err
	}
	return toIntegerOrInfinity(n), nil
}

// relativeIndex là chỉ số tương đối của slice và at (chuỗi và mảng): số âm đếm từ cuối, kết quả kẹp vào 0..length.
func relativeIndex(n float64, length int) int {
	i := toIntegerOrInfinity(n)
	if i < 0 {
		i += float64(length)
		if i < 0 {
			return 0
		}
	}
	if i > float64(length) {
		return length
	}
	return int(i)
}

// clampIndex là của substring: số âm là 0, quá cuối là cuối.
func clampIndex(n float64, length int) int {
	i := toIntegerOrInfinity(n)
	if i < 0 {
		return 0
	}
	if i > float64(length) {
		return length
	}
	return int(i)
}

// toLength là ToLength của JavaScript: phần nguyên, 0 cho NaN và số âm, tối đa 2^53 − 1.
func toLength(n float64) float64 {
	n = math.Trunc(n)
	if !(n > 0) {
		return 0
	}
	return math.Min(n, maxSafeInteger)
}

// lengthOf là độ dài của một object giống mảng ({ length: 2, 0: "a" }): khoá length đổi thành số rồi ToLength, đã kiểm.
func lengthOf(m *runtime.Machine, o value.Value) (int, error) {
	l, _ := o.Get("length")
	n, err := runtime.NumberOf(m, l)
	if err != nil {
		return 0, err
	}
	length := toLength(n)
	if err := arrayLength(length); err != nil {
		return 0, err
	}
	return int(length), nil
}

// Hai phép so bằng của JavaScript chỉ chữ của loại dùng (=== là của máy: runtime.StrictEquals). Chúng chỉ khác === ở
// số: sameValueZero (includes) coi NaN bằng NaN và 0 bằng -0; sameValue (Object.is) coi NaN bằng NaN và 0 khác -0.

// sameValueZero là a và b bằng nhau như includes so.
func sameValueZero(a, b value.Value) bool {
	if a.IsNumber() && b.IsNumber() {
		x, y := a.Number(), b.Number()
		return x == y || x != x && y != y
	}
	return a.Identical(b)
}

// sameValue là Object.is(a, b).
func sameValue(a, b value.Value) bool {
	if a.IsNumber() && b.IsNumber() {
		x, y := a.Number(), b.Number()
		if x != x || y != y {
			return x != x && y != y
		}
		return x == y && math.Signbit(x) == math.Signbit(y)
	}
	return a.Identical(b)
}

// Ba phép số của JavaScript chỉ chữ dùng (dời từ core/runtime/convert.go, 19/12/2026; máy không có phép bit).

// toUint32 là ToUint32 của một số: NaN và vô cực là 0, số khác bỏ phần lẻ rồi quấn vào 0 tới 2^32 − 1.
func toUint32(n float64) uint32 { return uint32(toInt32(n)) }

// toIntegerOrInfinity is JavaScript's ToIntegerOrInfinity of a number: NaN is 0, an infinity itself,
// any other number without its fraction (-0 is 0).
func toIntegerOrInfinity(n float64) float64 {
	if n != n {
		return 0
	}
	return math.Trunc(n) + 0
}

// toInt32 is JavaScript's ToInt32 of a number: NaN and the infinities are 0, any other number loses its
// fraction and wraps into -2^31 to 2^31 - 1 (16.9 is 16, 2^32 + 16 is 16, -1 is -1).
func toInt32(n float64) int32 {
	if n != n || math.IsInf(n, 0) {
		return 0
	}
	n = math.Mod(math.Trunc(n), 1<<32)
	if n < 0 {
		n += 1 << 32
	}
	return int32(uint32(n))
}
