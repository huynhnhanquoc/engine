// Package mapping là bảng tra đa luồng có kiểu, dựng trên sync.Map: trạng thái chạy mà nhiều request cùng đọc ghi,
// mỗi thao tác một khoá. Giá trị rỗng dùng được ngay; không chép một bảng sau lần dùng đầu (go vet bắt). Trừ Cache,
// không có hạn, không tự đẩy khoá ra: thứ đã cất còn đó tới khi chính mình xoá. Dữ liệu đóng băng dùng map của Go;
// trạng thái phải sửa nhiều thứ cùng lúc dùng map + sync.Mutex.
//
// Mỗi loại bảng một file; items.go là phần chung mà các loại dựng trên:
//
//	keyvalue.go  KeyValue[K, V], Value[V]   các hàm cơ bản
//	sync.go      Sync[K, V], Synced[V]      các hàm cơ bản + Ensure
//	cache.go     Cache[K, V]                có hạn từng khoá, có trần Keys/Bytes, đẩy ra theo CLOCK
package mapping

import (
	"iter"
	"sync"
	"sync/atomic"
)

// items là phần chung của mọi bảng: các cặp khoá, giá trị và số khoá. count chỉ cộng khi một khoá mới thật sự vào
// bảng, chỉ trừ khi một khoá thật sự ra, nên khi không còn lần ghi nào dở dang thì count bằng đúng số khoá.
type items[K comparable, V any] struct {
	values sync.Map // K -> V
	count  atomic.Int64
}

// Get trả giá trị của key, giá trị rỗng của V khi chưa có.
func (m *items[K, V]) Get(key K) V {
	v, _ := m.values.Load(key)
	return cast[V](v)
}

// Find trả giá trị của key và key có trong bảng hay không.
func (m *items[K, V]) Find(key K) (V, bool) {
	v, ok := m.values.Load(key)
	return cast[V](v), ok
}

// Has là key có trong bảng.
func (m *items[K, V]) Has(key K) bool {
	_, ok := m.values.Load(key)
	return ok
}

// Set gán value cho key. Swap cho biết key đã có hay chưa: chỉ khoá mới mới cộng vào count.
func (m *items[K, V]) Set(key K, value V) {
	if _, loaded := m.values.Swap(key, value); !loaded {
		m.count.Add(1)
	}
}

// Delete xoá key khỏi bảng; true khi key đã có.
func (m *items[K, V]) Delete(key K) bool {
	_, loaded := m.values.LoadAndDelete(key)
	if loaded {
		m.count.Add(-1)
	}
	return loaded
}

// Clear xoá mọi khoá đang có. Xoá từng khoá để count trừ đúng số khoá thật sự ra: một Set chen vào giữa lúc xoá thì
// khoá ấy có thể còn lại, và count vẫn đếm nó.
func (m *items[K, V]) Clear() {
	m.values.Range(func(k, _ any) bool {
		if _, loaded := m.values.LoadAndDelete(k); loaded {
			m.count.Add(-1)
		}
		return true
	})
}

// Len là số khoá trong bảng. Đúng khi không còn lần ghi nào dở dang; trong lúc đang ghi có thể lệch vài khoá (một
// khoá đã vào bảng mà chưa kịp đếm), không bao giờ âm.
func (m *items[K, V]) Len() int {
	return int(max(0, m.count.Load()))
}

// All đi qua các cặp khoá, giá trị: for key, value := range m.All() { … }. Không theo thứ tự nào; một khoá ghi hay xoá
// trong lúc đi có thể thấy hoặc không (như sync.Map.Range).
func (m *items[K, V]) All() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		m.values.Range(func(k, v any) bool { return yield(cast[K](k), cast[V](v)) })
	}
}

// cast đổi any về T, giá trị rỗng của T khi v là nil: v.(T) panic khi T là interface (any, error) mà v là nil.
func cast[T any](v any) T {
	value, _ := v.(T)
	return value
}
