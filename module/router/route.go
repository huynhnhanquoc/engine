package router

import (
	"fmt"
	"slices"

	"github.com/huynhnhanquoc/engine/core/value"
)

func build(method string, args []value.Value) (*Route, error) {
	switch {
	case len(args) == 0:
		return nil, fmt.Errorf(".%s(…) takes a handler, (context) => …: got nothing", method)
	case len(args) == 1 && args[0].IsObject():
		return fromObject(method, args[0])
	}
	for _, arg := range args {
		if !arg.IsFunction() {
			return nil, refuse(method, arg)
		}
	}
	last := len(args) - 1
	return made(args[:last], args[last])
}

func fromObject(method string, config value.Value) (*Route, error) {
	var guards []value.Value
	handler := value.Undefined()
	for _, key := range config.Keys() {
		item, _ := config.Get(key)
		switch key {
		case "guard":
			list, err := guardList(method, item)
			if err != nil {
				return nil, err
			}
			guards = list
		case "handle":
			if !item.IsFunction() {
				return nil, fmt.Errorf(".%s({ handle }) takes a handler, (context) => …, got %s", method, item.Typeof())
			}
			handler = item
		default:
			return nil, fmt.Errorf(".%s({ … }) has no key %q: { guard, handle }", method, key)
		}
	}
	if handler.IsUndefined() {
		return nil, fmt.Errorf(".%s({ … }) has no handle: { guard: [staff], handle: save }", method)
	}
	return made(guards, handler)
}

func guardList(method string, item value.Value) ([]value.Value, error) {
	switch {
	case item.IsFunction():
		return []value.Value{item}, nil
	case !item.IsArray():
		return nil, fmt.Errorf(".%s({ guard }) takes a guard, (context) => …, or a list of them, [signedIn, staff]; got %s", method, item.Typeof())
	}
	list := item.Items()
	if len(list) == 0 {
		return nil, fmt.Errorf(".%s({ guard }) takes one or more guards, got none", method)
	}
	for _, fn := range list {
		if !fn.IsFunction() {
			return nil, fmt.Errorf(".%s({ guard }) takes functions, (context) => …, got %s", method, fn.Typeof())
		}
	}
	return list, nil
}

func made(guards []value.Value, handler value.Value) (*Route, error) {
	for _, guard := range guards {
		if err := inspect(guard, guardRole); err != nil {
			return nil, err
		}
	}
	if err := inspect(handler, handlerRole); err != nil {
		return nil, err
	}
	return &Route{guards: slices.Clone(guards), handler: handler}, nil
}

func refuse(method string, arg value.Value) error {
	if _, ok := value.As[Router](arg); ok {
		return fmt.Errorf(".%s(…) takes handlers, not a router: a folder has one router, the one router.work returns; a method's own guards go before its handler, .%s(staff, save)", method, method)
	}
	if arg.IsObject() {
		return fmt.Errorf(".%s({ guard, handle }) is written alone: .%s({ guard: [staff], handle: save })", method, method)
	}
	return fmt.Errorf(".%s(…) takes a handler, (context) => …, guards then a handler, .%s(staff, save), or { guard, handle }; got %s", method, method, arg.Typeof())
}
