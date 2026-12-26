package javascript_test

import (
	"io"
	"testing"

	globals "github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Một đối số là lỗi thì lỗi ấy là kết quả của chữ thư viện, chữ không chạy, lời giữ nguyên: runtime.Invoke làm việc
// này trước khi tới chữ (thử 17/12/2026: cửa của chữ không kiểm lại). Math.random không đọc đối số nào: chỉ
// Invoke trả được lỗi của nó.
func TestLibraryWordsReturnAnInvalidArgument(t *testing.T) {
	machine := runtime.New(runtime.Options{Prototypes: globals.Prototypes()})
	failure := value.Invalid("boom from an argument")
	for _, c := range []struct{ library, word string }{
		{"Math", "random"}, {"Math", "abs"}, {"Math", "max"}, {"Math", "pow"}, {"JSON", "parse"}, {"JSON", "stringify"},
	} {
		library, _ := lookup(c.library)
		got := runtime.Invoke(machine, library, c.word, []value.Value{value.Number(1), failure})
		if c.word == "random" || c.word == "abs" || c.word == "parse" || c.word == "stringify" {
			got = runtime.Invoke(machine, library, c.word, []value.Value{failure})
		}
		if !got.IsInvalid() || got.Error() != failure.Error() {
			t.Errorf("%s.%s with an invalid argument gave %s, want the argument's error", c.library, c.word, shown(got))
		}
	}
}

// Một chữ thư viện đọc ra làm hàm có f.length của hàm JavaScript ấy: số đối số chữ khai (17/12/2026: chữ khai đúng các
// đối số của nó). Hàm nhận bao nhiêu cũng được (...Value) lấy số của JavaScript ở một bảng (runtime.libraryLengths).
func TestLibraryWordsHaveJavaScriptsLength(t *testing.T) {
	for _, c := range []struct {
		library, word string
		length        int
	}{
		{"Math", "abs", 1}, {"Math", "pow", 2}, {"Math", "atan2", 2}, {"Math", "imul", 2}, {"Math", "random", 0},
		{"JSON", "parse", 2}, {"JSON", "stringify", 3}, {"console", "log", 0},
		{"Math", "max", 2}, {"Math", "min", 2}, {"Math", "hypot", 2}, {"Object", "assign", 2}, {"Number", "isInteger", 1},
		{"String", "fromCharCode", 1}, {"String", "fromCodePoint", 1}, {"Date", "UTC", 7}, {"Array", "of", 0}, {"Array", "from", 1},
	} {
		library, _ := lookup(c.library)
		if c.library == "console" { // console không ở bảng thuần: vm cấp nó
			library = globals.Console(io.Discard, "")
		}
		fn := runtime.Member(library, c.word)
		native, ok := fn.Function().(*runtime.Native)
		if !ok {
			t.Fatalf("%s.%s read as %v", c.library, c.word, fn)
		}
		if native.Length() != c.length {
			t.Errorf("%s.%s.length is %d, want %d", c.library, c.word, native.Length(), c.length)
		}
	}
}

// plain là một thư viện không nhúng value.Functions: chữ đọc ra không gọi là một hàm mới mỗi lần.
type plain struct{}

func (*plain) Twice(m *value.Execution, x value.Value) value.Value { return x }

// Hàm của một chữ đọc ra không gọi nằm trong chính thư viện (value.Functions, 17/12/2026): cùng một thư viện đọc hai
// lần là một hàm (Math.max === Math.max); hai console là hai thư viện, mỗi cái hàm của riêng nó, mất theo nó; struct
// không nhúng Functions dựng hàm mới mỗi lần.
func TestAWordReadOutIsHeldByItsLibrary(t *testing.T) {
	first := globals.Console(io.Discard, "[a] ")
	second := globals.Console(io.Discard, "[b] ")
	if !runtime.Member(first, "log").Identical(runtime.Member(first, "log")) {
		t.Error("console.log read twice from one console gave two functions")
	}
	if runtime.Member(first, "log").Identical(runtime.Member(second, "log")) {
		t.Error("two consoles share one console.log: the function is not held by its library")
	}
	math := globals.Table()["Math"]
	if !runtime.Member(math, "max").Identical(runtime.Member(math, "max")) {
		t.Error("Math.max read twice gave two functions")
	}
	p := value.Struct(&plain{})
	a, b := runtime.Member(p, "twice"), runtime.Member(p, "twice")
	if !a.IsFunction() || a.Identical(b) {
		t.Errorf("a library without value.Functions: %s, %s, want two functions", shown(a), shown(b))
	}
}
