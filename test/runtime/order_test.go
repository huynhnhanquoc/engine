package runtime_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// o.f(g()) đọc o.f rồi mới tính g(), như JavaScript (27/12/2026): g có thể ghi một hàm khác vào o.f, gỡ nó, hay thêm nó.
// Mọi kết quả dưới đây là của node.

func TestAMethodIsReadBeforeItsArguments(t *testing.T) {
	const start = `const o = { f: (...a) => "old " + a.length, n: 1 }; const g = () => { o.f = () => "new"; return 1; }; `
	for _, arguments := range []string{
		"g()", "0, g()", "[g()]", "[0, [g()]]", "{ a: g() }", "{ [g()]: 1 }", "{ ...[g()] }", "o.f(g())",
		"1 + { valueOf: g }", "-{ valueOf: g }", "{ valueOf: g } < 2", "`${{ toString: g }}`", "[1][{ toString: g }]",
		"typeof g()", "!g()", "o.n ? g() : 0", "o.n && g()", "0 || g()", "null ?? g()", "(() => g())()", "g().a", "g()?.a",
		"o.f = () => 3", "o.f ??= g()", "delete o.f", "o.n += g()", "o[g()]", "...[g()]",
	} {
		for _, call := range []string{"o.f(", "o?.f(", "o.f?.(", "({ o }).o.f("} {
			source := start + "return " + call + arguments + ");"
			if v := vm.New().Eval(source); v.String() != "old 1" && v.String() != "old 2" {
				t.Errorf("%s: got %v %v, want the function o.f held", source, v, v.Error())
			}
		}
	}
	for _, c := range []struct{ source, want string }{
		{start + `return [o.f(g()), o.f(g())];`, `["old 1","new"]`},
		{start + `return [o.f(() => g()), o.f(o.n), o.f(-1), o.f([1], { a: o.n })];`, `["old 1","old 1","old 1","old 2"]`},
		{start + `return o.f(...[1, 2], g());`, `"old 3"`},
		// this cũng là cái đã đọc
		{`let o = { f: () => "old" }; const g = () => { o = { f: () => "new" }; }; return o.f(g());`, `"old"`},
		{`const o = { a: { f: () => "old" } }; const g = () => { o.a = { f: () => "new" }; }; return o.a.f(g());`, `"old"`},
		// khoá riêng đến sau chữ có sẵn, hay mất đi trước lời gọi
		{`const o = { b: 1 }; const g = () => { o.toString = () => "new"; }; return [o.toString(g()), o.toString()];`, `["[object Object]","new"]`},
		{`const o = { toString: () => "old" }; const g = () => { delete o.toString; }; return [o.toString(g()), o.toString()];`, `["old","[object Object]"]`},
		{`const o = {}; const g = () => { o.b = 1; return "b"; }; return [o.hasOwnProperty(g()), o.hasOwnProperty(...[g()])];`, `[true,true]`},
		// chữ của các loại khác, và các tên toàn cục
		{`const a = [3]; const g = () => a.push(4); return [a.push(g()), a, a.concat(...[g()]), "abc".slice(Number("1")), (5).toFixed(Number("1"))];`, `[3,[3,4,2,4],[3,4,2,4,4],"bc","5.0"]`},
		{`const max = Math; const f = (a, b) => [a, b]; return [max.max(Number("1"), 2), Number.isInteger(Number("1")), f.call(null, Number("1"), 2), f.apply(null, [Number("1"), 2])];`, `[2,true,[1,2],[1,2]]`},
		{`const o = { max: Math.max, f: (a = 5, ...r) => [a, r] }; return [o.max(Number("1"), 2), o.f(undefined, Number("1")), o.f(...[Number("1"), 2, 3])];`, `[2,[5,[1]],[1,[2,3]]]`},
	} {
		body := "return JSON.stringify((() => { " + c.source + " })());"
		if v := vm.New().Eval(body); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}

func TestWhatIsNoFunctionFailsAfterItsArguments(t *testing.T) {
	const start = `const log = []; const g = () => { log.push(1); o.f = () => "new"; }; `
	for _, c := range []struct{ object, want, log string }{
		{`{}`, `object has no method "f"`, "[1]"},
		{`{ f: 3 }`, `f is not a function, it is number`, "[1]"},
		{`{ f: "text" }`, `f is not a function, it is string`, "[1]"},
		{`{ f: undefined }`, `f is not a function, it is undefined`, "[1]"},
		{`null`, `cannot read properties of null (reading "f")`, "[]"}, // không có gì để đọc: các đối số không chạy
		{`undefined`, `cannot read properties of undefined (reading "f")`, "[]"},
	} {
		for _, call := range []string{"o.f(g())", "o.f(...[g()])"} {
			source := start + "const o = " + c.object + "; const { error } = safe(() => " + call + "); return error.message + JSON.stringify(log);"
			if v := vm.New().Eval(source); v.String() != c.want+c.log {
				t.Errorf("%s: got %v %v, want %s%s", source, v, v.Error(), c.want, c.log)
			}
		}
	}
	const self = `const o = {}; o.toString = o; return o.toString(String(1));` // khoá riêng là chính object ấy, không phải là không có
	if v := vm.New().Eval(self); v.Code() != "TYPE" {
		t.Errorf("%s: got %v %v, want TYPE", self, v, v.Error())
	}
}

// Một tên toàn cục là một object thì cũng ghi được như mọi object; Math, JSON… thì không, nên lời gọi của chúng không đọc
// trước gì.
func TestAGlobalObjectIsReadBeforeTheArguments(t *testing.T) {
	object := value.Object()
	program, err := syntax.Parse("global.work", `o.f = () => "old"; const g = () => { o.f = () => "new"; }; return o.f(g());`)
	if err != nil {
		t.Fatal(err)
	}
	main, err := compiler.Compile(program, compiler.Options{Globals: map[string]value.Value{"o": object}})
	if err != nil {
		t.Fatal(err)
	}
	if v := runtime.New(runtime.Options{}).Run(main); v.String() != "old" {
		t.Errorf("got %v %v, want old", v, v.Error())
	}
}
