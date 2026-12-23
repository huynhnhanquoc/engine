package value_test

import "github.com/huynhnhanquoc/engine/core/value"

// callOn gọi chữ name của this như máy gọi: tra trong bảng của loại this. run nil được với chữ thuần.
func callOn(run *value.Execution, this value.Value, name string, arguments ...value.Value) value.Value {
	pure, withRun := value.TextWords, value.TextRunWords
	switch {
	case this.IsNumber():
		pure, withRun = value.NumberWords, nil
	case this.IsTime():
		pure, withRun = value.TimeWords, nil
	case this.IsArray():
		pure, withRun = value.ArrayWords, value.ArrayRunWords
	}
	if word, ok := pure[name]; ok {
		return word(this, arguments...)
	}
	return withRun[name](this, run, arguments...)
}

// call là callOn cho một chữ thuần.
func call(this value.Value, name string, arguments ...value.Value) value.Value {
	return callOn(nil, this, name, arguments...)
}
