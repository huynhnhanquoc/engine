package value_test

import (
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ mọi giá trị có (toString, valueOf) là một phương thức trên Value, switch theo loại (21/12/2026): mỗi loại cho
// chữ của nó, loại không có chữ là TypeError với lời báo của String(v).
func TestWordsEveryValueHas(t *testing.T) {
	moment := value.Time(time.Date(2026, 11, 22, 16, 0, 0, 123456789, time.UTC))
	texts := []struct {
		name string
		got  value.Value
		want string
	}{
		{"number", value.Number(1234).ToString(), "1234"},
		{"number radix 16", value.Number(1234).ToString(value.Number(16)), "4d2"},
		{"number radix undefined", value.Number(1234).ToString(value.Undefined()), "1234"},
		{"true", value.Boolean(true).ToString(), "true"},
		{"false", value.Boolean(false).ToString(), "false"},
		{"string", value.String("a b").ToString(value.Number(16)), "a b"},
		{"bytes", value.Bytes([]byte("chữ")).ToString(), "chữ"},
		{"object", value.Object().ToString(), "[object Object]"},
		{"time ISO", call(moment, "toISOString"), "2026-11-22T16:00:00.123Z"},
	}
	for _, c := range texts {
		if c.got.IsInvalid() || c.got.String() != c.want {
			t.Errorf("%s: got %q (%s), want %q", c.name, c.got.String(), c.got.Message(), c.want)
		}
	}
	for name, v := range map[string]value.Value{"time": moment, "function": value.Function(nil), "array": value.Array(), "null": value.Null()} {
		if got := v.ToString(); got.Code() != value.TypeCode {
			t.Errorf("%s.ToString() = %q %q, want a TypeError", name, got.Code(), got.Message())
		}
	}
	if got := value.Number(1).ToString(value.Number(1)); got.Code() != value.RangeCode {
		t.Errorf("ToString(1) = %q, want a RangeError", got.Code())
	}
	if got := moment.ValueOf(); !got.IsNumber() || got.Number() != 1795363200123 {
		t.Errorf("time.ValueOf() = %v, want 1795363200123", got.Number())
	}
	if got := call(moment, "getTime"); got.Number() != 1795363200123 {
		t.Errorf("time.getTime() = %v, want 1795363200123", got.Number())
	}
	for _, v := range []value.Value{value.Number(2), value.String("x"), value.Boolean(true), value.Object()} {
		if got := v.ValueOf(); !got.Identical(v) {
			t.Errorf("%s.ValueOf() is not itself", v.Describe())
		}
	}
	failure := value.TypeError("boom")
	for name, got := range map[string]value.Value{"ToString": failure.ToString(), "ValueOf": failure.ValueOf()} {
		if got.Message() != "boom" {
			t.Errorf("%s of an error = %q, want the error itself", name, got.Message())
		}
	}
	if got := string(moment.AppendISO([]byte("at "))); got != "at 2026-11-22T16:00:00.123Z" {
		t.Errorf("AppendISO = %q", got)
	}
}
