// Package value là giá trị của engine3, và chỉ là dữ liệu: không VM, không năng lượng, không phương thức của
// JavaScript. Phương thức JS (toLowerCase, map…), phép so sánh và phép chuyển đổi là việc của runtime. Ở đây chỉ có:
// kiểu Value, các loại, cách tạo và hỏi loại (value.go); đọc ra Go, kể cả địa chỉ lắng nghe, kích thước bộ nhớ, khoảng
// thời gian (read.go); chữ UTF-16 (text.go); object (object.go); mảng (array.go); lỗi có mã (failure.go); đóng băng
// (freeze.go); đếm byte (footprint.go); bảng chữ của struct engine (struct.go). Lời báo lỗi viết tiếng Anh.
package value

import (
	"fmt"
	"math"
	"slices"
	"time"
	"unsafe"
)

// Value là một giá trị: 32 byte, ba trường, như engine2 (đã đo 25/10/2026: nhanh hơn generics). Value{} là undefined.
// Chép một Value là chép cả ba trường: số và chuỗi là của riêng bản chép (không phép nào sửa chúng tại chỗ), object và
// mảng nằm sau con trỏ nên mọi bản chép cùng thấy một chỗ.
type Value struct {
	kind kind
	// number: bit của float64 · boolean: 0 hoặc 1 · datetime: ns từ 1970 UTC · text: độ dài chuỗi
	number uint64
	// text: *byte, byte đầu của chuỗi (đọc bằng text()) · bytes: []byte · object: *properties · array: *list ·
	// structure: con trỏ tới struct của engine · function: thứ runtime chạy · invalid: error. Chuỗi giữ con trỏ, không
	// giữ string (23/11/2026): một con trỏ trong interface không cấp phát, một string thì cấp 16 byte mỗi chuỗi, một
	// phần tư số lần cấp phát của một chương trình làm ra chữ.
	data any
}

// kind là loại của một Value. Nó không ra khỏi gói: chương trình hỏi Typeof, Go hỏi IsNumber.
type kind uint8

const (
	// --- Rỗng (v.kind <= null) ---
	undefined kind = iota // 0: undefined (Value{} mặc định)
	null                  // 1: null

	// --- Nguyên thuỷ 64-bit: giữ trong Value.number, không cấp phát Heap (v.kind <= datetime) ---
	number   // 2: float64 (bit IEEE-754 trong Value.number)
	boolean  // 3: bool (0 hoặc 1 trong Value.number)
	datetime // 4: time.Time (nanosecond từ 1970 UTC trong Value.number)

	// --- Dữ liệu tham chiếu: giữ trong Value.data ---
	text   // 5: string
	bytes  // 6: []byte
	object // 7: *properties (khoá và giá trị theo thứ tự thêm vào; object.go)
	array  // 8: *list (các phần tử; array.go)

	// --- Thực thể & Hàm của Engine: giữ trong Value.data ---
	structure // 9: con trỏ tới một struct của engine (Application, Website, RequestContext, Decision, Schema, Query…)
	function  // 10: thứ runtime chạy (hàm Go hoặc hàm JS chờ kích hoạt); value chỉ mang nó

	// --- Lỗi: giữ trong Value.data ---
	invalid // 11: error của Go, lời báo tiếng Anh: Invalid tạo bằng fmt.Errorf, Error nhận thẳng một error; Fail thêm mã, Within thêm chỗ (failure.go)
)

// Typeof là chữ typeof của JavaScript cho v. Những loại JavaScript không có (datetime, bytes, structure,
// invalid) là "object", như một Date.
func (v Value) Typeof() string {
	switch v.kind {
	case undefined:
		return "undefined"
	case number:
		return "number"
	case boolean:
		return "boolean"
	case text:
		return "string"
	case function:
		return "function"
	}
	return "object"
}

// Describe là loại của v cho lời báo: Typeof, trừ null và mảng, vì typeof của cả hai là "object" và lời báo
// "cannot set property of object" khi v là null thì đọc sai. Runtime, global dùng chung nó (18/12/2026; trước đó mỗi
// gói một bản).
func (v Value) Describe() string {
	switch v.kind {
	case null:
		return "null"
	case array:
		return "array"
	}
	return v.Typeof()
}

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

// Invalid là một lỗi, lời báo tiếng Anh dựng bằng fmt.Errorf. Chuỗi định dạng luôn là hằng: %q cho chữ người viết,
// %s cho Typeof, %d cho số nguyên, %w để bọc một lỗi của Go (value.Invalid("listen: %w", err)).
func Invalid(format string, arguments ...any) Value {
	return Error(fmt.Errorf(format, arguments...))
}

// Error là lỗi err của Go mang nguyên trong một Value, không viết lại lời báo: lỗi của os, net… đi thẳng ra chương
// trình. Cần thêm ngữ cảnh thì dùng Invalid với %w. nil là không có lỗi: Error(nil) là undefined, nên
// return value.Error(err) viết được ngay sau một lời gọi Go mà không cần if err != nil.
func Error(err error) Value {
	if err == nil {
		return Value{}
	}
	return Value{kind: invalid, data: err}
}

// Mỗi Is… hỏi v có phải một loại không; Go hỏi bằng chúng, chương trình JS hỏi bằng Typeof.

func (v Value) IsUndefined() bool { return v.kind == undefined }
func (v Value) IsNull() bool      { return v.kind == null }
func (v Value) IsNumber() bool    { return v.kind == number }
func (v Value) IsBoolean() bool   { return v.kind == boolean }
func (v Value) IsString() bool    { return v.kind == text }
func (v Value) IsBytes() bool     { return v.kind == bytes }
func (v Value) IsTime() bool      { return v.kind == datetime }
func (v Value) IsObject() bool    { return v.kind == object }
func (v Value) IsArray() bool     { return v.kind == array }
func (v Value) IsStruct() bool    { return v.kind == structure }
func (v Value) IsFunction() bool  { return v.kind == function }
func (v Value) IsInvalid() bool   { return v.kind == invalid }

// IsNullish là v là null hay undefined: thứ mà ?? và ?. hỏi.
func (v Value) IsNullish() bool { return v.kind <= null }

// Identical là v và w là cùng một thứ: cùng loại; cùng bit số (0 và -0 khác nhau, NaN cùng bit thì giống); cùng chuỗi;
// cùng chỗ sau con trỏ với object, mảng, struct, hàm, lỗi; cùng dãy byte trong bộ nhớ với bytes. Các luật bằng nhau
// của JavaScript (===, Object.is, includes) dựng trên nó, ở core/runtime. Hàm so bằng ==, nên thứ Function mang
// phải so được (một con trỏ), không phải một func của Go.
func (v Value) Identical(w Value) bool {
	if v.kind != w.kind || v.number != w.number {
		return false
	}
	switch v.kind {
	case text:
		return v.text() == w.text()
	case bytes:
		a, b := v.data.([]byte), w.data.([]byte)
		return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
	case object, array, structure, function, invalid:
		return v.data == w.data
	}
	return true
}
