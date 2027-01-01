package render_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

// sides là Kit Design có nền tối, để <appearance> có gì mà đổi.
var sides = func() *render.Design {
	d, err := render.Kit.With(render.Layer{Colors: map[string]render.Tone{"canvas": {Light: "#ffffff", Dark: "#111111"}}})
	if err != nil {
		panic(err)
	}
	return d
}()

// alive là tài liệu vẽ từ text với các file của nó, và page.<hash>.js, "" khi trang không có.
func alive(t *testing.T, design *render.Design, text, given string) (document, script string, own *html.Files) {
	t.Helper()
	tree, err := render.Compile("content.ui", "<content>"+text+"</content>", design)
	if err != nil {
		t.Fatal(err)
	}
	own = &html.Files{}
	page := html.New(tree, own)
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	out, failure := page.Draw(m, data(t, given), html.Head{})
	if failure.IsInvalid() {
		t.Fatal(failure.Error())
	}
	if path := regexp.MustCompile(`/_kitwork/page\.[^"]+\.js`).FindString(string(out)); path != "" {
		file, _ := own.Find(path)
		script = string(file.Content)
	}
	return string(out), script, own
}

// Một trang không có gì đổi thì không có JavaScript; có thì chỉ mang các file nó dùng.
func TestScripts(t *testing.T) {
	names := regexp.MustCompile(`src="/_kitwork/(\w+)\.`)
	for text, want := range map[string]string{
		`<text>a</text><accordion><text click="toggle()">a</text></accordion>`:                     "",
		`<box click="save()">a</box>`:                                                              "",
		`<box scrolled:shadow="small">a</box>`:                                                     "scrolled",
		`<dropdown><button click="toggle()">a</button></dropdown>`:                                 "core dropdown page",
		`<box medium+scrolled:gap="2" /><dropdown>a</dropdown><appearance>{{ mode }}</appearance>`: "scrolled core appearance dropdown page",
		`<progressbar />`: "progressbar",
	} {
		out, _, _ := alive(t, sides, text, `{}`)
		var got []string
		for _, found := range names.FindAllStringSubmatch(out, -1) {
			got = append(got, found[1])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
		if strings.Contains(out, "<script>try{") != strings.Contains(text, "<appearance") {
			t.Errorf("%s: the choice of the reader is put back only where a reader has one", text)
		}
	}
}

// Trang vẽ lần đầu với giá trị đầu của mỗi trạng thái, và mang đi đúng những gì phần sống của nó cần.
func TestLive(t *testing.T) {
	for _, c := range []struct{ name, text, given, body, script string }{
		{"a dropdown", `<dropdown id="d" as="$menu" click-outside="close()" keydown:escape="close()"><button click="toggle()" expanded="{{ opened }}">a</button><popover padding="2">b</popover></dropdown>`, `{}`,
			`<div class="flex-column place-anchor" id="d" data-kitwork-component="dropdown" data-kitwork-live="0"><button class="flex-row" aria-expanded="false" type="button" data-kitwork-live="1">a</button><div class="popover flex-column padding-2" hidden data-kitwork-live="2">b</div></div>`,
			`{as:"$menu",events:[["click","",function(){this[0].close()},true],["keydown","escape",function(){this[0].close()}]]},
{attributes:{"aria-expanded"(){return [this[0].opened].join("")}},events:[["click","",function(){this[0].toggle()}]]},
{attributes:{"hidden"(){return !this[0].opened}}}`},
		{"what only data says is computed once, and only its value goes along", `<dropdown><text>{{ user.name }}</text><text>[{{ opened ? user.name.toUpperCase() : 'no' }}{{ user.age }}]</text></dropdown>`, `{ user: { name: "a<b", age: 7, secret: "SECRET" } }`,
			`<div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="0"><p>a&lt;b</p><p><span data-kitwork-live="1" data-kitwork-given="[&#34;A&lt;B&#34;,7]">[no7]</span></p></div>`,
			`{},
{text(){return ["[",(this[0].opened?this.given[0]:"no"),this.given[1],"]"].join("")}}`},
		{"a list gives each its own", `<dropdown><button for="x of list" click="opened = x.id == 2">{{ x.id }}</button></dropdown>`, `{ list: [{ id: 1 }, { id: 2 }] }`,
			`<div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="0"><button class="flex-row" type="button" data-kitwork-live="1" data-kitwork-given="[false]">1</button><button class="flex-row" type="button" data-kitwork-live="1" data-kitwork-given="[true]">2</button></div>`,
			`{},
{events:[["click","",function(){(this[0].opened=this.given[0])}]]}`},
		{"the nearest component, and the name of another", `<text show="$out.opened">a</text><dropdown as="$out"><dropdown show="!opened">{{ opened }}<button click="opened = true; $out.close()">b</button></dropdown></dropdown>`, `{}`,
			`<p hidden data-kitwork-live="0">a</p><div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="1"><div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="2"><span data-kitwork-live="3">false</span><button class="flex-row" type="button" data-kitwork-live="4">b</button></div></div>`,
			`{attributes:{"hidden"(){return !this.$out.opened}}},
{as:"$out"},
{attributes:{"hidden"(){return !(! this[0].opened)}}},
{text(){return [this[1].opened].join("")}},
{events:[["click","",function(){(this[1].opened=true);this.$out.close()}]]}`},
		{"a class, an icon and an attribute", `<dropdown><icon value="{{ opened ? 'x' : 'menu-2' }}" alt="{{ opened ? 'Đóng' : 'Mở' }}" italic="{{ opened }}" /><button disabled="{{ opened }}">a</button></dropdown>`, `{}`,
			`<div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="0"><i class=" icon-menu-2 italic-false" aria-label="Mở" role="img" data-kitwork-live="1"></i><button class="flex-row" type="button" data-kitwork-live="2">a</button></div>`,
			`{},
{attributes:{"aria-label"(){return [(this[0].opened?"Đóng":"Mở")].join("")}},classes:[[["icon-x","icon-menu-2"],function(){return ["icon-",(this[0].opened?"x":"menu-2")].join("")}],[["italic-true","italic-false"],function(){return ["italic-",this[0].opened].join("")}]]},
{attributes:{"disabled"(){return !!this[0].opened}}}`},
		{"appearance", `<appearance click="toggle()" alt="{{ dark ? 'Sáng' : 'Tối' }}"><icon value="{{ dark ? 'sun' : 'moon' }}" /></appearance>`, `{}`,
			`<button class="flex-row" aria-label="Tối" type="button" data-kitwork-component="appearance" data-kitwork-live="0"><i class=" icon-moon" aria-hidden="true" data-kitwork-live="1"></i></button>`,
			`{attributes:{"aria-label"(){return [(this[0].dark?"Sáng":"Tối")].join("")}},events:[["click","",function(){this[0].toggle()}]]},
{classes:[[["icon-sun","icon-moon"],function(){return ["icon-",(this[0].dark?"sun":"moon")].join("")}]]}`},
		{"the whole of an expression", "<dropdown><text>{{ list?.filter(({ a, b: [c, d] = [1, 2] }, ...rest) => opened || a > n)[0]?.b ?? `x${opened}y` }}{{ -1e3 + (typeof opened).length }}{{ [...list, { [n]: opened, ...list[0] }].length }}</text></dropdown>", `{ list: [], n: 1 }`,
			`<div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="0"><p><span data-kitwork-live="1" data-kitwork-given="[[],1,[],1,null]">xfalsey-9931</span></p></div>`,
			`{},
{text(){return [((this.given[0]?.filter((({["a"]:a,["b"]:[c,d]=[(1),(2)]},...rest)=>(this[0].opened || (a > this.given[1]))))[(0)]?.b) ?? ("x"+` + "`${this[0].opened}`" + `+"y")),((- (1000)) + (typeof this[0].opened).length),[...this.given[2],({[this.given[3]]:this[0].opened,...this.given[4]})].length].join("")}}`},
		{"a parameter hides the name of a function", `<dropdown><button click="opened = [Math.abs].some((toggle) => toggle(1))">a</button></dropdown>`, `{}`,
			`<div class="flex-column" data-kitwork-component="dropdown" data-kitwork-live="0"><button class="flex-row" type="button" data-kitwork-live="1">a</button></div>`,
			`{},
{events:[["click","",function(){(this[0].opened=[Math.abs].some(((toggle)=>toggle((1)))))}]]}`},
	} {
		out, script, _ := alive(t, sides, c.text, c.given)
		_, body, _ := strings.Cut(out, `<body><main class="flex-column">`)
		if body = strings.TrimSuffix(body, "</main></body>\n</html>\n"); body != c.body {
			t.Errorf("%s:\n got %s\nwant %s", c.name, body, c.body)
		}
		if want := "kitwork.page([\n" + c.script + "\n])\n"; script != want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, script, want)
		}
		if strings.Contains(out, "SECRET") {
			t.Errorf("%s: the page carries what no one reads", c.name)
		}
	}
}

