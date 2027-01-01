package compiler

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Options là những gì một chương trình được thấy ngoài chính nó.
type Options struct {
	// Imports là những gì file import được, theo chữ viết sau from: một thư viện viết bằng struct ("website"), hay
	// object các export của một file .work đã chạy ("./shop.work", người gọi nạp trước). Tên không có là lỗi biên dịch ở chỗ của import,
	// nêu những gì có (imports.go). nil: file không import được gì.
	Imports map[string]value.Value
	// Globals là các tên toàn cục code thấy (Math, JSON, Number, console…, core/global): nút cấp chúng (vm). nil là
	// không tên toàn cục nào.
	Globals map[string]value.Value
	// Member đọc tên name của một thư viện được import (import { name } from "…"): khoá hay chữ của nó. Nút đưa nó
	// xuống (vm đưa runtime.Member), vì runtime nằm trên compiler (18/12/2026: luật ngôn ngữ gộp vào runtime). nil thì
	// chỉ import * as x được.
	Member func(library value.Value, name string) value.Value
	// Module là file được một file khác import: các export const của nó là kết quả (một object), return ở cấp file là
	// lỗi. Không phải module (application.work) thì export là lỗi: file ấy trả bản thiết kế, không export.
	Module bool
}

// Compile biên dịch program thành Function của thân file. Lỗi là *syntax.Error, có file, dòng và cột.
func Compile(program *syntax.Program, options Options) (main *Function, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			main, err = nil, f.err
		}
	}()
	r := &resolver{
		resolution: &resolution{
			file:         program.File,
			names:        map[*syntax.Identifier]*binding{},
			declared:     map[*syntax.Declaration]*binding{},
			patterns:     map[*syntax.Declaration][]*binding{},
			assigned:     map[*syntax.Assign][]*binding{},
			loopBindings: map[syntax.Statement][]*binding{},
			temps:        map[syntax.Expression]*binding{},
			selves:       map[*syntax.Arrow]*binding{},
			params:       map[*syntax.Arrow][]*binding{},
			functions:    map[syntax.Node]*function{},
		},
		globals: func(name string) (value.Value, bool) {
			v, found := options.Globals[name]
			return v, found
		},
	}
	top := &syntax.Block{Body: program.Body}
	r.program = r.enterFunction(program)
	imports := map[string]*binding{}
	for _, imp := range program.Imports {
		if options.Imports == nil {
			r.fail(imp.Pos, "there is no module %q: this file imports nothing", imp.From)
		}
		add := func(at syntax.Pos, local string, v value.Value) {
			if previous, found := imports[local]; found {
				r.fail(at, "%s is imported twice: first at %s", local, previous.declared)
			}
			imports[local] = &binding{name: local, kind: constantBinding, constant: true, declared: at, value: v}
		}
		if imp.Namespace == "" && len(imp.Names) == 0 { // import "m": module phải có, không gắn tên nào
			if _, err := imported(options.Imports, options.Member, imp.From, ""); err != nil {
				r.fail(imp.Pos, "import %q: %v", imp.From, err)
			}
			continue
		}
		for _, name := range imp.Names {
			v, err := imported(options.Imports, options.Member, imp.From, name.Name)
			if err != nil && name.Name == "default" {
				r.fail(name.Pos, "import %s from %q: %v", name.Local, imp.From, err)
			}
			if err != nil {
				r.fail(name.Pos, "import { %s } from %q: %v", name.Name, imp.From, err)
			}
			add(name.Pos, name.Local, v)
		}
		if imp.Namespace != "" {
			v, err := imported(options.Imports, options.Member, imp.From, "")
			if err != nil {
				r.fail(imp.Pos, "import * as %s from %q: %v", imp.Namespace, imp.From, err)
			}
			add(imp.Pos, imp.Namespace, v)
		}
	}
	for _, s := range program.Body {
		switch s := s.(type) {
		case *syntax.Declaration:
			names := []syntax.PatternProperty{{Pos: s.Pos, Name: s.Name}}
			if s.Pattern != nil {
				names = s.Pattern.Names()
			}
			for _, n := range names {
				if previous, found := imports[n.Name]; found {
					r.fail(n.Pos, "%s is declared twice: first imported at %s", n.Name, previous.declared)
				}
			}
			if s.Export && !options.Module {
				r.fail(s.Pos, "this file exports nothing: it is the program, it returns its blueprint")
			}
		case *syntax.Return:
			if options.Module {
				r.fail(s.Pos, "a file another file imports returns nothing: write export const x = …")
			}
		}
	}
	r.program.blocks = append(r.program.blocks, imports)
	r.block(top, program.Body)
	r.program.blocks = nil
	r.leaveFunction()

	c := &compiler{resolution: r.resolution}
	main = c.function(program, "", 0, func(f *Function) {
		c.lift(top)
		for _, s := range program.Body {
			c.statement(s)
		}
		if options.Module {
			c.exports(program)
		}
	})
	main.File = program.File
	return main, nil
}

// compiler sinh mã cho từng hàm, đọc kết quả của lượt phân giải.
type compiler struct {
	*resolution
	out   *Function
	scope *function
	at    syntax.Pos
	loops []*loop // vòng lặp, switch quanh chỗ đang sinh mã, trong hàm đang sinh mã
	short []int   // các lệnh nhảy của ?. ra cuối chuỗi đang sinh mã
}

// loop là các lệnh nhảy của break, continue trong một vòng lặp, chờ đích của chúng. Một switch (choice) chỉ có break:
// continue trong nó là của vòng lặp quanh nó.
type loop struct {
	breaks, continues []int
	choice            bool
}

