package database

import (
	"time"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Database là cổng PostgreSQL của host trên SQLite: bản thiết kế (RULES.md luật 4). Trường một loại là kiểu Go, kiểm và
// đổi ngay ở chữ; struct không giữ handle hay trạng thái chạy: cổng là việc của Engine.
type Database struct {
	shared bool // bật khi application.database(d) nhận nó (Seal) hay ở cuối lượt nạp (Share)
	Config Config
}

// Config là những gì Database đã nhận, Engine đọc thẳng. Không có method (xem website.Config).
type Config struct {
	Open        string   // thư mục dữ liệu, ".database"
	Listen      []string // "host:port" đã chuẩn hoá
	Concurrency int

	Memory  int64 // byte
	Timeout time.Duration

	User      string
	Password  string
	TLS       bool
	Binding   bool
	Authority string
}

var _ = value.Struct(&Database{})

// New là database(…) và database({ … }).
func New(options ...value.Value) value.Value {
	d := &Database{}
	switch {
	case len(options) == 0, len(options) == 1 && options[0].IsUndefined():
		return value.Struct(d)
	case len(options) == 1 && options[0].IsObject():
		return d.assign(options[0])
	}
	return value.Fail(value.TypeCode, `database(…) takes database() or database({ … }); set the folder with .open(".database")`)
}

// Share: FreezeShared gọi ở cuối lượt nạp. Không trả sớm: Seal có thể đã bật shared trước.
func (d *Database) Share() []value.Value { d.shared = true; return value.Held(d) }

// Shared cho bảng chữ biết d đã khoá: mọi chữ của d từ đây là lỗi tại dòng.
func (d *Database) Shared() bool { return d.shared }
