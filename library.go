package engine

import (
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/application"
	"github.com/huynhnhanquoc/engine/module/command"
	"github.com/huynhnhanquoc/engine/module/database"
	"github.com/huynhnhanquoc/engine/module/schedule"
	"github.com/huynhnhanquoc/engine/module/website"
)

var libraries = map[string]value.Value{
	"application": value.Struct(&application.Library{}),
	"website":     value.Struct(&website.Library{}),
	"database":    value.Struct(&database.Library{}),
	"schedule":    value.Struct(&schedule.Library{}),
	"command":     value.Struct(&command.Library{}),
}
