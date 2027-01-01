package router_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/module/router"
)

// discard là một http.ResponseWriter bỏ hết: đo router, không đo bộ ghi.
type discard struct{ header http.Header }

func (d *discard) Header() http.Header         { return d.header }
func (d *discard) Write(b []byte) (int, error) { return len(b), nil }
func (d *discard) WriteHeader(int)             {}

// WriteString như http.response thật: io.WriteString không phải chép chuỗi sang []byte.
func (d *discard) WriteString(s string) (int, error) { return len(s), nil }

func benchSite(b *testing.B) *router.Folder {
	dir := b.TempDir()
	files := map[string]string{
		"router.work":          guards + "\nreturn router().get((context) => context.text(\"home\"));\n",
		"san-pham/router.work": products,
		"mon/router.work":      "import { router } from \"router\";\nreturn router().get((context) => context.view({ shop: \"Quán\", drinks: Array.from({ length: 20 }, (x, i) => ({ id: i, name: \"Đen\" })) }));",
		"mon/content.ui":       drinks,
	}
	for name, source := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.WriteFile(file, []byte(source), 0o644)
	}
	return router.NewFolder(dir)
}

func benchRequest(b *testing.B, method, path string, header map[string]string) {
	s := benchSite(b)
	r := httptest.NewRequest(method, path, nil)
	for key, value := range header {
		r.Header.Set(key, value)
	}
	w := &discard{header: http.Header{}}
	run := func() {
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
		defer m.Release()
		c := router.NewContext(m, r)
		out := s.Handle(c, r.URL.Path)
		if out.IsInvalid() {
			b.Fatal(out.Error())
		}
		clear(w.header)
		c.Send(w, r, out)
		router.After(c)
		router.Release(c)
	}
	run() // nạp các router.work: không đo
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		run()
	}
}

// gốc: không guard, handler text
func BenchmarkRootText(b *testing.B) { benchRequest(b, "GET", "/", nil) }

// san-pham GET: guard của thư mục (signedIn), view trả json
func BenchmarkProductsView(b *testing.B) {
	benchRequest(b, "GET", "/san-pham", map[string]string{"x-user": "an"})
}

// san-pham POST: guard của thư mục, guard của route (staff), handler trả json
func BenchmarkProductsPost(b *testing.B) {
	benchRequest(b, "POST", "/san-pham", map[string]string{"x-user": "an", "x-role": "staff"})
}

// san-pham GET chưa đăng nhập: guard từ chối
func BenchmarkProductsRefused(b *testing.B) { benchRequest(b, "GET", "/san-pham", nil) }

// BenchmarkView: một trang 20 dòng, từ request tới HTML.
func BenchmarkView(b *testing.B) {
	benchRequest(b, "GET", "/mon", nil)
}
