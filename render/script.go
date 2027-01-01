package render

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/syntax"
)

// Script là một biểu thức, hay việc một sự kiện làm, chạy lại ở chỗ người xem khi trạng thái đổi: nó đọc trạng thái của
// một component. Nó viết bằng chính ngôn ngữ của .ui, là JavaScript, với các tên đã rõ là của ai: this[0] là component
// ngoài cùng quanh nó, this[1] là cái bên trong, this.$menu là component mang tên ấy.
//
// Dữ liệu của trang thì đã vẽ xong: phần nào của biểu thức chỉ đọc dữ liệu được tính một lần lúc vẽ, và chỉ giá trị ấy đi
// theo (this.given), không phải cả object nó đọc ra từ đó.
type Script struct {
	parts []string // giữa hai phần là một giá trị của given
	given []*expression
}

// String là code của s, khi giá trị đầu tiên của nó là this.given[from].
func (s *Script) String(from int) string {
	var b strings.Builder
	for i, part := range s.parts {
		if i > 0 {
			b.WriteString("this.given[" + strconv.Itoa(from+i-1) + "]")
		}
		b.WriteString(part)
	}
	return b.String()
}

// Given là số giá trị s cần.
func (s *Script) Given() int { return len(s.given) }

// Script là phần chạy lại của một {{ }} hay một điều kiện, nil khi nó chỉ đọc dữ liệu.
func (h *Hole) Script() *Script { return h.expression.script }
func (w *When) Script() *Script { return w.condition.script }

// Rerun là phần chạy lại của h khi nó đứng cạnh một {{ }} đọc trạng thái: chỉ đọc dữ liệu thì là giá trị lúc vẽ.
func (h *Hole) Rerun() *Script {
	if h.expression.script != nil {
		return h.expression.script
	}
	return &Script{parts: []string{"", ""}, given: []*expression{h.expression}}
}

// handler đọc việc một sự kiện làm: các lời gọi và phép gán, cách nhau bằng dấu chấm phẩy. nil khi nó gọi một hàm hay ghi
// một tên không của component nào: đó là việc của trang.
func (c *compile) handler(a attribute) *Script {
	program := c.parsed(a.valueAt, a.value)
	c.handling = true
	defer func() { c.handling = false }()
	w := &writer{c: c, event: true, parts: []string{""}}
	for i, statement := range program.Body {
		run, ok := statement.(*syntax.ExpressionStatement)
		if !ok {
			c.fail(a.valueAt, "an event calls and assigns: toggle(); opened = false")
		}
		if i > 0 {
			w.text(";")
		}
		w.expression(run.Value, nil)
	}
	if w.later {
		return nil
	}
	return w.script()
}

// writer viết một biểu thức thành Script. own trong các hàm của nó là tham số của những hàm đang ở trong.
type writer struct {
	c     *compile
	parts []string
	given []syntax.Expression
	event bool
	later bool // gọi hay ghi một tên mà chưa component nào khai
}

func (w *writer) text(list ...string) {
	for _, s := range list {
		w.parts[len(w.parts)-1] += s
	}
}

func (w *writer) script() *Script {
	s := &Script{parts: w.parts}
	for _, e := range w.given {
		s.given = append(s.given, w.c.function(e))
	}
	return s
}

// touches nói e đọc gì ngoài các tên toàn cục: một thứ chỉ có ở chỗ người xem (trạng thái, tham số của hàm quanh nó), và
// dữ liệu của trang.
func (c *compile) touches(e syntax.Expression, own []string) (live, data bool) {
	c.reads(e, nil, func(id *syntax.Identifier) {
		n, scoped := c.scoped(id.Name)
		switch {
		case slices.Contains(own, id.Name), scoped && n.of != nil:
			live = true
		case scoped:
			data = true
		case strings.HasPrefix(id.Name, "$"):
			live = true
		case !toplevel(id.Name):
			data = true
		}
	})
	return live, data
}

// toplevel là một tên của ngôn ngữ: Math, parseInt, NaN.
func toplevel(name string) bool {
	_, found := global.Table()[name]
	return found || name == "NaN" || name == "Infinity"
}

