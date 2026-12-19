package router_test

import (
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/module/router"
)

// Câu trả lời kiểm ở bước cuối (28/11/2026, owner chọn B): mỗi chữ chỉnh hay trả lời chỉ ghi lại rồi trả chính nó;
// Write kiểm cả câu trả lời một lần trước khi gửi. Sai thì gửi 500 ("Internal Server Error", không lộ lời báo cho
// khách), lời báo và mã ở context.response.error cho các hook. Một chữ gọi sau khi gửi không đổi gì, và được báo ra
// os.Stderr kèm chỗ của hook.

// outcome là một request qua s như fetch, cùng context.response.error (mã, lời báo) đọc sau khi gửi.
func outcome(t *testing.T, s *router.Folder, method, path string) (w *httptest.ResponseRecorder, code, message string) {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	c := router.NewContext(m, r)
	out := s.Handle(c, r.URL.Path)
	w = httptest.NewRecorder()
	c.Send(w, r, out)
	if failure, _ := c.Response().Get("error"); !failure.IsNull() {
		got, _ := failure.Get("code")
		said, _ := failure.Get("message")
		code, message = got.String(), said.String()
	}
	router.After(c)
	router.Release(c)
	return w, code, message
}

func TestResponseCheckedAtTheEnd(t *testing.T) {
	for _, tc := range []struct{ name, handler, code, want string }{
		{"mã ngoài khoảng (net/http panic với 1000)", `context.status(1000).text("x")`, "RANGE", "context.status(1000): a status is from 200 to 599"},
		{"mã 600", `context.status(600).text("x")`, "RANGE", "context.status(600): a status is from 200 to 599"},
		{"3xx mà không redirect", `context.status(301).text("x")`, "RANGE", "a 3xx is a redirect"},
		{"chuyển hướng ra host khác", `context.redirect("//evil.com")`, "TYPE", "a site redirects within its host"},
		{"chuyển hướng có tab", "context.redirect(\"/\\t/evil.com\")", "TYPE", "control character"},
		{"chuyển hướng với 304", `context.status(304).redirect("/a")`, "RANGE", "a redirect is 301, 302, 303, 307 or 308"},
		{"204 có thân", `context.status(204).text("x")`, "TYPE", "a 204 has no body"},
		{"hai câu trả lời", `(() => { context.text("a"); return context.json({}); })()`, "TYPE", "context.json(…) after context.text(…): one answer per response"},
		{"kiểu không phải media type", `context.type("abc").text("x")`, "TYPE", `context.type("abc") is not a media type`},
		{"json với kiểu khác", `context.type("text/csv").json({})`, "TYPE", "json sets its own type"},
		{"json không viết được", `context.json(() => 1)`, "TYPE", "has no JSON"},
		{"header Location", `context.header("Location", "/x").text("x")`, "TYPE", "redirect with context.redirect"},
		{"header có xuống dòng", `context.header("X-A", "a\nb").text("x")`, "TYPE", "control character"},
		{"header tên sai", `context.header("X A", "1").text("x")`, "TYPE", "not a header name"},
		{"cookie tên sai", `context.cookie("a b", "x").text("ok")`, "TYPE", `context.cookie("a b"`},
		{"error trong handler (qua một hàm, lúc nạp không thấy)", `refuseHere(context)`, "TYPE", "context.error(…) is a guard's word"},
		{"bytes không phải bytes", `context.bytes("x")`, "TYPE", "context.bytes(data) takes bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := one(t, "const refuseHere = (context) => context.error(\"no\");\nreturn router().get((context) => "+tc.handler+");")
			w, code, message := outcome(t, s, "GET", "/")
			if w.Code != 500 || w.Body.String() != "Internal Server Error" || code != tc.code || !strings.Contains(message, tc.want) {
				t.Fatalf("got %d %q, error %s %q; want 500, %s %q", w.Code, w.Body.String(), code, message, tc.code, tc.want)
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
				t.Fatalf("a 500 carries no-store and nothing the code set: %v", w.Header())
			}
		})
	}
}

