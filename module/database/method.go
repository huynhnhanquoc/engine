package database

import "github.com/huynhnhanquoc/engine/core/value"

// Mỗi chữ: kiểm hết rồi mới ghi (sai thì d nguyên như trước, kể cả trong safe), rồi trả chính d để viết nối.

func (d *Database) Open(v value.Value) value.Value {
	if !v.IsString() || v.String() == "" {
		return value.Fail(value.TypeCode, `database.open takes the folder of the data, like ".database", got %s`, v.Typeof())
	}
	if looksLikeAnAddress(v.String()) {
		return value.Fail(value.TypeCode, "database.open: %q looks like an address, not a folder: write the port in .listen(%s)", v.String(), v.String())
	}
	d.Config.Open = v.String()
	return value.Struct(d)
}

func (d *Database) Listen(addresses ...value.Value) value.Value {
	listen := make([]string, 0, len(addresses)) // chép: addresses là khúc ngăn xếp của máy
	for i, address := range addresses {
		hostPort, err := address.HostPort()
		if err != nil {
			return value.Fail(value.RangeCode, "database.listen[%d]: %v", i, err)
		}
		listen = append(listen, hostPort)
	}
	d.Config.Listen = append(d.Config.Listen, listen...)
	return value.Struct(d)
}

func (d *Database) Port(addresses ...value.Value) value.Value { return d.Listen(addresses...) }

func (d *Database) Concurrency(v value.Value) value.Value {
	var n int
	if !v.IsNumber() || v.Scan(&n) != nil || n < 0 || n > maxConcurrency {
		return value.Fail(value.RangeCode, "database.concurrency takes an integer from 0 to %d, got %s", maxConcurrency, v.Typeof())
	}
	d.Config.Concurrency = n
	return value.Struct(d)
}

func (d *Database) Memory(v value.Value) value.Value {
	size, err := v.ByteSize()
	if err != nil {
		return value.Fail(value.TypeCode, "database.memory: %v", err)
	}
	d.Config.Memory = size
	return value.Struct(d)
}

func (d *Database) Timeout(v value.Value) value.Value {
	span, err := v.TimeSpan()
	if err != nil {
		return value.Fail(value.TypeCode, "database.timeout: %v", err)
	}
	d.Config.Timeout = span
	return value.Struct(d)
}

func (d *Database) User(v value.Value) value.Value { return d.text("user", v, &d.Config.User) }
func (d *Database) Password(v value.Value) value.Value {
	return d.text("password", v, &d.Config.Password)
}
func (d *Database) Authority(v value.Value) value.Value {
	return d.text("authority", v, &d.Config.Authority)
}
func (d *Database) Tls(v value.Value) value.Value     { return d.flag("tls", v, &d.Config.TLS) }
func (d *Database) Binding(v value.Value) value.Value { return d.flag("binding", v, &d.Config.Binding) }

// text đặt *field là chuỗi v mang.
func (d *Database) text(word string, v value.Value, field *string) value.Value {
	if !v.IsString() {
		return value.Fail(value.TypeCode, "database.%s takes a string, got %s", word, v.Typeof())
	}
	*field = v.String()
	return value.Struct(d)
}

// flag đặt *field là true hay false v mang.
func (d *Database) flag(word string, v value.Value, field *bool) value.Value {
	if !v.IsBoolean() {
		return value.Fail(value.TypeCode, "database.%s takes a boolean, got %s", word, v.Typeof())
	}
	*field = v.Boolean()
	return value.Struct(d)
}