// exports là kết quả của một module: object các export const của nó, theo thứ tự viết.
func (c *compiler) exports(program *syntax.Program) {
	count := 0
	for _, s := range program.Body {
		d, ok := s.(*syntax.Declaration)
		if !ok || !d.Export {
			continue
		}
		if d.Pattern == nil {
			c.push(value.String(d.Name))
			c.load(c.declared[d])
			count++
			continue
		}
		for i, n := range d.Pattern.Names() {
			c.push(value.String(n.Name))
			c.load(c.patterns[d][i])
			count++
		}
	}
	c.emit(MAKE, count, Object)
	c.emit(RETURN, 0, 0)
}

// function sinh một Function cho node (thân file hay một hàm mũi tên): body viết các lệnh.
func (c *compiler) function(node syntax.Node, name string, parameters int, body func(*Function)) *Function {
	outer, outerScope := c.out, c.scope
	scope := c.functions[node]
	f := &Function{Name: name, File: c.file, Pos: node.At(), Parameters: parameters, Locals: scope.locals, Cells: scope.cells}
	for _, b := range scope.captures {
		if b.owner == scope.parent {
			f.Captures = append(f.Captures, Capture{FromCell: true, Index: b.cell, Name: b.name})
		} else {
			f.Captures = append(f.Captures, Capture{Index: scope.parent.capture[b], Name: b.name})
		}
	}
	if arrow, ok := node.(*syntax.Arrow); ok {
		f.Syntax = arrow
	}
	outerLoops := c.loops
	c.out, c.scope, c.loops = f, scope, nil
	body(f)
	c.loops = outerLoops
	c.undefined()
	c.emit(RETURN, 0, 0)
	c.out, c.scope = outer, outerScope
	return f
}

func (c *compiler) emit(op Opcode, a, b int) int {
	c.out.Code = append(c.out.Code, Instruction{Op: op, A: int32(a), B: int32(b)})
	c.out.Positions = append(c.out.Positions, c.at)
	return len(c.out.Code) - 1
}

// patch đặt đích của lệnh nhảy ở jump là lệnh kế tiếp.
func (c *compiler) patch(jump int) { c.out.Code[jump].A = int32(len(c.out.Code)) }

// constant là chỉ số của v trong Constants: một giá trị giống hệt đã có thì dùng lại.
func (c *compiler) constant(v value.Value) int {
	for i, k := range c.out.Constants {
		if k.Identical(v) {
			return i
		}
	}
	c.out.Constants = append(c.out.Constants, v)
	return len(c.out.Constants) - 1
}

// push đẩy một hằng; undefined đẩy undefined.
func (c *compiler) push(v value.Value) { c.emit(PUSH, c.constant(v), 0) }
func (c *compiler) undefined()         { c.emit(PUSH, 0, Undefined) }

// lift chuẩn bị ô cho các tên block khai rồi dựng các function của nó, trước câu đầu của block.
func (c *compiler) lift(block syntax.Statement) {
	c.cells(c.scope.lifted[block])
	hoisted := c.scope.hoisted[block]
	for _, d := range hoisted { // hai function gọi nhau: ô của cả hai có trước closure đầu tiên
		c.cells([]*binding{c.declared[d]})
	}
	for _, d := range hoisted {
		c.expressionNamed(d.Init, d.Name)
		c.declare(c.declared[d])
	}
}

// cells tạo ô cho các binding một hàm con thấy được trước khai báo của chúng (early): tới khi khai báo chạy, ô giữ chính
// lỗi mà đọc hay ghi nó sẽ báo. Mọi binding bị bắt khác có ô ngay ở khai báo của nó (declare).
func (c *compiler) cells(bindings []*binding) {
	for _, b := range bindings {
		if b.early {
			c.push(value.Fail(value.NotInitializedCode, "%s is used before its declaration at %s", b.name, b.declared))
			c.emit(STORE, b.cell, FreshCell)
		}
	}
}

// load đẩy giá trị của binding b: LOAD và nơi của nó, hay PUSH một hằng (import, tên toàn cục).
func (c *compiler) load(b *binding) {
	switch {
	case b.kind == constantBinding:
		c.push(b.value)
	case b.owner != c.scope:
		c.emit(LOAD, c.scope.capture[b], Captured)
	case b.captured:
		c.emit(LOAD, b.cell, Cell)
	default:
		c.emit(LOAD, b.slot, Slot)
	}
}

// store lấy đỉnh ghi vào binding b.
func (c *compiler) store(b *binding) {
	switch {
	case b.owner != c.scope:
		c.emit(STORE, c.scope.capture[b], Captured)
	case b.captured:
		c.emit(STORE, b.cell, Cell)
	default:
		c.emit(STORE, b.slot, Slot)
	}
}

