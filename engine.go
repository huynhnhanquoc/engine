package engine

import (
	"fmt"
	"os"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/host"
	"github.com/huynhnhanquoc/engine/module/application"
)

type Engine struct {
	app  *application.Application // cấu hình tĩnh của máy chủ (nạp 1 lần từ application.work)
	host *host.Host               // trạng thái chạy: các Tenant đang sống trên RAM, trần và múi giờ của host
}

func (e *Engine) Run(file string) error {
	stop := host.Ceiling(host.DefaultCeiling, os.LookupEnv) // trần bộ nhớ thay nhịp GOGC (host/memory.go)
	defer stop()
	result := vm.New().Libraries(libraries).Run(file)
	if result.IsInvalid() {
		return result.Error()
	}
	app, ok := value.As[application.Application](result)
	if !ok {
		return fmt.Errorf("%s: must return the application, got %s", file, result.Typeof())
	}
	if !app.Runing() {
		return fmt.Errorf("%s: end with return app.run(...)", file)
	}
	return e.app.Run()
}
