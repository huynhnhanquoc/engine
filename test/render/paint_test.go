package render_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/highlight"
	"github.com/huynhnhanquoc/engine/render/html"
)

// night là một design có nền tối, để thấy cả hai nền.
func night(t *testing.T) *render.Design {
	return with(t, render.Kit, render.Layer{
		Colors: map[string]render.Tone{"canvas": {Light: "#ffffff", Dark: "#000000"}, "tomato": {Light: "#112233", Dark: "#445566"}, "ocean": {Light: "#0000aa", Dark: "#aaaaff"}},
		Gradients: map[string]render.Gradient{
			"hero": {Type: "linear", Direction: "to-bottom-left", Stops: []render.Stop{{Shade: render.Shade{Color: "white/50"}}, {Shade: render.Shade{Tone: render.Tone{Light: "#f00", Dark: "#0f0"}}, At: 62.5}}},
			"glow": {Type: "conic", Stops: []render.Stop{{Shade: render.Shade{Color: "red"}}, {Shade: render.Shade{Color: "blue"}, At: 100}}},
		},
		Highlight: map[string]render.Shade{"keyword": {Color: "tomato-50"}, "string": {Tone: render.Tone{Light: "#010203", Dark: "#040506"}}},
	})
}

// Màu có tên, dải màu, kính, hình, code: phần của body và phần CSS riêng của trang.
func TestPaint(t *testing.T) {
	for _, c := range []struct{ name, text, given, body, css string }{
		{"a named color is written as it is", `<text color="cerulean">a</text>`, `{}`, `<p class="color-cerulean">a</p>`, ".color-cerulean{color:#007ba7}\n"},
		{"lighter, and a color of the design wins its name", `<text color="tomato-100">a</text><text color="red/50">a</text>`, `{}`, ``,
			".color-red\\/50{color:color-mix(in srgb,#ff0000 50%,transparent)}\n.color-tomato-100{color:color-mix(in oklab,var(--tomato) 0%,var(--canvas))}\n"},
		{"a gradient of the design, mirrored from right to left", `<box background="hero">a</box>`, `{}`, `<div class="flex-column background-hero">a</div>`,
			".background-hero{background-image:linear-gradient(to bottom left,#ffffff80 0%,light-dark(#ff0000,#00ff00) 62.5%)}\n.background-hero:where(:dir(rtl)){background-image:linear-gradient(to bottom right,"},
		{"the design's wins over the engine's", `<box background="glow" />`, `{}`, ``, ".background-glow{background-image:conic-gradient(at center,#ff0000 0%,#0000ff 100%)}\n"},
		{"a color of the design wins over the engine's gradient", `<box background="ocean" />`, `{}`, ``, ".background-ocean{background-color:var(--ocean)}\n"},
		{"lighter keeps how much shows", `<box background="hero-100" />`, `{}`, ``, "(to bottom left,light-dark(#ffffff80,#00000080) 0%,light-dark(#ffffff,#000000) 62.5%)"},
		{"in the letters, over a solid color, and under one", `<text color="magma" hover:color="ink"><text color="ink">a</text></text>`, `{}`, `<p class="color-magma hover:color-ink"><span class="color-ink">a</span></p>`,
			".color-ink{color:var(--ink);-webkit-text-fill-color:currentcolor}\n.color-magma{color:#dc143c;background-image:linear-gradient(to right,#dc143c 0%,#be5103 100%);-webkit-background-clip:text;background-clip:text;-webkit-text-fill-color:transparent}\n"},
		{"the first color that shows", `<text color="star-wine">a</text>`, `{}`, ``, ".color-star-wine{color:#b465da;"},
		{"a solid background covers a gradient", `<box background="night" hover:background="ink" />`, `{}`, ``, ".hover\\:background-ink:where(:hover){background-color:var(--ink);background-image:none}"},
		{"a gradient of an icon", `<icon value="x" color="magma" />`, `{}`, `<i class="icon-x color-magma" aria-hidden="true"></i>`, ".color-magma:where(i){-webkit-background-clip:border-box;background-clip:border-box}"},
		{"glass of its own background, whatever that shows", `<box background="brand+15/80" material="glass/30">a</box><box background="brand+15/80">b</box>`, `{}`, `<div class="flex-column background-brand+15/80 material-glass/30">a</div><div class="flex-column background-brand+15/80">b</div>`,
			".background-brand\\+15\\/80:where([class*=material-]){--kitwork-written:color-mix(in srgb,light-dark(#"},
		{"glass alone", `<box material="glass" medium:material="none">a</box>`, `{}`, ``,
			".material-glass{background-color:color-mix(in srgb,var(--kitwork-glass,var(--paper)) 75%,transparent);-webkit-backdrop-filter:blur(12px) saturate(180%);backdrop-filter:blur(12px) saturate(180%)}\n"},
		{"thick glass", `<box material="glass/95" /><box material="glass/60" /><box material="glass/70" />`, `{}`, ``, "70%,transparent);-webkit-backdrop-filter:blur(11px)"},
		{"the color of glass", `<box background="paper/80" material="glass" />`, `{}`, ``, "80%,transparent);--kitwork-glass:var(--paper)}\n"},
		{"an icon, once in the style", `<icon value="x" /><icon value="x" alt="Đóng" />`, `{}`, `<i class="icon-x" aria-hidden="true"></i><i class="icon-x" aria-label="Đóng" role="img"></i>`,
			`.icon-x{--kitwork-icon:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%23000' stroke-width='1.75' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M18 6l-12 12'/%3E%3Cpath d='M6 6l12 12'/%3E%3C/svg%3E")}`},
		{"an icon the data names", `<icon for="x of list" value="{{ x }}" />`, `{ list: ["nope\"", "point-fill"] }`,
			`<i aria-hidden="true"></i><i style="--kitwork-icon:url(&#34;data:image/svg+xml,%3Csvg xmlns=&#39;http://www.w3.org/2000/svg&#39; viewBox=&#39;0 0 24 24&#39; fill=&#39;%23000&#39;%3E%3Cpath d=&#39;M12 7a5 5 0 1 1 -4.995 5.217l-.005 -.217l.005 -.217a5 5 0 0 1 4.995 -4.783z&#39;/%3E%3C/svg%3E&#34;)" aria-hidden="true"></i>`, ``},
		{"code, and only the kinds it shows", "<code language=\"work\">\n\t  const a = \"1<2\"; // c\n</code>", `{}`,
			`<pre><code><span class="code-keyword">const</span> a <span class="code-operator">=</span> <span class="code-string">&#34;1&lt;2&#34;</span><span class="code-punctuation">;</span> <span class="code-comment">// c</span></code></pre>`,
			".code-comment{color:light-dark(#4d6076,#66819e);font-style:italic}"},
		{"code of the data", `<text><code language="{{ l }}">{ "a": {{ v }} }</code></text>`, `{ l: "json", v: "\"<1>\"" }`,
			`<p><code><span class="code-punctuation">{</span> <span class="code-property">&#34;a&#34;</span><span class="code-punctuation">:</span> <span class="code-string">&#34;&lt;1&gt;&#34;</span> <span class="code-punctuation">}</span></code></p>`, ".code-tag{"},
		{"a language nobody knows", `<text><code language="{{ l }}">a = "<1>"</code></text>`, `{ l: "cobol" }`, `<p><code>a = &#34;&lt;1&gt;&#34;</code></p>`, ``},
		{"the colors of code a design writes", `<code language="work">const a = ""</code>`, `{}`, ``, ".code-string{color:light-dark(#010203,#040506)}\n"},
	} {
		tree, err := render.Compile("content.ui", "<content>"+c.text+"</content>", night(t))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		css, body := document(t, html.New(tree, files), c.given)
		body = strings.TrimSuffix(strings.TrimPrefix(body, `<body><main class="flex-column">`), "</main></body>")
		if c.body != "" && body != c.body || !strings.Contains(css, c.css) {
			t.Errorf("%s:\n got %s\nwant %s\n got %s\nwant %s", c.name, body, c.body, css, c.css)
		}
	}
}

