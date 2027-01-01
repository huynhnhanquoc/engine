// Package html vẽ một trang .ui thành một tài liệu HTML. Open đi cây giao diện của render một lần: chữ không đổi gộp lại
// và escape sẵn, chỗ có dữ liệu là một lỗ. Draw điền các lỗ.
package html

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/highlight"
)

// Page là một trang sẵn sàng vẽ thành HTML: chỉ đọc, nhiều goroutine vẽ cùng lúc được.
type Page struct {
	page *render.Page
	root []operation
}

// Open đọc trang của thư mục dir, trong khung gần nhất tính từ dir lên root (render.Open), rồi ghi CSS và phông của nó vào
// files.
func Open(dir, root string, design *render.Design, files *Files) (*Page, error) {
	page, err := render.Open(dir, root, design)
	if err != nil {
		return nil, err
	}
	return New(page, files), nil
}

const (
	before = ">\n<head>\n<meta charset=\"utf-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n"
	after = "\n</html>\n"
)

// New chuẩn bị page để vẽ thành HTML. Gốc <view> là <body>; trang không có khung thì đứng một mình trong <body>.
func New(page *render.Page, files *Files) *Page {
	body := block{sheet: newSheet(page.Design), program: &program{components: map[string]bool{}, alone: map[string]bool{}, drawn: map[*render.Tabs]int{}}}
	root, _ := page.Root.(*render.Element)
	framed := root != nil && root.Name == "view"
	if !framed {
		body.write("<body>")
	}
	body.node(page.Root)
	if !framed {
		body.write("</body>")
	}
	var out block
	out.write(`<!doctype html>` + "\n" + `<html lang="vi"`)
	appearance := body.program.components["appearance"]
	if appearance && page.Design.Appearance != "system" { // trang mở ra thế nào, tới khi người xem chọn
		out.write(` data-kitwork-appearance="` + page.Design.Appearance + `"`)
	}
	out.write(before)
	out.add(head{})
	if appearance {
		out.write(remember)
	}
	if body.sheet.scrolled {
		body.program.alone["scrolled"] = true
	}
	out.write(links(body.sheet, files) + body.program.links(files) + "</head>\n")
	out.add(body.list...)
	out.write(after)
	return &Page{page: page, root: out.list}
}

// links là các dòng <head> gọi phông và CSS. Phần chung (phông, màu, dáng mỗi thẻ) là một file mọi trang cùng hình thức
// dùng lại, phần riêng của trang là file thứ hai.
func links(own *sheet, files *Files) string {
	fonts, body := faces(own.design, files)
	html := `<link rel="preload" href="` + body + `" as="font" type="font/woff2" crossorigin>` + "\n"
	html += `<link rel="stylesheet" href="` + files.css("site", fonts+ground(own.design)) + `">` + "\n"
	if len(own.rules) > 0 {
		html += `<link rel="stylesheet" href="` + files.css("page", own.String()) + `">` + "\n"
	}
	return html
}

// tags là thẻ HTML của mỗi thẻ .ui. <text>, <quote> và <code> chọn thẻ theo chỗ đứng (tagOf).
var tags = map[string]string{
	"view": "body", "header": "header", "footer": "footer", "navbar": "nav", "content": "main", "overlay": "div",
	"sidebar": "aside", "tabbar": "nav",
	"section": "section", "box": "div", "card": "div", "grid": "div", "list": "ul", "item": "li", "empty": "li",
	"text": "p", "code": "code", "quote": "blockquote", "time": "time", "badge": "span",
	"link": "a", "button": "button", "icon": "i", "image": "img",
	"breadcrumb": "nav", "accordion": "details", "dropdown": "div", "popover": "div", "appearance": "button",
	"tabs": "div", "terminal": "div", "toast": "div", "network": "div", "progressbar": "div",
	"form": "form", "field": "div", "label": "label", "hint": "p", "error": "p",
	"input": "input", "select": "select", "option": "option", "textarea": "textarea",
}

func init() {
	for _, name := range render.Elements() {
		if tags[name] == "" {
			panic("html draws no <" + name + ">")
		}
	}
}

