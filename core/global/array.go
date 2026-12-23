package global

import (
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Array của JavaScript, một struct gọi được (17/12/2026): Array(…) dựng một mảng; Array.isArray, Array.from, Array.of.
// Chữ của một mảng (arr.map, arr.push) là chữ của Value (core/value/array.go).
type Array struct{ value.Functions }

// Library là tên toàn cục của Array (value.Library).
func (*Array) Library() string { return "Array" }

// Call là Array(…): Array() là [], Array(a, b, …) là mảng các đối số, Array("3") là ["3"], Array(n) của một số là n lỗ
// của JavaScript: n phần tử undefined mang dấu lỗ, nên Array(n).fill(0) là của JavaScript, còn Array(n).map(f) là lỗi
// cho tới khi mảng được điền kín. Một số không phải độ dài là RangeError như JavaScript; quá 2^24 là lỗi của Kitwork
// (maxArrayLength). f.length là 0, JavaScript cho 1.
func (*Array) Call(m *value.Execution, arguments ...value.Value) value.Value {
	if len(arguments) != 1 || !arguments[0].IsNumber() {
		return value.Array(arguments...)
	}
	n := arguments[0].Number()
	if n != math.Trunc(n) || n < 0 {
		return value.RangeError("invalid array length")
	}
	if err := arrayLength(n); err != nil {
		return value.Error(err)
	}
	if failure := m.Room(uint64(n) * value.ItemBytes); failure.IsInvalid() {
		return failure
	}
	holes := value.Array()
	holes.Push(make([]value.Value, int(n))...)
	return holes.WithHoles()
}

// IsArray là Array.isArray(x).
func (*Array) IsArray(_ *value.Execution, x value.Value) value.Value {
	return value.Boolean(x.IsArray())
}

// From là Array.from(items, map): các phần tử của một mảng (đọc dần, như iterator của mảng), các ký tự của một chuỗi,
// các byte của bytes (mỗi byte một số), hay các khoá 0 tới length − 1 của một object giống mảng ({ length: 2 } là
// [undefined, undefined]); mỗi phần tử qua map(phần tử, chỉ số) khi có map, ngay khi được đọc. Số, boolean, thời điểm
// không có phần tử: []. null và undefined là lỗi như JavaScript; một hàm cũng vậy (JavaScript đọc nó như một object có
// length là số tham số), và một struct của engine. f.length là 2, JavaScript cho 1.
func (*Array) From(m *value.Execution, items, mapper value.Value) value.Value {
	if !mapper.IsUndefined() && !mapper.IsFunction() {
		return value.Error(notAFunction(mapper))
	}
	length := func() int { return 0 }
	var at func(i int) value.Value
	switch {
	case items.IsNullish():
		return value.TypeError("%s is not iterable", items.Describe())
	case items.IsStruct():
		return value.Error(runtime.NotData(items))
	case items.IsFunction():
		return value.TypeError("Array.from cannot read a function as a list of items")
	case items.IsArray():
		length, at = items.Len, items.Index
	case items.IsString():
		if failure := m.Room(uint64(utf8.RuneCountInString(items.String())) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		points := runtime.CodePoints(items.String())
		length, at = func() int { return len(points) }, func(i int) value.Value { return points[i] }
	case items.IsBytes():
		data := items.Bytes()
		length, at = func() int { return len(data) }, func(i int) value.Value { return value.Number(float64(data[i])) }
	case items.IsObject():
		n, err := lengthOf(m, items)
		if err != nil {
			return value.Error(err)
		}
		if failure := m.Room(uint64(n) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		length = func() int { return n }
		at = func(i int) value.Value {
			item, _ := items.Get(strconv.Itoa(i))
			return item
		}
	}
	out := value.Array()
	if mapper.IsFunction() { // các phần tử map đã làm: runtime thấy chúng khi đếm lại trong lúc map chạy
		defer m.LetGo(m.Keep(value.Kept{Items: &[]value.Value{out}}))
	}
	if failure := m.Spend(uint64(length()) * runtime.FromItemUnits); failure.IsInvalid() {
		return failure
	}
	for i := 0; i < length(); i++ {
		if i >= maxArrayLength {
			return value.Error(arrayLength(maxArrayLength + 1)) // map thêm vào mảng nguồn mãi
		}
		item := at(i)
		if mapper.IsFunction() {
			if item = m.Callback(mapper, item, value.Number(float64(i))); item.IsInvalid() {
				return item
			}
		}
		out.Push(item)
	}
	return out
}

// Of là Array.of(…): mảng các đối số.
func (*Array) Of(_ *value.Execution, arguments ...value.Value) value.Value {
	return value.Array(arguments...)
}

// maxArrayLength là số phần tử nhiều nhất một hàm có sẵn dựng một mảng từ một độ dài (Array.from({ length: n })):
// 2^24 phần tử là 384 MB giá trị. Quá nó là lỗi trước khi cấp phát; quá 2^32 − 1 là RangeError của chính JavaScript.
const maxArrayLength = 1 << 24

// arrayLength kiểm một độ dài sắp dựng.
func arrayLength(length float64) error {
	switch {
	case length > math.MaxUint32:
		return value.Errorf(value.RangeCode, "invalid array length")
	case length > maxArrayLength:
		return value.Errorf(value.RangeCode, "an array of %s items is more than the %d Kitwork makes at once", value.Number(length).NumberText(), maxArrayLength)
	}
	return nil
}
