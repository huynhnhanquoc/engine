package mapping_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/mapping"
)

type item struct{ name string }

// build trả một hàm dựng không lỗi, cho gọn các test.
func build(name string) func() (*item, error) {
	return func() (*item, error) { return &item{name}, nil }
}

func TestSyncBasics(t *testing.T) {
	var m mapping.Sync[string, *item]
	if m.Get("a") != nil || m.Has("a") {
		t.Fatal("an empty map has no key a")
	}
	if _, ok := m.Find("a"); ok {
		t.Fatal("Find on an empty map is false")
	}
	first := &item{"one"}
	m.Set("a", first)
	if got, ok := m.Find("a"); !ok || got != first || m.Get("a") != first {
		t.Fatalf("Find: %v, %v", got, ok)
	}
	if !m.Delete("a") || m.Delete("a") || m.Has("a") {
		t.Fatal("Delete is true only while the key is there")
	}
	m.Set("b", first)
	m.Clear()
	if m.Has("b") {
		t.Fatal("Clear removes every key")
	}
}

// Một interface (error, any) giữ nil: v.(V) không kèm ok thì panic.
func TestNilInterfaceValue(t *testing.T) {
	var m mapping.Sync[string, error]
	m.Set("a", nil)
	if m.Get("a") != nil {
		t.Fatal("Get of a stored nil is nil")
	}
	if v, ok := m.Find("a"); !ok || v != nil {
		t.Fatalf("Find: %v, %v", v, ok)
	}
	v, err := m.Ensure("a", func() (error, error) { return errors.New("built"), nil })
	if v != nil || err != nil {
		t.Fatal("Ensure returns the stored nil without building")
	}
	for key, value := range m.All() {
		if key != "a" || value != nil {
			t.Fatalf("All: %q, %v", key, value)
		}
	}
}

// 64 goroutine cùng hỏi một khoá chưa có: build chạy đúng một lần, ai cũng nhận cùng giá trị.
func TestEnsureBuildsOnce(t *testing.T) {
	for range 20 {
		var m mapping.Sync[string, *item]
		var calls atomic.Int64
		start := make(chan struct{})
		got := make([]*item, 64)
		var wg sync.WaitGroup
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				got[i], _ = m.Ensure("k", func() (*item, error) {
					calls.Add(1)
					time.Sleep(time.Millisecond)
					return &item{"k"}, nil
				})
			}()
		}
		close(start)
		wg.Wait()
		if n := calls.Load(); n != 1 {
			t.Fatalf("build ran %d times, want 1", n)
		}
		for _, v := range got {
			if v != got[0] {
				t.Fatal("every caller gets the same value")
			}
		}
	}
}

// Hai khoá khác nhau dựng song song: build của khoá a đang chạy không chặn build của khoá b.
func TestDifferentKeysBuildTogether(t *testing.T) {
	var m mapping.Sync[string, *item]
	entered, release := make(chan struct{}), make(chan struct{})
	go m.Ensure("a", func() (*item, error) {
		close(entered)
		<-release
		return &item{"a"}, nil
	})
	<-entered
	done := make(chan struct{})
	go func() {
		m.Ensure("b", build("b"))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the build of b waited for the build of a")
	}
	close(release)
}

// Lỗi không ghi vào bảng; lần hỏi sau dựng lại.
func TestErrorNotStored(t *testing.T) {
	var m mapping.Sync[string, *item]
	sentinel := errors.New("bad")
	if _, err := m.Ensure("k", func() (*item, error) { return nil, sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("Ensure: %v", err)
	}
	if m.Has("k") {
		t.Fatal("a failed build stores nothing")
	}
	v, err := m.Ensure("k", build("k"))
	if err != nil || v.name != "k" || m.Get("k") != v {
		t.Fatalf("the next Ensure builds again: %v, %v", v, err)
	}
}

// Set chen vào trong lúc đang dựng: giá trị của Set thắng, không bị ghi đè.
func TestSetDuringBuildWins(t *testing.T) {
	var m mapping.Sync[string, *item]
	entered, release := make(chan struct{}), make(chan struct{})
	result := make(chan *item)
	go func() {
		v, _ := m.Ensure("k", func() (*item, error) {
			close(entered)
			<-release
			return &item{"built"}, nil
		})
		result <- v
	}()
	<-entered
	set := &item{"set"}
	m.Set("k", set)
	close(release)
	if got := <-result; got != set {
		t.Fatalf("Ensure returned %q, want the value of Set", got.name)
	}
	if m.Get("k") != set {
		t.Fatal("the value of Set stays in the map")
	}
}

// build panic: người gọi nhận panic, khoá không ghi, lần hỏi sau dựng lại.
func TestPanickedBuildBuildsAgain(t *testing.T) {
	var m mapping.Sync[string, *item]
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the caller of a panicking build panics")
			}
		}()
		m.Ensure("k", func() (*item, error) { panic("boom") })
	}()
	if m.Has("k") {
		t.Fatal("a panicking build stores nothing")
	}
	if v, err := m.Ensure("k", build("k")); err != nil || v.name != "k" {
		t.Fatal("the next Ensure builds again")
	}
}

// Người đang đợi một lần dựng panic thì nhận ErrPanicked, không nhận nil kèm không lỗi.
func TestWaiterOfPanickedBuild(t *testing.T) {
	var m mapping.Sync[string, *item]
	entered, release := make(chan struct{}), make(chan struct{})
	go func() {
		defer func() { recover() }()
		m.Ensure("k", func() (*item, error) {
			close(entered)
			<-release
			panic("boom")
		})
	}()
	<-entered
	waited := make(chan error)
	go func() {
		_, err := m.Ensure("k", func() (*item, error) { return nil, errors.New("the waiter built") })
		waited <- err
	}()
	time.Sleep(20 * time.Millisecond) // để người đợi tới được lần dựng đang chạy
	close(release)
	if err := <-waited; !errors.Is(err, mapping.ErrPanicked) {
		t.Fatalf("the waiter got %v, want ErrPanicked", err)
	}
}

func TestAllStopsEarly(t *testing.T) {
	var m mapping.Sync[int, int]
	for i := range 10 {
		m.Set(i, i)
	}
	n := 0
	for range m.All() {
		n++
		if n == 3 {
			break
		}
	}
	if n != 3 {
		t.Fatalf("All went on after break: %d", n)
	}
}

// Sync làm tập hợp: V là struct{}.
func TestSyncAsSet(t *testing.T) {
	var s mapping.Sync[string, struct{}]
	s.Set("go", struct{}{})
	s.Set("kitwork", struct{}{})
	s.Set("go", struct{}{})
	n := 0
	for range s.All() {
		n++
	}
	if n != 2 || !s.Has("go") {
		t.Fatalf("a set of 2 keys, got %d", n)
	}
	if !s.Delete("go") || s.Delete("go") || s.Has("go") {
		t.Fatal("Delete is true only while the key is there")
	}
}

func BenchmarkGet(b *testing.B) {
	var m mapping.Sync[string, *item]
	m.Set("03dt", &item{"shop"})
	b.ReportAllocs()
	for b.Loop() {
		if m.Get("03dt") == nil {
			b.Fatal("nil")
		}
	}
}

// Đường nóng của Ensure: một lần Load, không cấp phát.
func BenchmarkEnsureWarm(b *testing.B) {
	var m mapping.Sync[string, *item]
	shop := build("shop")
	m.Ensure("03dt", shop)
	b.ReportAllocs()
	for b.Loop() {
		if v, _ := m.Ensure("03dt", shop); v == nil {
			b.Fatal("nil")
		}
	}
}
