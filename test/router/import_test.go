package router_test

import "testing"

// router.work import một file của site (01/01/2027): guard dùng chung viết một lần, mỗi thư mục lấy nó bằng đường tính từ
// chính thư mục ấy, tới gốc của site.
func TestRouterImportsAFileOfTheSite(t *testing.T) {
	s := site(t, map[string]string{
		"_shared/guards.work": `export const signedIn = (context) => {
  if (!context.request.header("x-user")) { return context.status(401).error("sign in first"); }
  return context.next();
};
export const text = (context) => context.text("x");
`,
		"router.work":          "import { router } from \"router\";\nimport { text } from \"./_shared/guards.work\";\nreturn router().get(text);",
		"shop/con/router.work": "import { router } from \"router\";\nimport { signedIn, text } from \"../../_shared/guards.work\";\nreturn router().guard(signedIn).get(text);",
		"far/router.work":      "import { router } from \"router\";\nimport { text } from \"../../guards.work\";\nreturn router().get(text);",
	})
	expect(t, s, "GET", "/", 200)
	expect(t, s, "GET", "/shop/con", 401)
	if w := fetch(t, s, "GET", "/shop/con", map[string]string{"x-user": "an"}); w.Code != 200 {
		t.Errorf("signed in: got %d %s", w.Code, w.Body)
	}
	if w := fetch(t, s, "GET", "/_shared/guards.work", nil); w.Code == 200 {
		t.Errorf("the shared file is served: %s", w.Body)
	}
	if w := fetch(t, s, "GET", "/far", nil); w.Code == 200 {
		t.Errorf("a file out of the site was imported: %s", w.Body)
	}
}
