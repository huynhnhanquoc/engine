package render_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

func with(t *testing.T, above *render.Design, layer render.Layer) *render.Design {
	t.Helper()
	d, err := above.With(layer)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func tone(d *render.Design, name string) render.Tone { return d.Paint(render.Color{Name: name}) }

// Màu gộp theo từng tên; nền tối của một màu là của người viết, không viết thì engine tính.
func TestDesign(t *testing.T) {
	site := with(t, render.Kit, render.Layer{Body: "Outfit", Colors: map[string]render.Tone{
		"brand": {Light: "#F25"}, "canvas": {Light: "#f6f9fc", Dark: "#16161e"}, "brand.on": {Light: "#eeeeee"}, "chart.muted": {Light: "#123456"},
	}})
	below := with(t, site, render.Layer{Appearance: "dark", Colors: map[string]render.Tone{"brand": {Light: "#ffee00"}}})
	for _, c := range []struct {
		design *render.Design
		name   string
		want   render.Tone
	}{
		{render.Kit, "ink", render.Tone{Light: "#0a2540"}},                    // không có nền tối thì không tính
		{render.Kit, "warning.on", render.Tone{Light: "#1e1406"}},             // trắng không đọc được trên warning
		{site, "ink", render.Tone{Light: "#0a2540", Dark: "#a7d1ff"}},         // chữ sáng lên
		{site, "paper", render.Tone{Light: "#ffffff", Dark: "#102336"}},       // nền mang tông của mực
		{site, "canvas", render.Tone{Light: "#f6f9fc", Dark: "#16161e"}},      // như người viết
		{site, "success", render.Tone{Light: "#2f9e63", Dark: "#69b485"}},     // giữ tông
		{site, "chart.muted", render.Tone{Light: "#123456", Dark: "#123456"}}, // không luật nào nói về nó
		{site, "white", render.Tone{Light: "#ffffff", Dark: "#ffffff"}},       //
		{site, "brand.on", render.Tone{Light: "#eeeeee", Dark: "#eeeeee"}},    //
		{below, "canvas", render.Tone{Light: "#f6f9fc", Dark: "#16161e"}},     // của thư mục trên
		{below, "brand.on", render.Tone{Light: "#191700", Dark: "#181704"}},   // tính lại cho brand mới
	} {
		if got := tone(c.design, c.name); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if below.Body != "Outfit" || below.Code != render.Kit.Code || render.Kit.Body == "Outfit" || render.Kit.Dark() || !site.Dark() {
		t.Errorf("fonts and grounds: %+v", below)
	}
	if d := with(t, render.Kit, render.Layer{Appearance: "dark"}); !d.Dark() || tone(d, "canvas").Dark == "" {
		t.Error("appearance dark has a dark page of its own")
	}
	// chữ của badge: trên nền tối là chính màu ấy
	if got := site.Readable("warning", 15, render.Color{Name: "warning", Step: -85}); got != (render.Tone{Light: "#8c5c00", Dark: "#daa965"}) {
		t.Errorf("readable: %v", got)
	}
	// một màu nhạt không làm viền được
	if got, ink := below.Focus(), tone(below, "ink"); got.Light != ink.Light || got.Dark == ink.Dark {
		t.Errorf("focus: %v", got)
	}
}

func TestDesignErrors(t *testing.T) {
	color := func(name, light, dark string) render.Layer {
		return render.Layer{Colors: map[string]render.Tone{name: {Light: light, Dark: dark}}}
	}
	for _, c := range []struct {
		layer render.Layer
		want  string
	}{
		{color("chart-2", "#fff", ""), `"chart-2" is not a name`}, // chart nhạt đi 2%
		{color("none", "#fff", ""), "is not a name"},
		{color("Brand", "#fff", ""), "is not a name"},
		{color("kitwork-focus", "#fff", ""), "is not a name"},
		{color("white", "#eee", ""), "the same on every page"},
		{color("brand", "red;}", ""), "#rgb or #rrggbb"},
		{color("brand", "", "#fff"), "#rgb or #rrggbb"},
		{color("brand", "#fff", "#ff"), "#rgb or #rrggbb"},
		{render.Layer{Body: "Comic Sans"}, "the engine carries Outfit,"},
		{render.Layer{Appearance: "night"}, "one of system, light, dark"},
	} {
		if _, err := render.Kit.With(c.layer); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want %s", c.layer, err, c.want)
		}
	}
}

// Trang gọi hai file CSS; file chung mang phông, màu và nền.
func TestSiteStyle(t *testing.T) {
	site := func(d *render.Design) (css, head string, files *html.Files) {
		tree, err := render.Compile("content.ui", `<content><badge color="warning">a</badge><text color="chart+20">b</text></content>`, with(t, d, render.Layer{Colors: map[string]render.Tone{"chart": {Light: "#0a7"}}}))
		if err != nil {
			t.Fatal(err)
		}
		files = &html.Files{}
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
		defer m.Release()
		out, failure := html.New(tree, files).Draw(m, data(t, `{}`), html.Head{})
		if failure.IsInvalid() {
			t.Fatal(failure.Error())
		}
		head = string(out)
		_, path, _ := strings.Cut(head, `<link rel="stylesheet" href="`)
		path, rest, _ := strings.Cut(path, `"`)
		file, found := files.Find(path)
		if !found || !strings.HasPrefix(path, "/_kitwork/site.") || file.Type != "text/css; charset=utf-8" {
			t.Fatalf("no file at %q", path)
		}
		_, own, _ := strings.Cut(rest, `href="`)
		own, _, _ = strings.Cut(own, `"`)
		page, _ := files.Find(own)
		return string(file.Content) + string(page.Content), head, files
	}
	has := func(css string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(css, want) {
				t.Errorf("no %s", want)
			}
		}
	}
	light, head, files := site(render.Kit)
	has(light, ":root{color-scheme:light;", "--brand:#635bff;", "--brand_on:#ffffff", "--kitwork-body:'Google Sans Flex',", "@layer reboot,elements,page,show;")
	if strings.Contains(light, "light-dark(") || strings.Contains(light, "@media print{:root") {
		t.Error("a page with no dark ground speaks of one")
	}
	_, font, _ := strings.Cut(head, `<link rel="preload" href="`)
	font, _, _ = strings.Cut(font, `"`)
	has(light, "src:url("+font+") format('woff2');unicode-range:U+0000-00FF,")
	if file, found := files.Find(font); !found || file.Type != "font/woff2" || string(file.Content[:4]) != "wOF2" {
		t.Errorf("no font at %q", font)
	}

	pair := render.Layer{Body: "Fira Code", Code: "Fira Code", Colors: map[string]render.Tone{"canvas": {Light: "#ffffff", Dark: "#101010"}}}
	system, _, _ := site(with(t, render.Kit, pair))
	has(system, ":root{color-scheme:light dark;", "--canvas:light-dark(#ffffff,#101010)", "@media print{:root:root{color-scheme:light}}", "--brand:light-dark(#635bff,",
		".color-warning:where(.badge){--kitwork-tint:color-mix(in oklab,var(--warning) 15%,var(--canvas));color:light-dark(#", ".color-chart\\+20{color:light-dark(#")
	if n := strings.Count(system, "@font-face"); n != 2 {
		t.Errorf("one family for both roles: %d faces", n)
	}
	for appearance, scheme := range map[string]string{"light": "light", "dark": "dark"} {
		pair.Appearance = appearance
		css, _, _ := site(with(t, render.Kit, pair))
		has(css, ":root{color-scheme:"+scheme+";", "light-dark(")
	}
}