func TestResponseRightAnswers(t *testing.T) {
	for _, tc := range []struct {
		name, handler string
		status        int
		header        string // "Tên: giá trị" phải có
		body          string
	}{
		{"status rồi json", `context.status(201).json({ ok: true })`, 201, "Content-Type: application/json; charset=utf-8", `{"ok":true}`},
		{"chỉnh sau câu trả lời: bước cuối chỉ thấy kết quả", `context.text("a").status(202)`, 202, "Content-Type: text/plain; charset=utf-8", "a"},
		{"type rồi text", `context.type("text/csv").text("a,b")`, 200, "Content-Type: text/csv", "a,b"},
		{"application/json với json", `context.type("application/json").json([1])`, 200, "Content-Type: application/json; charset=utf-8", "[1]"},
		{"header có tab", "context.header(\"X-A\", \"a\\tb\").text(\"ok\")", 200, "X-A: a\tb", "ok"},
		{"headers", `context.response.headers({ "Cache-Control": "max-age=60" }).text("ok")`, 200, "Cache-Control: max-age=60", "ok"},
		{"308", `context.status(308).redirect("/a")`, 308, "Location: /a", ""},
		{"cookie rồi chuyển hướng", `context.cookie("session", null).redirect("/login")`, 302, "Location: /login", ""},
		{"204 không thân", `context.status(204).text("")`, 204, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := one(t, "return router().get((context) => "+tc.handler+");")
			w, code, message := outcome(t, s, "GET", "/")
			if w.Code != tc.status || w.Body.String() != tc.body || code != "" {
				t.Fatalf("got %d %q, error %s %q; want %d %q", w.Code, w.Body.String(), code, message, tc.status, tc.body)
			}
			if name, value, ok := strings.Cut(tc.header, ": "); ok && w.Header().Get(name) != value {
				t.Fatalf("%s: got %q, want %q (%v)", name, w.Header().Get(name), value, w.Header())
			}
		})
	}
	// cookie rồi chuyển hướng: Set-Cookie đi cùng
	s := one(t, `return router().get((context) => context.cookie("session", null).redirect("/login"));`)
	if w, _, _ := outcome(t, s, "GET", "/"); !strings.Contains(w.Header().Get("Set-Cookie"), "session=") {
		t.Fatalf("the cookie goes with the redirect: %v", w.Header())
	}
}

// Một guard chỉnh rồi để request đi tiếp: chữ trên context trả context, nên .next() nối được.
func TestResponseGuardEditsThenNext(t *testing.T) {
	s := one(t, `return router()
  .guard((context) => context.header("X-From", "guard").next())
  .guard((context) => context.cookie("seen", "1").next())
  .get((context) => context.text("ok"));`)
	w, code, _ := outcome(t, s, "GET", "/")
	if w.Code != 200 || code != "" || w.Header().Get("X-From") != "guard" || !strings.Contains(w.Header().Get("Set-Cookie"), "seen=1") {
		t.Fatalf("got %d %s %v", w.Code, code, w.Header())
	}
}

// Sai kiểu đối số thì cầu nối ném ngay ở dòng ấy (hàm Go không nhận được thứ sai kiểu): 500 như mọi lỗi lúc chạy.
func TestResponseWrongTypeThrows(t *testing.T) {
	s := one(t, `return router().get((context) => context.status("x").text("a"));`)
	w, code, message := outcome(t, s, "GET", "/")
	if w.Code != 500 || code != "TYPE" || !strings.Contains(message, "status") {
		t.Fatalf("got %d, error %s %q", w.Code, code, message)
	}
}

// Một chữ gọi sau khi gửi (trong hook) không đổi câu trả lời; bước cuối của nó là hook: báo ra os.Stderr với chỗ hook.
func TestResponseLateWordInHook(t *testing.T) {
	s := one(t, `return router()
  .get((context) => context.text("ok"))
  .finally((context) => { context.status(500); });`)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = write
	w, code, _ := outcome(t, s, "GET", "/")
	os.Stderr = stderr
	write.Close()
	out, _ := io.ReadAll(read)
	if w.Code != 200 || w.Body.String() != "ok" || code != "" {
		t.Fatalf("the sent answer stays: got %d %q %s", w.Code, w.Body.String(), code)
	}
	if !strings.Contains(string(out), "the finally hook at") || !strings.Contains(string(out), "context.status(…): the response is already sent") {
		t.Fatalf("stderr: %s", out)
	}
}
