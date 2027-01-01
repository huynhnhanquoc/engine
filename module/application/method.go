package application

import (
	"time"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/command"
	"github.com/huynhnhanquoc/engine/module/database"
	"github.com/huynhnhanquoc/engine/module/schedule"
	"github.com/huynhnhanquoc/engine/module/website"
)

func (a *Application) Memory(v value.Value) value.Value {
	size, err := v.ByteSize()
	if err != nil {
		return value.Fail(value.TypeCode, "application.memory: %v", err)
	}
	a.Config.Memory = size
	return value.Struct(a)
}

func (a *Application) Timezone(v value.Value) value.Value {
	if !v.IsString() {
		return value.Fail(value.TypeCode, "application.timezone takes a string, got %s", v.Typeof())
	}
	zone := v.String()
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
		return value.Fail(value.RangeCode, `application.timezone: %q is no time zone: write one like "Asia/Ho_Chi_Minh"`, zone)
	}
	a.Config.Timezone = zone
	return value.Struct(a)
}

// Mỗi nhánh: đúng loại, chưa nhận lần nào, Complete của package con qua, rồi Seal con (khoá chữ của nó, luật 4.5) và
// giữ nó. Lỗi báo tại dòng của chữ cha.

func (a *Application) Website(v value.Value) value.Value {
	w, ok := value.As[website.Website](v)
	switch {
	case !ok:
		return value.Fail(value.TypeCode, "application.website takes website(…), got %s", v.Typeof())
	case a.Config.Website != nil:
		return value.Fail(value.TypeCode, "application.website is written once")
	}
	if err := website.Complete(w); err != nil {
		return value.Fail(value.TypeCode, "application.website: %v", err)
	}
	website.Seal(w)
	a.Config.Website = w
	return value.Struct(a)
}

func (a *Application) Database(v value.Value) value.Value {
	d, ok := value.As[database.Database](v)
	switch {
	case !ok:
		return value.Fail(value.TypeCode, "application.database takes database(…), got %s", v.Typeof())
	case a.Config.Database != nil:
		return value.Fail(value.TypeCode, "application.database is written once")
	}
	if err := database.Complete(d); err != nil {
		return value.Fail(value.TypeCode, "application.database: %v", err)
	}
	database.Seal(d)
	a.Config.Database = d
	return value.Struct(a)
}

func (a *Application) Schedule(v value.Value) value.Value {
	s, ok := value.As[schedule.Schedule](v)
	switch {
	case !ok:
		return value.Fail(value.TypeCode, "application.schedule takes schedule(…), got %s", v.Typeof())
	case a.Config.Schedule != nil:
		return value.Fail(value.TypeCode, "application.schedule is written once")
	}
	if err := schedule.Complete(s); err != nil {
		return value.Fail(value.TypeCode, "application.schedule: %v", err)
	}
	schedule.Seal(s)
	a.Config.Schedule = s
	return value.Struct(a)
}

func (a *Application) Command(v value.Value) value.Value {
	c, ok := value.As[command.Command](v)
	switch {
	case !ok:
		return value.Fail(value.TypeCode, "application.command takes command(…), got %s", v.Typeof())
	case a.Config.Command != nil:
		return value.Fail(value.TypeCode, "application.command is written once")
	}
	if err := command.Complete(c); err != nil {
		return value.Fail(value.TypeCode, "application.command: %v", err)
	}
	command.Seal(c)
	a.Config.Command = c
	return value.Struct(a)
}

// Run và Check là chữ cuối của application.work: chỉ ghi động từ, Engine làm theo nó.

func (a *Application) Run(arguments ...value.Value) value.Value { return a.end("run", arguments) }

func (a *Application) Check(arguments ...value.Value) value.Value { return a.end("check", arguments) }

func (a *Application) end(verb string, arguments []value.Value) value.Value {
	switch {
	case len(arguments) > 0:
		return value.Fail(value.TypeCode, "application.%s() takes no argument", verb)
	case a.Config.Verb != "":
		return value.Fail(value.TypeCode, "application.%s(): the file already ends with .%s(): end with one of run() and check(), not both", verb, a.Config.Verb)
	}
	a.Config.Verb = verb
	return value.Struct(a)
}
