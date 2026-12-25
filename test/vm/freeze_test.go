package vm_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Run trả giá trị file return đã đóng băng như dữ liệu dùng chung (03/12/2026): file chạy một lần, rồi mọi lượt chạy
// sau (request, lượt lịch) cùng gọi các hàm nó để lại, trên máy của lượt ấy. Đọc được; ghi vào thứ file dựng, hay vào
// biến một hàm của nó giữ, là lỗi, kể cả khi người gọi không tự đóng băng.
func TestRunFreezesTheResult(t *testing.T) {
	source := `let count = 0;
const seen = { names: ["a"] };
return { seen: seen, add: () => { count = count + 1; return count; }, read: () => seen.names.length, drop: () => delete seen.names };`
	result := vm.New().Run(write(t, "shared.work", source))
	if result.IsInvalid() {
		t.Fatal(result.Error())
	}
	seen, _ := result.Get("seen")
	names, _ := seen.Get("names")
	if !result.IsShared() || !seen.IsShared() || !names.IsShared() {
		t.Fatalf("shared: the result %v, seen %v, seen.names %v", result.IsShared(), seen.IsShared(), names.IsShared())
	}

	// một lượt sau, trên một máy khác: máy đã chạy file không còn
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	read, _ := result.Get("read")
	if out := m.Call(read); out.Number() != 1 {
		t.Errorf("read: %v", out)
	}
	add, _ := result.Get("add")
	if out := m.Call(add); !out.IsInvalid() || !strings.Contains(out.Message(), "every run shares it") {
		t.Errorf("add wrote a variable every run shares: %v", out)
	}
	drop, _ := result.Get("drop")
	if out := m.Call(drop); !out.IsInvalid() || out.Code() != "TYPE" || names.Len() != 1 || seen.Count() != 1 {
		t.Errorf("drop deleted a key every run shares: %v", out)
	}
}
