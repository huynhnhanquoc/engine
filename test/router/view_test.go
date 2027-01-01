package router_test

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/module/router"
)

// context.view(data) vẽ content.ui của chính thư mục đang trả lời.
const drinks = `<content>
  <text heading="1">{{ shop }}</text>
  <list>
    <item for="drink of drinks"><link value="/mon/{{ drink.id }}">{{ drink.name }}</link></item>
  </list>
</content>`

const drinksRouter = `import { router } from "router";
return router().view((context) => context.view({
  shop: context.query("shop"),
  drinks: [{ id: 1, name: "Đen" }, { id: 2, name: "Sữa" }]
}));`

// looks là CSS của trang và class của các thẻ: test/render xem chúng, ở đây xem phần còn lại.
var looks = regexp.MustCompile(`(?s) class="[^"]*"|<link rel="(?:preload|stylesheet)"[^>]*>\n`)

func plain(w *httptest.ResponseRecorder) string { return looks.ReplaceAllString(w.Body.String(), "") }

// body là phần trong <body> của trang đã gửi.
func body(w *httptest.ResponseRecorder) string {
	_, inside, _ := strings.Cut(plain(w), "<body>")
	inside, _, _ = strings.Cut(inside, "</body>")
	return inside
}

func TestViewDrawsThePage(t *testing.T) {
	s := site(t, map[string]string{
		"router.work": `import { router } from "router";
return router().get((context) => context.view({ name: "gốc" }));`,
		"content.ui":      `<content>{{ name }}</content>`,
		"mon/router.work": drinksRouter,
		"mon/content.ui":  drinks,
	})
	if w := fetch(t, s, "GET", "/", nil); body(w) != "<main>gốc</main>" {
		t.Errorf("the root drew %q", w.Body.String())
	}
	w := fetch(t, s, "GET", "/mon?shop=%3Cb%3E", nil)
	want := `<main><h1>&lt;b&gt;</h1> <ul role="list"><li><a href="/mon/1">Đen</a></li><li><a href="/mon/2">Sữa</a></li></ul></main>`
	if w.Code != 200 || body(w) != want || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("got %d %s %q\nwant %s", w.Code, w.Header().Get("Content-Type"), w.Body.String(), want)
	}
	if w := fetch(t, s, "HEAD", "/mon", nil); w.Code != 200 || w.Body.Len() != 0 {
		t.Errorf("HEAD: %d %q", w.Code, w.Body.String())
	}
}

func TestViewKeepsStatusAndHeader(t *testing.T) {
	s := site(t, map[string]string{
		"router.work": `import { router } from "router";
return router().get((context) => context.status(404).header("X-A", "1").view({ name: "x" }));`,
		"content.ui": `<content>{{ name }}</content>`,
	})
	if w := fetch(t, s, "GET", "/", nil); w.Code != 404 || w.Header().Get("X-A") != "1" || body(w) != "<main>x</main>" {
		t.Errorf("got %d %v %q", w.Code, w.Header(), w.Body.String())
	}
}

// Khung là view.ui gần nhất từ thư mục lên gốc site, mỗi vùng rỗng trong nó là file gần nhất của vùng ấy; tiêu đề và mô tả
// là meta của router, thư mục sâu hơn nói sau.
func TestViewFrame(t *testing.T) {
	s := site(t, map[string]string{
		"router.work":     `import { router } from "router"; return router({ meta: { title: "Quán <A>", description: "mô tả" } }).get((context) => context.view({ user: "An" }));`,
		"view.ui":         "<view>\n  <header show=\"false\" medium:show=\"true\" />\n  <content />\n  <footer if=\"user\" />\n</view>",
		"header.ui":       `<header>{{ user }}</header>`,
		"footer.ui":       `<footer>chân</footer>`,
		"content.ui":      `<content>gốc</content>`,
		"a/router.work":   `import { router } from "router"; return router({ meta: { title: "A" } }).get((context) => context.view({ user: "" }));`,
		"a/header.ui":     `<header>a</header>`,
		"a/content.ui":    `<content>trang a</content>`,
		"a/b/router.work": `import { router } from "router"; return router().get((context) => context.view({}));`,
		"a/b/view.ui":     `<view><content /></view>`,
		"a/b/content.ui":  `<content>trang b</content>`,
	})
	const start = "<!doctype html>\n<html lang=\"vi\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n"
	for path, want := range map[string]string{
		"/":    start + "<title>Quán &lt;A&gt;</title>\n<meta name=\"description\" content=\"mô tả\">\n</head>\n<body><header>An</header> <main>gốc</main> <footer>chân</footer></body>\n</html>\n",
		"/a":   start + "<title>A</title>\n<meta name=\"description\" content=\"mô tả\">\n</head>\n<body><header>a</header> <main>trang a</main> </body>\n</html>\n",
		"/a/b": start + "<title>A</title>\n<meta name=\"description\" content=\"mô tả\">\n</head>\n<body><main>trang b</main></body>\n</html>\n",
	} {
		if w := fetch(t, s, "GET", path, nil); plain(w) != want {
			t.Errorf("%s\n got %s\nwant %s", path, plain(w), want)
		}
	}
}

