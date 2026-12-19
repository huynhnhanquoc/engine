package router

import "github.com/huynhnhanquoc/engine/core/value"

var _ = value.Struct(&Router{})

type Library struct {
	routers []*Router
}

func (l *Library) Router(options ...value.Value) value.Value {
	r, out := New(options...)
	if !out.IsInvalid() {
		l.routers = append(l.routers, r)
	}
	return out
}
