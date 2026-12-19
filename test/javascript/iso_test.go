package javascript_test

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	globals "github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ ISO viết tay (appendISO) giống hệt time.Format của Go với layout của toISOString,
// trên cả khoảng thời điểm Kitwork giữ (1678 tới 2262), trước và sau 1970, mọi phần nanosecond.
func TestISOMatchesGo(t *testing.T) {
	json, _ := lookup("JSON")
	onMachine := runtime.New(runtime.Options{Prototypes: globals.Prototypes(), Energy: 1 << 62, Memory: 1 << 62}) // JSON nằm trên máy: một máy cho cả vòng, trần đủ cho 200000 lần
	random := rand.New(rand.NewPCG(10, 12))
	edges := []int64{0, -1, 1, 999_999, 1_000_000, -1_000_000, -999_999, math.MinInt64, math.MaxInt64}
	for i := 0; i < 200_000+len(edges); i++ {
		var ns int64
		if i < len(edges) {
			ns = edges[i]
		} else {
			ns = random.Int64() - random.Int64()
		}
		at := time.Unix(0, ns).UTC()
		want := at.Format("2006-01-02T15:04:05.000Z")
		moment := value.Time(at)
		if got := runtime.Invoke(newMachine(), moment, "toISOString", nil).String(); got != want {
			t.Fatalf("toISOString of %d: %s, want %s", ns, got, want)
		}
		if got := runtime.Invoke(onMachine, json, "stringify", []value.Value{moment}).String(); got != `"`+want+`"` {
			t.Fatalf("JSON of %d: %s, want %q", ns, got, want)
		}
	}
}
