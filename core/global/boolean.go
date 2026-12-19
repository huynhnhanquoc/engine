package global

import (
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Boolean của JavaScript, một struct gọi được (17/12/2026): Boolean(x) là ToBoolean của x, false khi không có đối số;
// arr.filter(Boolean) được. Không có chữ nào; chữ của một boolean ở BooleanPrototype.
type Boolean struct{}

// Library là tên toàn cục của Boolean (value.Library).
func (*Boolean) Library() string { return "Boolean" }

// Call là Boolean(x).
func (*Boolean) Call(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(runtime.ToBoolean(x))
}

// BooleanPrototype là chữ của một boolean, như Boolean.prototype của JavaScript (18/12/2026).
type BooleanPrototype struct{}

// ToString là b.toString(): "true" hay "false".
func (*BooleanPrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	return runtime.ToString(m, this)
}

// ValueOf là b.valueOf(): chính b.
func (*BooleanPrototype) ValueOf(_ *runtime.Machine, this value.Value) value.Value { return this }
