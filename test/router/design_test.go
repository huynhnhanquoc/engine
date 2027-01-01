package router_test

import (
	"regexp"
	"strings"
	"testing"
)

const page = `import { router } from "router"; return router().get((context) => context.view({}));`

// design.work đi xuống mọi thư mục dưới nó; thư mục sâu hơn chỉ viết thứ khác. CSS của trang nằm ngoài mọi guard.
func TestDesignGoesDownTheTree(t *testing.T) {
	s := site(t, map[string]string{
		"router.work":   `import { router } from "router"; return router().guard((context) => context.query("in") ? context.next() : context.error("no")).get((context) => context.view({}));`,
		"design.work":   `import { design } from "design"; return design({ colors: { brand: "#f5225f", canvas: { light: "#ffffff", dark: "#111111" }, chart: "#0a7" }, fonts: { body: "Outfit" }, appearance: "light" });`,
		"content.ui":    `<content color="chart">a</content>`,
		"a/router.work": page,
		"a/content.ui":  `<content>a</content>`,
		"b/router.work": page,
		"b/design.work": `import { design } from "design"; return design({ colors: { brand: "#2563eb" } });`,
		"b/content.ui":  `<content>a</content>`,
	})
	link := regexp.MustCompile(`href="(/_kitwork/site\.[^"]+)"`)
	css := func(path string) (string, string) {
		found := link.FindStringSubmatch(fetch(t, s, "GET", path+"?in=1", nil).Body.String())
		if found == nil {
			t.Fatalf("%s has no stylesheet", path)
		}
		w := fetch(t, s, "GET", found[1], nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/css; charset=utf-8" || w.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("%s: %d %v", found[1], w.Code, w.Header())
		}
		return found[1], w.Body.String()
	}
	root, text := css("/")
	if below, _ := css("/a"); below != root {
		t.Error("a folder that writes no design has its own stylesheet")
	}
	_, own := css("/b")
	for _, c := range []struct{ css, want string }{
		{text, "--brand:light-dark(#f5225f,"}, {own, "--brand:light-dark(#2563eb,"}, {own, "--canvas:light-dark(#ffffff,#111111)"},
		{own, "--kitwork-body:'Outfit',"}, {own, ":root{color-scheme:light;"},
	} {
		if !strings.Contains(c.css, c.want) {
			t.Errorf("no %s", c.want)
		}
	}
	if w := fetch(t, s, "HEAD", root, nil); w.Code != 200 || w.Body.Len() != 0 {
		t.Errorf("HEAD: %d %d bytes", w.Code, w.Body.Len())
	}
	for path, want := range map[string]int{"/_kitwork/site.0.css": 404, "/a" + root + "?in=1": 404, "/_kitwork/": 404, "/a": 403} {
		if w := fetch(t, s, "GET", path, nil); w.Code != want {
			t.Errorf("%s: %d, want %d", path, w.Code, want)
		}
	}
	if w := fetch(t, s, "POST", root, nil); w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: %d %v", w.Code, w.Header())
	}
}

func TestDesignErrors(t *testing.T) {
	for _, c := range []struct{ design, want string }{
		{`design({ color: {} })`, `design has no key "color"`},
		{`design()`, "takes one object"},
		{`design({ colors: [] })`, "design.colors takes an object"},
		{`design({ colors: { brand: 1 } })`, "design.colors.brand takes a string, got number"},
		{`design({ colors: { brand: { light: "#fff" } } })`, "takes both { light, dark }"},
		{`design({ colors: { brand: { light: "#fff", night: "#000" } } })`, `design.colors.brand has no key "night"`},
		{`design({ colors: { brand: "tomat" } })`, "design.colors: brand is \"tomat\": a color is #rgb or #rrggbb"},
		{`design({ fonts: { body: "Arial" } })`, "the engine carries"},
		{`design({ fonts: { title: "Outfit" } })`, `design.fonts has no key "title"`},
		{`design({ appearance: "night" })`, "one of system, light, dark"},
		{`design({ gradients: { a: { stops: "brand" } } })`, "design.gradients.a.stops takes a list"},
		{`design({ gradients: { a: { stops: [{ color: "brand", at: "0" }] } } })`, "design.gradients.a.stops[0].at takes a number"},
		{`design({ gradients: { a: { type: "linear", direction: "to-right", stops: [{ color: "brand" }, { color: "ink", at: 1 }] } } })`, "design.gradients: a: the stops stand from 0 to 100"},
		{`design({ highlight: { keyword: { light: "#fff" } } })`, "design.highlight.keyword takes both { light, dark }"},
		{`1`, "must return the design of the folder"},
	} {
		s := site(t, map[string]string{"router.work": page, "content.ui": `<content>a</content>`, "design.work": `import { design } from "design"; const d = design; return ` + c.design + `;`})
		if _, _, message := outcome(t, s, "GET", "/"); !strings.Contains(message, c.want) {
			t.Errorf("%s: got %q, want %s", c.design, message, c.want)
		}
	}
	s := site(t, map[string]string{"router.work": page, "content.ui": `<content color="chart">a</content>`})
	if _, _, message := outcome(t, s, "GET", "/"); !strings.Contains(message, "there is no color chart here: brand, brand.on,") {
		t.Errorf("got %q", message)
	}
}
