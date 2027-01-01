package render_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

// Các component: mỗi cái thành thẻ của trình duyệt, class của chúng cũng xem ở đây.
func TestComponents(t *testing.T) {
	const ld = `<script type="application/ld+json">{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[`
	step := func(position, name, item string) string {
		return `{"@type":"ListItem","position":` + position + `,"name":"` + name + `","item":"` + item + `"}`
	}
	for _, c := range []struct{ name, text, given, want string }{
		{"a breadcrumb written by hand", `<breadcrumb gap="2" medium:show="false" id="b"><item gap="2"><link value="/"><icon value="home" /><text>Trang  chủ</text></link><icon value="chevron-right" /></item>
			<item><link value="/mon">Món</link><text>/</text></item><item><text>Cà phê</text></item></breadcrumb>`, `{}`,
			`<nav class="medium:show-false" id="b" aria-label="Vị trí trang"><ol class="breadcrumb flex-row gap-2" role="list">` +
				`<li class="flex-row gap-2"><a class="flex-row" href="/"><i class="icon-home" aria-hidden="true"></i><span>Trang  chủ</span></a><i class="icon-chevron-right" aria-hidden="true"></i></li>` +
				`<li class="flex-row"><a href="/mon">Món</a><p>/</p></li><li class="flex-row"><p aria-current="page">Cà phê</p></li></ol></nav>` +
				ld + step("1", "Trang chủ", "https://quan.vn/") + "," + step("2", "Món", "https://quan.vn/mon") + "," + step("3", "Cà phê", "https://quan.vn/mon/7") + `]}</script>`},
		{"a breadcrumb from data, its last step a link", `<breadcrumb alt="{{ alt }}"><item for="c of list"><link value="{{ c.url }}">{{ c.name }}</link></item></breadcrumb>`,
			`{ alt: "Đường", list: [{ url: "/mon", name: "</script>" }, { url: "/mon/7", name: "b" }] }`,
			`<nav aria-label="Đường"><ol class="breadcrumb flex-row" role="list"><li class="flex-row"><a href="/mon">&lt;/script&gt;</a></li><li class="flex-row"><a href="/mon/7" aria-current="page">b</a></li></ol></nav>` +
				ld + step("1", `\u003c/script\u003e`, "https://quan.vn/mon") + "," + step("2", "b", "https://quan.vn/mon/7") + `]}</script>`},
		{"a step that goes nowhere safe has no address", `<breadcrumb><item><link value="{{ to }}">a</link></item></breadcrumb>`, `{ to: "javascript:x" }`,
			`<nav aria-label="Vị trí trang"><ol class="breadcrumb flex-row" role="list"><li class="flex-row"><a>a</a></li></ol></nav>` + ld + `{"@type":"ListItem","position":1,"name":"a"}]}</script>`},
		{"a breadcrumb of no step", `<breadcrumb><item for="c of list"><link value="/">{{ c }}</link></item></breadcrumb>`, `{ list: [] }`,
			`<nav aria-label="Vị trí trang"><ol class="breadcrumb flex-row" role="list"></ol></nav>`},
		{"the last step by a condition", `<breadcrumb><item if="a"><text>a</text></item><item if="!a"><text>b</text></item></breadcrumb>`, `{ a: false }`,
			`<nav aria-label="Vị trí trang"><ol class="breadcrumb flex-row" role="list"><li class="flex-row"><p aria-current="page">b</p></li></ol></nav>` + ld + step("1", "b", "https://quan.vn/mon/7") + `]}</script>`},
		{"two breadcrumbs", `<breadcrumb for="x of list"><item><text>{{ x }}</text></item></breadcrumb>`, `{ list: ["a", "b"] }`,
			`<nav aria-label="Vị trí trang"><ol class="breadcrumb flex-row" role="list"><li class="flex-row"><p aria-current="page">a</p></li></ol></nav>` + ld + step("1", "a", "https://quan.vn/mon/7") + `]}</script>` +
				`<nav aria-label="Vị trí trang"><ol class="breadcrumb flex-row" role="list"><li class="flex-row"><p aria-current="page">b</p></li></ol></nav>` + ld + step("1", "b", "https://quan.vn/mon/7") + `]}</script>`},
		{"a list outside a breadcrumb is a column", `<list><item><text>a</text></item></list>`, `{}`, `<ul class="flex-column" role="list"><li class="flex-column"><p>a</p></li></ul>`},

		{"an accordion", "<accordion>\n  <box click=\"toggle()\" flex=\"row\" padding=\"4\"><text>a</text><icon value=\"chevron-down\" opened:rotate=\"180\" /></box>\n  <text>b</text>\n</accordion>", `{}`,
			`<details class="flex-column"><summary class="flex-row padding-4"><p>a</p><i class="icon-chevron-down opened:rotate-180" aria-hidden="true"></i></summary><p>b</p></details>`},
		{"an accordion open from data", `<accordion for="o of list" opened="{{ o }}"><text click="toggle(); track()">a</text></accordion><accordion opened="true"><text click="toggle()">b</text></accordion>`, `{ list: [true, false] }`,
			`<details class="flex-column" open><summary>a</summary></details><details class="flex-column"><summary>a</summary></details><details class="flex-column" open><summary>b</summary></details>`},
		{"a heading stands in the header", `<accordion><text heading="3" click="toggle()" padding="2">a</text><text heading="4">b</text></accordion>`, `{}`,
			`<details class="flex-column"><summary><h3 class="padding-2">a</h3></summary><h4>b</h4></details>`},
		{"an accordion in the content of another", `<accordion><text click="toggle()">a</text><accordion><text click="toggle()">b</text></accordion></accordion>`, `{}`,
			`<details class="flex-column"><summary>a</summary><details class="flex-column"><summary>b</summary></details></details>`},
	} {
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
		out, failure := compile(t, "<content>"+c.text+"</content>").Draw(m, data(t, c.given), html.Head{Origin: "https://quan.vn", Path: "/mon/7"})
		m.Release()
		_, got, _ := strings.Cut(string(out), `<main class="flex-column">`)
		got, _, _ = strings.Cut(got, "</main>")
		if failure.IsInvalid() || got != c.want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", c.name, got, failure, c.want)
		}
	}
}

