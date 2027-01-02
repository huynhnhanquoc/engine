package syntax

import (
	"fmt"
	"strconv"
)

// Parse đọc source của file thành một Program, hay lỗi đầu tiên ở chỗ của nó. Luật của tập con (CLAUDE.md): không
// while, do, try, var, class, this; mảng không nhận dấu phẩy cuối (object thì nhận). Thứ lát này
// chưa có (vòng lặp, giải cấu trúc, spread, ?., new…) là lỗi nói rằng nó tới sau.
func Parse(file, source string) (*Program, error) {
	l := newLexer(file, source)
	var tokens []Token
	for {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, t)
		if t.Kind == EOF {
			break
		}
	}
	p := &parser{file: file, tokens: tokens, closing: closings(tokens)}
	program, err := p.program()
	if err != nil {
		return nil, err
	}
	return program, nil
}

// MaxNesting là số tầng mã lồng nhau nhiều nhất (ngoặc, khối, hàm, toán tử, mắt xích a.b.c). Parser, lượt phân giải và
// lượt sinh mã đều đệ quy theo tầng: không có trần thì một file lồng vài triệu tầng làm tràn ngăn xếp Go, và cả tiến
// trình của host chết theo. Parser đếm các tầng nó đi xuống (deeper); 1 + 1 + … và a.b.c… làm cây sâu mà parser không
// đi xuống, nên lượt phân giải đếm lại trên cây.
const MaxNesting = 1000

// TooNested là lời báo của mã quá MaxNesting tầng.
const TooNested = "the code is nested deeper than 1000 levels: take parts of it out into names or functions"

type parser struct {
	file    string
	tokens  []Token
	closing []int // chỗ dấu đóng của mỗi dấu mở ( [ {; 0 khi nó không được đóng
	at      int
	nesting int        // số tầng đang ở trong
	loops   int        // số vòng lặp quanh chỗ đang đọc, trong hàm đang đọc: continue chỉ viết được khi > 0
	choices int        // số switch quanh chỗ đang đọc, trong hàm đang đọc: break viết được trong một switch hay một vòng lặp
	wrapped Expression // biểu thức vừa đóng ngoặc: (a || b) ?? c, (-a) ** b thì được, không ngoặc thì không
}

// failure là lỗi parser ném lên bằng panic, bắt ở program: mỗi hàm đọc không phải trả lỗi qua từng tầng.
type failure struct{ err *Error }

func (p *parser) fail(at Pos, format string, arguments ...any) {
	panic(failure{&Error{File: p.file, Pos: at, Message: fmt.Sprintf(format, arguments...)}})
}

// deeper là một tầng xuống; mỗi lần có một shallower đi kèm. Lỗi thì không cần: nó dừng cả lần đọc.
func (p *parser) deeper() {
	if p.nesting++; p.nesting > MaxNesting {
		p.fail(p.peek().Pos, TooNested)
	}
}

func (p *parser) shallower() { p.nesting-- }

func (p *parser) peek() Token        { return p.tokens[p.at] }
func (p *parser) peekAt(n int) Token { return p.tokens[min(p.at+n, len(p.tokens)-1)] }
func (p *parser) take() Token        { t := p.tokens[p.at]; p.at = min(p.at+1, len(p.tokens)-1); return t }
func (p *parser) is(text string) bool {
	t := p.peek()
	return (t.Kind == Punct || t.Kind == Name) && t.Text == text
}

func (p *parser) accept(text string) bool {
	if p.is(text) {
		p.take()
		return true
	}
	return false
}

func (p *parser) expect(text string) Token {
	if !p.is(text) {
		p.fail(p.peek().Pos, "expected %s, found %s", text, describe(p.peek()))
	}
	return p.take()
}

// close đọc dấu đóng của danh sách mở ở token thứ open. Danh sách có đóng mà chỗ này là một phần tử nữa, thì cái thiếu là
// dấu phẩy, không phải dấu đóng; một ; ở đây thì nói đúng dấu ấy.
func (p *parser) close(open int, text string) {
	if p.is(";") && p.closed(open, text) {
		if next := p.peekAt(1); next.Kind == Punct && next.Text == text {
			p.fail(p.peek().Pos, "no ; goes before %s", text)
		}
		p.fail(p.peek().Pos, "a comma goes here, not ;")
	}
	next := p.startsValue()
	if text == "}" {
		next = p.startsKey()
	}
	if next && p.tokens[p.closing[open]].Text == text {
		p.fail(p.peek().Pos, "a comma is missing before %s", describe(p.peek()))
	}
	p.expect(text)
}

// closed nói danh sách mở ở token thứ open đóng bằng text, và mọi dấu mở trước nó cũng đóng: một dấu mở còn thiếu dấu đóng
// thì dấu đóng tìm thấy có thể là của nó, như } của hàm trong () => { const o = { a: 1; };
func (p *parser) closed(open int, text string) bool {
	for i, t := range p.tokens[:open] {
		if t.Kind == Punct && (t.Text == "(" || t.Text == "[" || t.Text == "{") && p.closing[i] == 0 {
			return false
		}
	}
	return p.tokens[p.closing[open]].Text == text
}

// startsValue nói một giá trị bắt đầu được ở đây; chỉ cho lời báo.
func (p *parser) startsValue() bool {
	switch t := p.peek(); t.Kind {
	case String, Number, TemplateFull, TemplateHead:
		return true
	case Name:
		switch t.Text {
		case "true", "false", "null", "undefined", "NaN", "Infinity", "new", "function", "typeof":
			return true
		}
		return !reserved[t.Text]
	case Punct:
		return t.Text == "{" || t.Text == "[" || t.Text == "(" || t.Text == "!" || t.Text == "..."
	}
	return false
}

// startsKey nói một khoá bắt đầu ở đây; chỉ cho lời báo. Ở dòng sau, b = 2 hay b() là một câu của khối ngoài, không phải khoá.
func (p *parser) startsKey() bool {
	t, next := p.peek(), p.peekAt(1)
	switch {
	case p.is("..."):
		return true
	case t.Kind == String || t.Kind == Number:
		return next.Kind == Punct && next.Text == ":"
	case t.Kind != Name:
		return false
	case next.Kind == Punct && next.Text == ":":
		return true
	case reserved[t.Text]:
		return false
	case next.Kind == Punct && (next.Text == "," || next.Text == "}"):
		return true
	}
	return !t.Newline && (next.Kind == Name || next.Kind == Punct && (next.Text == "=" || next.Text == "("))
}

