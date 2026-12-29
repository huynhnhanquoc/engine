package runtime_test

import (
	"strings"
	"testing"
)

// typeof của một tên không gì khai là "undefined", và void e tính e rồi cho undefined (engine2/docs/language.md mục 3.3,
// 29/12/2026). Các câu trả lời là của node.
func TestTypeofAndVoid(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{`return [typeof nope, typeof (nope), typeof typeof nope, typeof nope === "undefined" ? 1 : 2];`, `["undefined","undefined","string",1]`},
		{"{ const inside = 1; } const f = () => () => typeof nope; return [typeof inside, f()(), `${typeof nope}`];", `["undefined","undefined","undefined"]`},
		{`const f = (a = typeof nope) => a; const { b = typeof nope } = {}; return [f(), b];`, `["undefined","undefined"]`},
		{`const x = 1; const f = (y) => typeof y; const g = () => typeof later; const later = "a"; return [typeof x, f(), f(null), g()];`, `["number","undefined","object","string"]`},
		{`return [typeof NaN, typeof Infinity, typeof JSON, typeof parseInt, typeof undefined];`, `["number","number","object","function","undefined"]`},
		{`let n = 0; const f = () => { n++; return 5; }; const r = void f(); void (n += 2); return [r === undefined, n];`, `[true,3]`},
		{`const a = []; const f = (x) => void a.push(x); return [f(1), f(2), a];`, `[null,null,[1,2]]`},
		{`return [void 0 === undefined, void 0 ?? 7, typeof void 0, void typeof nope === undefined, !void 1];`, `[true,7,"undefined",true,true]`},
		{`const o = { void: 1, typeof: 2, in: 3 }; return [o.void, o.typeof, o.in];`, `[1,2,3]`},
	} {
		if v := answer(c.source); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
	for _, c := range []struct{ source, want string }{
		{`return typeof nope.a;`, "nope is not defined"}, {`return typeof nope?.a;`, "nope is not defined"}, {`return typeof nope();`, "nope is not defined"},
		{`return typeof -nope;`, "nope is not defined"}, {`return void nope;`, "nope is not defined"}, {`return typeof nope + nope;`, "nope is not defined"},
		{`const a = typeof b; const b = 1; return a;`, "b is used before its declaration"},
		{`return typeof arguments;`, "arguments cannot be written here"}, {`return typeof this;`, "Kitwork has no this"},
		{`return void 0 ** 2;`, "write (-a) ** b"}, {`return void;`, "expected a value"},
	} {
		if v := answer(c.source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), c.want) {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}

// Toán tử Kitwork không có thì lời báo nói thế và nêu cách viết thay, không hứa nó sẽ tới.
func TestOperatorsKitworkHasNot(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{`return 5 & 3;`, "no bitwise &: for and, write &&"}, {`return 5.5 | 0;`, "no bitwise |: for or, write ||; for a | 0, write Math.trunc(a)"},
		{`return 5 ^ 3;`, "no bitwise ^: for a power, write a ** b"}, {`return ~~5.5;`, "no bitwise ~: for ~~a, write Math.trunc(a)"},
		{`return 1 << 3;`, "no shift <<: write a * 2 ** n"}, {`return 8 >> 1;`, "no shift >>: write Math.floor(a / 2 ** n)"},
		{`return 8 >>> 1;`, "no shift >>>: write Math.floor(a / 2 ** n)"}, {`let a = 5; a &= 3; return a;`, "no bitwise &"}, {`let a = 5; a <<= 3; return a;`, "no shift <<"},
		{`return "a" in { a: 1 };`, "no in: write Object.hasOwn(o, key)"}, {`return [] instanceof Array;`, "no instanceof: write Array.isArray(x), or typeof x"},
		{`for (const k in { a: 1 }) { return k; }`, "no for…in: write for (const key of Object.keys(o))"}, {`for (let k in { a: 1 }) { return k; }`, "no for…in"},
		{`return await 1;`, "no await: an engine call waits by itself"}, {`return /a/;`, "no regular expression"},
	} {
		if v := answer(c.source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), "Kitwork has "+c.want) {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
	const instead = `const o = { a: 1 }; const keys = []; for (const key of Object.keys(o)) { keys.push(key); }
		return [Object.hasOwn(o, "a"), Math.trunc(5.5), 1 * 2 ** 3, Math.floor(8 / 2 ** 1), Array.isArray([]), keys, "a-b".includes("b"), "a-b".startsWith("a"), "a-b".split("-"), "a-b".replaceAll("-", "+")];`
	if v := answer(instead); v.String() != `[true,5,8,4,true,["a"],true,true,["a","b"],"a+b"]` {
		t.Errorf("the ways to write it instead: got %v %v", v, v.Error())
	}
}
