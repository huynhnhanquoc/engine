package host

import (
	"errors"
	"io"
	"time"
)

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

// Close đóng database của mọi tenant. Gọi khi không còn request nào: Windows khoá một file còn mở.
func (h *Host) Close() error {
	var problems []error
	for _, tenant := range h.tenants.All() {
		for _, files := range tenant.Databases.All() {
			if closer, ok := files.(io.Closer); ok {
				problems = append(problems, closer.Close())
			}
		}
	}
	return errors.Join(problems...)
}
