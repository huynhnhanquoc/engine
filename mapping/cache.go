package mapping

import (
	"iter"
	"sync"
	"sync/atomic"
	"time"
)

// Cache là bảng có hạn và có trần từ K sang V: thứ cất vào có thể mất bất cứ lúc nào (hết hạn, hay bị đẩy ra khi chạm
// trần), nên chỉ cất thứ dựng lại được; thứ phải còn tới khi chính mình xoá ở KeyValue hay Sync. Trần đặt trước lần
// dùng đầu, không đổi sau đó:
//
//	mapping.Cache[string, []byte]{Keys: 1000, Bytes: 64 << 20, Size: func(b []byte) int64 { return int64(len(b)) }}
//
// Đọc không khoá: Find tra items (một sync.Map) rồi bật bit "vừa dùng" của khoá. Đầy thì đẩy ra theo CLOCK (second
// chance): kim đi vòng quanh các khoá, khoá có bit thì tắt bit và cho qua, khoá không có bit thì đẩy ra; gần như LRU mà
// đọc không phải ghi vào danh sách. Mọi lần ghi (Set, Delete, Clear, cất của Ensure) giữ một mutex; mỗi lần ghi kim xem
// thêm ít nhất hai khoá và gỡ khoá đã hết hạn, nên khoá hết hạn không ai đọc lại cũng được dọn dần, không có goroutine
// dọn nền. Code của người dùng (build, Size) không bao giờ chạy khi đang giữ mutex.
type Cache[K comparable, V any] struct {
	Keys  int           // số khoá tối đa; 0 là không giới hạn
	Bytes int64         // tổng Size tối đa; 0 là không giới hạn
	Size  func(V) int64 // số byte một giá trị; bắt buộc khi Bytes > 0

	items  items[K, *entry[K, V]] // đọc không khoá; chỉ được sửa khi giữ mu, nên count là số khoá trên vòng
	flight sync.Map               // K -> *pending[V]: các lần dựng của Ensure đang chạy, mỗi khoá một lần

	mu    sync.Mutex
	root  entry[K, V]  // mốc của vòng: root.next là khoá cũ nhất, root.prev là khoá mới nhất
	hand  *entry[K, V] // khoá kim xem tiếp; nil hay &root là đầu vòng
	bytes int64        // tổng size đang cất
}

// entry là một khoá đang cất. key, value, expire, size dựng xong không ai sửa (đổi giá trị là một entry mới); used
// được Find bật không khoá; prev, next chỉ đọc ghi khi giữ mu.
type entry[K comparable, V any] struct {
	key        K
	value      V
	expire     time.Time // rỗng là không hết hạn
	size       int64
	used       atomic.Bool
	prev, next *entry[K, V]
}

// Get trả giá trị của key, giá trị rỗng của V khi không có hay đã hết hạn.
func (c *Cache[K, V]) Get(key K) V {
	v, _ := c.Find(key)
	return v
}

// Find trả giá trị của key và key có (chưa hết hạn) hay không. Không khoá: một lần tra items, và bật bit "vừa dùng"
// khi nó đang tắt (khoá nóng thì bit đã bật, không ghi gì).
func (c *Cache[K, V]) Find(key K) (V, bool) {
	if e, ok := c.items.Find(key); ok && !e.expired(time.Now()) {
		if !e.used.Load() {
			e.used.Store(true)
		}
		return e.value, true
	}
	var zero V
	return zero, false
}

// Has là key có và chưa hết hạn.
func (c *Cache[K, V]) Has(key K) bool {
	_, ok := c.Find(key)
	return ok
}

// Set gán value cho key, hết hạn sau ttl (0 là không bao giờ), rồi đẩy ra cái trần không còn giữ được. Size chạy
// trước khi giữ mutex: Size panic thì không gì đổi.
func (c *Cache[K, V]) Set(key K, value V, ttl time.Duration) {
	size := c.size(value)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.set(key, value, size, ttl)
}

// Delete xoá key; true khi key có và chưa hết hạn.
func (c *Cache[K, V]) Delete(key K) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items.Find(key)
	if !ok {
		return false
	}
	c.remove(e)
	return !e.expired(time.Now())
}

// Clear xoá mọi khoá. Lần dựng của Ensure đang chạy không bị huỷ: dựng xong nó vẫn cất.
func (c *Cache[K, V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items.Clear()
	c.root.prev, c.root.next = &c.root, &c.root
	c.hand = nil
	c.bytes = 0
}

// Len là số khoá đang cất, kể cả khoá đã hết hạn mà kim chưa gỡ. Không khoá.
func (c *Cache[K, V]) Len() int { return c.items.Len() }

// All đi qua các cặp khoá, giá trị chưa hết hạn, không theo thứ tự nào và không bật bit "vừa dùng"; một khoá ghi hay
// xoá trong lúc đi có thể thấy hoặc không.
func (c *Cache[K, V]) All() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		now := time.Now()
		for k, e := range c.items.All() {
			if !e.expired(now) && !yield(k, e.value) {
				return
			}
		}
	}
}

