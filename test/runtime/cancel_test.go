package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Máy xem context của lượt chạy (03/12/2026): mỗi watchEvery lệnh, và ở lệnh đầu. Request bị huỷ hay hết giờ, engine
// tắt: code .work dừng ở EXECUTION_CANCELLED, không chạy tiếp tới khi hết năng lượng. Không context nào dừng được thì
// máy chạy như trước.

// long là một vòng đủ dài để chạy cả giây nếu không ai dừng nó, với năng lượng không bao giờ hết trước.
const long = `let n = 0;
for (let i = 0; i < 20000000; i++) { n = n + i; }
return n;`

// Hết giờ giữa chừng: lượt chạy dừng với EXECUTION_CANCELLED, và lỗi Go của nó là context.DeadlineExceeded.
func TestARunStopsWhenItsContextEnds(t *testing.T) {
	main := compileSource(t, long)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Context: ctx, Energy: 1 << 40})
	defer m.Release()
	start := time.Now()
	v := m.Run(main)
	if !v.IsInvalid() || v.Code() != value.CancelledCode || !errors.Is(v.Error(), context.DeadlineExceeded) {
		t.Fatalf("after %v: got %v (code %q)", time.Since(start), v, v.Code())
	}
	if v.Location() == "" {
		t.Errorf("the error has no place: %v", v)
	}
}

// Context đã dừng trước khi chạy: không lệnh nào chạy, kể cả một file ngắn hơn watchEvery lệnh.
func TestARunWithAnEndedContextDoesNotStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Context: ctx})
	defer m.Release()
	v := m.Run(compileSource(t, "return 1;"))
	if !v.IsInvalid() || v.Code() != value.CancelledCode || !errors.Is(v.Error(), context.Canceled) {
		t.Fatalf("got %v (code %q)", v, v.Code())
	}
}

// Một context còn sống không đổi chỗ hết năng lượng: cùng lỗi, cùng chỗ, năng lượng về đúng 0 như khi không có context.
func TestALiveContextKeepsTheEnergyLimit(t *testing.T) {
	main := compileSource(t, `const fib = (n) => n < 2 ? n : fib(n - 1) + fib(n - 2); return fib(20);`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, energy := range []int64{1, 63, 64, 65, 1000, 4099} {
		plain := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Energy: energy})
		want := plain.Run(main)
		plain.Release()
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Context: ctx, Energy: energy})
		got := m.Run(main)
		left := m.Energy()
		m.Release()
		if got.Code() != value.EnergyCode || got.Error().Error() != want.Error().Error() || left != 0 {
			t.Errorf("energy %d: got %v with %d left, want %v with 0", energy, got, left, want)
		}
	}
}
