// Package render đọc giao diện viết bằng .ui: bản thiết kế, chưa phải HTML. Open đọc trang của một thư mục một lần
// thành cây giao diện (Page), mỗi biểu thức là một hàm của core, cùng ngôn ngữ với .work; Drawing giữ một lượt vẽ. Gói
// không biết cây ấy thành gì: một bộ vẽ (render/html) đi cây và viết ra thứ của nó. Gói cũng không biết request, context
// hay tenant.
package render

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/syntax"
)

// Page là một trang đã biên dịch: chỉ đọc, nhiều goroutine vẽ cùng lúc được.
type Page struct {
	Root    Node
	Design  *Design
	Pending []string // các chữ trang viết mà chưa bộ vẽ nào vẽ (click, scrolled…), theo thứ tự chữ cái
	file    string
	names   []name // các tên trang đọc từ dữ liệu
	firsts  []first
	slots   int // số ô của một lượt vẽ: các tên trên, rồi biến của mỗi for
}

// Node là một nút của cây: Text, *Hole, *Element, *When hay *Each.
type Node interface{ node() }

// Text là chữ không đổi, như người viết gõ.
type Text string

// Hole là một {{ }}.
type Hole struct {
	expression *expression
	at         place
}

// Element là một thẻ của .ui, tên và thuộc tính đã kiểm theo bảng elements.
type Element struct {
	Name       string
	Attributes []Attribute
	Looks      []Look
	Events     []Event
	As         string // tên của component cho cả trang ($menu), "" khi không có
	Children   []Node
	Inline     bool    // đứng trong một dòng chữ
	Given      []Input // khi nó là gốc của một mảnh của site: Drawing.Give đặt chúng trước khi vẽ nó
	Tabs       *Tabs   // khi nó là một <tabs>
	Tab        *Tab    // khi nó là một tab, một <button> trong <tabs>
	Panel      *Tab    // khi nó là nội dung của tab ấy
}

// Attribute là thuộc tính name của e, nil khi e không có.
func (e *Element) Attribute(name string) *Attribute {
	for i := range e.Attributes {
		if e.Attributes[i].Name == name {
			return &e.Attributes[i]
		}
	}
	return nil
}

// Attribute là một thuộc tính của Element.
//
// Value là giá trị, ghép từ Text và *Hole. Allowed nói giá trị đã ghép có dùng được không; khi giá trị có dữ liệu bên
// trong, bộ vẽ hỏi nó lúc vẽ và bỏ cả thuộc tính khi bị từ chối. nil là gì cũng được.
//
// Một thuộc tính có hay không có (disabled, show) thì Flag đúng và không có Value: When là điều kiện, nil là luôn có.
type Attribute struct {
	Name    string
	Value   []Node
	Allowed func(value []byte) bool
	Words   []string // khi giá trị đổi theo một trạng thái và phải nằm trong một danh sách dài: các giá trị nó tự nêu
	Flag    bool
	When    *When
}

// When là if: Body chỉ được vẽ khi điều kiện đúng.
type When struct {
	condition *expression
	Body      Node
}

// Each là for: Body một lần cho mỗi phần tử.
//
// Khi danh sách là một trạng thái (notices của <toast>) thì lúc vẽ nó rỗng, và Body là khuôn của mỗi phần tử sẽ có ở chỗ
// người xem: Script là danh sách, Key là khoá của phần tử, và biến của for là một tầng tên nữa trong this, sau các
// component quanh nó.
type Each struct {
	list        *expression
	item, index int // ô của biến; index là -1 khi không viết
	at          place
	Body        Node

	Item, Index string // tên của biến; Index là "" khi không viết
	Key         *Script
}

// Script là danh sách của e khi nó đổi ở chỗ người xem, nil khi nó là dữ liệu.
func (e *Each) Script() *Script { return e.list.script }

func (Text) node()     {}
func (*Hole) node()    {}
func (*Element) node() {}
func (*When) node()    {}
func (*Each) node()    {}

// place là một chỗ trong một file .ui.
type place struct {
	file string
	at   syntax.Pos
}

func (p place) String() string { return p.file + ":" + p.at.String() }

