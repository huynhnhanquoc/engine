package global

import (
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Boolean của JavaScript, một struct gọi được (17/12/2026): Boolean(x) là ToBoolean của x, false khi không có đối số;
// arr.filter(Boolean) được. Không có chữ nào; chữ của một boolean (toString, valueOf) là của mọi giá trị, value.ObjectWords.
type Boolean struct{}

// Library là tên toàn cục của Boolean (value.Library).
func (*Boolean) Library() string { return "Boolean" }

// Call là Boolean(x).
func (*Boolean) Call(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.Truthy())
}
