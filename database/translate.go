package database

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Dịch một hàm điều kiện (({ orders }) => orders.status === status) sang SQL, từ cây cú pháp của nó (compiler.Function.Syntax),
// một lần cho mỗi hàm đã biên dịch (khác engine2: không đọc lại nguồn, không tìm hàm theo vị trí, nên một hàm giữ trong
// biến vẫn dùng được). Hàm nhận một object của mọi bảng, như một handler nhận context (RULES.md luật 8, 02/01/2027):
// ({ orders }) => orders.status, hay (tables) => tables.orders.status. Một tên bắt được (status, user.id) là một tham số ? của SQL, đọc lúc câu
// chạy. Phần JavaScript dịch được (docs/KITWORK_DATABASE.md mục 2, lát này): && || !, === !== < <= > >=, null, chữ, số,
// true/false, một cột boolean đứng một mình. Thứ khác là lỗi nêu file:dòng:cột và nói nó tới sau.

// condition là một hàm điều kiện đã dịch: bảng, SQL, và nơi lấy giá trị của mỗi dấu ? theo thứ tự.
type condition struct {
	table  *Table
	sql    string
	params []param
}

// param là giá trị của một dấu ?: một giá trị viết thẳng, hay một tên bắt được và đường thuộc tính sau nó (user.id).
type param struct {
	literal *syntax.Literal
	path    []string
	column  *column // cột nó được so với: giá trị đổi theo cách cột lưu (decimal, timestamp…)
}

// orderColumn là một bước ascending(({ orders }) => orders.createdAt): bảng và cột.
type orderColumn struct {
	table  *Table
	column *column
}

// Mỗi Handle nhớ bản dịch của mỗi hàm nó gặp (Handle.conditions, Handle.orders; một hàm dùng với hai Handle là hai bản
// dịch): một Handle dựng trong một request đi cùng các bản dịch của nó khi request xong. Khoá là hàm đã biên dịch, một
// con trỏ: tra không cấp phát.

// translateCondition là bản dịch điều kiện của f với h, nhớ sau lần đầu.
func translateCondition(f *compiler.Function, h *Handle) (*condition, error) {
	translations, key := &h.conditions, f
	if done, found := translations.Load(key); found {
		if err, failed := done.(error); failed {
			return nil, err
		}
		return done.(*condition), nil
	}
	c, err := (&translator{function: f, handle: h}).condition()
	if err != nil {
		translations.Store(key, err)
		return nil, err
	}
	translations.Store(key, c)
	return c, nil
}

// translateOrder là bản dịch của một hàm sắp xếp (({ orders }) => orders.createdAt).
func translateOrder(f *compiler.Function, h *Handle) (*orderColumn, error) {
	translations, key := &h.orders, f
	if done, found := translations.Load(key); found {
		if err, failed := done.(error); failed {
			return nil, err
		}
		return done.(*orderColumn), nil
	}
	t := &translator{function: f, handle: h}
	o, err := t.order()
	if err != nil {
		translations.Store(key, err)
		return nil, err
	}
	translations.Store(key, o)
	return o, nil
}

// selected là một hàm select đã đọc: bảng của nó và các cột nó nêu.
type selected struct {
	table *Table
	*selection
}

// translateSelect là bản dịch của một hàm select (({ users }) => ({ id: users.id, hash: users.passwordHash })).
func translateSelect(f *compiler.Function, h *Handle) (*selected, error) {
	if done, found := h.selections.Load(f); found {
		if err, failed := done.(error); failed {
			return nil, err
		}
		return done.(*selected), nil
	}
	s, err := (&translator{function: f, handle: h}).selected()
	if err != nil {
		h.selections.Store(f, err)
		return nil, err
	}
	h.selections.Store(f, s)
	return s, nil
}

func (t *translator) selected() (*selected, error) {
	expression, err := t.body("select")
	if err != nil {
		return nil, err
	}
	example := t.handle.names[0]
	object, ok := expression.(*syntax.Object)
	if !ok || len(object.Properties) == 0 {
		return nil, t.fail(expression.At(), "select names the columns of a row, ({ %s }) => ({ key: %s.column })", example, example)
	}
	var columns []column
	var keys []string
	for _, p := range object.Properties {
		if _, spread := p.Value.(*syntax.Spread); spread || p.Computed != nil {
			return nil, t.fail(p.Pos, "select names each column, key: %s.column: ...x and [x] come in a later slice of engine3", example)
		}
		c, isColumn, err := t.columnOf(p.Value)
		if err != nil {
			return nil, err
		}
		if !isColumn {
			return nil, t.fail(p.Value.At(), "%s is not a column: select takes %s.column, and a value computed from one is made after the statement", p.Key, example)
		}
		if slices.Contains(keys, p.Key) {
			return nil, t.fail(p.Pos, "select has the key %s twice", p.Key)
		}
		columns, keys = append(columns, *c), append(keys, p.Key)
	}
	return &selected{table: t.table, selection: &selection{columns: columns, shape: value.NewShape(keys)}}, nil
}

