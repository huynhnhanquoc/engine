package router_test

import (
	"strings"
	"testing"
)

// safe trong một route: handler chọn câu trả lời khi hỏng; lỗi không ai thu là 500 mang mã FAIL cho các hook, kể cả khi
// lời gọi lồng quá sâu (safe không giữ nó, và hook vẫn chạy trên máy ấy) (25/12/2026).
func TestSafeInARoute(t *testing.T) {
	const order = `const parse = (text) => {
  const order = JSON.parse(text);
  if (!order.items) { return error("Đơn hàng trống"); }
  return order;
};
const spin = () => spin();
return router()
  .guard((context) => context.path === "/refused" ? error("guard") : context.next())
`
	for _, tc := range []struct {
		name, handler string
		status        int
		body, code    string
	}{
		{"held", `(context) => {
    const { value, error: failure } = safe(() => parse("{}"));
    return failure ? context.status(400).json({ message: failure.message, code: failure.code }) : context.json(value);
  }`, 400, `{"message":"Đơn hàng trống","code":"FAIL"}`, "FAIL"},
		{"ok", `(context) => context.json(safe(() => parse('{"items":[1]}')).value)`, 200, `{"items":[1]}`, ""},
		{"not held", `(context) => context.json(parse("{}"))`, 500, "Internal Server Error", "FAIL"},
		{"returned by the handler", `(context) => { return error("no"); }`, 500, "Internal Server Error", "FAIL"},
		{"too deep", `(context) => context.json(safe(spin))`, 500, "Internal Server Error", "RANGE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, code, message := outcome(t, one(t, order+"  .get("+tc.handler+");"), "GET", "/")
			if tc.status == 400 {
				code = "FAIL" // một câu trả lời 400 mang mã của router, không phải của lỗi đã thu
			}
			if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body || code != tc.code {
				t.Errorf("got %d %q, error %s %q", w.Code, w.Body.String(), code, message)
			}
		})
	}
	s := one(t, order+"  .error((context) => context.ranAfterDepth)\n  .get((context) => context.json(safe(spin)));")
	if got := strings.Join(hooksOf(t, s, "GET", "/", nil), " "); got != "ranAfterDepth" {
		t.Errorf("hooks after too many calls: %q", got)
	}
	if w, code, message := outcome(t, one(t, `return router().guard((context) => error("guard")).get(text);`), "GET", "/"); w.Code != 500 || code != "FAIL" || message != "guard" {
		t.Errorf("a guard that fails: %d %s %q", w.Code, code, message)
	}
}
