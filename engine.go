package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/host"
	"github.com/huynhnhanquoc/engine/module/application"
)

type Engine struct {
	app  *application.Application // cấu hình tĩnh của máy chủ (nạp 1 lần từ application.work)
	host *host.Host               // trạng thái chạy: các Tenant đang sống trên RAM, trần và múi giờ của host
}

// Load nạp application.work ở file: chạy nó một lần, kiểm nó trả application. Chưa mở cổng nào.
func Load(file string) (*Engine, error) {
	result := vm.New().Libraries(libraries).Run(file)
	if result.IsInvalid() {
		return nil, result.Error()
	}
	app, ok := value.As[application.Application](result)
	if !ok {
		return nil, fmt.Errorf("%s: must return the application, got %s", file, result.Typeof())
	}
	location, err := time.LoadLocation(app.Config.Timezone)
	if err != nil {
		return nil, fmt.Errorf("application.timezone: %w", err)
	}
	h := host.New(filepath.Dir(file))
	h.Location = location
	return &Engine{app: app, host: h}, nil
}

// Application là bản thiết kế đã nạp, chỉ đọc.
func (e *Engine) Application() *application.Application { return e.app }

// Run làm theo động từ cuối application.work: check() là xong ngay, vì nạp được là đã kiểm; run() mở cổng và phục vụ.
func (e *Engine) Run() error {
	switch e.app.Config.Verb {
	case "check":
		return nil
	case "run":
		stop := host.Ceiling(host.DefaultCeiling, os.LookupEnv) // trần bộ nhớ thay nhịp GOGC (host/memory.go)
		defer stop()
		defer e.host.Close()
		return application.Serve(e.app, e.host)
	}
	return errors.New("application.work: end with return app.run(), or return app.check()")
}
