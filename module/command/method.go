package command

import "github.com/huynhnhanquoc/engine/core/value"

func (c *Command) Name(v value.Value) value.Value {
	if !v.IsString() || v.String() == "" {
		return value.Fail(value.TypeCode, `command.name takes the name of the program, like "kitcli", got %s`, v.Typeof())
	}
	c.Config.Name = v.String()
	return value.Struct(c)
}

// Execute thêm các bảng lệnh { tên: (context) => … }.
func (c *Command) Execute(tables ...value.Value) value.Value {
	for i, table := range tables {
		if !table.IsObject() {
			return value.Fail(value.TypeCode, "command.execute[%d] takes an object of commands, { ping: (context) => … }, got %s", i, table.Typeof())
		}
		names := table.Keys()
		if len(names) == 0 {
			return value.Fail(value.TypeCode, "command.execute needs at least one command")
		}
		for _, name := range names {
			if handler, _ := table.Get(name); !handler.IsFunction() {
				return value.Fail(value.TypeCode, "command.execute.%s takes a function, got %s", name, handler.Typeof())
			}
		}
	}
	c.Config.Handle = append(c.Config.Handle, tables...)
	return value.Struct(c)
}

func (c *Command) Success(functions ...value.Value) value.Value {
	return c.add(&c.Config.Success, "success", functions)
}
func (c *Command) Error(functions ...value.Value) value.Value {
	return c.add(&c.Config.Errors, "error", functions)
}
func (c *Command) Finally(functions ...value.Value) value.Value {
	return c.add(&c.Config.Finally, "finally", functions)
}

func (c *Command) add(list *[]value.Value, word string, functions []value.Value) value.Value {
	for i, fn := range functions {
		if !fn.IsFunction() {
			return value.Fail(value.TypeCode, "command.%s[%d] takes a function, got %s", word, i, fn.Typeof())
		}
	}
	*list = append(*list, functions...)
	return value.Struct(c)
}