// Compile biên dịch text, một content.ui đứng một mình; file là tên của nó trong lời báo.
func Compile(file, text string, design *Design) (*Page, error) {
	return compiled(file, design, func(c *compile) Node {
		c.source = &source{file: file, text: text}
		return c.tree("content")
	})
}

// compiled chạy read rồi nối các biểu thức; file là tên của trang. Lỗi là *syntax.Error, có dòng và cột của file .ui.
func compiled(file string, design *Design, read func(*compile) Node) (page *Page, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			page, err = nil, f.err
		}
	}()
	c := &compile{design: design, pending: map[string]bool{}, read: map[int]bool{}, aliases: map[string]*alias{},
		strips: map[*node]*Tabs{}, buttons: map[*node]*Tab{}}
	tree := read(c)
	c.check()
	c.pair()
	c.link()
	return &Page{Root: tree, Design: design, Pending: slices.Sorted(maps.Keys(c.pending)), file: file, names: c.names, firsts: c.firsts, slots: c.slots}, nil
}

type compile struct {
	*source   // file đang biên dịch
	design    *Design
	dir, root string   // thư mục của trang và gốc site, "" khi biên dịch một file một mình
	open      []string // các file đang ở trong, ngoài cùng trước
	placed    bool     // <content /> đã đứng ở đâu đó

	scope       []name // biến của các for đang ở trong
	names       []name
	slots       int
	expressions []*expression
	pending     map[string]bool
	read        map[int]bool // các ô đã có biểu thức đọc
	elements    int

	aliases  map[string]*alias
	firsts   []first
	depth    int  // số component có trạng thái đang ở trong
	loops    int  // số for đang ở trong
	handling bool // đang đọc một sự kiện

	strips   map[*node]*Tabs // các <tabs> đã đọc, và các tab của chúng
	buttons  map[*node]*Tab
	panels   []panel
	numbered int // số tab đã đếm
}

func (c *compile) slot() int { c.slots++; return c.slots - 1 }

func (c *compile) here(at int) place { return place{c.source.file, c.position(at)} }

// tree biên dịch file đang mở, có gốc là <tag>.
func (c *compile) tree(tag string) *Element {
	root := c.top()
	if root.tag != tag {
		c.fail(root.at, "the root of this file is <%s>, not <%s>", tag, root.tag)
	}
	return c.element(root, elements[tag], false)
}

// top đọc file đang mở và trả gốc của nó. Gốc luôn có mặt: for và if đứng ở chỗ đặt nó hay ở bên trong nó.
func (c *compile) top() *node {
	root := c.parse()
	for _, word := range []string{"for", "if"} {
		if a, written := root.attribute(word); written {
			c.fail(a.at, "the root of a file is always there: write %s inside it", word)
		}
	}
	return root
}

// tag biên dịch một thẻ: for ở ngoài, if hỏi từng phần tử, rồi thẻ. inline là đang ở trong một dòng chữ.
func (c *compile) tag(n *node, inline bool) Node {
	rule, known := elements[n.tag]
	switch {
	case components[n.tag]:
		c.fail(n.at, "<%s> is a component of Kitwork, which this engine does not draw yet", n.tag)
	case !known && !isPiece(n):
		c.fail(n.at, "<%s> is not an element of .ui", n.tag)
	case n.tag == "view":
		c.fail(n.at, "<view> is the root of view.ui, and stands nowhere else")
	}
	loop, looped := n.attribute("for")
	if !looped || standsFor(n) { // một vùng không nhận for: region nói điều đó
		return c.conditional(n, rule, inline)
	}
	item, index, list, at, key, keyAt := c.loop(loop)
	c.loops++
	defer func() { c.loops-- }()
	e := &Each{item: c.slot(), index: -1, at: c.here(at), Item: item, Index: index}
	var row *life
	if c.grows(strings.TrimSpace(list)) {
		row = &life{still: true}
		if a, written := n.attribute("if"); written {
			c.fail(a.at, "this list changes after the page is drawn, and an if is decided once: show and hide with show")
		}
		if keyAt == 0 {
			c.fail(loop.at, `a list that changes knows each of its items by a key: for="%s; key: %s.id"`, loop.value, item)
		}
		e.list = c.expression(at, list)
	} else {
		e.list = c.drawn("for", at, list)
	}
	outer, depth := len(c.scope), c.depth
	if row != nil {
		c.depth++
	}
	c.scope = append(c.scope, name{name: item, slot: e.item, of: row, depth: depth})
	if index != "" {
		e.index = c.slot()
		c.scope = append(c.scope, name{name: index, slot: e.index, of: row, depth: depth})
	}
	if keyAt > 0 { // với một danh sách là dữ liệu thì khoá không để làm gì: chỉ kiểm nó viết đúng
		e.Key = c.expression(keyAt, key).script
	}
	e.Body = c.conditional(n, rule, inline)
	c.scope, c.depth = c.scope[:outer], depth
	return e
}

