package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Những cách viết JavaScript từ chối, hay đọc khác cách người viết nhìn, là lỗi (27/12/2026): trước đó chúng chạy với
// một nghĩa khác mà không ai báo.

// answer là kết quả của source viết bằng JSON.
func answer(source string) value.Value {
	return vm.New().Eval("return JSON.stringify((() => { " + source + " })());")
}

func TestNumbersJavaScriptRefuses(t *testing.T) {
	for _, group := range []struct{ numbers, want string }{
		{"010 08 09 00 000 0777 0_1 0_0 01.5 08.5 00.5 -010 [010] {a:010}.a {010:1}", "starts with a 0"},
		{"1__0 0__1 1_ 0_ 1_.5 1._5 1.5_ 1_e5 1e_5 1e5_ 1e+_5 0x_1 0x1_ 0x1__f 0b_1 0b1_ 0o_7 0o7_", "has a separator _ that is not between two digits"},
		{"0b2 0b12 0o8 0o18 0xg", "is followed by"},
	} {
		for _, number := range strings.Fields(group.numbers) {
			if v := vm.New().Eval("return (" + number + ");"); !v.IsInvalid() || !strings.Contains(v.Error().Error(), group.want) {
				t.Errorf("%s: got %v %v, want … %s", number, v, v.Error(), group.want)
			}
		}
	}
	const good = `return JSON.stringify([0, 0.5, 0., 0e1, 0E+1, .5, 5., 1_000, 1_0.0_1, 1e1_0, 0x1_f, 0xE_e, 0b1_0, 0o1_7, 0x00, 0b01, 0o07, -0.5, "010", Number("010"), { 1_0: 1 }]);`
	const want = `[0,0.5,0,0,0,0.5,5,1000,10.01,10000000000,31,238,2,15,0,1,7,-0.5,"010",10,{"10":1}]`
	if v := vm.New().Eval(good); v.String() != want {
		t.Errorf("got %v %v, want %s", v, v.Error(), want)
	}
}

