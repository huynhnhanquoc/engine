package module_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/host"
	"github.com/huynhnhanquoc/engine/module/application"
	"github.com/huynhnhanquoc/engine/module/website"
)

type serverLibrary struct {
	mu      sync.Mutex
	lines   []string
	kept    *website.Website
	keptApp value.Value
	lastApp *application.Application
}

func (l *serverLibrary) Keep(v value.Value) value.Value {
	if w, ok := value.As[website.Website](v); ok {
		l.kept = w
	} else {
		l.keptApp = v
	}
	return value.Undefined()
}

func (l *serverLibrary) Application(options ...value.Value) value.Value {
	app := application.New(options...)
	l.lastApp, _ = value.As[application.Application](app)
	return app
}

func (l *serverLibrary) Record(arguments ...value.Value) value.Value {
	parts := make([]string, len(arguments))
	for i, a := range arguments {
		switch {
		case a.IsString():
			parts[i] = a.String()
		case a.IsNull():
			parts[i] = "null"
		case a.IsNumber():
			parts[i] = strconv.FormatFloat(a.Number(), 'f', -1, 64)
		default:
			parts[i] = a.Typeof()
		}
	}
	l.mu.Lock()
	l.lines = append(l.lines, strings.Join(parts, " "))
	l.mu.Unlock()
	return value.Undefined()
}

// waitLines là các dòng đã ghi, khi đủ n dòng: các hàm sau khi gửi chạy sau khi khách đã nhận câu trả lời.
func (l *serverLibrary) waitLines(t *testing.T, n int) []string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		l.mu.Lock()
		if len(l.lines) >= n {
			lines := append([]string(nil), l.lines...)
			l.lines = nil
			l.mu.Unlock()
			return lines
		}
		l.mu.Unlock()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	t.Fatalf("want %d lines, got %q", n, l.lines)
	return nil
}

// freePort là một cổng còn trống trên 127.0.0.1.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// load chạy source (sau các dòng import và const app = application()) và trả application đã gắn website,
// đã đóng băng như engine làm sau khi nạp, cùng thư viện của nó. PORT trong source là một cổng trống.
func load(t *testing.T, source string) (*application.Application, *serverLibrary, int) {
	t.Helper()
	return loadIn(t, t.TempDir(), source)
}

func loadIn(t *testing.T, dir, source string) (*application.Application, *serverLibrary, int) {
	t.Helper()
	port := freePort(t)
	file := filepath.Join(dir, "application.work")
	header := `import { application, record, keep } from "application";
import { website } from "website";
import { database } from "database";
import { schedule } from "schedule";
import { command } from "command";
const app = application();
`
	source = header + strings.ReplaceAll(source, "PORT", strconv.Itoa(port))
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	library := &serverLibrary{}
	result := vm.New().Libraries(testLibraries).Library("application", value.Struct(library)).Run(file)
	if result.IsInvalid() {
		t.Fatal(result.Error())
	}
	if app, ok := value.As[application.Application](result); ok {
		return app, library, port
	}
	if _, ok := value.As[website.Website](result); !ok {
		t.Fatalf("the file returned %s, not the application or website", result.Typeof())
	}
	app := library.lastApp
	if app.Config.Website == nil {
		if out := app.Website(result); out.IsInvalid() {
			t.Fatal(out.Error())
		}
	}
	value.Struct(app).FreezeShared()
	if !library.keptApp.IsUndefined() {
		library.keptApp.FreezeShared()
	}
	return app, library, port
}

// start chạy Start của source trên một goroutine, chờ cổng mở, và dừng nó khi test xong.
func start(t *testing.T, source string) (string, *serverLibrary) {
	t.Helper()
	return startIn(t, t.TempDir(), source)
}

// startIn là start với application.work ở thư mục dir: thư mục routes trả tính từ dir.
func startIn(t *testing.T, dir, source string) (string, *serverLibrary) {
	t.Helper()
	app, library, _ := loadIn(t, dir, source)
	h := host.New(dir)
	t.Cleanup(func() { _ = h.Close() }) // sau server.Close: Windows không xoá được một database còn mở
	handler, err := website.Handler(app.Config.Website, h)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL, library
}

// get là một request GET tới base+path với Host host ("" là 127.0.0.1), không đi theo chuyển hướng: mã, thân, Location.
func get(t *testing.T, base, path, host string) (int, string, string) {
	t.Helper()
	r, err := http.NewRequest("GET", base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		r.Host = host
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body), response.Header.Get("Location")
}