// always là các thuộc tính một thẻ có khi người viết không tự viết.
var always = map[string][][2]string{
	"list":       {{"role", "list"}}, // Safari thôi coi một danh sách không dấu đầu dòng là danh sách, trừ khi nó tự nói
	"empty":      {{"role", "status"}},
	"button":     {{"type", "button"}}, // một nút làm điều nó nói, không tự gửi form quanh nó
	"appearance": {{"type", "button"}},
	"image":      {{"loading", "lazy"}, {"decoding", "async"}},
	"tabs":       {{"role", "tablist"}},
	// chồng thông báo là một vùng có tên, F8 đưa focus vào đó; từng thông báo thì vùng ở tails đọc, một lần
	"toast":       {{"role", "region"}, {"aria-label", "Thông báo"}, {"aria-keyshortcuts", "F8"}, {"tabindex", "-1"}},
	"network":     {{"role", "status"}},
	"progressbar": {{"role", "progressbar"}, {"aria-label", "Đang chuyển trang"}, {"hidden", ""}},
}

// names là thuộc tính HTML của một thuộc tính .ui khi tên khác nhau, theo "thẻ tên"; "" là không viết ra: nó đã chọn thẻ,
// hay element vẽ nó theo cách khác.
var names = map[string]string{
	"link value": "href", "image value": "src", "time value": "datetime", "button expanded": "aria-expanded",
	"text heading": "", "text strikethrough": "", "link exact": "", "textarea value": "", "select value": "",
	"error show": "", "icon value": "", "code language": "",
	"accordion opened": "open",
	"tabs selected":    "", "tabs persist": "", "toast place": "", "toast transition": "", "network place": "", "network transition": "",
	"progressbar thickness": "",
	"terminal typing":       "data-kitwork-typing", "toast limit": "data-kitwork-limit",
	"network delay": "data-kitwork-delay", "network duration": "data-kitwork-duration", "progressbar delay": "data-kitwork-delay",
}

// block gom các việc vẽ nối tiếp: chữ không đổi đứng cạnh nhau thành một.
type block struct {
	list      []operation
	sheet     *sheet          // CSS của cả trang
	program   *program        // JavaScript của cả trang
	moving    *moving         // phần tử mà thẻ mở của nó đang được viết
	field     *field          // <field> đang đứng trong
	choice    bool            // đang đứng trong một <select value>
	crumb     *crumb          // <breadcrumb> đang đứng trong
	header    *render.Element // phần đầu của <accordion> đang đứng trong
	terminal  bool            // đang đứng trong một <terminal>: mỗi <code> là một lệnh
	blueprint bool            // đang viết khuôn của một phần tử (grow)
	container []render.Look   // container của <view>, khi đang đứng ngay trong nó
}

// within là một block rỗng ở cùng chỗ đứng.
func (b *block) within() block {
	inner := *b
	inner.list = nil
	return inner
}

func (b *block) write(html string) { b.add(static(html)) }

func (b *block) add(list ...operation) {
	for _, o := range list {
		if text, ok := o.(static); ok && len(b.list) > 0 {
			if last, ok := b.list[len(b.list)-1].(static); ok {
				b.list[len(b.list)-1] = last + text
				continue
			}
		}
		b.list = append(b.list, o)
	}
}

// inside là các việc vẽ của những nút bên trong chỗ b đang đứng.
func (b *block) inside(nodes ...render.Node) []operation {
	body := b.within()
	for _, n := range nodes {
		body.node(n)
	}
	return body.list
}

// node viết một nút của cây.
func (b *block) node(n render.Node) {
	switch n := n.(type) {
	case render.Text:
		b.write(string(appendEscaped(nil, string(n))))
	case *render.Hole:
		b.add((*hole)(n))
	case *render.When:
		b.add(&when{when: n, body: b.inside(n.Body)})
	case *render.Each:
		if n.Script() != nil {
			b.grow(n)
			return
		}
		b.add(&each{each: n, body: b.inside(n.Body)})
	case *render.Element:
		b.element(n)
	default:
		panic(fmt.Sprintf("html draws no %T", n))
	}
}

