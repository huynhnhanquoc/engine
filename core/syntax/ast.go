package syntax

// Cây cú pháp: mỗi nút nhớ chỗ của nó (At), để compiler và runtime nói lỗi ở đúng dòng và cột.

// Node là một nút của cây.
type Node interface{ At() Pos }

// Program là một file: các import, rồi các câu.
type Program struct {
	File    string
	Imports []*Import
	Body    []Statement
}

// At là đầu file: thân file là một hàm, như một hàm mũi tên.
func (p *Program) At() Pos { return Pos{Line: 1, Column: 1} }

// Import là import { a, b as c } from "application", import * as app from "application", import app from "application"
// (một ImportName có Name "default"), các dạng trộn của chúng, hay import "application" (chỉ nạp module: không Names,
// không Namespace).
type Import struct {
	Pos       Pos
	From      string
	Names     []ImportName // tên default (nếu có) đứng đầu
	Namespace string       // * as tên
}

// ImportName là một tên import: Name của module, Local trong file (b as c: Name b, Local c).
type ImportName struct {
	Pos         Pos
	Name, Local string
}

// --- Câu ---

type Statement interface {
	Node
	statement()
}

// Declaration là const x = …, let x = …, let x; const { a, b: c } = … (Pattern khác nil, Name rỗng), hay function x(…) { … }.
type Declaration struct {
	Pos     Pos
	Const   bool
	Export  bool // export const x = …: một tên file khác import được
	Name    string
	Pattern *Pattern   // giải cấu trúc; nil khi khai một tên
	Init    Expression // nil: let x;
	Hoisted bool       // function x(…) { … }: Init là hàm ấy, có từ đầu khối
}

// Pattern là { a, b: c, d = 1, e: { f } } hay, khi List, [a, , b = 1, ...c] bên trái một khai báo hay một phép gán: khoá của mỗi tên trong
// một mẫu List là chỗ của nó, "0", "1"…
type Pattern struct {
	Pos        Pos
	List       bool
	Properties []PatternProperty
}

// PatternProperty là một khoá của Pattern: khoá đọc, rồi tên nhận nó (Name) hay một mẫu lồng (Pattern), và giá
// trị mặc định khi khoá đọc ra undefined. Rest là ...rest, sau cùng: Name nhận một object của các khoá mẫu không nêu, hay
// một mảng của các phần tử từ Key.
type PatternProperty struct {
	Pos     Pos
	Key     string
	Name    string
	Pattern *Pattern
	Target  Expression // o.x, list[i] nhận giá trị (*Member, *Index): chỉ trong mẫu của một phép gán
	Default Expression
	Rest    bool
}

// For là for (let i = 0; i < n; i++) …: dạng đếm, đủ ba phần.
type For struct {
	Pos    Pos
	Init   *Declaration
	Test   Expression
	Update Expression
	Body   Statement
}

// ForOf là for (const x of list) …, hay for (const { a } of list) ….
type ForOf struct {
	Pos      Pos
	Name     string
	Pattern  *Pattern
	Iterable Expression
	Body     Statement
}

// Switch là switch (…) { case …: … default: … }: mọi case chung một tầng tên, như JavaScript.
type Switch struct {
	Pos   Pos
	Value Expression
	Cases []Case
}

// Case là một case …: hay default: (Test nil) và các câu của nó, tới case sau.
type Case struct {
	Pos  Pos
	Test Expression
	Body []Statement
}

// Break là break; Continue là continue; (không nhãn).
type Break struct{ Pos Pos }
type Continue struct{ Pos Pos }

// Names là các tên của một mẫu, theo thứ tự viết.
func (p *Pattern) Names() []PatternProperty {
	var names []PatternProperty
	for _, property := range p.Properties {
		if property.Pattern != nil {
			names = append(names, property.Pattern.Names()...)
		} else {
			names = append(names, property)
		}
	}
	return names
}

// Return là return …, hay return không giá trị (Value nil).
type Return struct {
	Pos   Pos
	Value Expression
}

// If là if (…) … else ….
type If struct {
	Pos        Pos
	Condition  Expression
	Then, Else Statement // Else nil khi không có
}

// Block là { … }: một tầng tên của let và const.
type Block struct {
	Pos  Pos
	Body []Statement
}

// ExpressionStatement là một biểu thức đứng làm câu: gọi hàm, gán.
type ExpressionStatement struct {
	Pos   Pos
	Value Expression
}

func (s *For) At() Pos                 { return s.Pos }
func (s *ForOf) At() Pos               { return s.Pos }
func (s *Switch) At() Pos              { return s.Pos }
func (s *Break) At() Pos               { return s.Pos }
func (s *Continue) At() Pos            { return s.Pos }
func (*For) statement()                {}
func (*ForOf) statement()              {}
func (*Switch) statement()             {}
func (*Break) statement()              {}
func (*Continue) statement()           {}
func (s *Declaration) At() Pos         { return s.Pos }
func (s *Return) At() Pos              { return s.Pos }
func (s *If) At() Pos                  { return s.Pos }
func (s *Block) At() Pos               { return s.Pos }
func (s *ExpressionStatement) At() Pos { return s.Pos }

func (*Declaration) statement()         {}
func (*Return) statement()              {}
func (*If) statement()                  {}
func (*Block) statement()               {}
func (*ExpressionStatement) statement() {}

// --- Biểu thức ---

type Expression interface {
	Node
	expression()
}

// Identifier là một tên.
type Identifier struct {
	Pos  Pos
	Name string
}

// Literal là undefined, null, true, false, một số hay một chuỗi.
type Literal struct {
	Pos   Pos
	Kind  LiteralKind
	Num   float64
	Text  string
	Truth bool
}

