package mapping_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/mapping"
)

// Giá trị rỗng dùng được ngay, như mapping.
func TestCacheZeroValue(t *testing.T) {
	var c mapping.Cache[string, string]
	if c.Get("a") != "" || c.Len() != 0 || c.Delete("a") {
		t.Fatal("an empty cache should hold nothing")
	}
	c.Set("a", "1", 0)
	if v, ok := c.Find("a"); !ok || v != "1" {
		t.Fatalf("Find after Set: %q %v", v, ok)
	}
	c.Set("a", "2", 0)
	if c.Get("a") != "2" || c.Len() != 1 {
		t.Fatalf("overwrite: %q, Len %d", c.Get("a"), c.Len())
	}
	if !c.Delete("a") || c.Delete("a") {
		t.Fatal("Delete should be true once, then false")
	}
	c.Set("b", "1", 0)
	c.Clear()
	if c.Len() != 0 {
		t.Fatalf("Len after Clear: %d", c.Len())
	}
}

// V là interface: Get của khoá vắng là nil, không panic.
func TestCacheNilInterfaceValue(t *testing.T) {
	var c mapping.Cache[string, error]
	if c.Get("a") != nil {
		t.Fatal("Get of a missing key should be nil")
	}
	c.Set("a", nil, 0)
	if v, ok := c.Find("a"); !ok || v != nil {
		t.Fatal("a stored nil should be found as nil")
	}
}

func TestCacheExpiry(t *testing.T) {
	var c mapping.Cache[string, string]
	c.Set("short", "1", 30*time.Millisecond)
	c.Set("never", "2", 0)
	if _, ok := c.Find("short"); !ok {
		t.Fatal("expired too early")
	}
	time.Sleep(40 * time.Millisecond)
	if _, ok := c.Find("short"); ok {
		t.Fatal("found after its expiry")
	}
	if _, ok := c.Find("never"); !ok {
		t.Fatal("a key with no expiry expired")
	}
}

// Khoá được đọc đều không bị đẩy ra dù hàng nghìn khoá lạnh đi qua: mỗi vòng kim tắt bit, Find bật lại trước khi kim
// quay lại.
func TestCacheHotKeyStays(t *testing.T) {
	c := mapping.Cache[int, int]{Keys: 100}
	c.Set(-1, -1, 0)
	for i := range 5000 {
		if _, ok := c.Find(-1); !ok {
			t.Fatalf("the hot key was pushed out after %d cold keys", i)
		}
		c.Set(i, i, 0)
	}
	if c.Len() != 100 {
		t.Fatalf("Len %d, want 100", c.Len())
	}
}

// Đọc, ghi, xoá cùng lúc trên một trần nhỏ: -race không báo gì, trần vẫn giữ, mapping và vòng khớp nhau.
func TestCacheConcurrent(t *testing.T) {
	c := mapping.Cache[int, int]{Keys: 64}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 20000 {
				k := (i*7 + g) % 200
				switch i % 5 {
				case 0:
					c.Set(k, k, time.Millisecond)
				case 1:
					c.Delete(k)
				case 2:
					c.Ensure(k, 0, func() (int, error) { return k, nil })
				default:
					if v, ok := c.Find(k); ok && v != k {
						t.Errorf("Find(%d) = %d", k, v)
					}
				}
			}
		}()
	}
	wg.Wait()
	if n := c.Len(); n > 64 {
		t.Fatalf("Len %d over the ceiling", n)
	}
	seen := 0
	for k := range 200 {
		if _, ok := c.Find(k); ok {
			seen++
		}
	}
	if seen > c.Len() {
		t.Fatalf("found %d keys, the ring holds %d", seen, c.Len())
	}
}

// Trần khoá: đẩy ra khoá kim gặp mà không được dùng; Find cho khoá một lần thoát.
func TestCacheKeysLimitPushesOutLeastRecent(t *testing.T) {
	c := mapping.Cache[string, string]{Keys: 2}
	c.Set("a", "1", 0)
	c.Set("b", "2", 0)
	c.Find("a")
	c.Set("c", "3", 0)
	if _, ok := c.Find("b"); ok {
		t.Fatal("b was used least recently and should be pushed out")
	}
	if _, ok := c.Find("a"); !ok || c.Len() != 2 {
		t.Fatalf("a was used and should stay; Len %d", c.Len())
	}
}

func TestCacheBytesLimit(t *testing.T) {
	c := mapping.Cache[string, string]{Bytes: 10, Size: func(v string) int64 { return int64(len(v)) }}
	c.Set("a", "aaaa", 0)
	c.Set("b", "bbbb", 0)
	c.Set("c", "cccc", 0) // 12 byte: a ra
	if _, ok := c.Find("a"); ok || c.Len() != 2 {
		t.Fatalf("a should be pushed out past 10 bytes; Len %d", c.Len())
	}
	c.Set("big", "0123456789abcdef", 0) // một mình đã quá trần: vẫn ở lại, mọi khoá khác ra
	if _, ok := c.Find("big"); !ok || c.Len() != 1 {
		t.Fatalf("a value over the ceiling alone stays; Len %d", c.Len())
	}
	c.Set("big", "x", 0) // ghi đè: byte của bản cũ được trả lại
	c.Set("y", "yyyy", 0)
	if c.Len() != 2 {
		t.Fatalf("overwriting should give back the old bytes: Len %d", c.Len())
	}
}

