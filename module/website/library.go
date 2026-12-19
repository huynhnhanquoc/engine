package website

import "github.com/huynhnhanquoc/engine/core/value"

type Library struct{}

func (*Library) Website(options ...value.Value) value.Value { return New(options...) }