// Link trong khung biết trang đang xem là trang nào, từ địa chỉ của request.
func TestViewCurrentLink(t *testing.T) {
	s := site(t, map[string]string{
		"router.work":   `import { router } from "router"; return router();`,
		"view.ui":       `<view><navbar><link value="/">Quán</link><link value="/a">A</link></navbar><content /></view>`,
		"a/router.work": `import { router } from "router"; return router().get((context) => context.view({}));`,
		"a/content.ui":  `<content>a</content>`,
	})
	want := `<nav><a href="/">Quán</a><a href="/a" aria-current="page">A</a></nav><main>a</main>`
	if w := fetch(t, s, "GET", "/a?x=1", nil); body(w) != want {
		t.Errorf("got %s\nwant %s", w.Body.String(), want)
	}
}

// Mỗi lỗi của khung nêu đúng file, dòng và cột của nó, kể cả lỗi lúc vẽ.
func TestViewFrameErrors(t *testing.T) {
	const view = `<view><header /><content /></view>`
	for _, tc := range []struct {
		name, want string
		files      map[string]string
	}{
		{"không chỗ cho nội dung", "view.ui:1:1: the frame places no <content />", map[string]string{"view.ui": `<view>a</view>`}},
		{"hai chỗ", "view.ui:1:18: <content /> stands twice", map[string]string{"view.ui": `<view><content /><content /></view>`}},
		{"thiếu file của vùng", "view.ui:1:7: there is no header.ui", map[string]string{"view.ui": view}},
		{"vùng đặt chính nó", "header.ui:1:9: <header /> places header.ui inside itself", map[string]string{"view.ui": view, "header.ui": `<header><header /></header>`}},
		{"gốc sai", "header.ui:1:1: the root of this file is <header>, not <box>", map[string]string{"view.ui": view, "header.ui": `<box>a</box>`}},
		{"source là đường dẫn", "source is the name of a .ui file", map[string]string{"view.ui": `<view><header source="../x" /><content /></view>`}},
		{"vẻ ở chỗ gọi", "view.ui:1:15: <header /> takes source, if and show", map[string]string{"view.ui": `<view><header gap="1" /><content /></view>`}},
		{"show ở cả hai nơi", "view.ui:1:15: show is written here and on the root of header.ui", map[string]string{"view.ui": `<view><header show="none" /><content /></view>`, "header.ui": `<header show="none">a</header>`}},
		{"tên thiếu", "header.ui:2:4: the page reads nobody", map[string]string{"view.ui": view, "header.ui": "<header>\n{{ nobody }}</header>"}},
		{"biến for của chỗ gọi", "header.ui:1:12: the page reads x", map[string]string{"view.ui": `<view><box for="x of [1]"><header /></box><content /></view>`, "header.ui": `<header>{{ x }}</header>`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.files["router.work"] = `import { router } from "router"; return router().get((context) => context.view({ none: null }));`
			tc.files["content.ui"] = `<content>a</content>`
			w, _, message := outcome(t, site(t, tc.files), "GET", "/")
			if w.Code != 500 || !strings.Contains(message, tc.want) {
				t.Errorf("got %d %q, want %q", w.Code, message, tc.want)
			}
		})
	}
}