func (c *compiler) statement(s syntax.Statement) {
	c.at = s.At()
	switch s := s.(type) {
	case *syntax.Declaration:
		if s.Hoisted {
			return
		}
		if s.Pattern != nil {
			c.expression(s.Init)
			next := 0
			c.destructure(s.Pattern, c.patterns[s], &next, c.declare)
			c.emit(POP, 0, 0)
			return
		}
		if s.Init != nil {
			c.expressionNamed(s.Init, s.Name)
		} else {
			c.undefined()
		}
		c.at = s.Pos
		c.declare(c.declared[s])
	case *syntax.For:
		counter := c.loopBindings[s][0]
		c.cells(c.loopBindings[s])
		c.expression(s.Init.Init)
		c.at = s.Pos
		c.declare(counter)
		start := len(c.out.Code)
		c.expression(s.Test)
		exit := c.emit(FALSE, 0, Pop)
		l := c.enter()
		c.statement(s.Body)
		for _, j := range l.continues {
			c.patch(j)
		}
		if counter.captured {
			// như JavaScript: mỗi vòng một bản của biến đếm, chép trước khi tăng, để closure của vòng trước giữ giá trị của nó
			c.emit(LOAD, counter.cell, Cell)
			c.emit(STORE, counter.cell, FreshCell)
		}
		c.expression(s.Update)
		c.emit(POP, 0, 0)
		c.emit(JUMP, start, 0)
		c.patch(exit)
		c.leave(l)
	case *syntax.ForOf:
		names := c.loopBindings[s]
		list := names[0]
		c.expression(s.Iterable)
		c.at = s.Pos
		c.emit(STORE, list.slot, Slot)
		c.push(value.Number(0))
		c.emit(STORE, names[1].slot, Slot)
		start := c.emit(ITER, 0, list.slot)
		if s.Pattern != nil {
			c.cells(names[2:])
			next := 0
			c.destructure(s.Pattern, names[2:], &next, c.declare)
			c.emit(POP, 0, 0)
		} else {
			c.declare(names[2])
		}
		l := c.enter()
		c.statement(s.Body)
		for _, j := range l.continues {
			c.out.Code[j].A = int32(start)
		}
		c.emit(JUMP, start, 0)
		c.patch(start)
		c.leave(l)
	case *syntax.Switch:
		c.choice(s)
	case *syntax.Break:
		l := c.loops[len(c.loops)-1]
		l.breaks = append(l.breaks, c.emit(JUMP, 0, 0))
	case *syntax.Continue:
		i := len(c.loops) - 1
		for c.loops[i].choice {
			i--
		}
		l := c.loops[i]
		l.continues = append(l.continues, c.emit(JUMP, 0, 0))
	case *syntax.ExpressionStatement:
		c.expression(s.Value)
		c.emit(POP, 0, 0)
	case *syntax.Return:
		if s.Value != nil {
			c.expression(s.Value)
		} else {
			c.undefined()
		}
		c.at = s.Pos
		c.emit(RETURN, 0, 0)
	case *syntax.If:
		c.expression(s.Condition)
		c.at = s.Pos
		otherwise := c.emit(FALSE, 0, 0)
		c.statement(s.Then)
		if s.Else == nil {
			c.patch(otherwise)
			return
		}
		end := c.emit(JUMP, 0, 0)
		c.patch(otherwise)
		c.statement(s.Else)
		c.patch(end)
	case *syntax.Block:
		c.lift(s)
		for _, inner := range s.Body {
			c.statement(inner)
		}
	}
}

// choice viết một switch: giá trị giữ ở một slot ẩn, so === với từng case theo thứ tự viết tới khi khớp, rồi nhảy tới
// thân của case ấy; các thân nối liền nhau, nên một thân không break rơi xuống thân sau. Không case nào khớp thì tới
// default, hay ra ngoài.
func (c *compiler) choice(s *syntax.Switch) {
	held := c.loopBindings[s][0].slot
	c.expression(s.Value)
	c.at = s.Pos
	c.emit(STORE, held, Slot)
	c.lift(s)
	l := c.enter()
	l.choice = true
	entries, otherwise := make([]int, len(s.Cases)), -1
	for i, one := range s.Cases {
		if one.Test == nil {
			otherwise = i
			continue
		}
		c.at = one.Pos
		c.emit(LOAD, held, Slot)
		c.expression(one.Test)
		c.at = one.Pos
		c.emit(COMPARE, Same, 0)
		entries[i] = c.emit(TRUE, 0, Pop)
	}
	if missed := c.emit(JUMP, 0, 0); otherwise >= 0 {
		entries[otherwise] = missed
	} else {
		l.breaks = append(l.breaks, missed)
	}
	for i, one := range s.Cases {
		c.patch(entries[i])
		for _, inner := range one.Body {
			c.statement(inner)
		}
	}
	c.leave(l)
}

// enter mở một vòng lặp hay một switch cho break, continue; leave đặt đích của break: ngay sau nó.
func (c *compiler) enter() *loop {
	l := &loop{}
	c.loops = append(c.loops, l)
	return l
}

func (c *compiler) leave(l *loop) {
	c.loops = c.loops[:len(c.loops)-1]
	for _, j := range l.breaks {
		c.patch(j)
	}
}

// declare lấy đỉnh ghi vào một binding ở khai báo của nó: bị bắt thì vào một ô mới, nên mỗi vòng của một vòng lặp có ô
// riêng; ô đã có từ trước (cells) thì vào ô ấy.
func (c *compiler) declare(b *binding) {
	if b.captured && !b.early {
		c.emit(STORE, b.cell, FreshCell)
		return
	}
	c.store(b)
}

