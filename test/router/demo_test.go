package router_test

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/module/router"
)

// guards là các guard viết tại chỗ: router.work chưa import được file.
const guards = `import { router } from "router";

const signedIn = (context) => {
  if (context.request.header("x-user") === null) {
    return context.status(401).error("sign in first");
  }
  return context.next();
};
const staff = (context) => {
  if (context.request.header("x-role") !== "staff") {
    return context.status(403).error("staff only");
  }
  return context.next();
};
const pass = (context) => context.next();
const refuse = (context) => context.status(403).error("refused");
const text = (context) => context.text("x");
`

// products là san-pham/router.work: ba cách viết một route (27/11/2026).
const products = guards + `
const page = (context) => context.json({ items: [] });
const save = (context) => context.status(201).json({ ok: true });
const update = (context) => context.json({ updated: true });
const remove = (context) => context.status(204).text("");

return router({ meta: { title: "Sản phẩm" } })
  .guard(signedIn)
  .view(page)
  .post(staff, save)
  .put({ guard: [staff], handle: update })
  .delete(remove);
`

// site viết các file (đường dẫn: nội dung) vào một thư mục tạm và trả thư mục gốc của site, chưa mở.
func site(t *testing.T, files map[string]string) *router.Folder {
	t.Helper()
	dir := t.TempDir()
	for name, source := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return router.NewFolder(dir)
}

// one là router.work ở gốc (guards rồi body) và một thư mục con con/ có cửa get, không guard.
func one(t *testing.T, body string) *router.Folder {
	return site(t, map[string]string{
		"router.work":     guards + "\n" + body,
		"con/router.work": guards + "\nreturn router().get((context) => context.text(\"child\"));\n",
	})
}

func fetch(t *testing.T, s *router.Folder, method, path string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	for key, value := range header {
		r.Header.Set(key, value)
	}
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	c := router.NewContext(m, r)
	out := s.Handle(c, r.URL.Path)
	if out.IsInvalid() {
		t.Logf("%s %s: %v", method, path, out.Error())
	}
	w := httptest.NewRecorder()
	c.Send(w, r, out)
	router.After(c)
	router.Release(c)
	return w
}

func load(s *router.Folder) error {
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	c := router.NewContext(m, httptest.NewRequest("GET", "/", nil))
	defer router.Release(c)
	return s.Handle(c, "/").Error()
}

// expect là mã của một request (method, đường dẫn) qua s, không header.
func expect(t *testing.T, s *router.Folder, method, path string, status int) {
	t.Helper()
	if w := fetch(t, s, method, path, nil); w.Code != status {
		t.Errorf("%s %s: got %d %q, want %d", method, path, w.Code, w.Body.String(), status)
	}
}