func (w *writer) expression(e syntax.Expression, own []string) {
	if call, ok := e.(*syntax.Call); ok && w.event { // hàm của trang, trước khi nó bị coi là một giá trị tính trước được
		if id, ok := call.Callee.(*syntax.Identifier); ok && w.ofPage(id.Name, own) {
			w.later = true
			return
		}
	}
	if _, spread := e.(*syntax.Spread); !spread {
		if live, data := w.c.touches(e, own); data && !live && !writes(e) {
			w.given = append(w.given, e)
			w.parts = append(w.parts, "")
			return
		}
	}
	switch e := e.(type) {
	case *syntax.Literal:
		w.text(literal(e))
	case *syntax.Identifier:
		w.name(e, own)
	case *syntax.Template:
		w.text("(", quote(e.Parts[0]))
		for i, part := range e.Values {
			w.text("+`${")
			w.expression(part, own)
			w.text("}`+", quote(e.Parts[i+1]))
		}
		w.text(")")
	case *syntax.Array:
		w.text("[")
		w.list(e.Items, own)
		w.text("]")
	case *syntax.Object:
		w.text("({")
		for i, p := range e.Properties {
			if i > 0 {
				w.text(",")
			}
			if _, spread := p.Value.(*syntax.Spread); !spread {
				w.text("[")
				if p.Computed != nil {
					w.expression(p.Computed, own)
				} else {
					w.text(quote(p.Key))
				}
				w.text("]:")
			}
			w.expression(p.Value, own)
		}
		w.text("})")
	case *syntax.Member, *syntax.Index, *syntax.Call:
		w.chain(e, own)
	case *syntax.Chain:
		w.text("(")
		w.chain(e.Value, own)
		w.text(")")
	case *syntax.Unary:
		w.text("(", e.Op, " ")
		w.expression(e.Operand, own)
		w.text(")")
	case *syntax.Binary:
		w.binary(e.Left, e.Op, e.Right, own)
	case *syntax.Logical:
		w.binary(e.Left, e.Op, e.Right, own)
	case *syntax.Conditional:
		w.text("(")
		w.expression(e.Condition, own)
		w.text("?")
		w.expression(e.Then, own)
		w.text(":")
		w.expression(e.Otherwise, own)
		w.text(")")
	case *syntax.Spread:
		w.text("...")
		w.expression(e.Value, own)
	case *syntax.Arrow:
		w.arrow(e, own)
	case *syntax.Assign:
		w.text("(")
		w.target(e.Target, e.Pos, own)
		w.text(e.Op)
		w.expression(e.Value, own)
		w.text(")")
	case *syntax.Update:
		w.text("(")
		if e.Prefix {
			w.text(e.Op)
		}
		w.target(e.Target, e.Pos, own)
		if !e.Prefix {
			w.text(e.Op)
		}
		w.text(")")
	default:
		w.c.refuse(e.At(), "a page cannot read this expression")
	}
}

func (w *writer) binary(left syntax.Expression, op string, right syntax.Expression, own []string) {
	w.text("(")
	w.expression(left, own)
	w.text(" ", op, " ")
	w.expression(right, own)
	w.text(")")
}

func (w *writer) list(items []syntax.Expression, own []string) {
	for i, item := range items {
		if i > 0 {
			w.text(",")
		}
		w.expression(item, own)
	}
}

// chain viết a.b, a[b], a.b(c) từ gốc của nó đi ra: chỉ gốc và các đối số tính trước được, vì một hàm lấy riêng ra khỏi a
// không còn là hàm của a, và một ?. dừng cả chuỗi.
func (w *writer) chain(e syntax.Expression, own []string) {
	optional := func(yes bool, mark string) string {
		if yes {
			return "?."
		}
		return mark
	}
	switch e := e.(type) {
	case *syntax.Member:
		if slices.Contains([]string{"constructor", "__proto__", "prototype"}, e.Name) {
			w.c.refuse(e.Pos, "nothing on a page has a "+e.Name)
		}
		if id, ok := e.Object.(*syntax.Identifier); ok && w.names(id.Name, own) {
			w.use(id, e.Name)
			w.text("this.", id.Name)
		} else {
			w.chain(e.Object, own)
		}
		w.text(optional(e.Optional, "."), e.Name)
	case *syntax.Index:
		w.chain(e.Object, own)
		w.text(optional(e.Optional, ""), "[")
		w.expression(e.Index, own)
		w.text("]")
	case *syntax.Call:
		if e.New {
			w.text("(new ")
			defer w.text(")")
		}
		if id, ok := e.Callee.(*syntax.Identifier); ok {
			w.call(id, own)
		} else {
			w.chain(e.Callee, own)
		}
		w.text(optional(e.Optional, ""), "(")
		w.list(e.Arguments, own)
		w.text(")")
	default:
		w.expression(e, own)
	}
}

// call viết tên của một hàm được gọi.
func (w *writer) call(id *syntax.Identifier, own []string) {
	if n, scoped := w.c.scoped(id.Name); !slices.Contains(own, id.Name) && scoped && n.of != nil && n.of.functions[id.Name] {
		w.text("this[", strconv.Itoa(n.depth), "].", id.Name) // ngoài một sự kiện thì slotOf đã từ chối
		return
	}
	w.expression(id, own)
}

// ofPage nói name không của component nào, không của hàm nào quanh đây, không của ngôn ngữ.
func (w *writer) ofPage(name string, own []string) bool {
	n, scoped := w.c.scoped(name)
	return !slices.Contains(own, name) && (scoped && n.of == nil || !scoped && !toplevel(name))
}