// destructure đọc pattern từ giá trị trên đỉnh (để nó, hay mảng của nó, lại): mỗi khoá hay chỗ GET, undefined thì giá trị mặc định, rồi ghi vào
// tên của nó hay đọc tiếp một pattern lồng. write là declare với các tên mẫu khai, store với các biến đã có.
func (c *compiler) destructure(pattern *syntax.Pattern, bindings []*binding, next *int, write func(*binding)) {
	if pattern.List {
		c.at = pattern.Pos
		c.emit(MAKE, 0, List)
	} else if len(pattern.Properties) == 0 { // {} không đọc khoá nào, nên không GET nào từ chối null
		c.at = pattern.Pos
		c.emit(MAKE, 0, Open)
	}
	for i, p := range pattern.Properties {
		c.at = p.Pos
		c.emit(DUP, 1, 0)
		if p.Target != nil { // như JavaScript: o và k của đích o[k] tính trước, rồi mới đọc giá trị cho nó
			held := c.temps[p.Target].slot
			c.emit(STORE, held, Slot)
			switch target := p.Target.(type) {
			case *syntax.Member:
				c.expression(target.Object)
			case *syntax.Index:
				c.expression(target.Object)
				c.expression(target.Index)
			}
			c.at = p.Pos
			c.emit(LOAD, held, Slot)
		}
		place, _ := strconv.Atoi(p.Key) // của một mẫu List
		if p.Rest && pattern.List {
			c.emit(MAKE, place, Tail)
			write(bindings[*next])
			*next++
			continue
		}
		if p.Rest {
			var taken []string
			for _, before := range pattern.Properties[:i] {
				if !slices.Contains(taken, before.Key) {
					taken = append(taken, before.Key)
				}
			}
			c.emit(MAKE, c.constant(value.Struct(value.NewShape(taken))), Rest)
			write(bindings[*next])
			*next++
			continue
		}
		if pattern.List {
			c.push(value.Number(float64(place)))
			c.emit(GET, 0, Keyed)
		} else {
			c.emit(GET, c.constant(value.String(p.Key)), Named)
		}
		if p.Default != nil {
			c.emit(DUP, 1, 0)
			c.undefined()
			c.emit(COMPARE, Same, 0)
			keep := c.emit(FALSE, 0, Pop)
			c.emit(POP, 0, 0)
			c.expressionNamed(p.Default, p.Name)
			c.patch(keep)
		}
		if p.Pattern != nil {
			c.destructure(p.Pattern, bindings, next, write)
			c.emit(POP, 0, 0)
			continue
		}
		if p.Target != nil {
			c.at = p.Target.At()
			if member, ok := p.Target.(*syntax.Member); ok {
				c.emit(SET, c.constant(value.String(member.Name)), Named)
			} else {
				c.emit(SET, 0, Keyed)
			}
			c.emit(POP, 0, 0)
			continue
		}
		write(bindings[*next])
		*next++
	}
}

// expressionNamed là expression, đặt tên cho một hàm mũi tên được khai thẳng (const f = (…) => …), như JavaScript.
// plainObject là một object của các khoá viết thẳng. Khoá không trùng nhau (gần như luôn vậy): các khoá là một
// value.Shape trong hằng, dựng một lần, mọi object literal này làm ra mượn chung (MAKE Shaped), chỉ các giá trị lên ngăn
// xếp. Một khoá viết hai lần ({ a: 1, a: 2 }: giá trị sau, chỗ của lần đầu) đi đường cặp khoá, giá trị (MAKE Object).
func (c *compiler) plainObject(properties []syntax.Property, at syntax.Pos) {
	if keys := c.shapeValues(properties); keys != nil {
		c.at = at
		c.emit(MAKE, c.constant(value.Struct(value.NewShape(keys))), Shaped)
		return
	}
	for _, p := range properties {
		c.push(value.String(p.Key))
		c.expressionNamed(p.Value, p.Key)
	}
	c.at = at
	c.emit(MAKE, len(properties), Object)
}

// shapeValues viết các giá trị của properties lên ngăn xếp theo thứ tự và trả các khoá của chúng, cho một Shape; nil,
// không viết gì, khi không có khoá nào hay có khoá trùng (khoá sau thắng: một object dựng từng cặp).
func (c *compiler) shapeValues(properties []syntax.Property) []string {
	keys := make([]string, len(properties))
	for i, p := range properties {
		keys[i] = p.Key
		if slices.Contains(keys[:i], p.Key) {
			return nil
		}
	}
	if len(properties) == 0 {
		return nil
	}
	for i, p := range properties {
		c.expressionNamed(p.Value, p.Key)
		// khoá là chính chuỗi của hằng cùng chữ, như tên của một lệnh GET (o.name): hai chuỗi cùng chỗ thì so bằng nhau
		// ngay, không so từng byte; khoá lấy từ cây cú pháp thì mỗi lần đọc thuộc tính so từng byte (guard chậm 4%)
		keys[i] = c.out.Constants[c.constant(value.String(p.Key))].String()
	}
	return keys
}

// object viết một object literal. Không có ... hay [k]: một lệnh MAKE (plainObject). Có: object dựng dần theo thứ tự viết,
// như JavaScript: đoạn đầu là các khoá viết thẳng (plainObject), hay một ...o (MAKE Copy: bản chép mượn khoá của o, chỗ
// cho mọi khoá viết thẳng sau nó); mỗi ...o sau đó chép vào ngay khi gặp (MAKE Merge), mỗi đoạn khoá viết thẳng ghi
// vào (extend). Nên một giá trị viết sau không đổi được cái một ...o trước nó đã chép: { ...o, a: f() } chép o trước
// khi f chạy, như JavaScript (trước 24/11/2026: mọi đoạn tính xong mới gộp, và một object tạm cho mỗi đoạn khoá).
// Một [k]: v ghi vào ngay khi gặp (computed); đứng đầu thì ghi vào một object rỗng.
func (c *compiler) object(e *syntax.Object) {
	properties := e.Properties
	plain := plainRun(properties)
	if plain == len(properties) {
		c.plainObject(properties, e.Pos)
		return
	}
	if spread, ok := properties[0].Value.(*syntax.Spread); ok {
		c.expression(spread.Value)
		written := 0
		for _, p := range properties {
			if _, ok := p.Value.(*syntax.Spread); !ok {
				written++
			}
		}
		c.at = spread.Pos
		c.emit(MAKE, written, Copy)
		plain = 1
	} else {
		c.plainObject(properties[:plain], e.Pos)
	}
	for properties = properties[plain:]; len(properties) > 0; properties = properties[plain:] {
		if spread, ok := properties[0].Value.(*syntax.Spread); ok {
			c.expression(spread.Value)
			c.at = spread.Pos
			c.emit(MAKE, 0, Merge)
			plain = 1
			continue
		}
		if properties[0].Computed != nil {
			c.computed(properties[0])
			plain = 1
			continue
		}
		plain = plainRun(properties)
		c.extend(properties[:plain], e.Pos)
	}
}