func TestCacheBytesNeedsSize(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Set with Bytes and no Size should panic")
		}
	}()
	c := mapping.Cache[string, string]{Bytes: 10}
	c.Set("a", "1", 0)
}

// Khoá hết hạn ở đuôi lạnh bị gỡ khi ghi, dù chưa chạm trần.
func TestCacheExpiredDroppedOnWrite(t *testing.T) {
	var c mapping.Cache[string, string]
	c.Set("old", "1", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	c.Set("new", "2", 0)
	if c.Len() != 1 {
		t.Fatalf("Len: %d, want the expired key dropped", c.Len())
	}
}

// Một loạt khoá hết hạn cùng lúc được dọn trong một lần ghi, không phải hai khoá mỗi lần.
func TestCacheExpiredBatchDroppedOnWrite(t *testing.T) {
	var c mapping.Cache[int, int]
	for i := range 100 {
		c.Set(i, i, 10*time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	c.Set(-1, -1, 0)
	if c.Len() != 1 {
		t.Fatalf("Len: %d, want every expired key dropped", c.Len())
	}
}

// Xoá đúng khoá dưới kim rồi ghi lại khoá ấy: kim không được trỏ vào khoá đã gỡ (gỡ lần nữa sẽ xoá bản mới).
func TestCacheDeleteUnderHand(t *testing.T) {
	c := mapping.Cache[string, string]{Keys: 2}
	c.Set("a", "1", 0)
	c.Set("b", "2", 0)
	c.Set("c", "3", 0) // kim đi qua a (đẩy ra), dừng ở b
	c.Delete("b")      // b đang dưới kim
	c.Set("b", "new", 0)
	c.Set("d", "4", 0)
	c.Set("e", "5", 0)
	if n := c.Len(); n != 2 {
		t.Fatalf("Len %d, want 2", n)
	}
	found := 0
	for _, k := range []string{"a", "b", "c", "d", "e"} {
		if _, ok := c.Find(k); ok {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("found %d keys, the ring holds 2", found)
	}
}

func TestCacheEnsureBuildsOnce(t *testing.T) {
	var c mapping.Cache[string, *string]
	var calls atomic.Int64
	build := func() (*string, error) {
		calls.Add(1)
		time.Sleep(5 * time.Millisecond)
		s := "built"
		return &s, nil
	}
	start := make(chan struct{})
	got := make([]*string, 64)
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			v, err := c.Ensure("k", 0, build)
			if err != nil {
				t.Error(err)
			}
			got[i] = v
		}()
	}
	close(start)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("built %d times, want 1", n)
	}
	for _, v := range got {
		if v != got[0] {
			t.Fatal("callers got different values")
		}
	}
}

// Khoá khác nhau dựng song song: mutex không giữ lúc dựng.
func TestCacheDifferentKeysBuildTogether(t *testing.T) {
	var c mapping.Cache[string, string]
	inA := make(chan struct{})
	release := make(chan struct{})
	go c.Ensure("a", 0, func() (string, error) { close(inA); <-release; return "a", nil })
	<-inA
	done := make(chan struct{})
	go func() { c.Ensure("b", 0, func() (string, error) { return "b", nil }); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("building b waited for a")
	}
	close(release)
}

func TestCacheEnsureErrorNotStored(t *testing.T) {
	var c mapping.Cache[string, string]
	sentinel := errors.New("bad")
	if _, err := c.Ensure("k", 0, func() (string, error) { return "", sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("Ensure: %v", err)
	}
	if _, ok := c.Find("k"); ok {
		t.Fatal("a failed build stored a value")
	}
	if v, err := c.Ensure("k", 0, func() (string, error) { return "ok", nil }); err != nil || v != "ok" {
		t.Fatalf("the next Ensure builds again: %q %v", v, err)
	}
}

// Hạn: hết hạn thì Ensure dựng lại.
func TestCacheEnsureExpire(t *testing.T) {
	var c mapping.Cache[string, int]
	calls := 0
	build := func() (int, error) { calls++; return calls, nil }
	c.Ensure("k", 30*time.Millisecond, build)
	if v, _ := c.Ensure("k", 30*time.Millisecond, build); v != 1 {
		t.Fatalf("rebuilt before expiry: %d", v)
	}
	time.Sleep(40 * time.Millisecond)
	if v, _ := c.Ensure("k", 30*time.Millisecond, build); v != 2 {
		t.Fatalf("not rebuilt after expiry: %d", v)
	}
}

// Panic: người dựng nhận panic, người đợi nhận ErrPanicked, lần sau dựng lại.
func TestCacheEnsurePanic(t *testing.T) {
	var c mapping.Cache[string, string]
	inBuild := make(chan struct{})
	release := make(chan struct{})
	waiter := make(chan error, 1)
	leader := make(chan any, 1)
	go func() {
		defer func() { leader <- recover() }()
		c.Ensure("k", 0, func() (string, error) { close(inBuild); <-release; panic("boom") })
	}()
	<-inBuild
	go func() {
		_, err := c.Ensure("k", 0, func() (string, error) { return "waiter built", nil })
		waiter <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	if r := <-leader; r != "boom" {
		t.Fatalf("the leader should get the panic: %v", r)
	}
	if err := <-waiter; !errors.Is(err, mapping.ErrPanicked) {
		t.Fatalf("the waiter should get ErrPanicked: %v", err)
	}
	if v, err := c.Ensure("k", 0, func() (string, error) { return "ok", nil }); err != nil || v != "ok" {
		t.Fatalf("the next Ensure builds again: %q %v", v, err)
	}
}

// Set chen vào trong lúc dựng thì Set thắng, và người dựng cũng nhận giá trị của Set.
func TestCacheSetDuringBuildWins(t *testing.T) {
	var c mapping.Cache[string, string]
	inBuild := make(chan struct{})
	release := make(chan struct{})
	got := make(chan string, 1)
	go func() {
		v, _ := c.Ensure("k", 0, func() (string, error) { close(inBuild); <-release; return "built", nil })
		got <- v
	}()
	<-inBuild
	c.Set("k", "set", 0)
	close(release)
	if v := <-got; v != "set" {
		t.Fatalf("Ensure returned %q, want the value of Set", v)
	}
	if c.Get("k") != "set" || c.Len() != 1 {
		t.Fatalf("Get %q, Len %d", c.Get("k"), c.Len())
	}
}

func BenchmarkCacheFind(b *testing.B) {
	c := mapping.Cache[string, string]{Keys: 1000}
	c.Set("k", "v", time.Hour)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.Find("k")
		}
	})
}

