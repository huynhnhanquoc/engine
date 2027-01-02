package website

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/database"
	"github.com/huynhnhanquoc/engine/host"
	"github.com/huynhnhanquoc/engine/module/router"
)

// Cửa HTTP của một website đã nạp. Là hàm của package chứ không phải phương thức của Website: phương thức là chữ của
// .work (luật 3, 4), và trạng thái chạy ở host, không ở bản thiết kế.

// Serve phục vụ w trên các listener đã mở, tới khi một cái lỗi. Không WriteTimeout: nó cắt SSE.
func Serve(w *Website, h *host.Host, listeners []net.Listener) error {
	handler, err := Handler(w, h)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errs := make(chan error, len(listeners))
	for _, listener := range listeners {
		log.Printf("website: http://%s", listener.Addr())
		go func() { errs <- server.Serve(listener) }()
	}
	return <-errs
}

// handler trả lời mọi request của website.
type handler struct {
	config  Config
	host    *host.Host
	options runtime.Options // trần và múi giờ của một request; Context đặt theo từng request
}

// Handler là w thành một http.Handler. Chữ website nhận mà engine chưa làm là lỗi ở đây, không bỏ qua lặng lẽ: người
// viết .ssl hay .concurrency phải biết nó chưa chạy.
func Handler(w *Website, h *host.Host) (http.Handler, error) {
	c := w.Config
	s := &handler{config: c, host: h, options: runtime.Options{Prototypes: global.Prototypes(), Location: h.Location}}
	for _, later := range []struct {
		word    string
		written bool
	}{
		{"certificates", c.Certificates != ""},
		{"ssl", !c.SSL.IsUndefined()},
		{"concurrency", c.Concurrency != 0},
		{"warm", !c.Warm.IsUndefined()},
		{"memory with a function", c.Memory.IsFunction()},
		{"energy with a function", c.Energy.IsFunction()},
	} {
		if later.written {
			return nil, fmt.Errorf("application.website.%s: this engine does not serve it yet", later.word)
		}
	}
	if !c.Memory.IsUndefined() {
		s.options.Memory, _ = c.Memory.ByteSize() // chữ memory đã kiểm
	}
	if !c.Energy.IsUndefined() {
		_ = c.Energy.Scan(&s.options.Energy) // chữ energy đã kiểm
	}
	return s, nil
}

// ServeHTTP là một request, trên một lượt chạy: chọn câu trả lời, gửi, rồi các hàm sau khi gửi (của site rồi của host).
func (s *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	options := s.options
	options.Context = r.Context()
	m := runtime.Take(options)
	c := router.NewContext(m, r)
	c.Send(w, r, s.answer(c, r))
	if err := router.Failure(c); err != nil { // khách chỉ thấy "Internal Server Error"
		log.Printf("website: %s %q %s: %v", r.Method, r.Host, r.URL.EscapedPath(), err)
	}
	c.Finish(s.config.Success, s.config.Errors, s.config.Finally)
	router.Release(c)
	m.Release() // không defer: sau một panic máy có thể dở dang, đừng trả nó về kho
}

// answer đi từ trên xuống: các guard của host, thư mục của site, rồi cây thư mục của nó.
func (s *handler) answer(c *router.Context, r *http.Request) value.Value {
	router.SetHostGuard(c, true) // giữ tới khi vào site: câu trả lời của host được kiểm theo luật của host
	for _, guard := range s.config.Guards {
		if out := router.RunGuard(c, guard, "application.website.guard"); !router.Onward(out) {
			return out
		}
	}
	name, failure := s.folder(c)
	if failure.IsInvalid() {
		return failure
	}
	router.SetHostGuard(c, false)
	site, err := s.site(name)
	switch {
	case errors.Is(err, fs.ErrNotExist): // tên thư mục chỉ có ở context.response.error, khách không thấy
		return router.NotFoundDetail(c, "no route for "+r.URL.Path, "the site folder "+name+" does not exist")
	case err != nil:
		return value.Error(err)
	}
	return site.Handle(c, r.URL.Path)
}

// folder là thư mục của site mà routes chọn, tính từ thư mục của application.work; "" (không có routes) là chính nó.
func (s *handler) folder(c *router.Context) (string, value.Value) {
	routes := s.config.Routes
	if routes.IsUndefined() {
		return "", value.Value{}
	}
	if !routes.IsFunction() {
		return routes.String(), value.Value{} // chữ routes đã kiểm
	}
	out := router.Call(c, routes)
	if out.IsInvalid() {
		return "", out
	}
	if !out.IsString() {
		return "", value.Fail(value.TypeCode, `application.website.routes returned %s: the folder of the site, like "apps/shop"`, out.Typeof())
	}
	if err := CheckFolder(out.String()); err != nil {
		return "", value.Fail(value.TypeCode, "application.website.routes returned %v", err)
	}
	return out.String(), value.Value{}
}

// site là cây thư mục của site ở name, dựng ở request đầu tới nó và giữ ở tenant có nó: apps/<identity>/… là của
// identity, chỗ khác là của application. Tên thư mục thường từ tên miền của request, nên mỗi đoạn được kiểm: Windows coi
// "shop.vn." là "shop.vn", và mỗi cách viết như thế sẽ là thêm một site trong bộ nhớ. Thư mục không có thì không giữ gì.
// connection() của code trong site mở .database/ ở gốc của tenant ấy, không chỗ khác (luật 5, hai tầng database); các site
// của một tenant dùng chung các file đang mở.
func (s *handler) site(name string) (*router.Folder, error) {
	identity, rest := "", name
	if name != "" {
		segments := strings.Split(name, "/")
		for _, segment := range segments {
			if err := host.CheckIdentity(segment); err != nil {
				return nil, fs.ErrNotExist
			}
		}
		if segments[0] == "apps" && len(segments) > 1 {
			identity, rest = segments[1], strings.Join(segments[2:], "/")
		}
	}
	tenant, err := s.host.Tenants().Ensure(identity)
	if err != nil {
		return nil, err
	}
	site, err := tenant.Sites.Ensure(rest, func() (any, error) {
		dir := filepath.Join(tenant.Root(), filepath.FromSlash(rest))
		if info, err := os.Stat(dir); err != nil {
			return nil, err
		} else if !info.IsDir() {
			return nil, fs.ErrNotExist
		}
		files, err := tenant.Databases.Ensure("", func() (any, error) { return database.NewFiles(), nil })
		if err != nil {
			return nil, err
		}
		label := "."
		if identity != "" {
			label = "apps/" + identity
		}
		return router.NewFolder(dir).ImportFrom(tenant.Root()).
			Library("database", database.Library(files.(*database.Files), tenant.Root(), label)).
			Library("schema", database.SchemaLibrary()), nil
	})
	if err != nil {
		return nil, err
	}
	return site.(*router.Folder), nil
}
