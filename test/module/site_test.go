package module_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Site (module/website/site.go, 26/11/2026, bước 2 và 3): qua hết guard thì routes chọn thư mục site, tính từ thư mục
// của application.work; site dựng ở request đầu tới nó (router.work của mỗi thư mục) rồi giữ; đường dẫn tìm thư mục,
// method tìm cửa; rồi các luật và cửa chạy, và cửa trả lời.

// writeFiles viết files (đường dẫn dấu /, tính từ dir) vào dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, source := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// fetch là một request method tới url với Host host ("" là 127.0.0.1), không đi theo chuyển hướng: mã, thân, header.
func fetch(t *testing.T, method, url, host string) (int, string, http.Header) {
	t.Helper()
	r, err := http.NewRequest(method, url, nil)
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
	return response.StatusCode, string(body), response.Header
}

// routeOf là một router.work với các dòng ấy giữa const route = router() và return route.
func routeOf(lines ...string) string {
	return "import { router } from \"router\";\nconst route = router();\n" + strings.Join(lines, "\n") + "\nreturn route;\n"
}

// recording là các hàm sau khi gửi của các website dưới: success ghi "mã ok"; error ghi mã, code, lời báo và chỗ.
const recording = `
  .success((context) => record(context.response.status, "ok"))
  .error((context) => {
    const { status, error } = context.response;
    record(status, error.code, error.message, error.at);
  });`

// byHostname là một website mà routes chọn "apps/" + hostname.
const byHostname = `const web = website()
  .routes((context) => "apps/" + context.request.hostname)` + recording + `
web.listen("127.0.0.1:PORT");
return web;`