// names nói name là tên một component mang (as="$menu").
func (w *writer) names(name string, own []string) bool {
	return strings.HasPrefix(name, "$") && name != "$event" && w.ofPage(name, own)
}

// use ghi một chỗ gọi tên ấy, để check xem khi đã đọc hết trang.
func (w *writer) use(id *syntax.Identifier, member string) {
	named := w.c.alias(id.Name)
	named.uses = append(named.uses, use{at: place{w.c.file, id.Pos}, member: member, event: w.event})
}

// name viết một tên chỉ có ở chỗ người xem, hay của ngôn ngữ.
func (w *writer) name(id *syntax.Identifier, own []string) {
	n, scoped := w.c.scoped(id.Name)
	switch {
	case slices.Contains(own, id.Name):
		w.text(id.Name)
	case scoped: // của một component: dữ liệu đã được tính trước
		if n.of.functions[id.Name] {
			w.c.refuse(id.Pos, id.Name+" is a function: call it from an event, "+id.Name+"()")
		}
		w.text("this[", strconv.Itoa(n.depth), "].", id.Name)
	case id.Name == "$event":
		w.later = true
	case w.names(id.Name, own):
		w.use(id, "")
	default:
		w.text(id.Name)
	}
}

// target viết chỗ một phép gán ghi vào: chỉ trạng thái của một component đổi được.
func (w *writer) target(e syntax.Expression, at syntax.Pos, own []string) {
	switch e := e.(type) {
	case *syntax.Identifier:
		n, scoped := w.c.scoped(e.Name)
		switch {
		case slices.Contains(own, e.Name) || !scoped || n.of == nil:
			w.later = true
		case len(n.of.functions) == 0:
			w.c.refuse(e.Pos, e.Name+" is not written: it is one of a list")
		case n.of.still || n.of.functions[e.Name]:
			w.c.refuse(e.Pos, e.Name+" is not written: call one of "+strings.Join(n.of.names()[len(n.of.states):], ", "))
		default:
			w.name(e, own)
		}
	case *syntax.Member, *syntax.Index:
		if live, _ := w.c.touches(e, own); !live {
			w.later = true
			return
		}
		w.chain(e, own)
	default:
		w.c.refuse(at, "an event writes one name at a time: opened = false")
	}
}

func (w *writer) arrow(e *syntax.Arrow, own []string) {
	inside := slices.Clone(own)
	var defaults []syntax.Expression
	for _, p := range e.Parameters {
		inside = declares(inside, &defaults, p.Name, p.Pattern, p.Default)
	}
	w.text("((")
	for i, p := range e.Parameters {
		if i > 0 {
			w.text(",")
		}
		w.parameter(p.Name, p.Pattern, p.Default, p.Rest, inside)
	}
	w.text(")=>")
	w.expression(e.Body.(syntax.Expression), inside) // một hàm của trang là một biểu thức (reads)
	w.text(")")
}

func (w *writer) parameter(name string, pattern *syntax.Pattern, value syntax.Expression, rest bool, own []string) {
	if rest {
		w.text("...")
	}
	if pattern == nil {
		w.text(name)
	} else {
		w.pattern(pattern, own)
	}
	if value != nil {
		w.text("=")
		w.expression(value, own)
	}
}

func (w *writer) pattern(p *syntax.Pattern, own []string) {
	open, end := "{", "}"
	if p.List {
		open, end = "[", "]"
	}
	w.text(open)
	at := 0
	for i, property := range p.Properties {
		if i > 0 {
			w.text(",")
		}
		switch {
		case p.List: // [a, , b]: khoá là chỗ của nó
			to, _ := strconv.Atoi(property.Key)
			w.text(strings.Repeat(",", max(to-at, 0)))
			at = to + 1
		case !property.Rest:
			w.text("[", quote(property.Key), "]:")
		}
		w.parameter(property.Name, property.Pattern, property.Default, property.Rest, own)
	}
	w.text(end)
}

// writes nói trong e, ngoài các hàm của nó, có một phép gán.
func writes(e syntax.Expression) bool {
	switch e.(type) {
	case *syntax.Assign, *syntax.Update:
		return true
	}
	return false
}

func literal(e *syntax.Literal) string {
	switch e.Kind {
	case syntax.NullLiteral:
		return "null"
	case syntax.BooleanLiteral:
		return strconv.FormatBool(e.Truth)
	case syntax.NumberLiteral:
		if math.IsInf(e.Num, 0) {
			return "Infinity"
		}
		return "(" + strconv.FormatFloat(e.Num, 'g', -1, 64) + ")"
	case syntax.StringLiteral:
		return quote(e.Text)
	}
	return "undefined"
}

// quote là một chuỗi của JavaScript; <, > và & thành \u003c…, nên nó đứng trong HTML được.
func quote(s string) string {
	text, _ := json.Marshal(s)
	return string(text)
}
