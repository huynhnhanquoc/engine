package render_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

// Năm component có JavaScript của riêng mình: tabs, terminal, toast, network, progressbar.

const shells = `<tabs as="$shell" persist="true" alt="Shell"><button click="select('b')">B</button><button id="own" click="select('a')">A</button></tabs>`

func TestMovingComponents(t *testing.T) {
	for _, c := range []struct{ name, text, given, body, script string }{
		{"tabs", shells + `<box show="$shell.selected == 'b'">1</box><box id="mine" show="'a' == $shell.selected">2</box><box show="$shell.selected === 'b'">3</box>`, `{}`,
			`<div class="flex-column" aria-label="Shell" role="tablist" data-kitwork-tabs="a+b" data-kitwork-component="tabs" data-kitwork-live="0">` +
				`<button class="flex-row" type="button" id="kitwork-tab-1" role="tab" data-kitwork-tab="b" aria-selected="true" tabindex="0" aria-controls="kitwork-panel-1 kitwork-panel-1-2" data-kitwork-live="1">B</button>` +
				`<button class="flex-row" id="own" type="button" role="tab" data-kitwork-tab="a" aria-selected="false" tabindex="-1" aria-controls="mine" data-kitwork-live="2">A</button></div>` +
				`<div class="flex-column" id="kitwork-panel-1" role="tabpanel" aria-labelledby="kitwork-tab-1" tabindex="0" data-kitwork-live="3">1</div>` +
				`<div class="flex-column" id="mine" hidden role="tabpanel" aria-labelledby="own" tabindex="0" data-kitwork-live="4">2</div>` +
				`<div class="flex-column" id="kitwork-panel-1-2" role="tabpanel" aria-labelledby="kitwork-tab-1" tabindex="0" data-kitwork-live="5">3</div><script>…</script>`,
			`{as:"$shell"},
{events:[["click","",function(){this[0].select("b")}]]},
{events:[["click","",function(){this[0].select("a")}]]},
{attributes:{"hidden"(){return !(this.$shell.selected == "b")}}},
{attributes:{"hidden"(){return !("a" == this.$shell.selected)}}},
{attributes:{"hidden"(){return !(this.$shell.selected === "b")}}}`},
		{"tabs that keep nothing, and open with another", `<tabs as="$t" selected="b"><button click="select('a')">A</button><button click="select('b')">B</button></tabs>`, `{}`,
			`<div class="flex-column" role="tablist" data-kitwork-component="tabs" data-kitwork-live="0">` +
				`<button class="flex-row" type="button" id="kitwork-tab-1" role="tab" data-kitwork-tab="a" aria-selected="false" tabindex="-1" data-kitwork-live="1">A</button>` +
				`<button class="flex-row" type="button" id="kitwork-tab-2" role="tab" data-kitwork-tab="b" aria-selected="true" tabindex="0" data-kitwork-live="2">B</button></div>`,
			`{as:"$t"},
{events:[["click","",function(){this[0].select("a")}]]},
{events:[["click","",function(){this[0].select("b")}]]}`},
		{"a terminal", `<terminal typing="1.5s"><code>go</code><code language="powershell">dir</code><code language="json">{}</code><code language="{{ language }}">ls</code><text>a <code>b</code></text></terminal>`, `{ language: "powershell" }`,
			`<div class="flex-column" data-kitwork-typing="1500" data-kitwork-component="terminal" data-kitwork-live="0"><pre><span class="prompt">$ </span><code>go</code></pre>` +
				`<pre><span class="prompt">PS&gt; </span><code><span class="code-function">dir</span></code></pre><pre><code><span class="code-punctuation">{}</span></code></pre>` +
				`<pre><span class="prompt">PS&gt; </span><code><span class="code-function">ls</span></code></pre>` +
				`<p>a <span class="prompt">$ </span><code>b</code></p><span class="reader" role="status"></span></div>`,
			`{}`},
		{"a toast", `<toast place="top-left" transition="fade" limit="2" alt="Tin"><card for="notice, i of notices; key: notice.id" gap="{{ wide ? '4' : '2' }}"><text show="notice.title" italic="{{ notice.loading }}">{{ i }} {{ notice.title }} {{ site }}</text><text>{{ site }}</text><button click="act(notice.id)">x</button></card></toast><text>{{ site }}</text>`, `{ wide: false, site: "k" }`,
			`<div class="toast flex-column floating floating-top floating-left transition-fade" data-kitwork-limit="2" aria-label="Tin" role="region" aria-keyshortcuts="F8" tabindex="-1" data-kitwork-component="toast" data-kitwork-live="0">` +
				`<template data-kitwork-live="1"><div class="card flex-column gap-2"><p class="" data-kitwork-live="2"><span data-kitwork-live="3" data-kitwork-given="[&#34;k&#34;]"></span></p><p>k</p><button class="flex-row" type="button" data-kitwork-live="4">x</button></div></template>` +
				`<span class="reader" role="status" aria-atomic="false"></span><span class="reader" role="alert" aria-atomic="false"></span></div><p>k</p>`,
			`{},
{list(){return this[0].notices},item:["notice","i"],key(){return this[1].notice.id}},
{attributes:{"hidden"(){return !this[1].notice.title}},classes:[[["italic-true","italic-false"],function(){return ["italic-",this[1].notice.loading].join("")}]]},
{text(){return [this[1].i," ",this[1].notice.title," ",this.given[0]].join("")}},
{events:[["click","",function(){this[0].act(this[1].notice.id)}]]}`},
		{"a network", `<network place="bottom" transition="none" delay="0" duration="2s"><text show="opened">{{ connected ? 'on' : 'off' }}</text></network><network><text>a</text></network>`, `{}`,
			`<div class="network flex-column floating floating-bottom transition-none" data-kitwork-delay="0" data-kitwork-duration="2000" role="status" data-kitwork-component="network" data-kitwork-live="0"><p hidden data-kitwork-live="1"><span data-kitwork-live="2">on</span></p></div>` +
				`<div class="network flex-column" role="status" data-kitwork-component="network" data-kitwork-live="3"><p>a</p></div>`,
			`{},
{attributes:{"hidden"(){return !this[0].opened}}},
{text(){return [(this[0].connected?"on":"off")].join("")}},
{}`},
	} {
		out, script, _ := alive(t, sides, c.text, c.given)
		_, body, _ := strings.Cut(out, `<body><main class="flex-column">`)
		body = strings.TrimSuffix(body, "</main></body>\n</html>\n")
		if before, after, found := strings.Cut(body, "<script>"); found {
			_, after, _ = strings.Cut(after, "</script>")
			body = before + "<script>…</script>" + after
		}
		if body != c.body {
			t.Errorf("%s:\n got %s\nwant %s", c.name, body, c.body)
		}
		if want := "kitwork.page([\n" + c.script + "\n])\n"; script != want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, script, want)
		}
	}
	out, script, _ := alive(t, sides, `<progressbar color="brand" delay="0" thickness="2" alt="Đợi" />`, `{}`)
	if want := `<div class="progressbar color-brand height-2px" data-kitwork-delay="0" aria-label="Đợi" role="progressbar" hidden=""><div></div></div>`; !strings.Contains(out, want) || script != "" {
		t.Errorf("got %s\nwant %s, and no page script: %s", out, want, script)
	}
}

