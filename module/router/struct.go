package router

import "github.com/huynhnhanquoc/engine/core/value"

// Router là router của một thư mục: router.work trả nó. Mọi chữ trên router là của chung thư mục ấy và mọi thư mục
// dưới; thứ riêng của một method là route của method ấy. Mỗi chữ ghi ngay rồi trả lại router. Nạp xong thì chỉ đọc.
//
//	return router({ meta: { title: "Sản phẩm" } })
//	  .guard(signedIn)                          // chung: thư mục này và mọi thư mục dưới
//	  .view(page)                               // route: một handler
//	  .post(staff, save)                        // route: các guard rồi handler, cái cuối là handler
//	  .put({ guard: [staff], handle: update })  // route: viết bằng tên
//	  .delete(remove);
type Router struct {
	shared bool

	meta   value.Value
	guards []value.Value // chạy trước, cho mọi request đi qua router này, theo thứ tự viết

	// route của mỗi method; view trả lời GET như get
	get    *Route
	post   *Route
	put    *Route
	patch  *Route
	delete *Route
	view   *Route

	// chạy sau khi gửi, cho mọi request đã đi qua router này (After)
	success []value.Value
	errors  []value.Value
	finally []value.Value
}

func New(options ...value.Value) (*Router, value.Value) {
	r := &Router{}
	switch len(options) {
	case 0:
		return r, value.Struct(r)
	case 1:
		return r, r.assign(options[0])
	}
	return r, value.Fail(value.TypeCode, "router(…) takes router() or router({ meta })")
}

func (r *Router) Share() []value.Value { r.shared = true; return value.Held(r) }
func (r *Router) Shared() bool         { return r.shared }

// Route là thứ một method của thư mục chạy: các guard của riêng nó, rồi handler.
type Route struct {
	guards  []value.Value
	handler value.Value
}

// Library là thư viện "router" của một router.work: import { router } from "router". Mỗi file một thư viện: nó ghi
// lại mọi router file tạo, để lúc nạp thấy router bị bỏ quên (check).
