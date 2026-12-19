package website

import "github.com/huynhnhanquoc/engine/core/value"

// Website là nhánh HTTP/HTTPS của chương trình, bản thiết kế (RULES.md luật 4): cổng, guard của host, routes, các hàm
// sau khi gửi. Không giữ trạng thái chạy (site đã dựng, múi giờ, trần của file tĩnh): chúng là của Engine.
type Website struct {
	shared bool
	Config Config
}

// Config là những gì Website đã nhận, Engine đọc thẳng (w.Config.Listen). Trường có tên, không nhúng: không trường nào đọc
// tắt được, method của Config (nếu có) không lên bảng chữ của Website. .work không thấy trường nào: bảng chữ chỉ dựng từ method.
type Config struct {
	Listen       []string // "host:port" đã chuẩn hoá
	Certificates string   // thư mục chứng chỉ TLS, "" là chưa đặt
	Concurrency  int      // 0 là mặc định của Engine

	// Trường có thể là hàm (context) => … thì là Value; Undefined là chưa đặt.
	Memory value.Value
	Energy value.Value
	Warm   value.Value
	SSL    value.Value
	Routes value.Value

	Guards  []value.Value
	Success []value.Value
	Errors  []value.Value
	Finally []value.Value
}

var _ = value.Struct(&Website{})

// New là website(…) và website({ … }).
func New(options ...value.Value) value.Value {
	w := &Website{}
	switch {
	case len(options) == 0, len(options) == 1 && options[0].IsUndefined():
		return value.Struct(w)
	case len(options) == 1 && options[0].IsObject():
		return w.assign(options[0])
	}
	return value.Fail(value.TypeCode, "website(…) takes website() or website({ … }); the addresses go to .listen(443, 80)")
}

func (w *Website) Share() []value.Value { w.shared = true; return value.Held(w) }
func (w *Website) Shared() bool         { return w.shared }