func TestMovingErrors(t *testing.T) {
	tabs := func(inside string) string {
		return `<tabs as="$t"><button click="select('one')">1</button>` + inside + `</tabs>`
	}
	for text, want := range map[string]string{
		`<tabs as="$t"><button>a</button></tabs>`:                                                    "<tabs> holds its tabs",
		`<tabs><button click="select('one')">a</button></tabs>`:                                      `<tabs> has a name, which what a tab shows reads: as="$tab"`,
		tabs(`<button click="select('one')">2</button>`):                                             "two tabs are called one",
		tabs(`<button for="x of [1]" click="select('b')">2</button>`):                                "a tab is written once, not inside a for",
		`<tabs as="$t" selected="ona"><button click="select('one')">a</button></tabs>`:               "there is no tab ona",
		tabs("") + `<box show="$t.selected == 'two'">a</box>`:                                        "content.ui:1:82: $t has no tab two: it has one",
		tabs("") + `<box id="{{ x }}" show="$t.selected == 'one'">a</box>`:                           "the id of a tab, and of what it shows, is written as it is",
		`<toast><text>a</text></toast>`:                                                              "<toast> holds how a notice looks",
		`<toast><card for="n of notices">a</card></toast>`:                                           "a list that changes knows each of its items by a key",
		`<toast><card for="n of notices; key: n.id" if="n.title">a</card></toast>`:                   "this list changes after the page is drawn, and an if is decided once",
		`<toast><card for="n of notices; key: n.id"><text if="n.title">a</text></card></toast>`:      "if is decided once",
		`<toast><card for="n of notices; key: n.id"><button click="n = 1">a</button></card></toast>`: "it is one of a list",
		`<toast place="middle"><card for="n of notices; key: n.id">a</card></toast>`:                 `place="middle"`,
		`<toast medium:place="top"><card for="n of notices; key: n.id">a</card></toast>`:             "is the same at every width and in every state",
		`<toast limit="11"><card for="n of notices; key: n.id">a</card></toast>`:                     `limit="11"`,
		`<terminal typing="3"><code>a</code></terminal>`:                                             `typing="3"`,
		`<network delay="soon">a</network>`:                                                          `delay="soon"`,
		`<network transition="zoom">a</network>`:                                                     `transition="zoom"`,
		`<progressbar thickness="9" />`:                                                              `thickness="9"`,
		`<progressbar>a</progressbar>`:                                                               "<progressbar>",
	} {
		_, err := render.Compile("content.ui", "<content>"+text+"</content>", sides)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s:\n got %v\nwant %s", text, err, want)
		}
	}
}

