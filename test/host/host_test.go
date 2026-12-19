package host_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/huynhnhanquoc/engine/host"
)

// folders dựng thư mục apps/<identity> cho từng identity rồi trả gốc.
func folders(t *testing.T, identities ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, identity := range identities {
		if err := os.MkdirAll(filepath.Join(dir, "apps", identity), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestGetAndRoots(t *testing.T) {
	dir := folders(t, "03dt")
	m := host.New(dir).Tenants()

	application, err := m.Ensure("")
	if err != nil {
		t.Fatal(err)
	}
	if application.Root() != dir {
		t.Fatalf("application root: got %q, want %q", application.Root(), dir)
	}

	sub, err := m.Ensure("03dt")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "apps", "03dt")
	if sub.Root() != want {
		t.Fatalf("tenant root: got %q, want %q", sub.Root(), want)
	}

	again, err := m.Ensure("03dt")
	if err != nil {
		t.Fatal(err)
	}
	if again != sub {
		t.Fatal("expected warm Ensure to return the same *Tenant")
	}
}

func TestInvalidIdentitiesRejected(t *testing.T) {
	m := host.New(t.TempDir()).Tenants()

	for _, bad := range []string{".", "..", "../etc", "a/b", `a\b`, ".git", "shop.", "shop ", "c:db", "a\nb"} {
		if _, err := m.Ensure(bad); err == nil {
			t.Errorf("Ensure(%q) succeeded, want error", bad)
		}
	}
}

// Identity hợp lệ mà không có thư mục: lỗi, và bảng không giữ gì (bảng không phình theo identity lạ).
func TestMissingFolderNotKept(t *testing.T) {
	dir := folders(t, "other")
	if err := os.WriteFile(filepath.Join(dir, "apps", "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	m := host.New(dir).Tenants()

	if _, err := m.Ensure("ghost"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Ensure of a missing folder: got %v, want fs.ErrNotExist", err)
	}
	if _, err := m.Ensure("file"); err == nil {
		t.Fatal("Ensure of a file, not a folder, succeeded")
	}
	for id := range m.All() {
		t.Fatalf("Tenants kept %q after a failed Ensure", id)
	}
}

func TestTenantsOperations(t *testing.T) {
	m := host.New(folders(t, "03dt", "acme")).Tenants()

	if _, ok := m.Find("03dt"); ok {
		t.Fatal("Find on empty Tenants should not create a Tenant")
	}

	t1, err := m.Ensure("03dt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Ensure("acme"); err != nil {
		t.Fatal(err)
	}
	if found, ok := m.Find("03dt"); !ok || found != t1 {
		t.Fatal("Find should return existing *Tenant")
	}

	seen := map[string]bool{}
	for id, tn := range m.All() {
		seen[id] = tn.Identity() == id
	}
	if !seen["03dt"] || !seen["acme"] || len(seen) != 2 {
		t.Fatalf("All saw %v, want 03dt and acme", seen)
	}

	if !m.Delete("03dt") {
		t.Fatal("Delete of an existing tenant should be true")
	}
	if _, ok := m.Find("03dt"); ok {
		t.Fatal("Find after Delete should be false")
	}
}

func TestReloadReplaces(t *testing.T) {
	dir := folders(t, "03dt")
	m := host.New(dir).Tenants()

	old, err := m.Ensure("03dt")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := m.Reload("03dt")
	if err != nil {
		t.Fatal(err)
	}
	if fresh == old {
		t.Fatal("Reload returned the old *Tenant")
	}
	if got, _ := m.Ensure("03dt"); got != fresh {
		t.Fatal("Ensure after Reload should return the reloaded *Tenant")
	}

	// Thư mục mất: Reload lỗi, bản đang chạy còn nguyên.
	if err := os.RemoveAll(filepath.Join(dir, "apps", "03dt")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Reload("03dt"); err == nil {
		t.Fatal("Reload of a removed folder succeeded")
	}
	if got, ok := m.Find("03dt"); !ok || got != fresh {
		t.Fatal("a failed Reload should keep the running *Tenant")
	}
}

func TestConcurrentGetDelete(t *testing.T) {
	m := host.New(folders(t, "03dt")).Tenants()

	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 200 {
				tn, err := m.Ensure("03dt")
				if err != nil {
					t.Error(err)
					return
				}
				tn.Bytes.Add(1)
				switch i % 50 {
				case 0:
					m.Delete("03dt")
				case 25:
					if _, err := m.Reload("03dt"); err != nil {
						t.Error(err)
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}