// describe là một token cho lời báo.
func describe(t Token) string {
	switch t.Kind {
	case EOF:
		return "the end of the file"
	case String:
		return "a string"
	case Number:
		return t.Text
	case TemplateFull, TemplateHead:
		return "a template"
	}
	return strconv.Quote(t.Text)
}

func (p *parser) program() (program *Program, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			err = f.err
		}
	}()
	program = &Program{File: p.file}
	for p.peek().Kind != EOF {
		if p.is("import") {
			program.Imports = append(program.Imports, p.importDeclaration())
			continue
		}
		if p.is("export") {
			t := p.take()
			if !p.is("const") && !p.is("function") {
				p.fail(t.Pos, "export is written before a const or a function: export const x = …")
			}
			for _, s := range p.statements() {
				s.(*Declaration).Export = true
				program.Body = append(program.Body, s)
			}
			continue
		}
		program.Body = append(program.Body, p.statements()...)
	}
	return program, nil
}

// importDeclaration là một câu import, như JavaScript: import { a, b as c } from "…";, import * as x from "…";,
// import x from "…"; (tên default của module: import { default as x }), import x, { a } from "…";,
// import x, * as y from "…"; hay import "…"; (chỉ nạp module, không lấy tên nào).
func (p *parser) importDeclaration() *Import {
	at := p.take().Pos
	imp := &Import{Pos: at}
	if t := p.peek(); t.Kind == String {
		p.take()
		imp.From = t.Value
		p.end()
		return imp
	}
	if t := p.peek(); t.Kind == Name {
		local := p.name("a name for the default of the module")
		p.checkBindable(t.Pos, local)
		imp.Names = append(imp.Names, ImportName{Pos: t.Pos, Name: "default", Local: local})
		if !p.accept(",") {
			return p.importFrom(imp)
		}
	}
	switch {
	case p.accept("*"):
		p.expect("as")
		imp.Namespace = p.name("a name for the module")
	case p.accept("{"):
		open := p.at - 1
		for !p.is("}") {
			t := p.peek()
			name := p.name("a name the module gives")
			local := name
			if p.accept("as") {
				local = p.name("a local name")
			}
			p.checkBindable(t.Pos, local)
			imp.Names = append(imp.Names, ImportName{Pos: t.Pos, Name: name, Local: local})
			if !p.accept(",") {
				break
			}
		}
		p.close(open, "}")
	default:
		p.fail(p.peek().Pos, `import takes a name, { names }, * as name, or the module alone: import { website } from "application"`)
	}
	return p.importFrom(imp)
}

// importFrom đọc phần cuối của một câu import: from "…";.
func (p *parser) importFrom(imp *Import) *Import {
	p.expect("from")
	t := p.take()
	if t.Kind != String {
		p.fail(t.Pos, `import takes the module as a string: from "application"`)
	}
	imp.From = t.Value
	p.end()
	return imp
}

// name đọc một tên (không phải dấu); what nói thứ đang chờ, cho lời báo.
func (p *parser) name(what string) string {
	t := p.peek()
	if t.Kind != Name {
		p.fail(t.Pos, "expected %s, found %s", what, describe(t))
	}
	p.take()
	return t.Text
}

// reserved là các từ không đặt làm tên.
var reserved = map[string]bool{
	"const": true, "let": true, "var": true, "if": true, "else": true, "return": true, "import": true, "export": true,
	"function": true, "class": true, "new": true, "this": true, "typeof": true, "void": true, "delete": true, "in": true,
	"instanceof": true, "for": true, "while": true, "do": true, "switch": true, "case": true, "default": true,
	"break": true, "continue": true, "try": true, "catch": true, "finally": true, "throw": true, "true": true,
	"false": true, "null": true, "undefined": true, "yield": true, "await": true, "with": true, "debugger": true,
	"super": true, "enum": true, "extends": true, "NaN": true, "Infinity": true,
	// một module JavaScript (strict) giữ riêng các tên này
	"implements": true, "interface": true, "package": true, "private": true, "protected": true, "public": true,
	"static": true, "eval": true, "arguments": true,
}

func (p *parser) checkBindable(at Pos, name string) {
	if reserved[name] {
		p.fail(at, "%s is a word of the language, not a name", name)
	}
}

// end đọc dấu kết thúc câu: ; hay, như JavaScript tự chèn, một xuống dòng, một } hay hết file.
func (p *parser) end() {
	if p.accept(";") {
		return
	}
	t := p.peek()
	if t.Newline || t.Kind == EOF || p.is("}") {
		return
	}
	p.fail(t.Pos, "expected ; or a new line, found %s", describe(t))
}

// statements đọc một câu của một khối, chỗ khai báo được; một khai báo nhiều tên (const a = 1, b = 2) là nhiều câu.
func (p *parser) statements() []Statement {
	t := p.peek()
	if t.Kind == Name {
		switch t.Text {
		case "const", "let":
			return p.declarations()
		case "function":
			return []Statement{p.functionDeclaration()}
		case "import":
			p.fail(t.Pos, "import is written at the top of the file")
		}
	}
	if s := p.statement(); s != nil {
		return []Statement{s}
	}
	return nil
}