// Ensure trả giá trị của key; không có (hay đã hết hạn) thì gọi build đúng một lần cho dù nhiều goroutine cùng hỏi, và
// cất với hạn ttl (0 là không bao giờ). Như Sync.Ensure: khi đã có thì không khoá; build chạy ở goroutine của người hỏi
// đầu tiên, những người kia đợi rồi nhận cùng kết quả; khoá khác nhau dựng song song. build lỗi thì không cất gì, những
// người đang đợi nhận cùng lỗi, lần hỏi sau dựng lại. build (hay Size) panic thì người gọi nhận panic ấy, những người
// đang đợi nhận ErrPanicked, lần hỏi sau dựng lại. Set chen vào trong lúc dựng thì giá trị của Set thắng; Delete hay
// Clear trong lúc dựng không huỷ lần dựng ấy. build không gọi Ensure của chính key: nó sẽ đợi chính nó mãi. Người đợi
// không có ctx: build phải tự có hạn.
func (c *Cache[K, V]) Ensure(key K, ttl time.Duration, build func() (V, error)) (V, error) {
	if v, ok := c.Find(key); ok {
		return v, nil
	}
	c.check() // bắt Bytes thiếu Size trước khi ai phải đợi
	p := &pending[V]{done: make(chan struct{}), err: ErrPanicked}
	if other, loaded := c.flight.LoadOrStore(key, p); loaded {
		running := other.(*pending[V])
		<-running.done
		return running.value, running.err
	}
	defer func() {
		c.flight.CompareAndDelete(key, p) // chỉ gỡ lần dựng của chính mình
		close(p.done)
	}()
	// Một lần dựng khác có thể vừa xong giữa Find ở trên và LoadOrStore.
	if v, ok := c.Find(key); ok {
		p.value, p.err = v, nil
		return v, nil
	}
	v, err := build()
	if err == nil {
		size := c.size(v)
		c.mu.Lock()
		if e, ok := c.items.Find(key); ok && !e.expired(time.Now()) {
			v = e.value // một Set chen vào trong lúc dựng: Set thắng
		} else {
			c.set(key, v, size, ttl)
		}
		c.mu.Unlock()
	}
	p.value, p.err = v, err // chỉ gán khi build và Size đều xong: một trong hai panic thì người đợi nhận ErrPanicked
	return v, err
}

// check bắt trần đặt sai trước khi giữ mutex: Bytes mà không có Size là lỗi của người viết.
func (c *Cache[K, V]) check() {
	if c.Bytes > 0 && c.Size == nil {
		panic("mapping: Cache.Bytes needs Cache.Size")
	}
}

// size là Size(value), 0 khi không có Size.
func (c *Cache[K, V]) size(value V) int64 {
	c.check()
	if c.Size == nil {
		return 0
	}
	return c.Size(value)
}

// set ghi key ngay sau lưng kim (khoá mới là khoá kim xem sau cùng), rồi cho kim đi. Gọi khi đang giữ mu.
func (c *Cache[K, V]) set(key K, value V, size int64, ttl time.Duration) {
	if c.root.next == nil {
		c.root.prev, c.root.next = &c.root, &c.root
	}
	if old, ok := c.items.Find(key); ok {
		c.unlink(old)
	}
	e := &entry[K, V]{key: key, value: value, size: size}
	if ttl > 0 {
		e.expire = time.Now().Add(ttl)
	}
	at := c.hand // chèn trước kim; kim ở đầu vòng thì chèn ở cuối
	if at == nil {
		at = &c.root
	}
	e.prev, e.next = at.prev, at
	at.prev.next = e
	at.prev = e
	c.bytes += size
	c.items.Set(key, e) // đè bản cũ (nếu có) trong items: count không đổi
	c.sweep(e)
}

// sweep cho kim đi: khoá hết hạn thì gỡ; còn quá trần thì khoá có bit được tắt bit và cho qua, khoá không có bit bị
// đẩy ra; không quá trần thì kim xem ít nhất hai khoá, đi tiếp chừng nào còn gặp khoá hết hạn, dừng ở khoá còn hạn
// đầu tiên (khoá ghi cùng lúc nằm cạnh nhau trên vòng, nên một loạt hết hạn được dọn trong một lần ghi). Không đụng
// keep (khoá vừa ghi): một mình nó quá trần vẫn ở lại. Gọi khi đang giữ mu.
func (c *Cache[K, V]) sweep(keep *entry[K, V]) {
	now := time.Now()
	reaped := false
	for seen := 0; c.items.Len() > 1; seen++ {
		over := (c.Keys > 0 && c.items.Len() > c.Keys) || (c.Bytes > 0 && c.bytes > c.Bytes)
		if !over && seen >= 2 && !reaped {
			return
		}
		if c.hand == nil || c.hand == &c.root {
			c.hand = c.root.next
		}
		e := c.hand
		c.hand = e.next
		if e == keep {
			continue // khoá vừa ghi: không gỡ, và không làm kim dừng sớm giữa một loạt hết hạn
		}
		reaped = false
		switch {
		case e.expired(now):
			c.remove(e)
			reaped = true
		case !over:
		case e.used.Load():
			e.used.Store(false)
		default:
			c.remove(e)
		}
	}
}

// remove gỡ một khoá khỏi vòng và khỏi items. Gọi khi đang giữ mu: mọi lần sửa items đều giữ mu, nên khoá trong items
// lúc này chính là e.
func (c *Cache[K, V]) remove(e *entry[K, V]) {
	c.unlink(e)
	c.items.Delete(e.key)
}

// unlink gỡ e khỏi vòng (kim đang ở e thì sang khoá sau) và trả lại byte của nó. Gọi khi đang giữ mu.
func (c *Cache[K, V]) unlink(e *entry[K, V]) {
	if c.hand == e {
		c.hand = e.next
	}
	e.prev.next = e.next
	e.next.prev = e.prev
	e.prev, e.next = nil, nil
	c.bytes -= e.size
}

// expired là e đã hết hạn lúc now. Đúng lúc tới hạn là đã hết.
func (e *entry[K, V]) expired(now time.Time) bool {
	return !e.expire.IsZero() && !now.Before(e.expire)
}
