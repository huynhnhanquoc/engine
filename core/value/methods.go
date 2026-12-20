package value

import "math"

// Tương tác chung: phương thức của Value mà nhiều loại cùng có, như JavaScript (typeof, ===, đúng sai, .length). Mỗi
// phương thức là một switch theo kind; luật riêng của một loại ở file của loại ấy (text.go, number.go, array.go…).
// Phương thức chỉ một loại có (TrimSpace, Push, Get…) ở file của loại ấy, không ở đây.

// Typeof là chữ typeof của JavaScript cho v. Những loại JavaScript không có (datetime, bytes, structure,
// invalid) là "object", như một Date.
func (v Value) Typeof() string {
	switch v.kind {
	case _undefined_:
		return "undefined"
	case _number_:
		return "number"
	case _boolean_:
		return "boolean"
	case _text_:
		return "string"
	case _function_:
		return "function"
	}
	return "object"
}

// Describe là loại của v cho lời báo: Typeof, trừ null và mảng, vì typeof của cả hai là "object" và lời báo
// "cannot set property of object" khi v là null thì đọc sai. Runtime, global dùng chung nó (18/12/2026; trước đó mỗi
// gói một bản).
func (v Value) Describe() string {
	switch v.kind {
	case _null_:
		return "null"
	case _array_:
		return "array"
	}
	return v.Typeof()
}

// Identical là v và w là cùng một thứ: cùng loại; cùng bit số (0 và -0 khác nhau, NaN cùng bit thì giống); cùng chuỗi;
// cùng chỗ sau con trỏ với object, mảng, struct, hàm, lỗi; cùng dãy byte trong bộ nhớ với bytes. Các luật bằng nhau
// của JavaScript (===, Object.is, includes) dựng trên nó, ở core/runtime. Hàm so bằng ==, nên thứ Function mang
// phải so được (một con trỏ), không phải một func của Go.
func (v Value) Identical(w Value) bool {
	if v.kind != w.kind || v.number != w.number {
		return false
	}
	switch v.kind {
	case _text_:
		return v.rawText() == w.rawText()
	case _bytes_:
		a, b := v.data.([]byte), w.data.([]byte)
		return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
	case _object_, _array_, _structure_, _function_, _invalid_:
		return v.data == w.data
	}
	return true
}

// Truthy là ToBoolean của JavaScript (if, !, &&, ||, filter): undefined, null, false, 0, -0, NaN và "" là false; mọi
// thứ khác là true, kể cả object và mảng rỗng. Một lỗi là false. Không gọi gì của chương trình, nên ở đây, không ở
// runtime.
func (v Value) Truthy() bool {
	switch v.kind {
	case _undefined_, _null_, _invalid_:
		return false
	case _boolean_:
		return v.number == 1
	case _number_:
		n := math.Float64frombits(v.number)
		return n == n && n != 0
	case _text_:
		return v.number != 0 // độ dài của chuỗi
	}
	return true
}

// Len là số phần tử của mảng v cho Go; 0 khi v không phải mảng. Chương trình đọc Length.
func (v Value) Len() int {
	l := v.list()
	if l == nil {
		return 0
	}
	return len(l.items)
}

// Length là .length của JavaScript: số phần tử của mảng, số đơn vị UTF-16 của chuỗi; undefined với loại khác.
func (v Value) Length() Value {
	switch v.kind {
	case _array_:
		return Number(float64(v.Len()))
	case _text_:
		return Number(float64(Text{v.rawText()}.Length()))
	}
	return Value{}
}
