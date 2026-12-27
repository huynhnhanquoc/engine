package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
)

// function f(a) { … } và const f = function g(n) { … } (26/12/2026). Mong đợi lấy từ node.
func TestFunctions(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"called above its line", "return f(2);\nfunction f(n) { return n * 2; }", `4`},
		{"nothing to end it", "function f() { return 1 } const a = f(); return [a, typeof f, f.x];", `[1,"function",null]`},
		{"two call each other", "return a(5); function a(n) { return n === 0 ? \"a\" : b(n - 1); } function b(n) { return n === 0 ? \"b\" : a(n - 1); }", `"b"`},
		{"it is one value", "const h = [f, g]; return [h[0]() === g, h[1]() === f]; function f() { return g; } function g() { return f; }", `[true,true]`},
		{"reads a const declared after it", "function f() { return k; } const k = 3; return f();", `3`},
		{"belongs to its block", "function f() { return 1; } let r; { r = f(); function f() { return 2; } } return [r, f()];", `[2,1]`},
		{"in an arrow, after its parameters", "const g = ({ a }, b = 2) => { return h(); function h() { return [a, b]; } }; return g({ a: 1 });", `[1,2]`},
		{"writes the names around it", "const c = counter(); c.up(); c.up(); return c.get(); function counter() { let n = 0; return { up, get }; function up() { n++; } function get() { return n; } }", `2`},
		{"one for each turn of a loop", "const fs = []; for (const x of [1, 2, 3]) { const y = x * 2; fs.push(g); function g(n) { return n ? g(n - 1) : x + y; } } return fs.map((f) => f(1));", `[3,6,9]`},
		{"its name takes another value", "function f() { f = 7; return 1; } const a = f(); return [a, f];", `[1,7]`},
		{"its line does nothing", "f = 5; function f() {} return f;", `5`},
		{"in a case, seen from the whole switch", "const pick = (n) => { switch (n) { case f(): return \"f\"; case 1: return g(); case 2: function g() { return \"g\"; } return \"two\"; default: function f() { return 9; } } }; return [1, 2, 9].map(pick);", `["g","two","f"]`},
		{"of an earlier case", "switch (1) { case 0: function g() { return 5; } case 1: return g(); }", `5`},
		{"the parameters of any function", "function f({ a, b = 2 }, [c, ...d], e = b, ...rest) { return [a, b, c, d, e, rest]; } return f({ a: 1 }, [3, 4, 5], undefined, 6);", `[1,2,3,[4,5],2,[6]]`},
		{"no return gives undefined", "function f() {} return f() === undefined;", `true`},
		{"break of a loop inside it", "const out = []; for (const x of [1, 2]) { g(); function g() { for (const y of [1, 2, 3]) { if (y === 2) break; out.push(x * y); } } } return out;", `[1,2]`},
		{"an expression", "const f = function (a, ...b) { return [a, b]; }; return [f(1, 2), [1, 2].map(function (x) { return x * 2; }), (function () { return 4; })(), function () { return 5; }()];", `[[1,[2]],[2,4],4,5]`},
		{"an expression that calls itself", "let f = function g(n) { return n ? g(n - 1) + 1 : 0; }; const h = f; f = null; return h(3);", `3`},
		{"its own name is only inside", "const g = 5; const f = function g() { return typeof g; }; return [g, f()];", `[5,"function"]`},
		{"its own name hidden by a parameter, by a let", "const f = function g(g) { return g; }; const h = function g() { let g = 6; return g; }; return [f(4), h()];", `[4,6]`},
		{"its own name in a default", "const f = function g(a = g) { return a === g; }; return [f(), f(1)];", `[true,false]`},
		{"each one is its own", "const fs = []; for (let i = 0; i < 2; i++) { fs.push(function g(n) { return n ? g(n - 1) : i; }); } return [fs.map((f) => f(2)), fs[0] === fs[1]];", `[[0,1],false]`},
		{"function is still a key", "const o = { function: 1 }; return o.function;", `1`},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, err := run(t, c.source, 0)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if v.IsInvalid() {
				t.Fatalf("%v", v.Error())
			}
			if got := text(t, v); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestFunctionErrors(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"called before a const it reads", "f();\nconst k = 3;\nfunction f() { return k; }", "test.work:3:23: k is used before its declaration at 2:7"},
		{"reads a const of a case that did not run", "switch (2) { case 1: const k = 5; case 2: return g(); function g() { return k; } }", "test.work:1:77: k is used before its declaration at 1:28"},
		{"declared twice", "function f() {}\nfunction f() {}", "test.work:2:10: f is declared twice: first at 1:10"},
		{"declared twice, in two cases", "switch (1) { case 1: function g() {} case 2: function g() {} }", "test.work:1:55: g is declared twice: first at 1:31"},
		{"named as a const", "const f = 1; function f() {}", "test.work:1:23: f is declared twice: first at 1:7"},
		{"named as a parameter", "const g = (f) => { function f() {} };", "test.work:1:29: f is declared twice: first as a parameter at 1:12"},
		{"outside its block", "{ function g() {} } return g();", "test.work:1:28: g is not defined"},
		{"a default does not see the body", "const f = (a = g()) => { function g() {} };", "test.work:1:16: g is not defined"},
		{"after if without a block", "if (true) function g() {}", "test.work:1:11: a function written alone after if or else needs a block: { function … }"},
		{"the name of an expression, written", "const f = function g() { g = 1; };", "test.work:1:26: cannot assign to g: it is a const"},
		{"the name of an expression, outside", "const f = function g() {}; return g;", "test.work:1:35: g is not defined"},
		{"without a name", "function (a) { return a; }", "test.work:1:10: expected a name after function"},
		{"named by a word of the language", "function if() {}", "test.work:1:10: if is a word of the language, not a name"},
		{"without a body", "function f() return 1;", "test.work:1:14: expected { to open the body of the function, found \"return\""},
		{"a body never closed", "function f() { return 1;", "test.work:1:14: a block { is never closed"},
		{"break in it, inside a loop", "for (const x of [1]) { function g() { break; } }", "test.work:1:39: break is written inside a loop or a switch"},
		{"a generator", "function* f() {}", "test.work:1:9: Kitwork has no generator: give back an array"},
		{"this", "function f() { return this; }", "test.work:1:23: Kitwork has no this: a function reads the names around it"},
		{"new of one", "function F() {} new F();", "test.work:1:17: new makes a Date or an Array"},
		{"a method in an object", "return { f() {} };", "test.work:1:11: Kitwork has no method in an object: write f: (…) => …"},
		{"export in the program", "export function f() {}", "test.work:1:17: this file exports nothing"},
		{"export of a let", "export let a = 1;", "test.work:1:1: export is written before a const or a function: export const x = …"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, err := run(t, c.source, 0)
			if err == nil {
				if !v.IsInvalid() {
					t.Fatalf("got %s, want an error", text(t, v))
				}
				err = v.Error()
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %q, want %q in it", err, c.want)
			}
		})
	}
}