// Đường dẫn tìm thư mục (mỗi thư mục con một đoạn, "/" cuối không tính), method tìm cửa (HEAD theo GET). Không có thư
// mục, thư mục không có router.work hay router.work không có cửa: 404. Có thư mục mà không có cửa của method: 405 kèm
// Allow. Thư mục "_…" và ".…" (trừ .well-known) không phải đường dẫn; file không phải thư mục.
func TestSiteMatch(t *testing.T) {
	dir := t.TempDir()
	door := routeOf(`route.get((context) => context.text("get"));`)
	writeFiles(t, dir, map[string]string{
		"apps/shop/router.work":             routeOf(`route.get((context) => context.text("get /"));`, `route.post((context) => context.text("post /"));`),
		"apps/shop/don-hang/router.work":    door,
		"apps/shop/trong/con/router.work":   door,
		"apps/shop/chi-luat/router.work":    routeOf(`route.guard((context) => context.next());`),
		"apps/shop/_rieng/router.work":      door,
		"apps/shop/.an/router.work":         door,
		"apps/shop/.well-known/router.work": door,
		"apps/shop/robots.txt":              "User-agent: *\n",
		"apps/shop/khoa/router.work": routeOf(`route.guard((context) => context.status(401).error("cần đăng nhập"));`,
			`route.get((context) => context.text("get"));`),
	})
	base, library := startIn(t, dir, `const web = website()
  .routes("apps/shop")`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	codes := map[int]string{200: "ok", 204: "ok", 401: "REFUSED", 404: "NOT_FOUND", 405: "METHOD_NOT_ALLOWED"}
	for _, c := range []struct {
		method, path string
		status       int
		body, allow  string
	}{
		{"GET", "/", 200, "get /", ""},
		{"HEAD", "/", 200, "", ""},
		{"POST", "/", 200, "post /", ""},
		{"DELETE", "/", 405, "no DELETE handler at /", "GET, HEAD, POST, OPTIONS"},
		{"OPTIONS", "/", 204, "", "GET, HEAD, POST, OPTIONS"},
		{"DELETE", "/khoa", 401, "cần đăng nhập", ""}, // 405 sau các luật: luật từ chối trước
		{"GET", "/don-hang", 200, "get", ""},
		{"GET", "/don-hang/", 200, "get", ""},
		{"POST", "/don-hang", 405, "no POST handler at /don-hang", "GET, HEAD, OPTIONS"},
		{"GET", "/khong-co", 404, "no route for /khong-co", ""},
		{"GET", "/don-hang/khong-co", 404, "no route for /don-hang/khong-co", ""},
		{"GET", "/trong", 404, "no route for /trong", ""},
		{"GET", "/trong/con", 200, "get", ""},
		{"GET", "/chi-luat", 404, "no route for /chi-luat", ""},
		{"GET", "/_rieng", 404, "no route for /_rieng", ""},
		{"GET", "/.an", 404, "no route for /.an", ""},
		{"GET", "/.well-known", 200, "get", ""},
		{"GET", "/robots.txt", 404, "no route for /robots.txt", ""},
	} {
		status, body, header := fetch(t, c.method, base+c.path, "")
		line := library.waitLines(t, 1)[0]
		want := strconv.Itoa(c.status) + " " + codes[c.status]
		if status != c.status || body != c.body || header.Get("Allow") != c.allow || !strings.HasPrefix(line, want) {
			t.Errorf("%s %s: got %d %q, Allow %q, recorded %q; want %d %q, Allow %q, %q", c.method, c.path, status, body,
				header.Get("Allow"), line, c.status, c.body, c.allow, want)
		}
	}
}

// routes là một hàm: nó chọn thư mục site theo request. Thư mục không có là 404 (khách không thấy tên thư mục); thứ
// khác một chuỗi, hay một tên ra ngoài thư mục của application.work, là lỗi của code (500, khách chỉ thấy "Internal
// Server Error").
func TestSiteFromARoutesFunction(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"apps/shop/router.work": routeOf(`route.get((context) => context.text("shop"));`)})
	base, library := startIn(t, dir, `const web = website()
  .routes((context) => {
    const { hostname } = context.request;
    if (hostname === "five") {
      return 5;
    }
    if (hostname === "out") {
      return "../outside";
    }
    if (hostname === "dots") {
      return "apps/../apps/shop";
    }
    return "apps/" + hostname;
  })`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	for _, c := range []struct {
		host   string
		status int
		body   string
		line   string
	}{
		{"shop", 200, "shop", "ok"},
		{"nothing", 404, "no route for /", "NOT_FOUND the site folder apps/nothing does not exist"},
		{"five", 500, "Internal Server Error", "application.website.routes returned number: the folder of the site"},
		{"out", 500, "Internal Server Error", `application.website.routes returned "../outside" is not a folder below the folder of application.work`},
		{"dots", 500, "Internal Server Error", `application.website.routes returned "apps/../apps/shop" is not a folder below`},
	} {
		status, body, _ := fetch(t, "GET", base+"/", c.host)
		line := library.waitLines(t, 1)[0]
		if status != c.status || body != c.body || !strings.HasPrefix(line, strconv.Itoa(c.status)+" ") || !strings.Contains(line, c.line) {
			t.Errorf("Host %s: got %d %q, recorded %q; want %d %q, %q", c.host, status, body, line, c.status, c.body, c.line)
		}
	}
}

// Site dựng ở request đầu tới nó rồi giữ: sửa đĩa sau đó không đổi gì, cả một site lỗi (lỗi được giữ, không dựng lại).
func TestSiteIsBuiltAtTheFirstRequest(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"apps/good/router.work": routeOf(`route.get((context) => context.text("good"));`),
		"apps/bad/router.work":  "return 5;\n",
	})
	base, library := startIn(t, dir, byHostname)
	check := func(host, path string, status int, line string) {
		t.Helper()
		got, _, _ := fetch(t, "GET", base+path, host)
		recorded := library.waitLines(t, 1)[0]
		if got != status || !strings.Contains(recorded, line) {
			t.Errorf("Host %s: got %d, recorded %q; want %d, %q", host, got, recorded, status, line)
		}
	}
	check("good", "/", 200, "200 ok")
	check("bad", "/", 500, "must return the router of the folder, router(…), got number")
	writeFiles(t, dir, map[string]string{
		"apps/bad/router.work":      routeOf(`route.get((context) => context.text("bad"));`),
		"apps/good/moi/router.work": routeOf(`route.get((context) => context.text("moi"));`),
	})
	if err := os.Remove(filepath.Join(dir, "apps", "good", "router.work")); err != nil {
		t.Fatal(err)
	}
	check("good", "/", 200, "200 ok")
	check("bad", "/", 500, "must return the router of the folder, router(…), got number")
	check("good", "/moi", 404, "NOT_FOUND") // thư mục tạo sau khi thư mục cha đã mở: thấy khi engine chạy lại
}