// Nội dung của một tab có thể là một mảnh của site.
func TestTabsInAPiece(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"content.ui": `<content>` + shells + `<one-panel show="$shell.selected == 'b'" /></content>`, "one-panel.ui": `<box>1</box>`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	page, err := html.Open(dir, dir, sides, &html.Files{})
	if err != nil {
		t.Fatal(err)
	}
	out, failure := draw(page, runtime.Options{}, data(t, `{}`))
	if failure != nil || !strings.Contains(out, `aria-controls="kitwork-panel-1"`) || !strings.Contains(out, `id="kitwork-panel-1" role="tabpanel"`) {
		t.Errorf("got %s (%v)", out, failure)
	}
}

func TestMovingInABrowser(t *testing.T) {
	document, _, own := alive(t, sides, `
		<progressbar delay="0" /><link id="slow" value="/slow">a</link>
		<text id="paused">{{ $toast.paused }} {{ $toast.waiting }}</text>
		`+shells+`<tabs as="$again" persist="true"><button click="select('a')">1</button><button id="again" click="select('b')">2</button></tabs>
		<box id="b" show="$shell.selected == 'b'">1</box><box id="a" show="$shell.selected == 'a'">2</box>
		<terminal id="terminal" typing="200ms"><code>go run .</code><code show="$shell.selected == 'b'" language="powershell">dir</code><button id="copy" click="copy()">{{ copied }}</button></terminal>
		<dropdown><button id="saved" click="$toast.success('Saved.')">a</button>
			<button id="failed" click="$toast.danger('No.', { title: 'Order' })">a</button>
			<button id="undo" click="$toast.show('Deleted.', { action: { label: 'Undo', click: () => open() } })">{{ opened }}</button>
			<button id="load" click="$toast.loading('…', { id: 'save' })">a</button>
			<button id="done" click="$toast.update('save', 'Saved.', { tone: 'success', duration: '100ms' })">a</button>
			<button id="clear" click="$toast.clear()">a</button></dropdown>
		<toast as="$toast" limit="2"><card for="notice, at of notices; key: notice.id"><text>{{ at }} {{ notice.tone }}{{ notice.loading ? '…' : '' }} {{ notice.title }} {{ notice.message }} {{ notice.count }}</text>
			<button show="notice.action.label" click="act(notice.id)">{{ notice.action.label }}</button><button click="dismiss(notice.id)">x</button><text>{{ $shell.selected }}</text></card></toast>
		<network id="network" delay="50ms" duration="100ms"><text show="opened">{{ connected ? 'on' : 'off' }}</text></network>`, `{}`)
	document = strings.Replace(document, "<head>", `<head><script>localStorage.setItem("tabs:a+b", "a")</script>`, 1)
	got := play(t, document, own, `(async () => {
	const at = (id) => document.getElementById(id), seen = [], wait = (time) => new Promise((done) => setTimeout(done, time));
	const say = (...what) => seen.push(what.join(" | "));
	const press = async (id) => { at(id).click(); await wait(0); };
	const key = (to, name) => to.dispatchEvent(new KeyboardEvent("keydown", { key: name, bubbles: true, cancelable: true }));
	const until = async (test) => { for (let i = 0; i < 200 && !test(); i++) await wait(25); return test(); };
	try {
		const strip = () => [...document.querySelectorAll("[role=tab]")].map((tab) => tab.textContent + (tab.ariaSelected === "true" ? "*" : "") + tab.tabIndex).join(" ");
		const tabs = (name) => say(name, strip(), at("a").hidden, at("b").hidden, localStorage.getItem("tabs:a+b"));
		tabs("kept");
		await press("again"); tabs("the other strip");
		key(document.querySelector("[role=tab]"), "End"); await wait(0); tabs("end"); say(document.activeElement.id);
		dispatchEvent(new StorageEvent("storage", { key: "tabs:a+b", newValue: "b" })); await wait(0); tabs("another window");

		const typed = () => [...(CSS.highlights.get("kitwork-untyped") ?? [])].length;
		say("typing", typed(), await until(() => typed() === 0));
		let copied;
		Object.defineProperty(navigator, "clipboard", { value: { writeText: async (text) => { copied = text; } } });
		await press("copy"); say(JSON.stringify(copied), at("copy").textContent, at("terminal").lastElementChild.textContent);

		const stack = document.querySelector(".toast"), rows = () => [...stack.querySelectorAll(":scope > [data-kitwork-key]:not([data-leaving])")];
		const toast = (name) => say(name, rows().map((row) => row.firstElementChild.textContent.trim()).join(", "), at("paused").textContent);
		await press("saved"); await press("saved"); toast("one sentence twice");
		await press("failed"); await press("saved"); toast("the last to speak is last"); await press("failed");
		await press("again"); await press("own"); await wait(0); say("a row follows more than its list", rows()[0].lastElementChild.textContent);
		await press("copy"); say(JSON.stringify(copied));
		const second = rows()[1]; await press("undo"); toast("two of three");
		say("the row stays", rows()[0] === second);
		await wait(150); say([...stack.querySelectorAll(":scope > .reader")].map((reader) => reader.textContent).join(" / "));
		key(document.body, "F8"); say("F8", document.activeElement === stack); await wait(0); toast("focus");
		rows()[1].querySelector("button").focus();
		await wait(0); rows()[1].querySelector("button").click(); await wait(300); toast("undone"); say(at("undo").textContent);
		say("focus goes on", rows()[1].contains(document.activeElement));
		document.activeElement.blur();
		await press("clear"); await wait(300); toast("clear"); say(stack.querySelectorAll("[data-kitwork-key]").length);
		await press("load"); toast("loading"); await press("done"); toast("done");
		say("closes itself", await until(() => rows().length === 0));

		let line = true;
		Object.defineProperty(navigator, "onLine", { get: () => line });
		const network = () => say(at("network").textContent.trim(), at("network").firstElementChild.hidden);
		network(); line = false; dispatchEvent(new Event("offline")); line = true; dispatchEvent(new Event("online")); await wait(120); network();
		line = false; dispatchEvent(new Event("offline")); await until(() => !at("network").firstElementChild.hidden); network();
		line = true; dispatchEvent(new Event("online")); await wait(0); network(); say(await until(() => at("network").firstElementChild.hidden));

		const bar = document.querySelector(".progressbar");
		say("bar", bar.hidden); at("slow").click(); say(await until(() => !bar.hidden)); await wait(200); say(bar.firstElementChild.offsetWidth > 0);
	} catch (error) { say(error.stack); }
	await fetch("/seen", { method: "POST", body: seen.join("\n") });
})();`)
	want := `kept | B-1 A*0 1*0 2-1 | false | true | a
the other strip | B*0 A-1 1-1 2*0 | true | false | b
end | B-1 A*0 1*0 2-1 | false | true | a
own
another window | B*0 A-1 1-1 2*0 | true | false | a
typing | 1 | true
"go run .\ndir" | true | Đã chép vào bộ nhớ tạm
one sentence twice | 0 success  Saved. 2 | false 0
the last to speak is last | 0 danger Order No. 1, 1 success  Saved. 3 | false 0
a row follows more than its list | a
"go run ."
two of three | 0 danger Order No. 2, 1 info  Deleted. 1 | false 1
the row stays | true
Saved.Saved.Saved.Deleted. Nhấn F8 để tới “Undo”. / Lỗi: Order. No.Lỗi: Order. No.
F8 | true
focus | 0 danger Order No. 2, 1 info  Deleted. 1 | true 1
undone | 0 success  Saved. 3, 1 danger Order No. 2 | true 0
true
focus goes on | true
clear |  | false 0
0
loading | 0 info…  … 1 | false 0
done | 0 success  Saved. 1 | false 0
closes itself | true
on | true
on | true
off | false
on | false
true
bar | true
true
true`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
