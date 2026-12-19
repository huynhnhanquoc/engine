package database

import (
	"errors"
	"net"
	"strconv"

	"github.com/huynhnhanquoc/engine/core/value"
)

const maxConcurrency = 1 << 20

// keys là các khoá database({ … }) nhận, theo thứ tự chữ cái, để lời báo khoá lạ kể ra đủ.
const keys = "authority, binding, concurrency, listen, memory, password, port, timeout, tls, user"

// assign đọc database({ … }): mỗi khoá gọi đúng chữ cùng tên (luật 4.4), nên { memory: "8gb" } và .memory("8gb") qua
// cùng một chỗ kiểm. Khoá lạ là lỗi kể đủ các khoá.
func (d *Database) assign(object value.Value) value.Value {
	for _, key := range object.Keys() {
		item, _ := object.Get(key)
		var out value.Value
		switch key {
		case "listen", "port":
			out = d.Listen(item.List()...) // 5445 hay [5445, "127.0.0.1:5446"]
		case "concurrency":
			out = d.Concurrency(item)
		case "memory":
			out = d.Memory(item)
		case "timeout":
			out = d.Timeout(item)
		case "user":
			out = d.User(item)
		case "password":
			out = d.Password(item)
		case "authority":
			out = d.Authority(item)
		case "tls":
			out = d.Tls(item)
		case "binding":
			out = d.Binding(item)
		case "open":
			return value.Fail(value.TypeCode, `database has no key "open": set the folder with .open(".database")`)
		default:
			return value.Fail(value.TypeCode, "database has no key %q: %s", key, keys)
		}
		if out.IsInvalid() {
			return out
		}
	}
	return value.Struct(d)
}

// Complete là bước kiểm chéo khi cha nhận d (application.database(d), luật 4.5): những gì một chữ một mình không biết.
// Cha báo lỗi trả về tại dòng của chữ cha. Hàm của package, không phải phương thức: phương thức có dáng hợp sẽ thành
// chữ của .work (luật 4.6).
func Complete(d *Database) error {
	switch {
	case d.Config.Open == "":
		return errors.New(`set the folder with .open(".database")`)
	case len(d.Config.Listen) > 0 && d.Config.Password == "":
		return errors.New("a database with a port needs a password: write .password(…)")
	case d.Config.Binding && !d.Config.TLS:
		return errors.New("binding requires .tls(true)")
	case d.Config.Authority != "" && !d.Config.TLS:
		return errors.New("authority requires .tls(true)")
	}
	return nil
}

// Seal khoá chữ của d khi cha đã nhận nó; không đóng băng giá trị: việc ấy ở cuối lượt nạp (luật 2).
func Seal(d *Database) { d.shared = true }

func looksLikeAnAddress(s string) bool {
	if _, err := strconv.Atoi(s); err == nil {
		return true
	}
	_, port, err := net.SplitHostPort(s)
	if err != nil {
		return false
	}
	_, err = strconv.Atoi(port)
	return err == nil
}