func TestLiveErrors(t *testing.T) {
	for text, want := range map[string]string{
		`<dropdown />`:                        "<dropdown> is what is written inside it",
		`<appearance />`:                      "<appearance> is what is written inside it",
		`<popover>a</popover>`:                "content.ui:1:10: a <popover> is shown while the component around it is opened",
		`<dropdown>{{ toggle() }}</dropdown>`: "content.ui:1:23: toggle() does something: an event calls it",
		`<dropdown><button click="opened = toggle">a</button></dropdown>`: "toggle is a function: call it from an event, toggle()",
		`<dropdown><button click="toggle = 1">a</button></dropdown>`:      "toggle is not written: call one of close, open, toggle",
		`<appearance click="dark = true">a</appearance>`:                  "dark is not written: call one of set, system, toggle",
		`<appearance click="if (dark) toggle()">a</appearance>`:           "an event calls and assigns",
		`<dropdown>{{ opened = true }}</dropdown>`:                        "a page changes nothing, but in an event",
		`<dropdown><text if="opened">a</text></dropdown>`:                 `content.ui:1:30: if is decided once, when the page is drawn, and "opened" changes after it: show and hide with show`,
		`<dropdown><text for="x of [opened]">a</text></dropdown>`:         "for is decided once",
		`<text>{{ $menu.opened }}</text>`:                                 `content.ui:1:19: no component of this page is called $menu: one writes as="$menu"`,
		`<dropdown as="$menu">{{ $menu }}</dropdown>`:                     "$menu is a component: read what it has, $menu.opened",
		`<dropdown as="$menu">{{ $menu.shown }}</dropdown>`:               "$menu has no shown: it has opened, close, open, toggle",
		`<dropdown as="$menu">{{ $menu.open() }}</dropdown>`:              "$menu.open() does something: an event calls it",
		`<dropdown as="menu">a</dropdown>`:                                "as is a name that begins with $",
		`<dropdown as="$a">a</dropdown><dropdown as="$a">a</dropdown>`:    "two components are called $a",
		`<dropdown for="x of [1]" as="$a">a</dropdown>`:                   "inside a for, $a would be the name of many",
		`<box as="$a">a</box>`:                                            "as is not an attribute of <box>",
		`<dropdown><icon value="{{ opened }}" /></dropdown>`:              "name each one",
		`<dropdown><input value="{{ opened }}" /></dropdown>`:             "value of <input> is drawn once",
		`<dropdown><input checked="{{ opened }}" /></dropdown>`:           "checked of <input> is drawn once",
		`<dropdown><error show="opened">a</error></dropdown>`:             "show of <error> is drawn once",
		`<dropdown><code>{{ opened }}</code></dropdown>`:                  "the text of <code> is drawn once",
		`<dropdown><box keydown:escap="close()">a</box></dropdown>`:       `there is no key escap`,
		`<dropdown><box click:escape="close()">a</box></dropdown>`:        "click waits for no key",
		`<dropdown>{{ opened.constructor }}</dropdown>`:                   "nothing on a page has a constructor",
	} {
		_, err := render.Compile("content.ui", "<content>"+text+"</content>", sides)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s:\n got %v\nwant %s", text, err, want)
		}
	}
	if _, err := render.Compile("content.ui", `<content><appearance>a</appearance></content>`, render.Kit); err == nil || !strings.Contains(err.Error(), "no dark side") {
		t.Errorf("a page with one side has nothing for <appearance> to change, got %v", err)
	}
}

