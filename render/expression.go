package render

import (
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// expression là một biểu thức của trang: một hàm của core nhận đúng các tên nó đọc, mỗi tên ở một ô của lượt vẽ.
type expression struct {
	arrow    *syntax.Arrow // hàm ấy như cú pháp, trong file nào: chỉ dùng lúc biên dịch (link)
	file     string
	function value.Value
	reads    []int
	script   *Script // nil khi nó chỉ đọc dữ liệu
}

// name là một tên trang đọc từ dữ liệu, ô của nó, và chỗ đọc đầu tiên.
type name struct {
	name string
	slot int
	at   place

	of    *life // component khai nó, nil khi nó là dữ liệu; depth là số component quanh component ấy
	depth int
}

// parsed đọc code ở byte at của file. Nó được phân tích ở đúng chỗ của nó (phần file đứng trước thay bằng khoảng
// trắng), nên mọi lỗi, cả lúc chạy, nêu dòng và cột của file .ui mà core không cần biết gì về .ui.
func (c *compile) parsed(at int, code string) *syntax.Program {
	if strings.TrimSpace(code) == "" {
		c.fail(at, "an expression is empty")
	}
	blank := strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, c.text[:at])
	source := blank + code
	if strings.HasPrefix(strings.TrimSpace(code), "{") {
		// { a: 1 } đứng đầu một câu là một khối lệnh: trong ngoặc nó là object. Ngoặc mở nằm ở chỗ của dấu đứng ngay trước
		source = blank[:len(blank)-1] + "(" + code + ")"
	}
	program, err := syntax.Parse(c.file, source)
	if failed, ok := err.(*syntax.Error); ok && failed.Pos == c.position(at+len(code)) {
		c.fail(at+len(code), "the expression %q ends before it is complete", strings.TrimSpace(code))
	}
	if err != nil {
		panic(failure{err})
	}
	return program
}

func (c *compile) expression(at int, code string) *expression {
	program := c.parsed(at, code)
	var statement *syntax.ExpressionStatement
	if len(program.Body) == 1 {
		statement, _ = program.Body[0].(*syntax.ExpressionStatement)
	}
	if statement == nil {
		c.fail(at, "%q is not one expression: the logic of a page is written in router.work", strings.TrimSpace(code))
	}
	e := c.function(statement.Value)
	if live, _ := c.touches(statement.Value, nil); live {
		// đọc lại lần nữa: compiler nhớ theo từng nút của cây, nên một nút chỉ nằm trong một hàm
		again := c.parsed(at, code).Body[0].(*syntax.ExpressionStatement)
		w := &writer{c: c, parts: []string{""}}
		w.expression(again.Value, nil)
		e.script = w.script()
	}
	return e
}

// function là body như một hàm của các tên nó đọc.
func (c *compile) function(body syntax.Expression) *expression {
	arrow := &syntax.Arrow{Pos: body.At(), Body: body}
	e := &expression{arrow: arrow, file: c.file}
	seen := map[string]bool{}
	c.reads(body, nil, func(id *syntax.Identifier) {
		slot, found := c.slotOf(id)
		if !found || seen[id.Name] {
			return
		}
		seen[id.Name] = true
		e.reads = append(e.reads, slot)
		arrow.Parameters = append(arrow.Parameters, syntax.Parameter{Pos: id.Pos, Name: id.Name})
	})
	c.expressions = append(c.expressions, e)
	return e
}

// slotOf là ô của một tên: biến của for gần nhất, tên toàn cục (không ô nào, compiler biết nó), hay tên của dữ liệu.
func (c *compile) slotOf(id *syntax.Identifier) (int, bool) {
	if n, found := c.scoped(id.Name); found {
		if n.of != nil && n.of.functions[id.Name] {
			c.refuse(id.Pos, id.Name+"() does something: an event calls it, like click")
		}
		c.read[n.slot] = true
		return n.slot, true
	}
	if toplevel(id.Name) {
		return 0, false
	}
	if strings.HasPrefix(id.Name, "$") {
		return c.alias(id.Name).slot, true
	}
	for _, n := range c.names {
		if n.name == id.Name {
			return n.slot, true
		}
	}
	c.names = append(c.names, name{name: id.Name, slot: c.slot(), at: place{c.file, id.Pos}})
	return c.slots - 1, true
}

// scoped là tên name của những gì đang ở trong, cái gần nhất.
func (c *compile) scoped(id string) (name, bool) {
	for i := len(c.scope) - 1; i >= 0; i-- {
		if c.scope[i].name == id {
			return c.scope[i], true
		}
	}
	return name{}, false
}

