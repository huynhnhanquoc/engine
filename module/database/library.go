package database

import "github.com/huynhnhanquoc/engine/core/value"

type Library struct{}

func (*Library) Database(options ...value.Value) value.Value { return New(options...) }