// computed viết [k]: v vào object đang dựng ở đỉnh ngăn xếp, như target[k] = v, rồi để lại object. Khoá thành chữ trước
// khi v chạy (một template một phần), như JavaScript: toString của một khoá là object chạy trước v.
func (c *compiler) computed(p syntax.Property) {
	c.emit(DUP, 1, 0)
	c.expression(p.Computed)
	c.at = p.Pos
	c.emit(MAKE, 1, Template)
	c.expression(p.Value)
	if arrow, ok := p.Value.(*syntax.Arrow); ok && arrow.Name == "" {
		c.out.Functions[len(c.out.Functions)-1].Unnamed = true
	}
	c.at = p.Pos
	c.emit(SET, 0, Keyed)
	c.emit(POP, 0, 0)
}

// plainRun là số khoá viết thẳng ở đầu properties, tới ... hay [k] đầu tiên.
func plainRun(properties []syntax.Property) int {
	for i, p := range properties {
		if _, ok := p.Value.(*syntax.Spread); ok || p.Computed != nil {
			return i
		}
	}
	return len(properties)
}

// extend viết một đoạn khoá viết thẳng vào object đang dựng ở đỉnh ngăn xếp: các giá trị rồi MAKE Extend với Shape của
// các khoá, không object tạm. Khoá trùng trong đoạn: một object tạm (khoá sau thắng) rồi MAKE Merge.
func (c *compiler) extend(properties []syntax.Property, at syntax.Pos) {
	if keys := c.shapeValues(properties); keys != nil {
		c.at = at
		c.emit(MAKE, c.constant(value.Struct(value.NewShape(keys))), Extend)
		return
	}
	c.plainObject(properties, at)
	c.at = at
	c.emit(MAKE, 0, Merge)
}

func (c *compiler) expressionNamed(e syntax.Expression, name string) {
	if arrow, ok := e.(*syntax.Arrow); ok {
		c.arrow(arrow, name)
		return
	}
	c.expression(e)
}

var (
	arithmetic  = map[string]Opcode{"+": ADD, "-": SUB, "*": MUL, "/": DIV, "%": MOD, "**": POW}
	comparisons = map[string]int{"<": Less, ">": Greater, "<=": LessEqual, ">=": GreaterEqual, "===": Same, "!==": Different, "==": Equal, "!=": Unequal}
)

// operator viết phép hai ngôi op: một lệnh của phép số, hay COMPARE với loại so sánh làm toán hạng.
func (c *compiler) operator(op string) {
	if o, ok := arithmetic[op]; ok {
		c.emit(o, 0, 0)
		return
	}
	c.emit(COMPARE, comparisons[op], 0)
}