// element viết một phần tử. Một <field>, một <select value>, một component là một chỗ đứng mới: những thẻ bên trong nối với nó.
func (b *block) element(e *render.Element) {
	b.given(e)
	inner := b.within()
	switch {
	case e.Name == "field":
		inner.field = fieldOf(e)
		inner.tag(e)
		b.add(&numbered{inner.list})
	case e.Name == "select" && e.Attribute("value") != nil:
		inner.choice = true
		inner.tag(e)
		b.add(&chosen{value: b.inside(e.Attribute("value").Value...), body: inner.list})
	case e.Name == "breadcrumb":
		b.breadcrumb(e)
	case e.Name == "item" && b.crumb != nil && b.crumb.item == nil:
		inner.crumb = crumbOf(e)
		inner.tag(e)
		b.add(inner.list...)
	case e.Name == "accordion":
		inner.header = e.Children[0].(*render.Element)
		inner.tag(e)
		b.add(inner.list...)
	case e == b.header && e.Attribute("heading") != nil: // <summary> chứa được một tiêu đề, chứ không là nó
		inner.header = nil
		b.write("<summary>")
		inner.tag(e)
		b.add(inner.list...)
		b.write("</summary>")
	default:
		inner.terminal = b.terminal || e.Name == "terminal"
		inner.tag(e)
		b.add(inner.list...)
	}
}

// given đặt đầu vào của e khi nó là gốc của một mảnh của site.
func (b *block) given(e *render.Element) {
	if len(e.Given) > 0 {
		b.add((*given)(e))
	}
}

func (b *block) tag(e *render.Element) {
	name := tagOf(e)
	if e == b.header {
		name = "summary"
	}
	if b.terminal && e.Name == "code" && e.Inline {
		b.prompt(e)
	}
	e, backdrop := b.backdrop(e)
	b.moving = &moving{}
	b.write("<" + name)
	b.class(e)
	outer := b.container
	defer func() { b.container = outer }()
	b.container = nil
	if e.Name == "view" { // nền của <body> rộng hết màn hình, các vùng thẳng hàng theo container
		b.container = slices.DeleteFunc(slices.Clone(e.Looks), func(l render.Look) bool { return l.Name != "container" })
	}
	for _, a := range e.Attributes {
		b.attribute(e, a)
	}
	for _, own := range always[e.Name] {
		if e.Attribute(own[0]) == nil && (own[0] != "aria-label" || !named(e)) {
			b.write(" " + own[0] + `="` + own[1] + `"`)
		}
	}
	if e.Name == "icon" {
		if value := e.Attribute("value"); value != nil {
			if _, written := value.Value[0].(render.Text); value.Words == nil && (!written || len(value.Value) > 1) {
				b.add(&icon{b.inside(value.Value...)}) // viết sẵn thì là một class
			}
		}
		if !named(e) {
			b.write(` aria-hidden="true"`) // không có tên: hình trang trí, chữ bên cạnh đã nói
		} else if e.Attribute("role") == nil {
			b.write(` role="img"`)
		}
	}
	if e.Name == "option" && b.choice && e.Attribute("selected") == nil {
		if value := e.Attribute("value"); value != nil {
			b.add(&choice{b.inside(value.Value...)})
		} else {
			b.add(&choice{b.inside(e.Children...)}) // không có value thì chữ của nó là giá trị
		}
	}
	b.tabbed(e)
	if b.field != nil {
		b.field.attributes(b, e)
	}
	if b.crumb != nil {
		b.crumb.attributes(b, e)
	}
	b.live(e)
	if e.Name == "error" {
		b.problem(e)
		return
	}
	b.write(">")
	if backdrop != nil {
		b.moving = &moving{}
		b.write("<div")
		b.class(backdrop)
		b.live(nil)
		b.write(` aria-hidden="true"></div>`)
	}
	if name == "pre" {
		if b.terminal {
			b.prompt(e)
		}
		b.write("<code>")
	}
	if e.Name == "image" || e.Name == "input" {
		return // HTML không đóng hai thẻ này
	}
	if e.Name == "textarea" {
		b.write("\n") // trình duyệt bỏ một dòng mới ở đầu: dòng này, không phải dòng của giá trị
		if value := e.Attribute("value"); value != nil {
			b.add(b.inside(value.Value...)...)
		}
	}
	if language := e.Attribute("language"); language != nil {
		b.code(language, e.Children)
	} else {
		b.add(b.children(e.Children)...)
	}
	if name == "pre" {
		b.write("</code>")
	}
	b.write(tails[e.Name] + "</" + name + ">")
	b.kept(e)
}

