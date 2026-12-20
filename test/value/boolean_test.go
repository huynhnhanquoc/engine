package value_test

import (
	"math"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Truthy là ToBoolean của JavaScript trên mọi loại; một lỗi là false, nên một nhánh không đi theo một lỗi.
func TestTruthy(t *testing.T) {
	cases := []struct {
		name string
		v    value.Value
		want bool
	}{
		{"undefined", value.Undefined(), false},
		{"null", value.Null(), false},
		{"false", value.Boolean(false), false},
		{"true", value.Boolean(true), true},
		{"0", value.Number(0), false},
		{"-0", value.Number(math.Copysign(0, -1)), false},
		{"NaN", value.Number(math.NaN()), false},
		{"-1", value.Number(-1), true},
		{"Infinity", value.Number(math.Inf(1)), true},
		{`""`, value.String(""), false},
		{`"0"`, value.String("0"), true},
		{`"false"`, value.String("false"), true},
		{"[]", value.Array(), true},
		{"{}", value.Object(), true},
		{"an error", value.RangeError("x"), false},
	}
	for _, c := range cases {
		if got := c.v.Truthy(); got != c.want {
			t.Errorf("Truthy(%s) = %v, want %v", c.name, got, c.want)
		}
	}
	if !value.Undefined().IsNullish() || !value.Null().IsNullish() || value.Boolean(false).IsNullish() || value.Number(0).IsNullish() {
		t.Error("IsNullish must be true for null and undefined only")
	}
	if value.Number(1).Boolean() || !value.Boolean(true).Boolean() {
		t.Error("Boolean() must read only a boolean")
	}
}
