package mapping

import (
	"errors"
	"sync"
)

// ErrPanicked là lỗi những người đang đợi Ensure nhận khi hàm dựng của khoá ấy panic ở goroutine khác. Người gọi
// hàm dựng thì nhận chính cái panic.
var ErrPanicked = errors.New("mapping: the build of this key panicked")

// Sync là KeyValue có thêm Ensure: nhiều goroutine cùng hỏi một khoá thiếu thì chỉ một lần dựng, những người khác đợi.
type Sync[K comparable, V any] struct {
	items[K, V]
	flight sync.Map // K -> *pending[V]: các lần dựng đang chạy, mỗi khoá một lần (tên theo singleflight)
}

// Synced là Sync khoá chuỗi.
type Synced[V any] = Sync[string, V]

// pending là một lần dựng đang chạy; những người tới sau đợi done rồi đọc value, err.
type pending[V any] struct {
	done  chan struct{}
	value V
	err   error
}

// Ensure trả giá trị của key; chưa có thì gọi build đúng một lần cho dù nhiều goroutine cùng hỏi, những người kia
// đợi rồi nhận cùng kết quả. Khoá khác nhau dựng song song. build lỗi thì không ghi gì vào bảng, những người đang đợi
// nhận cùng lỗi ấy, và lần hỏi sau dựng lại. build panic thì người gọi nó nhận panic ấy, những người đang đợi nhận
// ErrPanicked, và lần hỏi sau dựng lại. build không gọi lại Ensure của chính key đang dựng: nó sẽ đợi chính nó mãi
// (giống sync.Once); gọi sang key khác thì được. Người đợi không có ctx, không tự thôi đợi: build phải tự có hạn (mở kết
// nối với timeout), một build treo là mọi người hỏi key ấy treo theo.
func (m *Sync[K, V]) Ensure(key K, build func() (V, error)) (V, error) {
	if v, ok := m.values.Load(key); ok {
		return cast[V](v), nil
	}
	return m.create(key, build)
}

// create là đường lạnh của Ensure: mỗi khoá một lần dựng tại một thời điểm. Một lệnh Set chen vào trong lúc dựng
// thì giá trị của Set thắng; Delete hay Clear trong lúc dựng không huỷ lần dựng ấy.
func (m *Sync[K, V]) create(key K, build func() (V, error)) (V, error) {
	b := &pending[V]{done: make(chan struct{}), err: ErrPanicked}
	if other, loaded := m.flight.LoadOrStore(key, b); loaded {
		running := other.(*pending[V])
		<-running.done
		return running.value, running.err
	}
	defer func() {
		m.flight.CompareAndDelete(key, b) // chỉ gỡ lần dựng của chính mình
		close(b.done)
	}()
	// Một lần dựng khác có thể vừa xong giữa Load của người gọi và LoadOrStore ở trên.
	if v, ok := m.values.Load(key); ok {
		b.value, b.err = cast[V](v), nil
		return b.value, nil
	}
	b.value, b.err = build()
	if b.err == nil {
		actual, loaded := m.values.LoadOrStore(key, b.value)
		if !loaded {
			m.count.Add(1) // giá trị dựng được thật sự vào bảng; Set chen vào thì Set đã đếm
		}
		b.value = cast[V](actual)
	}
	return b.value, b.err
}
