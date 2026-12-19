package command

import "github.com/huynhnhanquoc/engine/core/value"

// Command là nhánh dòng lệnh của chương trình, bản thiết kế: tên chương trình, bảng lệnh, các hàm sau mỗi lệnh.
type Command struct {
	shared bool
	Config Config
}

// Config là những gì Command đã nhận, Engine đọc thẳng. Không có method (xem website.Config).
type Config struct {
	Name    string
	Handle  []value.Value // các bảng { tên: (context) => … }
	Success []value.Value
	Errors  []value.Value
	Finally []value.Value
}

var _ = value.Struct(&Command{})

// New là command("kitcli"), command({ … }) hay command("kitcli", { … }).
func New(options ...value.Value) value.Value {
	c := &Command{}
	var name, object value.Value
	switch {
	case len(options) == 0, len(options) == 1 && options[0].IsUndefined():
		return value.Struct(c)
	case len(options) == 1 && options[0].IsString():
		name = options[0]
	case len(options) == 1 && options[0].IsObject():
		object = options[0]
	case len(options) == 2 && options[0].IsString() && options[1].IsObject():
		name, object = options[0], options[1]
	default:
		return value.Fail(value.TypeCode, `command(…) takes command("kitcli"), command({ … }) or command("kitcli", { … }); set the commands with .execute({ … })`)
	}
	if name.IsString() {
		if out := c.Name(name); out.IsInvalid() {
			return out
		}
	}
	if object.IsObject() {
		return c.assign(object)
	}
	return value.Struct(c)
}

func (c *Command) Share() []value.Value { c.shared = true; return value.Held(c) }
func (c *Command) Shared() bool         { return c.shared }

type CommandContext struct {
	command   Invocation
	arguments []string
	options   map[string]value.Value
}

type Invocation struct {
	name  string
	error value.Value
}
