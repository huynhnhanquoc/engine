package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ thuần của Value (trim…) không tự tính năng lượng: cửa gọi tính cho nó theo chuỗi được đưa (20/12/2026). Trăm
// lần trim một chuỗi 1 MB tốn hơn hẳn trăm vòng lặp trần, nên một ngân sách vừa cho vòng lặp phải hết giữa chừng.
func TestThePureWordDoorSpends(t *testing.T) {
	program, err := syntax.Parse("pure.work", "return (s) => { for (let i = 0; i < 100; i++) { s.trim(); } return 0; };")
	if err != nil {
		t.Fatal(err)
	}
	main, _ := compiler.Compile(program, compiler.Options{Globals: global.Table()})
	m := runtime.New(runtime.Options{Prototypes: global.Prototypes(), Energy: 100000})
	f := m.Run(main)
	if r := m.Call(f, value.String(strings.Repeat("y", 1<<20))); r.Code() != value.EnergyCode {
		t.Errorf("a hundred trims of 1 MB within 100 000 units: want ENERGY_LIMIT, got %v", r.Error())
	}
	m = runtime.New(runtime.Options{Prototypes: global.Prototypes(), Energy: 100000})
	f = m.Run(main)
	if r := m.Call(f, value.String("  short  ")); r.IsInvalid() {
		t.Errorf("a hundred trims of a short text cost only their instructions: %v", r.Error())
	}
}
