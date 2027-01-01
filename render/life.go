package render

import (
	"maps"
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// life là phần sống của một component: các trạng thái và các hàm mà thẻ ấy khai cho mọi thứ viết bên trong nó. Trạng thái
// đổi ở chỗ người xem đang đứng, sau khi trang đã vẽ xong; trang vẽ lần đầu với giá trị đầu của nó.
type life struct {
	states    map[string]func(*compile, *node) value.Value // giá trị đầu
	functions map[string]bool
	still     bool // trạng thái chỉ đổi qua các hàm
}

var lives = map[string]*life{
	"dropdown": {
		states:    beginnings{"opened": starts(value.Boolean(false))},
		functions: words("open close toggle"),
	},
	"appearance": { // lựa chọn của người xem: lúc vẽ chưa ai biết, nên là của design
		states: beginnings{
			"mode": func(c *compile, _ *node) value.Value { return value.String(c.design.Appearance) },
			"dark": func(c *compile, _ *node) value.Value { return value.Boolean(c.design.Appearance == "dark") },
		},
		functions: words("toggle set system"), still: true,
	},
	"tabs": {
		states:    beginnings{"selected": func(c *compile, n *node) value.Value { return value.String(c.strips[n].Selected) }},
		functions: words("select"), still: true,
	},
	"terminal": {states: beginnings{"copied": starts(value.Boolean(false))}, functions: words("copy"), still: true},
	"toast": {
		states: beginnings{
			"notices": starts(value.Array().FreezeShared()), "waiting": starts(value.Number(0)), "paused": starts(value.Boolean(false)),
		},
		functions: words("show info success warning danger loading update dismiss clear act"), still: true,
	},
	"network": {
		states:    beginnings{"connected": starts(value.Boolean(true)), "opened": starts(value.Boolean(false))},
		functions: words("close"), still: true,
	},
}

type beginnings = map[string]func(*compile, *node) value.Value

// starts là một trạng thái luôn bắt đầu bằng v.
func starts(v value.Value) func(*compile, *node) value.Value {
	return func(*compile, *node) value.Value { return v }
}

func (l *life) has(name string) bool { return l.states[name] != nil || l.functions[name] }

// Lives nói e là một component có trạng thái hay hàm mà những gì bên trong nó đọc.
func (e *Element) Lives() bool { return lives[e.Name] != nil }

// alias là một tên $menu: component mang as="$menu", gọi được từ mọi chỗ của trang.
type alias struct {
	slot int
	of   *life // nil khi chưa thấy component nào mang nó
	tabs *Tabs // khi component ấy là một <tabs>
	uses []use
}

// use là một chỗ gọi tên: member là chữ sau dấu chấm.
type use struct {
	at     place
	member string
	event  bool
}

// first là giá trị đầu của một ô không đến từ dữ liệu.
type first struct {
	slot  int
	value value.Value
}

// live mở component n: các tên của nó đứng trong scope, trước mọi tên khác. Trả scope bên ngoài.
func (c *compile) live(n *node) (outside []name) {
	outside = c.scope
	of := lives[n.tag]
	if of == nil {
		return outside
	}
	if len(n.children) == 0 {
		c.fail(n.at, "<%s> is what is written inside it: it holds its interface", n.tag)
	}
	if n.tag == "appearance" && !c.design.Dark() {
		c.fail(n.at, `the pages have no dark side for <appearance> to show: a design.work gives a color one, canvas: { light: "#fff", dark: "#111" }`)
	}
	if n.tag == "tabs" {
		c.strips[n] = c.tabs(n)
	}
	c.scope = slices.Clone(outside)
	c.depth++
	for _, state := range slices.Sorted(maps.Keys(of.states)) {
		slot := c.slot()
		c.firsts = append(c.firsts, first{slot, of.states[state](c, n)})
		c.scope = append(c.scope, name{name: state, slot: slot, of: of, depth: c.depth - 1})
	}
	for _, function := range slices.Sorted(maps.Keys(of.functions)) {
		c.scope = append(c.scope, name{name: function, slot: -1, of: of, depth: c.depth - 1})
	}
	return outside
}

// as là tên của component e, thẻ n, cho cả trang.
func (c *compile) as(e *Element, n *node, a attribute) {
	switch {
	case !strings.HasPrefix(a.value, "$") || a.value == "$event" || !identifier(a.value) || a.value == "$":
		c.fail(a.valueAt, `as is a name that begins with $: as="$menu"`)
	case c.loops > 0:
		c.fail(a.at, "inside a for, %s would be the name of many: a page calls one", a.value)
	}
	named := c.alias(a.value)
	if named.of != nil {
		c.fail(a.valueAt, "two components are called %s", a.value)
	}
	named.of, named.tabs, e.As = lives[e.Name], c.strips[n], a.value
	var keys []string
	var items []value.Value
	for _, state := range slices.Sorted(maps.Keys(named.of.states)) {
		keys, items = append(keys, state), append(items, named.of.states[state](c, n))
	}
	states, _ := value.ObjectOf(keys, items)
	c.firsts = append(c.firsts, first{named.slot, states.FreezeShared()})
}

func (c *compile) alias(name string) *alias {
	if c.aliases[name] == nil {
		c.aliases[name] = &alias{slot: c.slot()}
	}
	return c.aliases[name]
}

// check xem mọi tên $… trang gọi có một component mang nó, và component ấy có chữ được gọi.
func (c *compile) check() {
	for _, name := range slices.Sorted(maps.Keys(c.aliases)) {
		named := c.aliases[name]
		for _, u := range named.uses {
			message := ""
			switch {
			case named.of == nil:
				message = "no component of this page is called " + name + `: one writes as="` + name + `"`
			case u.member == "":
				message = name + " is a component: read what it has, " + name + "." + slices.Min(slices.Collect(maps.Keys(named.of.states)))
			case !named.of.has(u.member):
				message = name + " has no " + u.member + ": it has " + strings.Join(named.of.names(), ", ")
			case named.of.functions[u.member] && !u.event:
				message = name + "." + u.member + "() does something: an event calls it, like click"
			default:
				continue
			}
			panic(failure{&syntax.Error{File: u.at.file, Pos: u.at.at, Message: message}})
		}
	}
}

func (l *life) names() []string {
	return slices.Concat(slices.Sorted(maps.Keys(l.states)), slices.Sorted(maps.Keys(l.functions)))
}

// Event là một sự kiện một phần tử nghe: Name như người viết gõ (pointer-enter), Key là phím nó chờ, "" là phím nào cũng
// được.
type Event struct {
	Name, Key string
	Run       *Script
}

// keys là tên các phím dài hơn một chữ.
var keys = words("escape enter space tab backspace delete arrow-up arrow-down arrow-left arrow-right home end page-up page-down")

// event đọc a như các sự kiện của e; false khi nó cần thứ chưa có: một chữ đi kèm, một sự kiện hay một hàm của trang.
func (c *compile) event(e *Element, a attribute) bool {
	list, key, _ := strings.Cut(a.name, ":")
	names := strings.Split(list, ",")
	for _, event := range names {
		switch {
		case !events[event] || laterEvents[event] || strings.ContainsAny(key, ".(+"), key == "prevent", key == "stop", key == "once":
			return false
		case key != "" && event != "keydown" && event != "keyup":
			c.fail(a.at, "%s waits for no key: only keydown and keyup do", event)
		case key != "" && !keys[key] && len(key) > 1:
			c.fail(a.at, "there is no key %s%s", key, near(key, slices.Sorted(maps.Keys(keys))))
		}
	}
	run := c.handler(a)
	if run == nil {
		return false
	}
	for _, event := range names {
		e.Events = append(e.Events, Event{Name: event, Key: key, Run: run})
	}
	return true
}