func (c *compiler) expression(e syntax.Expression) {
	c.at = e.At()
	switch e := e.(type) {
	case *syntax.Identifier:
		b := c.names[e]
		if b == nil { // NaN, Infinity
			n := math.NaN()
			if e.Name == "Infinity" {
				n = math.Inf(1)
			}
			c.push(value.Number(n))
			return
		}
		c.load(b)
	case *syntax.Literal:
		switch e.Kind {
		case syntax.UndefinedLiteral:
			c.undefined()
		case syntax.NullLiteral:
			c.push(value.Null())
		case syntax.BooleanLiteral:
			c.push(value.Boolean(e.Truth))
		case syntax.NumberLiteral:
			c.push(value.Number(e.Num))
		case syntax.StringLiteral:
			c.push(value.String(e.Text))
		}
	case *syntax.Template:
		count := 0
		for i, part := range e.Parts {
			if part != "" || len(e.Parts) == 1 {
				c.push(value.String(part))
				count++
			}
			if i < len(e.Values) {
				c.expression(e.Values[i])
				count++
			}
		}
		c.at = e.Pos
		c.emit(MAKE, count, Template)
	case *syntax.Array:
		// không có ...: một MAKE Array; có: các đoạn (mảng của phần tử viết thẳng, hay giá trị trải ra) nối bằng MAKE Join
		segments, plain := 0, 0
		flush := func() {
			if plain > 0 {
				c.emit(MAKE, plain, Array)
				segments, plain = segments+1, 0
			}
		}
		for _, item := range e.Items {
			if spread, ok := item.(*syntax.Spread); ok {
				flush()
				c.expression(spread.Value)
				segments++
				continue
			}
			c.expression(item)
			plain++
		}
		c.at = e.Pos
		if segments == 0 {
			c.emit(MAKE, plain, Array)
			return
		}
		flush()
		c.emit(MAKE, segments, Join)
	case *syntax.Object:
		c.object(e)
	case *syntax.Spread:
		c.fail(e.Pos, "... is written in an array, an object or a call: [...a], { ...o }, f(...a)")
	case *syntax.Update:
		c.update(e)
	case *syntax.Member:
		c.expression(e.Object)
		c.optional(e.Optional)
		c.at = e.Pos
		c.emit(GET, c.constant(value.String(e.Name)), Named)
	case *syntax.Index:
		if member, ok := named(e).(*syntax.Member); ok {
			c.expression(member)
			return
		}
		c.keyed(e, Keyed)
	case *syntax.Call:
		if member, ok := e.Callee.(*syntax.Member); ok {
			c.expression(member.Object)
			c.optional(member.Optional)
			if e.Optional { // a.b?.(…): không có b thì bỏ a, chuỗi là undefined; có thì INVOKE đọc lại nó
				c.at = member.Pos
				c.emit(DUP, 1, 0)
				c.emit(GET, c.constant(value.String(member.Name)), Named)
				present := c.emit(TRUE, 0, Present)
				c.emit(POP, 0, 0)
				c.undefined()
				c.short = append(c.short, c.emit(JUMP, 0, 0))
				c.patch(present)
				c.emit(POP, 0, 0)
			}
			call, apply := INVOKE, Method
			if !c.fixed(member.Object) && !settled(e.Arguments...) { // JavaScript đọc a.b trước các đối số, và một đối số có thể ghi một hàm khác vào a.b
				call, apply = HELD, Ready
				c.at = member.Pos
				c.emit(GET, c.constant(value.String(member.Name)), Held)
			}
			spread := c.arguments(e.Arguments)
			c.at = member.Pos
			if name := c.constant(value.String(member.Name)); spread {
				c.emit(APPLY, apply, name)
			} else {
				c.emit(call, len(e.Arguments), name)
			}
			return
		}
		if index, ok := e.Callee.(*syntax.Index); ok {
			c.keyed(index, Called)
		} else {
			c.expression(e.Callee)
		}
		c.optional(e.Optional)
		spread := c.arguments(e.Arguments)
		c.at = e.Callee.At() // lỗi của lời gọi chỉ vào hàm được gọi, như lỗi của một phương thức chỉ vào tên nó
		if spread {
			c.emit(APPLY, Callee, 0)
		} else {
			c.emit(CALL, len(e.Arguments), 0)
		}
	case *syntax.Chain:
		outer := c.short
		c.short = nil
		c.expression(e.Value)
		for _, jump := range c.short {
			c.patch(jump)
		}
		c.short = outer
	case *syntax.Arrow:
		c.arrow(e, "")
	case *syntax.Unary:
		if e.Op == "delete" {
			c.remove(e.Operand)
			return
		}
		c.expression(e.Operand)
		c.at = e.Pos
		switch e.Op {
		case "!":
			c.emit(NOT, 0, 0)
		case "-":
			c.emit(UNARY, Negate, 0)
		case "+":
			c.emit(UNARY, Plus, 0)
		case "typeof":
			c.emit(UNARY, Typeof, 0)
		case "void":
			c.emit(POP, 0, 0)
			c.undefined()
		}
	case *syntax.Binary:
		c.expression(e.Left)
		c.expression(e.Right)
		c.at = e.Pos
		c.operator(e.Op)
	case *syntax.Logical:
		// đoản mạch: một lệnh nhảy giữ vế trái khi nó quyết định kết quả, bỏ nó khi phải tính vế phải
		c.expression(e.Left)
		c.at = e.Pos
		end := c.decided(e.Op)
		c.expression(e.Right)
		c.patch(end)
	case *syntax.Conditional:
		c.expression(e.Condition)
		c.at = e.Pos
		otherwise := c.emit(FALSE, 0, 0)
		c.expression(e.Then)
		end := c.emit(JUMP, 0, 0)
		c.patch(otherwise)
		c.expression(e.Otherwise)
		c.patch(end)
	case *syntax.Assign:
		c.assign(e)
	default:
		panic(fmt.Sprintf("compiler: no code for %T", e))
	}
}

// keyed đọc a[k]; how là Keyed, hay Called khi nó được gọi ngay.
func (c *compiler) keyed(e *syntax.Index, how int) {
	c.expression(e.Object)
	c.optional(e.Optional)
	c.expression(e.Index)
	c.at = e.Pos
	c.emit(GET, 0, how)
}

// named là o["a"] thành o.a: viết thẳng một tên thì đọc như nhau, và một tên chỉ JavaScript có là lỗi ở cả hai cách viết;
// o[k] thì là một từ điển (runtime getKeyed). Chỉ số (list["0"]) và mọi biểu thức khác để nguyên.
func named(e syntax.Expression) syntax.Expression {
	index, ok := e.(*syntax.Index)
	if !ok {
		return e
	}
	key, ok := index.Index.(*syntax.Literal)
	if !ok || key.Kind != syntax.StringLiteral || key.Text == "" || key.Text[0] >= '0' && key.Text[0] <= '9' {
		return e
	}
	return &syntax.Member{Pos: index.Pos, Object: index.Object, Name: key.Text, Optional: index.Optional}
}

