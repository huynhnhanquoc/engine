package value

// Mỗi Is… hỏi v có phải một loại không; Go hỏi bằng chúng, chương trình JS hỏi bằng Typeof.

func (v Value) IsString() bool   { return v.kind == _text_ }
func (v Value) IsBytes() bool    { return v.kind == _bytes_ }
func (v Value) IsTime() bool     { return v.kind == _datetime_ }
func (v Value) IsObject() bool   { return v.kind == _object_ }
func (v Value) IsArray() bool    { return v.kind == _array_ }
func (v Value) IsStruct() bool   { return v.kind == _structure_ }
func (v Value) IsFunction() bool { return v.kind == _function_ }
func (v Value) IsInvalid() bool  { return v.kind == _invalid_ }