type translator struct {
	function *compiler.Function
	handle   *Handle
	table    *Table // bảng của câu; với (tables) => …, nil tới khi thân nêu nó
	name     string // tên đứng cho bảng trong thân: orders của ({ orders }), o của ({ orders: o })
	context  string // tên đứng cho mọi bảng: tables của (tables) => …, "" khi tham số là ({ orders })
	params   []param
}

// shown là bảng như người viết gọi nó, cho lời báo: orders, hay tables.orders.
func (t *translator) shown() string {
	if t.context != "" && t.table != nil {
		return t.context + "." + t.table.name
	}
	return t.name
}

func (t *translator) fail(at syntax.Pos, format string, arguments ...any) error {
	return &placed{at: fmt.Sprintf("%s:%d:%d", t.function.File, at.Line, at.Column), message: fmt.Sprintf(format, arguments...)}
}

// placed là lỗi của một bản dịch, ở chỗ của nó trong hàm điều kiện: lỗi của câu lệnh mang chỗ ấy (refused), không phải
// chỗ của lời gọi .where(…).
type placed struct{ at, message string }

func (p *placed) Error() string { return p.at + ": " + p.message }

// refused là lỗi err của một bản dịch thành lỗi của câu lệnh, ở chỗ của nó.
func refused(err error) value.Value {
	var p *placed
	if errors.As(err, &p) {
		return value.Fail(value.TypeCode, "%s", p.message).Within(p.at)
	}
	return value.Fail(value.TypeCode, "%v", err)
}

// body là thân của hàm: một biểu thức; tham số là ({ orders }) nêu một bảng của Handle, hay một tên đứng cho mọi bảng.
func (t *translator) body(word string) (syntax.Expression, error) {
	arrow := t.function.Syntax
	if arrow == nil {
		return nil, fmt.Errorf("%s takes a function ({ %s }) => …", word, t.handle.names[0])
	}
	if len(arrow.Parameters) != 1 || arrow.Parameters[0].Rest || arrow.Parameters[0].Default != nil {
		return nil, t.fail(arrow.Pos, "%s takes a function of one table, like ({ %s }) => …", word, t.handle.names[0])
	}
	switch p := arrow.Parameters[0]; {
	case p.Pattern == nil:
		t.context = p.Name
	case p.Pattern.List || len(p.Pattern.Properties) == 0:
		return nil, t.fail(p.Pos, "%s takes its table by name, like ({ %s }) => …", word, t.handle.names[0])
	case len(p.Pattern.Properties) > 1:
		return nil, t.fail(p.Pattern.Properties[1].Pos, "one statement reads one table: several in one, ({ a, b }) => …, come in a later slice of engine3")
	default:
		named := p.Pattern.Properties[0]
		if named.Rest || named.Default != nil || named.Pattern != nil {
			return nil, t.fail(named.Pos, "%s takes its table by name, like ({ %s }) => …", word, t.handle.names[0])
		}
		if t.table = t.handle.tables[named.Key]; t.table == nil {
			return nil, t.noTable(named.Pos, named.Key)
		}
		t.name = named.Name
	}
	expression, ok := arrow.Body.(syntax.Expression)
	if !ok {
		return nil, t.fail(arrow.Pos, "write the %s as an expression, ({ %s }) => …, not a block with return", word, t.handle.names[0])
	}
	return expression, nil
}

// noTable là lỗi của một bảng Handle không có. Dạng cũ (orders) => orders.status đọc ra đây: orders là mọi bảng, status
// không là bảng nào.
func (t *translator) noTable(at syntax.Pos, name string) error {
	if t.handle.tables[t.context] != nil {
		return t.fail(at, "the function takes every table, and %s is not one of %s: take the table out, ({ %s }) => %s.%s",
			name, strings.Join(t.handle.names, ", "), t.context, t.context, name)
	}
	return t.fail(at, "%s has no table %s: it is one of %s", t.handle.shown, name, strings.Join(t.handle.names, ", "))
}

