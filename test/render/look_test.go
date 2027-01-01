package render_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

// document là CSS riêng của trang (page.<hash>.css) và <body> của tài liệu vẽ từ page.
func document(t *testing.T, page *html.Page, given string) (css, body string) {
	t.Helper()
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	out, failure := page.Draw(m, data(t, given), html.Head{})
	if failure.IsInvalid() {
		t.Fatal(failure.Error())
	}
	head, body, _ := strings.Cut(string(out), "</head>\n")
	if path := regexp.MustCompile(`/_kitwork/page\.[^"]+`).FindString(head); path != "" {
		file, _ := files.Find(path)
		css = strings.TrimPrefix(string(file.Content), "@layer page{\n")
	}
	return css, strings.TrimSuffix(body, "\n</html>\n")
}

// files là các file của mọi trang các test ở đây mở.
var files = &html.Files{}

// Mỗi thuộc tính thành một class viết y như trong .ui.
func TestClasses(t *testing.T) {
	for _, c := range []struct{ name, text, given, want string }{
		{"as written", `<content gap="4" medium:padding="6" large+hover:background="brand+15" color="ink/80">a</content>`, `{}`, `<main class="flex-column gap-4 medium:padding-6 large+hover:background-brand+15 color-ink/80">a</main>`},
		{"flex instead of the engine's own, and beside it at a width", `<content flex="row"><box medium:flex="row">a</box></content>`, `{}`, `<main class="flex-row"><div class="flex-column medium:flex-row">a</div></main>`},
		{"a tag that shares its HTML tag, and how each lays out what it holds", `<content><card>a</card><grid columns="2">b</grid><badge>c</badge><link>d</link><link><text if="yes">e</text></link></content>`, `{ yes: true }`,
			`<main class="flex-column"><div class="card flex-column">a</div><div class="grid columns-2">b</div><span class="badge flex-row">c</span><a>d</a><a class="flex-row"><span>e</span></a></main>`},
		{"what a placed child is placed against, through for and if", `<content><box><text for="x of list" if="x" place="top-right">a</text></box></content>`, `{ list: [0, 1] }`,
			`<main class="flex-column"><div class="flex-column place-anchor"><p class="place-top-right">a</p></div></main>`},
		{"a word of the expression, and a word of the palette", `<content><text for="x of list" size="small" color="{{ x.done ? 'ink-30' : x.tone }}">a</text></content>`, `{ list: [{ done: true }, { tone: "info" }, { tone: "\" onclick=\"x" }, { tone: "nope" }] }`,
			`<main class="flex-column"><p class="size-small color-ink-30">a</p><p class="size-small color-info">a</p><p class="size-small">a</p><p class="size-small">a</p></main>`},
		{"a block of code wears its looks outside", `<content><code size="small" show="yes">a</code><text><code size="small">b</code></text></content>`, `{ yes: true }`,
			`<main class="flex-column"><pre class="size-small"><code>a</code></pre><p><code class="size-small">b</code></p></main>`},
		{"only the targets of a website", `<content website+medium:gap="4" ios:gap="2" ios,website:padding="1">a</content>`, `{}`, `<main class="flex-column medium:gap-4 padding-1">a</main>`},
		{"show written as it is, and show by a condition", `<content><text show="false" medium:show="true">a</text><text show="true">b</text><text show="no" large,wide:show="true">c</text></content>`, `{ no: false }`,
			`<main class="flex-column"><p class="show-false medium:show-true">a</p><p>b</p><p class="large:show-true" hidden>c</p></main>`},
	} {
		if _, got := document(t, compile(t, c.text), c.given); got != "<body>"+c.want+"</body>" {
			t.Errorf("%s:\n got %s\nwant <body>%s</body>", c.name, got, c.want)
		}
	}
}