func BenchmarkCacheEnsureWarm(b *testing.B) {
	c := mapping.Cache[string, string]{Keys: 1000}
	c.Set("k", "v", time.Hour)
	build := func() (string, error) { return "v", nil }
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.Ensure("k", time.Hour, build)
		}
	})
}

// Size panic trong lúc Ensure cất: mảnh có bị khoá mãi, người đợi có bị treo mãi không?
func TestCacheSizePanicInEnsure(t *testing.T) {
	c := mapping.Cache[string, string]{Bytes: 100, Size: func(v string) int64 {
		if v == "boom" {
			panic("size")
		}
		return 1
	}}
	func() {
		defer func() { recover() }()
		c.Ensure("k", 0, func() (string, error) { return "boom", nil })
	}()
	if _, ok := c.Find("k"); ok {
		t.Fatal("a value whose Size panicked was stored")
	}
	if v, err := c.Ensure("k", 0, func() (string, error) { return "ok", nil }); err != nil || v != "ok" {
		t.Fatalf("the next Ensure builds again: %q %v", v, err)
	}
	done := make(chan struct{})
	go func() { c.Set("x", "1", 0); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Set hangs: the shard stayed locked after Size panicked inside Ensure")
	}
}

// Khoá vừa ghi luôn ở lại, kể cả khi kim đi hết một vòng tắt bit rồi quay về tới nó.
func TestCacheNewKeyStays(t *testing.T) {
	c := mapping.Cache[string, string]{Keys: 1}
	c.Set("a", "1", 0)
	c.Find("a") // a có bit: kim tắt bit a, đi tiếp, gặp b trước khi quay lại a
	c.Set("b", "2", 0)
	if _, ok := c.Find("b"); !ok || c.Len() != 1 {
		t.Fatalf("the key just set was pushed out; Len %d", c.Len())
	}
}

// Sau Clear, vòng cũ không còn: kim không được gỡ khoá mới trùng tên với khoá đã xoá.
func TestCacheClearThenReuse(t *testing.T) {
	c := mapping.Cache[string, string]{Keys: 3}
	c.Set("a", "old", 10*time.Millisecond)
	c.Set("b", "old", 10*time.Millisecond)
	c.Clear()
	time.Sleep(20 * time.Millisecond)
	c.Set("a", "new", 0)
	c.Set("b", "new", 0)
	c.Set("c", "new", 0)
	for _, k := range []string{"a", "b", "c"} {
		if v, ok := c.Find(k); !ok || v != "new" {
			t.Fatalf("%s after Clear: %q %v", k, v, ok)
		}
	}
	if c.Len() != 3 {
		t.Fatalf("Len %d, want 3", c.Len())
	}
}