// isTable là e có phải bảng của câu: tên của nó, hay tables.orders; tables.orders đầu tiên quyết bảng của câu.
func (t *translator) isTable(e syntax.Expression) (bool, error) {
	if t.context == "" {
		id, ok := e.(*syntax.Identifier)
		return ok && id.Name == t.name, nil
	}
	member, ok := e.(*syntax.Member)
	if !ok {
		return false, nil
	}
	if id, ok := member.Object.(*syntax.Identifier); !ok || id.Name != t.context {
		return false, nil
	}
	table := t.handle.tables[member.Name]
	switch {
	case table == nil:
		return false, t.noTable(member.Pos, member.Name)
	case t.table != nil && t.table != table:
		return false, t.fail(member.Pos, "one statement reads one table, and this one reads %s: several in one come in a later slice of engine3", t.table.name)
	}
	t.table = table
	return true, nil
}

func (t *translator) condition() (*condition, error) {
	expression, err := t.body("condition")
	if err != nil {
		return nil, err
	}
	sql, err := t.boolean(expression)
	if err != nil {
		return nil, err
	}
	if t.table == nil {
		return nil, t.fail(expression.At(), "the condition names no table: like ({ %s }) => …", t.handle.names[0])
	}
	return &condition{table: t.table, sql: sql, params: t.params}, nil
}

func (t *translator) order() (*orderColumn, error) {
	expression, err := t.body("order")
	if err != nil {
		return nil, err
	}
	c, isColumn, err := t.columnOf(expression)
	if err != nil {
		return nil, err
	}
	if !isColumn {
		return nil, t.fail(expression.At(), "an order is one column, ({ %s }) => %s.column", t.handle.names[0], t.handle.names[0])
	}
	return &orderColumn{table: t.table, column: c}, nil
}

// boolean dịch một biểu thức đúng hay sai.
func (t *translator) boolean(e syntax.Expression) (string, error) {
	switch e := e.(type) {
	case *syntax.Logical:
		if e.Op != "&&" && e.Op != "||" {
			return "", t.fail(e.Pos, "%s in a condition comes in a later slice of engine3", e.Op)
		}
		left, err := t.boolean(e.Left)
		if err != nil {
			return "", err
		}
		right, err := t.boolean(e.Right)
		if err != nil {
			return "", err
		}
		op := " AND "
		if e.Op == "||" {
			op = " OR "
		}
		return "(" + left + op + right + ")", nil
	case *syntax.Unary:
		if e.Op != "!" {
			return "", t.fail(e.Pos, "%s in a condition comes in a later slice of engine3", e.Op)
		}
		inner, err := t.boolean(e.Operand)
		if err != nil {
			return "", err
		}
		return "NOT (" + inner + ")", nil
	case *syntax.Binary:
		return t.compare(e)
	case *syntax.Member:
		c, isColumn, err := t.columnOf(e)
		if err != nil {
			return "", err
		}
		if isColumn && c.kind == "boolean" {
			return quote(c.name) + " = 1", nil
		}
		if isColumn {
			return "", t.fail(e.Pos, "%s.%s is a %s, not true or false: compare it, like %s.%s === …", t.shown(), c.name, c.kind, t.shown(), c.name)
		}
	case *syntax.Literal:
		if e.Kind == syntax.BooleanLiteral {
			if e.Truth {
				return "1", nil
			}
			return "0", nil
		}
	}
	return "", t.fail(e.At(), "this condition comes in a later slice of engine3: a condition is comparisons of columns (===, !==, <, <=, >, >=) joined by &&, ||, !")
}

// comparisons là các phép so, và phép SQL của chúng. === là IS, không phải =: so cả null như JavaScript (null === null).
var comparisons = map[string]string{"===": "IS", "!==": "IS NOT", "<": "<", "<=": "<=", ">": ">", ">=": ">="}

// compare dịch một phép so: ít nhất một vế là một cột; vế kia là một cột, một giá trị viết thẳng, hay một tên bắt được.
func (t *translator) compare(e *syntax.Binary) (string, error) {
	op, ok := comparisons[e.Op]
	if !ok {
		if e.Op == "==" || e.Op == "!=" {
			return "", t.fail(e.Pos, "a condition compares with === and !==: write %s=", e.Op)
		}
		return "", t.fail(e.Pos, "%s in a condition comes in a later slice of engine3", e.Op)
	}
	left, leftColumn, leftParam, err := t.operand(e.Left)
	if err != nil {
		return "", err
	}
	right, rightColumn, rightParam, err := t.operand(e.Right)
	if err != nil {
		return "", err
	}
	if leftColumn == nil && rightColumn == nil {
		return "", t.fail(e.Pos, "this comparison has no column of a table: write it outside the condition")
	}
	ordering := op != "IS" && op != "IS NOT"
	for _, c := range []*column{leftColumn, rightColumn} {
		if ordering && c != nil && c.nullable {
			return "", t.fail(e.Pos, "%s.%s may be null and %s orders it: comparing a nullable column comes in a later slice of engine3", t.shown(), c.name, e.Op)
		}
		if ordering && c != nil && (c.kind == "boolean" || c.kind == "choice") {
			return "", t.fail(e.Pos, "%s.%s is a %s: %s does not order it", t.shown(), c.name, c.kind, e.Op)
		}
	}
	// một giá trị so với một cột đổi theo cách cột ấy lưu
	if leftParam >= 0 {
		t.params[leftParam].column = rightColumn
	}
	if rightParam >= 0 {
		t.params[rightParam].column = leftColumn
	}
	return left + " " + op + " " + right, nil
}