// backdrop tách nền của <view> ra một phần tử riêng khi nền ấy là một dải màu: lớp đứng yên sau cả trang (reboot.css).
func (b *block) backdrop(e *render.Element) (rest, backdrop *render.Element) {
	background := func(l render.Look) bool { return l.Name == "background" }
	if e.Name != "view" || !slices.ContainsFunc(e.Looks, func(l render.Look) bool {
		return background(l) && slices.ContainsFunc(append(l.Words, l.Value), func(v string) bool {
			color, _ := render.ParseColor(v)
			_, found := b.sheet.design.Gradient(color)
			return found
		})
	}) {
		return e, nil
	}
	rest = &render.Element{Name: e.Name, Attributes: e.Attributes, Children: e.Children}
	backdrop = &render.Element{Name: "backdrop"}
	for _, l := range e.Looks {
		if background(l) {
			backdrop.Looks = append(backdrop.Looks, l)
		} else {
			rest.Looks = append(rest.Looks, l)
		}
	}
	return rest, backdrop
}

// code viết chữ của một <code language>: mỗi loại chữ một <span>. Có {{ }} bên trong thì đọc lúc vẽ.
func (b *block) code(language *render.Attribute, text []render.Node) {
	source := ""
	for _, part := range append(slices.Clone(language.Value), text...) {
		if _, hole := part.(*render.Hole); hole {
			for _, kind := range render.Kinds() {
				b.sheet.kind(kind)
			}
			b.add(&code{language: b.inside(language.Value...), text: b.inside(text...)})
			return
		}
	}
	for _, part := range text {
		source += string(part.(render.Text))
	}
	tokens := highlight.Tokenize(string(language.Value[0].(render.Text)), source)
	for _, token := range tokens {
		if token.Kind != highlight.Plain {
			b.sheet.kind(token.Kind.String())
		}
	}
	b.write(string(appendTokens(nil, tokens)))
}

// containers là các thẻ xếp những gì ở trong nó thành cột khi không viết flex; rows thì thành hàng.
var (
	containers = flags(`view header footer navbar content overlay sidebar tabbar section box card list item empty
		form field quote accordion dropdown popover tabs terminal toast network`)
	rows = flags("button badge breadcrumb appearance")
	// shared là các thẻ có chung thẻ HTML với thẻ khác: tên của nó cũng là một class, để reboot.css vẽ đúng nó
	shared = flags("card badge field hint error backdrop breadcrumb popover toast network progressbar")
	// bands là các vùng của khung nhận container của <view>; overlay là một lớp nằm trên, không phải một dải của trang
	bands = flags("header footer navbar content sidebar tabbar")
)

func flags(list string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(list) {
		set[word] = true
	}
	return set
}