// TestRouterDemo: đoạn owner chốt, qua một site có gốc không guard và thư mục con của san-pham.
func TestRouterDemo(t *testing.T) {
	s := site(t, map[string]string{
		"router.work":                   guards + "\nreturn router().get((context) => context.text(\"home\"));\n",
		"san-pham/router.work":          products,
		"san-pham/chi-tiet/router.work": guards + "\nreturn router().get((context) => context.text(\"detail\"));\n",
	})
	user := map[string]string{"x-user": "an"}
	staff := map[string]string{"x-user": "an", "x-role": "staff"}
	cases := []struct {
		name, method, path string
		header             map[string]string
		status             int
		body, allow        string
	}{
		{"guard của router: view", "GET", "/san-pham", nil, 401, "sign in first", ""},
		{"đã đăng nhập: view", "GET", "/san-pham", user, 200, `{"items":[]}`, ""},
		{"HEAD theo view, không thân", "HEAD", "/san-pham", user, 200, "", ""},
		{"post(staff, save): guard của route chặn", "POST", "/san-pham", user, 403, "staff only", ""},
		{"post(staff, save): qua guard", "POST", "/san-pham", staff, 201, `{"ok":true}`, ""},
		{"put({ guard, handle }): guard chặn", "PUT", "/san-pham", user, 403, "staff only", ""},
		{"put({ guard, handle }): qua guard", "PUT", "/san-pham", staff, 200, `{"updated":true}`, ""},
		{"delete(remove): không guard riêng, mọi người đã đăng nhập", "DELETE", "/san-pham", user, 204, "", ""},
		{"method không có route: 405", "PATCH", "/san-pham", user, 405, "no PATCH handler at /san-pham", "GET, HEAD, POST, PUT, DELETE, OPTIONS"},
		{"OPTIONS: 204 kèm Allow", "OPTIONS", "/san-pham", user, 204, "", "GET, HEAD, POST, PUT, DELETE, OPTIONS"},
		{"guard của router đi xuống thư mục con", "GET", "/san-pham/chi-tiet", nil, 401, "sign in first", ""},
		{"thư mục con, đã đăng nhập", "GET", "/san-pham/chi-tiet", user, 200, "detail", ""},
		{"gốc không guard", "GET", "/", nil, 200, "home", ""},
		{"gạch chéo thừa", "GET", "//san-pham/", user, 200, `{"items":[]}`, ""},
		{"thư mục không có: 404", "GET", "/khong-co", nil, 404, "no route for /khong-co", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := fetch(t, s, tc.method, tc.path, tc.header)
			if w.Code != tc.status || w.Body.String() != tc.body || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("got %d %q Allow %q, want %d %q Allow %q", w.Code, w.Body.String(), w.Header().Get("Allow"),
					tc.status, tc.body, tc.allow)
			}
		})
	}
}

// TestRouterCommon: mọi chữ trên router của thư mục là chung: guard chặn mọi route và thư mục con, viết ở đâu trong
// chuỗi cũng vậy; nhiều guard theo thứ tự viết. Guard của một route chỉ cho route ấy.
func TestRouterCommon(t *testing.T) {
	s := one(t, "return router().get(text).guard(refuse).post(text);")
	expect(t, s, "GET", "/", 403)
	expect(t, s, "POST", "/", 403)
	expect(t, s, "GET", "/con", 403)
	expect(t, one(t, "return router().guard(pass, refuse).get(text);"), "GET", "/", 403)
	expect(t, one(t, "return router().guard(pass).guard(pass).get(text);"), "GET", "/", 200)

	s = one(t, "return router().get(text).post(refuse, text);")
	expect(t, s, "GET", "/", 200)
	expect(t, s, "POST", "/", 403)
	expect(t, s, "GET", "/con", 200)
}

// TestRouterForms: ba cách viết một route đổ về một Route: một hàm; các guard rồi handler (cái cuối là handler, guard
// chạy theo thứ tự viết); { guard, handle }, guard là một hàm hay một mảng. Một object dựng bằng một hàm JS dùng lại
// được cho nhiều route; các route không lẫn guard của nhau.
func TestRouterForms(t *testing.T) {
	s := one(t, `const closed = (handler) => ({ guard: refuse, handle: handler });
return router()
  .get(text)
  .post(pass, refuse, text)
  .put({ guard: [pass, pass], handle: text })
  .patch(closed(text))
  .delete(pass, text);`)
	expect(t, s, "GET", "/", 200)
	expect(t, s, "POST", "/", 403)
	expect(t, s, "PUT", "/", 200)
	expect(t, s, "PATCH", "/", 403)
	expect(t, s, "DELETE", "/", 200)
}

// TestRouterView: view trả lời GET; view có guard riêng thì guard ấy che cả các việc của trang (mọi route khác của thư
// mục), không che thư mục con. Cách viết nào cũng vậy.
func TestRouterView(t *testing.T) {
	s := one(t, "return router().view(refuse, text).post(text);")
	expect(t, s, "GET", "/", 403)
	expect(t, s, "POST", "/", 403)
	expect(t, s, "GET", "/con", 200)

	s = one(t, "return router().view({ guard: refuse, handle: text }).post(text);")
	expect(t, s, "POST", "/", 403)

	s = one(t, "return router().view(text).post(refuse, text);")
	expect(t, s, "GET", "/", 200)
	expect(t, s, "POST", "/", 403)
}

