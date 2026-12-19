package command

import (
	"errors"

	"github.com/huynhnhanquoc/engine/core/value"
)

const keys = "error, finally, name, success"

func (c *Command) assign(object value.Value) value.Value {
	for _, key := range object.Keys() {
		item, _ := object.Get(key)
		var out value.Value
		switch key {
		case "name":
			out = c.Name(item)
		case "success":
			out = c.Success(item.List()...)
		case "error":
			out = c.Error(item.List()...)
		case "finally":
			out = c.Finally(item.List()...)
		case "execute":
			return value.Fail(value.TypeCode, `command has no key "execute": set the commands with .execute({ … })`)
		default:
			return value.Fail(value.TypeCode, "command has no key %q: %s", key, keys)
		}
		if out.IsInvalid() {
			return out
		}
	}
	return value.Struct(c)
}

// Complete là bước kiểm khi application.command(c) nhận c.
func Complete(c *Command) error {
	if len(c.Config.Handle) == 0 {
		return errors.New("set the commands with .execute({ … })")
	}
	return nil
}

func Seal(c *Command) { c.shared = true }
