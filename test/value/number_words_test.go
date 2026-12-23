package value_test

import (
	"math"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Phép đọc của Numeric theo các phép đổi số của JavaScript: ToIntegerOrInfinity, ToInt32, ToUint32, và các câu hỏi
// của Number.isInteger, isSafeInteger, isFinite.
func TestNumericReads(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	integers := []struct{ in, want float64 }{{nan, 0}, {inf, inf}, {-inf, -inf}, {2.9, 2}, {-2.9, -2}, {math.Copysign(0, -1), 0}}
	for _, c := range integers {
		got := value.Number(c.in).Integer()
		if got != c.want || math.Signbit(got) != math.Signbit(c.want) {
			t.Errorf("Integer(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	int32s := []struct {
		in   float64
		want int32
	}{{nan, 0}, {inf, 0}, {16.9, 16}, {1<<32 + 16, 16}, {-1, -1}, {1 << 31, -1 << 31}, {-(1<<32 + 5), -5}}
	for _, c := range int32s {
		if got := value.Number(c.in).Int32(); got != c.want {
			t.Errorf("Int32(%v) = %d, want %d", c.in, got, c.want)
		}
	}
	if got := value.Number(-1).Uint32(); got != 1<<32-1 {
		t.Errorf("Uint32(-1) = %d, want 4294967295", got)
	}
	checks := []struct {
		name string
		got  bool
		want bool
	}{
		{"IsInteger(5)", value.Number(5).IsInteger(), true},
		{"IsInteger(5.5)", value.Number(5.5).IsInteger(), false},
		{"IsInteger(Infinity)", value.Number(inf).IsInteger(), false},
		{"IsSafeInteger(2^53-1)", value.Number(1<<53 - 1).IsSafeInteger(), true},
		{"IsSafeInteger(2^53)", value.Number(1 << 53).IsSafeInteger(), false},
		{"IsFinite(NaN)", value.Number(nan).IsFinite(), false},
		{"IsFinite(1e308)", value.Number(1e308).IsFinite(), true},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	for _, c := range []struct {
		in   float64
		want string
	}{{math.Copysign(0, -1), "0"}, {7, "7"}, {1e21, "1e+21"}, {125.625, "125.625"}, {nan, "NaN"}} {
		if got := value.Number(c.in).NumberText(); got != c.want {
			t.Errorf("String(%v) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := value.String("5").Number(); got != 0 {
		t.Errorf("Numeric of a string = %v, want 0 as v.Number()", got)
	}
}

// Chữ của Numeric cho chữ như JavaScript, và RangeError với lời báo của JavaScript khi đối số ngoài khoảng.
func TestNumericWords(t *testing.T) {
	words := []struct {
		name string
		got  value.Value
		want string
	}{
		{"ToString(-0)", value.Number(math.Copysign(0, -1)).ToString(), "0"},
		{"ToString(1e21)", value.Number(1e21).ToString(), "1e+21"},
		{"ToString(0.000001)", value.Number(0.000001).ToString(), "0.000001"},
		{"ToFixed(1.005, 2)", call(value.Number(1.005), "toFixed", value.Number(2)), "1.00"},
		{"ToFixed(NaN, 2)", call(value.Number(math.NaN()), "toFixed", value.Number(2)), "NaN"},
		{"ToExponential(125, 1)", call(value.Number(125), "toExponential", value.Number(1)), "1.3e+2"},
		{"ToExponential(125)", call(value.Number(125), "toExponential"), "1.25e+2"},
		{"ToExponential(Infinity, 500)", call(value.Number(math.Inf(1)), "toExponential", value.Number(500)), "Infinity"},
		{"ToPrecision(0.00012, 2)", call(value.Number(0.00012), "toPrecision", value.Number(2)), "0.00012"},
		{"ToString(255, 16)", value.Number(255).ToString(value.Number(16)), "ff"},
		{"ToString(0.5, 10)", value.Number(0.5).ToString(value.Number(10)), "0.5"},
		{"ToFixed(1.25, \"1\")", call(value.Number(1.25), "toFixed", value.String("1")), "1.3"},
		{"ToFixed(1.5)", call(value.Number(1.5), "toFixed"), "2"},
		{"ToFixed(1.5, 1.9)", call(value.Number(1.5), "toFixed", value.Number(1.9)), "1.5"},
		{"ToPrecision(1.5, undefined)", call(value.Number(1.5), "toPrecision", value.Undefined()), "1.5"},
	}
	for _, w := range words {
		if w.got.IsInvalid() || w.got.String() != w.want {
			t.Errorf("%s = %q %q, want %q", w.name, w.got.String(), w.got.Message(), w.want)
		}
	}
	ranges := []struct {
		name string
		got  value.Value
		want string
	}{
		{"ToFixed(1, 101)", call(value.Number(1), "toFixed", value.Number(101)), "toFixed() digits argument must be between 0 and 100"},
		{"ToExponential(1, -1)", call(value.Number(1), "toExponential", value.Number(-1)), "toExponential() argument must be between 0 and 100"},
		{"ToPrecision(1, 0)", call(value.Number(1), "toPrecision", value.Number(0)), "toPrecision() argument must be between 1 and 100"},
		{"ToString(1, 37)", value.Number(1).ToString(value.Number(37)), "toString() radix must be between 2 and 36"},
	}
	for _, r := range ranges {
		if r.got.Code() != value.RangeCode || r.got.Message() != r.want {
			t.Errorf("%s = %q %q, want RangeError %q", r.name, r.got.Code(), r.got.Message(), r.want)
		}
	}
	if got := call(value.Number(1), "toFixed", value.Object()); got.Code() != value.TypeCode {
		t.Errorf("ToFixed(1, {}) = %q %q, want TypeError", got.Code(), got.Message())
	}
}

// Chữ đọc thành số trên Text: StringToNumber, parseFloat, parseInt.
func TestTextToNumber(t *testing.T) {
	numbers := []struct {
		name string
		got  value.Value
		want float64
	}{
		{"ToNumber(\" 0x1f \")", value.String(" 0x1f ").ToNumber(), 31},
		{"ToNumber(\"\")", value.String("").ToNumber(), 0},
		{"ToNumber(\"-Infinity\")", value.String("-Infinity").ToNumber(), math.Inf(-1)},
		{"ParseFloat(\" 1.5e3px\")", value.String(" 1.5e3px").ParseFloat(), 1500},
		{"ParseInt(\"12px\", NaN)", value.String("12px").ParseInt(math.NaN()), 12},
		{"ParseInt(\"ff\", 16)", value.String("ff").ParseInt(16), 255},
		{"ParseInt(\"-0x10\", 0)", value.String("-0x10").ParseInt(0), -16},
	}
	for _, n := range numbers {
		if !n.got.IsNumber() || n.got.Number() != n.want {
			t.Errorf("%s = %v, want %v", n.name, n.got.Number(), n.want)
		}
	}
	for _, s := range []string{"1x", "0x", "--1"} {
		if got := value.String(s).ToNumber().Number(); got == got {
			t.Errorf("ToNumber(%q) = %v, want NaN", s, got)
		}
	}
	if got := value.String("zzzzzzzzzzzzzzzz").ParseInt(36); got.Code() != value.RangeCode {
		t.Errorf("ParseInt past 2^53 in base 36 = %q, want RangeError", got.Code())
	}
}