// Dải màu sau cả trang là một lớp riêng; một màu thì ở trên chính <body>.
func TestBackdrop(t *testing.T) {
	for view, want := range map[string]string{
		`<view background="cirrus-70" medium:background="paper" gap="1">`: `<body class="flex-column gap-1"><div class="backdrop background-cirrus-70 medium:background-paper" aria-hidden="true"></div>`,
		`<view background="{{ a ? 'cirrus' : 'ink' }}">`:                  `<body class="flex-column"><div class="backdrop background-cirrus" aria-hidden="true"></div>`,
		`<view background="paper">`:                                       `<body class="flex-column background-paper"><main`,
	} {
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, "view.ui"), []byte(view+`<content /></view>`), 0o644)
		os.WriteFile(filepath.Join(root, "content.ui"), []byte(`<content>a</content>`), 0o644)
		page, err := html.Open(root, root, render.Kit, files)
		if err != nil {
			t.Fatal(err)
		}
		if _, got := document(t, page, `{ a: true }`); !strings.HasPrefix(got, want) {
			t.Errorf("%s:\n got %s\nwant %s", view, got, want)
		}
	}
}

func TestPaintErrors(t *testing.T) {
	for text, want := range map[string]string{
		`<box background="cirus" />`:                        `there is no color cirus: did you mean cirrus?`,
		`<text color="tomatto">a</text>`:                    `did you mean tomato?`,
		`<text color="tomato-50">a</text>`:                  `tomato is the same on every page, and has no step`,
		`<box border="glow" />`:                             `glow is a gradient: it paints a background or a color`,
		`<box border="cirus" />`:                            `there is no color cirus here: brand,`,
		`<box background="glow/50" />`:                      `it is lighter with glow-50, and has no /`,
		`<box background="{{ a ? 'glow/50' : 'nope' }}" />`: ``,
		`<box material="glass/5" />`:                        `none, glass, or how much its color covers: glass/30`,
		`<icon value="arrow-rigth" />`:                      `content.ui:1:23: value="arrow-rigth": the engine has no such icon: did you mean arrow-right`,
		`<icon value="" />`:                                 `no such icon`,
		`<code language="javasript">a</code>`:               `did you mean javascript?`,
		`<code language="js">a</code>`:                      `one of bash, css, html, javascript`,
	} {
		_, err := render.Compile("content.ui", "<content>"+text+"</content>", render.Kit)
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %s", text, err, want)
		}
	}
}

