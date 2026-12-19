package application

import (
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/command"
	"github.com/huynhnhanquoc/engine/module/database"
	"github.com/huynhnhanquoc/engine/module/schedule"
	"github.com/huynhnhanquoc/engine/module/website"
)

// Application là gốc của application.work, bản thiết kế của host (RULES.md luật 1, 4): cấu hình chung và các nhánh nó
// đã nhận. Nó không chạy gì: Engine đọc nó (Read) rồi mở cổng, chạy lịch, chạy lệnh.
type Application struct {
	shared bool
	Config Config
}

// Config là những gì Application đã nhận, Engine giữ một bản sao sau Load (e.config = app.Config). Không có method
// (xem website.Config).
type Config struct {
	Memory   int64  // byte; 0 là mặc định của Engine
	Timezone string // "Asia/Ho_Chi_Minh"; mặc định "UTC"
	Verb     string // "run" hay "check": chữ cuối của file, Engine làm theo nó

	Website  *website.Website
	Database *database.Database
	Schedule *schedule.Schedule
	Command  *command.Command
}

var _ = value.Struct(&Application{})

// New là application(…) và application({ … }).
func New(options ...value.Value) value.Value {
	a := &Application{Config: Config{Timezone: "UTC"}}
	switch {
	case len(options) == 0, len(options) == 1 && options[0].IsUndefined():
		return value.Struct(a)
	case len(options) == 1 && options[0].IsObject():
		return a.assign(options[0])
	}
	return value.Fail(value.TypeCode, "application(…) takes application() or application({ … })")
}

// Share: FreezeShared gọi ở cuối lượt nạp application.work. Held đi xuống website, database, schedule, command (mỗi
// cái là một Sharer) để những gì chúng giữ cũng đóng băng.
func (a *Application) Share() []value.Value { a.shared = true; return value.Held(a) }
func (a *Application) Shared() bool         { return a.shared }

func (a *Application) Runing() bool { return a.run }
