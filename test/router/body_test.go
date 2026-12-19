package router_test

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/module/router"
)

func postWithMemory(t *testing.T, s *router.Folder, path, contentType, body string, memory int64) (w *httptest.ResponseRecorder, code, message string) {
	t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Memory: memory})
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

// Kiểm chứng toàn bộ các chữ dùng máy ảo gắn trong Context (sau khi bỏ value.Run):
// request.json(), request.text(), request.bytes(), request.form() / context.form(), context.json(toJSON), và đếm trần RAM.
func TestRequestBodyAndMachineWiring(t *testing.T) {
	s := site(t, map[string]string{
		"json/router.work": `import { router } from "router";
return router().post((context) => {
  const data = context.request.json();
  return context.json({ got: data, custom: { toJSON: () => "from-vm" } });
});`,
		"limited/router.work": `import { router } from "router";
return router().post((context) => context.json({ ok: context.request.json({ limit: "1kb" }) }));`,
		"text/router.work": `import { router } from "router";
return router().post((context) => context.text("[" + context.request.text() + "]"));`,
		"bytes/router.work": `import { router } from "router";
return router().post((context) => context.bytes(context.request.bytes()));`,
		"form/router.work": `import { router } from "router";
return router().post((context) => context.json({
  a: context.form("name"),
  b: context.request.form("role"),
  missing: context.form("none")
}));`,
	})

	// 1. request.json() + context.json() có gọi ngược hàm JS toJSON() qua c.machine
	w, code, msg := postWithMemory(t, s, "/json", "application/json", `{"hello":123}`, 0)
	if w.Code != 200 || w.Body.String() != `{"got":{"hello":123},"custom":"from-vm"}` || code != "" {
		t.Fatalf("json + toJSON: got %d %q (%s: %s)", w.Code, w.Body.String(), code, msg)
	}

	// 2. JSON hỏng trả null theo quy ước của request.json()
	w, code, _ = postWithMemory(t, s, "/json", "application/json", `{broken`, 0)
	if w.Code != 200 || w.Body.String() != `{"got":null,"custom":"from-vm"}` || code != "" {
		t.Fatalf("malformed json: got %d %q", w.Code, w.Body.String())
	}

	// 3. Quá giới hạn { limit: "1kb" }
	w, code, msg = postWithMemory(t, s, "/limited", "application/json", `"`+strings.Repeat("a", 2048)+`"`, 0)
	if w.Code != 500 || !strings.Contains(msg, "larger than the 1024-byte limit") {
		t.Fatalf("limit: got %d %s %q", w.Code, code, msg)
	}

	// 4. request.text() & request.bytes()
	w, _, _ = postWithMemory(t, s, "/text", "text/plain", "xin chào", 0)
	if w.Code != 200 || w.Body.String() != "[xin chào]" {
		t.Fatalf("text: got %d %q", w.Code, w.Body.String())
	}
	w, _, _ = postWithMemory(t, s, "/bytes", "application/octet-stream", "\x00\x01\x02kit", 0)
	if w.Code != 200 || w.Body.String() != "\x00\x01\x02kit" {
		t.Fatalf("bytes: got %d %q", w.Code, w.Body.String())
	}

	// 5. form urlencoded & multipart
	w, _, _ = postWithMemory(t, s, "/form", "application/x-www-form-urlencoded", "name=An&role=admin", 0)
	if w.Code != 200 || w.Body.String() != `{"a":"An","b":"admin","missing":""}` {
		t.Fatalf("urlencoded form: got %d %q", w.Code, w.Body.String())
	}
	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	_ = mw.WriteField("name", "Bình")
	_ = mw.WriteField("role", "staff")
	_ = mw.Close()
	w, _, _ = postWithMemory(t, s, "/form", mw.FormDataContentType(), mp.String(), 0)
	if w.Code != 200 || w.Body.String() != `{"a":"Bình","b":"staff","missing":""}` {
		t.Fatalf("multipart form: got %d %q", w.Code, w.Body.String())
	}
}

// Kiểm chứng trần bộ nhớ MEMORY_LIMIT vẫn chặn đúng qua c.machine cho request.text() và context.json().
func TestMachineMemoryLimitInRouter(t *testing.T) {
	s := site(t, map[string]string{
		"read/router.work": `import { router } from "router";
return router().post((context) => context.text(context.request.text()));`,
		"expand/router.work": `import { router } from "router";
return router().post((context) => {
  const chunk = "x".repeat(1024);
  const big = [];
  for (let i = 0; i < 200; i++) { big.push(chunk); }
  return context.json(big);
});`,
	})

	// Trần 8 KB, gửi body 32 KB -> phải dừng ở MEMORY_LIMIT
	w, code, _ := postWithMemory(t, s, "/read", "text/plain", strings.Repeat("a", 32<<10), 8<<10)
	if w.Code != 500 || code != "MEMORY_LIMIT" {
		t.Fatalf("request.text memory limit: got %d code=%q, want 500 MEMORY_LIMIT", w.Code, code)
	}

	// Trần 32 KB, mảng 200 phần tử trỏ chung 1 chuỗi 1 KB (trong JS tốn ~3 KB nhưng bung JSON tốn >200 KB) -> phải dừng ở MEMORY_LIMIT
	w, code, _ = postWithMemory(t, s, "/expand", "text/plain", "", 32<<10)
	if w.Code != 500 || code != "MEMORY_LIMIT" {
		t.Fatalf("context.json memory limit: got %d code=%q, want 500 MEMORY_LIMIT", w.Code, code)
	}
}
