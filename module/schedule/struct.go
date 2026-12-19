package schedule

import "github.com/huynhnhanquoc/engine/core/value"

// Schedule là nhánh lịch của chương trình, bản thiết kế: các thư mục lịch, trần của một lượt, các hàm sau mỗi lượt.
type Schedule struct {
	shared bool
	Config Config
}

// Config là những gì Schedule đã nhận, Engine đọc thẳng. Không có method (xem website.Config).
type Config struct {
	Folders value.Value // ".schedules", [".a", ".b"] hay (context) => …
	Memory  value.Value
	Energy  value.Value

	Success []value.Value
	Errors  []value.Value
	Finally []value.Value
}

var _ = value.Struct(&Schedule{})

// New là schedule(…) và schedule({ … }).
func New(options ...value.Value) value.Value {
	s := &Schedule{}
	switch {
	case len(options) == 0, len(options) == 1 && options[0].IsUndefined():
		return value.Struct(s)
	case len(options) == 1 && options[0].IsObject():
		return s.assign(options[0])
	}
	return value.Fail(value.TypeCode, `schedule(…) takes schedule() or schedule({ … }); set the folders with .run(".schedules")`)
}

func (s *Schedule) Share() []value.Value { s.shared = true; return value.Held(s) }
func (s *Schedule) Shared() bool         { return s.shared }

type JobContext struct {
	job Job
}

type Job struct {
	name   string
	folder string
	error  value.Value
}
