package module_test

import (
	"regexp"
	"strings"
	"testing"
)

// Các site của một tenant import file chung ở thư mục của tenant; không site nào với tới tenant khác hay application
// (01/01/2027).
func TestSitesOfATenantShareFiles(t *testing.T) {
	dir := t.TempDir()
	from := func(path, name string, lines ...string) string {
		return "import { " + name + " } from \"" + path + "\";\n" + routeOf(lines...)
	}
	say := "route.get((context) => context.text(name));"
	writeFiles(t, dir, map[string]string{
		"secret.work":                        `export const name = "application";`,
		"apps/quan/_shared/name.work":        `export const name = "quan";`,
		"apps/quan/_shared/guards.work":      "import { name } from \"./name.work\";\nexport const closed = (context) => context.status(403).error(name + \" is closed\");",
		"apps/quan/_shared/colors.work":      `export const colors = { brand: "#f5225f" };`,
		"apps/quan/a.vn/router.work":         from("../_shared/name.work", "name", say),
		"apps/quan/a.vn/sau/hon/router.work": from("../../../_shared/name.work", "name", say),
		"apps/quan/b.vn/router.work":         from("../_shared/guards.work", "closed", "route.guard(closed).get((context) => context.text(\"in\"));"),
		"apps/quan/b.vn/other/router.work":   from("../../a.vn/words.work", "name", say),
		"apps/quan/a.vn/words.work":          `export const name = "a.vn";`,
		"apps/quan/mau.vn/router.work":       routeOf("route.get((context) => context.view({}));"),
		"apps/quan/mau.vn/content.ui":        `<content color="brand">a</content>`,
		"apps/quan/view.ui":                  `<view>khung của tenant<content /></view>`, // giao diện vẫn là của từng site
		"apps/quan/mau.vn/design.work":       "import { design } from \"design\";\nimport { colors } from \"../_shared/colors.work\";\nreturn design({ colors });",
		"apps/quan/tenant.vn/router.work":    from("../../khac/_shared/name.work", "name", say),
		"apps/quan/goc.vn/router.work":       from("../../../secret.work", "name", say),
		"apps/quan/mauxa.vn/router.work":     routeOf("route.get((context) => context.view({}));"),
		"apps/quan/mauxa.vn/design.work":     "import { design } from \"design\";\nimport { colors } from \"../../khac/_shared/colors.work\";\nreturn design({ colors });",
		"apps/khac/_shared/name.work":        `export const name = "khac";`,
		"apps/khac/_shared/colors.work":      `export const colors = { brand: "#000000" };`,
	})
	base, library := startIn(t, dir, `const web = website()
  .routes((context) => "apps/quan/" + context.request.hostname)`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	outside := "that is outside the folder this code may read"
	for _, c := range []struct {
		host, path string
		status     int
		body, line string
	}{
		{"a.vn", "/", 200, "quan", "ok"},
		{"a.vn", "/sau/hon", 200, "quan", "ok"},
		{"b.vn", "/other", 403, "quan is closed", "quan is closed"},
		{"tenant.vn", "/", 500, "Internal Server Error", outside},
		{"goc.vn", "/", 500, "Internal Server Error", outside},
		{"mauxa.vn", "/", 500, "Internal Server Error", outside},
		{"_shared", "/", 404, "no route for /", "NOT_FOUND"},
		{"_shared", "/name.work", 404, "no route for /name.work", "NOT_FOUND"},
	} {
		status, body, _ := fetch(t, "GET", base+c.path, c.host)
		if line := library.waitLines(t, 1)[0]; status != c.status || body != c.body || !strings.Contains(line, c.line) {
			t.Errorf("%s%s: got %d %q, recorded %q; want %d %q, %q", c.host, c.path, status, body, line, c.status, c.body, c.line)
		}
	}
	_, page, _ := fetch(t, "GET", base+"/", "mau.vn")
	if strings.Contains(page, "khung của tenant") {
		t.Errorf("the page took a frame above its site: %s", page)
	}
	link := regexp.MustCompile(`href="(/_kitwork/site\.[^"]+)"`).FindStringSubmatch(page)
	if link == nil {
		t.Fatalf("the page has no stylesheet: %s", page)
	}
	if _, css, _ := fetch(t, "GET", base+link[1], "mau.vn"); !strings.Contains(css, "#f5225f") {
		t.Error("design.work did not take the color of the tenant")
	}
}
