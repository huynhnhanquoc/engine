package application

import (
	"fmt"
	"net"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/database"
	"github.com/huynhnhanquoc/engine/module/website"
)

// keys là các khoá application({ … }) nhận, theo thứ tự chữ cái, để lời báo khoá lạ kể ra đủ.
const keys = "command, database, memory, schedule, timezone, website"

// assign đọc application({ … }): mỗi khoá gọi đúng chữ cùng tên (luật 4.4), nên { memory: "2gb" } và .memory("2gb")
// qua cùng một chỗ kiểm.
func (a *Application) assign(options value.Value) value.Value {
	for _, key := range options.Keys() {
		item, _ := options.Get(key)
		var out value.Value
		switch key {
		case "memory":
			out = a.Memory(item)
		case "timezone":
			out = a.Timezone(item)
		case "website":
			out = a.Website(item)
		case "database":
			out = a.Database(item)
		case "schedule":
			out = a.Schedule(item)
		case "command":
			out = a.Command(item)
		default:
			return value.Fail(value.TypeCode, "application has no key %q: %s", key, keys)
		}
		if out.IsInvalid() {
			return out
		}
	}
	return value.Struct(a)
}

// Listeners gộp và lọc trùng/bao phủ mọi địa chỉ của Application (Website, Database) rồi mở tổng []net.Listener theo
// nguyên tắc tất-cả-hoặc-không: một cổng lỗi thì đóng hết các cổng vừa mở và trả lỗi ngay. Không lộ vào .work.
func (a *Application) Listeners() ([]net.Listener, error) {
	var raw []string
	if w := a.Config.Website; w != nil {
		if err := website.Complete(w); err != nil {
			return nil, fmt.Errorf("application.website: %w", err)
		}
		raw = append(raw, w.Config.Listen...)
	}
	if d := a.Config.Database; d != nil {
		if err := database.Complete(d); err != nil {
			return nil, fmt.Errorf("application.database: %w", err)
		}
		raw = append(raw, d.Config.Listen...)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	addresses := filterAddresses(raw)
	listeners := make([]net.Listener, 0, len(addresses))
	for _, addr := range addresses {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}
			return nil, fmt.Errorf("listen %s: %w", addr, err)
		}
		listeners = append(listeners, ln)
	}
	return listeners, nil
}

// filterAddresses bỏ địa chỉ trùng và địa chỉ hẹp bị địa chỉ rộng cùng cổng (":443" phủ "127.0.0.1:443") bao phủ, kể cả
// khi Website và Database dùng chung một cổng.
func filterAddresses(list []string) []string {
	kept := make([]string, 0, len(list))
next:
	for i, a := range list {
		aHost, aPort, _ := net.SplitHostPort(a)
		for j, b := range list {
			if j < i && b == a {
				continue next
			}
			bHost, bPort, _ := net.SplitHostPort(b)
			if bPort == aPort && bHost == "" && aHost != "" {
				continue next
			}
		}
		kept = append(kept, a)
	}
	return kept
}
