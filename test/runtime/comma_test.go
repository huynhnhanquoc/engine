package runtime_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Quên một dấu phẩy trong một danh sách thì lời báo nói đúng dấu ấy, không nói thiếu dấu đóng; thiếu dấu đóng thật thì vẫn nói
// dấu đóng (01/01/2027).
func TestMissingCommaIsNamed(t *testing.T) {
	comma := func(what string) string { return "a comma is missing before " + what }
	instead := "a comma goes here, not ;"
	colon := `expected : after the key "a"`
	for _, c := range []struct{ source, at, want string }{
		{`return { a: 1 b: 2 };`, "1:15", comma(`"b"`)},
		{"return {\n  a: 1\n  b: 2\n};", "3:3", comma(`"b"`)},
		{"return {\n  a: 1\n  b\n};", "3:3", comma(`"b"`)},
		{`return { a b };`, "1:12", comma(`"b"`)},
		{`return { a b c };`, "1:12", comma(`"b"`)},
		{`return { a: 1 b, c: 2 };`, "1:15", comma(`"b"`)},
		{`return { a: 1 "b": 2 };`, "1:15", comma("a string")},
		{`return { a: 1 2: 2 };`, "1:15", comma("2")},
		{`return { a: 1 default: 2 };`, "1:15", comma(`"default"`)},
		{`return { a: 1 ...o };`, "1:15", comma(`"..."`)},
		{`return { a: 1 b() { } };`, "1:15", comma(`"b"`)},

		{`return [1 2];`, "1:11", comma("2")},
		{"return [\n  1\n  2\n];", "3:3", comma("2")},
		{`return ["a" "b"];`, "1:13", comma("a string")},
		{`return [{ a: 1 } { b: 2 }];`, "1:18", comma(`"{"`)},
		{`return [1 ...o];`, "1:11", comma(`"..."`)},
		{`return [1 true];`, "1:11", comma(`"true"`)},
		{`return [1 !o];`, "1:11", comma(`"!"`)},
		{`return [[1, 2] [3, 4]];`, "1:16", comma(`"["`)},
		{"return [() => { } `a`];", "1:19", comma("a template")},

		{`return f(a b);`, "1:12", comma(`"b"`)},
		{"return f(\n  a\n  b\n);", "3:3", comma(`"b"`)},
		{`return f(() => { } (x) => x);`, "1:20", comma(`"("`)},
		{`return f?.(a b);`, "1:14", comma(`"b"`)},
		{`return new Date(2026 1);`, "1:22", comma("1")},
		{"return `${f(a b)}`;", "1:15", comma(`"b"`)},

		{`const f = (a b) => a;`, "1:14", comma(`"b"`)},
		{`function f(a b) { }`, "1:14", comma(`"b"`)},
		{`const { a b } = o;`, "1:11", comma(`"b"`)},
		{`const { a = 1 b = 2 } = o;`, "1:15", comma(`"b"`)},
		{`const [a b] = o;`, "1:10", comma(`"b"`)},
		{`let a = 1, b = 2; [a b] = [1, 2];`, "1:22", comma(`"b"`)},
		{`import { a b } from "x";`, "1:12", comma(`"b"`)},
		{`import { a b as c } from "x";`, "1:12", comma(`"b"`)},

		// một giá trị sau một khoá đứng một mình: cái thiếu là :
		{`return { a 1 };`, "1:12", colon},
		{`return { a "x" };`, "1:12", colon},
		{`return { a = 1 };`, "1:12", colon},
		{`return { a true };`, "1:12", colon},
		{`return { a { b: 1 } };`, "1:12", colon},
		{`return { a b.c };`, "1:12", colon},

		// ; viết thay dấu phẩy, hay thừa ở cuối
		{`return { a: 1; b: 2 };`, "1:14", instead},
		{"return {\n  a: 1;\n  b: 2;\n};", "2:7", instead},
		{`return { a; b };`, "1:11", instead},
		{`return { ...o; b: 2 };`, "1:14", instead},
		{`return [1; 2];`, "1:10", instead},
		{`return f(1; 2);`, "1:11", instead},
		{"return `${f(1; 2)}`;", "1:14", instead},
		{`const f = (a; b) => a;`, "1:13", instead},
		{`function f(a; b) { }`, "1:13", instead},
		{`const { a; b } = o;`, "1:10", instead},
		{`const [a; b] = o;`, "1:9", instead},
		{`import { a; b } from "x";`, "1:11", instead},
		{"const o = { a: 1; b: 2 };\nconst p = {", "1:17", instead},
		{`return { a: 1; };`, "1:14", "no ; goes before }"},
		{`return [1, 2;];`, "1:13", "no ; goes before ]"},
		{`return f(1;);`, "1:11", "no ; goes before )"},
		// dấu đóng tìm thấy là của khối ngoài, hay của một dấu mở khác: cái thiếu là dấu đóng
		{`const f = () => { const o = { a: 1; };`, "1:35", `expected }, found ";"`},
		{`const f = () => { const o = { a: 1; b = 2; };`, "1:35", `expected }, found ";"`},
		{`const f = () => { g(1; h(2); };`, "1:22", `expected ), found ";"`},
		{`for (let i = f(0; i < 3; i++) { }`, "1:17", `expected ), found ";"`},
		{`const a = [[1, 2;];`, "1:17", `expected ], found ";"`},
		{`f(1; 2];`, "1:4", `expected ), found ";"`},
		{`const a = [f(1; 2];`, "1:15", `expected ), found ";"`},
		{`const o = { a: f(1; };`, "1:19", `expected ), found ";"`},

		// thiếu dấu đóng: câu ở dòng sau không phải một phần tử
		{"const o = { a: 1\nconst b = 2;", "2:1", `expected }, found "const"`},
		{"const f = () => { const o = { a: 1\nb = 2; };", "2:1", `expected }, found "b"`},
		{"const f = () => { const o = { a: 1\ng(); };", "2:1", `expected }, found "g"`},
		{"const f = () => { const o = { a\ng(); };", "2:1", `expected }, found "g"`},
		{"const f = () => { const o = { a\nreturn o; };", "2:1", `expected }, found "return"`},
		{"f(1\ng(2);", "2:1", `expected ), found "g"`},
		{"const f = () => { g(1\nh = 2; };", "2:1", `expected ), found "h"`},
		{`return f(a if b);`, "1:12", `expected ), found "if"`},
		{`const a = [1;`, "1:13", `expected ], found ";"`},
		{`if (f(1 { g(); }`, "1:9", `expected ), found "{"`},
		{`return { a: "x" "y" };`, "1:17", "expected }, found a string"},
		{"const a = [1, 2]\n[3, 4].at(0);", "2:1", "this [ goes on with the line above, as in JavaScript: end that line with ;, or with , in a list"},
	} {
		v := vm.New().Eval(c.source)
		refused := (*syntax.Error)(nil)
		if !errors.As(v.Error(), &refused) || !strings.HasSuffix(v.Error().Error(), ":"+c.at+": "+c.want) {
			t.Errorf("%s: got %v %v, want a compile error at %s: %s", c.source, v, v.Error(), c.at, c.want)
		}
	}
}