func (p *parser) statement() Statement {
	p.deeper()
	defer p.shallower()
	t := p.peek()
	if p.accept(";") {
		return nil
	}
	if t.Kind == Name {
		switch t.Text {
		case "return":
			p.take()
			r := &Return{Pos: t.Pos}
			next := p.peek()
			if !next.Newline && next.Kind != EOF && !p.is(";") && !p.is("}") {
				r.Value = p.expression()
			}
			p.end()
			return r
		case "if":
			p.take()
			p.expect("(")
			s := &If{Pos: t.Pos, Condition: p.expression()}
			p.expect(")")
			s.Then = p.single()
			if p.accept("else") {
				s.Else = p.single()
			}
			return s
		case "const", "let", "function":
			p.fail(t.Pos, "a %s written alone after if or else needs a block: { %s … }", t.Text, t.Text)
		case "var":
			p.fail(t.Pos, "Kitwork has no var: write const, or let when the name changes")
		case "class":
			p.fail(t.Pos, "Kitwork has no class: an object and arrow functions do its work")
		case "while", "do":
			p.fail(t.Pos, "Kitwork has no %s: loops are for (let i = 0; i < n; i++) and for (const x of list)", t.Text)
		case "for":
			return p.forStatement()
		case "break", "continue":
			p.take()
			if next := p.peek(); next.Kind == Name && !next.Newline && !reserved[next.Text] {
				p.fail(next.Pos, noLabel)
			}
			if t.Text == "break" && p.loops+p.choices == 0 {
				p.fail(t.Pos, "break is written inside a loop or a switch")
			}
			if t.Text == "continue" && p.loops == 0 {
				p.fail(t.Pos, "continue is written inside a loop")
			}
			p.end()
			if t.Text == "break" {
				return &Break{Pos: t.Pos}
			}
			return &Continue{Pos: t.Pos}
		case "try", "catch", "finally":
			p.fail(t.Pos, "Kitwork has no try: wrap one call in safe(() => …)")
		case "throw":
			p.fail(t.Pos, "Kitwork has no throw: write return error(\"…\")")
		case "switch":
			return p.switchStatement()
		case "case", "default":
			p.fail(t.Pos, "%s is written inside a switch", t.Text)
		case "export":
			p.fail(t.Pos, "export is written at the top of the file: export const x = …")
		case "else":
			p.fail(t.Pos, "else without if")
		}
	}
	if p.is("{") {
		if p.closedBefore("=") {
			p.fail(t.Pos, "a line that starts with { is a block: write ({ a, b } = …) to give to names")
		}
		return p.block()
	}
	start := p.at
	s := &ExpressionStatement{Pos: t.Pos, Value: p.assignment()}
	p.notKey(start)
	p.oneExpression()
	p.end()
	return s
}

const noLabel = "Kitwork has no label: put the loops in a function, and return leaves them all"

// notKey từ chối một câu mở đầu như một khoá: a: … là một nhãn, và { a: …  hay { a, …  gần như luôn là một object thiếu
// ngoặc, (x) => { id: x }, mà JavaScript lặng lẽ đọc thành nhãn và trả undefined. start là chỗ token đầu của câu.
func (p *parser) notKey(start int) {
	first := p.tokens[start]
	if p.at != start+1 || first.Kind != Name && first.Kind != String || !p.is(":") && !p.is(",") {
		return
	}
	loop := p.peekAt(1).Text == "for" || p.peekAt(1).Text == "switch"
	switch {
	case start > 0 && p.tokens[start-1].Text == "{" && !loop:
		p.fail(first.Pos, "this { opens a block, not an object: write (x) => ({ id: x }), with ( ) around the object")
	case first.Kind == Name && p.is(":"):
		p.fail(first.Pos, noLabel)
	}
}

// switchStatement là switch (…) { case …: … default: … }; default đứng ở đâu cũng được, một lần.
func (p *parser) switchStatement() Statement {
	at := p.take().Pos
	p.expect("(")
	s := &Switch{Pos: at, Value: p.expression()}
	p.expect(")")
	p.expect("{")
	p.choices++
	defer func() { p.choices-- }()
	var otherwise *Pos
	for !p.accept("}") {
		t := p.peek()
		one := Case{Pos: t.Pos}
		switch {
		case p.accept("case"):
			one.Test = p.assignment()
			if p.is(",") {
				p.fail(p.peek().Pos, "a case takes one value: write case 1: case 2:")
			}
		case p.accept("default"):
			if otherwise != nil {
				p.fail(t.Pos, "a switch has one default: first at %s", otherwise)
			}
			otherwise = &one.Pos
		case t.Kind == EOF:
			p.fail(at, "a switch { is never closed")
		default:
			p.fail(t.Pos, "expected case or default, found %s", describe(t))
		}
		p.expect(":")
		for !p.is("case") && !p.is("default") && !p.is("}") && p.peek().Kind != EOF {
			one.Body = append(one.Body, p.statements()...)
		}
		s.Cases = append(s.Cases, one)
	}
	return s
}

// single là câu sau if hay else: một block hay một câu.
func (p *parser) single() Statement {
	if s := p.statement(); s != nil {
		return s
	}
	return &Block{Pos: p.peek().Pos}
}

func (p *parser) block() *Block {
	b := &Block{Pos: p.expect("{").Pos}
	for !p.is("}") {
		if p.peek().Kind == EOF {
			p.fail(b.Pos, "a block { is never closed")
		}
		b.Body = append(b.Body, p.statements()...)
	}
	p.take()
	return b
}

// declarations là const a = 1; hay let a, b = 2; const phải có giá trị.
func (p *parser) declarations() []Statement {
	t := p.take()
	var list []Statement
	for {
		at := p.peek().Pos
		d := &Declaration{Pos: at, Const: t.Text == "const"}
		if p.is("{") || p.is("[") {
			d.Pattern = p.pattern(false)
			if !p.accept("=") {
				p.fail(at, "a pattern takes a value: %s { … } = … or %s [ … ] = …", t.Text, t.Text)
			}
			d.Init = p.assignment()
		} else {
			d.Name = p.name("a name")
			p.checkBindable(at, d.Name)
			if p.accept("=") {
				d.Init = p.assignment()
			} else if d.Const {
				p.fail(at, "const %s needs a value: const %s = …", d.Name, d.Name)
			}
		}
		list = append(list, d)
		if !p.accept(",") {
			break
		}
	}
	p.end()
	return list
}

// functionDeclaration là function f(a) { … }: một khai báo có từ đầu khối của nó, tên gán lại được, như JavaScript.
func (p *parser) functionDeclaration() Statement {
	p.deeper()
	defer p.shallower()
	at := p.take().Pos
	f, named := p.function(at)
	if f.Name == "" {
		p.fail(named, "expected a name after function, found (")
	}
	d := &Declaration{Pos: named, Name: f.Name, Init: f, Hoisted: true}
	f.Name = ""
	return d
}