func TestATemplateAfterAnExpressionIsItsTag(t *testing.T) {
	for _, e := range []string{"f", "1", `"s"`, "`s`", "[1]", "{ b: 1 }", "(1)", "o.b", "o[0]", "f(1)", "null?.b", "!1", "1 + 1", "function () {}", "() => 1", "new Date(0)", "new Date"} {
		for _, gap := range []struct{ text, want string }{{" ", "Kitwork has no tagged template"}, {"\n", "goes on with the line above"}, {" // one\n\n", "goes on with the line above"}} {
			for _, template := range []string{"`x`", "`x${1}y`"} {
				source := "const f = (x) => x; const o = { b: 1 }; const a = " + e + gap.text + template + "; return 1;"
				if v := vm.New().Eval(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), gap.want) {
					t.Errorf("%q: got %v %v, want … %s", source, v, v.Error(), gap.want)
				}
			}
		}
	}
	for _, c := range []struct{ source, want string }{ // ở đây JavaScript bắt đầu một câu, hay một giá trị, mới
		{"let a = 1; a++\n`x`\nreturn a;", "2"},
		{"const f = () => {}\n`x`\nreturn typeof f;", `"function"`},
		{"function f() {}\n`x`\nreturn typeof f;", `"function"`},
		{"if (true) {}\n`x`\nreturn 1;", "1"},
		{"const a = 1;\n`x`\nreturn a;", "1"},
		{"const a =\n`x`; return a + `y` + (`z`).length + [1,\n`b`][1];", `"xy1b"`},
		{"const f = (x) => x; return f(\n`a${`b`}c`);", `"abc"`},
	} {
		if v := answer(c.source); v.String() != c.want {
			t.Errorf("%q: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}

func TestAnEmptyPatternRefusesNull(t *testing.T) {
	for _, source := range []string{
		"const {} = %; return 1;", "let {} = %; return 1;", "const { a: {} } = { a: % }; return 1;", "const [{}] = [%]; return 1;",
		"const f = ({}) => 1; return f(%);", "const f = (a, {}) => 1; return f(1, %);", "({} = %); return 1;",
		"for (const {} of [1, %]) {} return 1;", "return [1, %].map(({}) => 1).length === 2 ? 1 : 0;",
	} {
		for _, nothing := range []string{"null", "undefined"} {
			full := strings.Replace(source, "%", nothing, 1)
			if v := vm.New().Eval(full); v.Code() != "TYPE" || !strings.Contains(v.Error().Error(), "cannot destructure "+nothing) {
				t.Errorf("%s: got %v %v, want TYPE", full, v, v.Error())
			}
		}
		for _, something := range []string{"0", `""`, "false", "{}", "[]", "() => 1"} {
			full := strings.Replace(source, "%", something, 1)
			if v := answer(full); v.String() != "1" {
				t.Errorf("%s: got %v %v, want 1", full, v, v.Error())
			}
		}
	}
	const kept = "const o = { a: 1 }; const got = ({} = o); const f = ({} = {}) => 1; return got === o && f() === 1;"
	if v := vm.New().Eval(kept); !v.Boolean() {
		t.Errorf("%s: got %v %v", kept, v, v.Error())
	}
}

func TestAPatternDoesNotDeclareAParameterAgain(t *testing.T) {
	for _, parameter := range []string{"a", "a = 1", "...a", "{ a }", "{ b: a }", "[a]", "{ ...a }", "z, { b: [a] }"} {
		for _, pattern := range []string{"{ a }", "{ c: a }", "[a]", "[, ...a]", "{ ...a }", "{ c: { a } }", "{ c, a = 2 }"} {
			for _, word := range []string{"const", "let"} {
				source := "const f = (" + parameter + ") => { " + word + " " + pattern + " = {}; return 1; }; return 1;"
				if v := vm.New().Eval(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), "a is declared twice: first as a parameter") {
					t.Errorf("%s: got %v %v, want a declared twice", source, v, v.Error())
				}
			}
		}
	}
	for _, body := range []string{ // tầng khác, hay tên khác
		"{ const { a } = { a: 2 }; return a; }", "const { a: b } = { a: 2 }; return b;", "const { a: { b } } = { a: { b: 2 } }; return b;",
		"for (const { a } of [{ a: 2 }]) { return a; }", "return (() => { const [a] = [2]; return a; })();", "({ a } = { a: 2 }); return a;",
	} {
		if v := answer("const f = (a) => { " + body + " }; return f(1);"); v.String() != "2" {
			t.Errorf("%s: got %v %v, want 2", body, v, v.Error())
		}
	}
}

func TestNamesAModuleKeeps(t *testing.T) {
	for _, name := range strings.Fields("implements interface package private protected public static eval arguments") {
		for _, declaration := range []string{
			"const % = 1;", "let %;", "const f = (%) => 1;", "const f = % => 1;", "const f = (...%) => 1;", "const f = (a, % = 2) => 1;",
			"function %() {}", "const f = function %() {};", "const { % } = {};", "const { a: % } = {};", "const [%] = [1];", "const { ...% } = {};",
			"for (const % of [1]) {}", "for (let % = 0; % < 2; %++) {}",
		} {
			source := strings.ReplaceAll(declaration, "%", name) + " return 1;"
			if v := vm.New().Eval(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), name) {
				t.Errorf("%s: got %v %v, want an error naming it", source, v, v.Error())
			}
		}
		// một khoá thì tên nào cũng được
		source := strings.ReplaceAll(`const o = { %: 1, a: 0 }; o.% = o?.% + 1; const { %: b } = o; const %s = 3; return [b, o["%"], %s];`, "%", name)
		if v := answer(source); v.String() != "[2,2,3]" {
			t.Errorf("%s: got %v %v, want [2,2,3]", source, v, v.Error())
		}
	}
}
