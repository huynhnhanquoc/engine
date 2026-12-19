package router

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

type Folder struct {
	dir      string
	once     sync.Once
	router   *Router
	allow    string
	err      error
	children map[string]*Folder
}

func NewFolder(dir string) *Folder {
	return &Folder{dir: dir}
}

// Handle dẫn request đi theo cây thư mục xuống route đích và trả về value.Value (câu trả lời hoặc lỗi Invalid).
func (f *Folder) Handle(c *Context, rest string) value.Value {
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

func (f *Folder) serveRoute(c *Context) value.Value {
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
	found := false
	for _, e := range entries {
		name := e.Name()
		switch {
		case !e.IsDir():
			found = found || name == "router.work"
		case strings.HasPrefix(name, "_"), strings.HasPrefix(name, ".") && name != ".well-known":
		default:
			f.children[name] = NewFolder(filepath.Join(f.dir, name))
		}
	}
	f.router = &Router{}
	if found {
		f.router, f.err = read(filepath.Join(f.dir, "router.work"))
	}
	if f.err == nil {
		f.allow = f.router.allow()
	}
}

func read(file string) (*Router, error) {
	library := &Library{}
	result := vm.New().Library("router", value.Struct(library)).Run(file)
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
