package value_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Length là .length của JavaScript: số phần tử của mảng, số đơn vị UTF-16 của chuỗi, undefined với loại khác. Len là
// phép đọc cho Go: số phần tử của mảng, 0 với loại khác.
func TestLengthIsJavaScripts(t *testing.T) {
	cases := []struct {
		name string
		v    value.Value
		want value.Value
	}{
		{"[]", value.Array(), value.Number(0)},
		{"[1, 2, 3]", value.Array(value.Number(1), value.Number(2), value.Number(3)), value.Number(3)},
		{`""`, value.String(""), value.Number(0)},
		{`"Phường"`, value.String("Phường"), value.Number(6)},
		{`"a😀b"`, value.String("a😀b"), value.Number(4)},
		{"a number", value.Number(42), value.Undefined()},
		{"an object", value.Object(), value.Undefined()},
		{"null", value.Null(), value.Undefined()},
	}
	for _, c := range cases {
		if got := c.v.Length(); !got.Identical(c.want) {
			t.Errorf("Length(%s) = %s %v, want %v", c.name, got.Typeof(), got.Number(), c.want.Number())
		}
	}
	if value.String("abc").Len() != 0 || value.Array(value.Null()).Len() != 1 {
		t.Error("Len is the count of an array's items, 0 for anything else")
	}
}
