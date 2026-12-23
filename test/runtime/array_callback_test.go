package runtime_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ gọi lại của mảng ghi hàm và đối số lên ngăn xếp của lượt chạy (value.Execution.Callback): một chữ lồng trong hàm
// gọi lại ghi lên ngay trên đó. Lời gọi ngoài phải vẫn đưa đúng phần tử, chỉ số, mảng của nó sau mỗi lời gọi
// trong (21/12/2026).
func TestArrayCallbacksNested(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{`return JSON.stringify([1, 2].map((x, i, a) => [3, 4, 5].map((y, j, b) => x * 100 + y * 10 + i + j + a.length + b.length)));`, `[[135,146,157],[236,247,258]]`},
		{`return [1, 2, 3].reduce((s, x, i, a) => s + [5, 6].reduce((t, y, j, b) => t + y * j + b.length, 0) + x * 10 + i + a.length, 0);`, `102`},
		{`return JSON.stringify([1, 2, 3].filter((x, i) => [7, 8].some((y, j) => y + j === x + i + 6)));`, `[1,2]`},
		{`return [10, 20, 30].findLastIndex((x, i, a) => [1].every((y) => y === 1) && i === a.length - 2);`, `1`},
		{`return JSON.stringify([1, 2].flatMap((x, i) => [5, 6].map((y, j) => x + y + i + j)));`, `[6,8,8,10]`},
	} {
		got, err := run(t, c.source, 1<<30)
		if err == nil && got.IsInvalid() {
			err = got.Error()
		}
		if err != nil {
			t.Errorf("%s: %v", c.source, err)
			continue
		}
		text := got.String()
		if got.IsNumber() {
			text = got.NumberText()
		}
		if text != c.want {
			t.Errorf("%s = %s, want %s", c.source, text, c.want)
		}
	}
}

// Một máy trả về kho rồi lấy lại (Release, Take) vẫn gọi lại được hàm của chương trình, với năng lượng và bộ đếm byte
// của lượt mới, dù lượt trước đã dừng vì hết bộ nhớ.
func TestArrayCallbacksOnAReusedMachine(t *testing.T) {
	compile := func(source string) *compiler.Function {
		program, err := syntax.Parse("test.work", source)
		if err != nil {
			t.Fatal(err)
		}
		main, err := compiler.Compile(program, compiler.Options{Globals: global.Table()})
		if err != nil {
			t.Fatal(err)
		}
		return main
	}
	words := compile("return [1, 2, 3].map((x) => x * 2).filter((x) => x > 2).reduce((s, x) => s + x, 0);")
	heavy := compile(`const kept = [1, 2, 3, 4].map((x) => "y".repeat(1000000)); return kept.length;`)
	options := runtime.Options{Prototypes: global.Prototypes(), Energy: 1 << 30, Memory: 2 << 20}
	var spent int64
	for i := range 20 {
		m := runtime.Take(options)
		if m.Bytes() != 0 || m.Energy() != 1<<30 || m.Stopped().IsInvalid() {
			t.Fatalf("run %d starts with %d bytes, %d energy, stopped %v", i, m.Bytes(), m.Energy(), m.Stopped().IsInvalid())
		}
		if got := m.Run(words); got.IsInvalid() || got.Number() != 10 {
			t.Fatalf("run %d = %v", i, got.Error())
		}
		if i > 0 && 1<<30-m.Energy() != spent {
			t.Errorf("run %d spent %d, the first %d", i, 1<<30-m.Energy(), spent)
		}
		spent = 1<<30 - m.Energy()
		if got := m.Run(heavy); !got.IsInvalid() {
			t.Errorf("run %d: 4 MB kept under 2 MB is not refused", i)
		}
		m.Release()
	}
}

// Một hàm gọi lại chạm trần độ sâu gọi, hay lỗi, không để lại gì trên ngăn xếp: lời gọi sau trên cùng máy vẫn đúng.
func TestArrayCallbacksLeaveTheStackClean(t *testing.T) {
	program, _ := syntax.Parse("test.work", "const deep = (n) => [n].map((x) => deep(x + 1)); return { deep, abs: Math.abs, ok: () => [1, 2].map((x) => x + 1).length };")
	main, err := compiler.Compile(program, compiler.Options{Globals: global.Table()})
	if err != nil {
		t.Fatal(err)
	}
	m := runtime.New(runtime.Options{Prototypes: global.Prototypes()})
	table := m.Run(main)
	deep, _ := table.Get("deep")
	ok, _ := table.Get("ok")
	abs, _ := table.Get("abs")
	before := len(m.Stack)
	for range 3 {
		if got := m.Call(deep, value.Number(0)); !got.IsInvalid() {
			t.Fatal("endless callbacks are not refused")
		}
		if got := m.Callback(deep, value.Number(0)); !got.IsInvalid() {
			t.Fatal("endless callbacks are not refused")
		}
		if got := m.Callback(abs, value.Number(-3)); got.Number() != 3 {
			t.Fatalf("Math.abs called back = %v", got.Error())
		}
		if got := m.Call(ok); got.Number() != 2 {
			t.Fatalf("after a refused call = %v", got.Error())
		}
		if len(m.Stack) != before {
			t.Fatalf("%d values left on the stack", len(m.Stack)-before)
		}
	}
}

// Cái map giữ trong lúc hàm gọi lại chạy thì quên khi map xong (LetGo): hai nghìn mảng 32 KB làm ra rồi bỏ không chạm
// trần 2 MB.
func TestArrayCallbacksLetGo(t *testing.T) {
	got := runMetered(t, `const big = Array.from({ length: 1000 }, (_, i) => i);
let n = 0;
for (let i = 0; i < 2000; i++) { n = n + big.map((x) => x).length + big.flatMap((x) => x).length; }
return n;`, 2*mib)
	if got.IsInvalid() || got.Number() != 4_000_000 {
		t.Fatalf("maps made and dropped: %v", got.Error())
	}
}
