package mapping_test

import (
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/huynhnhanquoc/engine/mapping"
)

// real đếm số khoá thật trong bảng bằng cách đi qua All.
func real[K comparable, V any](all func(func(K, V) bool)) int {
	n := 0
	for range all {
		n++
	}
	return n
}

func TestBasics(t *testing.T) {
	var m mapping.Value[int]
	if m.Len() != 0 || m.Has("a") || m.Get("a") != 0 {
		t.Fatal("empty table is not empty")
	}
	m.Set("a", 1)
	m.Set("b", 2)
	m.Set("a", 3) // đè: không thêm khoá
	if m.Len() != 2 {
		t.Fatalf("Len %d after two keys and one overwrite, want 2", m.Len())
	}
	if v, ok := m.Find("a"); !ok || v != 3 {
		t.Fatalf("Find a = %d, %v; want 3, true", v, ok)
	}
	if !m.Delete("a") || m.Delete("a") {
		t.Fatal("Delete must be true once, then false")
	}
	if m.Len() != 1 {
		t.Fatalf("Len %d after delete, want 1", m.Len())
	}
	m.Clear()
	if m.Len() != 0 || m.Has("b") {
		t.Fatalf("Len %d after Clear, want 0", m.Len())
	}
}

func TestEnsureCountsOnce(t *testing.T) {
	var m mapping.Synced[int]
	var builds atomic.Int64
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Ensure("k", func() (int, error) { builds.Add(1); return 7, nil })
		}()
	}
	wg.Wait()
	if builds.Load() != 1 || m.Len() != 1 {
		t.Fatalf("builds %d, Len %d; want 1, 1", builds.Load(), m.Len())
	}
	if _, err := m.Ensure("bad", func() (int, error) { return 0, errors.New("no") }); err == nil || m.Len() != 1 {
		t.Fatalf("a failed build must not count: Len %d", m.Len())
	}
}

// Set chen vào trong lúc dựng: giá trị của Set thắng, khoá chỉ đếm một lần.
func TestSetDuringBuildCountsOnce(t *testing.T) {
	var m mapping.Synced[int]
	v, _ := m.Ensure("k", func() (int, error) { m.Set("k", 9); return 7, nil })
	if v != 9 || m.Len() != 1 {
		t.Fatalf("Ensure = %d, Len %d; want 9, 1", v, m.Len())
	}
}

// Nhiều goroutine cùng Set, Delete, Ensure, Clear trên cùng các khoá; khi xong, Len bằng số khoá thật.
func TestLenExactUnderRace(t *testing.T) {
	var m mapping.Synced[int]
	keys := make([]string, 512)
	for i := range keys {
		keys[i] = "key" + strconv.Itoa(i)
	}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 20000 {
				k := keys[(g*37+i)%len(keys)]
				switch i % 7 {
				case 0, 1, 2:
					m.Set(k, i)
				case 3, 4:
					m.Delete(k)
				case 5:
					m.Ensure(k, func() (int, error) { return i, nil })
				case 6:
					if i%1000 == 6 {
						m.Clear()
					}
				}
				if m.Len() < 0 {
					t.Error("Len is negative")
					return
				}
			}
		}()
	}
	wg.Wait()
	if got := real[string, int](m.All()); m.Len() != got {
		t.Fatalf("Len %d, real keys %d", m.Len(), got)
	}
	t.Logf("Len %d = real keys", m.Len())
}

// KeyValue và Sync dùng chung items: cùng các hàm, Sync có thêm Ensure.
func TestKeyValueAndSyncShareItems(t *testing.T) {
	var a mapping.KeyValue[int, string]
	var b mapping.Sync[int, string]
	a.Set(1, "x")
	b.Set(1, "x")
	if a.Len() != 1 || b.Len() != 1 || a.Get(1) != b.Get(1) {
		t.Fatal("KeyValue and Sync behave differently")
	}
}
