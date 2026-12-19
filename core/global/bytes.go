package global

import (
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// BytesPrototype là chữ của bytes (18/12/2026). Bytes là loại của Kitwork, không có trong JavaScript: chữ của nó theo
// engine2, chỉ toString.
type BytesPrototype struct{}

// ToString là b.toString(): các byte đọc như chữ UTF-8, như String(b).
func (*BytesPrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	return runtime.ToString(m, this)
}
