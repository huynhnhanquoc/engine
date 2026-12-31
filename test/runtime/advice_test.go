package runtime_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Lời báo của những cách viết JavaScript có mà Kitwork không có nói luôn cách viết thay (30/12/2026): người viết không phải
// đoán từ "expected }".
func TestRefusedWritingSaysWhatToWrite(t *testing.T) {
	const (
		getter  = "in an object: write a function, name: (…) => …, and call it"
		comma   = "Kitwork has no comma operator: write two statements, or [a, b] for two values"
		counter = "a counting for has one counter: declare the others before the loop, change them inside"
		label   = "Kitwork has no label: put the loops in a function, and return leaves them all"
		block   = "this { opens a block, not an object: write (x) => ({ id: x }), with ( ) around the object"
	)
	for _, c := range []struct{ source, at, want string }{
		{`return { get a() { return 1; } };`, "1:10", "Kitwork has no get " + getter},
		{`return { set a(v) { } };`, "1:10", "Kitwork has no set " + getter},
		{`return { get "a b"() { } };`, "1:10", "Kitwork has no get " + getter},
		{`return { get ["a"]() { } };`, "1:10", "Kitwork has no get " + getter},
		{`return { get a, b };`, "1:14", `expected }, found "a"`}, // thiếu một dấu phẩy, không phải getter
		{`return { async run() { } };`, "1:10", "Kitwork has no async: an engine call waits by itself"},
		{`return { *run() { } };`, "1:10", "Kitwork has no generator: give back an array"},

		{`return 1, 2;`, "1:9", comma},
		{`return (1, 2);`, "1:10", comma},
		{`let a = 0; a++, a++;`, "1:15", comma},
		{`if (1, 2) { }`, "1:6", comma},
		{`switch (1, 2) { }`, "1:10", comma},
		{`const a = [1]; return a[0, 0];`, "1:26", comma},
		{"return `${1, 2}`;", "1:12", comma},
		{`switch (1) { case 1, 2: }`, "1:20", "a case takes one value: write case 1: case 2:"},

		{`for (let i = 0, n = 3; i < n; i++) { }`, "1:15", counter},
		{`for (let i, j; i < 3; i++) { }`, "1:11", counter},
		{`for (let i = 0; i < 3, i < 2; i++) { }`, "1:22", counter},
		{`let j = 0; for (let i = 0; i < 3; i++, j++) { }`, "1:38", counter},

		{`outer: for (const x of [1]) { }`, "1:1", label},
		{`const f = () => { outer: for (const x of [1]) { } };`, "1:19", label},
		{`outer: { }`, "1:1", label},
		{`for (const x of [1]) { break outer; }`, "1:30", label},
		{`for (const x of [1]) { continue outer; }`, "1:33", label},

		{`const f = (x) => { id: x };`, "1:20", block},
		{`const f = (x) => { id: x, n: 1 };`, "1:20", block},
		{`const f = (id, n) => { id, n };`, "1:24", block},
		{`const f = (x) => { "id": x };`, "1:20", block},

		{`const { [k]: x } = {};`, "1:9", "Kitwork has no computed key in a pattern: write const x = o[k]"},
	} {
		v := vm.New().Eval(c.source)
		refused := (*syntax.Error)(nil)
		if !errors.As(v.Error(), &refused) || !strings.HasSuffix(v.Error().Error(), ":"+c.at+": "+c.want) {
			t.Errorf("%s: got %v %v, want a compile error at %s: %s", c.source, v, v.Error(), c.at, c.want)
		}
	}
	for _, c := range []struct{ source, want string }{
		{`return Object(5);`, "Object is not a function: only its words are called, Object.word(…)"},
		{`return Math(5);`, "Math is not a function: only its words are called, Math.word(…)"},
		{`return String(Math);`, "Math is a library, not data: it has no text"},
		{"return `${JSON}`;", "JSON is a library, not data: it has no text"},
		{`for (const x of Math) { }`, "Math is not iterable: for…of takes an array or a string"},
	} {
		if v := answer(c.source); v.Code() != value.TypeCode || v.Message() != c.want && !strings.HasSuffix(v.Error().Error(), ": "+c.want) {
			t.Errorf("%s: got %v %q %v, want %s", c.source, v, v.Code(), v.Error(), c.want)
		}
	}
	// các chữ ấy vẫn là tên, là khoá như mọi chữ khác
	for _, c := range []struct{ source, want string }{
		{`const get = 1; const set = 2; const async = 3; return { get, set, async };`, `{"get":1,"set":2,"async":3}`},
		{`const o = { get: (x) => x, set: () => 2, async: 3 }; return [o.get(1), o.set(), o.async];`, `[1,2,3]`},
		{`const x = 1; { x } const f = (x) => { x; }; return [x, f(1)];`, `[1,null]`},
		{"let n = 0; for (const x of [1, 2]) { n += x; break\nn = 9; } return n;", `1`}, // tên ở dòng sau break là câu khác
		{`const a = 1, [b] = [2]; let i = 5, n = 6; for (let i = 0; i < n; i++) { n -= 1; } return [a, b, i, n];`, `[1,2,5,3]`},
	} {
		if v := answer(c.source); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}
