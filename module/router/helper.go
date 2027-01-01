package router

import (
	"fmt"
	"strings"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ thường, không phải chữ JS: các chữ ở method.go dùng chung.

func (r *Router) assign(config value.Value) value.Value {
	if !config.IsObject() {
		return value.Fail(value.TypeCode, "router(…) takes router() or router({ meta }), got %s", config.Typeof())
	}
	for _, key := range config.Keys() {
		item, _ := config.Get(key)
		switch key {
		case "meta":
			for _, name := range []string{"title", "description"} {
				if text, written := item.Get(name); written && !text.IsString() {
					return value.Fail(value.TypeCode, "router({ meta }): meta.%s takes a string, got %s", name, text.Typeof())
				}
			}
			r.meta = item
		default:
			return value.Fail(value.TypeCode, "router has no key %q: router({ meta }), then the words, router(…).guard(fn).get(handler)", key)
		}
	}
	return value.Struct(r)
}

func (r *Router) add(list *[]value.Value, word string, functions []value.Value) value.Value {
	if len(functions) == 0 {
		return value.Fail(value.TypeCode, ".%s(…) takes one or more functions, (context) => …, got none", word)
	}
	for _, fn := range functions {
		if !fn.IsFunction() {
			return value.Fail(value.TypeCode, ".%s(…) takes a function, (context) => …, got %s", word, fn.Typeof())
		}
		if word == "guard" {
			if err := inspect(fn, guardRole); err != nil {
				return value.Error(err)
			}
		}
	}
	*list = append(*list, functions...)
	return value.Struct(r)
}

func (r *Router) open(route **Route, method string, args []value.Value) value.Value {
	switch {
	case *route != nil:
		return value.Fail(value.TypeCode, "this router already has a %s handler: one handler a method", method)
	case method == "get" && r.view != nil, method == "view" && r.get != nil:
		return value.Fail(value.TypeCode, "this router has a view and a get: both answer GET, keep one")
	}
	made, err := build(method, args)
	if err != nil {
		return value.Error(err)
	}
	*route = made
	return value.Struct(r)
}

// route là route của method ("get", "post"…) ở r; GET là view khi có view. nil khi không có.
func (r *Router) route(method string) *Route {
	switch method {
	case "get":
		if r.view != nil {
			return r.view
		}
		return r.get
	case "post":
		return r.post
	case "put":
		return r.put
	case "patch":
		return r.patch
	case "delete":
		return r.delete
	}
	return nil
}

// allow là header Allow của r: các method có route, HEAD theo GET, rồi OPTIONS; "" khi không có route.
func (r *Router) allow() string {
	var methods []string
	for _, method := range []string{"get", "post", "put", "patch", "delete"} {
		if r.route(method) != nil {
			methods = append(methods, strings.ToUpper(method))
			if method == "get" {
				methods = append(methods, "HEAD")
			}
		}
	}
	if len(methods) == 0 {
		return ""
	}
	return strings.Join(append(methods, "OPTIONS"), ", ")
}

// routes là các route của r.
func (r *Router) routes() []*Route {
	return []*Route{r.get, r.post, r.put, r.patch, r.delete, r.view}
}

// check là lỗi của các router file đã tạo, khi file chạy xong và trả root. Một file có một router, cái nó trả: một
// router khác tạo ra mà không trả là luật không áp cho đâu, mà người viết tưởng nó đã áp.
func (l *Library) check(root *Router) error {
	for _, r := range l.routers {
		if r != root {
			return fmt.Errorf("%s is not used: a file has one router, the one it returns; a method's own guards go before its handler, .post(staff, save)", r.describe())
		}
	}
	return nil
}

// describe là router r như người viết viết nó, cho lời báo: router().guard(…).get(…).
func (r *Router) describe() string {
	words := []string{"router()"}
	if len(r.guards) > 0 {
		words = append(words, "guard(…)")
	}
	for i, name := range []string{"get", "post", "put", "patch", "delete", "view"} {
		if r.routes()[i] != nil {
			words = append(words, name+"(…)")
		}
	}
	return strings.Join(words, ".")
}

// notServed là lỗi của một chữ giữ chỗ: viết nó là lỗi, không bỏ qua im lặng.
func notServed(word string) error {
	return fmt.Errorf(".%s(…) is not served yet: the engine would skip it, so it is refused", word)
}