// grows nói list là một trạng thái đang giữ một danh sách.
func (c *compile) grows(list string) bool {
	n, found := c.scoped(list)
	return found && n.of != nil && slices.ContainsFunc(c.firsts, func(f first) bool { return f.slot == n.slot && f.value.IsArray() })
}

// loop đọc "x of list" hay "x, i of list", và "; key: x.id" sau nó; at và keyAt là byte của list và của khoá (0 khi không
// viết).
func (c *compile) loop(a attribute) (item, index, list string, at int, key string, keyAt int) {
	c.bare(a)
	head, tail, keyed := strings.Cut(a.value, ";")
	if keyed {
		before, after, ok := strings.Cut(tail, ":")
		if !ok || strings.TrimSpace(before) != "key" {
			c.fail(a.valueAt+len(head), `after ; a for takes its key: for="x of list; key: x.id"`)
		}
		key, keyAt = after, a.valueAt+len(head)+1+len(before)+1
	}
	names, list, ok := strings.Cut(head, " of ")
	if !ok {
		c.fail(a.at, `for is written "x of list" or "x, i of list"`)
	}
	item, index, two := strings.Cut(names, ",")
	item, index = strings.TrimSpace(item), strings.TrimSpace(index)
	if !identifier(item) || two && !identifier(index) || item == index {
		c.fail(a.at, `for is written "x of list" or "x, i of list", got %q`, a.value)
	}
	return item, index, list, a.valueAt + len(names) + len(" of "), key, keyAt
}

// bare từ chối {{ }} quanh giá trị của if, show và for: cả giá trị đã là biểu thức.
func (c *compile) bare(a attribute) {
	if strings.HasPrefix(strings.TrimSpace(a.value), "{{") {
		c.fail(a.valueAt, "%s takes its expression without {{ }}", a.name)
	}
}

// isPiece là một thẻ của site: tên của nó có gạch ngang, tên của Kitwork thì không.
func isPiece(n *node) bool { return strings.Contains(n.tag, "-") }

// standsFor là một vùng viết rỗng: chỗ đặt file của nó.
func standsFor(n *node) bool { return regions[n.tag] && n.closed }

func (c *compile) conditional(n *node, rule element, inline bool) Node {
	body := func() Node {
		switch {
		case standsFor(n):
			return c.region(n)
		case isPiece(n):
			return c.piece(n, inline)
		}
		return c.element(n, rule, inline)
	}
	a, written := n.attribute("if")
	if !written {
		return body()
	}
	c.bare(a)
	return &When{condition: c.drawn("if", a.valueAt, a.value), Body: body()}
}

// drawn là biểu thức của một for hay một if: nó quyết định trang có gì khi trang được vẽ, nên không đọc trạng thái nào.
func (c *compile) drawn(word string, at int, code string) *expression {
	e := c.expression(at, code)
	if e.script != nil {
		c.fail(at, "%s is decided once, when the page is drawn, and %q changes after it: show and hide with show", word, strings.TrimSpace(code))
	}
	return e
}

// most là số phần tử nhiều nhất của một trang, đếm trong mã nguồn: một for là một. Vài file gọi nhau nhiều lần thì nhân
// lên rất nhanh, mà trang được đọc trước khi có trần nào của một lượt chạy.
const most = 10_000