// assign là a = v, a.b = v, a[k] = v, [a, b] = v, và các phép gộp (a += v): giá trị của phép gán ở lại trên ngăn xếp.
func (c *compiler) assign(e *syntax.Assign) {
	if e.Pattern != nil { // [a, b] = [b, a]: vế phải có trọn trước khi ghi tên nào, và là giá trị của phép gán
		c.expression(e.Value)
		c.at = e.Pos
		c.emit(DUP, 1, 0)
		next := 0
		c.destructure(e.Pattern, c.assigned[e], &next, c.store)
		c.emit(POP, 0, 0)
		return
	}
	compound := e.Op != "="
	op := strings.TrimSuffix(e.Op, "=")
	if op == "&&" || op == "||" || op == "??" {
		c.assignUnlessDecided(e, op)
		return
	}
	switch target := named(e.Target).(type) {
	case *syntax.Identifier:
		b := c.names[target]
		if compound {
			c.load(b)
			c.expression(e.Value)
			c.at = e.Pos
			c.operator(op)
		} else {
			c.expressionNamed(e.Value, target.Name)
		}
		c.at = e.Pos
		c.emit(DUP, 1, 0)
		c.store(b)
	case *syntax.Member:
		c.expression(target.Object)
		name := c.constant(value.String(target.Name))
		if compound {
			c.emit(DUP, 1, 0)
			c.at = target.Pos
			c.emit(GET, name, Named)
			c.expression(e.Value)
			c.at = e.Pos
			c.operator(op)
		} else {
			c.expression(e.Value)
		}
		c.at = target.Pos
		c.emit(SET, name, Named)
	case *syntax.Index:
		c.expression(target.Object)
		c.expression(target.Index)
		if compound {
			c.emit(DUP, 2, 0)
			c.at = target.Pos
			c.emit(GET, 0, Keyed)
			c.expression(e.Value)
			c.at = e.Pos
			c.operator(op)
		} else {
			c.expression(e.Value)
		}
		c.at = target.Pos
		c.emit(SET, 0, Keyed)
	}
}

// decided là lệnh nhảy của && || ??: giá trị trên đỉnh quyết định kết quả thì nó ở lại và nhảy, không thì bỏ nó đi tiếp.
func (c *compiler) decided(op string) int {
	switch op {
	case "&&":
		return c.emit(FALSE, 0, Keep)
	case "||":
		return c.emit(TRUE, 0, Keep)
	}
	return c.emit(TRUE, 0, Present)
}

// assignUnlessDecided là a ??= v, a ||= v, a &&= v: giá trị đang có quyết định kết quả thì không tính v, không ghi gì, như
// JavaScript; không thì là phép gán a = v.
func (c *compiler) assignUnlessDecided(e *syntax.Assign, op string) {
	if target, ok := e.Target.(*syntax.Identifier); ok {
		b := c.names[target]
		c.load(b)
		end := c.decided(op)
		c.expressionNamed(e.Value, target.Name)
		c.at = e.Pos
		c.emit(DUP, 1, 0)
		c.store(b)
		c.patch(end)
		return
	}
	held, key, kind := 1, 0, Keyed // held: a, hay a và k, nằm dưới giá trị trên ngăn xếp
	if member, ok := named(e.Target).(*syntax.Member); ok {
		c.expression(member.Object)
		key, kind = c.constant(value.String(member.Name)), Named
	} else {
		index := e.Target.(*syntax.Index)
		c.expression(index.Object)
		c.expression(index.Index)
		held = 2
	}
	c.emit(DUP, held, 0)
	c.at = e.Target.At()
	c.emit(GET, key, kind)
	decided := c.decided(op)
	c.expression(e.Value)
	c.at = e.Target.At()
	c.emit(SET, key, kind)
	end := c.emit(JUMP, 0, 0)
	c.patch(decided)
	old := c.temps[e]
	c.emit(STORE, old.slot, Slot)
	for range held {
		c.emit(POP, 0, 0)
	}
	c.emit(LOAD, old.slot, Slot)
	c.patch(end)
}

// arguments sinh các đối số của một lời gọi. Có một ...list trong chúng thì số đối số chỉ biết khi chạy: chúng thành một
// mảng, như [a, ...list], và lời gọi là APPLY.
func (c *compiler) arguments(list []syntax.Expression) (spread bool) {
	for _, a := range list {
		if s, ok := a.(*syntax.Spread); ok {
			c.expression(&syntax.Array{Pos: s.Pos, Items: list})
			return true
		}
	}
	for _, a := range list {
		c.expression(a)
	}
	return false
}

// fixed là không hàm nào ghi được một chữ khác vào giá trị của e: nó viết thẳng ra là một chuỗi, một số, một mảng, hay là
// một tên toàn cục, một import, trừ một object.
func (c *compiler) fixed(e syntax.Expression) bool {
	switch e := e.(type) {
	case *syntax.Literal, *syntax.Template, *syntax.Array:
		return true
	case *syntax.Identifier:
		b := c.names[e]
		return b.kind == constantBinding && !b.value.IsObject()
	}
	return false
}

// settled là tính các biểu thức ấy không chạy hàm nào và không ghi gì, nên đọc a.b trước hay sau chúng là một. Một phép
// tính, một khoá a[k], một template có thể gọi valueOf, toString của một object, nên không phải.
func settled(list ...syntax.Expression) bool {
	for _, e := range list {
		ok := false
		switch e := e.(type) {
		case *syntax.Identifier, *syntax.Literal, *syntax.Arrow:
			ok = true
		case *syntax.Member:
			ok = settled(e.Object)
		case *syntax.Array:
			ok = settled(e.Items...)
		case *syntax.Spread:
			ok = settled(e.Value)
		case *syntax.Object:
			ok = true
			for _, p := range e.Properties {
				ok = ok && p.Computed == nil && settled(p.Value)
			}
		case *syntax.Unary:
			_, literal := e.Operand.(*syntax.Literal)
			ok = literal || (e.Op == "!" || e.Op == "typeof") && settled(e.Operand)
		}
		if !ok {
			return false
		}
	}
	return true
}

