package value

import (
	"math"
	"slices"
	"time"
	"unsafe"
)

// Undefined là Value{}.
func Undefined() Value { return Value{} }

// Null là null.
func Null() Value { return Value{kind: null} }

// Number là một số: float64, NaN và Infinity gồm cả.
func Number(f float64) Value { return Value{kind: number, number: math.Float64bits(f)} }

// Boolean là true hoặc false.
func Boolean(b bool) Value {
	if b {
		return Value{kind: boolean, number: 1}
	}
	return Value{kind: boolean}
}

// Time là một thời điểm, giữ bằng nanosecond từ 1970 UTC: múi giờ và đồng hồ đơn điệu của t không đi theo, đọc lại
// là UTC (múi giờ là việc của application). Ngoài khoảng int64 nanosecond chứa được, năm 1678 tới 2262, là lỗi.
func Time(t time.Time) Value {
	if t.Before(earliest) || t.After(latest) {
		return RangeError("time %s is outside the years 1678 to 2262", t.UTC().Format(time.RFC3339))
	}
	return Value{kind: datetime, number: uint64(t.UnixNano())}
}

// earliest và latest là hai đầu của khoảng Time giữ được.
var earliest, latest = time.Unix(0, math.MinInt64), time.Unix(0, math.MaxInt64)

// String là một chuỗi. Đặt tên như JavaScript; đọc lại bằng v.String(). Giữ byte đầu và độ dài (value.go): không cấp
// phát, và vẫn giữ byte của s sống như chính s.
func String(s string) Value {
	if s == "" {
		return Value{kind: text, data: (*byte)(nil)}
	}
	return Value{kind: text, number: uint64(len(s)), data: unsafe.StringData(s)}
}

// Bytes là một dãy byte, giữ bản chép của b: sửa b sau đó không sửa Value. Không phép nào ghi vào nó tại chỗ (đọc ra
// cũng là bản chép), nên dùng chung giữa các request mà không cần cờ đóng băng.
func Bytes(b []byte) Value { return Value{kind: bytes, data: slices.Clone(b)} }

// Function là một hàm: callable là thứ runtime chạy; value chỉ mang nó.
func Function(callable any) Value { return Value{kind: function, data: callable} }

// Struct là một struct của engine (Website, Application, Context…), mang bằng con trỏ: chương trình đọc khoá và gọi chữ
// của nó. Lần đầu gặp một loại *T, nó dựng các chữ JS của loại ấy (Words, struct.go), một lần cho cả engine: Go biết *T
// ở đây, nên mỗi chữ là hàm Go gọi thẳng, không qua reflect, kể cả struct có Key (khoá guard đặt). Số thứ tự của bảng ghi
// vào giá trị, nên runtime tra bảng của nó bằng một phép lấy phần tử. Gói một lần tốn một lần tra kiểu (~10 ns): giá
// trị của một struct đọc nhiều lần mỗi request (context) nên được gói một lần rồi giữ.
func Struct[T any](pointer *T) Value {
	return Value{kind: structure, number: wordsFor[T]().index, data: pointer}
}