// container của <view> là của các vùng trong nó, trừ vùng tự nói bề ngang và overlay.
func TestContainer(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"view.ui":    `<view gap="1" container="wide"><header show="false" medium:show="true" /><footer max-width="large">f</footer><overlay>o</overlay><content /></view>`,
		"header.ui":  `<header>h</header>`,
		"content.ui": `<content><navbar>n</navbar></content>`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	page, err := html.Open(root, root, render.Kit, files)
	if err != nil {
		t.Fatal(err)
	}
	_, got := document(t, page, `{}`)
	if want := `<body class="flex-column gap-1"><header class="flex-column show-false medium:show-true container-wide">h</header><footer class="flex-column max-width-large">f</footer>` +
		`<div class="flex-column">o</div><main class="flex-column container-wide"><nav class="flex-column">n</nav></main></body>`; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

// Các luật đứng đúng thứ tự thắng thua, mỗi luật một lần, dù người viết viết theo thứ tự nào.
func TestStyle(t *testing.T) {
	css, _ := document(t, compile(t, `<content disabled:color="ink" hover:color="brand" medium:show="true" show="false" large:padding="1" medium:padding="50%"
		padding-top="2.5" padding="4"><box padding="4" background="ink-30/80" hover,focus:padding="1" /></content>`), `{}`)
	want := `.padding-4{padding:1rem}
.padding-top-2\.5{padding-block-start:0.625rem}
.background-ink-30\/80{background-color:color-mix(in srgb,color-mix(in oklab,var(--ink) 70%,var(--canvas)) 80%,transparent)}
@media (min-width:768px){
.medium\:padding-50\%{padding:50%}
}
@media (min-width:1024px){
.large\:padding-1{padding:0.25rem}
}
@media (hover:hover){
.hover\,focus\:padding-1:where(:hover){padding:0.25rem}
.hover\:color-brand:where(:hover){color:var(--brand)}
}
.hover\,focus\:padding-1:where(:focus-visible){padding:0.25rem}
.disabled\:color-ink:where(:disabled,[aria-disabled=true]){color:var(--ink)}
}
@layer show{
.show-false{display:none}
@media (min-width:768px){
.medium\:show-true{display:revert-layer}
}
}
`
	if css != want {
		t.Errorf("got\n%s\nwant\n%s", css, want)
	}
}

// Cùng một class nói thêm điều riêng cho chữ, tiêu đề và badge.
func TestStyleOfATag(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{`<text align="right">a</text>`, `.align-right:where(p,span,s,h1,h2,h3,h4,h5,h6){text-align:end}`},
		{`<text wrap="false">a</text>`, `.wrap-false:where(p,span,s,h1,h2,h3,h4,h5,h6){display:inline-block}`},
		{`<badge color="danger">a</badge>`, `.color-danger:where(.badge){--kitwork-tint:color-mix(in oklab,var(--danger) 15%,var(--canvas));color:#ce0029}`},
		{`<badge color="ink">a</badge>`, `.color-ink:where(.badge){--kitwork-tint:var(--panel)}`},
		{`<text heading="1" size="huge">a</text>`, "@media (min-width:640px){\n.size-huge:where(h1,h2,h3,h4,h5,h6){font-size:3.75rem;letter-spacing:-.05em}\n}\n@media (min-width:1024px){\n.size-huge:where(h1,h2,h3,h4,h5,h6){font-size:4.5rem"},
		{`<text heading="1" size="medium" small:size="large">a</text>`, "@media (min-width:640px){\n.size-medium:where(h1,h2,h3,h4,h5,h6){font-size:2.25rem;letter-spacing:-.04em}\n.small\\:size-large{font-size:1.125rem}\n.small\\:size-large:where(h1,h2,h3,h4,h5,h6){font-size:3rem"},
		{`<text heading="1" size="huge" large:size="mini">a</text>`, "font-size:4.5rem;letter-spacing:-.05em}\n.large\\:size-mini{"},
		{`<box><text place="below-right">a</text></box>`, `.place-below-right{position:absolute;inset-block:100% auto;inset-inline:auto 0;margin:.5rem 0 0;translate:none;z-index:50}`},
		{`<box><text place="center">a</text></box>`, `.place-center{position:absolute;inset-block:50% auto;left:50%;right:auto;margin:0;translate:-50% -50%}`},
	} {
		if css, _ := document(t, compile(t, "<content>"+c.text+"</content>"), `{}`); !strings.Contains(css, c.want) {
			t.Errorf("%s: got\n%s\nwant it to hold %s", c.text, css, c.want)
		}
	}
}

// Mọi chữ một thuộc tính nhận đều có CSS: thử từng chữ mà lời báo lỗi của nó kể ra.
func TestEveryWordHasItsRule(t *testing.T) {
	tags := map[string][]string{"fit": {"image"}, "align": {"box", "text"}, "wrap": {"box", "text"}}
	tried := 0
	for _, name := range render.Looks() {
		for _, tag := range append(tags[name], "box")[:max(len(tags[name]), 1)] {
			element := func(v string) string { return `<content><` + tag + ` medium:` + name + `="` + v + `" /></content>` }
			_, err := render.Compile("content.ui", element("?"), render.Kit)
			if err == nil {
				t.Errorf("%s on <%s> takes anything", name, tag)
				continue
			}
			words := []string{"4", "16/9", "45", "ink-30"}
			if _, list, found := strings.Cut(err.Error(), "one of "); found {
				words = append(words, strings.Split(list, ", ")...)
			}
			words = append(words, "small", "fit", "full", "none", "true", "false", "auto", "square")
			for _, word := range slices.Compact(words) {
				tree, err := render.Compile("content.ui", element(word), render.Kit)
				if err != nil || len(tree.Pending) > 0 {
					continue
				}
				tried++
				css, _ := document(t, html.New(tree, files), `{}`)
				if !strings.Contains(css, "{") || regexp.MustCompile(`:[;}]|\$|\{\}|var\(--\)`).MatchString(css) {
					t.Errorf("%s=%q on <%s>: %s", name, word, tag, css)
				}
			}
		}
	}
	if tried < 150 {
		t.Errorf("only %d values tried", tried)
	}
}

// Số đo của engine 2 cho cùng các màu, trên cùng bảng.
func TestStronger(t *testing.T) {
	for v, want := range map[string]string{"brand+15": "#5537fc", "danger+20": "#d7002b", "danger+35": "#bc0024", "warning+5": "#c68500", "ink+20": "#000511", "info+100": "#001227", "ink+0": "#0a2540"} {
		c, ok := render.ParseColor(v)
		if got := render.Kit.Paint(c).Light; !ok || got != want {
			t.Errorf("%s: got %s, want %s", v, got, want)
		}
	}
}
