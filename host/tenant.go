package host

import (
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/huynhnhanquoc/engine/mapping"
)

// Tenant là tài nguyên trên RAM của một identity. Nó không biết bên trong Sites là gì: host không import module/, nên cây
// của site (*router.Folder) do website cất vào và lấy ra.
type Tenant struct {
	identity string
	root     string

	Bytes atomic.Int64 // tổng số byte RAM tenant này đang giữ

	Sites     mapping.Sync[string, any] // thư mục site (tương đối với Root) -> cây của site, website dựng lần đầu có request
	Databases mapping.Sync[string, any] // "" -> các file database đang mở của tenant (*database.Files), Host.Close đóng
	Schedules mapping.Sync[string, any] // tên lịch -> tác vụ lịch của tenant
	// Cache dùng chung trong tenant chờ gói có hạn và có trần (như MemoryStore của storage v1): mapping không tự đẩy khoá
	// ra, một cache trên nó chỉ lớn lên.
}

// Identity là khoá của tenant; "" là chính application.
func (t *Tenant) Identity() string { return t.identity }

// Root là thư mục gốc của tenant: thư mục chứa application.work, hay apps/<identity>.
func (t *Tenant) Root() string { return t.root }

// Tenants là bảng các tenant đang sống trên RAM, dựng lười theo identity. Bảng không có trần: chỉ identity có thư mục
// apps/<identity> mới được cất, identity lạ trả lỗi và không để lại gì. TTL, đếm người đang dùng, đóng database khi gỡ
// (RULES.md mục 3) sẽ nằm ở đây, không ở Host.
type Tenants struct {
	root  string                        // gốc để tính đường của tenant: "" là root, khác "" là root/apps/<identity>
	items mapping.Sync[string, *Tenant] // identity -> *Tenant
}

// Ensure lấy, hay dựng lười đúng một lần, Tenant của identity: "" là chính application, khác "" là apps/<identity>.
func (ts *Tenants) Ensure(identity string) (*Tenant, error) {
	return ts.items.Ensure(identity, func() (*Tenant, error) { return ts.build(identity) })
}

// Reload dựng lại Tenant của identity từ đĩa rồi thay bản cũ. Một Ensure đang dựng dở bằng file cũ không đè được bản này:
// Set trong lúc dựng thì thắng. Nạp lại dùng Reload, đừng Delete rồi Ensure: Delete không huỷ lần dựng đang chạy, bản cũ
// dựng xong vẫn được cất. Dựng lỗi (thư mục đã mất) thì bản cũ còn nguyên.
func (ts *Tenants) Reload(identity string) (*Tenant, error) {
	t, err := ts.build(identity)
	if err != nil {
		return nil, err
	}
	ts.items.Set(identity, t)
	return t, nil
}

// Find lấy Tenant nếu identity đã có, không dựng mới.
func (ts *Tenants) Find(identity string) (*Tenant, bool) { return ts.items.Find(identity) }

// Delete gỡ hẳn Tenant của identity; lần Ensure sau dựng lại từ đầu. Để nạp lại, dùng Reload.
func (ts *Tenants) Delete(identity string) bool { return ts.items.Delete(identity) }

// All đi qua các Tenant đang có: for id, t := range ts.All() { … }.
func (ts *Tenants) All() iter.Seq2[string, *Tenant] { return ts.items.All() }

// build dựng một Tenant mới, không cất. identity khác "" phải hợp lệ và có thư mục apps/<identity>.
func (ts *Tenants) build(identity string) (*Tenant, error) {
	if identity == "" {
		return &Tenant{root: ts.root}, nil
	}
	if err := CheckIdentity(identity); err != nil {
		return nil, err
	}
	root := filepath.Join(ts.root, "apps", identity)
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("tenant %q: %w", identity, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("tenant %q: %s is not a folder", identity, root)
	}
	return &Tenant{identity: identity, root: root}, nil
}