// Một router.work sai là lỗi (500) của mọi request đi qua thư mục của nó; lời báo có chỗ của file. Các nhánh khác của
// site vẫn chạy: thư mục chỉ mở khi có request đi qua.
func TestSiteErrors(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"apps/syntax/router.work":        routeOf("route.get(;"),
		"apps/number/router.work":        "return 5;\n",
		"apps/open/router.work":          routeOf("router().guard((context) => context.next());"),
		"apps/word/router.work":          routeOf("route.get(5);"),
		"apps/library/router.work":       "import { x } from \"nothing\";\nreturn x;\n",
		"apps/below/router.work":         routeOf(`route.get((context) => context.text("below"));`),
		"apps/below/con/sau/router.work": "return 5;\n",
	})
	base, library := startIn(t, dir, byHostname)
	for _, c := range []struct {
		host, path string
		want       []string
	}{
		{"syntax", "/", []string{"router.work:3:"}},
		{"number", "/", []string{"router.work: must return the router of the folder, router(…), got number"}},
		{"open", "/", []string{"router().guard(…) is not used"}},
		{"word", "/", []string{".get(…) takes a handler", "router.work:3:7"}},
		{"library", "/", []string{`there is no library "nothing"`}},
		{"below", "/con/sau", []string{filepath.Join("con", "sau", "router.work") + ": must return the router"}},
	} {
		status, body, _ := fetch(t, "GET", base+c.path, c.host)
		line := library.waitLines(t, 1)[0]
		if status != 500 || body != "Internal Server Error" || !strings.HasPrefix(line, "500 ") {
			t.Errorf("Host %s: got %d %q, recorded %q; want 500", c.host, status, body, line)
		}
		for _, want := range c.want {
			if !strings.Contains(line, want) {
				t.Errorf("Host %s: recorded %q, want %q in it", c.host, line, want)
			}
		}
	}
	if status, body, _ := fetch(t, "GET", base+"/", "below"); status != 200 || body != "below" {
		t.Errorf("GET / of a site with a broken folder below: got %d %q, want 200 \"below\"", status, body)
	}
	library.waitLines(t, 1)
}

