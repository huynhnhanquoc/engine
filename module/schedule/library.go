package schedule

import "github.com/huynhnhanquoc/engine/core/value"

type Library struct{}

func (*Library) Schedule(options ...value.Value) value.Value { return New(options...) }