func TestGradientErrors(t *testing.T) {
	stops := []render.Stop{{Shade: render.Shade{Color: "brand"}}, {Shade: render.Shade{Color: "ink"}, At: 100}}
	for _, c := range []struct {
		name string
		g    render.Gradient
		want string
	}{
		{"hero-2", render.Gradient{Type: "linear", Direction: "to-top", Stops: stops}, "is not a name for a gradient"},
		{"hero.a", render.Gradient{Type: "linear", Direction: "to-top", Stops: stops}, "is not a name for a gradient"},
		{"ink", render.Gradient{Type: "linear", Direction: "to-top", Stops: stops}, "ink is a color of this design"},
		{"a", render.Gradient{Stops: stops}, "one of linear, radial, conic"},
		{"a", render.Gradient{Type: "linear", Direction: "top", Stops: stops}, "takes a direction: to-top,"},
		{"a", render.Gradient{Type: "linear", Direction: "to-top", Position: "top", Stops: stops}, "takes a direction"},
		{"a", render.Gradient{Type: "radial", Position: "middle", Stops: stops}, "a radial one takes a position: center,"},
		{"a", render.Gradient{Type: "radial", Stops: stops[:1]}, "two stops or more"},
		{"a", render.Gradient{Type: "radial", Stops: []render.Stop{stops[1], stops[0]}}, "in that order"},
		{"a", render.Gradient{Type: "radial", Stops: []render.Stop{stops[0], {Shade: render.Shade{Color: "brnd"}, At: 1}}}, "did you mean brand?"},
		{"a", render.Gradient{Type: "radial", Stops: []render.Stop{stops[0], {Shade: render.Shade{Tone: render.Tone{Light: "#12"}}, At: 1}}}, "#rgb or #rrggbb"},
	} {
		if _, err := render.Kit.With(render.Layer{Gradients: map[string]render.Gradient{c.name: c.g}}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %v: got %v, want %s", c.name, c.g, err, c.want)
		}
	}
	if _, err := render.Kit.With(render.Layer{Highlight: map[string]render.Shade{"word": {Color: "ink"}}}); err == nil || !strings.Contains(err.Error(), `code has no "word"`) {
		t.Errorf("got %v", err)
	}
}