// operand dịch một vế của phép so: SQL của nó, cột nếu nó là một cột, và chỗ của tham số ? nó thêm (-1 khi không).
func (t *translator) operand(e syntax.Expression) (string, *column, int, error) {
	switch e := e.(type) {
	case *syntax.Literal:
		switch e.Kind {
		case syntax.NullLiteral:
			return "NULL", nil, -1, nil
		case syntax.UndefinedLiteral:
			return "", nil, -1, t.fail(e.Pos, "a column is never undefined: compare it with null")
		}
		t.params = append(t.params, param{literal: e})
		return "?", nil, len(t.params) - 1, nil
	case *syntax.Member, *syntax.Identifier:
		c, isColumn, err := t.columnOf(e)
		if err != nil {
			return "", nil, -1, err
		}
		if isColumn {
			return quote(c.name), c, -1, nil
		}
		path, err := t.path(e)
		if err != nil {
			return "", nil, -1, err
		}
		t.params = append(t.params, param{path: path})
		return "?", nil, len(t.params) - 1, nil
	}
	return "", nil, -1, t.fail(e.At(), "a value computed in the condition comes in a later slice of engine3: put it in a const before the statement")
}

// columnOf là cột của e khi e là bảng.cột; false (không lỗi) khi e là thứ khác.
func (t *translator) columnOf(e syntax.Expression) (*column, bool, error) {
	whole, err := t.isTable(e)
	if err != nil {
		return nil, false, err
	}
	if whole {
		return nil, false, t.fail(e.At(), "%s is the whole table: name a column, %s.column", t.shown(), t.shown())
	}
	if id, ok := e.(*syntax.Identifier); ok && t.context != "" && id.Name == t.context {
		return nil, false, t.fail(id.Pos, "%s is every table: name a column of one, %s.%s.column", t.context, t.context, t.handle.names[0])
	}
	member, ok := e.(*syntax.Member)
	if !ok {
		return nil, false, nil
	}
	if of, err := t.isTable(member.Object); err != nil {
		return nil, false, err
	} else if !of {
		if inner, nested := member.Object.(*syntax.Member); nested {
			if of, err := t.isTable(inner.Object); err != nil {
				return nil, false, err
			} else if of {
				return nil, false, t.fail(member.Pos, "%s.%s.%s: a column has no keys here", t.shown(), inner.Name, member.Name)
			}
		}
		return nil, false, nil
	}
	c := t.table.column(member.Name)
	if c == nil {
		return nil, false, t.fail(member.Pos, "%s has no column %s: %s", t.shown(), member.Name, t.table.names())
	}
	return c, true, nil
}

// path là một tên bắt được và các khoá sau nó: status, user.id. Tên phải là một biến hàm bắt (của hàm bao nó, hay của
// cấp file).
func (t *translator) path(e syntax.Expression) ([]string, error) {
	switch e := e.(type) {
	case *syntax.Identifier:
		if !slices.ContainsFunc(t.function.Captures, func(c compiler.Capture) bool { return c.Name == e.Name }) {
			return nil, t.fail(e.Pos, "%s is not a variable the condition can read: a condition reads its table, values written in it, and variables around it", e.Name)
		}
		return []string{e.Name}, nil
	case *syntax.Member:
		head, err := t.path(e.Object)
		if err != nil {
			return nil, err
		}
		return append(head, e.Name), nil
	}
	return nil, t.fail(e.At(), "a value computed in the condition comes in a later slice of engine3: put it in a const before the statement")
}

// quote là tên một bảng hay cột trong SQL, trong dấu huyền: SQLite luôn đọc nó là một tên. Trong ngoặc kép, một tên
// file không có (một cột struct khai mà migrate chưa thêm) thành một chuỗi, và câu chạy không lỗi trên chữ ấy (DQS của
// SQLite). Tên đã qua tableName, struct: không có dấu huyền.
func quote(name string) string { return "`" + name + "`" }