// Một mảnh của site thấy các tên quanh chỗ gọi nó; một giá trị đưa vào nó thì chỉ đưa một lần. Một vùng thì không thấy gì.
func TestLivePieces(t *testing.T) {
	open := func(call, piece string) (string, error) {
		dir := t.TempDir()
		for name, text := range map[string]string{"content.ui": "<content><dropdown>" + call + "</dropdown></content>", "menu-button.ui": piece, "navbar.ui": `<navbar>{{ opened }}</navbar>`} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		page, err := html.Open(dir, dir, sides, &html.Files{})
		if err != nil {
			return "", err
		}
		return draw(page, runtime.Options{}, data(t, `{}`))
	}
	out, err := open(`<menu-button label="a" />`, `<button click="toggle()">{{ label }}{{ opened }}</button>`)
	if want := `<button type="button" data-kitwork-live="1"><span data-kitwork-live="2" data-kitwork-given="[&#34;a&#34;]">afalse</span></button>`; err != nil || !strings.Contains(out, want) {
		t.Errorf("got %s (%v)\nwant %s", out, err, want)
	}
	if _, err := open(`<menu-button label="{{ opened }}" />`, `<button>{{ label }}</button>`); err == nil || !strings.Contains(err.Error(), "an input is given once") {
		t.Errorf("an input that changes: %v", err)
	}
	if _, err := open(`<navbar />`, `<box />`); err == nil || !strings.Contains(err.Error(), "the page reads opened, and is not given it") {
		t.Errorf("a region reads the data of the page: %v", err)
	}
}

