package global

import (
	"strconv"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// FunctionPrototype là chữ của một hàm, như Function.prototype của JavaScript (18/12/2026): call và apply gọi nó, bỏ qua
// đối số đầu (this): hàm của Kitwork không đọc this; chỉ một phương thức đọc ra ([].slice.call(a, 1)) chạy trên nó
// (runtime.On). Struct này không có
// Library, nên Call của nó là chữ f.call, không phải lời gọi chính struct (value.Words.Call). Các hàm toàn cục trơn
// (parseInt, isNaN…) ở functions.go.
type FunctionPrototype struct{}

// Call là f.call(this, …đối số): all[0] là f, all[1] là this. Khai ...Value nên f.call.length là 0, JavaScript
// cho 1.
func (*FunctionPrototype) Call(m *value.Execution, all ...value.Value) value.Value {
	var this value.Value
	if len(all) > 1 {
		this = all[1]
	}
	return m.Callback(runtime.On(all[0], this), all[min(2, len(all)):]...)
}

// Apply là f.apply(this, list): list là một mảng, một object giống mảng ({ length: 2, 0: "a" }), hay null và undefined
// cho không đối số; thứ khác là TypeError như JavaScript.
func (*FunctionPrototype) Apply(m *value.Execution, function, this, list value.Value) value.Value {
	function = runtime.On(function, this)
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
