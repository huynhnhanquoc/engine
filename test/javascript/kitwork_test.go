package javascript_test

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	globals "github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Những gì node không kiểm thay được: luật riêng của Kitwork (thời điểm và hàm không có chữ, khoảng thời gian, bytes),
// trần của chuỗi, mảng chứa chính nó, và các phép so bằng, đúng sai gọi thẳng từ Go.

func failure(v value.Value) string {
	if !v.IsInvalid() {
		return "<no error: " + describe(v) + ">"
	}
	return v.Error().Error()
}

func TestKitworksOwnKinds(t *testing.T) {
	moment := value.Time(time.Date(2026, 11, 22, 16, 0, 0, 0, time.UTC))
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"time has no text", failure(runtime.ToString(newMachine(), moment)),
			"a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()"},
		{"time toString", failure(runtime.Invoke(newMachine(), moment, "toString", nil)),
			"a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()"},
		{"function has no text", failure(runtime.ToString(newMachine(), callbacks["double"].native("double"))),
			"a function has no text: JavaScript writes its source, which Kitwork does not keep"},
		{"function toString", failure(runtime.Invoke(newMachine(), callbacks["double"].native("double"), "toString", nil)),
			"a function has no text: JavaScript writes its source, which Kitwork does not keep"},
		{"time as number", describe(runtime.ToNumber(newMachine(), moment)), describe(value.Number(1795363200000))},
		{"bytes text", runtime.ToString(newMachine(), value.Bytes([]byte("abc"))).String(), "abc"},
		{"bytes toString", runtime.Invoke(newMachine(), value.Bytes([]byte("abc")), "toString", nil).String(), "abc"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
}

