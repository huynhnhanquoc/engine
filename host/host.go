package host

import "time"

// Host là trạng thái chạy Engine đưa xuống các nhánh (Application.Run, Website.Run): các tenant đang sống trên RAM và
// những gì application.work khai cho cả host. Bản thiết kế (Application, Website) không giữ nó (luật 4.1). host không
// import module/ hay database/: chúng import host, không ngược lại.
type Host struct {
	// Location là múi giờ của application.work, cho mọi lượt chạy; nil là múi của máy.
	Location *time.Location

	folder  string
	tenants Tenants
}

func New(folder string) *Host     { return &Host{folder: folder, tenants: Tenants{root: folder}} }
func (h *Host) Folder() string    { return h.folder }
func (h *Host) Tenants() *Tenants { return &h.tenants }