// Thứ tự chạy (module/README.md "Route"): luật all(…) của các thư mục cha từ gốc xuống; các luật của chính thư mục (all
// và methods, theo thứ tự viết); luật đứng trước cửa; rồi cửa. all là thư mục ấy và mọi thư mục con, methods chỉ thư mục
// ấy, mỗi luật chỉ cho các method nó nêu. Mỗi guard đọc khoá guard trước nó đặt: chạy sai thứ tự là đọc một khoá chưa có
// (lỗi); một guard không được chạy ở đó thì từ chối. Khoá guard của host đặt (tenant) tới được code của site.
func TestSiteRun(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"apps/shop/router.work": routeOf(
			`route.guard((context) => context.next({ t1: "all /" }));`,
			`route.get(`,
			`  (context) => context.next({ m: context.request.t1 + " > methods /" }),`,
			`  (context) => context.text(context.request.tenant + ": " + context.request.m + " > door /"),`,
			`);`),
		"apps/shop/a/router.work": routeOf(
			`route.guard((context) => {`,
			`  if (context.request.method === "POST") {`,
			`    return context.next({ p: context.request.t1 + " > all a (post)" });`,
			`  }`,
			`  return context.next({ t2: context.request.t1 + " > all a" });`,
			`});`,
			`route.get(`,
			`  (context) => context.next({ t3: context.request.t2 + " > methods a" }),`,
			`  (context) => context.next({ t4: context.request.t3 + " > rule of the door" }),`,
			`  (context) => context.text(context.request.t4 + " > door a"),`,
			`);`,
			`route.post((context) => context.status(201).json({ trace: context.request.p + " > door post" }));`),
		"apps/shop/a/b/router.work": routeOf(`route.get((context) => context.text(context.request.t2 + " > door b"));`),
		"apps/shop/c/router.work": routeOf(
			`route.get(`,
			`  (context) => context.next({ x1: context.request.t1 + " > methods c" }),`,
			`  (context) => context.next({ x2: context.request.x1 + " > all c" }),`,
			`  (context) => context.text(context.request.x2 + " > door c"),`,
			`);`),
	})
	base, library := startIn(t, dir, `const web = website()
  .guard((context) => context.next({ tenant: "03dt" }))
  .routes("apps/shop")`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	for _, c := range []struct {
		method, path string
		status       int
		body, kind   string
	}{
		{"GET", "/", 200, "03dt: all / > methods / > door /", "text/plain; charset=utf-8"},
		{"GET", "/a", 200, "all / > all a > methods a > rule of the door > door a", "text/plain; charset=utf-8"},
		{"HEAD", "/a", 200, "", "text/plain; charset=utf-8"},
		{"POST", "/a", 201, `{"trace":"all / > all a (post) > door post"}`, "application/json; charset=utf-8"},
		{"GET", "/a/b", 200, "all / > all a > door b", "text/plain; charset=utf-8"},
		{"GET", "/c", 200, "all / > methods c > all c > door c", "text/plain; charset=utf-8"}, // theo thứ tự viết
	} {
		status, body, header := fetch(t, c.method, base+c.path, "")
		line := library.waitLines(t, 1)[0]
		if status != c.status || body != c.body || header.Get("Content-Type") != c.kind || line != strconv.Itoa(c.status)+" ok" {
			t.Errorf("%s %s: got %d %q %q, recorded %q; want %d %q %q", c.method, c.path, status, body, header.Get("Content-Type"),
				line, c.status, c.body, c.kind)
		}
	}
}

