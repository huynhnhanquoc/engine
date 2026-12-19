package vm_test

import (
	"bytes"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// console là một quyền của nút, không của cả tiến trình (17/12/2026): vm.New() cấp console viết ra os.Stdout (quyền của
// gốc); Global("console", …) cấp console khác cho code của VM ấy, VM nó được gọi trên không đổi; bảng thuần của
// core/global (Math, JSON) không có console và không ai ghi vào nó.
func TestAVMGrantsItsConsole(t *testing.T) {
	if _, found := global.Table()["console"]; found {
		t.Fatal("console is in the shared table of core/global: every node would write to one place")
	}
	var out bytes.Buffer
	base := vm.New()
	shop := base.Global("console", global.Console(&out, "[shop] "))
	if result := shop.Eval(`console.log("hi", 1); return "" + Math.max(1, 2);`); result.IsInvalid() || result.String() != "2" {
		t.Fatalf("a vm with its own console: %q %q", result.String(), failed(result))
	}
	if out.String() != "[shop] [console.log] hi 1\n" {
		t.Errorf("the vm's console wrote %q", out.String())
	}
	if result := base.Eval(`return typeof console.log;`); result.String() != "function" {
		t.Errorf("vm.New() has no console: %q %q", result.String(), failed(result))
	}
	if _, found := global.Table()["console"]; found {
		t.Error("Global wrote into the shared table of core/global")
	}
	none := vm.New().Global("console", global.Console(&out, "[x] ")).Global("JSON", global.Table()["Math"])
	if result := none.Eval(`return "" + JSON.max(3, 4);`); result.String() != "4" {
		t.Errorf("Global replaces a name: %q %q", result.String(), failed(result))
	}
}
