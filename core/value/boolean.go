package value

// undefined, null và boolean: ba loại không mang gì ngoài chính chúng, nên không có struct chữ như Text hay Numeric.
// File này giữ cách tạo, hỏi, đọc chúng; đúng sai của mọi giá trị (Truthy) ở methods.go. Chữ của chúng
// ("undefined", "null", "true", "false") là ToString của core/runtime.

// Undefined là Value{}.
func Undefined() Value { return Value{} }

// Null là null.
func Null() Value { return Value{kind: _null_} }

// Boolean là true hoặc false.
func Boolean(b bool) Value {
	if b {
		return Value{kind: _boolean_, number: 1}
	}
	return Value{kind: _boolean_}
}

func (v Value) IsUndefined() bool { return v.kind == _undefined_ }
func (v Value) IsNull() bool      { return v.kind == _null_ }
func (v Value) IsBoolean() bool   { return v.kind == _boolean_ }

// IsNullish là v là null hay undefined: thứ mà ?? và ?. hỏi.
func (v Value) IsNullish() bool { return v.kind <= _null_ }

// Boolean là bool của v; false khi v không phải boolean. Đúng sai của một giá trị bất kỳ là Truthy.
func (v Value) Boolean() bool { return v.kind == _boolean_ && v.number == 1 }
