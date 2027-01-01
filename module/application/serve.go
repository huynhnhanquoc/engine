package application

import (
	"errors"
	"net"

	"github.com/huynhnhanquoc/engine/host"
	"github.com/huynhnhanquoc/engine/module/website"
)

// Serve mở mọi cổng của a rồi phục vụ chúng tới khi một cổng lỗi; không có cửa nào thì xong ngay. Là hàm của package,
// không phải phương thức: run() trong .work chỉ ghi động từ (Config.Verb), Engine mới gọi hàm này. Nhánh engine chưa
// phục vụ là lỗi trước khi mở cổng nào.
func Serve(a *Application, h *host.Host) error {
	if d := a.Config.Database; d != nil && len(d.Config.Listen) > 0 {
		return errors.New("application.database: this engine does not serve a database port yet")
	}
	if a.Config.Schedule != nil {
		return errors.New("application.schedule: this engine does not run schedules yet")
	}
	w := a.Config.Website
	if w == nil {
		return nil
	}
	listeners, err := a.Listeners()
	if err != nil {
		return err
	}
	defer func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()
	return website.Serve(w, h, pickListeners(listeners, w.Config.Listen))
}

func pickListeners(all []net.Listener, wanted []string) []net.Listener {
	ports := make(map[string]bool, len(wanted))
	for _, addr := range wanted {
		_, port, _ := net.SplitHostPort(addr)
		ports[port] = true
	}
	var out []net.Listener
	for _, ln := range all {
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		if ports[port] {
			out = append(out, ln)
		}
	}
	return out
}
