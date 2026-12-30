package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Một hàm chạy trước dòng khai của biến nó dùng: lỗi mang mã NOT_INITIALIZED (ReferenceError của JavaScript), safe bắt
// được, và sau dòng khai thì biến dùng như thường (engine2/docs/language.md mục 2.2, 5.4; 29/12/2026).
func TestNotInitializedHasItsCode(t *testing.T) {
	for _, c := range []struct{ name, source string }{
		{"read", `const f = () => x; f(); const x = 1;`},
		{"write", `const f = () => { x = 2; }; f(); let x = 1;`},
		{"add to", `const f = () => { x += 2; }; f(); let x = 1;`},
		{"step", `const f = () => x++; f(); let x = 1;`},
		{"typeof", `const f = () => typeof x; f(); const x = 1;`},
		{"call", `const f = () => g(); f(); const g = () => 1;`},
		{"member", `const f = () => x?.a; f(); const x = {};`},
		{"a function lifted", `f(); const x = 1; function f() { return x; }`},
		{"its own declaration", `const x = (() => x)();`},
		{"a parameter", `const f = (a = (() => b)(), b) => a; f(undefined, 5);`},
		{"a pattern", `const { a = (() => b)(), b } = { b: 4 };`},
		{"a case", `switch (2) { case 1: const k = 5; case 2: g(); function g() { return k; } }`},
		{"the second turn of a loop", `for (const i of [0, 1]) { const f = () => k; if (i === 1) f(); const k = i; }`},
		{"inside a word", `const f = () => [1].map(() => x); f(); const x = 1;`},
	} {
		if v := answer(c.source); v.Code() != value.NotInitializedCode || !strings.Contains(v.Message(), "is used before its declaration at 1:") {
			t.Errorf("%s: got %v %q %v", c.name, v, v.Code(), v.Error())
		}
	}
	for _, c := range []struct{ source, want string }{
		{`const f = () => x; const before = safe(f); const x = 1; const after = safe(f); return [before.error.code, before.error.message.split(" at ")[0], before.value, after.value, after.error];`,
			`["NOT_INITIALIZED","x is used before its declaration",null,1,null]`},
		{`const f = () => x; const a = safe(f).error; const b = safe(f).error; const x = 1; return [a.code === b.code, a.code === "NOT_INITIALIZED"];`, `[true,true]`},
		{`return [safe(() => null.a).error.code, safe(() => "a".repeat(-1)).error.code, safe(() => JSON.parse("{")).error.code, safe(() => error("no")).error.code];`, `["TYPE","RANGE","INVALID_INPUT","FAIL"]`},
	} {
		if v := answer(c.source); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}