// TestRouterOneLine: một dòng: guard trên router là của cả thư mục và thư mục con, đúng như người viết nghĩ.
func TestRouterOneLine(t *testing.T) {
	s := one(t, "return router().guard(refuse).view(text);")
	expect(t, s, "GET", "/", 403)
	expect(t, s, "GET", "/con", 403)
}

// hookRoot và hookProducts: hook ở hai tầng. Mỗi hook đọc một khoá không có của request, nên nó ném một lỗi mang tên
// khoá ấy; After viết lỗi ra os.Stderr theo thứ tự chạy, và test đọc thứ tự ấy.
const hookRoot = guards + `
return router()
  .guard((context) => context.request.header("x-stop") === null ? context.next() : context.status(403).error("stopped"))
  .success((context) => context.request.rootSuccess)
  .error((context) => context.request.rootError)
  .finally((context) => context.request.rootFinallyA, (context) => context.request.rootFinallyB)
  .get(text);
`

const hookProducts = guards + `
return router()
  .success((context) => context.request.folderSuccess)
  .error((context) => context.request.folderError)
  .finally((context) => context.request.folderFinally)
  .get(text)
  .post(refuse, text);
`

var hookKey = regexp.MustCompile(`no key "(\w+)"`)

// hooksOf là tên các hook một request chạy, theo thứ tự (đọc từ os.Stderr).
func hooksOf(t *testing.T, s *router.Folder, method, path string, header map[string]string) []string {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = write
	fetch(t, s, method, path, header)
	os.Stderr = stderr
	write.Close()
	out, _ := io.ReadAll(read)
	var names []string
	for _, match := range hookKey.FindAllStringSubmatch(string(out), -1) {
		names = append(names, match[1])
	}
	return names
}