// pattern là { a, b: c, d = 1, e: { f } } bên trái một khai báo, của for…of, của một tham số, hay của
// một phép gán (assigned).
func (p *parser) pattern(assigned bool) *Pattern {
	p.deeper()
	defer p.shallower()
	if p.is("[") {
		return p.listPattern(assigned)
	}
	open := p.at
	pattern := &Pattern{Pos: p.expect("{").Pos}
	for !p.is("}") {
		t := p.peek()
		if p.accept("...") {
			at, name := p.rest()
			pattern.Properties = append(pattern.Properties, PatternProperty{Pos: at, Name: name, Rest: true})
			break
		}
		switch {
		case p.is("["):
			p.fail(t.Pos, "Kitwork has no computed key in a pattern: write const x = o[k]")
		case t.Kind != Name && t.Kind != String:
			p.fail(t.Pos, "expected a key, found %s", describe(t))
		}
		p.take()
		property := PatternProperty{Pos: t.Pos, Key: t.Text}
		if t.Kind == String {
			property.Key = t.Value
		}
		switch {
		case p.accept(":"):
			p.target(&property, assigned)
		case t.Kind == String:
			p.fail(t.Pos, "a key written as text needs a name: %q: name", property.Key)
		default:
			p.checkBindable(t.Pos, property.Key)
			property.Name = property.Key
		}
		if p.accept("=") {
			property.Default = p.assignment()
		}
		pattern.Properties = append(pattern.Properties, property)
		if !p.accept(",") {
			break
		}
	}
	p.close(open, "}")
	return pattern
}

// target là chỗ nhận một giá trị trong một mẫu: một tên, một mẫu lồng, hay, trong một phép gán (assigned), o.x, list[i].
func (p *parser) target(property *PatternProperty, assigned bool) {
	if p.is("{") || p.is("[") {
		property.Pattern = p.pattern(assigned)
		return
	}
	property.Pos = p.peek().Pos
	if next := p.peekAt(1); assigned && next.Kind == Punct && (next.Text == "." || next.Text == "[" || next.Text == "(" || next.Text == "?.") {
		switch target := p.postfix().(type) {
		case *Member, *Index:
			property.Target = target
		case *Chain:
			p.fail(property.Pos, "?. only reads: a pattern gives to a name, a.b or a[b]")
		default:
			p.fail(property.Pos, "a pattern gives to a name, a.b or a[b]")
		}
		return
	}
	property.Name = p.name("a name")
	p.checkBindable(property.Pos, property.Name)
	if t := p.peek(); p.is(".") || p.is("[") {
		p.fail(t.Pos, "this pattern declares names: an assignment, without const or let, gives to %s%s…", property.Name, t.Text)
	}
}

// listPattern là [a, , b = 1, { c }, ...rest]: một chỗ trống bỏ qua phần tử ấy.
func (p *parser) listPattern(assigned bool) *Pattern {
	open := p.at
	pattern := &Pattern{Pos: p.expect("[").Pos, List: true}
	for i := 0; !p.is("]"); i++ {
		if p.accept(",") {
			continue
		}
		property := PatternProperty{Pos: p.peek().Pos, Key: strconv.Itoa(i)}
		if property.Rest = p.accept("..."); property.Rest {
			property.Pos, property.Name = p.rest()
		} else if p.target(&property, assigned); p.accept("=") {
			property.Default = p.assignment()
		}
		pattern.Properties = append(pattern.Properties, property)
		if !p.accept(",") {
			break
		}
	}
	p.close(open, "]")
	return pattern
}

// rest là tên sau ... của một mẫu hay của các tham số: nó ở cuối, không giá trị mặc định, không dấu phẩy sau nó.
func (p *parser) rest() (Pos, string) {
	at := p.peek().Pos
	name := p.name("a name after ...")
	p.checkBindable(at, name)
	if p.is(".") || p.is("[") {
		p.fail(at, "... gives what is left to a name: take it in one, then write %s%s… = name", name, p.peek().Text)
	}
	if t := p.peek(); !p.is("}") && !p.is("]") && !p.is(")") {
		p.fail(t.Pos, "...%s takes what is left: nothing comes after it, found %s", name, describe(t))
	}
	return at, name
}

// forStatement là for (let i = 0; i < n; i++) … hay for (const x of list) …: hai dạng vòng lặp của Kitwork.
func (p *parser) forStatement() Statement {
	at := p.take().Pos
	p.expect("(")
	kind := p.peek()
	if kind.Kind != Name || (kind.Text != "const" && kind.Text != "let") {
		p.fail(kind.Pos, "loops are for (let i = 0; i < n; i++) and for (const x of list)")
	}
	p.take()
	binding := p.peek()
	var name string
	var pattern *Pattern
	if p.is("{") || p.is("[") {
		pattern = p.pattern(false)
	} else {
		name = p.name("a name")
		p.checkBindable(binding.Pos, name)
	}
	if p.accept("of") {
		if kind.Text != "const" {
			p.fail(kind.Pos, "write for (const %s of …): the name is new at each turn", name)
		}
		s := &ForOf{Pos: at, Name: name, Pattern: pattern, Iterable: p.expression()}
		p.expect(")")
		s.Body = p.loopBody()
		return s
	}
	if p.is("in") {
		p.fail(p.peek().Pos, "Kitwork has no for…in: write for (const key of Object.keys(o))")
	}
	if kind.Text != "let" || pattern != nil {
		p.fail(kind.Pos, "a counting for changes its counter: for (let i = 0; i < n; i++)")
	}
	p.oneCounter()
	p.expect("=")
	s := &For{Pos: at, Init: &Declaration{Pos: binding.Pos, Name: name, Init: p.assignment()}}
	p.oneCounter()
	p.expect(";")
	if p.is(";") {
		p.fail(p.peek().Pos, "a for takes a condition, i < n: Kitwork has no endless loop")
	}
	s.Test = p.assignment()
	p.oneCounter()
	if !comparesCounter(s.Test, name) {
		p.fail(s.Test.At(), "the condition of a counting for compares its counter: %s < n, %s >= 0; to stop early, write if (…) { break; } inside", name, name)
	}
	p.expect(";")
	if p.is(")") {
		p.fail(p.peek().Pos, "a for takes an update of its counter: i++")
	}
	s.Update = p.assignment()
	p.oneCounter()
	if !updatesCounter(s.Update, name) {
		p.fail(s.Update.At(), "the update of a counting for changes its counter: %s++, %s--, %s += n, -=, *=, /= or %s = …", name, name, name, name)
	}
	p.expect(")")
	s.Body = p.loopBody()
	return s
}

