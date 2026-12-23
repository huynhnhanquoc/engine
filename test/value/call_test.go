package value_test

import "github.com/huynhnhanquoc/engine/core/value"

// callOn gọi chữ name của this như máy gọi: tra trong bảng của loại this.
func callOn(run *value.Execution, this value.Value, name string, arguments ...value.Value) value.Value {
	words := value.TextWords
	switch {
	case this.IsNumber():
		words = value.NumberWords
	case this.IsTime():
		words = value.TimeWords
	case this.IsArray():
		words = value.ArrayWords
	}
	return words[name](nil, run, append([]value.Value{this}, arguments...))
}

// call là callOn trên một lượt chạy của riêng nó.
func call(this value.Value, name string, arguments ...value.Value) value.Value {
	return callOn(&newRun(1<<30).Execution, this, name, arguments...)
}
