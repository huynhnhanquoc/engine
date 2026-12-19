package vm_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// vm.New().Run(file) (vm.Read(file).Run() từ 25/11/2026, đổi 03/12/2026): chạy một file .work và trả giá trị return
// của nó, hay lỗi kèm chỗ; Eval(source) chạy một chuỗi. Một Value (03/12/2026): lỗi cũng là Value (IsInvalid), như mọi
// lỗi của engine. VM là một giá trị: mỗi lời đặt trả VM mới, VM cũ không đổi.

// write viết source thành file name trong một thư mục tạm và trả đường dẫn của nó.
func write(t *testing.T, name, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// failed là lời báo (kèm chỗ) của lỗi v, "" khi v không phải lỗi: các ca so lời báo đọc nó.
func failed(v value.Value) string {
	if !v.IsInvalid() {
		return ""
	}
	return v.Error().Error()
}

// Một file chạy xong: Run trả giá trị return của nó.
func TestRun(t *testing.T) {
	result := vm.New().Run(write(t, "sum.work", "const a = 1;\nconst b = 2;\nreturn a + b;"))
	if result.IsInvalid() || result.Number() != 3 {
		t.Fatalf("got %v %q", result.Number(), failed(result))
	}
}

// Greet là một thư viện viết bằng struct: mỗi phương thức chữ hoa nhận và trả value.Value là một tên nó đưa ra (hello).
type Greet struct{}

func (*Greet) Hello(arguments ...value.Value) value.Value { return value.String("hi from a struct") }

// Owner là một thư viện trả lời bằng khoá (Key, Word, như context của một request): owner() đọc context của lượt chạy.
type Owner struct{}

type ownerKey struct{}

func (*Owner) Key(name string) value.Value {
	if name != "owner" {
		return value.Fail(value.TypeCode, "owner has no key %q", name)
	}
	return runtime.NewNative("owner", 0, func(run *runtime.Machine, _ []value.Value) value.Value {
		owner, _ := run.Context().Value(ownerKey{}).(string)
		return value.String(owner)
	})
}

// Library, Context, Energy, Memory đặt những gì lượt chạy dùng: các thư viện import được, context mà code của engine
// đọc, trần lệnh, trần byte.
func TestRunWith(t *testing.T) {
	ctx := context.WithValue(context.Background(), ownerKey{}, "shop.vn")
	source := "import { hello } from \"greet\";\nimport { owner } from \"owner\";\nreturn hello() + \" \" + owner();"
	result := vm.New().Library("greet", value.Struct(&Greet{})).Library("owner", value.Struct(&Owner{})).Context(ctx).Run(write(t, "a.work", source))
	if result.IsInvalid() || result.String() != "hi from a struct shop.vn" {
		t.Errorf("libraries and context: %q %q", result.String(), failed(result))
	}
	loop := write(t, "loop.work", "let n = 0;\nfor (let i = 0; i < 10000; i++) { n = n + i; }\nreturn n;")
	if got := failed(vm.New().Energy(1000).Run(loop)); !strings.Contains(got, "energy") {
		t.Errorf("energy 1000: %q", got)
	}
	if result := vm.New().Run(loop); result.IsInvalid() || result.Number() != 49995000 {
		t.Errorf("the loop under the default energy: %v %q", result.Number(), failed(result))
	}
	grow := write(t, "grow.work", "const parts = [];\nfor (let i = 0; i < 100000; i++) { parts.push(\"part \" + i); }\nreturn parts.length;")
	if got := failed(vm.New().Memory(64 << 10).Run(grow)); !strings.Contains(got, "memory") {
		t.Errorf("memory 64 KB: %q", got)
	}
	if result := vm.New().Run(grow); result.IsInvalid() || result.Number() != 100000 {
		t.Errorf("the default ceilings: %v %q", result.Number(), failed(result))
	}
}

// Một thư viện chỉ là struct, đưa vào bằng con trỏ. File import các chữ của nó (import { hello }), hay chính nó
// (import * as greet: greet.hello() đọc chữ lúc chạy). Một chữ nó không có là lỗi nêu chỗ và các chữ nó có: lúc biên
// dịch với import { … }, lúc chạy với import * as; một thư viện không có, một số, một struct không qua con trỏ là lỗi.
func TestALibraryIsAStruct(t *testing.T) {
	for _, source := range []string{
		"import { hello } from \"greet\";\nreturn hello();",
		"import * as greet from \"greet\";\nreturn greet.hello();",
	} {
		result := vm.New().Library("greet", value.Struct(&Greet{})).Run(write(t, "a.work", source))
		if result.IsInvalid() || result.String() != "hi from a struct" {
			t.Fatalf("%q: got %q %q", source, result.String(), failed(result))
		}
	}
	for _, c := range []struct {
		name, source string
		library      value.Value
		want         string
	}{
		{"a word it has not", "import { hello, bye } from \"greet\";\nreturn 1;", value.Struct(&Greet{}),
			`a.work:1:17: import { bye } from "greet": greet has no word "bye": hello`},
		{"a word it has not, through the namespace", "import * as greet from \"greet\";\nreturn greet.bye();", value.Struct(&Greet{}),
			`a.work:2:14: greet has no word "bye": hello`},
		{"a library it has not", "import { hello } from \"kitwork/greet\";\nreturn 1;", value.Struct(&Greet{}),
			`a.work:1:10: import { hello } from "kitwork/greet": there is no library "kitwork/greet": libraries are imported by their name, without "kitwork/": "greet"`},
		{"a number", "return 1;", value.Number(5), `the library "greet" is number: a library is a struct, given as value.Struct(&Greet{})`},
		{"nothing", "return 1;", value.Value{}, `the library "greet" is undefined: a library is a struct`},
		{"a pointer to a number", "return 1;", value.Struct(new(int)), `the library "greet" is *int: a library is a struct`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := failed(vm.New().Library("greet", c.library).Run(write(t, "a.work", c.source))); !strings.Contains(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// import "m" (như JavaScript): chỉ nạp module, không gắn tên nào; module phải có. import {} from "m" cũng vậy. Gắn tên
// nào thì phải import tên ấy: greet không phải một tên của file.
func TestImportAlone(t *testing.T) {
	for _, source := range []string{"import \"greet\";\nreturn 1;", "import {} from \"greet\";\nreturn 1;"} {
		if result := vm.New().Library("greet", value.Struct(&Greet{})).Run(write(t, "a.work", source)); result.IsInvalid() || result.Number() != 1 {
			t.Errorf("%q: %v %q", source, result.Number(), failed(result))
		}
	}
	for _, c := range []struct{ name, source, want string }{
		{"a library it has not", "import \"nothing\";\nreturn 1;", `a.work:1:1: import "nothing": there is no library "nothing": "greet"`},
		{"no name is bound", "import \"greet\";\nreturn greet.hello();", "a.work:2:8: greet is not defined: declare it with const or let, or import it"},
		{"a name without from", "import greet;\nreturn 1;", `a.work:1:13: expected from, found ";"`},
		{"neither a name nor a string", "import 5 from \"greet\";\nreturn 1;", `a.work:1:8: import takes a name, { names }, * as name, or the module alone`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := failed(vm.New().Library("greet", value.Struct(&Greet{})).Run(write(t, "a.work", c.source))); !strings.Contains(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Fallback là một thư viện có chữ default (phương thức Default): import x from "fallback" lấy chữ ấy.
type Fallback struct{}

func (*Fallback) Default(arguments ...value.Value) value.Value { return value.String("the default") }
func (*Fallback) Hello(arguments ...value.Value) value.Value   { return value.String("hello") }

// import x from "m" (như JavaScript: import { default as x } from "m"): tên default của thư viện là chữ Default của
// struct khi nó có, không thì chính struct ấy. Trộn được với { names } và với * as name. Thư viện không có là lỗi nêu
// chỗ của tên.
func TestDefaultImport(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"import greet from \"greet\";\nreturn greet.hello();", "hi from a struct"},
		{"import { default as greet } from \"greet\";\nreturn greet.hello();", "hi from a struct"},
		{"import greet, { hello } from \"greet\";\nreturn greet.hello() + \" / \" + hello();", "hi from a struct / hi from a struct"},
		{"import greet, * as all from \"greet\";\nreturn all.hello();", "hi from a struct"},
		{"import fallback from \"fallback\";\nreturn fallback();", "the default"},
	} {
		result := vm.New().Library("greet", value.Struct(&Greet{})).Library("fallback", value.Struct(&Fallback{})).Run(write(t, "a.work", c.source))
		if result.IsInvalid() || result.String() != c.want {
			t.Errorf("%q: got %q %q; want %q", c.source, result.String(), failed(result), c.want)
		}
	}
	got := failed(vm.New().Library("greet", value.Struct(&Greet{})).Run(write(t, "a.work", "import greet from \"nothing\";\nreturn 1;")))
	if want := `a.work:1:8: import greet from "nothing": there is no library "nothing": "greet"`; !strings.Contains(got, want) {
		t.Errorf("a library it has not: %q, want %q", got, want)
	}
}

// Library thêm vào bản chép vm giữ, không vào bảng người gọi đưa cho Libraries: một bảng dùng chung cho nhiều vm không
// đổi.
func TestLibraryLeavesTheSharedTableAlone(t *testing.T) {
	shared := map[string]value.Value{"owner": value.Struct(&Owner{})}
	vm.New().Libraries(shared).Library("greet", value.Struct(&Greet{}))
	if _, found := shared["greet"]; found || len(shared) != 1 {
		t.Errorf("Library wrote into the table given to Libraries: %v", shared)
	}
}

// Mỗi lời đặt trả một VM mới và để nguyên VM nó được gọi trên: một VM gốc (base) dẫn ra VM của từng file mà không đổi.
// Libraries thêm vào những gì VM đã có, không thay.
func TestAVMIsAValue(t *testing.T) {
	file := write(t, "a.work", "import { hello } from \"greet\";\nreturn hello();")
	base := vm.New().Library("owner", value.Struct(&Owner{})).Energy(1000)
	derived := base.Library("greet", value.Struct(&Greet{})).Energy(0)
	if result := derived.Run(file); result.IsInvalid() || result.String() != "hi from a struct" {
		t.Fatalf("the derived vm: %q %q", result.String(), failed(result))
	}
	if got := failed(base.Run(file)); !strings.Contains(got, `there is no library "greet": "owner"`) {
		t.Errorf("Library changed the vm it was called on: %q", got)
	}
	loop := write(t, "loop.work", "let n = 0;\nfor (let i = 0; i < 10000; i++) { n = n + i; }\nreturn n;")
	if got := failed(base.Run(loop)); !strings.Contains(got, "energy") {
		t.Errorf("Energy(0) on the derived vm changed the base: %q", got)
	}
	merged := base.Libraries(map[string]value.Value{"greet": value.Struct(&Greet{})})
	both := write(t, "both.work", "import { hello } from \"greet\";\nimport { owner } from \"owner\";\nreturn hello();")
	if result := merged.Run(both); result.IsInvalid() {
		t.Errorf("Libraries replaced what the vm had: %q", failed(result))
	}
}

// Một VM dùng chung chạy được nhiều file trên nhiều goroutine cùng lúc, mỗi lượt thêm thư viện của riêng nó (chạy
// dưới -race).
func TestOneVMManyRuns(t *testing.T) {
	base := vm.New().Library("owner", value.Struct(&Owner{}))
	files := []string{
		write(t, "one.work", "import { hello } from \"greet\";\nreturn hello();"),
		write(t, "two.work", "import { hello } from \"greet\";\nreturn hello() + \"!\";"),
	}
	var group sync.WaitGroup
	for i := range 16 {
		group.Go(func() {
			want := []string{"hi from a struct", "hi from a struct!"}[i%2]
			result := base.Library("greet", value.Struct(&Greet{})).Run(files[i%2])
			if result.IsInvalid() || result.String() != want {
				t.Errorf("run %d: %q %q", i, result.String(), failed(result))
			}
		})
	}
	group.Wait()
}

// Eval chạy một chuỗi: cùng thư viện, cùng trần như Run; lời báo gọi nó là eval.
func TestEval(t *testing.T) {
	result := vm.New().Library("greet", value.Struct(&Greet{})).Eval("import { hello } from \"greet\";\nreturn hello();")
	if result.IsInvalid() || result.String() != "hi from a struct" {
		t.Fatalf("got %q %q", result.String(), failed(result))
	}
	if got := failed(vm.New().Eval("const empty = null;\nreturn empty.name;")); !strings.Contains(got, "eval:2:") {
		t.Errorf("a run error: %q, want it at eval:2:", got)
	}
	if got := failed(vm.New().Eval("return (1 +;")); !strings.Contains(got, "eval:1:") {
		t.Errorf("a syntax error: %q, want it at eval:1:", got)
	}
	if got := failed(vm.New().Energy(1000).Eval("let n = 0;\nfor (let i = 0; i < 10000; i++) { n = n + i; }\nreturn n;")); !strings.Contains(got, "energy") {
		t.Errorf("energy 1000: %q", got)
	}
}

// Mỗi chỗ Run dừng: file không có, cú pháp sai, biên dịch sai (một thư viện không cấp), lỗi lúc chạy; lỗi có chỗ.
func TestRunErrors(t *testing.T) {
	if result := vm.New().Run(filepath.Join(t.TempDir(), "none.work")); !errors.Is(result.Error(), fs.ErrNotExist) {
		t.Errorf("no file: %q", failed(result))
	}
	for _, c := range []struct{ name, source, want string }{
		{"syntax", "return (1 +;", "a.work:1:"},
		{"compile", "import { application } from \"application\";\nreturn 1;", "application"},
		{"run", "const empty = null;\nreturn empty.name;", "a.work:2:"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := failed(vm.New().Run(write(t, "a.work", c.source))); !strings.Contains(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
