package render

import (
	"regexp"
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/syntax"
)

// Tabs là các tab của một <tabs>: lúc nào cũng có đúng một cái được chọn. Tab là một <button> bên trong nó có
// click="select('tên')", tên viết sẵn. Nội dung của một tab đứng ở đâu trong trang cũng được: đó là phần tử có
// show="$tên.selected == 'tên'", nên <tabs> luôn có tên.
type Tabs struct {
	Selected string // tab trang mở ra với nó
	Keep     string // tên mà lựa chọn của người xem được giữ dưới đó, "" khi không giữ
	List     []*Tab
}

// Tab là một tab. Number đếm từ 1 trong cả trang.
type Tab struct {
	Of     *Tabs
	Name   string
	Number int
	Button *Element
	Panels []*Element // nội dung của nó
}

// selects là click của một tab.
var selects = regexp.MustCompile(`^\s*select\(\s*(?:'([^'\\]+)'|"([^"\\]+)")\s*\)\s*;?\s*$`)

// tabs đọc các tab của <tabs> n trước khi những gì ở trong nó được biên dịch: trang mở ra với tab đầu tiên, hay tab mà
// selected nêu.
func (c *compile) tabs(n *node) *Tabs {
	t := &Tabs{}
	var names []string
	var read func(n *node, looped bool)
	read = func(n *node, looped bool) {
		for _, child := range n.children {
			_, loop := child.attribute("for")
			click, _ := child.attribute("click")
			if found := selects.FindStringSubmatch(click.value); found != nil && child.tag == "button" {
				name := found[1] + found[2]
				if slices.Contains(names, name) {
					c.fail(click.valueAt, "two tabs are called %s", name)
				}
				if looped || loop {
					c.fail(click.valueAt, "a tab is written once, not inside a for")
				}
				c.numbered++
				tab := &Tab{Of: t, Name: name, Number: c.numbered}
				names, t.List, c.buttons[child] = append(names, name), append(t.List, tab), tab
			}
			read(child, looped || loop)
		}
	}
	read(n, false)
	if len(names) == 0 {
		c.fail(n.at, `<tabs> holds its tabs, each a <button click="select('name')">`)
	}
	if _, named := n.attribute("as"); !named {
		c.fail(n.at, `<tabs> has a name, which what a tab shows reads: as="$tab", then show="$tab.selected == '%s'"`, names[0])
	}
	t.Selected = names[0]
	if a, written := n.attribute("selected"); written {
		if t.Selected = a.value; !slices.Contains(names, a.value) {
			c.fail(a.valueAt, "there is no tab %s%s", a.value, near(a.value, names))
		}
	}
	switch a, _ := n.attribute("persist"); a.value {
	case "", "false":
	case "true": // mọi dải có cùng các tab, trên cả site, đi theo một lựa chọn
		slices.Sort(names)
		t.Keep = strings.Join(names, "+")
	default:
		t.Keep = a.value
	}
	return t
}

// panel là một phần tử e chỉ hiện khi tab name của alias được chọn.
type panel struct {
	e           *Element
	alias, name string
	at          place
	many        bool // trong một for: nhiều phần tử, nên không cái nào là nội dung của tab
}

// panel nhận ra show của e là $shell.selected == 'bash'.
func (c *compile) panel(e *Element, a attribute) {
	program := c.parsed(a.valueAt, a.value)
	statement, _ := program.Body[0].(*syntax.ExpressionStatement)
	if statement == nil {
		return
	}
	same, _ := statement.Value.(*syntax.Binary)
	if same == nil || same.Op != "==" && same.Op != "===" {
		return
	}
	left, right := same.Left, same.Right
	if _, literal := left.(*syntax.Literal); literal {
		left, right = right, left
	}
	member, _ := left.(*syntax.Member)
	name, _ := right.(*syntax.Literal)
	if member == nil || member.Name != "selected" || name == nil || name.Kind != syntax.StringLiteral {
		return
	}
	if id, ok := member.Object.(*syntax.Identifier); ok && strings.HasPrefix(id.Name, "$") {
		c.panels = append(c.panels, panel{e: e, alias: id.Name, name: name.Text, at: c.here(a.valueAt), many: c.loops > 0})
	}
}

// pair nối mỗi nội dung với tab của nó, khi đã đọc hết trang.
func (c *compile) pair() {
	for _, p := range c.panels {
		t := c.aliases[p.alias].tabs
		if t == nil {
			continue
		}
		at := slices.IndexFunc(t.List, func(tab *Tab) bool { return tab.Name == p.name })
		if at < 0 {
			var names []string
			for _, tab := range t.List {
				names = append(names, tab.Name)
			}
			panic(failure{&syntax.Error{File: p.at.file, Pos: p.at.at,
				Message: p.alias + " has no tab " + p.name + ": it has " + strings.Join(names, ", ")}})
		}
		if tab := t.List[at]; !p.many {
			p.e.Panel, tab.Panels = tab, append(tab.Panels, p.e)
			c.known(p.e, p.at)
			c.known(tab.Button, p.at)
		}
	}
}

// known từ chối một id chỉ biết lúc vẽ trên một tab hay một nội dung có tab: cái này gọi cái kia bằng id.
func (c *compile) known(e *Element, at place) {
	if id := e.Attribute("id"); id != nil && (len(id.Value) == 0 || !fixed(id.Value)) {
		panic(failure{&syntax.Error{File: at.file, Pos: at.at, Message: "the id of a tab, and of what it shows, is written as it is: each calls the other by it"}})
	}
}
