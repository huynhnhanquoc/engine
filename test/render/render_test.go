package render_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

func data(t testing.TB, source string) value.Value {
	t.Helper()
	v := vm.New().Eval("return " + source + ";")
	if v.IsInvalid() {
		t.Fatal(v.Error())
	}
	return v
}

func compile(t testing.TB, text string) *html.Page {
	t.Helper()
	tree, err := render.Compile("content.ui", text, render.Kit)
	if err != nil {
		t.Fatal(err)
	}
	return html.New(tree, files)
}

func draw(page *html.Page, options runtime.Options, given value.Value) (string, error) {
	options.Prototypes = global.Prototypes()
	m := runtime.Take(options)
	defer m.Release()
	out, failure := page.Draw(m, given, html.Head{})
	if failure.IsInvalid() {
		return string(out), failure.Error()
	}
	_, body, _ := strings.Cut(string(out), "<body>")
	body, _, _ = strings.Cut(body, "</body>")
	return classes.ReplaceAllString(body, ""), nil
}

// classes là thuộc tính class của các thẻ: look_test.go xem nó, các test ở đây xem phần còn lại của HTML.
var classes = regexp.MustCompile(` class="[^"]*"`)

func TestDraw(t *testing.T) {
	for _, c := range []struct{ name, text, given, want string }{
		{"static text is escaped", `<content>a & "b"</content>`, `{}`, `a &amp; &#34;b&#34;`},
		{"data is escaped", `<content>{{ name }}</content>`, `{ name: "<script>'\"&" }`, `&lt;script&gt;&#39;&#34;&amp;`},
		{"data is escaped in an attribute", `<content><image value="/a.png" alt="{{ name }}" /></content>`, `{ name: "\" onload=\"x" }`, `<img src="/a.png" alt="&#34; onload=&#34;x" loading="lazy" decoding="async">`},
		{"null and undefined write nothing", `<content>[{{ a }}{{ b.c }}]</content>`, `{ a: null, b: {} }`, `[]`},
		{"zero and false are written", `<content>{{ a }} {{ b }}</content>`, `{ a: 0, b: false }`, `0 false`},
		{"text by its place", `<content><text heading="2">h</text><text>a <text>b</text></text></content>`, `{}`, `<h2>h</h2><p>a <span>b</span></p>`},
		{"for with an index", `<content><text for="x, i of list">{{ i }}{{ x.n }}</text></content>`, `{ list: [{ n: "a" }, { n: "b" }] }`, `<p>0a</p><p>1b</p>`},
		{"for of null", `<content><text for="x of list">x</text></content>`, `{ list: null }`, ``},
		{"for, then if of each item", `<content><text for="x of list" if="x > 1">{{ x }}</text></content>`, `{ list: [1, 2, 3] }`, `<p>2</p><p>3</p>`},
		{"nested for hides the outer name", `<content><box for="x of list"><text for="x of x.l">{{ x }}</text>{{ x.n }}</box></content>`, `{ list: [{ n: "a", l: [1, 2] }] }`, `<div><p>1</p><p>2</p>a</div>`},
		{"if", `<content><text if="user">in</text><text if="!user">out</text></content>`, `{ user: null }`, `<p>out</p>`},
		{"words and globals of the language", `<content>{{ list.map((x) => x * rate).join("-") }} {{ Math.max(1, 2) }}</content>`, `{ list: [1, 2], rate: 3 }`, `3-6 2`},
		{"braces and strings inside {{ }}", `<content>{{ { a: { b: "}}" } }.a.b }}{{ 1 < 2 }}</content>`, `{}`, `}}true`},
		{"a link from data", `<content><link value="/p/{{ id }}">x</link></content>`, `{ id: 7 }`, `<a href="/p/7">x</a>`},
		{"a link that runs code is not written", "<content><link value=\"{{ to }}\">x</link></content>", `{ to: " java\tscript:alert(1)" }`, `<a>x</a>`},
		{"an image that is no image is not written", `<content><image value="{{ to }}" alt="" /></content>`, `{ to: "data:text/html,x" }`, `<img alt="" loading="lazy" decoding="async">`},
		{"a comment and the layout of the file", "<content>\n  <!-- note -->\n  <text>a</text>\n</content>", `{}`, `<p>a</p>`},
		{"two lines of a text do not join", "<content><text>Xin\n  <text>chào</text>\n  <text>bạn</text>\n</text></content>", `{}`, "<p>Xin\n  <span>chào</span> <span>bạn</span></p>"},
		{"the key of a for is read and writes nothing", `<content><text for="x of list; key: x.id">{{ x.id }}</text></content>`, `{ list: [{ id: 1 }] }`, `<p>1</p>`},
		{"a chain, a pattern and a rest parameter", `<content>{{ user?.name?.length }}{{ list.map(({ n, ...rest }) => n + (rest.m ?? 0)).join() }}</content>`, `{ user: null, list: [{ n: 1, m: 2 }, { n: 3 }] }`, `3,3`},
		{"a list and what it says when empty", `<content><list><item>a</item><empty>không</empty></list></content>`, `{}`, `<ul role="list"><li>a</li><li role="status">không</li></ul>`},
		{"a button does not send its form", `<content><button>a</button><button type="submit" disabled="{{ busy }}">b</button><button disabled="false">c</button></content>`, `{ busy: true }`, `<button type="button">a</button><button type="submit" disabled>b</button><button type="button">c</button>`},
		{"an icon is decoration unless it has a name", `<content><icon value="x" /><icon value="x" alt="" /><icon value="x" alt="Đóng" /></content>`, `{}`, `<i aria-hidden="true"></i><i aria-hidden="true"></i><i aria-label="Đóng" role="img"></i>`},
		{"show writes hidden", `<content><text show="a">a</text><text show="!a">b</text><text show="false" medium:show="true">c</text></content>`, `{ a: true }`, `<p>a</p><p hidden>b</p><p>c</p>`},
		{"alt names what is no image", `<content><section alt="Món"><text strikethrough="true">cũ</text></section></content>`, `{}`, `<section aria-label="Món"><s>cũ</s></section>`},
		{"a new tab", `<content><link value="/a" new-tab="true">a</link></content>`, `{}`, `<a href="/a" target="_blank" rel="noopener">a</a>`},
		{"a block of code keeps its lines, not the indent of the file", "<content>\n  <code language=\"text\">\n    if a < b {\n      {{ x }}\n    }\n  </code>\n</content>", `{ x: "1\n    2" }`, "<pre><code>if a &lt; b {\n  1\n    2\n}</code></pre>"},
		{"code in a line", `<content><text>gõ <code>a  b</code></text></content>`, `{}`, `<p>gõ <code>a  b</code></p>`},
		{"a textarea holds its value, its first new line too", `<content><textarea name="n" value="{{ v }}" /></content>`, `{ v: "\n<a>" }`, "<textarea name=\"n\">\n\n&lt;a&gt;</textarea>"},
		{"a field joins its label, input and hint", `<content><field for="x of list"><label>{{ x }}</label><input name="{{ x }}" /><hint>h</hint></field></content>`, `{ list: ["a", "b"] }`,
			`<div><label for="kitwork-field-1">a</label><input name="a" id="kitwork-field-1" aria-describedby="kitwork-field-1-hint"><p id="kitwork-field-1-hint">h</p></div>` +
				`<div><label for="kitwork-field-2">b</label><input name="b" id="kitwork-field-2" aria-describedby="kitwork-field-2-hint"><p id="kitwork-field-2-hint">h</p></div>`},
		{"a field leaves alone what has its own id, or may be absent", `<content><field><label>a</label><input id="own" /><hint if="no">h</hint></field></content>`, `{ no: false }`, `<div><label>a</label><input id="own"></div>`},
		{"a field in a field", `<content><field><field><label>b</label><input /></field><label>a</label><input /></field></content>`, `{}`, `<div><div><label for="kitwork-field-2">b</label><input id="kitwork-field-2"></div><label for="kitwork-field-1">a</label><input id="kitwork-field-1"></div>`},
		{"an error with nothing to say is hidden", `<content><field><label>a</label><input /><error> {{ e }} </error></field><error /></content>`, `{ e: "" }`, `<div><label for="kitwork-field-1">a</label><input id="kitwork-field-1"><p hidden>  </p></div><p hidden></p>`},
		{"an error marks its input", `<content><field><label>a</label><input /><error>{{ e }}</error></field></content>`, `{ e: "<sai>" }`, `<div><label for="kitwork-field-1">a</label><input id="kitwork-field-1" aria-describedby="kitwork-field-1-error" aria-invalid="true"><p id="kitwork-field-1-error">&lt;sai&gt;</p></div>`},
		{"an error beside a hint", `<content><field><input name="n" /><hint>h</hint><error>{{ e }}</error></field></content>`, `{ e: "sai" }`, `<div><input name="n" id="kitwork-field-1" aria-describedby="kitwork-field-1-hint kitwork-field-1-error" aria-invalid="true"><p id="kitwork-field-1-hint">h</p><p id="kitwork-field-1-error">sai</p></div>`},
		{"the first error in an if that is true, before the input", `<content><field><error if="a">1</error><error if="b">2</error><error if="b">3</error><input /></field></content>`, `{ a: false, b: true }`, `<div><p id="kitwork-field-1-error">2</p><p>3</p><input id="kitwork-field-1" aria-describedby="kitwork-field-1-error" aria-invalid="true"></div>`},
		{"ids of the author, and an error that is not shown", `<content><field><input id="i" /><hint>h</hint><error id="e">x</error></field><field><input /><hint>h</hint><error id="e2">x</error></field><field><input /><error show="no">x</error></field></content>`, `{ no: false }`, `<div><input id="i" aria-invalid="true"><p id="kitwork-field-1-hint">h</p><p id="e">x</p></div><div><input id="kitwork-field-2" aria-describedby="kitwork-field-2-hint" aria-invalid="true"><p id="kitwork-field-2-hint">h</p><p id="e2">x</p></div><div><input id="kitwork-field-3"><p hidden>x</p></div>`},
		{"each field of a for, and a field in a field, has its own error", `<content><field for="e of list"><input /><error>{{ e }}</error></field><field><input /><field><select name="s" /><error>x</error></field><error>{{ list[1] }}</error></field></content>`, `{ list: ["", "b"] }`, `<div><input id="kitwork-field-1"><p hidden></p></div><div><input id="kitwork-field-2" aria-describedby="kitwork-field-2-error" aria-invalid="true"><p id="kitwork-field-2-error">b</p></div><div><input id="kitwork-field-3" aria-describedby="kitwork-field-3-error" aria-invalid="true"><div><select name="s" id="kitwork-field-4" aria-describedby="kitwork-field-4-error" aria-invalid="true"></select><p id="kitwork-field-4-error">x</p></div><p id="kitwork-field-3-error">b</p></div>`},
		{"a form", `<content><form method="post"><select name="s" multiple="true"><option value="1" selected="{{ on }}">a</option></select><time value="2026-12-25">hôm nay</time></form></content>`, `{ on: true }`, `<form method="post"><select name="s" multiple><option value="1" selected>a</option></select><time datetime="2026-12-25">hôm nay</time></form>`},
		{"a select shows its value, whatever writes the options", `<content><select value="{{ v }}"><option value="">-</option><option for="x of list" value="{{ x }}">{{ x }}</option><option>a&b</option></select><select><option value="a&b">x</option></select></content>`, `{ v: "a&b", list: ["a", "a&b"] }`,
			`<select><option value="">-</option><option value="a">a</option><option value="a&amp;b" selected>a&amp;b</option><option selected>a&amp;b</option></select><select><option value="a&amp;b">x</option></select>`},
		{"a select of null shows its empty option", `<content><select value="{{ v }}"><option value="a">a</option><option value="">-</option></select></content>`, `{ v: null }`, `<select><option value="a">a</option><option value="" selected>-</option></select>`},
		{"a quote by its place", `<content><quote><text>a <quote>b</quote></text></quote></content>`, `{}`, `<blockquote><p>a <q>b</q></p></blockquote>`},
		{"strikethrough false is a text", `<content><text strikethrough="false">a</text></content>`, `{}`, `<p>a</p>`},
		{"events are read and not drawn", `<content gap="4" medium+hover:padding="2"><button click="save(item)" keydown:enter="x()">a</button></content>`, `{}`, `<button type="button">a</button>`},
	} {
		got, err := draw(compile(t, c.text), runtime.Options{}, data(t, c.given))
		if want := "<main>" + c.want + "</main>"; err != nil || got != want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", c.name, got, err, want)
		}
	}
}

