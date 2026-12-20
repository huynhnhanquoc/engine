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
		got := value.NumericOf(c.in).Integer()
		if got != c.want || math.Signbit(got) != math.Signbit(c.want) {
			t.Errorf("Integer(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	int32s := []struct {
		in   float64
		want int32
	}{{nan, 0}, {inf, 0}, {16.9, 16}, {1<<32 + 16, 16}, {-1, -1}, {1 << 31, -1 << 31}, {-(1<<32 + 5), -5}}
	for _, c := range int32s {
		if got := value.NumericOf(c.in).Int32(); got != c.want {
			t.Errorf("Int32(%v) = %d, want %d", c.in, got, c.want)
		}
	}
	if got := value.NumericOf(-1).Uint32(); got != 1<<32-1 {
		t.Errorf("Uint32(-1) = %d, want 4294967295", got)
	}
	checks := []struct {
		name string
		got  bool
		want bool
	}{
		{"IsInteger(5)", value.NumericOf(5).IsInteger(), true},
		{"IsInteger(5.5)", value.NumericOf(5.5).IsInteger(), false},
		{"IsInteger(Infinity)", value.NumericOf(inf).IsInteger(), false},
		{"IsSafeInteger(2^53-1)", value.NumericOf(1<<53 - 1).IsSafeInteger(), true},
		{"IsSafeInteger(2^53)", value.NumericOf(1 << 53).IsSafeInteger(), false},
		{"IsFinite(NaN)", value.NumericOf(nan).IsFinite(), false},
		{"IsFinite(1e308)", value.NumericOf(1e308).IsFinite(), true},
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
		if got := value.NumericOf(c.in).String(); got != c.want {
			t.Errorf("String(%v) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := value.String("5").Numeric().Float(); got != 0 {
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
		{"ToString(-0)", value.NumericOf(math.Copysign(0, -1)).ToString(), "0"},
		{"ToString(1e21)", value.NumericOf(1e21).ToString(), "1e+21"},
		{"ToString(0.000001)", value.NumericOf(0.000001).ToString(), "0.000001"},
		{"ToFixed(1.005, 2)", value.NumericOf(1.005).ToFixed(2), "1.00"},
		{"ToFixed(NaN, 2)", value.NumericOf(math.NaN()).ToFixed(2), "NaN"},
		{"ToExponential(125, 1)", value.NumericOf(125).ToExponential(1, false), "1.3e+2"},
		{"ToExponential(125, shortest)", value.NumericOf(125).ToExponential(0, true), "1.25e+2"},
		{"ToExponential(Infinity, 500)", value.NumericOf(math.Inf(1)).ToExponential(500, false), "Infinity"},
		{"ToPrecision(0.00012, 2)", value.NumericOf(0.00012).ToPrecision(2), "0.00012"},
		{"ToRadix(255, 16)", value.NumericOf(255).ToRadix(16), "ff"},
		{"ToRadix(0.5, 10)", value.NumericOf(0.5).ToRadix(10), "0.5"},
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
		{"ToFixed(1, 101)", value.NumericOf(1).ToFixed(101), "toFixed() digits argument must be between 0 and 100"},
		{"ToExponential(1, -1)", value.NumericOf(1).ToExponential(-1, false), "toExponential() argument must be between 0 and 100"},
		{"ToPrecision(1, 0)", value.NumericOf(1).ToPrecision(0), "toPrecision() argument must be between 1 and 100"},
		{"ToRadix(1, 37)", value.NumericOf(1).ToRadix(37), "toString() radix must be between 2 and 36"},
	}
	for _, r := range ranges {
		if r.got.Code() != value.RangeCode || r.got.Message() != r.want {
			t.Errorf("%s = %q %q, want RangeError %q", r.name, r.got.Code(), r.got.Message(), r.want)
		}
	}
}

// Chữ đọc thành số trên Text: StringToNumber, parseFloat, parseInt.
func TestTextToNumber(t *testing.T) {
	numbers := []struct {
		name string
		got  value.Value
		want float64
	}{
		{"ToNumber(\" 0x1f \")", value.TextOf(" 0x1f ").ToNumber(), 31},
		{"ToNumber(\"\")", value.TextOf("").ToNumber(), 0},
		{"ToNumber(\"-Infinity\")", value.TextOf("-Infinity").ToNumber(), math.Inf(-1)},
		{"ParseFloat(\" 1.5e3px\")", value.TextOf(" 1.5e3px").ParseFloat(), 1500},
		{"ParseInt(\"12px\", NaN)", value.TextOf("12px").ParseInt(math.NaN()), 12},
		{"ParseInt(\"ff\", 16)", value.TextOf("ff").ParseInt(16), 255},
		{"ParseInt(\"-0x10\", 0)", value.TextOf("-0x10").ParseInt(0), -16},
	}
	for _, n := range numbers {
		if !n.got.IsNumber() || n.got.Number() != n.want {
			t.Errorf("%s = %v, want %v", n.name, n.got.Number(), n.want)
		}
	}
	for _, s := range []string{"1x", "0x", "--1"} {
		if got := value.TextOf(s).ToNumber().Number(); got == got {
			t.Errorf("ToNumber(%q) = %v, want NaN", s, got)
		}
	}
	if got := value.TextOf("zzzzzzzzzzzzzzzz").ParseInt(36); got.Code() != value.RangeCode {
		t.Errorf("ParseInt past 2^53 in base 36 = %q, want RangeError", got.Code())
	}
}
