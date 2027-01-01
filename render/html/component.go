package html

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/render"
)

// breadcrumb viết một <nav> có tên, trong đó là danh sách các bước, rồi cũng đường ấy cho máy tìm kiếm đọc (trail). Tên, id,
// hiện hay ẩn là của cả vùng; dáng là của danh sách.
func (b *block) breadcrumb(e *render.Element) {
	region, steps := &render.Element{}, &render.Element{Name: e.Name, Children: e.Children}
	for _, look := range e.Looks {
		if look.Name == "show" {
			region.Looks = append(region.Looks, look)
		} else {
			steps.Looks = append(steps.Looks, look)
		}
	}
	b.moving = &moving{}
	b.write("<nav")
	b.class(region)
	for _, a := range e.Attributes {
		b.attribute(e, a)
	}
	if !named(e) {
		b.write(` aria-label="Vị trí trang"`)
	}
	b.live(&render.Element{Events: e.Events})
	b.moving = &moving{}
	b.write("><ol")
	b.class(steps)
	b.live(nil)
	b.write(` role="list">`)
	body := b.within()
	body.crumb = &crumb{}
	b.add(&trail{body.inside(e.Children...)})
}

// crumb là chỗ đứng trong một <breadcrumb>: item là bước đang ở trong, nil khi còn ở ngoài các bước. here là chữ gọi tên
// trang đang xem, khi bước ấy không có link.
type crumb struct{ item, here *render.Element }

func crumbOf(item *render.Element) *crumb {
	c := &crumb{item: item}
	if find(item.Children, "link") == nil {
		c.here = find(item.Children, "text")
	}
	return c
}

// attributes viết phần của bước trên e, một phần tử bên trong nó.
func (c *crumb) attributes(b *block, e *render.Element) {
	switch {
	case e == c.here:
		b.write(` aria-current="page"`)
		b.add(&step{name: b.words(e.Children)})
	case e.Name == "link":
		s := &step{name: b.words(e.Children), linked: true}
		if to := e.Attribute("value"); to != nil {
			s.address, s.allowed = b.inside(to.Value...), to.Allowed
		}
		b.add(s)
	}
}

// find là phần tử đầu tiên tên name trong các nút, ở mọi độ sâu.
func find(nodes []render.Node, name string) *render.Element {
	for _, n := range nodes {
		var inside []render.Node
		switch n := n.(type) {
		case *render.When:
			inside = []render.Node{n.Body}
		case *render.Each:
			inside = []render.Node{n.Body}
		case *render.Element:
			if n.Name == name {
				return n
			}
			inside = n.Children
		}
		if found := find(inside, name); found != nil {
			return found
		}
	}
	return nil
}

// words chỉ vẽ chữ của các nút, không vẽ thẻ nào.
func (b *block) words(nodes []render.Node) []operation {
	body := b.within()
	for _, n := range nodes {
		switch n := n.(type) {
		case *render.When:
			body.add(&when{when: n, body: b.words([]render.Node{n.Body})})
		case *render.Each:
			body.add(&each{each: n, body: b.words([]render.Node{n.Body})})
		case *render.Element:
			body.write(" ")
			body.given(n)
			body.add(b.words(n.Children)...)
			body.write(" ")
		default:
			body.node(n)
		}
	}
	return body.list
}

// trail là các bước của một <breadcrumb>. Vẽ xong chúng thì đường ấy được viết lại một lần thành BreadcrumbList của
// schema.org: máy tìm kiếm hiện nó thay cho địa chỉ. Đó là dữ liệu, trình duyệt không chạy nó.
type trail struct{ body []operation }

type listItem struct {
	Type     string `json:"@type"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	Item     string `json:"item,omitempty"`
}

func (t *trail) draw(d *drawing) value.Value {
	d.steps = nil
	failure := d.all(t.body)
	if failure.IsInvalid() {
		return failure
	}
	if failure := static("</ol></nav>").draw(d); failure.IsInvalid() || len(d.steps) == 0 {
		return failure
	}
	// Marshal viết <, > và & thành \u003c, \u003e và \u0026, nên không chữ nào đóng được <script>
	list, _ := json.Marshal(d.steps)
	return static(`<script type="application/ld+json">{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":` +
		string(list) + `}</script>`).draw(d)
}

// step ghi một bước vào đường đang vẽ: chữ của nó và nơi nó trỏ tới, là trang đang xem khi nó không phải một link.
type step struct {
	name, address []operation
	linked        bool
	allowed       func([]byte) bool
}

func (s *step) draw(d *drawing) value.Value {
	name, failure := d.text(s.name)
	if failure.IsInvalid() {
		return failure
	}
	address, failure := d.text(s.address)
	if failure.IsInvalid() {
		return failure
	}
	item := listItem{Type: "ListItem", Position: len(d.steps) + 1, Name: strings.Join(strings.Fields(name), " ")}
	if !s.linked || address != "" && s.allowed([]byte(address)) {
		item.Item = d.head.whole(address)
	}
	d.steps = append(d.steps, item)
	return value.Value{}
}

// whole là address viết đủ, tính từ trang đang xem.
func (h Head) whole(address string) string {
	page, err := url.Parse(h.Origin)
	if err != nil {
		return ""
	}
	page.Path = h.Path
	to, err := page.Parse(address)
	if err != nil {
		return ""
	}
	return to.String()
}