// Lỗi biên dịch nêu dòng và cột của file .ui.
func TestCompileErrors(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"<content>\n  <text>Xin chào {{ a + }}</text>\n</content>", "content.ui:2:25: the expression \"a +\" ends before it is complete"},
		{"<content>{{ { a: } }}</content>", "content.ui:1:18: expected a value"},
		{"<content>{{ { a: 1 }.a + }}</content>", "ends before it is complete"},
		{"<content>{{ [a }}</content>", "ends before it is complete"},
		{"<content>{{ return a }}</content>", "is not one expression"},
		{"<content>{{ }}</content>", "an expression is empty"},
		{"<content>\n  <buton>x</buton>\n</content>", "content.ui:2:3: <buton> is not an element"},
		{"<content><text>x</content>", "content.ui:1:17: </content> closes <text>, opened at 1:10"},
		{"<content>{{ a = 1 }}</content>", "a page changes nothing"},
		{"<content>{{ list.push((x) => { return x; }) }}</content>", "write { … } in router.work"},
		{"<content>{{ console.log }}{{ a; b }}</content>", "\"a; b\" is not one expression"},
		{`<content><link value="javascript:x">a</link></content>`, "content.ui:1:23: value=\"javascript:x\""},
		{`<content><text for="x in list">a</text></content>`, `for is written "x of list"`},
		{`<content><text if="{{ a }}">a</text></content>`, "content.ui:1:20: if takes its expression without {{ }}"},
		{`<content><text for="{{ x of list }}">a</text></content>`, "content.ui:1:21: for takes its expression without {{ }}"},
		{`<content><text heading="7">a</text></content>`, "a heading is 1 to 6"},
		{`<content><text heading="{{ n }}">a</text></content>`, "a heading is 1 to 6, written as it is"},
		{`<content><image value="/a.png">a</image></content>`, "<image> holds nothing"},
		{`<content><text hovr:color="red">a</text></content>`, "hovr:color is not an attribute"},
		{`<content gap="x">a</content>`, `content.ui:1:15: gap="x": a number of the scale`},
		{`<content size="to">a</content>`, `size="to": one of mini, small, medium, large, huge`},
		{`<content fit="cover">a</content>`, "fit is not an attribute of <content>"},
		{`<content><text align="top">a</text></content>`, "one of left, center, right"},
		{`<content color="ink/200">a</content>`, "a color: ink, ink-30"},
		{`<content color="white-10">a</content>`, "a color: ink, ink-30"},
		{`<content hover+medium:gap="1">a</content>`, "content.ui:1:10: hover+medium:gap is not an attribute: before : stand a target, a width and a state"},
		{`<content medium,hover:gap="1">a</content>`, "in that order"},
		{`<content hover:show="false">a</content>`, "show does not change with a state"},
		{`<content medium:show="a">a</content>`, "one of true, false"},
		{`<content gap="{{ n }}">a</content>`, "or one {{ }} that names each"},
		{`<content color="ink-{{ n }}">a</content>`, "written as it is"},
		{`<content><text for="x of list; id: x">a</text></content>`, "content.ui:1:30: after ; a for takes its key"},
		{`<content><button disabled="yes">a</button></content>`, `disabled is "true", "false" or one {{ }}`},
		{`<content><button type="send">a</button></content>`, "a button is button, submit or reset"},
		{`<content><text strikethrough="{{ a }}">a</text></content>`, "true or false, written as it is"},
		{`<content><text show="{{ a }}">a</text></content>`, "show takes its expression without {{ }}"},
		{`<content><carousel>a</carousel></content>`, "content.ui:1:10: <carousel> is a component of Kitwork"},
		{`<content><product-card /></content>`, "content.ui:1:10: there is no product-card.ui"},
		{`<content><view>a</view></content>`, "<view> is the root of view.ui"},
		{`<content><code>a <text>b</text></code></content>`, "<code> holds text, not <text>"},
		{`<content if="a">a</content>`, "content.ui:1:10: the root of a file is always there"},
		{`<content><header /></content>`, "there is no header.ui"},
		{`<content><text colour="red">a</text></content>`, "content.ui:1:16: colour is not an attribute"},
		{"<content>{{ a </content>", "content.ui:1:10: {{ is never closed"},
		{"<box></box>", "the root of this file is <content>, not <box>"},
	} {
		if _, err := render.Compile("content.ui", c.text, render.Kit); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s\n got %v\nwant it to hold %s", c.text, err, c.want)
		}
	}
}

