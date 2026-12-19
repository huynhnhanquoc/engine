package host_test

import (
	"math"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/host"
)

// gcPercent đọc GOGC đang đặt: SetGCPercent trả giá trị cũ, đặt lại ngay.
func gcPercent() int {
	p := debug.SetGCPercent(100)
	debug.SetGCPercent(p)
	return p
}

// Người vận hành đặt GOGC hay GOMEMLIMIT: Ceiling không đổi gì.
func TestCeilingLeavesTheOperatorsSettings(t *testing.T) {
	for _, name := range []string{"GOGC", "GOMEMLIMIT"} {
		percent, limit := gcPercent(), debug.SetMemoryLimit(-1)
		stop := host.Ceiling(64<<20, func(key string) (string, bool) { return "200", key == name })
		if gcPercent() != percent || debug.SetMemoryLimit(-1) != limit {
			t.Errorf("%s set: GOGC %d, limit %d, want %d and %d unchanged", name, gcPercent(), debug.SetMemoryLimit(-1), percent, limit)
		}
		stop()
	}
}

// Ceiling tắt nhịp theo tỉ lệ, đặt trần; stop trả lại cả hai như trước.
func TestCeilingSetsAndRestores(t *testing.T) {
	percent, limit := gcPercent(), debug.SetMemoryLimit(-1)
	stop := host.Ceiling(64<<20, nil)
	if got := gcPercent(); got != -1 {
		t.Errorf("GOGC %d under a ceiling, want -1 (off)", got)
	}
	if got := debug.SetMemoryLimit(-1); got != 64<<20 {
		t.Errorf("limit %d, want %d", got, 64<<20)
	}
	stop()
	if gcPercent() != percent || debug.SetMemoryLimit(-1) != limit {
		t.Errorf("after stop: GOGC %d, limit %d, want %d and %d", gcPercent(), debug.SetMemoryLimit(-1), percent, limit)
	}
}

var ceilingBallast []byte

// Phần sống tới nửa trần: GOGC=100 không trần, như mặc định của Go; phần sống xuống dưới một phần tư: trần lại.
func TestCeilingStepsAsideForALargeLiveHeap(t *testing.T) {
	stop := host.Ceiling(16<<20, nil)
	defer stop()
	waitFor := func(what string, percent int, limit int64) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			runtime.GC()
			if gcPercent() == percent && debug.SetMemoryLimit(-1) == limit {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: GOGC %d, limit %d, want %d and %d", what, gcPercent(), debug.SetMemoryLimit(-1), percent, limit)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	ceilingBallast = make([]byte, 32<<20)
	waitFor("32 MB live", 100, math.MaxInt64)
	ceilingBallast = nil
	waitFor("ballast gone", -1, 16<<20)
}