// optional là một ?. sau giá trị trên đỉnh: nó là undefined hay null thì cả chuỗi là undefined, và nhảy ra cuối chuỗi.
func (c *compiler) optional(written bool) {
	if !written {
		return
	}
	present := c.emit(TRUE, 0, Present)
	c.undefined()
	c.short = append(c.short, c.emit(JUMP, 0, 0))
	c.patch(present)
}

// remove là delete a.b, delete a[k]: gỡ khoá ấy, true ở lại trên ngăn xếp.
func (c *compiler) remove(target syntax.Expression) {
	switch target := target.(type) {
	case *syntax.Member:
		c.expression(target.Object)
		c.at = target.Pos
		c.emit(DELETE, c.constant(value.String(target.Name)), Named)
	case *syntax.Index:
		c.expression(target.Object)
		c.expression(target.Index)
		c.at = target.Pos
		c.emit(DELETE, 0, Keyed)
	}
}

// update là a++, a--, ++a, --a: ToNumber của giá trị cũ, cộng hay trừ một, ghi lại; giá trị của biểu thức là số mới
// (dạng trước) hay số cũ (dạng sau), như JavaScript.
func (c *compiler) update(e *syntax.Update) {
	op := ADD
	if e.Op == "--" {
		op = SUB
	}
	step := func() {
		c.push(value.Number(1))
		c.emit(op, 0, 0)
	}
	switch target := named(e.Target).(type) {
	case *syntax.Identifier:
		b := c.names[target]
		c.load(b)
		c.at = e.Pos
		c.emit(UNARY, Plus, 0)
		if e.Prefix {
			step()
			c.emit(DUP, 1, 0)
		} else {
			c.emit(DUP, 1, 0)
			step()
		}
		c.store(b)
	case *syntax.Member, *syntax.Index:
		key, kind := 0, Keyed
		if member, ok := target.(*syntax.Member); ok {
			c.expression(member.Object)
			key, kind = c.constant(value.String(member.Name)), Named
			c.emit(DUP, 1, 0)
		} else {
			index := target.(*syntax.Index)
			c.expression(index.Object)
			c.expression(index.Index)
			c.emit(DUP, 2, 0)
		}
		c.at = e.Pos
		c.emit(GET, key, kind)
		c.emit(UNARY, Plus, 0)
		old := c.temps[e]
		if !e.Prefix {
			c.emit(DUP, 1, 0)
			c.emit(STORE, old.slot, Slot)
		}
		step()
		c.emit(SET, key, kind)
		if !e.Prefix {
			c.emit(POP, 0, 0)
			c.emit(LOAD, old.slot, Slot)
		}
	}
}

// fail là một lỗi biên dịch ở at.
func (c *compiler) fail(at syntax.Pos, format string, arguments ...any) {
	panic(failure{&syntax.Error{File: c.file, Pos: at, Message: fmt.Sprintf(format, arguments...)}})
}

// arrow sinh hàm con cho một hàm rồi đẩy closure của nó (LAMBDA). function g(n) { … } có tên thì ghi closure ấy vào ô của
// g nữa, khi thân nó đọc g.
func (c *compiler) arrow(e *syntax.Arrow, name string) {
	self := c.selves[e]
	if self != nil {
		name = e.Name
		c.cells([]*binding{self})
	}
	params := c.params[e]
	names, next := params[len(e.Parameters):], 0 // các tên của tham số { … }
	child := c.function(e, name, len(e.Parameters), func(f *Function) {
		if last := len(e.Parameters) - 1; last >= 0 && e.Parameters[last].Rest {
			f.Parameters, f.Rest = last, true
		}
		for f.Length < f.Parameters && e.Parameters[f.Length].Default == nil {
			f.Length++
		}
		// từng tham số, theo thứ tự viết: còn undefined thì tính giá trị mặc định của nó, rồi bị bắt thì chuyển từ slot vào
		// ô của nó, để giá trị mặc định của tham số sau đọc và bắt được nó; tham số { … } thì giải cấu trúc đối số của nó
		c.at = e.Pos
		c.cells(params)
		for i, p := range e.Parameters {
			b := params[i]
			c.at = p.Pos
			if p.Default != nil {
				c.emit(LOAD, b.slot, Slot)
				c.undefined()
				c.emit(COMPARE, Same, 0)
				skip := c.emit(FALSE, 0, 0)
				c.expressionNamed(p.Default, p.Name)
				c.emit(STORE, b.slot, Slot)
				c.patch(skip)
			}
			if p.Pattern != nil {
				c.emit(LOAD, b.slot, Slot)
				c.destructure(p.Pattern, names, &next, c.declare)
				c.emit(POP, 0, 0)
			} else if b.captured {
				c.emit(LOAD, b.slot, Slot)
				c.declare(b)
			}
		}
		switch body := e.Body.(type) {
		case *syntax.Block:
			c.lift(body)
			for _, s := range body.Body {
				c.statement(s)
			}
		case syntax.Expression:
			c.expression(body)
			c.emit(RETURN, 0, 0)
		}
	})
	c.out.Functions = append(c.out.Functions, child)
	c.at = e.Pos
	c.emit(LAMBDA, len(c.out.Functions)-1, 0)
	if self != nil && self.captured {
		c.emit(DUP, 1, 0)
		c.store(self)
	}
}
