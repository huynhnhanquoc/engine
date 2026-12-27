package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/vm"
)

// Một tên JavaScript có mà Kitwork không có là lỗi khi đọc, không phải undefined (27/12/2026): node cho một hàm ở mỗi chỗ
// dưới đây, và undefined làm chương trình đi nhánh khác mà không ai báo.

func TestNamesOnlyJavaScriptHas(t *testing.T) {
	const object = "constructor isPrototypeOf propertyIsEnumerable toLocaleString __defineGetter__ __defineSetter__ __lookupGetter__ __lookupSetter__"
	for _, kind := range []struct{ what, value, names string }{ // các tên prototype của node 22 mà Kitwork không có
		{"a string", `"a"`, "anchor big blink bold fixed fontcolor fontsize italics link localeCompare match matchAll normalize search small strike sub sup toLocaleLowerCase toLocaleUpperCase"},
		{"a number", `(5)`, ""},
		{"a boolean", `true`, ""},
		{"an array", `[1]`, "entries keys values"},
		{"a time", `new Date(0)`, "getDate getDay getFullYear getHours getMilliseconds getMinutes getMonth getSeconds getTimezoneOffset getUTCDate getUTCDay getUTCFullYear getUTCHours getUTCMilliseconds getUTCMinutes getUTCMonth getUTCSeconds getYear setDate setFullYear setHours setMilliseconds setMinutes setMonth setSeconds setTime setUTCDate setUTCFullYear setUTCHours setUTCMilliseconds setUTCMinutes setUTCMonth setUTCSeconds setYear toDateString toGMTString toJSON toLocaleDateString toLocaleTimeString toTimeString toUTCString"},
		{"a function", `(() => 1)`, "bind caller arguments prototype"},
		{"an object", `({ a: 1 })`, ""},
		{"Array", `Array`, "fromAsync prototype"},
		{"String", `String`, "raw prototype"},
		{"Number", `Number`, "prototype"},
	} {
		for _, name := range strings.Fields(kind.names + " " + object) {
			want := kind.what + ` has no "` + name + `" in Kitwork, and it has one in JavaScript`
			sources := []string{
				"const x = " + kind.value + "; return x." + name + ";",
				"const x = " + kind.value + "; return x?.[\"" + name + "\"];",
				"const x = " + kind.value + "; const { " + name + " } = x; return 1;",
			}
			if kind.what != "an object" { // o[k] trên một object đọc một từ điển
				sources = append(sources, "const x = "+kind.value+"; const k = \""+name+"\"; return x[k];")
			}
			for _, source := range sources {
				if name == "arguments" && strings.Contains(source, "const {") {
					continue // không khai được ở JavaScript
				}
				if v := vm.New().Eval(source); v.Code() != "TYPE" || !strings.Contains(v.Error().Error(), want) {
					t.Errorf("%s: got %v %v, want TYPE … %s", source, v, v.Error(), want)
				}
			}
		}
	}
}

func TestNamesNobodyHasAreUndefined(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{`["abc".map, (5).foo, true.x, [1].size, new Date(0).year, (() => 1).foo, (() => 1).raw, Array.raw, Array.foo, ({}).a, ({}).match, ({}).keys]`, "[null,null,null,null,null,null,null,null,null,null,null,null]"},
		{`["abc"[9], "abc"["9"], [1][9], [1]["9"]]`, "[null,null,null,null]"},
		// khoá riêng cùng tên là của object ấy
		{`[({ constructor: 5 }).constructor, ({ keys: 1 }).keys, ({ toLocaleString: 2 })["toLocaleString"], ({ constructor: undefined }).constructor]`, "[5,1,2,null]"},
		// một object đọc bằng khoá tính ra là một từ điển: một chữ trong văn bản không làm nó ngã
		{`(() => { const count = {}; for (const word of ["constructor", "a", "constructor", "__proto__"]) { count[word] = (count[word] ?? 0) + 1; } return count; })()`, `{"constructor":2,"a":1,"__proto__":1}`},
		// chữ có thật của object vẫn đọc ra được bằng khoá tính ra, và khoá riêng cùng tên che nó
		{`(() => { const k = "toString"; return [typeof ({})[k], ({ toString: 1 })[k]]; })()`, `["function",1]`},
		// __proto__ viết tắt và khoá tính ra là khoá thường
		{`(() => { const __proto__ = 1; const k = "__proto__"; return [{ __proto__ }, { [k]: 2 }, { __proto__ }[k]]; })()`, `[{"__proto__":1},{"__proto__":2},1]`},
	} {
		v := vm.New().Eval("return JSON.stringify(" + c.source + ");")
		if v.IsInvalid() || v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}

func TestPrototypeIsRefused(t *testing.T) {
	for _, source := range []string{
		`const o = {}; return o.__proto__;`, `const o = {}; return o["__proto__"];`, `const o = {}; return o?.__proto__;`,
		`const o = {}; o.__proto__ = {};`, `const o = {}; o["__proto__"] = {};`, `const o = {}; delete o.__proto__;`,
		`return { __proto__: {} };`, `return { "__proto__": {} };`, `const o = {}; ({ a: o.__proto__ } = {});`,
	} {
		if v := vm.New().Eval(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), "Kitwork has no prototypes") {
			t.Errorf("%s: got %v %v", source, v, v.Error())
		}
	}
}

// o["a"] và o.a là một việc: đọc, ghi, gọi, xoá, ??=, trong một mẫu.
func TestAWrittenKeyIsAName(t *testing.T) {
	source := `const o = { a: 1, f: (x) => x + 1, "b c": 2 }; const list = [3, 1]; const fs = [(x) => x * 2]; let n = 0; const get = () => { n++; return o; };
get()["a"] += 5; o["d"] = 4; o["e"] ??= 6; o["a"]++; delete o["b c"]; ({ x: o["g"] } = { x: 7 });
return JSON.stringify([o, o["f"](1), o?.["f"]?.(2), o["h"]?.(3), list["length"], list["0"], fs["0"](4), "abc"["length"], "abc"["toUpperCase"](), list["sort"](), Math["max"](1, 2), o["f"](...[9]), n]);`
	want := `[{"a":7,"d":4,"e":6,"g":7},2,3,null,2,3,8,3,"ABC",[1,3],2,10,1]`
	if v := vm.New().Eval(source); v.IsInvalid() || v.String() != want {
		t.Errorf("got %v %v, want %s", v, v.Error(), want)
	}
}

// o["f"](…) đọc hàm trước các đối số, như JavaScript: đọc bằng tên không đổi lời gọi. Một phép gán gộp thì đọc như o.f.
func TestAWrittenKeyCallsWhatItRead(t *testing.T) {
	source := `const o = { f: () => 1 }; const g = () => { o.f = () => 2; return 0; }; return o["f"](g());`
	if v := vm.New().Eval(source); v.IsInvalid() || v.Number() != 1 {
		t.Errorf("got %v %v, want 1", v, v.Error())
	}
	for _, source := range []string{`const o = {}; o["constructor"] ??= 1;`, `const o = {}; o["constructor"] += 1;`, `const o = {}; o["constructor"]++;`,
		`const o = {}; o.constructor ??= 1;`} {
		if v := vm.New().Eval(source); v.Code() != "TYPE" {
			t.Errorf("%s: got %v %v", source, v, v.Error())
		}
	}
}