// Việc của trang, chưa có ai làm, thì vẫn đợi; tên của component thì không đọc từ dữ liệu.
func TestLaterEvents(t *testing.T) {
	page, err := render.Compile("content.ui", `<content><dropdown>
		<button click="toggle(); save(todo.id)" pointer-enter,focus-in="open()" keydown:enter.prevent="close()">a</button>
		<input input="opened = $event.value" /></dropdown><text>{{ opened }}</text></content>`, render.Kit)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(page.Pending, " "); got != "click input keydown:enter.prevent" {
		t.Errorf("got %q", got)
	}
	_, failure := draw(html.New(page, files), runtime.Options{}, data(t, `{}`))
	if failure == nil || !strings.Contains(failure.Error(), "content.ui:3:62: the page reads opened, and is not given it") {
		t.Errorf("outside a dropdown opened is data, and what waits asks for none: %v", failure)
	}
}

// Trang mở ra như design nói, tới khi người xem chọn.
func TestAppearanceOfTheDesign(t *testing.T) {
	dark, err := sides.With(render.Layer{Appearance: "dark"})
	if err != nil {
		t.Fatal(err)
	}
	out, _, _ := alive(t, dark, `<appearance>{{ mode }} {{ dark ? 'a' : 'b' }}</appearance>`, `{}`)
	for _, want := range []string{`<html lang="vi" data-kitwork-appearance="dark">`, `>dark a</span>`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
}

// Trong một trình duyệt thật: mỗi dòng của kịch bản làm một việc rồi ghi điều nó thấy.
func TestInABrowser(t *testing.T) {
	document, _, own := alive(t, sides, `
		<text id="page">a</text>
		<dropdown as="$menu" click-outside="close()" keydown:escape="close()">
			<button id="button" click="toggle()" expanded="{{ opened }}">{{ opened ? 'close' : 'open' }} {{ name }}<icon id="icon" value="{{ opened ? 'x' : 'menu-2' }}" color="ink" /></button>
			<popover id="popover">
				<dropdown for="n of list"><button id="inner{{ n }}" click="opened = !opened">{{ opened ? n : '' }}</button></dropdown>
			</popover>
		</dropdown>
		<button id="outside" click="$menu.toggle()">a</button>
		<link id="link" value="{{ $menu.opened ? address : '/' }}">a</link>
		<appearance id="appearance" click="toggle()">{{ mode }} {{ dark }}</appearance>
		<box id="scrolled" scrolled:opacity="50">a</box>
		<appearance id="light" click="set('light')">a</appearance>`,
		`{ name: "An", list: [1, 2], address: "javascript:alert(1)" }`)
	got := play(t, document, own, `(async () => {
		const at = (id) => document.getElementById(id), seen = [];
		const see = async (name, act) => {
			act();
			await null; await null;
			seen.push([name, !at("popover").hidden, at("button").ariaExpanded, at("button").textContent.trim(), at("icon").className.trim(),
				at("link").getAttribute("href"), at("inner1").textContent + at("inner2").textContent].join(" | "));
		};
		const key = (name) => () => at("button").dispatchEvent(new KeyboardEvent("keydown", { key: name, bubbles: true }));
		const press = (id) => () => at(id).click();
		await see("start", () => {});
		await see("press", press("button"));
		await see("inside", press("inner2"));
		await see("another key", key("ArrowUp"));
		await see("escape", key("Escape"));
		await see("from outside", press("outside"));
		await see("from outside again", press("outside"));
		await see("press", press("button"));
		await see("elsewhere", press("page"));
		const root = document.documentElement;
		const look = async (id) => { at(id).click(); await null; await null;
			seen.push([id, root.dataset.kitworkAppearance, getComputedStyle(root).colorScheme, at("appearance").textContent, localStorage.getItem("appearance")].join(" | ")); };
		const pale = () => getComputedStyle(at("scrolled")).opacity;
		at("scrolled").style.transition = "none";
		const before = pale();
		root.setAttribute("data-kitwork-scrolled", "");
		seen.push([before, pale()].join(" | "));
		await look("light");
		await look("appearance");
		await fetch("/seen", { method: "POST", body: seen.join("\n") });
	})();`)
	want := []string{
		"start | false | false | open An | color-ink icon-menu-2 | / | ",
		"press | true | true | close An | color-ink icon-x |  | ",
		"inside | true | true | close An | color-ink icon-x |  | 2",
		"another key | true | true | close An | color-ink icon-x |  | 2",
		"escape | false | false | open An | color-ink icon-menu-2 | / | 2",
		"from outside | true | true | close An | color-ink icon-x |  | 2",
		"from outside again | false | false | open An | color-ink icon-menu-2 | / | 2",
		"press | true | true | close An | color-ink icon-x |  | 2",
		"elsewhere | false | false | open An | color-ink icon-menu-2 | / | 2",
		"1 | 0.5",
		"light | light | light | light false | light",
		"appearance | dark | dark | dark true | dark",
	}
	if want := strings.Join(want, "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// play mở document trong một trình duyệt thật, chạy script ở đó sau JavaScript của trang, và trả điều script gửi tới /seen.
// /slow là một trang không tới trước lúc ấy.
func play(t *testing.T, document string, own *html.Files, script string) string {
	t.Helper()
	program := chrome()
	if program == "" {
		t.Skip("there is no browser on this computer")
	}
	seen := make(chan string, 1)
	over, stop := context.WithTimeout(context.Background(), 60*time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if file, found := own.Find(r.URL.Path); found {
			w.Header().Set("Content-Type", file.Type)
			w.Write(file.Content)
			return
		}
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(strings.Replace(document, "</head>", `<script defer src="/play.js"></script></head>`, 1)))
		case "/play.js":
			w.Header().Set("Content-Type", "text/javascript")
			w.Write([]byte(script))
		case "/seen":
			text, _ := io.ReadAll(r.Body)
			seen <- string(text)
		case "/slow":
			<-over.Done()
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	profile, err := os.MkdirTemp("", "kitwork-browser")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { // các tiến trình con của trình duyệt còn giữ file một lát sau khi nó dừng
		for i := 0; i < 100 && os.RemoveAll(profile) != nil; i++ {
			time.Sleep(50 * time.Millisecond)
		}
	}()
	browser := exec.CommandContext(over, program, "--headless", "--disable-gpu", "--no-first-run", "--no-sandbox", "--force-prefers-no-reduced-motion",
		"--window-size=1200,900", "--remote-debugging-port=0", "--user-data-dir="+profile, server.URL)
	if err := browser.Start(); err != nil {
		t.Fatal(err)
	}
	defer browser.Wait()
	defer stop()
	select {
	case got := <-seen:
		return got
	case <-over.Done():
		t.Fatal("the browser did not say what it saw")
		return ""
	}
}

// chrome là một trình duyệt Chromium trên máy này, "" khi không có.
func chrome() string {
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "chrome", "msedge"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	for _, path := range []string{
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
	} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
