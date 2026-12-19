package router

import "github.com/huynhnhanquoc/engine/core/value"

func (r *Router) Guard(guards ...value.Value) value.Value { return r.add(&r.guards, "guard", guards) }
func (r *Router) Limit(...value.Value) value.Value        { return value.Error(notServed("limit")) }
func (r *Router) Cache(...value.Value) value.Value        { return value.Error(notServed("cache")) }
func (r *Router) Get(route ...value.Value) value.Value    { return r.open(&r.get, "get", route) }
func (r *Router) Post(route ...value.Value) value.Value   { return r.open(&r.post, "post", route) }
func (r *Router) Put(route ...value.Value) value.Value    { return r.open(&r.put, "put", route) }
func (r *Router) Patch(route ...value.Value) value.Value  { return r.open(&r.patch, "patch", route) }
func (r *Router) Delete(route ...value.Value) value.Value { return r.open(&r.delete, "delete", route) }
func (r *Router) View(route ...value.Value) value.Value   { return r.open(&r.view, "view", route) }
func (r *Router) Success(hooks ...value.Value) value.Value {
	return r.add(&r.success, "success", hooks)
}
func (r *Router) Error(hooks ...value.Value) value.Value { return r.add(&r.errors, "error", hooks) }
func (r *Router) Finally(hooks ...value.Value) value.Value {
	return r.add(&r.finally, "finally", hooks)
}
func (r *Router) All(...value.Value) value.Value {
	return value.Fail(value.TypeCode, ".all(…) is not served yet: write a handler for each method, .get(handler), .post(handler)…")
}
