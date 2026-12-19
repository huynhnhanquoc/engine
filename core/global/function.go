package global

import (
	"strconv"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// FunctionPrototype là chữ của một hàm, như Function.prototype của JavaScript (18/12/2026): call và apply gọi nó, bỏ qua
// đối số đầu (this): hàm của Kitwork là hàm mũi tên, không đọc this, hàm có sẵn cũng không. Struct này không có
// Library, nên Call của nó là chữ f.call, không phải lời gọi chính struct (value.StructFor). Các hàm toàn cục trơn
// (parseInt, isNaN…) ở functions.go.
type FunctionPrototype struct{}

// Call là f.call(this, …đối số): all[0] là f, all[1] là this bỏ qua. Khai ...Value nên f.call.length là 0, JavaScript
// cho 1.
func (*FunctionPrototype) Call(m *runtime.Machine, all ...value.Value) value.Value {
	return m.Callback(all[0], all[min(2, len(all)):]...)
}

// Apply là f.apply(this, list): list là một mảng, một object giống mảng ({ length: 2, 0: "a" }), hay null và undefined
// cho không đối số; thứ khác là TypeError như JavaScript.
func (*FunctionPrototype) Apply(m *runtime.Machine, function, _, list value.Value) value.Value {
	switch {
	case list.IsNullish():
		return m.Callback(function)
	case list.IsArray():
		return m.Callback(function, list.Items()...)
	case list.IsObject():
		n, err := lengthOf(m, list)
		if err != nil {
			return value.Error(err)
		}
		items := make([]value.Value, n)
		for i := range items {
			items[i], _ = list.Get(strconv.Itoa(i))
		}
		return m.Callback(function, items...)
	}
	return value.TypeError("apply takes an array of arguments")
}

// ToString là f.toString(): lỗi, như String(f): JavaScript viết mã nguồn của nó, Kitwork không giữ.
func (*FunctionPrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	return runtime.ToString(m, this)
}
