package value

import "math"

// undefined, null và boolean: ba loại không mang gì ngoài chính chúng, nên không có struct chữ như Text hay Numeric.
// File này giữ cách tạo, hỏi, đọc chúng, và luật đúng sai của mọi giá trị (Truthy). Chữ của chúng ("undefined",
// "null", "true", "false") là ToString của core/runtime.

// Undefined là Value{}.
func Undefined() Value { return Value{} }

// Null là null.
func Null() Value { return Value{kind: null} }

// Boolean là true hoặc false.
func Boolean(b bool) Value {
	if b {
		return Value{kind: boolean, number: 1}
	}
	return Value{kind: boolean}
}

func (v Value) IsUndefined() bool { return v.kind == undefined }
func (v Value) IsNull() bool      { return v.kind == null }
func (v Value) IsBoolean() bool   { return v.kind == boolean }

// IsNullish là v là null hay undefined: thứ mà ?? và ?. hỏi.
func (v Value) IsNullish() bool { return v.kind <= null }

// Boolean là bool của v; false khi v không phải boolean. Đúng sai của một giá trị bất kỳ là Truthy.
func (v Value) Boolean() bool { return v.kind == boolean && v.number == 1 }

// Truthy là ToBoolean của JavaScript (if, !, &&, ||, filter): undefined, null, false, 0, -0, NaN và "" là false; mọi
// thứ khác là true, kể cả object và mảng rỗng. Một lỗi là false. Không gọi gì của chương trình, nên ở đây, không ở
// runtime.
func (v Value) Truthy() bool {
	switch v.kind {
	case undefined, null, invalid:
		return false
	case boolean:
		return v.number == 1
	case number:
		n := math.Float64frombits(v.number)
		return n == n && n != 0
	case text:
		return v.number != 0 // độ dài của chuỗi
	}
	return true
}
