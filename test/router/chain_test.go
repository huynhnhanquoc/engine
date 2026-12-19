package router_test

import (
	"strings"
	"testing"
)

// Chữ của Response gọi qua context trả lại context (Context nhúng Response, core/value/embedded.go): một guard chỉnh mã
// hay kiểu rồi .next(), hay nối tiếp một chữ chỉ context có (cookie, header hai nghĩa).
func TestResponseWordsGiveTheContext(t *testing.T) {
	s := one(t, `return router()
  .guard((context) => context.status(202).next())
  .guard((context) => context.type("text/csv").cookie("seen", "1").next())
  .get((context) => context.text("a,b"));`)
	w, code, message := outcome(t, s, "GET", "/")
	if w.Code != 202 || code != "" || w.Body.String() != "a,b" || w.Header().Get("Content-Type") != "text/csv" ||
		!strings.Contains(w.Header().Get("Set-Cookie"), "seen=1") {
		t.Fatalf("got %d %q %v, error %s %q", w.Code, w.Body.String(), w.Header(), code, message)
	}
}

// Sai kiểu đối số của một chữ nhúng: lời báo nói context.status, chỗ người viết gọi, không nói response.status.
func TestResponseWordErrorNamesTheContext(t *testing.T) {
	s := one(t, `return router().get((context) => context.status("x").text("a"));`)
	_, _, message := outcome(t, s, "GET", "/")
	if !strings.Contains(message, "context.status takes an integer") {
		t.Fatalf("got %q", message)
	}
}
