package command

import "github.com/huynhnhanquoc/engine/core/value"

type Library struct{}

func (*Library) Command(options ...value.Value) value.Value { return New(options...) }
