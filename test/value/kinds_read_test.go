package value_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Phép đọc của chuỗi và số viết trên Value (20/12/2026, struct text và numeric chỉ dùng trong gói; chữ mọi giá trị có
// ở object_words_test.go): phép trả kiểu Go
// đọc loại khác như chuỗi rỗng hay số 0, như v.String() và v.Number(); phép trả Value có ba nhánh, lỗi đi qua, loại
// đúng giao xuống, loại khác là TypeError có tên phép.
func TestReadsOfOtherKinds(t *testing.T) {
	number, text, failure := value.Number(1234), value.String("1234"), value.TypeError("boom")
	if got := number.UnitCount(); got != 0 {
		t.Errorf("Number(1234).UnitCount() = %d, want 0", got)
	}
	if got := number.UnitCount(); got != 0 {
		t.Errorf("Number(1234).UnitCount() = %d, want 0 as on an empty string", got)
	}
	if got := text.Integer(); got != 0 {
		t.Errorf("String(\"1234\").Integer() = %v, want 0", got)
	}
	words := []struct {
		name string
		call func(value.Value) value.Value
		good value.Value
		want string
		bad  value.Value
	}{
		{"Cut", func(v value.Value) value.Value { return v.Cut(1, 3) }, text, "23", number},
		{"Concat", func(v value.Value) value.Value { return v.Concat(value.String("5")) }, text, "12345", number},
		{"ToNumber", func(v value.Value) value.Value { return v.ToNumber() }, text, "1234", number},
		{"ParseFloat", func(v value.Value) value.Value { return v.ParseFloat() }, text, "1234", number},
		{"ParseInt", func(v value.Value) value.Value { return v.ParseInt(16) }, text, "4660", number},
	}
	for _, w := range words {
		got := w.call(w.good)
		if got.IsInvalid() {
			t.Errorf("%s = %s, want %s", w.name, got.Message(), w.want)
		} else if s := got.String(); got.IsString() && s != w.want {
			t.Errorf("%s = %q, want %q", w.name, s, w.want)
		} else if !got.IsString() && got.NumberText() != w.want {
			t.Errorf("%s = %s, want %s", w.name, got.NumberText(), w.want)
		}
		if got := w.call(failure); got.Message() != "boom" {
			t.Errorf("%s of an error = %q, want the error itself", w.name, got.Message())
		}
		if got := w.call(w.bad); got.Code() != value.TypeCode || got.Message()[:len(w.name)+1] != w.name+":" {
			t.Errorf("%s of %s = %q %q, want its TypeError", w.name, w.bad.Typeof(), got.Code(), got.Message())
		}
	}
}
