package vm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// safe(f) trả { value, error }, error(message) là một lỗi mã FAIL đi lên ngay (25/12/2026).
func TestSafe(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"a function that ends", `return safe(() => 1);`, `{"value":1,"error":null}`},
		{"a false value is no error", `return [false, 0, "", null, undefined].map((v) => safe(() => v)).map((r) => r.error);`,
			`[null,null,null,null,null]`},
		{"error(…) says why and where", "const order = (items) => {\n  if (items.length === 0) { return error(\"Đơn hàng trống\"); }\n  return items;\n};\nconst r = safe(() => order([]));\nreturn [r, r.value === undefined, order([1])];",
			`[{"error":{"code":"FAIL","message":"Đơn hàng trống","at":"eval:2:36"}},true,[1]]`},
		{"an error of the engine", `return safe(() => JSON.parse("{")).error;`, `{"code":"INVALID_INPUT","message":"JSON.parse: expected a key at byte 1","at":"eval:1:24"}`},
		{"a word given as it is has no place", `return safe(JSON.parse).error;`, `{"code":"INVALID_INPUT","message":"JSON.parse: unexpected character 'u' at byte 0","at":null}`},
		{"a use before the declaration", `return safe(() => { const f = () => x; f(); const x = 1; return x; }).error.code;`, `"NOT_INITIALIZED"`},
		{"an error goes up through the words of the engine", `const seen = []; const r = safe(() => [1, 2, 3].map((n) => { seen.push(n); return n === 2 ? error("two") : n; })); return [r.error.message, seen];`,
			`["two",[1,2]]`},
		{"an error goes up through frames and expressions", `const f = () => error("deep"); const g = () => [1, { a: f() + 1 }]; const h = () => { const x = g(); return typeof x; }; return safe(h).error.message;`, `"deep"`},
		{"safe in safe", `return safe(() => safe(() => error("in")).error.message);`, `{"value":"in","error":null}`},
		{"what was done stays done", `const o = { a: 1 }; const r = safe(() => { o.a = 2; return error("no"); }); return [o.a, r.error.message];`, `[2,"no"]`},
		{"the names of the result", `const { value, error: failure } = safe(() => 3); return [value, failure, Object.keys(safe(() => error("x")))];`, `[3,null,["value","error"]]`},
		{"the result is an object of the program", `const r = safe(() => 1); r.value = 2; return r;`, `{"value":2,"error":null}`},
		{"error() without words", `return [safe(() => error()), safe(() => error(404)), safe(() => error(null))].map((r) => r.error.message);`, `["error","404","null"]`},
		{"names of the program come first", `const safe = (x) => x + 1; const error = (x) => x * 2; const f = () => { error(1); return safe(5); }; return f();`, `6`},
		{"error is a name to take apart", `const { error } = safe(() => 3); return error;`, `null`},
		{"safe as a callback", `return [() => 1, () => error("b")].map(safe).map((r) => r.error === null);`, `[true,false]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			result := vm.New().Eval(c.source)
			got := vm.New().Global("result", result).Eval("return JSON.stringify(result);")
			if result.IsInvalid() || got.String() != c.want {
				t.Errorf("got %s %q, want %s", got.String(), failed(result), c.want)
			}
		})
	}
	for _, c := range []struct{ name, source, want string }{
		{"error without safe ends the run", `const x = 1 + error("no"); return 5;`, `eval:1:15: no`},
		{"an error given on", "const r = safe(() => error(\"x\"));\nreturn error(r.error.message + \"!\");", `eval:2:8: x!`},
		{"safe of a call runs it before safe", `return safe(JSON.parse("1"));`, `eval:1:8: safe takes one function: write safe(() => …)`},
		{"safe of nothing", `return safe();`, `eval:1:8: safe takes one function: write safe(() => …)`},
		{"safe of two", `return safe(() => 1, () => 2);`, `eval:1:8: safe takes one function: write safe(() => …)`},
		{"safe of a name that is no function", `const g = 5; return safe(g);`, `eval:1:21: safe takes a function: write safe(() => …)`},
		{"error alone in a function", `const f = () => { error("x"); };`, `eval:1:19: error(…) stops the function: write return error(…)`},
		{"throw", `throw "x";`, `eval:1:1: Kitwork has no throw: write return error("…")`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := failed(vm.New().Eval(c.source)); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
	// lỗi không có mã chỉ còn từ một struct của Go trả Invalid
	if result := vm.New().Global("codeless", value.Struct(&codeless{})).Eval(`return JSON.stringify(safe(() => codeless.stop).error);`); result.String() != `{"code":null,"message":"no reason","at":"eval:1:43"}` {
		t.Errorf("an error without a code: %v %q", result, failed(result))
	}
	if result := vm.New().Eval(`error("the settings are wrong");`); failed(result) != "eval:1:1: the settings are wrong" || result.Code() != value.FailCode {
		t.Errorf("error at the top of a file: %q %q", failed(result), result.Code())
	}
}

// codeless là một struct của engine trả một lỗi không có mã.
type codeless struct{}

func (*codeless) Stop() value.Value { return value.Invalid("no reason") }

// Lỗi dừng cả lượt chạy đi thẳng qua mọi safe.
func TestSafeDoesNotHoldTheEndOfTheRun(t *testing.T) {
	for _, c := range []struct{ name, source, code string }{
		{"energy", `const spin = () => { let n = 0; for (let i = 0; i < 1000000000; i++) { n = n + 1; } return n; };`, value.EnergyCode},
		{"memory", `const spin = () => { const kept = []; for (let i = 0; i < 1000; i++) { kept.push("y".repeat(1000000) + i); } return kept; };`, value.MemoryCode},
		{"depth", `const spin = () => spin();`, value.RangeCode},
	} {
		t.Run(c.name, func(t *testing.T) {
			result := vm.New().Eval(c.source + ` const r = safe(() => safe(() => spin()).error); return "held";`)
			if result.Code() != c.code {
				t.Errorf("got %q %q (code %q)", result.String(), failed(result), result.Code())
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	stop := value.Struct(&stopper{cancel})
	result := vm.New().Context(ctx).Library("stop", stop).Eval(`import { now } from "stop"; const r = safe(() => { now(); for (let i = 0; i < 1000; i++) { } return 1; }); return "held";`)
	if result.Code() != value.CancelledCode || !errors.Is(result.Error(), context.Canceled) {
		t.Errorf("cancelled: got %q %q", result.String(), failed(result))
	}
}

type stopper struct{ cancel func() }

func (s *stopper) Now() value.Value { s.cancel(); return value.Value{} }

// Một vòng lặp toàn lỗi: máy không giữ gì của lời gọi đã hỏng, và mỗi lỗi có giá của nó nên lượt chạy dừng trong hạn.
func TestSafeInALoop(t *testing.T) {
	result := vm.New().Memory(16 << 20).Energy(1_000_000_000).Eval(`const list = Array.from({ length: 1000 }, (_, i) => i); let n = 0;
for (let i = 0; i < 1000; i++) { const r = safe(() => list.map((x) => x === 999 ? error("last " + i) : [x])); if (r.error) { n++; } }
return n;`)
	if result.Number() != 1000 {
		t.Errorf("got %q %q", result.String(), failed(result))
	}
	start := time.Now()
	result = vm.New().Eval(`for (let i = 0; i < 1000000000; i++) { safe(() => error("x")); }`)
	if took := time.Since(start); result.Code() != value.EnergyCode || took > 2*time.Second {
		t.Errorf("got %q after %v", failed(result), took)
	}
	// một lỗi thu được đắt hơn một lời gọi xong
	for body, code := range map[string]string{`safe(() => i)`: "", `safe(() => error("x"))`: value.EnergyCode} {
		if result := vm.New().Energy(150_000).Eval(`for (let i = 0; i < 1000; i++) { ` + body + `; } return 1;`); result.Code() != code {
			t.Errorf("%s a thousand times: %q", body, failed(result))
		}
	}
	// lời báo là một chuỗi mới nằm trong object lỗi: nó được đếm
	result = vm.New().Memory(16 << 20).Energy(100_000_000).Eval(`const long = "y".repeat(1000000); const kept = []; for (let i = 0; i < 1000; i++) { kept.push(safe(() => error(long))); } return kept.length;`)
	if result.Code() != value.MemoryCode {
		t.Errorf("long messages: got %q %q", result.String(), failed(result))
	}
}

// Một trang đọc tên của bảng chung trước tên của dữ liệu: safe và error không ở đó, { error } của trang là dữ liệu.
func TestSafeIsNotInTheSharedTable(t *testing.T) {
	for name := range global.Program() {
		if _, found := global.Table()[name]; found {
			t.Errorf("%s is in the shared table of core/global", name)
		}
	}
	if names := global.Program(); len(names) != 2 || !strings.Contains(vm.New().Eval("return typeof safe + typeof error;").String(), "functionfunction") {
		t.Errorf("the names of a program: %v", names)
	}
}