func TestAStringPastItsLimitIsAnError(t *testing.T) {
	machine := newMachine() // chữ của chuỗi là struct của core/global: chạy trên một máy (18/12/2026)
	for name, result := range map[string]value.Value{
		"repeat":   runtime.Invoke(machine, value.String("ab"), "repeat", []value.Value{value.Number(1 << 29)}),
		"padStart": runtime.Invoke(machine, value.String("ab"), "padStart", []value.Value{value.Number(1 << 30)}),
		"padEnd":   runtime.Invoke(machine, value.String("ab"), "padEnd", []value.Value{value.Number(math.Inf(1)), value.String("x")}),
	} {
		if got := failure(result); got != "invalid string length" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Một mảng chứa chính nó: join viết "" ở chỗ ấy như V8; flat(Infinity) là lỗi thay cho vòng lặp mãi.
func TestAnArrayHoldingItself(t *testing.T) {
	a := value.Array(value.Number(1))
	a.Push(a)
	if got := runtime.ToString(newMachine(), a).String(); got != "1," {
		t.Errorf("join: %q", got)
	}
	if got := failure(runtime.Invoke(newMachine(), a, "flat", []value.Value{value.Number(math.Inf(1))})); got != "maximum call stack size exceeded" {
		t.Errorf("flat: %q", got)
	}
}

func TestCallsCarryFailures(t *testing.T) {
	// hàm gọi lại không phải hàm: TypeError như node, nói loại của nó (map, sort, Array.from, Object.groupBy)
	for _, c := range []struct {
		this  value.Value
		name  string
		input []value.Value
	}{
		{value.Array(value.Number(1)), "map", []value.Value{value.Number(5)}},
		{value.Array(value.Number(1)), "reduce", []value.Value{value.String("f")}},
		{globals.Table()["Array"], "from", []value.Value{value.Array(), value.Number(5)}},
		{globals.Table()["Object"], "groupBy", []value.Value{value.Array(), value.Number(5)}},
	} {
		want := c.input[len(c.input)-1].Describe() + " is not a function"
		if got := failure(runtime.Invoke(newMachine(), c.this, c.name, c.input)); got != want {
			t.Errorf("%s with no function: %q, want %q", c.name, got, want)
		}
	}
	thrown := value.Invalid("thrown")
	if got := runtime.Invoke(newMachine(), value.String("abc"), "at", []value.Value{thrown}); !got.Identical(thrown) {
		t.Errorf("a failed argument must be the result: %s", describe(got))
	}
	machine := newMachine()
	if !runtime.HasMethod(machine, value.String("a"), "at") || runtime.HasMethod(machine, value.String("a"), "map") ||
		!runtime.HasMethod(machine, value.Number(1), "hasOwnProperty") || runtime.HasMethod(machine, value.Null(), "toString") {
		t.Error("HasMethod")
	}
}

func TestEqualityAndTruth(t *testing.T) {
	nan, zero, negative := value.Number(math.NaN()), value.Number(0), value.Number(math.Copysign(0, -1))
	o := value.Object()
	cases := []struct {
		name                         string
		a, b                         value.Value
		strict, sameValueZero, equal bool
	}{
		{"NaN", nan, nan, false, true, true},
		{"0 and -0", zero, negative, true, true, false},
		{"same object", o, o, true, true, true},
		{"two objects", value.Object(), value.Object(), false, false, false},
		{"strings", value.String("a"), value.String("a"), true, true, true},
		{"1 and \"1\"", value.Number(1), value.String("1"), false, false, false},
		{"null and undefined", value.Null(), value.Undefined(), false, false, false},
	}
	machine, object := newMachine(), globals.Table()["Object"] // SameValueZero, SameValue: qua [a].includes(b), Object.is
	for _, c := range cases {
		sameValueZero := runtime.Invoke(machine, value.Array(c.a), "includes", []value.Value{c.b})
		sameValue := runtime.Invoke(machine, object, "is", []value.Value{c.a, c.b})
		if runtime.StrictEquals(c.a, c.b) != c.strict || sameValueZero.Boolean() != c.sameValueZero ||
			sameValue.Boolean() != c.equal {
			t.Errorf("%s: ===, SameValueZero, SameValue want %v %v %v", c.name, c.strict, c.sameValueZero, c.equal)
		}
	}
	for v, want := range map[*value.Value]bool{
		{}: false, &nan: false, &zero: false, &negative: false,
	} {
		if v.Truthy() != want {
			t.Errorf("Truthy(%s)", describe(*v))
		}
	}
	for _, truthy := range []value.Value{value.String("0"), value.Array(), value.Object(), value.Number(-1)} {
		if !truthy.Truthy() {
			t.Errorf("Truthy(%s) must be true", describe(truthy))
		}
	}
	if value.String("").Truthy() || value.Null().Truthy() || value.Boolean(false).Truthy() {
		t.Error(`"", null and false must be false`)
	}
}

// Math, JSON, Object là thư viện, không phải dữ liệu; loại của Kitwork viết thành JSON; vòng lặp, độ lồng.
func TestGlobals(t *testing.T) {
	math := globals.Table()["Math"]
	json, _ := lookup("JSON")
	object, _ := lookup("Object")
	machine := runtime.New(runtime.Options{Prototypes: globals.Prototypes()}) // JSON nằm trên máy: replacer chạy trên máy thật
	stringify := func(arguments ...value.Value) value.Value {
		return runtime.Invoke(machine, json, "stringify", arguments)
	}
	text := func(v value.Value) string {
		if v.IsInvalid() {
			return "error: " + v.Error().Error()
		}
		return v.String()
	}
	names := slices.Sorted(maps.Keys(globals.Table()))
	if got := strings.Join(names, " "); got != "Array Boolean Date JSON Math Number Object String decodeURI decodeURIComponent encodeURI encodeURIComponent isFinite isNaN parseFloat parseInt" {
		t.Errorf("globals.Table(): %v", got)
	}
	if _, found := lookup("Nope"); found {
		t.Error("Global(Nope)")
	}

	// Math là một struct (16/12/2026): Math.max đọc ra là một hàm tên max (length không hứa); gọi được không cần run
	// khi không gọi lại gì
	max := runtime.Member(math, "max")
	if native := max.Function().(*runtime.Native); native.Name() != "max" {
		t.Errorf("Math.max: %q", native.Name())
	}
	if got := runtime.Invoke(newMachine(), math, "max", []value.Value{value.Number(1), value.Number(5)}); got.Number() != 5 {
		t.Errorf("Math.max: %s", describe(got))
	}
	if got := runtime.Member(math, "PI").Number(); got != 3.141592653589793 {
		t.Errorf("Math.PI: %v", got)
	}
	for range 1000 {
		if r := runtime.Invoke(newMachine(), math, "random", nil).Number(); r < 0 || r >= 1 {
			t.Fatalf("Math.random: %v", r)
		}
	}
	if !runtime.HasMethod(newMachine(), math, "max") || runtime.HasMethod(newMachine(), math, "PI") || runtime.HasMethod(newMachine(), math, "foo") {
		t.Error("HasMethod of Math")
	}

	cycle := value.Object()
	cycle.Set("self", cycle)
	looped := value.Array(value.Number(1))
	looped.Push(looped)
	shared := value.Object().Set("a", value.Number(1))
	moment := value.Time(time.Date(2026, 11, 23, 8, 30, 0, 123456789, time.UTC))
	toTime := runtime.NewNative("toTime", 2, func(_ *runtime.Machine, a []value.Value) value.Value {
		if arg(a, 0).String() == "t" {
			return moment
		}
		return arg(a, 1)
	})
	cases := []struct {
		name string
		got  value.Value
		want string
	}{
		{"stringify Math", stringify(math), "error: JSON.stringify: Math is a library, not data"},
		{"stringify a struct", stringify(value.Object().Set("site", value.Struct(&struct{}{}))),
			"error: JSON.stringify: a struct of the engine is not data"},
		{"keys of Math", runtime.Invoke(newMachine(), object, "keys", []value.Value{math}), "error: Math is a library, not data"},
		{"assign from Math", runtime.Invoke(newMachine(), object, "assign", []value.Value{value.Object(), math}),
			"error: Math is a library, not data"},
		{"Math.PI is no function", runtime.Invoke(newMachine(), math, "PI", nil), "error: Math.PI is a value, not a function: read it, Math.PI"},
		{"Math.foo", runtime.Invoke(newMachine(), math, "foo", nil), "error: Math has no word \"foo\": E, LN10, LN2, LOG10E, LOG2E, PI, SQRT1_2, SQRT2, abs, acos, acosh, asin, asinh, atan, atan2, atanh, cbrt, ceil, clz32, cos, cosh, exp, expm1, floor, fround, hypot, imul, log, log10, log1p, log2, max, min, pow, random, round, sign, sin, sinh, sqrt, tan, tanh, trunc"},
		{"time", stringify(moment), `"2026-11-23T08:30:00.123Z"`},
		{"bytes", stringify(value.Bytes([]byte("abc"))), `"YWJj"`},
		{"a replacer giving a time", stringify(value.Object().Set("t", value.Number(1)), toTime), `{"t":"2026-11-23T08:30:00.123Z"}`},
		{"an object holding itself", stringify(cycle), "error: converting circular structure to JSON"},
		{"an array holding itself", stringify(looped), "error: converting circular structure to JSON"},
		{"one object twice is no cycle", stringify(value.Array(shared, shared)), `[{"a":1},{"a":1}]`},
		{"assign onto a number", runtime.Invoke(newMachine(), object, "assign", []value.Value{value.Number(5), value.Object()}),
			"error: Object.assign cannot write keys on a number: Kitwork has no object wrapping one"},
		{"assign onto an array", runtime.Invoke(newMachine(), object, "assign", []value.Value{value.Array(), value.Object().Set("a", value.Null())}),
			"error: Object.assign cannot write keys on an array: only an object holds keys"},
		{"a time as a key", runtime.Invoke(newMachine(), object, "fromEntries", []value.Value{value.Array(value.Array(moment, value.Number(1)))}),
			"error: a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()"},
		{"where parse stops", runtime.Invoke(newMachine(), json, "parse", []value.Value{value.String("[1,]")}),
			`error: JSON.parse: unexpected character ']' at byte 3`},
		{"512 deep", runtime.Invoke(newMachine(), json, "stringify", []value.Value{runtime.Invoke(newMachine(), json, "parse",
			[]value.Value{value.String(strings.Repeat("[", 512) + strings.Repeat("]", 512))})}), strings.Repeat("[", 512) + strings.Repeat("]", 512)},
		{"513 deep", runtime.Invoke(newMachine(), json, "parse", []value.Value{value.String(strings.Repeat("[", 513) + strings.Repeat("]", 513))}),
			"error: JSON.parse: nesting deeper than 512 at byte 512"},
	}
	for _, c := range cases {
		if got := text(c.got); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if hasPI := runtime.Invoke(newMachine(), object, "hasOwn", []value.Value{math, value.String("PI")}); !hasPI.Boolean() {
		t.Error("Object.hasOwn(Math, \"PI\")")
	}
	array := value.Array(value.Number(1))
	if got := runtime.Invoke(newMachine(), object, "assign", []value.Value{array, value.Object()}); !got.Identical(array) {
		t.Error("Object.assign(array, {}) gives the array back, as JavaScript")
	}
}

// Number, String, Array, parseInt: chỗ Kitwork khác JavaScript, các trần, và một hàm có sẵn là một giá trị.
func TestConstructors(t *testing.T) {
	global := func(name string) value.Value {
		g, _ := lookup(name)
		return g
	}
	number, array, parseInt := global("Number"), global("Array"), global("parseInt")
	invoke := func(this value.Value, name string, arguments ...value.Value) string {
		v := runtime.Invoke(newMachine(), this, name, arguments)
		if v.IsInvalid() {
			return "error: " + v.Error().Error()
		}
		return describe(v)
	}
	call := func(f value.Value, arguments ...value.Value) string {
		v := f.Function().(*runtime.Native).Call(newMachine(), arguments...)
		if v.IsInvalid() {
			return "error: " + v.Error().Error()
		}
		return describe(v)
	}
	numberParseInt := runtime.Get(newMachine(), number, "parseInt")
	if !numberParseInt.Identical(parseInt) {
		t.Error("Number.parseInt must be parseInt itself, as Number.parseInt === parseInt in JavaScript")
	}
	for name, length := range map[string]int{"Number": 0, "String": 0, "Array": 0, "Boolean": 1, "parseInt": 2, "parseFloat": 1} {
		if n := global(name).Function().(*runtime.Native); n.Name() != name || n.Length() != length || global(name).Typeof() != "function" {
			t.Errorf("%s: %q %d %s", name, n.Name(), n.Length(), global(name).Typeof())
		}
	}
	if !runtime.HasMethod(newMachine(), number, "isInteger") || !runtime.HasMethod(newMachine(), number, "call") || runtime.HasMethod(newMachine(), number, "MAX_VALUE") {
		t.Error("HasMethod of Number")
	}
	math := global("Math")
	if runtime.HasMethod(newMachine(), math, "call") || !runtime.Get(newMachine(), parseInt, "isInteger").IsUndefined() {
		t.Error("Math is no function; parseInt has no members")
	}
	fn := callbacks["double"].native("double")
	cases := []struct{ name, got, want string }{
		{"Array(3)", call(array, value.Number(3)), "[undefined,undefined,undefined]"},
		{"Array(2^24 + 1)", call(array, value.Number(1<<24+1)), "error: an array of 16777217 items is more than the 16777216 Kitwork makes at once"},
		{"Array(2^32)", call(array, value.Number(1<<32)), "error: invalid array length"},
		{"Array(0)", call(array, value.Number(0)), "[]"},
		{"String(a time)", call(global("String"), value.Time(time.UnixMilli(0))),
			"error: a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()"},
		{"String(a function)", call(global("String"), fn), "error: a function has no text: JavaScript writes its source, which Kitwork does not keep"},
		{"parseInt past 2^53 in base 36", call(parseInt, value.String("zzzzzzzzzzzz"), value.Number(36)),
			"error: parseInt: a number past 2^53 in base 36 is not exact, JavaScript leaves its last digits to each engine: read it in base 10 or a power of 2"},
		{"parseInt below 2^53 in base 36", call(parseInt, value.String("zzzzzzzzzz"), value.Number(36)), describe(value.Number(3656158440062975))},
		{"Array.from of 2^24 + 1", invoke(array, "from", value.Object().Set("length", value.Number(1<<24+1))),
			"error: an array of 16777217 items is more than the 16777216 Kitwork makes at once"},
		{"Array.from of 2^32", invoke(array, "from", value.Object().Set("length", value.Number(1<<32))), "error: invalid array length"},
		{"Array.from of a function", invoke(array, "from", fn), "error: Array.from cannot read a function as a list of items"},
		{"Array.from of bytes", invoke(array, "from", value.Bytes([]byte{1, 255})), describe(value.Array(value.Number(1), value.Number(255)))},
		{"Array.from of Math", invoke(array, "from", math), "error: Math is a library, not data"},
		{"Math.call", invoke(math, "call"), "error: Math has no word \"call\": E, LN10, LN2, LOG10E, LOG2E, PI, SQRT1_2, SQRT2, abs, acos, acosh, asin, asinh, atan, atan2, atanh, cbrt, ceil, clz32, cos, cosh, exp, expm1, floor, fround, hypot, imul, log, log10, log1p, log2, max, min, pow, random, round, sign, sin, sinh, sqrt, tan, tanh, trunc"},
		{"Object.hasOwn(Number, parseInt)", invoke(global("Object"), "hasOwn", number, value.String("parseInt")), "true"},
		{"Object.keys(Number)", invoke(global("Object"), "keys", number), "[]"},
		{"JSON.stringify(Number)", invoke(global("JSON"), "stringify", number), "undefined"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
	}
}

// Chữ của Value không gọi chương trình (owner, 20/12/2026): một object hay một mảng đưa cho một chữ của chuỗi hay của số
// là TypeError, kể cả khi nó có toString, valueOf riêng mà JavaScript sẽ gọi ("abc".indexOf({toString: …}) là -1 trong
// node). Viết một chuỗi, một số.
func TestWordsDoNotCallTheProgram(t *testing.T) {
	object := value.Object().Set("toString", callbacks["text"].native("text"))
	for _, c := range []struct {
		this value.Value
		word string
		want string
	}{
		{value.String("abc"), "indexOf", "indexOf: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "includes", "includes: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "substr", "substr: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "at", "at: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "charAt", "charAt: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "charCodeAt", "charCodeAt: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "codePointAt", "codePointAt: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "slice", "slice: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "substring", "substring: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "repeat", "repeat: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "padStart", "padStart: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "padEnd", "padEnd: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.String("abc"), "concat", "concat: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "startsWith", "startsWith: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "endsWith", "endsWith: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "lastIndexOf", "lastIndexOf: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "split", "split: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "replace", "replace: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.String("abc"), "replaceAll", "replaceAll: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.Array(value.Number(1)), "join", "join: the argument is object, not a string: Kitwork does not call its toString, pass a string"},
		{value.Array(value.Number(1)), "flat", "flat: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.Number(1.5), "toFixed", "toFixed: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.Array(value.Number(1)), "at", "at: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.Array(value.Number(1)), "slice", "slice: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
		{value.Array(value.Number(1)), "with", "with: the argument is object, not a number: Kitwork does not call its valueOf, pass a number"},
	} {
		if got := failure(runtime.Invoke(newMachine(), c.this, c.word, []value.Value{object})); got != c.want {
			t.Errorf("%s(object) = %q, want %q", c.word, got, c.want)
		}
	}
	if got := failure(runtime.Invoke(newMachine(), value.String("a,b"), "indexOf", []value.Value{value.Array(value.String(","))})); !strings.HasPrefix(got, "indexOf: the argument is array") {
		t.Errorf("indexOf(array) = %q, want its TypeError", got)
	}
}