// tails là phần cuối của vài component: chỗ JavaScript của nó viết câu cho trình đọc màn hình. aria-atomic="false" để chỉ
// câu mới được đọc.
var tails = map[string]string{
	"terminal":    `<span class="reader" role="status"></span>`,
	"progressbar": "<div></div>",
	"toast":       `<span class="reader" role="status" aria-atomic="false"></span><span class="reader" role="alert" aria-atomic="false"></span>`,
}

// period là các thuộc tính nhận một khoảng thời gian: JavaScript đọc nó bằng mili giây.
var period = flags("data-kitwork-typing data-kitwork-delay data-kitwork-duration")

// floating là các class của một thông báo: nó đứng ở mép nào của màn hình, và hiện ra thế nào. <network> không viết place
// thì đứng trong trang.
func floating(e *render.Element) (classes []string) {
	place := word(e, "place")
	if place == "" && e.Name == "toast" {
		place = "bottom-right"
	}
	if place != "" {
		classes = append(classes, "floating")
		for _, side := range strings.Split(place, "-") {
			classes = append(classes, "floating-"+side)
		}
	}
	if transition := word(e, "transition"); transition == "fade" || transition == "none" {
		classes = append(classes, "transition-"+transition)
	}
	return classes
}

// prompts là dấu nhắc của mỗi ngôn ngữ người ta gõ trong một terminal; ngôn ngữ khác là chữ của một file, không có dấu nào.
var prompts = map[string]string{"": "$ ", "bash": "$ ", "powershell": "PS> "}

func prompted(language string) string {
	if prompts[language] == "" {
		return ""
	}
	return `<span class="prompt">` + string(appendEscaped(nil, prompts[language])) + "</span>"
}

// prompt viết dấu nhắc trước lệnh e: ở ngoài <code>, nên không bị chép theo.
func (b *block) prompt(e *render.Element) {
	language := e.Attribute("language")
	if language == nil || fixed(language.Value) {
		b.write(prompted(word(e, "language")))
	} else {
		b.add(&prompt{b.inside(language.Value...)})
	}
}

func fixed(parts []render.Node) bool {
	_, written := parts[0].(render.Text)
	return written && len(parts) == 1
}

// tabbed viết phần của một dải tab, của một tab, và của nội dung một tab: cái nào đang được chọn, và cái nào thuộc về cái nào.
func (b *block) tabbed(e *render.Element) {
	if e.Tabs != nil && e.Tabs.Keep != "" {
		b.write(` data-kitwork-tabs="` + string(appendEscaped(nil, e.Tabs.Keep)) + `"`)
	}
	if tab := e.Tab; tab != nil {
		if e.Attribute("id") == nil {
			b.write(` id="` + tabID(tab) + `"`)
		}
		b.write(` role="tab" data-kitwork-tab="` + string(appendEscaped(nil, tab.Name)) + `"`)
		if tab.Name == tab.Of.Selected {
			b.write(` aria-selected="true" tabindex="0"`)
		} else {
			b.write(` aria-selected="false" tabindex="-1"`)
		}
		if len(tab.Panels) > 0 {
			ids := make([]string, len(tab.Panels))
			for i, panel := range tab.Panels {
				ids[i] = panelID(panel)
			}
			b.write(` aria-controls="` + strings.Join(ids, " ") + `"`)
		}
	}
	if e.Panel != nil {
		if e.Attribute("id") == nil {
			b.write(` id="` + panelID(e) + `"`)
		}
		b.write(` role="tabpanel" aria-labelledby="` + tabID(e.Panel) + `" tabindex="0"`)
	}
}

// tabID là id của một tab, panelID là của một nội dung: của người viết khi họ đã đặt.
func tabID(tab *render.Tab) string {
	if tab.Button.Attribute("id") != nil {
		return string(appendEscaped(nil, word(tab.Button, "id")))
	}
	return "kitwork-tab-" + strconv.Itoa(tab.Number)
}

func panelID(panel *render.Element) string {
	if panel.Attribute("id") != nil {
		return string(appendEscaped(nil, word(panel, "id")))
	}
	id := "kitwork-panel-" + strconv.Itoa(panel.Panel.Number)
	for i, other := range panel.Panel.Panels {
		if other == panel && i > 0 {
			id += "-" + strconv.Itoa(i+1)
		}
	}
	return id
}

// chooses đặt lại tab người xem chọn lần trước (browser/tabs.js), trước khi trang được vẽ lên màn hình.
const chooses = `<script>try{for(const l of document.querySelectorAll("[data-kitwork-tabs]")){` +
	`const n=localStorage.getItem("tabs:"+l.dataset.kitworkTabs),t=[...l.querySelectorAll("[data-kitwork-tab]")];` +
	`if(t.some(b=>b.dataset.kitworkTab===n))for(const b of t){const o=b.dataset.kitworkTab===n;b.setAttribute("aria-selected",o);b.tabIndex=o?0:-1;` +
	`for(const i of(b.getAttribute("aria-controls")||"").split(" ")){const p=document.getElementById(i);if(p)p.hidden=!o}}}}catch{}</script>`

// kept viết chooses ngay sau phần tử cuối cùng của một dải tab giữ lựa chọn: dải ấy, hay một nội dung của nó.
func (b *block) kept(e *render.Element) {
	tabs := e.Tabs
	if e.Panel != nil {
		tabs = e.Panel.Of
	}
	if tabs == nil || tabs.Keep == "" {
		return
	}
	last := 1
	for _, tab := range tabs.List {
		last += len(tab.Panels)
	}
	if b.program.drawn[tabs]++; b.program.drawn[tabs] == last {
		b.write(chooses)
	}
}