func TestComponentErrors(t *testing.T) {
	for text, want := range map[string]string{
		`<breadcrumb><icon value="x" /></breadcrumb>`:                                               "content.ui:1:22: a <breadcrumb> holds its steps, each an <item>: put <icon> inside one",
		`<breadcrumb>a</breadcrumb>`:                                                                "<breadcrumb> holds elements, not text",
		`<breadcrumb><item><icon value="x" /></item></breadcrumb>`:                                  "is a <link>, or a <text> for the page being read",
		`<breadcrumb><item><text>a</text></item><item><link value="/">b</link></item></breadcrumb>`: "content.ui:1:22: only the last step",
		`<breadcrumb><item for="x of l"><text>a</text></item></breadcrumb>`:                         "only the last step",
		`<accordion />`:                                                                                        "begins with its header",
		`<accordion>a</accordion>`:                                                                             "<accordion> holds elements, not text",
		`<accordion><text>a</text></accordion>`:                                                                `content.ui:1:21: the first element of an <accordion> is its header`,
		`<accordion><text click="save()">a</text></accordion>`:                                                 "is its header",
		`<accordion><button click="toggle()">a</button></accordion>`:                                           "a card or a text, not <button>",
		`<accordion><text if="a" click="toggle()">a</text></accordion>`:                                        "is always there: write if on",
		`<accordion><text show="a" click="toggle()">a</text></accordion>`:                                      "is always there: write show on",
		`<accordion><box click="toggle()"><icon value="x" /></box></accordion>`:                                "needs words, or an icon with alt",
		`<accordion><box click="toggle()"><box><text>a</text><link value="/">b</link></box></box></accordion>`: "is already what is pressed: put <link> in the content",
		`<accordion opened="yes"><text click="toggle()">a</text></accordion>`:                                  `opened is "true", "false" or one {{ }}`,
		`<accordion name="x"><text click="toggle()">a</text></accordion>`:                                      "name is not an attribute of <accordion>",
	} {
		if _, err := render.Compile("content.ui", "<content>"+text+"</content>", render.Kit); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s\n got %v\nwant it to hold %s", text, err, want)
		}
	}
	for text, want := range map[string]string{"toggle()": "", " toggle() ; track(id)": "click"} {
		page, err := render.Compile("content.ui", `<content><accordion><box click="`+text+`"><icon value="x" alt="a" /></box></accordion></content>`, render.Kit)
		if err != nil || strings.Join(page.Pending, " ") != want {
			t.Errorf("%s: %v, pending %v", text, err, page)
		}
	}
}