const guards = `const web = website()
  .guard((context) => {
    const { hostname, path, method } = context.request;
    record("guard", method, hostname, path, context.request.query("q"), context.request.header("X-Test"));
    return context.next({ tenant: { name: "shop" } });
  })
  .guard((context) => {
    const { path } = context.request;
    if (path === "/login") {
      return context.status(401).error("cần đăng nhập");
    }
    if (path === "/forbid") {
      return context.error("không được");
    }
    if (path === "/old") {
      return context.status(301).redirect("https://shop.vn/new");
    }
    if (path === "/go") {
      return context.redirect("/there");
    }
    record("tenant", context.request.tenant.name);
    return context.next();
  })
  .success((context) => record("success", context.response.status))
  .error((context) => record("error", context.response.status, context.response.error.code))
  .finally((context) => record("finally", context.response.status));
web.listen("127.0.0.1:PORT");
return web;`

func TestRunGuards(t *testing.T) {
	base, library := start(t, guards)
	for _, c := range []struct {
		path, host     string
		status         int
		body, location string
		lines          []string
	}{
		{"/?q=1", "Shop.VN:8080", 404, "no route for /", "",
			[]string{"guard GET shop.vn / 1 null", "tenant shop", "error 404 NOT_FOUND", "finally 404"}},
		{"/login", "", 401, "cần đăng nhập", "", []string{"guard GET 127.0.0.1 /login  null", "error 401 REFUSED", "finally 401"}},
		{"/forbid", "", 403, "không được", "", []string{"guard GET 127.0.0.1 /forbid  null", "error 403 REFUSED", "finally 403"}},
		{"/old", "", 301, "", "https://shop.vn/new", []string{"guard GET 127.0.0.1 /old  null", "success 301", "finally 301"}},
		{"/go", "", 302, "", "/there", []string{"guard GET 127.0.0.1 /go  null", "success 302", "finally 302"}},
	} {
		status, body, location := get(t, base, c.path, c.host)
		if status != c.status || body != c.body || location != c.location {
			t.Errorf("%s: got %d %q %q, want %d %q %q", c.path, status, body, location, c.status, c.body, c.location)
		}
		if lines := library.waitLines(t, len(c.lines)); strings.Join(lines, "\n") != strings.Join(c.lines, "\n") {
			t.Errorf("%s: recorded %q, want %q", c.path, lines, c.lines)
		}
	}
}

// Một guard ném, trả thứ không phải quyết định, hay dùng chữ không phải của lúc ấy: 500, và các hàm error thấy lỗi.
// Một hàm sau khi gửi ném thì các hàm sau nó vẫn chạy. Website và Application đã nạp thì chỉ đọc: một guard viết lên
// chúng là lỗi.
func TestRunFailures(t *testing.T) {
	base, library := start(t, `const web = website()
  .guard((context) => {
    const { path } = context.request;
    if (path === "/throws") {
      return context.request.nothing;
    }
    if (path === "/number") {
      return 5;
    }
    if (path === "/response") {
      return context.response;
    }
    if (path === "/website") {
      return web.guard((c) => c.next());
    }
    if (path === "/application") {
      return app.memory("1gb");
    }
    if (path === "/refuse302") {
      return context.status(302).error("x");
    }
    if (path === "/redirect404") {
      return context.status(404).redirect("/x");
    }
    if (path === "/status200") {
      return context.status(200).error("x");
    }
    return context.next();
  })
  .error((context) => record(context.response.status, context.response.error.message))
  .finally((context) => context.next(), (context) => record("finally ran"));
web.listen("127.0.0.1:PORT");
return web;`)
	for _, c := range []struct{ path, message string }{
		{"/throws", `request has no key "nothing"`},
		{"/number", `application.website.guard returned number: a guard returns context.next()`},
		{"/response", `context.response is read after the response is sent`},
		{"/website", `website is read only now: it was handed to its parent, or its file finished loading`},
		{"/application", `application is read only now: it was handed to its parent, or its file finished loading`},
		{"/refuse302", `context.status(302).error(…): a refusal is a 4xx`},
		{"/redirect404", `context.status(404).redirect(…): a redirect is a 3xx`},
		{"/status200", `context.status(200): a guard answers with 3xx then redirect(url), or 4xx then error(reason)`},
	} {
		status, body, _ := get(t, base, c.path, "")
		if status != 500 || body != "Internal Server Error" {
			t.Errorf("%s: got %d %q", c.path, status, body)
		}
		lines := library.waitLines(t, 2)
		if !strings.HasPrefix(lines[0], "500 ") || !strings.Contains(lines[0], c.message) || lines[1] != "finally ran" {
			t.Errorf("%s: recorded %q, want 500 %q, then finally ran", c.path, lines, c.message)
		}
	}
}