// class viết thuộc tính class của e: các chữ của engine, rồi mỗi thuộc tính trình bày một class.
func (b *block) class(e *render.Element) {
	var classes []string
	if shared[e.Name] {
		classes = append(classes, e.Name)
	}
	var fromData []operation
	if value := e.Attribute("value"); e.Name == "icon" && value != nil && value.Words != nil {
		fromData = append(fromData, b.word("icon-", value.Words, value.Value))
		for _, name := range value.Words {
			b.sheet.icon(name)
		}
	} else if e.Name == "icon" && value != nil && len(value.Value) == 1 {
		if name, written := value.Value[0].(render.Text); written {
			classes = append(classes, b.sheet.icon(string(name)))
		}
	}
	has := func(name string) bool {
		return slices.ContainsFunc(e.Looks, func(l render.Look) bool { return l.Name == name && l.Width == "" && len(l.States) == 0 })
	}
	switch {
	case has("flex"):
	case b.crumb != nil && e == b.crumb.item:
		classes = append(classes, "flex-row")
	case e.Name == "grid":
		classes = append(classes, "grid")
	case containers[e.Name]:
		classes = append(classes, "flex-column")
	case rows[e.Name], e.Name == "link" && holds(e.Children, func(*render.Element) bool { return true }):
		classes = append(classes, "flex-row")
	}
	if holds(e.Children, func(child *render.Element) bool {
		return child.Name == "popover" || slices.ContainsFunc(child.Looks, func(l render.Look) bool { return l.Name == "place" })
	}) {
		classes = append(classes, "place-anchor")
	}
	if e.Name == "toast" || e.Name == "network" {
		classes = append(classes, floating(e)...)
	}
	looks := e.Looks
	if e.Name == "progressbar" {
		looks = append(slices.Clone(looks), render.Look{Name: "height", Value: cmp.Or(word(e, "thickness"), "1") + "px"})
	}
	if e.Name == "view" {
		looks = slices.DeleteFunc(slices.Clone(looks), func(l render.Look) bool { return l.Name == "container" })
	}
	if bands[e.Name] && !slices.ContainsFunc(looks, func(l render.Look) bool { return l.Name == "container" || l.Name == "max-width" }) {
		looks = slices.Concat(looks, b.container)
	}
	for _, look := range looks {
		if len(look.Targets) > 0 && !slices.Contains(look.Targets, "website") {
			continue
		}
		if look.Hole == nil {
			classes = append(classes, b.sheet.class(e, look, look.Value))
			continue
		}
		for _, word := range look.Words {
			b.sheet.class(e, look, word)
		}
		fromData = append(fromData, b.word(prefix(look)+look.Name+"-", look.Words, []render.Node{look.Hole}))
	}
	if len(classes)+len(fromData) > 0 {
		b.write(` class="` + strings.Join(classes, " "))
		b.add(fromData...)
		b.write(`"`)
	}
}

// word là một class có chữ sau start đến từ dữ liệu hay từ một trạng thái, là một trong words.
func (b *block) word(start string, words []string, value []render.Node) operation {
	known, names := map[string]bool{}, make([]string, len(words))
	for i, word := range words {
		known[word], names[i] = true, start+word
	}
	if changes(value) {
		b.moving.class(names, b.moving.value(start, value))
		if b.blueprint {
			return static("")
		}
	}
	return &property{open: " " + start, parts: b.inside(value...), allowed: func(value []byte) bool { return known[string(value)] }}
}

// holds nói trong các nút đứng ngay trong một thẻ, kể cả sau if và for, có một phần tử mà match đúng.
func holds(nodes []render.Node, match func(*render.Element) bool) bool {
	return slices.ContainsFunc(nodes, func(n render.Node) bool {
		switch n := n.(type) {
		case *render.When:
			return holds([]render.Node{n.Body}, match)
		case *render.Each:
			return holds([]render.Node{n.Body}, match)
		case *render.Element:
			return match(n)
		}
		return false
	})
}

// problem viết phần còn lại của một <error>, từ sau các thuộc tính của nó.
func (b *block) problem(e *render.Element) {
	p := &problem{body: b.inside(e.Children...)}
	if show := e.Attribute("show"); show != nil {
		p.show = show.When
	}
	p.linked = b.field != nil && b.field.control != nil && e.Attribute("id") == nil
	b.add(p)
	b.write("</p>")
}

// named nói người viết đã đặt tên đọc được cho e.
func named(e *render.Element) bool {
	alt := e.Attribute("alt")
	return alt != nil && len(alt.Value) > 0
}

func tagOf(e *render.Element) string {
	switch {
	case e.Name == "text" && e.Attribute("heading") != nil:
		return "h" + word(e, "heading")
	case e.Name == "text" && word(e, "strikethrough") == "true":
		return "s"
	case e.Name == "text" && e.Inline:
		return "span"
	case e.Name == "quote" && e.Inline:
		return "q"
	case e.Name == "code" && !e.Inline:
		return "pre" // khung của khối; chữ của nó nằm trong một <code>
	}
	return tags[e.Name]
}

// word là giá trị viết sẵn của một thuộc tính mà render không nhận {{ }} (heading, exact); "" khi không viết.
func word(e *render.Element, name string) string {
	if a := e.Attribute(name); a != nil {
		return string(a.Value[0].(render.Text))
	}
	return ""
}

