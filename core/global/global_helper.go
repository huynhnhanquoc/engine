package global

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Phần chung của các chữ (global.go là mặt tiền của gói): đối số, lỗi, năng lượng, chỉ số, độ dài, phép so bằng mà
// chữ của nhiều loại cùng dùng. Phần của riêng một tên ở <tên>.go của nó.

// notAFunction là TypeError của một hàm gọi lại (map, sort, Object.groupBy…) không phải hàm.
func notAFunction(v value.Value) error {
	return value.Errorf(value.TypeCode, "%s is not a function", v.Describe())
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

// sameValue so như Object.is: khác === ở số, NaN bằng NaN và 0 khác -0 (=== là của máy: runtime.StrictEquals;
// SameValueZero của includes ở core/value, chữ của mảng).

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

// hexDigit là giá trị của một chữ hex (0-9, a-f, A-F), 99 với byte khác: %XX của URI, \uXXXX của JSON.
func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 99
}