func (c *compile) element(n *node, rule element, inline bool) *Element {
	if c.elements++; c.elements > most {
		c.fail(n.at, "the page holds more than %d elements, with every file it calls: draw a list with for", most)
	}
	e := &Element{Name: n.tag, Inline: inline}
	outside := c.live(n)
	e.Tabs, e.Tab = c.strips[n], c.buttons[n]
	if e.Tab != nil {
		e.Tab.Button = e
	}
	defer func() {
		if e.Lives() {
			c.scope = outside
			c.depth--
		}
	}()
	inside := c.scope
	for _, a := range n.attributes {
		if c.scope = inside; lookName(a) == "show" {
			c.scope = outside // hiện hay ẩn cả component là chuyện của chỗ đặt nó
		}
		switch {
		case a.name == "as" && e.Lives():
			c.as(e, n, a)
		case c.event(e, a):
		case a.name == "for", a.name == "if", c.look(e, a):
		case rule.takes[a.name], everywhere[a.name]:
			if written := c.attribute(n.tag, a); written != nil {
				e.Attributes = append(e.Attributes, *written)
			}
			if a.name == "show" {
				c.panel(e, a)
			}
		case pending(rule, a.name):
			c.pending[a.name] = true
		default:
			c.fail(a.at, "%s is not an attribute of <%s>", a.name, n.tag)
		}
	}
	c.scope = inside
	if _, written := n.attribute("show"); n.tag == "popover" && !written {
		if opened, found := c.scoped("opened"); !found || opened.of == nil {
			c.fail(n.at, "a <popover> is shown while the component around it is opened: write it inside a <dropdown>")
		}
		e.Attributes = append(e.Attributes, *c.show(attribute{name: "show", value: "opened", at: n.at, valueAt: n.at}))
	}
	if n.tag == "code" {
		e.Children = c.code(n, inline)
		return e
	}
	c.parts(n)
	if rule.empty && len(n.children) > 0 {
		c.fail(n.children[0].at, "<%s> holds nothing: write <%s … />", n.tag, n.tag)
	}
	for _, child := range n.children {
		if child.tag == "" {
			text := c.interpolate(child.text, child.at)
			if plain[n.tag] {
				c.settled("the text of <"+n.tag+">", child.at, text)
			}
			e.Children = append(e.Children, text...)
		} else {
			e.Children = append(e.Children, c.tag(child, inline || rule.inline))
		}
	}
	return e
}

// attribute biên dịch một thuộc tính theo luật của nó; nil khi nó không để lại gì (disabled="false").
func (c *compile) attribute(tag string, a attribute) *Attribute {
	check := checkOf(tag, a.name)
	switch {
	case a.name == "show":
		written := c.show(a)
		if tag == "error" && written.When.Script() != nil {
			c.fail(a.valueAt, "show of <error> is drawn once: this engine does not change it with a state yet")
		}
		return written
	case check.flag:
		return c.flag(tag, a)
	}
	parts := c.interpolate(a.value, a.valueAt)
	if fixed(parts) {
		if check.allowed != nil && !check.allowed([]byte(a.value)) {
			takes := check.takes
			if check.names != nil {
				takes += near(a.value, check.names())
			}
			c.fail(a.valueAt, "%s=%q: %s", a.name, a.value, takes)
		}
	} else if check.literal {
		c.fail(a.valueAt, "%s=%q: %s, written as it is", a.name, a.value, check.takes)
	}
	written := &Attribute{Name: a.name, Value: parts, Allowed: check.allowed}
	switch {
	case once[tag+" "+a.name]:
		c.settled(a.name+" of <"+tag+">", a.valueAt, parts)
	case check.names != nil && moving(parts): // icon: bộ vẽ phải mang theo từng hình
		if written.Words = quotedIn(a.value, check.allowed); len(written.Words) == 0 {
			c.fail(a.valueAt, "%s=%q changes after the page is drawn: name each one, {{ dark ? 'sun' : 'moon' }}", a.name, a.value)
		}
	}
	return written
}

// once là các thuộc tính, và plain là các thẻ có chữ, mà bộ vẽ chỉ viết một lần: ở chỗ người xem chúng chưa đổi theo một
// trạng thái được.
var (
	once  = flagged("input value, input checked, textarea value, select value, option value, option selected, error show, code language, breadcrumb alt")
	plain = words("option error")
)

func flagged(list string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Split(list, ", ") {
		set[name] = true
	}
	return set
}

// moving nói một trong các {{ }} của parts đọc một trạng thái.
func moving(parts []Node) bool {
	return slices.ContainsFunc(parts, func(p Node) bool { h, hole := p.(*Hole); return hole && h.Script() != nil })
}