// attribute viết một thuộc tính: không có dữ liệu thì là chữ không đổi (render đã kiểm), có thì hỏi Allowed lúc vẽ.
func (b *block) attribute(e *render.Element, a render.Attribute) {
	name, renamed := names[e.Name+" "+a.Name]
	switch {
	case renamed && name == "":
		return
	case a.Flag:
		if renamed {
			a.Name = name
		}
		b.flag(a)
		return
	case a.Name == "alt" && e.Name != "image":
		if len(a.Value) == 0 {
			return
		}
		name = "aria-label"
	case !renamed:
		name = a.Name
	}
	if changes(a.Value) {
		b.moving.attribute(name, b.moving.value("", a.Value))
		if b.blueprint {
			return
		}
	}
	if period[name] {
		a.Value = []render.Node{render.Text(strconv.FormatFloat(render.Milliseconds(word(e, a.Name)), 'f', -1, 64))}
	}
	open, parts := " "+name+`="`, b.inside(a.Value...)
	if len(parts) == 1 {
		if text, ok := parts[0].(static); ok {
			parts, open = nil, open+string(text)
		}
	}
	if len(parts) == 0 {
		b.write(open + `"`)
	} else {
		b.add(&property{open: open, parts: parts, close: `"`, allowed: a.Allowed})
	}
	if name == "href" {
		b.add(&current{address: b.inside(a.Value...), exact: word(e, "exact") == "true" || b.crumb != nil}) // các bước trước không phải trang đang xem
	}
}

// flag viết một thuộc tính có hay không có. show là ngược lại: phần tử không hiện thì hidden.
func (b *block) flag(a render.Attribute) {
	html := static(" " + a.Name)
	switch a.Name {
	case "show":
		html = " hidden"
	case "new-tab":
		html = ` target="_blank" rel="noopener"`
	}
	if a.When != nil && a.When.Script() != nil {
		name, not := a.Name, "!!"
		if name == "show" {
			name, not = "hidden", "!"
		}
		b.moving.attribute(name, not+b.moving.add(a.When.Script()))
		if b.blueprint {
			return
		}
	}
	if a.When == nil {
		b.add(html)
	} else {
		b.add(&when{when: a.When, body: []operation{html}, not: a.Name == "show"})
	}
}

// field là một <field>: nó nối nhãn, ô nhập, lời gợi ý và lời báo lỗi bằng id, để bấm nhãn là vào ô, và máy đọc màn hình
// đọc cả bốn. control là ô đầu tiên bên trong, hint là lời gợi ý đầu tiên; cái nào có thể vắng mặt vì một if thì không nối
// (nil), cái nào người viết tự đặt id thì id ấy là của họ. Lời báo lỗi chỉ biết lúc vẽ (problem). Id cũng đếm lúc vẽ, vì
// một field trong for là nhiều field.
type field struct {
	control, hint *render.Element
	own           bool // control có id người viết đặt
}

func fieldOf(e *render.Element) *field {
	f := &field{}
	f.look(e.Children)
	f.own = f.control != nil && f.control.Attribute("id") != nil
	if f.hint != nil && f.hint.Attribute("id") != nil {
		f.hint = nil
	}
	return f
}

func (f *field) look(nodes []render.Node) {
	for _, n := range nodes {
		e, ok := n.(*render.Element)
		if !ok || e.Name == "field" || e.Name == "error" {
			continue
		}
		switch e.Name {
		case "input", "select", "textarea":
			if f.control == nil {
				f.control = e
			}
		case "hint":
			if f.hint == nil {
				f.hint = e
			}
		}
		f.look(e.Children)
	}
}

// attributes viết phần của field trên e, một phần tử bên trong nó.
func (f *field) attributes(b *block, e *render.Element) {
	id := func(attribute, suffix string) { b.add(static(" "+attribute+`="`), fieldID{}, static(suffix+`"`)) }
	switch e {
	case f.control:
		hinted := !f.own && f.hint != nil
		if !f.own {
			id("id", "")
		}
		if hinted {
			b.add(static(` aria-describedby="`), fieldID{}, static("-hint"), control{hinted}, static(`"`))
		} else {
			b.add(control{hinted})
		}
	case f.hint:
		id("id", "-hint")
	}
	if e.Name == "label" && f.control != nil && !f.own {
		id("for", "")
	}
}
