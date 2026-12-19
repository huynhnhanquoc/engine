package schedule

import (
	"errors"

	"github.com/huynhnhanquoc/engine/core/value"
)

const keys = "energy, error, finally, memory, success"

func (s *Schedule) assign(object value.Value) value.Value {
	for _, key := range object.Keys() {
		item, _ := object.Get(key)
		var out value.Value
		switch key {
		case "memory":
			out = s.Memory(item)
		case "energy":
			out = s.Energy(item)
		case "success":
			out = s.Success(item.List()...)
		case "error":
			out = s.Error(item.List()...)
		case "finally":
			out = s.Finally(item.List()...)
		case "run":
			return value.Fail(value.TypeCode, `schedule has no key "run": set the folders with .run(".schedules")`)
		default:
			return value.Fail(value.TypeCode, "schedule has no key %q: %s", key, keys)
		}
		if out.IsInvalid() {
			return out
		}
	}
	return value.Struct(s)
}

// Complete là bước kiểm khi application.schedule(s) nhận s.
func Complete(s *Schedule) error {
	if s.Config.Folders.IsUndefined() {
		return errors.New(`set the folders with .run(".schedules")`)
	}
	return nil
}

func Seal(s *Schedule) { s.shared = true }
