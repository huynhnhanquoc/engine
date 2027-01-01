package router

import (
	"fmt"
	"os"

	"github.com/huynhnhanquoc/engine/core/value"
)

func After(c *Context) {
	c.markSent()
	failed := c.res.failed()
	for i := len(c.passed) - 1; i >= 0; i-- {
		r := c.passed[i]
		Hooks(c, failed, r.success, r.errors, r.finally)
	}
}

// Failure là lỗi của code đã thành 500, nil khi câu trả lời không phải một lỗi như thế. Đọc sau khi gửi.
func Failure(c *Context) error {
	switch {
	case c.res.word != "fail":
		return nil
	case c.res.invalid.IsInvalid():
		return c.res.invalid.Error()
	}
	return c.res.fault
}

func Hooks(c *Context, failed bool, success, errors, finally []value.Value) {
	list, name := success, "success"
	if failed {
		list, name = errors, "error"
	}
	for _, fn := range list {
		hook(c, name, fn)
	}
	for _, fn := range finally {
		hook(c, "finally", fn)
	}
}

func hook(c *Context, name string, fn value.Value) {
	if r := c.machine.Call(fn, c.this()); r.IsInvalid() {
		fmt.Fprintf(os.Stderr, "router: the %s hook at %s: %v\n", name, Where(fn), r.Error())
	}
	if late := c.res.fault; late != nil {
		c.res.fault = nil
		fmt.Fprintf(os.Stderr, "router: the %s hook at %s: %v\n", name, Where(fn), late)
	}
}