// oneCounter từ chối dấu phẩy trong đầu một vòng đếm: let i = 0, n = list.length hay i++, j--.
func (p *parser) oneCounter() {
	if p.is(",") {
		p.fail(p.peek().Pos, "a counting for has one counter: declare the others before the loop, change them inside")
	}
}

// comparesCounter là e là i < n, i <= n, i > n, i >= n, i !== n hay i != n với i là name, ở vế nào cũng được. Điều kiện
// tuỳ ý là while viết kiểu khác, mà Kitwork không có.
func comparesCounter(e Expression, name string) bool {
	b, ok := e.(*Binary)
	if !ok {
		return false
	}
	switch b.Op {
	case "<", "<=", ">", ">=", "!==", "!=":
		left, _ := b.Left.(*Identifier)
		right, _ := b.Right.(*Identifier)
		return left != nil && left.Name == name || right != nil && right.Name == name
	}
	return false
}

// updatesCounter là e là i++, i--, ++i, --i, i += n, i -= n, i *= n, i /= n hay i = … với i là name.
func updatesCounter(e Expression, name string) bool {
	switch e := e.(type) {
	case *Update:
		id, ok := e.Target.(*Identifier)
		return ok && id.Name == name
	case *Assign:
		id, ok := e.Target.(*Identifier)
		if !ok || id.Name != name {
			return false
		}
		switch e.Op {
		case "=", "+=", "-=", "*=", "/=":
			return true
		}
	}
	return false
}

// loopBody là thân một vòng lặp: break, continue viết được trong nó.
func (p *parser) loopBody() Statement {
	p.loops++
	defer func() { p.loops-- }()
	return p.single()
}

// updatable kiểm đích của ++, --: một tên, a.b hay a[b].
func (p *parser) updatable(t Token, target Expression) {
	switch target.(type) {
	case *Identifier, *Member, *Index:
		return
	}
	p.fail(t.Pos, "%s takes a name, a.b or a[b]", t.Text)
}

// --- Biểu thức, từ thấp tới cao ---

// expression là một biểu thức; dấu phẩy chỉ ngăn đối số, khoá, phần tử: không có biểu thức a, b.
func (p *parser) expression() Expression {
	e := p.assignment()
	p.oneExpression()
	return e
}

// oneExpression từ chối toán tử dấu phẩy của JavaScript, chỗ một biểu thức vừa hết.
func (p *parser) oneExpression() {
	if p.is(",") {
		p.fail(p.peek().Pos, "Kitwork has no comma operator: write two statements, or [a, b] for two values")
	}
}