// Thư mục dưới có màu, dải màu và màu code của thư mục trên; một dải gọi tên brand thì theo brand của thư mục đang vẽ.
func TestPaintGoesDown(t *testing.T) {
	above := with(t, render.Kit, render.Layer{
		Gradients: map[string]render.Gradient{"hero": {Type: "radial", Stops: []render.Stop{{Shade: render.Shade{Color: "brand"}}, {Shade: render.Shade{Color: "ink"}, At: 100}}}},
		Highlight: map[string]render.Shade{"tag": {Color: "brand"}},
	})
	below := with(t, above, render.Layer{Colors: map[string]render.Tone{"brand": {Light: "cerulean"}},
		Gradients: map[string]render.Gradient{"low": {Type: "radial", Stops: []render.Stop{{Shade: render.Shade{Color: "ink"}}, {Shade: render.Shade{Color: "ink"}, At: 9}}}}})
	for design, want := range map[*render.Design]string{above: "#635bff", below: "#007ba7"} {
		g, found := design.Gradient(render.Color{Name: "hero"})
		if !found || g.Stops[0].Tone.Light != want || design.Highlight("tag").Tone.Light != want {
			t.Errorf("got %v %v, want %s", g, design.Highlight("tag"), want)
		}
	}
	if _, found := above.Gradient(render.Color{Name: "low"}); found {
		t.Error("a design changed the one above it")
	}
}

// Mọi thứ engine mang theo đều đọc được: tên gọi được trong .ui, màu tính ra được, và mỗi loại chữ của code có màu.
func TestCarried(t *testing.T) {
	read := func(file string, min int) [][]string {
		text, err := os.ReadFile("../../render/data/" + file)
		if err != nil {
			t.Fatal(err)
		}
		var list [][]string
		for line := range strings.Lines(string(text)) {
			list = append(list, strings.Fields(line))
		}
		if len(list) < min {
			t.Errorf("%s: only %d", file, len(list))
		}
		return list
	}
	for _, words := range read("colors.txt", 340) {
		c, ok := render.ParseColor(words[0])
		if tone := render.Kit.Paint(c); !ok || c.Name != words[0] || tone.Light != words[1] || len(words[1]) != 7 {
			t.Errorf("%v: %v", words, tone)
		}
	}
	dark := with(t, render.Kit, render.Layer{Appearance: "dark"})
	for _, words := range read("gradients.txt", 200) {
		c, ok := render.ParseColor(words[0])
		g, found := dark.Gradient(c)
		if !ok || c.Step != 0 || !found || len(g.Stops) != (len(words)-3)/2 {
			t.Errorf("%v: %v", words, g)
		}
		for _, stop := range g.Stops {
			if len(stop.Tone.Light) != 7 || len(stop.Tone.Dark) != 7 {
				t.Errorf("%v: %v", words, stop)
			}
		}
	}
	for _, words := range read("icons.txt", 6000) {
		if svg, found := render.Icon(words[0]); !found || !strings.HasSuffix(svg, "/></svg>") || strings.Contains(svg, "currentColor") {
			t.Errorf("%s: %s", words[0], svg)
		}
	}
	for _, kind := range highlight.Kinds()[1:] {
		if !strings.Contains(" "+strings.Join(render.Kinds(), " ")+" ", " "+kind.String()+" ") {
			t.Errorf("code has no color for %s", kind)
		}
	}
}