func TestDrawErrors(t *testing.T) {
	for _, c := range []struct{ name, text, given, want string }{
		{"a name not given, in an if that is false", "<content>\n<text if=\"false\">{{ user }}</text></content>", `{}`, "content.ui:2:21: the page reads user"},
		{"a member of null, at its place", "<content>\n<text>Đã có {{ user.name }}</text></content>", `{ user: null }`, "content.ui:2:21:"},
		{"for of an object", `<content><text for="x of list">a</text></content>`, `{ list: {} }`, "content.ui:1:26: for goes through an array"},
		{"an object is no text", `<content>{{ user }}</content>`, `{ user: {} }`, "content.ui:1:12: {{ }} shows"},
		{"an array is no text", `<content>{{ user }}</content>`, `{ user: [] }`, "got an array"},
	} {
		got, err := draw(compile(t, c.text), runtime.Options{}, data(t, c.given))
		if err == nil || !strings.Contains(err.Error(), c.want) || got != "" {
			t.Errorf("%s:\n got %q, %v\nwant it to hold %s", c.name, got, err, c.want)
		}
	}
}

// Cả trang chịu chung trần của lượt chạy, kể cả phần không có biểu thức nào.
func TestOneCeiling(t *testing.T) {
	text := `<content><box for="a of list"><box for="b of list">` + strings.Repeat("x", 1000) + `</box></box></content>`
	page, given := compile(t, text), data(t, `{ list: Array.from({ length: 100 }) }`)
	if _, err := draw(page, runtime.Options{}, given); err != nil {
		t.Fatal(err)
	}
	if _, err := draw(page, runtime.Options{Energy: 100_000}, given); err == nil || !strings.Contains(err.Error(), "energy") {
		t.Errorf("10 MB of HTML on 100,000 units: %v", err)
	}
	if _, err := draw(page, runtime.Options{Memory: 4 << 20}, given); err == nil || !strings.Contains(err.Error(), "memory") {
		t.Errorf("10 MB of HTML on 4 MB: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := draw(compile(t, `<content>{{ 1 }}</content>`), runtime.Options{Context: ctx}, given); err == nil {
		t.Error("a cancelled request drew its page")
	}
}

func TestDrawnAtOnce(t *testing.T) {
	page := compile(t, `<content><text for="x of list">{{ x }}{{ who }}</text></content>`)
	var wait sync.WaitGroup
	for g := range 16 {
		given := data(t, fmt.Sprintf(`{ who: "w%d", list: [1, 2, 3] }`, g))
		want := fmt.Sprintf("<main><p>1w%[1]d</p><p>2w%[1]d</p><p>3w%[1]d</p></main>", g)
		wait.Go(func() {
			for range 200 {
				if got, err := draw(page, runtime.Options{}, given); got != want {
					t.Errorf("got %s (%v), want %s", got, err, want)
					return
				}
			}
		})
	}
	wait.Wait()
}

// Một lỗi lúc vẽ nêu file nó đứng, không phải file của trang.
func TestDrawErrorNamesItsFile(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"view.ui":    `<view><header /><content /></view>`,
		"header.ui":  "<header>\n{{ none.a }}</header>",
		"content.ui": `<content>{{ none }}</content>`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	page, err := html.Open(root, root, render.Kit, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := draw(page, runtime.Options{}, data(t, `{ none: null }`)); err == nil || !strings.Contains(err.Error(), "header.ui:2:9: cannot read") {
		t.Errorf("got %v", err)
	}
}

// Một link nói khi nó trỏ tới trang đang xem, hay tới thư mục trang ấy nằm trong.
func TestCurrentLink(t *testing.T) {
	for _, c := range []struct{ path, link, want string }{
		{"/mon", `value="/mon"`, "page"},
		{"/mon/", `value="/mon?a=1#b"`, "page"},
		{"/mon/7", `value="/mon"`, "true"},
		{"/mon/7", `value="/mon/{{ id }}"`, "page"},
		{"/mon/7", `value="/mon" exact="true"`, ""},
		{"/mon/7", `value="/mon" exact="false"`, "true"},
		{"/money", `value="/mon"`, ""},
		{"/", `value="/"`, "page"},
		{"/mon", `value="/"`, ""},
		{"/món & trà", `value="/m%C3%B3n%20&%20trà"`, "page"},
		{"/mon", `value="//mon"`, ""},
		{"/mon", `value="https://mon"`, ""},
		{"/mon", `value="#mon"`, ""},
		{"", `value="/"`, ""},
	} {
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
		out, failure := compile(t, `<content><link `+c.link+`>a</link></content>`).Draw(m, data(t, `{ id: 7 }`), html.Head{Path: c.path})
		m.Release()
		_, got, _ := strings.Cut(string(out), ` aria-current="`)
		got, _, _ = strings.Cut(got, `"`)
		if failure.IsInvalid() || got != c.want {
			t.Errorf("at %s, %s: got %q, want %q", c.path, c.link, got, c.want)
		}
	}
}

func TestPending(t *testing.T) {
	page, err := render.Compile("content.ui", `<content gap="4" material="glass"><icon value="x" />
		<button click="a()" scroll="b()" keydown:space="c()" scrolled:gap="1">a</button></content>`, render.Kit)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(page.Pending, " "); got != `click keydown:space scroll` {
		t.Errorf("got %q", got)
	}
}

func benchmarkRows(b *testing.B, n int) {
	page := compile(b, `<content><box for="item of items"><text>{{ item.name }}</text><text>{{ item.price }}</text><link value="/p/{{ item.id }}">Xem</link></box></content>`)
	v := vm.New().Eval(fmt.Sprintf("const items = []; for (let i = 0; i < %d; i++) { items.push({ id: i, name: `Cà phê <${i}>`, price: i * 1000 }); } return { items };", n))
	options := runtime.Options{Prototypes: global.Prototypes()}
	b.ReportAllocs()
	for b.Loop() {
		m := runtime.Take(options)
		_, failure := page.Draw(m, v, html.Head{})
		if failure.IsInvalid() {
			b.Fatal(failure.Error())
		}
		m.Release()
	}
}

func BenchmarkRender1(b *testing.B)   { benchmarkRows(b, 1) }
func BenchmarkRender500(b *testing.B) { benchmarkRows(b, 500) }