// TestRouterHooks: hook chạy sau khi gửi, từ trong ra: router của thư mục cuối, rồi lên gốc; mỗi tầng đúng một trong
// success hay error, rồi finally, theo thứ tự viết; chỉ những tầng request đã tới.
func TestRouterHooks(t *testing.T) {
	s := site(t, map[string]string{"router.work": hookRoot, "san-pham/router.work": hookProducts})
	for _, tc := range []struct {
		name, method, path string
		header             map[string]string
		want               string
	}{
		{"route thành công", "GET", "/san-pham", nil,
			"folderSuccess folderFinally rootSuccess rootFinallyA rootFinallyB"},
		{"guard của route từ chối", "POST", "/san-pham", nil,
			"folderError folderFinally rootError rootFinallyA rootFinallyB"},
		{"405: không vào route nào", "PUT", "/san-pham", nil,
			"folderError folderFinally rootError rootFinallyA rootFinallyB"},
		{"guard của gốc từ chối: chưa tới san-pham", "GET", "/san-pham", map[string]string{"x-stop": "1"},
			"rootError rootFinallyA rootFinallyB"},
		{"404 ở gốc", "GET", "/khong-co", nil,
			"rootError rootFinallyA rootFinallyB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := strings.Join(hooksOf(t, s, tc.method, tc.path, tc.header), " "); got != tc.want {
				t.Fatalf("hooks ran:\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

// TestRouterErrors: mỗi lỗi của một router.work, lúc nạp (request đầu), với lời báo của nó.
func TestRouterErrors(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"guard không có gì", "return router().guard().get(text);", ".guard(…) takes one or more functions"},
		{"guard nhận không phải hàm", "return router().guard(1).get(text);", ".guard(…) takes a function"},
		{"hook nhận không phải hàm", "return router().finally(\"x\").get(text);", ".finally(…) takes a function"},
		{"route không có gì", "return router().get();", ".get(…) takes a handler, (context) => …: got nothing"},
		{"route nhận thứ khác", "return router().get(\"x\");", ".get(…) takes a handler"},
		{"route nhận một router", "return router().post(router());", ".post(…) takes handlers, not a router"},
		{"router gắn vào chính nó", "const shop = router();\nshop.post(shop);\nreturn shop;", ".post(…) takes handlers, not a router"},
		{"object trộn với hàm", "return router().post(pass, { handle: text });", ".post({ guard, handle }) is written alone"},
		{"object không có handle", "return router().post({ guard: pass });", ".post({ … }) has no handle"},
		{"object khoá lạ", "return router().post({ guard: pass, handler: text });", `.post({ … }) has no key "handler"`},
		{"object handle không phải hàm", "return router().post({ handle: 1 });", ".post({ handle }) takes a handler"},
		{"object guard rỗng", "return router().post({ guard: [], handle: text });", ".post({ guard }) takes one or more guards"},
		{"object guard không phải hàm", "return router().post({ guard: [1], handle: text });", ".post({ guard }) takes functions"},
		{"object guard là chuỗi", "return router().post({ guard: \"staff\", handle: text });", "or a list of them"},
		{"hai route get", "return router().get(text).get(text);", "already has a get handler"},
		{"view và get", "return router().view(text).get(text);", "has a view and a get"},
		{"router bị bỏ quên", "router().guard(signedIn);\nreturn router().get(text);", "router().guard(…) is not used"},
		{"limit chưa có", "return router().limit({ rate: 1, per: \"1m\" }).get(text);", ".limit(…) is not served yet"},
		{"cache chưa có", "return router().cache(\"5m\").get(text);", ".cache(…) is not served yet"},
		{"all chưa có", "return router().all(text);", ".all(…) is not served yet"},
		{"khoá lạ", "return router({ guard: pass });", `router has no key "guard"`},
		{"không trả router", "return 1;", "must return the router of the folder"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := load(one(t, tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error with %q", err, tc.want)
			}
		})
	}
}

// TestRouterCheck: lúc nạp, engine đọc thân của mỗi guard và handler (không chạy nó) và báo các return chắc chắn sai
// cho vai trò mà chỗ viết nói, ở dòng của hàm.
func TestRouterCheck(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"guard quên return context.next()", `return router().guard((context) => {
  if (context.request.header("x-user") === null) {
    return context.status(401).error("sign in first");
  }
}).get(text);`, "this guard can end without a return"},
		{"handler quên return", `return router().get((context) => {
  context.json({ items: [] });
});`, "this handler can end without a return"},
		{"handler trả next", "return router().get((context) => context.next());", "a handler does not return context.next()"},
		{"cái cuối của danh sách trả next", "return router().post(pass, (context) => context.next());",
			"a handler does not return context.next()"},
		{"handle của object trả next", "return router().post({ guard: pass, handle: (context) => context.next() });",
			"a handler does not return context.next()"},
		{"đảo thứ tự: handler trước guard", "return router().post(text, staff);", "router.work:11:12: context.error(…) is a guard's word"},
		{"quên handler: chỉ có guard", "return router().post(staff);", "router.work:11:12: context.error(…) is a guard's word"},
		{"guard trong danh sách quên return", `return router().post((context) => {
  if (context.request.header("x-user") === null) {
    return context.status(401).error("sign in first");
  }
}, text);`, "this guard can end without a return"},
		{"guard của object quên return", `return router().post({ guard: [(context) => {
  if (context.request.header("x-user") === null) {
    return context.status(401).error("sign in first");
  }
}], handle: text });`, "this guard can end without a return"},
		{"handler trả error", `return router().get((context) => context.status(404).error("none"));`, "context.error(…) is a guard's word"},
		{"return rỗng", "return router().guard((context) => {\n  return;\n}).get(text);", "return with no value"},
		{"handler trả object", "return router().get((context) => ({ items: [] }));", "a handler returns an object here"},
		{"guard trả chuỗi", `return router().guard((context) => "ok").get(text);`, "a guard returns a string here"},
		{"hai tham số", "return router().guard((context, next) => next()).get(text);", "a guard takes one parameter"},
		{"một nhánh của a ? x : y", `return router().get((context) => context.request.header("x") === null ? context.next() : context.text("x"));`,
			"a handler does not return context.next()"},
		{"return trong vòng lặp không chắc", `return router().get((context) => {
  for (const x of [1]) {
    return context.text("x");
  }
});`, "this handler can end without a return"},
		{"if không else", `return router().get((context) => {
  if (context.request.header("x") === null) {
    return context.text("a");
  } else if (context.request.header("y") === null) {
    return context.text("b");
  }
});`, "this handler can end without a return"},
		{"switch không default", `return router().get((context) => {
  switch (context.request.header("x")) {
    case "a": return context.text("a");
  }
});`, "this handler can end without a return"},
		{"switch có break ra ngoài", `return router().get((context) => {
  switch (context.request.header("x")) {
    case "a": if (context.request.header("y") === null) { break; }
    default: return context.text("b");
  }
});`, "this handler can end without a return"},
		{"switch mà case cuối không return", `return router().get((context) => {
  switch (context.request.header("x")) {
    default: return context.text("b");
    case "a": context.text("a");
  }
});`, "this handler can end without a return"},
		{"một case trả next", `return router().get((context) => {
  switch (context.request.header("x")) {
    case "a": return context.next();
    default: return context.text("b");
  }
});`, "a handler does not return context.next()"},
		{"chỗ của lỗi", "return router().get((context) => context.next());", "router.work:19:34: a handler does not return"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := load(one(t, tc.body)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error with %q", err, tc.want)
			}
		})
	}
}