// LiteralKind là loại của một Literal.
type LiteralKind int

const (
	UndefinedLiteral LiteralKind = iota
	NullLiteral
	BooleanLiteral
	NumberLiteral
	StringLiteral
)

// Template là `a${b}c`: Parts có một phần hơn Values (Parts[0] Values[0] Parts[1] …).
type Template struct {
	Pos    Pos
	Parts  []string
	Values []Expression
}

// Array là [a, b].
type Array struct {
	Pos   Pos
	Items []Expression
}

// Object là { a: 1, b, "c": 2 }.
type Object struct {
	Pos        Pos
	Properties []Property
}

// Property là một khoá của Object: key: value, [Computed]: value (khoá tính lúc chạy, Key trống), hay key (Shorthand,
// value là tên cùng chữ).
type Property struct {
	Pos       Pos
	Key       string
	Computed  Expression // nil với khoá viết thẳng
	Value     Expression
	Shorthand bool
}

// Member là a.b; a?.b khi Optional.
type Member struct {
	Pos      Pos
	Object   Expression
	Name     string
	Optional bool
}

// Index là a[b]; a?.[b] khi Optional.
type Index struct {
	Pos      Pos
	Object   Expression
	Index    Expression
	Optional bool
}

// Call là f(…), hay a.f(…) khi Callee là một Member (gọi phương thức: this là a); f?.(…) khi Optional.
type Call struct {
	Pos       Pos
	Callee    Expression
	Arguments []Expression
	Optional  bool
	New       bool // new Date(…), new Array(…)
}

// Chain là một chuỗi a?.b.c(d) có ít nhất một ?. trong nó: trước một ?. mà là undefined hay null thì cả chuỗi là
// undefined, phần còn lại không chạy. Ngoặc đóng một chuỗi: (a?.b).c đọc c của undefined.
type Chain struct {
	Pos   Pos
	Value Expression
}

// Arrow là một hàm, (a, b) => … hay function (a, b) { … }: Body là một Expression, hay một *Block.
type Arrow struct {
	Pos        Pos
	Name       string // const f = function g(n) { … }: g là chính hàm ấy, chỉ trong thân nó
	Parameters []Parameter
	Body       Node
}

// Parameter là một tham số: một tên, hay { a, b: c }, [a, b] giải cấu trúc đối số (Pattern, Name trống), và giá trị mặc định
// (nil khi không có). Rest là ...rest, tham số cuối: một mảng của các đối số còn lại.
type Parameter struct {
	Pos     Pos
	Name    string
	Pattern *Pattern
	Default Expression
	Rest    bool
}

// Unary là !a, -a, +a, typeof a, void a, delete a.b (Operand là *Member hay *Index).
type Unary struct {
	Pos     Pos
	Op      string
	Operand Expression
}

// Binary là a + b, a === b, a < b…; Logical là a && b, a || b, a ?? b (vế phải chỉ chạy khi cần).
type Binary struct {
	Pos         Pos
	Op          string
	Left, Right Expression
}

type Logical struct {
	Pos         Pos
	Op          string
	Left, Right Expression
}

// Conditional là a ? b : c.
type Conditional struct {
	Pos                        Pos
	Condition, Then, Otherwise Expression
}

// Update là a++, a--, ++a, --a (Target là *Identifier, *Member, *Index).
type Update struct {
	Pos    Pos
	Op     string // "++" hay "--"
	Prefix bool
	Target Expression
}

// Spread là ...x trong một mảng ([...a, b]), một object ({ ...a, b }) hay các đối số của một lời gọi (f(...a, b)).
type Spread struct {
	Pos   Pos
	Value Expression
}

// Assign là a = b, a.b = c, a[b] = c, và a += b, a ??= b… (Op là "=" hay "+=", "??="…); hay [a, b] = c, ({ a } = c): Pattern khác
// nil, Target nil, mẫu ghi vào các biến đã khai, o.x hay list[i].
type Assign struct {
	Pos     Pos
	Op      string
	Target  Expression // *Identifier, *Member, *Index
	Pattern *Pattern
	Value   Expression
}

func (e *Identifier) At() Pos  { return e.Pos }
func (e *Literal) At() Pos     { return e.Pos }
func (e *Template) At() Pos    { return e.Pos }
func (e *Array) At() Pos       { return e.Pos }
func (e *Object) At() Pos      { return e.Pos }
func (e *Member) At() Pos      { return e.Pos }
func (e *Index) At() Pos       { return e.Pos }
func (e *Call) At() Pos        { return e.Pos }
func (e *Chain) At() Pos       { return e.Pos }
func (e *Arrow) At() Pos       { return e.Pos }
func (e *Unary) At() Pos       { return e.Pos }
func (e *Binary) At() Pos      { return e.Pos }
func (e *Logical) At() Pos     { return e.Pos }
func (e *Conditional) At() Pos { return e.Pos }
func (e *Assign) At() Pos      { return e.Pos }
func (e *Update) At() Pos      { return e.Pos }
func (e *Spread) At() Pos      { return e.Pos }
func (*Update) expression()    {}
func (*Spread) expression()    {}

func (*Identifier) expression()  {}
func (*Literal) expression()     {}
func (*Template) expression()    {}
func (*Array) expression()       {}
func (*Object) expression()      {}
func (*Member) expression()      {}
func (*Index) expression()       {}
func (*Call) expression()        {}
func (*Chain) expression()       {}
func (*Arrow) expression()       {}
func (*Unary) expression()       {}
func (*Binary) expression()      {}
func (*Logical) expression()     {}
func (*Conditional) expression() {}
func (*Assign) expression()      {}