// settled từ chối parts khi nó đọc một trạng thái mà what không đổi theo được.
func (c *compile) settled(what string, at int, parts []Node) {
	if moving(parts) {
		c.fail(at, "%s is drawn once: this engine does not change it with a state yet", what)
	}
}

// show là show="điều kiện"; "true" hay "false" viết cứng là một Look, để medium:show="true" đổi lại được nó.
func (c *compile) show(a attribute) *Attribute {
	c.bare(a)
	return &Attribute{Name: a.name, Flag: true, When: &When{condition: c.expression(a.valueAt, a.value)}}
}

// flag là một thuộc tính có hay không có: "true", "false" hay một {{ }}.
func (c *compile) flag(tag string, a attribute) *Attribute {
	switch a.value {
	case "true":
		return &Attribute{Name: a.name, Flag: true}
	case "false":
		return nil
	}
	parts := c.interpolate(a.value, a.valueAt)
	if len(parts) == 1 {
		if hole, ok := parts[0].(*Hole); ok {
			if once[tag+" "+a.name] || a.name == "new-tab" {
				c.settled(a.name+" of <"+tag+">", a.valueAt, parts)
			}
			return &Attribute{Name: a.name, Flag: true, When: &When{condition: hole.expression}}
		}
	}
	c.fail(a.valueAt, `%s is "true", "false" or one {{ }}, got %q`, a.name, a.value)
	return nil
}

// code là chữ của một <code>. Trong một dòng chữ thì như người viết gõ; đứng riêng thì là các dòng của nó, bỏ dòng trống ở
// hai đầu và phần thụt chung mà file thêm vào. Chữ từ {{ }} giữ nguyên.
func (c *compile) code(n *node, inline bool) []Node {
	var parts []Node
	raw := ""
	for _, child := range n.children {
		if child.tag != "" {
			c.fail(child.at, "<code> holds text, not <%s>", child.tag)
		}
		raw += child.text
		text := c.interpolate(child.text, child.at)
		c.settled("the text of <code>", child.at, text)
		parts = append(parts, text...)
	}
	if inline || len(parts) == 0 {
		return parts
	}
	indent := -1
	for _, line := range strings.Split(raw, "\n") {
		if text := strings.TrimLeft(line, " \t"); strings.TrimSpace(text) != "" && (indent < 0 || len(line)-len(text) < indent) {
			indent = len(line) - len(text)
		}
	}
	margin := regexp.MustCompile(fmt.Sprintf(`\n[ \t]{0,%d}`, max(indent, 0)))
	last := len(parts) - 1
	for i, part := range parts {
		text, ok := part.(Text)
		if !ok {
			continue
		}
		s := string(text)
		if i == 0 { // từ dòng đầu có chữ, cũng bỏ thụt như mọi dòng
			blank := s[:len(s)-len(strings.TrimLeft(s, " \t\r\n"))]
			s = "\n" + s[strings.LastIndexByte(blank, '\n')+1:]
		}
		s = margin.ReplaceAllString(s, "\n")
		if i == 0 {
			s = s[1:]
		}
		if i == last {
			s = strings.TrimRight(s, " \t\r\n")
		}
		parts[i] = Text(s)
	}
	return parts
}

// interpolate tách một đoạn chữ thành phần không đổi và các {{ }}.
func (c *compile) interpolate(text string, at int) []Node {
	var parts []Node
	for {
		start := strings.Index(text, "{{")
		if start < 0 {
			if text != "" {
				parts = append(parts, Text(text))
			}
			return parts
		}
		if start > 0 {
			parts = append(parts, Text(text[:start]))
		}
		end := closing(text[start+2:])
		if end < 0 {
			c.fail(at+start, "{{ is never closed with }}")
		}
		code := at + start + 2
		parts = append(parts, &Hole{expression: c.expression(code, text[start+2:start+2+end]), at: c.here(code)})
		skip := start + 2 + end + 2
		text, at = text[skip:], at+skip
	}
}

// fixed là một giá trị không có {{ }}.
func fixed(parts []Node) bool {
	return !slices.ContainsFunc(parts, func(p Node) bool { _, hole := p.(*Hole); return hole })
}

func identifier(s string) bool {
	for i, r := range s {
		if r != '_' && r != '$' && !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return s != ""
}
