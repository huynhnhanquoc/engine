package compiler

import (
	"fmt"

	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Phân giải tên: một lượt đi trước khi sinh mã. Mỗi khai báo (const, let, tham số, import) là một binding; mỗi tên được
// đọc hay ghi trỏ tới binding của nó. let và const được nâng lên đầu tầng của chúng như JavaScript, nên một hàm gọi
// được một hàm khai sau nó; đọc một tên trước khai báo của nó trong cùng hàm là lỗi biên dịch, từ một hàm con chạy quá
// sớm là lỗi lúc chạy cùng lời báo (JavaScript ném lúc chạy cả hai). Một binding được đọc từ một hàm con là "bị bắt": nó sống trong một ô (cell) thay vì một slot, để closure và
// khung cùng thấy một giá trị.

// bindingKind là binding ở đâu.
type bindingKind int

const (
	localBinding    bindingKind = iota // một slot, hay một ô khi bị bắt
	constantBinding                    // một import hay một tên toàn cục: một hằng biết lúc biên dịch
)

type binding struct {
	name        string
	kind        bindingKind
	constant    bool // const, import, tên toàn cục: không gán được
	declared    syntax.Pos
	owner       *function
	slot        int
	cell        int // chỉ số ô khi captured
	captured    bool
	early       bool // một hàm con thấy nó trước khi khai báo của nó chạy: ô của nó có từ đầu tầng (cells)
	initialized bool // khai báo của nó đã đi qua (trong lượt phân giải)
	passed      bool // khai trong một case đã đọc xong: các case sau không dùng được, case ấy có thể không chạy
	value       value.Value
}

// function là phần phân giải của một hàm.
type function struct {
	parent   *function
	blocks   []map[string]*binding
	locals   int
	cells    int
	bindings []*binding // mọi binding cục bộ của hàm, theo thứ tự khai
	captures []*binding // binding của hàm ngoài mà hàm này bắt; chỉ số là chỉ số ô bắt được
	capture  map[*binding]int
	lifted   map[syntax.Statement][]*binding            // const, let được nâng lên đầu mỗi block, mỗi switch
	hoisted  map[syntax.Statement][]*syntax.Declaration // function của mỗi block, mỗi switch: dựng ngay ở đầu nó
}

// resolution là kết quả của lượt phân giải cho cả file.
type resolution struct {
	file         string
	names        map[*syntax.Identifier]*binding // mỗi tên đọc, hay đích của một phép gán
	declared     map[*syntax.Declaration]*binding
	patterns     map[*syntax.Declaration][]*binding // mỗi tên của một khai báo giải cấu trúc, theo thứ tự Names()
	loopBindings map[syntax.Statement][]*binding    // For: biến đếm; ForOf: danh sách, chỉ số (hai slot liền nhau), rồi các tên của mỗi vòng; Switch: slot giữ giá trị đang so
	assigned     map[*syntax.Assign][]*binding      // mỗi tên của một phép gán theo mẫu, theo thứ tự Names()
	temps        map[syntax.Expression]*binding     // a.b++, a[k]++, a.b ??= v: slot giữ giá trị cũ; đích a.b, a[k] của một mẫu: slot giữ giá trị đang tách
	selves       map[*syntax.Arrow]*binding         // g của const f = function g(n) { … }, ở hàm chứa nó
	params       map[*syntax.Arrow][]*binding       // mỗi tham số, theo thứ tự (một tham số { … } là một slot ẩn), rồi mọi tên của các tham số { … }
	functions    map[syntax.Node]*function          // *syntax.Arrow, và *syntax.Program cho thân file
	program      *function
}

type resolver struct {
	*resolution
	globals func(string) (value.Value, bool)
	current *function
	nesting int // số tầng của cây đang ở trong (deeper)
}

func (r *resolver) fail(at syntax.Pos, format string, arguments ...any) {
	panic(failure{&syntax.Error{File: r.file, Pos: at, Message: fmt.Sprintf(format, arguments...)}})
}

// failure là lỗi ném lên bằng panic, bắt ở Compile.
type failure struct{ err *syntax.Error }

// deeper là một tầng xuống trên cây (syntax.MaxNesting): lượt sinh mã đi sau nó đi đúng các tầng ấy.
func (r *resolver) deeper(node syntax.Node) {
	if r.nesting++; r.nesting > syntax.MaxNesting {
		r.fail(node.At(), syntax.TooNested)
	}
}

func (r *resolver) enterFunction(node syntax.Node) *function {
	f := &function{parent: r.current, capture: map[*binding]int{}, lifted: map[syntax.Statement][]*binding{}, hoisted: map[syntax.Statement][]*syntax.Declaration{}}
	r.functions[node] = f
	r.current = f
	return f
}

func (r *resolver) leaveFunction() {
	f := r.current
	for _, b := range f.bindings {
		if b.captured {
			b.cell = f.cells
			f.cells++
		}
	}
	r.current = f.parent
}

// declare thêm một binding vào tầng trong cùng của hàm đang phân giải.
func (r *resolver) declare(at syntax.Pos, name string, constant bool) *binding {
	f := r.current
	scope := f.blocks[len(f.blocks)-1]
	if previous, found := scope[name]; found {
		r.fail(at, "%s is declared twice: first at %s", name, previous.declared)
	}
	b := &binding{name: name, kind: localBinding, constant: constant, declared: at, owner: f, slot: f.locals}
	f.locals++
	f.bindings = append(f.bindings, b)
	scope[name] = b
	return b
}

// hidden là một slot của hàm đang phân giải mà chương trình không gọi tên được: danh sách và chỉ số của for…of, giá
// trị cũ của a.b++. Hai lời gọi liền nhau cho hai slot liền nhau.
func (r *resolver) hidden() *binding {
	f := r.current
	b := &binding{name: "#", kind: localBinding, owner: f, slot: f.locals, initialized: true}
	f.locals++
	return b
}

// declarePattern khai mọi tên của pattern ở tầng trong cùng, theo thứ tự Names().
func (r *resolver) declarePattern(pattern *syntax.Pattern, constant bool) []*binding {
	var list []*binding
	for _, p := range pattern.Names() {
		list = append(list, r.declare(p.Pos, p.Name, constant))
	}
	return list
}

// pattern phân giải giá trị mặc định của pattern theo thứ tự viết, và đánh dấu mỗi tên đã khai khi tới nó: mặc định của
// một khoá đọc được các tên trước nó, như JavaScript.
func (r *resolver) pattern(pattern *syntax.Pattern, bindings []*binding, next *int) {
	for _, p := range pattern.Properties {
		if p.Default != nil {
			r.expression(p.Default)
		}
		if p.Pattern != nil {
			r.pattern(p.Pattern, bindings, next)
			continue
		}
		bindings[*next].initialized = true
		*next++
	}
}

// assign phân giải một mẫu của phép gán theo thứ tự viết: các đích o.x, các giá trị mặc định, biến đã khai của mỗi tên.
func (r *resolver) assign(pattern *syntax.Pattern) (list []*binding) {
	for _, p := range pattern.Properties {
		if p.Target != nil {
			r.expression(p.Target)
			r.temps[p.Target] = r.hidden()
		}
		if p.Default != nil {
			r.expression(p.Default)
		}
		if p.Pattern != nil {
			list = append(list, r.assign(p.Pattern)...)
		} else if p.Target == nil {
			list = append(list, r.assignable(p.Pos, p.Name))
		}
	}
	return list
}

// assignable là binding của một tên được gán (=, +=, ++): const, import, tên toàn cục là lỗi.
func (r *resolver) assignable(at syntax.Pos, name string) *binding {
	b := r.lookup(at, name)
	if b == nil || b.constant {
		what := "a const"
		switch {
		case b == nil:
			what = "a value of the language"
		case b.kind == constantBinding:
			what = "an import or a global name"
		}
		r.fail(at, "cannot assign to %s: it is %s", name, what)
	}
	return b
}

// typeof phân giải tên của typeof name: một tên không gì khai là undefined, không phải lỗi, như JavaScript. Tên khai ở
// dưới thì vẫn là lỗi dùng trước khai báo.
func (r *resolver) typeof(e *syntax.Identifier) {
	b, found := r.find(e.Pos, e.Name)
	if !found {
		b = &binding{name: e.Name, kind: constantBinding, constant: true} // value.Value{} là undefined
	}
	if b != nil {
		r.names[e] = b
	}
}

// lookup là binding của name; không gì khai nó là lỗi. nil là NaN, Infinity.
func (r *resolver) lookup(at syntax.Pos, name string) *binding {
	b, found := r.find(at, name)
	if !found {
		r.fail(at, "%s is not defined: declare it with const or let, or import it", name)
	}
	return b
}

// find tìm binding của name từ tầng trong cùng ra ngoài, qua các hàm ngoài, rồi các tên toàn cục.
func (r *resolver) find(at syntax.Pos, name string) (b *binding, found bool) {
	for f := r.current; f != nil; f = f.parent {
		for i := len(f.blocks) - 1; i >= 0; i-- {
			if b, found := f.blocks[i][name]; found {
				if b.passed {
					r.fail(at, "%s is declared in another case, at %s, which may not have run: declare it before the switch", name, b.declared)
				}
				if b.kind == localBinding && b.owner == r.current && !b.initialized {
					r.fail(at, "%s is used before its declaration at %s", name, b.declared)
				}
				if b.kind == localBinding && b.owner != r.current {
					b.captured = true
					b.early = b.early || !b.initialized
					r.captureOf(r.current, b)
				}
				return b, true
			}
		}
	}
	switch name {
	case "NaN", "Infinity":
		return nil, true // literal, compiler.go
	}
	if v, found := r.globals(name); found {
		return &binding{name: name, kind: constantBinding, constant: true, value: v}, true
	}
	return nil, false
}

// builtin là e gọi đúng tên toàn cục name: chương trình khai hay import một tên như thế thì đó là của nó.
func (r *resolver) builtin(e syntax.Expression, name string) bool {
	id, ok := e.(*syntax.Identifier)
	return ok && id.Name == name && r.names[id] != nil && r.names[id].kind == constantBinding && r.names[id].declared == (syntax.Pos{})
}

// safe kiểm đối số của safe(…): safe(JSON.parse(text)) chạy JSON.parse trước safe, nên lỗi của nó không ai giữ.
func (r *resolver) safe(call *syntax.Call) {
	if len(call.Arguments) == 1 {
		switch call.Arguments[0].(type) {
		case *syntax.Arrow, *syntax.Identifier, *syntax.Member, *syntax.Index, *syntax.Chain, *syntax.Logical, *syntax.Conditional:
			return
		}
	}
	r.fail(call.Callee.At(), "safe takes one function: write safe(() => …)")
}

// captureOf thêm b vào các ô f bắt được, và vào của mọi hàm giữa f và hàm giữ b.
func (r *resolver) captureOf(f *function, b *binding) int {
	if i, found := f.capture[b]; found {
		return i
	}
	if f.parent != b.owner {
		r.captureOf(f.parent, b)
	}
	f.capture[b] = len(f.captures)
	f.captures = append(f.captures, b)
	return f.capture[b]
}

// block phân giải một dãy câu trong một tầng tên mới: nâng let và const lên đầu trước, rồi đi từng câu.
func (r *resolver) block(owner *syntax.Block, body []syntax.Statement) {
	f := r.current
	f.blocks = append(f.blocks, map[string]*binding{})
	r.lift(owner, body)
	r.hoist(owner)
	for _, s := range body {
		r.statement(s)
	}
	f.blocks = f.blocks[:len(f.blocks)-1]
}

// lift khai let và const của body ở tầng trong cùng, tầng của owner, trước khi đi câu nào.
func (r *resolver) lift(owner syntax.Statement, body []syntax.Statement) {
	for _, s := range body {
		d, ok := s.(*syntax.Declaration)
		if !ok {
			continue
		}
		var bindings []*binding
		if d.Pattern != nil {
			bindings = r.declarePattern(d.Pattern, d.Const)
			r.patterns[d] = bindings
		} else {
			b := r.declare(d.Pos, d.Name, d.Const)
			r.declared[d] = b
			if d.Hoisted {
				r.current.hoisted[owner] = append(r.current.hoisted[owner], d)
				continue
			}
			bindings = []*binding{b}
		}
		r.current.lifted[owner] = append(r.current.lifted[owner], bindings...)
	}
}

// hoist phân giải các function của owner, trước mọi câu của nó: thân chúng thấy mọi tên của khối, chưa tên nào được khai.
func (r *resolver) hoist(owner syntax.Statement) {
	for _, d := range r.current.hoisted[owner] {
		r.expression(d.Init)
		r.declared[d].initialized = true
	}
}

func (r *resolver) statement(s syntax.Statement) {
	r.deeper(s)
	defer func() { r.nesting-- }()
	switch s := s.(type) {
	case *syntax.Declaration:
		if s.Hoisted {
			return
		}
		if s.Init != nil {
			r.expression(s.Init)
		}
		if s.Pattern != nil {
			next := 0
			r.pattern(s.Pattern, r.patterns[s], &next)
		} else {
			r.declared[s].initialized = true
		}
	case *syntax.For:
		f := r.current
		f.blocks = append(f.blocks, map[string]*binding{})
		counter := r.declare(s.Init.Pos, s.Init.Name, false)
		r.expression(s.Init.Init)
		counter.initialized = true
		r.loopBindings[s] = []*binding{counter}
		r.expression(s.Test)
		r.expression(s.Update)
		r.single(s.Body)
		f.blocks = f.blocks[:len(f.blocks)-1]
	case *syntax.ForOf:
		r.expression(s.Iterable)
		f := r.current
		f.blocks = append(f.blocks, map[string]*binding{})
		list, index := r.hidden(), r.hidden()
		var names []*binding
		if s.Pattern != nil {
			names = r.declarePattern(s.Pattern, true)
			next := 0
			r.pattern(s.Pattern, names, &next)
		} else {
			b := r.declare(s.Pos, s.Name, true)
			b.initialized = true
			names = []*binding{b}
		}
		r.loopBindings[s] = append([]*binding{list, index}, names...)
		r.single(s.Body)
		f.blocks = f.blocks[:len(f.blocks)-1]
	case *syntax.Switch:
		r.expression(s.Value)
		r.loopBindings[s] = []*binding{r.hidden()}
		f := r.current
		f.blocks = append(f.blocks, map[string]*binding{})
		for _, one := range s.Cases {
			r.lift(s, one.Body)
		}
		r.hoist(s)
		for _, one := range s.Cases { // mọi biểu thức của case chạy trước mọi thân
			if one.Test != nil {
				r.expression(one.Test)
			}
		}
		for _, one := range s.Cases {
			for _, inner := range one.Body {
				r.statement(inner)
			}
			for _, b := range f.lifted[s] {
				b.passed = b.initialized
			}
		}
		f.blocks = f.blocks[:len(f.blocks)-1]
	case *syntax.ExpressionStatement:
		r.expression(s.Value)
		// error(…) dừng hàm như return: dòng ấy phải nói thế. Cấp cao nhất của file thì đứng riêng được
		if call, ok := s.Value.(*syntax.Call); ok && r.current.parent != nil && r.builtin(call.Callee, "error") {
			r.fail(s.Pos, "error(…) stops the function: write return error(…)")
		}
	case *syntax.Return:
		if s.Value != nil {
			r.expression(s.Value)
		}
	case *syntax.If:
		r.expression(s.Condition)
		r.single(s.Then)
		if s.Else != nil {
			r.single(s.Else)
		}
	case *syntax.Block:
		r.block(s, s.Body)
	}
}

// single là câu sau if, else: một block có tầng của nó, hay một câu không khai báo (parser đã từ chối).
func (r *resolver) single(s syntax.Statement) {
	r.statement(s)
}

func (r *resolver) expression(e syntax.Expression) {
	r.deeper(e)
	defer func() { r.nesting-- }()
	switch e := e.(type) {
	case *syntax.Identifier:
		if b := r.lookup(e.Pos, e.Name); b != nil {
			r.names[e] = b
		}
	case *syntax.Literal:
	case *syntax.Template:
		for _, v := range e.Values {
			r.expression(v)
		}
	case *syntax.Array:
		for _, item := range e.Items {
			r.expression(item)
		}
	case *syntax.Object:
		for _, p := range e.Properties {
			if p.Computed != nil {
				r.expression(p.Computed)
			} else if p.Key == "__proto__" && !p.Shorthand { // viết tắt và [k] là một khoá thường, như JavaScript
				r.prototype(p.Pos)
			}
			r.expression(p.Value)
		}
	case *syntax.Member:
		if e.Name == "__proto__" {
			r.prototype(e.Pos)
		}
		r.expression(e.Object)
	case *syntax.Index:
		if member, ok := named(e).(*syntax.Member); ok && member.Name == "__proto__" {
			r.prototype(e.Pos)
		}
		r.expression(e.Object)
		r.expression(e.Index)
	case *syntax.Call:
		r.expression(e.Callee)
		if r.builtin(e.Callee, "safe") {
			r.safe(e)
		}
		// new gọi hàm của ngôn ngữ, không phải một hàm chương trình tự đặt tên Date. Date(…) không new thì JavaScript bỏ
		// các đối số và trả chuỗi của giờ hiện tại: gần như luôn là quên new
		if name, ok := e.Callee.(*syntax.Identifier); ok && e.New && !r.builtin(name, name.Name) {
			r.fail(e.Pos, "new %s makes a value of the language, and %s is a name of this program here", name.Name, name.Name)
		}
		if !e.New && r.builtin(e.Callee, "Date") {
			r.fail(e.Callee.At(), "write new Date(…): Date(…) without new is a text of the present time in JavaScript")
		}
		for _, a := range e.Arguments {
			r.expression(a)
		}
	case *syntax.Chain:
		r.expression(e.Value)
	case *syntax.Arrow:
		if e.Name == "" {
			r.arrow(e)
			return
		}
		f := r.current
		f.blocks = append(f.blocks, map[string]*binding{})
		r.selves[e] = r.declare(e.Pos, e.Name, true)
		r.arrow(e)
		f.blocks = f.blocks[:len(f.blocks)-1]
	case *syntax.Unary:
		if name, ok := e.Operand.(*syntax.Identifier); ok && e.Op == "typeof" {
			r.typeof(name)
			return
		}
		r.expression(e.Operand)
	case *syntax.Binary:
		r.expression(e.Left)
		r.expression(e.Right)
	case *syntax.Logical:
		r.expression(e.Left)
		r.expression(e.Right)
	case *syntax.Conditional:
		r.expression(e.Condition)
		r.expression(e.Then)
		r.expression(e.Otherwise)
	case *syntax.Assign:
		r.expression(e.Value)
		if e.Pattern != nil {
			r.assigned[e] = r.assign(e.Pattern)
			return
		}
		switch target := e.Target.(type) {
		case *syntax.Identifier:
			r.names[target] = r.assignable(target.Pos, target.Name)
		default:
			r.expression(e.Target)
			if e.Op == "&&=" || e.Op == "||=" || e.Op == "??=" {
				r.temps[e] = r.hidden()
			}
		}
	case *syntax.Update:
		switch target := e.Target.(type) {
		case *syntax.Identifier:
			r.names[target] = r.assignable(target.Pos, target.Name)
		default:
			r.expression(e.Target)
			if !e.Prefix {
				r.temps[e] = r.hidden()
			}
		}
	case *syntax.Spread:
		r.expression(e.Value)
	}
}

// prototype là lỗi của __proto__ viết thẳng: JavaScript đọc hay đặt prototype ở đó, Kitwork không có.
func (r *resolver) prototype(at syntax.Pos) {
	r.fail(at, "Kitwork has no prototypes, so no __proto__: an object made from another is { ...o, … }")
}

func (r *resolver) arrow(e *syntax.Arrow) {
	f := r.enterFunction(e)
	f.blocks = append(f.blocks, map[string]*binding{})
	var params, names []*binding
	for _, p := range e.Parameters { // đối số thứ i ở slot i: các tên của { … } tới sau mọi tham số
		if p.Pattern != nil {
			params = append(params, r.hidden())
		} else {
			params = append(params, r.declare(p.Pos, p.Name, false))
		}
	}
	for _, p := range e.Parameters {
		if p.Pattern != nil {
			names = append(names, r.declarePattern(p.Pattern, false)...)
		}
	}
	next := 0
	for i, p := range e.Parameters {
		if p.Default != nil {
			r.expression(p.Default)
		}
		params[i].initialized = true
		if p.Pattern != nil {
			r.pattern(p.Pattern, names, &next)
		}
	}
	params = append(params, names...)
	r.params[e] = params
	switch body := e.Body.(type) {
	case *syntax.Block:
		// thân là tầng của tham số: let x trùng tên một tham số là khai hai lần, như JavaScript
		for _, s := range body.Body {
			d, ok := s.(*syntax.Declaration)
			if !ok {
				continue
			}
			names := []syntax.PatternProperty{{Pos: d.Pos, Name: d.Name}}
			if d.Pattern != nil {
				names = d.Pattern.Names()
			}
			for _, n := range names {
				for _, p := range params {
					if p.name == n.Name {
						r.fail(n.Pos, "%s is declared twice: first as a parameter at %s", n.Name, p.declared)
					}
				}
			}
		}
		r.block(body, body.Body)
	case syntax.Expression:
		r.expression(body)
	}
	f.blocks = f.blocks[:len(f.blocks)-1]
	r.leaveFunction()
}
