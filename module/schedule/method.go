package schedule

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Run đặt thư mục lịch: một chuỗi, một mảng chuỗi, hay một hàm. Chữ của bản thiết kế, không chạy gì.
func (s *Schedule) Run(folders value.Value) value.Value {
	switch {
	case folders.IsFunction():
	case folders.IsString():
		if folders.String() == "" {
			return value.Fail(value.TypeCode, "schedule.run: the folder cannot be empty")
		}
	case folders.IsArray():
		if folders.Length() == 0 {
			return value.Fail(value.TypeCode, "schedule.run takes at least one folder")
		}
		for i := range folders.Length() {
			if f := folders.Index(i); !f.IsString() || f.String() == "" {
				return value.Fail(value.TypeCode, "schedule.run[%d] takes a folder as a string, got %s", i, f.Typeof())
			}
		}
	default:
		return value.Fail(value.TypeCode, `schedule.run takes a folder ".schedules", a list of folders or a function, got %s`, folders.Typeof())
	}
	s.Config.Folders = folders
	return value.Struct(s)
}

func (s *Schedule) Memory(v value.Value) value.Value {
	if !v.IsFunction() {
		if _, err := v.ByteSize(); err != nil {
			return value.Fail(value.TypeCode, "schedule.memory: %v", err)
		}
	}
	s.Config.Memory = v
	return value.Struct(s)
}

func (s *Schedule) Energy(v value.Value) value.Value {
	if !v.IsFunction() && !whole(v) {
		return value.Fail(value.RangeCode, "schedule.energy takes a positive whole number or a function, got %s", v.Typeof())
	}
	s.Config.Energy = v
	return value.Struct(s)
}

func (s *Schedule) Success(functions ...value.Value) value.Value {
	return s.add(&s.Config.Success, "success", functions)
}
func (s *Schedule) Error(functions ...value.Value) value.Value {
	return s.add(&s.Config.Errors, "error", functions)
}
func (s *Schedule) Finally(functions ...value.Value) value.Value {
	return s.add(&s.Config.Finally, "finally", functions)
}

func (s *Schedule) add(list *[]value.Value, word string, functions []value.Value) value.Value {
	for i, fn := range functions {
		if !fn.IsFunction() {
			return value.Fail(value.TypeCode, "schedule.%s[%d] takes a function, got %s", word, i, fn.Typeof())
		}
	}
	*list = append(*list, functions...)
	return value.Struct(s)
}

func whole(v value.Value) bool {
	n := v.Number()
	return v.IsNumber() && n >= 1 && n == math.Trunc(n) && !math.IsInf(n, 0)
}