// TestRouterCheckSwitch: một switch có default mà mọi đường đều tới một return là một return; break sau return, và break
// của một vòng lặp trong nó, không tính.
func TestRouterCheckSwitch(t *testing.T) {
	if err := load(one(t, `return router().get((context) => {
  switch (context.request.header("x")) {
    case "a":
    case "b": return context.text("ab"); break;
    default: context.request.header("y");
    case "c": { for (const x of [1]) { break; } return context.text("c"); }
  }
});`)); err != nil {
		t.Fatal(err)
	}
}

// TestRouterDestructuredContext: guard và handler nhận context bằng { … }; bộ đọc lúc nạp vẫn đếm một tham số.
func TestRouterDestructuredContext(t *testing.T) {
	s := one(t, `return router()
  .guard(({ request, status, next }) => {
    if (request.header("x-stop") !== null) {
      return status(403).error("stopped");
    }
    return next();
  })
  .get(({ request, json }) => json({ path: request.path }));`)
	if err := load(s); err != nil {
		t.Fatal(err)
	}
	if w := fetch(t, s, "GET", "/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"path":"/"`) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
	if w := fetch(t, s, "GET", "/", map[string]string{"x-stop": "1"}); w.Code != 403 {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

// TestRouterCheckPasses: hàm đúng không bao giờ bị từ chối; thứ engine không hiểu chắc (gọi một hàm khác, trả một biến)
// để lúc chạy kiểm, và lúc chạy vẫn bắt nó.
func TestRouterCheckPasses(t *testing.T) {
	s := one(t, `const answer = (context) => context.text("helper");
const wrong = (context) => context.next();
return router()
  .guard((context) => {
    if (context.request.header("x-stop") !== null) {
      return context.status(403).error("stopped");
    } else {
      return context.next();
    }
  })
  .get((context) => answer(context))
  .post((context) => {
    const later = () => context.next();
    for (const x of [1, 2]) {
      if (x === 2) {
        return context.text("two");
      }
    }
    return context.text("none");
  })
  .put((context) => {
    const reply = context.text("variable");
    return reply;
  })
  .delete((context) => wrong(context))
  .finally((context) => 1);`)
	expect(t, s, "GET", "/", 200)
	expect(t, s, "POST", "/", 200)
	expect(t, s, "PUT", "/", 200)
	expect(t, s, "DELETE", "/", 500)
	if w := fetch(t, s, "GET", "/", map[string]string{"x-stop": "1"}); w.Code != 403 {
		t.Errorf("GET / with x-stop: got %d, want 403", w.Code)
	}
}

// TestRouterReadOnly: một handler gọi .put(…) hay .guard(…) trên router của thư mục lúc request là lỗi (500): router đã
// nạp chỉ đọc; không gì viết muộn được ghi.
func TestRouterReadOnly(t *testing.T) {
	s := one(t, `const shop = router();
return shop
  .post(pass, text)
  .get((context) => {
    shop.put(text);
    return context.text("ok");
  })
  .delete((context) => {
    shop.guard(refuse);
    return context.text("ok");
  });`)
	expect(t, s, "GET", "/", 500)
	expect(t, s, "DELETE", "/", 500)
	expect(t, s, "PUT", "/", 405)
	expect(t, s, "POST", "/", 200)
}

// TestRouterHeader: request.header(name) tìm header không phân biệt hoa thường, như Go: tên viết thường, viết hoa, lẫn
// lộn; tên có ký tự khác chữ, số, "-" đi đường của Go; không có là null; Host đọc từ request.
func TestRouterHeader(t *testing.T) {
	s := one(t, `return router().get((context) => context.text(JSON.stringify([
  context.request.header("x-user"),
  context.request.header("X-USER"),
  context.request.header("x-User"),
  context.request.header("x_odd"),
  context.request.header("x-none"),
  context.request.header("host")
]))).post((context) => context.json({ ok: true }));`)
	w := fetch(t, s, "GET", "/", map[string]string{"X-User": "an", "X_odd": "odd"})
	if want := `["an","an","an","odd",null,"example.com"]`; w.Body.String() != want {
		t.Fatalf("got %s, want %s", w.Body.String(), want)
	}
	// header của response: dựng một lần, mọi response dùng chung
	for _, tc := range []struct{ method, body, kind string }{
		{"GET", `["an","an","an","odd",null,"example.com"]`, "text/plain; charset=utf-8"},
		{"POST", `{"ok":true}`, "application/json; charset=utf-8"},
	} {
		w := fetch(t, s, tc.method, "/", map[string]string{"X-User": "an", "X_odd": "odd"})
		if w.Body.String() != tc.body || w.Header().Get("Content-Type") != tc.kind || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s /: got %q Content-Type %q X-Content-Type-Options %q, want %q %q nosniff", tc.method, w.Body.String(),
				w.Header().Get("Content-Type"), w.Header().Get("X-Content-Type-Options"), tc.body, tc.kind)
		}
	}
}

// TestRouterPool: Context được dùng lại qua pool; request sau không thấy gì của request trước: không khoá một guard đã
// đặt, không câu trả lời, không mã.
func TestRouterPool(t *testing.T) {
	s := one(t, `return router()
  .guard((context) => context.request.header("x-user") === null ? context.next() : context.next({ who: context.request.header("x-user") }))
  .get((context) => context.request.header("x-user") === null ? context.text("nobody") : context.status(201).text(context.request.who));`)
	for i := 0; i < 3; i++ {
		if w := fetch(t, s, "GET", "/", map[string]string{"x-user": "an"}); w.Code != 201 || w.Body.String() != "an" {
			t.Fatalf("with a user: got %d %q, want 201 \"an\"", w.Code, w.Body.String())
		}
		if w := fetch(t, s, "GET", "/", nil); w.Code != 200 || w.Body.String() != "nobody" {
			t.Fatalf("after a request with a user: got %d %q, want 200 \"nobody\"", w.Code, w.Body.String())
		}
	}
}

// TestRouterRouteFrozen: các hàm của một route được đóng băng cùng router của thư mục, cách viết nào cũng vậy: một guard
// của route ghi vào biến nó bắt lúc request là lỗi (500), như mọi hàm của router.work.
func TestRouterRouteFrozen(t *testing.T) {
	s := one(t, `let count = 0;
return router()
  .post((context) => {
    count = count + 1;
    return context.next();
  }, text)
  .put({ guard: (context) => {
    count = count + 1;
    return context.next();
  }, handle: text });`)
	expect(t, s, "POST", "/", 500)
	expect(t, s, "PUT", "/", 500)
}
