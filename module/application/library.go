package application

import "github.com/huynhnhanquoc/engine/core/value"

type Library struct{}

func (*Library) Application(options ...value.Value) value.Value { return New(options...) }