// Một trang sai là 500 không lộ gì; context.response.error nói sai ở đâu trong content.ui. Không có nửa trang nào.
func TestViewErrors(t *testing.T) {
	for _, tc := range []struct{ name, page, handler, code, want string }{
		{"thiếu một tên", "<content>đầu\n<text>{{ user }}</text></content>", `context.view({})`, "TYPE", "content.ui:2:10: the page reads user"},
		{"không đưa gì", "<content>{{ user }}</content>", `context.view()`, "TYPE", "the page reads user"},
		{"lỗi giữa trang", "<content>đầu\n<text>{{ user.name }}</text></content>", `context.view({ user: null })`, "TYPE", "cannot read properties of null"},
		{"dữ liệu là mảng", "<content>a</content>", `context.view([1])`, "TYPE", "a page is given an object, got an array"},
		{"thư mục không có trang", "", `context.view({})`, "TYPE", "this folder has none"},
		{"hai câu trả lời", "<content>a</content>", `context.text("a").view({})`, "TYPE", "one answer per response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"router.work": "import { router } from \"router\";\nreturn router().get((context) => " + tc.handler + ");"}
			if tc.page != "" {
				files["content.ui"] = tc.page
			}
			w, code, message := outcome(t, site(t, files), "GET", "/")
			if w.Code != 500 || w.Body.String() != "Internal Server Error" || code != tc.code || !strings.Contains(message, tc.want) {
				t.Errorf("got %d %q, error %s %q; want 500, %s %q", w.Code, w.Body.String(), code, message, tc.code, tc.want)
			}
		})
	}
}

// Trang viết sai là lỗi của thư mục, như router.work viết sai.
func TestViewPageThatDoesNotCompile(t *testing.T) {
	s := site(t, map[string]string{
		"router.work": `import { router } from "router";
return router().get((context) => context.view({}));`,
		"content.ui": "<content>\n  <buton>x</buton>\n</content>",
	})
	if err := load(s); err == nil || !strings.Contains(err.Error(), "content.ui:2:3: <buton> is not an element") {
		t.Errorf("got %v", err)
	}
}

// Trang chạy trên máy của request: cùng một handler, trang vẽ thêm 1000 phần tử thì trần của request phải cao hơn ít
// nhất ngần ấy đơn vị. Máy riêng cho trang thì hai trần bằng nhau.
func TestViewSharesTheCeiling(t *testing.T) {
	s := site(t, map[string]string{
		"router.work": `import { router } from "router";
return router().get((context) => context.view({ shown: context.query("shown") === "yes", list: Array.from({ length: 1000 }) }));`,
		"content.ui": `<content><box if="shown"><text for="x of list">a</text></box></content>`,
	})
	run := func(shown string, energy int64) (int, string) {
		r := httptest.NewRequest("GET", "/?shown="+shown, nil)
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Energy: energy})
		defer m.Release()
		c := router.NewContext(m, r)
		defer router.Release(c)
		out := s.Handle(c, "/")
		w := httptest.NewRecorder()
		c.Send(w, r, out)
		return w.Code, w.Body.String()
	}
	// least là trần nhỏ nhất đủ cho cả request
	least := func(shown string) int64 {
		low, high := int64(1), int64(1<<20)
		for low < high {
			middle := (low + high) / 2
			if code, _ := run(shown, middle); code == 200 {
				high = middle
			} else {
				low = middle + 1
			}
		}
		return low
	}
	none, all := least("no"), least("yes")
	if all < none+1000 {
		t.Errorf("%d units without the list, %d with its 1000 elements", none, all)
	}
	if code, body := run("yes", all-1); code != 500 || strings.Contains(body, "<main>") {
		t.Errorf("one unit less: %d %q", code, body)
	}
}

// Đường tới trang đang xem ghi địa chỉ đủ của mỗi bước, theo request.
func TestViewKnowsItsOrigin(t *testing.T) {
	s := site(t, map[string]string{
		"router.work":   `import { router } from "router"; return router();`,
		"a/router.work": `import { router } from "router"; return router().get((context) => context.view({}));`,
		"a/content.ui":  `<content><breadcrumb><item><link value="/">gốc</link></item><item><text>a</text></item></breadcrumb></content>`,
	})
	w := fetch(t, s, "GET", "/a", nil)
	for _, want := range []string{`"item":"http://example.com/"`, `"item":"http://example.com/a"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("no %s in %s", want, w.Body.String())
		}
	}
}