// Các câu trả lời của site, mỗi chữ ở lúc của nó: cửa trả lời bằng text, json, redirect trong cùng host, sau status(n)
// hay không; một guard của site từ chối hay trả lời thay cửa; thứ khác là lỗi của code (500). Route và các biến nó giữ
// đã đóng băng: một cửa ghi vào chúng là lỗi.
func TestSiteAnswers(t *testing.T) {
	dir := t.TempDir()
	get := func(door string) string { return routeOf("route.get((context) => " + door + ");") }
	writeFiles(t, dir, map[string]string{
		"apps/shop/redirect/router.work":      get(`context.redirect("/login")`),
		"apps/shop/moved/router.work":         get(`context.status(301).redirect("/new")`),
		"apps/shop/away/router.work":          get(`context.redirect("https://example.com/")`),
		"apps/shop/slashes/router.work":       get(`context.redirect("//example.com/")`),
		"apps/shop/moved-away/router.work":    get(`context.status(301).redirect("https://example.com/")`),
		"apps/shop/refuse/router.work":        routeOf(`route.guard((context) => context.status(401).error("cần đăng nhập")).get((context) => context.text("door"));`),
		"apps/shop/guard-answers/router.work": routeOf(`route.guard((context) => context.text("from the guard")).get((context) => context.text("door"));`),
		"apps/shop/guard-number/router.work":  routeOf(`route.guard((context) => 1).get((context) => context.text("door"));`),
		"apps/shop/made/router.work":          routeOf(`route.post((context) => context.status(201).json({ ok: true, list: [1, "a", null] }));`),
		"apps/shop/empty/router.work":         routeOf(`route.delete((context) => context.status(204).text(""));`),
		"apps/shop/number/router.work":        get(`1`),
		"apps/shop/next/router.work":          get(`context.next()`),
		"apps/shop/error/router.work":         get(`context.error("no")`),
		"apps/shop/function/router.work":      get(`context.json((x) => x)`),
		"apps/shop/status/router.work":        get(`context.status(700).text("x")`),
		"apps/shop/redirect-text/router.work": get(`context.status(302).text("x")`),
		"apps/shop/frozen/router.work":        get(`route.get((c) => c.text("x"))`),
		"apps/shop/hits/router.work": "import { router } from \"router\";\nconst route = router();\nlet hits = 0;\n" +
			"route.get((context) => {\n  hits = hits + 1;\n  return context.text(\"x\");\n});\nreturn route;\n",
	})
	base, library := startIn(t, dir, `const web = website()
  .guard((context) => {
    if (context.request.path === "/host-text") {
      return context.text("x");
    }
    return context.next();
  })
  .routes("apps/shop")`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	for _, c := range []struct {
		method, path string
		status       int
		body, header string // header: "Tên: giá trị", "" là không kiểm
		line         string
	}{
		{"GET", "/redirect", 302, "", "Location: /login", "302 ok"},
		{"GET", "/moved", 301, "", "Location: /new", "301 ok"},
		{"GET", "/away", 500, "Internal Server Error", "", `context.redirect("https://example.com/"): a site redirects within its host`},
		{"GET", "/slashes", 500, "Internal Server Error", "", `context.redirect("//example.com/"): a site redirects within its host`},
		{"GET", "/moved-away", 500, "Internal Server Error", "", `context.redirect("https://example.com/"): a site redirects within its host`},
		{"GET", "/refuse", 401, "cần đăng nhập", "", "401 REFUSED cần đăng nhập"},
		{"GET", "/guard-answers", 200, "from the guard", "", "200 ok"},
		{"GET", "/guard-number", 500, "Internal Server Error", "", "a guard returns a number here"},
		{"POST", "/made", 201, `{"ok":true,"list":[1,"a",null]}`, "Content-Type: application/json; charset=utf-8", "201 ok"},
		{"DELETE", "/empty", 204, "", "", "204 ok"},
		{"GET", "/number", 500, "Internal Server Error", "", "a handler returns a number here"},
		{"GET", "/next", 500, "Internal Server Error", "", "a handler does not return context.next()"},
		{"GET", "/error", 500, "Internal Server Error", "", "context.error(…) is a guard's word"},
		{"GET", "/function", 500, "Internal Server Error", "", "context.json(data): function has no JSON"},
		{"GET", "/status", 500, "Internal Server Error", "", "RANGE context.status(700): a status is from 200 to 599"},
		{"GET", "/redirect-text", 500, "Internal Server Error", "", "context.status(302).text(…): a 3xx is a redirect"},
		{"GET", "/frozen", 500, "Internal Server Error", "", "router is read only now: it was handed to its parent, or its file finished loading"},
		{"GET", "/hits", 500, "Internal Server Error", "", "cannot assign to a variable this function holds"},
		{"GET", "/host-text", 500, "Internal Server Error", "", "context.text answers in a site: a guard of the host says next(), error(reason) or redirect(url)"},
	} {
		status, body, header := fetch(t, c.method, base+c.path, "")
		line := library.waitLines(t, 1)[0]
		if status != c.status || body != c.body || !strings.HasPrefix(line, strconv.Itoa(c.status)+" ") || !strings.Contains(line, c.line) {
			t.Errorf("%s %s: got %d %q, recorded %q; want %d %q, %q", c.method, c.path, status, body, line, c.status, c.body, c.line)
		}
		if name, want, found := strings.Cut(c.header, ": "); found && header.Get(name) != want {
			t.Errorf("%s %s: %s %q, want %q", c.method, c.path, name, header.Get(name), want)
		}
	}
}

// Nhiều request cùng tới một site chưa dựng: dựng một lần, mọi request thấy cùng site.
func TestSiteAtOnce(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"apps/shop/router.work": routeOf(`route.get((context) => context.text("shop"));`)})
	base, _ := startIn(t, dir, `const web = website().routes("apps/shop");
web.listen("127.0.0.1:PORT");
return web;`)
	var wait sync.WaitGroup
	statuses := make([]int, 32)
	for i := range statuses {
		wait.Go(func() {
			r, err := http.Get(base + "/")
			if err != nil {
				return
			}
			r.Body.Close()
			statuses[i] = r.StatusCode
		})
	}
	wait.Wait()
	for i, status := range statuses {
		if status != 200 {
			t.Errorf("request %d: got %d, want 200", i, status)
		}
	}
}
