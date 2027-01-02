package router

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/module/design"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

type Folder struct {
	dir      string
	base     vm.VM  // máy ảo mỗi router.work chạy trên: các thư viện chung của tenant (Library) và gốc import
	root     string // gốc site: khung của một trang tìm từ dir lên tới đây
	code     string // các file .work của site import được file tới đây: gốc site, hay thư mục của tenant (ImportFrom)
	once     sync.Once
	router   *Router
	page     *html.Page     // content.ui, nil khi thư mục không có
	design   *render.Design // hình thức của thư mục trên, rồi của chính nó khi open đã đọc design.work
	files    *html.Files    // CSS và phông các trang đã mở, chung của cả site
	allow    string
	err      error
	children map[string]*Folder
}

func NewFolder(dir string) *Folder {
	return &Folder{dir: dir, base: vm.New().Root(dir), root: dir, code: dir, design: render.Kit, files: &html.Files{}}
}

// ImportFrom nới thư mục import được lên folder, thư mục của tenant: các site của nó dùng chung file. Gọi trước request đầu.
func (f *Folder) ImportFrom(folder string) *Folder {
	f.code, f.base = folder, f.base.Root(folder)
	return f
}

// Library thêm một thư viện mọi router.work của site import được, cạnh "router". Nó dùng chung, nên không giữ gì của một
// lượt chạy. Gọi trước request đầu.
func (f *Folder) Library(name string, library value.Value) *Folder {
	f.base = f.base.Library(name, library)
	return f
}

// Handle dẫn request đi theo cây thư mục xuống route đích và trả về value.Value (câu trả lời hoặc lỗi Invalid).
func (f *Folder) Handle(c *Context, rest string) value.Value {
	if strings.HasPrefix(rest, html.Folder) {
		return f.file(c, rest) // chỉ ở gốc path còn / ở đầu; trước mọi guard: trang đăng nhập cũng cần CSS
	}
	f.once.Do(f.open)
	if f.err != nil {
		return value.Error(f.err)
	}
	c.passed = append(c.passed, f.router)
	if out := runGuards(c, f.router.guards, "router().guard"); !Onward(out) {
		return out
	}
	head, tail := segment(rest)
	if head != "" {
		child := f.children[head]
		if child == nil {
			return NotFound(c, "no route for "+c.req.http.URL.Path)
		}
		return child.Handle(c, tail)
	}
	return f.serveRoute(c)
}

// file trả lời một file của các trang (html.Files).
func (f *Folder) file(c *Context, path string) value.Value {
	switch file, found := f.files.Find(path); {
	case !found:
		return NotFound(c, "no route for "+path)
	case c.req.method != "get" && c.req.method != "head":
		c.res.notAllowed(c.req.http.Method, path, "GET, HEAD")
	default:
		c.res.file(file)
	}
	return c.self
}

func (f *Folder) serveRoute(c *Context) value.Value {
	c.res.page = f.page
	if f.page != nil {
		c.res.about = about(c.passed)
		c.res.about.Path, c.res.about.Origin = c.req.http.URL.Path, c.req.scheme()+"://"+c.req.http.Host
	}
	path := c.req.http.URL.Path
	route := f.router.route(c.req.method)
	switch {
	case f.allow == "":
		return NotFound(c, "no route for "+path)
	case c.req.method == "options":
		c.res.options(f.allow)
		return c.self
	case route == nil:
		c.res.notAllowed(c.req.http.Method, path, f.allow)
		return c.self
	}
	if view := f.router.view; view != nil && view != route {
		if out := runGuards(c, view.guards, "the guard of view"); !Onward(out) {
			return out
		}
	}
	if out := runGuards(c, route.guards, "the guard of the route"); !Onward(out) {
		return out
	}
	return runHandler(c, route.handler)
}

// about gộp meta của các router đã đi qua, từ gốc xuống: thư mục sâu hơn nói sau, từng khoá.
func about(passed []*Router) (head html.Head) {
	for _, r := range passed {
		if title, _ := r.meta.Get("title"); title.IsString() {
			head.Title = title.String()
		}
		if description, _ := r.meta.Get("description"); description.IsString() {
			head.Description = description.String()
		}
	}
	return head
}

func runGuards(c *Context, list []value.Value, name string) value.Value {
	for _, guard := range list {
		if out := RunGuard(c, guard, name); !Onward(out) {
			return out
		}
	}
	return onward
}

func segment(rest string) (head, tail string) {
	head, tail, _ = strings.Cut(rest, "/")
	for head == "" && tail != "" {
		head, tail, _ = strings.Cut(tail, "/")
	}
	return head, tail
}

func (f *Folder) open() {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		f.err = err
		return
	}
	f.children = map[string]*Folder{}
	found, drawn, designed := false, false, false
	for _, e := range entries {
		name := e.Name()
		switch {
		case !e.IsDir():
			found = found || name == "router.work"
			drawn = drawn || name == "content.ui"
			designed = designed || name == "design.work"
		case strings.HasPrefix(name, "_"), strings.HasPrefix(name, ".") && name != ".well-known":
		default:
			f.children[name] = &Folder{dir: filepath.Join(f.dir, name), base: f.base, root: f.root, code: f.code, files: f.files}
		}
	}
	if designed {
		if f.design, f.err = design.Read(f.code, filepath.Join(f.dir, "design.work"), f.design); f.err != nil {
			return
		}
	}
	for _, child := range f.children {
		child.design = f.design
	}
	f.router = &Router{}
	if found {
		f.router, f.err = read(f.base, filepath.Join(f.dir, "router.work"))
	}
	if f.err == nil && drawn {
		f.page, f.err = html.Open(f.dir, f.root, f.design, f.files)
	}
	if f.err == nil {
		f.allow = f.router.allow()
	}
}

func read(base vm.VM, file string) (*Router, error) {
	library := &Library{}
	result := base.Library("router", value.Struct(library)).Run(file)
	if result.IsInvalid() {
		return nil, result.Error()
	}
	r, ok := value.As[Router](result)
	if !ok {
		return nil, fmt.Errorf("%s: must return the router of the folder, router(…), got %s", file, result.Typeof())
	}
	if err := library.check(r); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return r, nil // vm.Run đã đóng băng result
}