// export function f() { … } của một file được import, cạnh các export const, theo thứ tự viết.
func TestExportedFunction(t *testing.T) {
	program, err := syntax.Parse("shop.work", "export const a = f(1); export function f(n) { return n + b; } const b = 2; export const c = f(2);")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = compiler.Compile(program, compiler.Options{Globals: global.Table(), Module: true}); err != nil {
		t.Fatal(err)
	}
	program, _ = syntax.Parse("shop.work", "const b = 2; export const a = f(1); export function f(n) { return n + b; }")
	main, err := compiler.Compile(program, compiler.Options{Globals: global.Table(), Module: true})
	if err != nil {
		t.Fatal(err)
	}
	m := runtime.New(runtime.Options{Prototypes: global.Prototypes()})
	exports := m.Run(main)
	if got := text(t, exports); got != `{"a":3}` {
		t.Errorf("got %s", got)
	}
	if got := text(t, m.Call(runtime.Member(exports, "f"), exports)); got != `"[object Object]2"` {
		t.Errorf("calling the exported f: got %s", got)
	}
}

// { [k]: () => … }: JavaScript lấy khoá làm tên của hàm. Kitwork không giữ tên ấy (giữ nó làm mọi hàm chậm hơn 4–6%, đo
// 27/12/2026), nên đọc nó là lỗi, không phải "".
func TestAFunctionOfAComputedKeyHasNoName(t *testing.T) {
	for _, source := range []string{
		`const o = { [k]: () => 1 }; return o.a.name;`, `const o = { b: 1, ...{}, [k]: function (x) {} }; return o.a.name;`,
		`const { a } = { [k]: () => 1 }; return a["name"];`, `const { a: { name } } = { [k]: () => 1 }; return name;`,
	} {
		if v := answer(`const k = "a"; ` + source); v.Code() != "TYPE" || !strings.Contains(v.Error().Error(), "names it by its key") {
			t.Errorf("%s: got %v %v, want TYPE", source, v, v.Error())
		}
	}
	const named = `const k = "a"; const g = () => 1; const o = { [k]: () => 2, b: () => 3, ["c"]: g, ["d"]: function h() {}, ["e"]: [() => 1] };
return [o.a(), o.a.length, typeof o.a, o.b.name, o.c.name, o.d.name, o.e[0].name];`
	if v, want := answer(named), `[2,0,"function","b","g","h",""]`; v.String() != want {
		t.Errorf("got %v %v, want %s", v, v.Error(), want)
	}
}