// Nhiều request cùng lúc chạy chung các hàm của website đã nạp, mỗi request một lượt chạy (chạy cả với -race).
func TestRunAtOnce(t *testing.T) {
	base, library := start(t, guards)
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			if status, _, _ := get(t, base, "/?q="+strconv.Itoa(i), ""); status != 404 {
				t.Errorf("request %d: %d", i, status)
			}
		})
	}
	wg.Wait()
	lines := library.waitLines(t, 160)
	if tenants := strings.Count(strings.Join(lines, "\n"), "tenant shop"); tenants != 40 {
		t.Errorf("%d requests read the tenant, want 40", tenants)
	}
}

// Mở cổng tất cả hoặc không: một cổng đã có người giữ thì các cổng kia đóng lại. Nhánh hay chữ engine chưa làm là lỗi
// trước khi mở cổng nào.
func TestServeErrors(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	for _, c := range []struct{ source, want string }{
		{"return website().listen(\"127.0.0.1:PORT\", \"" + taken.Addr().String() + "\");", "listen " + taken.Addr().String()},
		{`return website().ssl((c) => true).listen("127.0.0.1:PORT");`, "application.website.ssl: this engine does not serve it yet"},
		{`return website({ concurrency: 4 }).listen("127.0.0.1:PORT");`, "application.website.concurrency: this engine does not serve it yet"},
		{`return website().memory((c) => "1mb").listen("127.0.0.1:PORT");`, "application.website.memory with a function"},
		{`return app.schedule(schedule().run(".schedules")).website(website().listen("127.0.0.1:PORT"));`, "application.schedule: this engine does not run"},
		{`return app.database(database({ port: 5445, password: "x" }).open(".database"));`, "application.database: this engine does not serve"},
	} {
		app, _, port := load(t, c.source)
		if err := application.Serve(app, host.New(t.TempDir())); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.source, err, c.want)
		}
		if conn, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			conn.Close()
			t.Errorf("%s: a port is still open", c.source)
		}
	}
}

// Engine.Run từ một application.work thật trả lời trên cổng của nó, trang có content.ui.
func TestEngineServes(t *testing.T) {
	dir, port := t.TempDir(), freePort(t)
	writeFiles(t, dir, map[string]string{
		"application.work": `import { application } from "application";
import { website } from "website";
return application().website(website().routes((context) => "apps/shop/" + context.request.hostname).listen("127.0.0.1:` + strconv.Itoa(port) + `")).run();`,
		"apps/shop/a.vn/router.work": `import { router } from "router";
return router({ meta: { title: "Quán" } }).get((context) => context.view({ name: "<An>" }));`,
		"apps/shop/a.vn/content.ui": `<content>Chào {{ name }}</content>`,
	})
	go engine.Run(filepath.Join(dir, "application.work")) // chạy tới khi tiến trình test hết: engine không dừng êm (luật 3)
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			c.Close()
			break
		} else if time.Now().After(deadline) {
			t.Fatal("the website never listened")
		}
	}
	status, body, header := fetch(t, "GET", base+"/", "A.vn:80")
	if status != 200 || !strings.Contains(body, "<title>Quán</title>") || !strings.Contains(body, ">Chào &lt;An&gt;</main>") ||
		header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("got %d %q %v", status, body, header)
	}
}

// Host lạ không để lại gì trong bộ nhớ, và một thư mục chỉ có một site dù tên được viết khác đi.
func TestSiteNamesDoNotPile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"apps/shop/a.vn/router.work": routeOf(`route.get((context) => context.text("a"));`)})
	app, _, _ := loadIn(t, dir, `return website().routes((context) => "apps/shop/" + context.request.hostname).listen("127.0.0.1:PORT");`)
	h := host.New(dir)
	handler, err := website.Handler(app.Config.Website, h)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"a.vn": 200, "A.VN": 200, "a.vn.": 404, "a.vn..": 404, "b.vn": 404, "a.vn ": 404} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = name
		w := httptest.NewRecorder()
		if handler.ServeHTTP(w, r); w.Code != want {
			t.Errorf("Host %q: got %d, want %d", name, w.Code, want)
		}
	}
	tenant, _ := h.Tenants().Find("shop")
	sites := 0
	for range tenant.Sites.All() {
		sites++
	}
	if sites != 1 {
		t.Errorf("%d sites are kept, want 1", sites)
	}
}
