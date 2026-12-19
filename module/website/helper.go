package website

import (
	"errors"
	"fmt"
	"strings"

	"github.com/huynhnhanquoc/engine/core/value"
)

// keys là các khoá website({ … }) nhận, theo thứ tự chữ cái.
const keys = "certificates, concurrency, energy, error, finally, guard, memory, routes, ssl, success, warm"

// assign đọc website({ … }): mỗi khoá gọi đúng chữ cùng tên (luật 4.4). Khoá là danh sách (guard, success, …) nhận một
// hàm hay một mảng hàm.
func (w *Website) assign(object value.Value) value.Value {
	for _, key := range object.Keys() {
		item, _ := object.Get(key)
		var out value.Value
		switch key {
		case "certificates":
			out = w.Certificates(item)
		case "concurrency":
			out = w.Concurrency(item)
		case "memory":
			out = w.Memory(item)
		case "energy":
			out = w.Energy(item)
		case "warm":
			out = w.Warm(item)
		case "ssl":
			out = w.Ssl(item)
		case "routes":
			out = w.Routes(item)
		case "guard":
			out = w.Guard(item.List()...)
		case "success":
			out = w.Success(item.List()...)
		case "error":
			out = w.Error(item.List()...)
		case "finally":
			out = w.Finally(item.List()...)
		case "listen", "port":
			return value.Fail(value.TypeCode, "website has no key %q: the addresses go to .listen(443, 80)", key)
		default:
			return value.Fail(value.TypeCode, "website has no key %q: %s", key, keys)
		}
		if out.IsInvalid() {
			return out
		}
	}
	return value.Struct(w)
}

// Complete là bước kiểm khi application.website(w) nhận w (luật 4.5).
func Complete(w *Website) error {
	if len(w.Config.Listen) == 0 {
		return errors.New("end the statement with .listen(443, 80)")
	}
	return nil
}

// Seal khoá chữ của w khi cha đã nhận nó.
func Seal(w *Website) { w.shared = true }

// checkRoutesPath kiểm routes viết bằng chuỗi: một thư mục dưới thư mục của application.work, viết bằng /.
func checkRoutesPath(v value.Value) error {
	if !v.IsString() || v.String() == "" {
		return fmt.Errorf(`the folder of the site, like "apps/shop", or a function (context) => "apps/…", got %s`, v.Typeof())
	}
	p := v.String()
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "./") || strings.HasSuffix(p, "/") || p == "." {
		return fmt.Errorf(`%q is not a folder below the folder of application.work`, p)
	}
	for _, segment := range strings.Split(p, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsRune(segment, '\\') {
			return fmt.Errorf(`%q is not a folder below the folder of application.work`, p)
		}
	}
	return nil
}

// CheckFolder là checkRoutesPath cho thư mục một hàm routes trả lúc chạy (Engine gọi).
func CheckFolder(p string) error { return checkRoutesPath(value.String(p)) }
