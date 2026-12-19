package javascript_test

import (
	"testing"

	globals "github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Lỗ của Array(n): đọc ra như JavaScript (đối chiếu với node), và thứ bỏ qua lỗ là lỗi cho tới khi mảng được điền kín.

func TestHolesReadAsJavaScripts(t *testing.T) {
	compare(t, []string{
		`Array(3).fill(0)`, `Array(3).fill(7, 1)`, `Array(3).fill(7, 0, 3)`, `Array(2).fill(1, -1)`, `Array(2).fill(undefined)`,
		`Array(2).join("-")`, `Array(3).slice(1)`, `Array(2).concat([1], Array(1))`, `Array(3).includes(undefined)`,
		`Array(3).find(identity)`, `Array(3).findLast(identity)`, `Array(3).findIndex(identity)`, `Array(3).at(0)`,
		`Array(2).with(0, 1)`, `Array(2).toSorted()`, `Array(2).toReversed()`, `Array(3).toSpliced(0, 1)`, `Array(3).reverse()`,
		`Array(3).push(1)`, `Array(2).pop()`, `Array(2).shift()`, `Array(2).unshift(1)`, `Array(2).sort()`, `Array(3).sort(ascending)`,
		`Array(3).splice(1, 1)`, `Array(3).copyWithin(0, 1)`, `Array(2).toString()`, `Array(0).map(double)`, `Array(0).every(isEven)`,
		`Array(1.5).fill(0)`, `Array(-1).fill(0)`, `Array(4294967296).fill(0)`, `Array("2").map(double)`, `Array(1, 2).map(double)`,
		`JSON.stringify(Array(2))`, `JSON.stringify([1, Array(1)])`, `Array.from(Array(2))`, `Array.from(Array(2), index)`,
		`Array.isArray(Array(2))`, `Math.max.apply(null, Array(2))`, `Array.call(null, 3)`, `[Array(2)].flat(0)`,
		`String.call(null, Array(3))`, `Array.of(Array(1))`,
	})
}

func TestHolesRefuseWhatPassesOverThem(t *testing.T) {
	global := func(name string) value.Value {
		g, _ := lookup(name)
		return g
	}
	array, object, json := global("Array"), global("Object"), global("JSON")
	holes := func(n int) value.Value {
		return runtime.Invoke(newMachine(), array, "call", []value.Value{value.Null(), value.Number(float64(n))})
	}
	text := func(v value.Value) string {
		if v.IsInvalid() {
			return "error: " + v.Error().Error()
		}
		return describe(v)
	}
	double, sum := callbacks["double"].native("double"), callbacks["sum"].native("sum")
	const refusal = ": the array Array(n) made still has holes, which JavaScript passes over here and a Kitwork array does not have: " +
		"fill it first, Array(n).fill(x), or write Array.from({ length: n }, (_, i) => …)"

	// mỗi phương thức bỏ qua lỗ: JavaScript cho kết quả khác trên undefined, nên là lỗi
	for name, arguments := range map[string][]value.Value{
		"map": {double}, "forEach": {double}, "filter": {double}, "some": {double}, "every": {double}, "flatMap": {double},
		"reduce": {sum}, "reduceRight": {sum}, "indexOf": {value.Undefined()}, "lastIndexOf": {value.Undefined()}, "flat": nil,
		"hasOwnProperty": {value.String("0")},
	} {
		if got := text(runtime.Invoke(newMachine(), holes(2), name, arguments)); got != "error: a."+name+"(…)"+refusal {
			t.Errorf("%s: %s", name, got)
		}
	}

	filled := holes(3)
	runtime.Invoke(newMachine(), filled, "fill", []value.Value{value.Number(1)})
	part := holes(3)
	runtime.Invoke(newMachine(), part, "fill", []value.Value{value.Number(1), value.Number(1)})
	written := holes(1)
	written.SetIndex(0, value.Number(5)) // a[0] = 5: dấu còn, như engine2
	nested := value.Array(value.Number(1), holes(2))
	giveHoles := runtime.NewNative("giveHoles", 0, func(*runtime.Machine, []value.Value) value.Value { return holes(2) })
	// JSON nằm trên máy: reviver chạy trên máy thật
	machine := runtime.New(runtime.Options{Prototypes: globals.Prototypes()})
	dropped := runtime.Invoke(machine, json, "parse", []value.Value{value.String("[1,2]"), callbacks["dropNumbers"].native("dropNumbers")})
	kept := runtime.Invoke(machine, json, "parse", []value.Value{value.String("[1,2]"), callbacks["doubleNumbers"].native("doubleNumbers")})

	cases := []struct {
		name, got, want string
	}{
		{"fill whole, then map", text(runtime.Invoke(newMachine(), filled, "map", []value.Value{double})), "[n:4000000000000000,n:4000000000000000,n:4000000000000000]"},
		{"fill part, then map", text(runtime.Invoke(newMachine(), part, "map", []value.Value{double})), "error: a.map(…)" + refusal},
		{"a[0] = 5 keeps the mark", text(runtime.Invoke(newMachine(), written, "map", []value.Value{double})), "error: a.map(…)" + refusal},
		{"flat of a hole inside", text(runtime.Invoke(newMachine(), nested, "flat", nil)), "error: a.flat(…)" + refusal},
		{"flat 0 keeps it whole", text(runtime.Invoke(newMachine(), nested, "flat", []value.Value{value.Number(0)})), "[n:3ff0000000000000,[undefined,undefined]]"},
		{"flatMap giving holes", text(runtime.Invoke(newMachine(), value.Array(value.Number(1)), "flatMap", []value.Value{giveHoles})), "error: a.flatMap(…)" + refusal},
		{"Object.keys", text(runtime.Invoke(newMachine(), object, "keys", []value.Value{holes(2)})), "error: Object.keys(a), values, entries, assign" + refusal},
		{"Object.entries", text(runtime.Invoke(newMachine(), object, "entries", []value.Value{holes(2)})), "error: Object.keys(a), values, entries, assign" + refusal},
		{"Object.assign from", text(runtime.Invoke(newMachine(), object, "assign", []value.Value{value.Object(), holes(2)})),
			"error: Object.keys(a), values, entries, assign" + refusal},
		{"Object.hasOwn", text(runtime.Invoke(newMachine(), object, "hasOwn", []value.Value{holes(2), value.String("0")})), "error: Object.hasOwn(a, i)" + refusal},
		{"a reviver's undefined is a hole", text(runtime.Invoke(newMachine(), dropped, "map", []value.Value{double})), "error: a.map(…)" + refusal},
		{"a reviver that keeps all", text(runtime.Invoke(newMachine(), kept, "map", []value.Value{double})), "[n:4010000000000000,n:4020000000000000]"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s:\n  got  %s\n  want %s", c.name, c.got, c.want)
		}
	}

	// slice, concat, splice giữ lỗ như JavaScript; thứ đọc lỗ ra undefined dựng một mảng liền
	for name, made := range map[string]value.Value{
		"slice":  runtime.Invoke(newMachine(), holes(3), "slice", []value.Value{value.Number(1)}),
		"concat": runtime.Invoke(newMachine(), value.Array(), "concat", []value.Value{holes(1)}),
		"splice": runtime.Invoke(newMachine(), holes(3), "splice", []value.Value{value.Number(0), value.Number(2)}),
	} {
		if !made.HasHoles() {
			t.Errorf("%s must keep the holes", name)
		}
	}
	for name, made := range map[string]value.Value{
		"toSpliced":  runtime.Invoke(newMachine(), holes(3), "toSpliced", []value.Value{value.Number(0), value.Number(1)}),
		"with":       runtime.Invoke(newMachine(), holes(2), "with", []value.Value{value.Number(0), value.Number(1)}),
		"toSorted":   runtime.Invoke(newMachine(), holes(2), "toSorted", nil),
		"toReversed": runtime.Invoke(newMachine(), holes(2), "toReversed", nil),
		"Array.from": runtime.Invoke(newMachine(), array, "from", []value.Value{holes(2)}),
		"empty":      holes(0),
		"of items":   runtime.Invoke(newMachine(), array, "call", []value.Value{value.Null(), value.Number(1), value.Number(2)}),
	} {
		if made.IsInvalid() || made.HasHoles() {
			t.Errorf("%s must be a whole array: %s", name, text(made))
		}
	}
}