// reads gọi read với mỗi tên e đọc mà không hàm nào trong e khai; own là các tham số của những hàm đang ở trong.
func (c *compile) reads(e syntax.Expression, own []string, read func(*syntax.Identifier)) {
	each := func(list ...syntax.Expression) {
		for _, e := range list {
			c.reads(e, own, read)
		}
	}
	switch e := e.(type) {
	case *syntax.Literal:
	case *syntax.Identifier:
		if !slices.Contains(own, e.Name) {
			read(e)
		}
	case *syntax.Template:
		each(e.Values...)
	case *syntax.Array:
		each(e.Items...)
	case *syntax.Object:
		for _, p := range e.Properties {
			if p.Computed != nil {
				each(p.Computed)
			}
			each(p.Value)
		}
	case *syntax.Member:
		each(e.Object)
	case *syntax.Index:
		each(e.Object, e.Index)
	case *syntax.Call:
		each(e.Callee)
		each(e.Arguments...)
	case *syntax.Unary:
		if e.Op == "delete" {
			c.refuse(e.Pos, "a page changes nothing")
		}
		each(e.Operand)
	case *syntax.Binary:
		each(e.Left, e.Right)
	case *syntax.Logical:
		each(e.Left, e.Right)
	case *syntax.Conditional:
		each(e.Condition, e.Then, e.Otherwise)
	case *syntax.Chain:
		each(e.Value)
	case *syntax.Spread:
		each(e.Value)
	case *syntax.Arrow:
		inside := own[:len(own):len(own)]
		var defaults []syntax.Expression
		for _, p := range e.Parameters {
			inside = declares(inside, &defaults, p.Name, p.Pattern, p.Default)
		}
		for _, d := range defaults {
			c.reads(d, inside, read)
		}
		body, ok := e.Body.(syntax.Expression)
		if !ok {
			c.refuse(e.Pos, "a function of a page is one expression, (x) => x.name: write { … } in router.work")
		}
		c.reads(body, inside, read)
	case *syntax.Assign:
		if !c.handling || e.Pattern != nil {
			c.refuse(e.Pos, "a page changes nothing, but in an event, one name at a time")
		}
		each(e.Target, e.Value)
	case *syntax.Update:
		if !c.handling {
			c.refuse(e.Pos, "a page changes nothing, but in an event")
		}
		each(e.Target)
	default:
		c.refuse(e.At(), "a page cannot read this expression")
	}
}

func (c *compile) refuse(at syntax.Pos, message string) {
	panic(failure{&syntax.Error{File: c.file, Pos: at, Message: message}})
}

// declares thêm vào names các tên một tham số khai, và vào defaults các giá trị mặc định của nó, qua mọi mẫu lồng.
func declares(names []string, defaults *[]syntax.Expression, name string, pattern *syntax.Pattern, value syntax.Expression) []string {
	if value != nil {
		*defaults = append(*defaults, value)
	}
	if pattern == nil {
		return append(names, name)
	}
	for _, p := range pattern.Properties {
		names = declares(names, defaults, p.Name, p.Pattern, p.Default)
	}
	return names
}

// link biên dịch các biểu thức của mỗi file trong một chương trình trả mảng các hàm của chúng (một chương trình một file,
// để lỗi lúc chạy nêu đúng file), rồi đưa mỗi hàm về chỗ.
func (c *compile) link() {
	files := map[string][]*expression{}
	for _, e := range c.expressions {
		files[e.file] = append(files[e.file], e)
	}
	for file, list := range files {
		arrows := make([]syntax.Expression, len(list))
		for i, e := range list {
			arrows[i], e.arrow = e.arrow, nil
		}
		program := &syntax.Program{File: file, Body: []syntax.Statement{&syntax.Return{Value: &syntax.Array{Items: arrows}}}}
		main, err := compiler.Compile(program, compiler.Options{Globals: global.Table(), Member: runtime.Member})
		if err != nil {
			panic(failure{err})
		}
		m := runtime.Take(runtime.Options{Loading: true, Prototypes: global.Prototypes()})
		functions := m.Run(main)
		if !functions.IsInvalid() {
			functions = functions.FreezeShared()
		}
		m.Release()
		if functions.IsInvalid() {
			panic(failure{functions.Error()})
		}
		for i, function := range functions.Items() {
			list[i].function = function
		}
	}
}
