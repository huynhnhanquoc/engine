package host

import (
	"math"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"time"
)

// Trần bộ nhớ của tiến trình (11/12/2026). Mặc định của Go (GOGC=100) dọn rác mỗi khi heap gấp đôi phần
// đang sống: một host phần sống nhỏ (1,5 MB đo được) dọn gần như mỗi request, và mỗi lần dọn dừng mọi luồng một chút,
// nên 16 luồng chỉ nhanh 1,8 lần một luồng. Trần đổi cách tính: không dọn trước khi heap chạm trần (bytes). Khi phần
// sống lớn tới nửa trần, trần không còn rộng hơn GOGC=100, và dọn theo trần dồn việc dọn cho chính các request (đo: phần
// sống 200 MB dưới trần 256 MiB, GOGC=off với GOMEMLIMIT của Go dọn 234 lần nơi GOGC=100 dọn 16, trang 200 dòng chậm
// hơn 83%): Ceiling trả về đúng GOGC=100, không trần, tới khi phần sống xuống dưới một phần tư trần.
//
// Người vận hành đặt GOGC hay GOMEMLIMIT thì Ceiling không làm gì: đó là quy ước của Go.

// DefaultCeiling là trần Engine.Run đặt (owner 11/12/2026: 64 MiB). Đo với phần sống 1,5 MB, 16 luồng, so với GOGC=100:
// trang 200 dòng nhanh hơn 56%, trang KitDB hai dòng 51%, đỉnh heap khoảng 50 MB, p99.9 ngang mặc định. Trần 256 MiB
// nhanh hơn chút nữa (65%) nhưng đỉnh heap 260 MB và p99.9 trang 200 dòng gấp ba. Muốn khác thì đặt GOMEMLIMIT.
const DefaultCeiling = 64 << 20

// ceilingTick là nhịp xem lại phần sống: Go chỉ đo nó ở cuối mỗi lần dọn.
const ceilingTick = 100 * time.Millisecond

// Ceiling đặt trần bytes cho cả tiến trình tới khi stop, trừ lúc phần sống từ nửa trần trở lên (GOGC=100 khi ấy).
// system đọc biến của hệ điều hành (nil không đọc gì). stop trả lại GOGC và trần như trước khi gọi.
func Ceiling(bytes int64, system func(string) (string, bool)) (stop func()) {
	if system != nil {
		if _, set := system("GOGC"); set {
			return func() {}
		}
		if _, set := system("GOMEMLIMIT"); set {
			return func() {}
		}
	}
	percent := debug.SetGCPercent(-1)
	limit := debug.SetMemoryLimit(bytes)
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Add(1)
	go func() {
		defer group.Done()
		sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
		ceiling := true // false: GOGC=100 không trần, vì phần sống đã tới nửa trần
		tick := time.NewTicker(ceilingTick)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				metrics.Read(sample)
				live := int64(sample[0].Value.Uint64())
				switch {
				case ceiling && 2*live >= bytes:
					debug.SetGCPercent(100)
					debug.SetMemoryLimit(math.MaxInt64)
					ceiling = false
				case !ceiling && 4*live < bytes:
					debug.SetGCPercent(-1)
					debug.SetMemoryLimit(bytes)
					ceiling = true
				}
			}
		}
	}()
	return func() {
		close(done)
		group.Wait()
		debug.SetMemoryLimit(limit)
		debug.SetGCPercent(percent)
	}
}