var assignOperators = map[string]bool{"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true, "**=": true, "&&=": true, "||=": true, "??=": true}

func (p *parser) assignment() Expression {
	p.deeper()
	defer p.shallower()
	if arrow := p.arrow(); arrow != nil {
		return arrow
	}
	if (p.is("[") || p.is("{")) && p.closedBefore("=") {
		pattern := p.pattern(true)
		return &Assign{Pos: p.take().Pos, Op: "=", Pattern: pattern, Value: p.assignment()}
	}
	left := p.conditional()
	t := p.peek()
	if t.Kind == Punct && assignOperators[t.Text] {
		switch left.(type) {
		case *Identifier, *Member, *Index:
		case *Chain:
			p.fail(t.Pos, "?. only reads: %s takes a name, a.b or a[b] on its left", t.Text)
		default:
			p.fail(t.Pos, "the left of %s must be a name, a.b or a[b]", t.Text)
		}
		p.take()
		return &Assign{Pos: t.Pos, Op: t.Text, Target: left, Value: p.assignment()}
	}
	return left
}

// closedBefore là dấu đóng khớp với dấu mở đang đứng ( [ { có text ngay sau nó: (…) => là các tham số, […] = là một mẫu.
func (p *parser) closedBefore(text string) bool {
	end := p.closing[p.at]
	if end == 0 {
		return false
	}
	next := p.tokens[end+1]
	return next.Kind == Punct && next.Text == text
}

// closings là chỗ dấu đóng của mỗi dấu mở, tìm một lần cho cả file: tìm lại ở mỗi dấu mở thì ngoặc lồng nhau tốn theo
// bình phương số tầng.
func closings(tokens []Token) []int {
	closing := make([]int, len(tokens))
	var open []int
	for i, t := range tokens {
		if t.Kind != Punct {
			continue
		}
		switch t.Text {
		case "(", "[", "{":
			open = append(open, i)
		case ")", "]", "}":
			if len(open) > 0 {
				closing[open[len(open)-1]] = i
				open = open[:len(open)-1]
			}
		}
	}
	return closing
}

// arrow đọc một hàm mũi tên ở chỗ đang đứng, hay trả nil (không phải hàm mũi tên): x => …, (…) => ….
func (p *parser) arrow() Expression {
	t := p.peek()
	if t.Kind == Name && t.Text == "async" && (p.peekAt(1).Kind == Name || p.peekAt(1).Text == "(") && !p.peekAt(1).Newline {
		p.fail(t.Pos, "Kitwork has no async: an engine call waits by itself")
	}
	if t.Kind == Name && !reserved[t.Text] && p.peekAt(1).Kind == Punct && p.peekAt(1).Text == "=>" {
		p.take()
		p.take()
		return &Arrow{Pos: t.Pos, Parameters: []Parameter{{Pos: t.Pos, Name: t.Text}}, Body: p.arrowBody()}
	}
	if !p.is("(") || !p.closedBefore("=>") {
		return nil
	}
	at := p.peek().Pos
	parameters := p.parameters()
	arrow := p.expect("=>")
	if arrow.Newline {
		p.fail(arrow.Pos, "=> goes on the line of its parameters")
	}
	return &Arrow{Pos: at, Parameters: parameters, Body: p.arrowBody()}
}

// function là phần sau chữ function: (a) { … }, hay g(a) { … }, và chỗ ngay sau chữ ấy. Nó là một Arrow: Kitwork không có
// this, arguments, nên hai cách viết hàm chỉ khác nhau ở chữ.
func (p *parser) function(at Pos) (*Arrow, Pos) {
	f, named := &Arrow{Pos: at}, p.peek().Pos
	if p.is("*") {
		p.fail(named, "Kitwork has no generator: give back an array")
	}
	if !p.is("(") {
		f.Name = p.name("a name or ( after function")
		p.checkBindable(named, f.Name)
	}
	f.Parameters = p.parameters()
	if !p.is("{") {
		p.fail(p.peek().Pos, "expected { to open the body of the function, found %s", describe(p.peek()))
	}
	f.Body = p.arrowBody()
	return f, named
}

// parameters là (a, b = 1, { c }, ...rest) của một hàm.
func (p *parser) parameters() []Parameter {
	open := p.at
	p.expect("(")
	var parameters []Parameter
	for !p.is(")") {
		u := p.peek()
		parameter := Parameter{Pos: u.Pos, Rest: p.accept("...")}
		if parameter.Rest {
			parameter.Pos, parameter.Name = p.rest()
		} else if p.is("{") || p.is("[") {
			parameter.Pattern = p.pattern(false)
		} else {
			parameter.Name = p.name("a parameter name")
			p.checkBindable(u.Pos, parameter.Name)
		}
		for _, other := range parameters {
			if parameter.Name != "" && other.Name == parameter.Name {
				p.fail(parameter.Pos, "the parameter %s is written twice", parameter.Name)
			}
		}
		if p.accept("=") {
			parameter.Default = p.assignment()
		}
		parameters = append(parameters, parameter)
		if !p.accept(",") {
			break
		}
	}
	p.close(open, ")")
	return parameters
}

// arrowBody là thân một hàm: một block, hay một biểu thức (object trả về phải trong ngoặc: x => ({ … })).
func (p *parser) arrowBody() Node {
	loops, choices := p.loops, p.choices // vòng lặp, switch quanh hàm không phải của thân nó: break trong hàm là lỗi
	p.loops, p.choices = 0, 0
	defer func() { p.loops, p.choices = loops, choices }()
	if p.is("{") {
		return p.block()
	}
	return p.assignment()
}

func (p *parser) conditional() Expression {
	condition := p.nullish()
	if t := p.peek(); t.Kind == Punct && t.Text == "?" {
		p.take()
		then := p.assignment()
		p.expect(":")
		return &Conditional{Pos: t.Pos, Condition: condition, Then: then, Otherwise: p.assignment()}
	}
	return condition
}

// nullish là a ?? b; JavaScript không cho trộn ?? với && hay || khi không có ngoặc.
func (p *parser) nullish() Expression {
	left := p.or()
	for {
		t := p.peek()
		if t.Kind != Punct || t.Text != "??" {
			return left
		}
		if l, ok := left.(*Logical); ok && l.Op != "??" && left != p.wrapped {
			p.fail(t.Pos, "?? and %s need parentheses to be written together: (a %s b) ?? c", l.Op, l.Op)
		}
		p.take()
		right := p.or()
		if r, ok := right.(*Logical); ok && right != p.wrapped {
			p.fail(t.Pos, "?? and %s need parentheses to be written together: a ?? (b %s c)", r.Op, r.Op)
		}
		left = &Logical{Pos: t.Pos, Op: "??", Left: left, Right: right}
	}
}

func (p *parser) or() Expression {
	left := p.and()
	for p.is("||") {
		t := p.take()
		left = &Logical{Pos: t.Pos, Op: "||", Left: left, Right: p.and()}
	}
	return left
}

func (p *parser) and() Expression {
	left := p.bitwise()
	for p.is("&&") {
		t := p.take()
		left = &Logical{Pos: t.Pos, Op: "&&", Left: left, Right: p.bitwise()}
	}
	return left
}

// noOperator là lời báo của một toán tử JavaScript mà Kitwork không có, kèm cách viết thay
// (engine2/docs/language.md mục 3.3).
var noOperator = map[string]string{
	"&":          "Kitwork has no bitwise &: for and, write &&",
	"|":          "Kitwork has no bitwise |: for or, write ||; for a | 0, write Math.trunc(a)",
	"^":          "Kitwork has no bitwise ^: for a power, write a ** b",
	"~":          "Kitwork has no bitwise ~: for ~~a, write Math.trunc(a)",
	"<<":         "Kitwork has no shift <<: write a * 2 ** n",
	">>":         "Kitwork has no shift >>: write Math.floor(a / 2 ** n)",
	">>>":        "Kitwork has no shift >>>: write Math.floor(a / 2 ** n)",
	"in":         "Kitwork has no in: write Object.hasOwn(o, key)",
	"instanceof": "Kitwork has no instanceof: write Array.isArray(x), or typeof x",
}

// bitwise từ chối |, ^, &, ở đúng chỗ của chúng trong thứ tự ưu tiên của JavaScript.
func (p *parser) bitwise() Expression {
	left := p.equality()
	if t := p.peek(); t.Kind == Punct && (t.Text == "|" || t.Text == "^" || t.Text == "&") {
		p.fail(t.Pos, "%s", noOperator[t.Text])
	}
	return left
}

func (p *parser) equality() Expression {
	left := p.relational()
	for {
		t := p.peek()
		if t.Kind != Punct || t.Text != "===" && t.Text != "!==" && t.Text != "==" && t.Text != "!=" {
			return left
		}
		p.take()
		left = &Binary{Pos: t.Pos, Op: t.Text, Left: left, Right: p.relational()}
	}
}

func (p *parser) relational() Expression {
	left := p.shift()
	for {
		t := p.peek()
		switch {
		case t.Kind == Punct && (t.Text == "<" || t.Text == ">" || t.Text == "<=" || t.Text == ">="):
			p.take()
			left = &Binary{Pos: t.Pos, Op: t.Text, Left: left, Right: p.shift()}
		case t.Kind == Name && (t.Text == "in" || t.Text == "instanceof"):
			p.fail(t.Pos, "%s", noOperator[t.Text])
		default:
			return left
		}
	}
}

func (p *parser) shift() Expression {
	left := p.additive()
	if t := p.peek(); t.Kind == Punct && (t.Text == "<<" || t.Text == ">>" || t.Text == ">>>") {
		p.fail(t.Pos, "%s", noOperator[t.Text])
	}
	return left
}

func (p *parser) additive() Expression {
	left := p.multiplicative()
	for p.is("+") || p.is("-") {
		t := p.take()
		left = &Binary{Pos: t.Pos, Op: t.Text, Left: left, Right: p.multiplicative()}
	}
	return left
}

func (p *parser) multiplicative() Expression {
	left := p.exponent()
	for p.is("*") || p.is("/") || p.is("%") {
		t := p.take()
		left = &Binary{Pos: t.Pos, Op: t.Text, Left: left, Right: p.exponent()}
	}
	return left
}

// exponent là a ** b, kết hợp từ phải; JavaScript không cho -a ** b khi không có ngoặc.
func (p *parser) exponent() Expression {
	left := p.unary()
	if t := p.peek(); t.Kind == Punct && t.Text == "**" {
		if _, ok := left.(*Unary); ok && left != p.wrapped {
			p.fail(t.Pos, "write (-a) ** b or -(a ** b): JavaScript does not read -a ** b")
		}
		p.take()
		p.deeper()
		defer p.shallower()
		return &Binary{Pos: t.Pos, Op: "**", Left: left, Right: p.exponent()}
	}
	return left
}

// operand là cái đứng sau một dấu một ngôi: xuống một tầng (- - - x).
func (p *parser) operand() Expression {
	p.deeper()
	defer p.shallower()
	return p.unary()
}

func (p *parser) unary() Expression {
	t := p.peek()
	switch {
	case t.Kind == Punct && (t.Text == "!" || t.Text == "-" || t.Text == "+"):
		p.take()
		return &Unary{Pos: t.Pos, Op: t.Text, Operand: p.operand()}
	case t.Kind == Name && (t.Text == "typeof" || t.Text == "void"):
		p.take()
		return &Unary{Pos: t.Pos, Op: t.Text, Operand: p.operand()}
	case t.Kind == Punct && (t.Text == "++" || t.Text == "--"):
		p.take()
		target := p.operand()
		p.updatable(t, target)
		return &Update{Pos: t.Pos, Op: t.Text, Prefix: true, Target: target}
	case t.Kind == Punct && t.Text == "~":
		p.fail(t.Pos, "%s", noOperator[t.Text])
	case t.Kind == Name && t.Text == "delete":
		p.take()
		target := p.operand()
		switch target.(type) {
		case *Member, *Index:
			return &Unary{Pos: t.Pos, Op: "delete", Operand: target}
		}
		p.fail(t.Pos, "delete takes a key: delete a.b or delete a[b]")
	case t.Kind == Name && t.Text == "await":
		p.fail(t.Pos, "Kitwork has no await: an engine call waits by itself")
	}
	e := p.postfix()
	if t := p.peek(); t.Kind == Punct && (t.Text == "++" || t.Text == "--") && !t.Newline {
		p.take()
		p.updatable(t, e)
		return &Update{Pos: t.Pos, Op: t.Text, Target: e}
	}
	return e
}

// postfix là a.b, a[b], a(…), nối nhau; có một ?. trong đó thì cả chuỗi là một Chain.
func (p *parser) postfix() Expression {
	e := p.primary()
	chain := Pos{}
	end := func() Expression {
		if chain != (Pos{}) {
			return &Chain{Pos: chain, Value: e}
		}
		return e
	}
	for {
		t := p.peek()
		if t.Kind == TemplateFull || t.Kind == TemplateHead {
			if t.Newline {
				p.fail(t.Pos, "this ` goes on with the line above, as in JavaScript: end that line with ;")
			}
			p.fail(t.Pos, "Kitwork has no tagged template: call the function, f(`…`)")
		}
		if t.Kind != Punct {
			return end()
		}
		optional := p.accept("?.")
		if optional {
			if chain == (Pos{}) {
				chain = t.Pos
			}
			if t = p.peek(); t.Kind == Name {
				p.take()
				e = &Member{Pos: t.Pos, Object: e, Name: t.Text, Optional: true}
				continue
			}
			if !p.is("[") && !p.is("(") {
				p.fail(t.Pos, "expected a name, [ or ( after ?., found %s", describe(t))
			}
		}
		switch t.Text {
		case ".":
			p.take()
			name := p.peek()
			if name.Kind != Name {
				p.fail(name.Pos, "expected a name after ., found %s", describe(name))
			}
			p.take()
			e = &Member{Pos: name.Pos, Object: e, Name: name.Text}
		case "[":
			p.take()
			e = &Index{Pos: t.Pos, Object: e, Index: p.assignment(), Optional: optional}
			if t.Newline && p.is(",") {
				p.fail(t.Pos, "this [ goes on with the line above, as in JavaScript: end that line with ;, or with , in a list")
			}
			if _, row := e.(*Index).Object.(*Array); row && p.is(",") { // [[1, 2] [3, 4]]
				p.fail(t.Pos, "a comma is missing before %s", describe(t))
			}
			p.oneExpression()
			p.expect("]")
		case "(":
			p.take()
			e = &Call{Pos: t.Pos, Callee: e, Arguments: p.arguments(), Optional: optional}
		default:
			return end()
		}
	}
}

// arguments đọc các đối số tới ), một ...list trong chúng là một Spread: dấu phẩy cuối được, như JavaScript.
func (p *parser) arguments() []Expression {
	open := p.at - 1
	var list []Expression
	for !p.is(")") {
		if t := p.peek(); p.accept("...") {
			list = append(list, &Spread{Pos: t.Pos, Value: p.assignment()})
		} else {
			list = append(list, p.assignment())
		}
		if !p.accept(",") {
			break
		}
	}
	p.close(open, ")")
	return list
}

func (p *parser) primary() Expression {
	t := p.peek()
	switch t.Kind {
	case Number:
		p.take()
		return &Literal{Pos: t.Pos, Kind: NumberLiteral, Num: t.Number}
	case String:
		p.take()
		return &Literal{Pos: t.Pos, Kind: StringLiteral, Text: t.Value}
	case TemplateFull:
		p.take()
		return &Template{Pos: t.Pos, Parts: []string{t.Value}}
	case TemplateHead:
		return p.template()
	case Name:
		p.take()
		switch t.Text {
		case "true", "false":
			return &Literal{Pos: t.Pos, Kind: BooleanLiteral, Truth: t.Text == "true"}
		case "null":
			return &Literal{Pos: t.Pos, Kind: NullLiteral}
		case "undefined":
			return &Literal{Pos: t.Pos, Kind: UndefinedLiteral}
		case "this":
			p.fail(t.Pos, "Kitwork has no this: a function reads the names around it")
		case "new":
			return p.construct(t.Pos)
		case "function":
			f, _ := p.function(t.Pos)
			return f
		case "class":
			p.fail(t.Pos, "Kitwork has no class: an object and arrow functions do its work")
		}
		if reserved[t.Text] && t.Text != "NaN" && t.Text != "Infinity" {
			p.fail(t.Pos, "%s cannot be written here", t.Text)
		}
		return &Identifier{Pos: t.Pos, Name: t.Text}
	case Punct:
		switch t.Text {
		case "(":
			p.take()
			e := p.expression()
			p.expect(")")
			p.wrapped = e
			return e
		case "[":
			return p.array()
		case "{":
			return p.object()
		case "/", "/=":
			p.fail(t.Pos, "Kitwork has no regular expression: write text.includes(…), .startsWith(…), .split(…) or .replaceAll(…)")
		}
	case EOF:
		p.fail(t.Pos, "the file ends where a value is expected")
	}
	p.fail(t.Pos, "expected a value, found %s", describe(t))
	return nil
}

// construct là phần sau chữ new: Date hay Array (compiler/scope.go kiểm tên ấy là của ngôn ngữ), các đối số, bỏ được cả
// ngoặc (new Date). Kitwork không có class và không có object bọc, nên không gì khác dựng được bằng new.
func (p *parser) construct(at Pos) Expression {
	callee := &Identifier{Pos: p.peek().Pos, Name: p.peek().Text}
	if t := p.take(); t.Kind != Name || t.Text != "Date" && t.Text != "Array" || p.is(".") || p.is("?.") || p.is("[") {
		p.fail(at, "new makes a Date or an Array: new Date(…), new Array(n); an object is written { … }")
	}
	call := &Call{Pos: at, Callee: callee, New: true}
	if p.accept("(") {
		call.Arguments = p.arguments()
	}
	return call
}

func (p *parser) template() Expression {
	head := p.take()
	e := &Template{Pos: head.Pos, Parts: []string{head.Value}}
	for {
		e.Values = append(e.Values, p.expression())
		t := p.take()
		switch t.Kind {
		case TemplateMiddle:
			e.Parts = append(e.Parts, t.Value)
		case TemplateTail:
			e.Parts = append(e.Parts, t.Value)
			return e
		default:
			p.fail(t.Pos, "expected } to close ${ in a template, found %s", describe(t))
		}
	}
}

// array là [a, b]: không dấu phẩy cuối (luật của Kitwork), không lỗ ([1, , 2]).
func (p *parser) array() Expression {
	open := p.at
	e := &Array{Pos: p.take().Pos}
	for !p.is("]") {
		if p.is(",") {
			p.fail(p.peek().Pos, "an array has no holes: write undefined where nothing is")
		}
		if t := p.peek(); p.accept("...") {
			e.Items = append(e.Items, &Spread{Pos: t.Pos, Value: p.assignment()})
		} else {
			e.Items = append(e.Items, p.assignment())
		}
		if !p.accept(",") {
			break
		}
		if p.is("]") {
			p.fail(p.peek().Pos, "an array takes no comma after its last item")
		}
	}
	p.close(open, "]")
	return e
}

// object là { a: 1, b, "c": 2, 3: x, ...o }: dấu phẩy cuối được; một ...o là một Property có Value *Spread, không khoá;
// [k]: v là một khoá tính lúc chạy (Computed). Phương thức không có: viết hàm mũi tên.
func (p *parser) object() Expression {
	open := p.at
	e := &Object{Pos: p.take().Pos}
	for !p.is("}") {
		t := p.peek()
		if p.accept("...") {
			e.Properties = append(e.Properties, Property{Pos: t.Pos, Value: &Spread{Pos: t.Pos, Value: p.assignment()}})
			if !p.accept(",") {
				break
			}
			continue
		}
		if p.accept("[") {
			key := p.assignment()
			p.expect("]")
			if p.is("(") {
				p.fail(p.peek().Pos, "Kitwork has no method in an object: write [key]: (…) => …")
			}
			p.expect(":")
			e.Properties = append(e.Properties, Property{Pos: t.Pos, Computed: key, Value: p.assignment()})
			if !p.accept(",") {
				break
			}
			continue
		}
		var key string
		switch {
		case t.Kind == Name:
			key = t.Text
		case t.Kind == String:
			key = t.Value
		case t.Kind == Number:
			key = strconv.FormatFloat(t.Number, 'f', -1, 64)
		case p.is("*"):
			p.fail(t.Pos, "Kitwork has no generator: give back an array")
		default:
			p.fail(t.Pos, "expected a key, found %s", describe(t))
		}
		p.take()
		if next := p.peek(); t.Kind == Name && (p.is("[") || next.Kind != Punct && p.peekAt(1).Text == "(") {
			switch t.Text {
			case "get", "set":
				p.fail(t.Pos, "Kitwork has no %s in an object: write a function, name: (…) => …, and call it", t.Text)
			case "async":
				p.fail(t.Pos, "Kitwork has no async: an engine call waits by itself")
			}
		}
		switch {
		case p.accept(":"):
			e.Properties = append(e.Properties, Property{Pos: t.Pos, Key: key, Value: p.assignment()})
		case p.is("("):
			p.fail(p.peek().Pos, "Kitwork has no method in an object: write %s: (…) => …", key)
		case t.Kind == Name:
			if reserved[key] {
				p.fail(t.Pos, "%s is a word of the language: write %s: value", key, key)
			}
			if next := p.peek(); !next.Newline && (p.is("=") || p.startsValue() && !p.startsKey()) {
				p.fail(next.Pos, "expected : after the key %q", key)
			}
			e.Properties = append(e.Properties, Property{Pos: t.Pos, Key: key, Value: &Identifier{Pos: t.Pos, Name: key}, Shorthand: true})
		default:
			p.fail(p.peek().Pos, "expected : after the key %q", key)
		}
		if !p.accept(",") {
			break
		}
	}
	p.close(open, "}")
	return e
}
