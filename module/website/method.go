package website

import "github.com/huynhnhanquoc/engine/core/value"

// Mỗi chữ kiểm hết rồi mới ghi, lỗi tại dòng, rồi trả chính w. Phần kiểm của Check() cũ nằm ở chữ của trường ấy.

func (w *Website) Listen(addresses ...value.Value) value.Value {
	listen := make([]string, 0, len(addresses)) // chép: addresses là khúc ngăn xếp của máy
	for i, address := range addresses {
		hostPort, err := address.HostPort()
		if err != nil {
			return value.Fail(value.RangeCode, "website.listen[%d]: %v", i, err)
		}
		listen = append(listen, hostPort)
	}
	w.Config.Listen = append(w.Config.Listen, listen...)
	return value.Struct(w)
}

func (w *Website) Port(addresses ...value.Value) value.Value { return w.Listen(addresses...) }

func (w *Website) Certificates(v value.Value) value.Value {
	if !v.IsString() || v.String() == "" {
		return value.Fail(value.TypeCode, `website.certificates takes the folder of the TLS certificates, like ".certificates", got %s`, v.Typeof())
	}
	w.Config.Certificates = v.String()
	return value.Struct(w)
}

func (w *Website) Concurrency(v value.Value) value.Value {
	var n int
	if !v.IsNumber() {
		return value.Fail(value.TypeCode, "website.concurrency takes the most requests a site runs at once, a whole number like 16, got %s", v.Typeof())
	}
	if v.Scan(&n) != nil || n < 1 || n > 1_000_000 {
		return value.Fail(value.RangeCode, "website.concurrency takes a whole number from 1 to 1000000, got %v", v.Number())
	}
	w.Config.Concurrency = n
	return value.Struct(w)
}

func (w *Website) Memory(v value.Value) value.Value {
	if !v.IsFunction() {
		if _, err := v.ByteSize(); err != nil {
			return value.Fail(value.TypeCode, "website.memory: %v, or a function (context) => size", err)
		}
	}
	w.Config.Memory = v
	return value.Struct(w)
}

func (w *Website) Energy(v value.Value) value.Value {
	var n int64
	if !v.IsFunction() && (!v.IsNumber() || v.Scan(&n) != nil || n < 1) {
		return value.Fail(value.RangeCode, "website.energy takes a whole number of instructions like 10000000, or a function, got %s", v.Typeof())
	}
	w.Config.Energy = v
	return value.Struct(w)
}

func (w *Website) Warm(v value.Value) value.Value {
	if !v.IsBoolean() && !v.IsFunction() {
		return value.Fail(value.TypeCode, "website.warm takes true, false, or a function (context) => boolean, got %s", v.Typeof())
	}
	w.Config.Warm = v
	return value.Struct(w)
}

func (w *Website) Ssl(v value.Value) value.Value {
	if !v.IsFunction() {
		return value.Fail(value.TypeCode, "website.ssl takes a function (context) => boolean, got %s", v.Typeof())
	}
	w.Config.SSL = v
	return value.Struct(w)
}

func (w *Website) Routes(v value.Value) value.Value {
	if !v.IsFunction() {
		if err := checkRoutesPath(v); err != nil {
			return value.Fail(value.TypeCode, "website.routes: %v", err)
		}
	}
	w.Config.Routes = v
	return value.Struct(w)
}

func (w *Website) Guard(functions ...value.Value) value.Value {
	return w.add(&w.Config.Guards, "guard", functions)
}
func (w *Website) Success(functions ...value.Value) value.Value {
	return w.add(&w.Config.Success, "success", functions)
}
func (w *Website) Error(functions ...value.Value) value.Value {
	return w.add(&w.Config.Errors, "error", functions)
}
func (w *Website) Finally(functions ...value.Value) value.Value {
	return w.add(&w.Config.Finally, "finally", functions)
}

// add thêm các hàm vào list; một đối số không phải hàm thì không thêm gì.
func (w *Website) add(list *[]value.Value, word string, functions []value.Value) value.Value {
	if len(functions) == 0 {
		return value.Fail(value.TypeCode, "website.%s takes one or more functions, (context) => …, got none", word)
	}
	for i, fn := range functions {
		if !fn.IsFunction() {
			return value.Fail(value.TypeCode, "website.%s[%d] takes a function, (context) => …, got %s", word, i, fn.Typeof())
		}
	}
	*list = append(*list, functions...) // append chép: functions là khúc ngăn xếp của máy
	return value.Struct(w)
}
