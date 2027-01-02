package database

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// db.insert(({ products }) => ({ name, price })) ghi một dòng và trả dòng đã ghi (02/01/2027, docs/KITWORK_DATABASE.md
// mục 2). Tham số nêu bảng. Dữ liệu là một object viết thẳng từng cột: ({ ...form }) hay ({ products }) => form thì lỗi, vì
// người gửi form thêm role=admin là ghi được cột người viết không hề nêu (mục 8.25). Thân của hàm là code thường, máy
// chạy nó; chỉ tên các cột đọc từ cú pháp, một lần cho mỗi hàm.
//
// Kiểm hết rồi mới ghi: mọi cột sai được nêu trong một lỗi INVALID_INPUT, không dòng nào được ghi, và lời báo không mang
// giá trị. Cột không viết (hay undefined) nhận .default(…), không có thì null khi .nullable(), không thì là lỗi. Engine
// điền khoá id(…), .created() và .updated().

// insertion là một hàm của insert đã đọc: bảng của nó.
type insertion struct{ table *Table }

// translateInsert đọc hàm f một lần cho mỗi Handle, như translateCondition.
func translateInsert(f *compiler.Function, h *Handle) (*insertion, error) {
	if done, found := h.insertions.Load(f); found {
		if err, failed := done.(error); failed {
			return nil, err
		}
		return done.(*insertion), nil
	}
	i, err := (&translator{function: f, handle: h}).insertion()
	if err != nil {
		h.insertions.Store(f, err)
		return nil, err
	}
	h.insertions.Store(f, i)
	return i, nil
}

func (t *translator) insertion() (*insertion, error) {
	expression, err := t.body("insert")
	if err != nil {
		return nil, err
	}
	if t.context != "" { // (tables) => ({ name }) không nói ghi vào bảng nào
		return nil, t.fail(t.function.Syntax.Pos, "insert names its table in the function, ({ %s }) => ({ column: value })", cmp.Or(t.handle.tables[t.context], t.handle.tables[t.handle.names[0]]).name)
	}
	object, ok := expression.(*syntax.Object)
	if !ok {
		if _, list := expression.(*syntax.Array); list {
			return nil, t.fail(expression.At(), "insert writes one row, ({ %s }) => ({ … }): several rows are a for loop, one insert each", t.table.name)
		}
		return nil, t.fail(expression.At(), "insert takes its columns written out, ({ %s }) => ({ column: value }): a value made elsewhere could bring a column you did not name", t.table.name)
	}
	written := map[string]bool{}
	for _, p := range object.Properties {
		if _, spread := p.Value.(*syntax.Spread); spread || p.Computed != nil {
			return nil, t.fail(p.Pos, "insert takes its columns written out, name: value: ...x and [x] could bring a column you did not name, one a client sent; %s has %s",
				t.table.name, t.table.names())
		}
		c := t.table.column(p.Key)
		if c == nil {
			return nil, t.fail(p.Pos, "%s has no column %s; its columns are %s", t.table.name, p.Key, t.table.names())
		}
		if c.filled() {
			return nil, t.fail(p.Pos, "the engine fills %s.%s (%s): leave it out of the insert", t.table.name, c.name, c.spelling())
		}
		written[p.Key] = true
	}
	var missing []string
	for i := range t.table.columns {
		if c := &t.table.columns[i]; !written[c.name] && !c.filled() && !c.nullable && !c.hasDefault {
			missing = append(missing, c.name)
		}
	}
	if len(missing) > 0 {
		return nil, t.fail(object.Pos, "an insert into %s needs %s: a column left out is .nullable() or has .default(…)", t.table.name, strings.Join(missing, ", "))
	}
	return &insertion{table: t.table}, nil
}

// unwritten là đối số của hàm insert: mọi bảng theo tên, mỗi bảng chưa có dòng nào để đọc (rowless).
type unwritten struct{}

func (*unwritten) Key(table string) value.Value { return value.Struct(&rowless{table: table}) }

type rowless struct{ table string }

func (r *rowless) Key(name string) value.Value {
	return value.Fail(value.TypeCode, "%s is the table this insert writes, and it has no row yet: %s.%s has no value", r.table, r.table, name)
}

func (h *Handle) insert(run *runtime.Machine, arguments []value.Value) value.Value {
	if run.Loading() {
		return loading("insert() writes")
	}
	if len(arguments) != 1 {
		return value.Fail(value.TypeCode, "insert takes one function, ({ %s }) => ({ column: value })", h.names[0])
	}
	closure, ok := arguments[0].Function().(*runtime.Closure)
	if !ok || !arguments[0].IsFunction() {
		return value.Fail(value.TypeCode, "insert takes a function written in the program, ({ %s }) => ({ column: value }), got %s", h.names[0], describe(arguments[0]))
	}
	i, err := translateInsert(closure.Function(), h)
	if err != nil {
		return refused(err)
	}
	data := run.Call(arguments[0], value.Struct(&unwritten{}))
	if data.IsInvalid() {
		return data
	}
	stored, err := i.table.row(data, time.Now())
	if err != nil {
		return value.Error(err)
	}
	ctx := contextOf(run)
	database, err := h.open(ctx)
	if err != nil {
		return value.Fail(value.DatabaseCode, "%v", err)
	}
	var row, failure value.Value
	_, err = database.Write(ctx, "", func(tx *sqlite.Transaction) error {
		raw, err := i.table.write(tx, stored)
		if err != nil {
			return err
		}
		// đổi và trả năng lượng, byte ngay trong giao dịch: không trả nổi thì dòng cũng không được ghi
		if row, failure = (&Query{handle: h}).decode(run, i.table, i.table.open, raw); failure.IsInvalid() {
			return failure.Error()
		}
		return nil
	})
	switch {
	case failure.IsInvalid():
		return failure
	case err != nil:
		return writeFailed(err, h, i.table)
	}
	return row
}

// row là giá trị mỗi cột như file lưu, theo thứ tự cột của bảng, từ object data của người viết; lỗi nêu mọi cột sai.
func (t *Table) row(data value.Value, now time.Time) ([]any, error) {
	stored := make([]any, len(t.columns))
	var problems []string
	for i := range t.columns {
		c := &t.columns[i]
		if c.filled() {
			stored[i] = c.fill(now)
			continue
		}
		v, _ := data.Get(c.name)
		if v.IsUndefined() && c.hasDefault {
			v = c.byDefault
		}
		kept, problem := c.store(v)
		if problem != "" {
			problems = append(problems, c.name+": "+problem)
			continue
		}
		stored[i] = kept
	}
	if len(problems) > 0 {
		return nil, value.Errorf(value.InvalidInputCode, "the row for %s is not valid: %s", t.name, strings.Join(problems, "; "))
	}
	return stored, nil
}

// write ghi một dòng rồi đọc lại nó trong cùng giao dịch, đúng như file giữ nó.
func (t *Table) write(tx *sqlite.Transaction, stored []any) ([]any, error) {
	result, err := tx.Exec("INSERT INTO "+quote(t.name)+" ("+quoted(t.columns)+") VALUES (?"+strings.Repeat(", ?", len(stored)-1)+")", stored...)
	if err != nil {
		return nil, err
	}
	key, where := any(nil), "rowid"
	for i, c := range t.columns {
		if c.name == t.key {
			key, where = stored[i], quote(c.name)
		}
	}
	if key == nil { // id(): NULL vào một INTEGER PRIMARY KEY là SQLite đếm
		if key, err = result.LastInsertId(); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query("SELECT "+quoted(t.open.columns)+" FROM "+quote(t.name)+" WHERE "+where+" = ?", key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("the row written into %s is not there by its %s: an id() is an INTEGER PRIMARY KEY in the file", t.name, where)
	}
	raw, into := make([]any, len(t.open.columns)), make([]any, len(t.open.columns))
	for i := range raw {
		into[i] = &raw[i]
	}
	if err := rows.Scan(into...); err != nil {
		return nil, err
	}
	return raw, rows.Err()
}

// quoted là tên các cột trong một câu SQL.
func quoted(columns []column) string {
	names := make([]string, len(columns))
	for i, c := range columns {
		names[i] = quote(c.name)
	}
	return strings.Join(names, ", ")
}

// writeFailed là lỗi của một câu ghi: trùng một cột duy nhất là CONFLICT nêu cột, còn lại như một câu đọc.
func writeFailed(err error, h *Handle, table *Table) value.Value {
	if _, after, found := strings.Cut(err.Error(), "UNIQUE constraint failed: "); found {
		columns := strings.Split(sqliteCode.ReplaceAllString(after, ""), ", ")
		for i, c := range columns {
			columns[i] = strings.TrimPrefix(c, table.name+".")
		}
		return value.Fail(value.ConflictCode, "%s has a row with the same %s already", table.name, strings.Join(columns, ", "))
	}
	return failed(err, h, table)
}

// filled là một cột engine điền, người viết không ghi được.
func (f *Field) filled() bool { return f.kind == "id" || f.has("created") || f.has("updated") }

func (f *Field) has(rule string) bool { return slices.Contains(f.rules, rule) }

// spelling là cách viết cột engine điền, cho lời báo.
func (f *Field) spelling() string {
	switch {
	case f.kind != "id":
		return f.kind + "()." + f.rules[slices.IndexFunc(f.rules, func(r string) bool { return r == "created" || r == "updated" })] + "()"
	case f.key != "":
		return `id("` + f.key + `")`
	}
	return "id()"
}

// fill là giá trị engine điền; nil cho id(), SQLite đếm.
func (f *Field) fill(now time.Time) any {
	switch {
	case f.kind != "id":
		return now.UTC().Format(timestampLayout)
	case f.key == "uuid":
		return uuidV7(now)
	case f.key == "kitwork":
		return kitID(now)
	}
	return nil
}

const (
	// maxInteger là số nguyên lớn nhất một số của JavaScript giữ đúng, 2^53−1; maxDigits là số chữ số một decimal giữ.
	maxInteger = 1<<53 - 1
	maxDigits  = 15
)

// emailAddress là địa chỉ <input type="email"> của HTML nhận, nên server nhận đúng cái trình duyệt nhận.
var emailAddress = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")

// store là v như cột lưu nó, hay problem: cái sai, không nhắc giá trị (nó của người gửi, và lời báo vào nhật ký).
func (f *Field) store(v value.Value) (stored any, problem string) {
	if v.IsUndefined() || v.IsNull() {
		if f.nullable {
			return nil, ""
		}
		return nil, "needs a value"
	}
	wrong := func(want string) (any, string) { return nil, "takes " + want + ", got " + kindOf(v) }
	switch f.kind {
	case "integer", "float", "decimal":
		if !v.IsNumber() {
			if v.IsString() { // dữ liệu của form luôn là chữ
				return wrong("a number: write Number(…)")
			}
			return wrong("a number")
		}
		n := v.Number()
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, "takes a number, got " + strconv.FormatFloat(n, 'g', -1, 64)
		}
		if problem := f.bounds(n, ""); problem != "" {
			return nil, problem
		}
		return f.number(n)
	case "boolean":
		if !v.IsBoolean() {
			return wrong("true or false")
		}
		if v.Boolean() {
			return int64(1), ""
		}
		return int64(0), ""
	case "timestamp":
		t := v.Time()
		if v.IsNumber() {
			if n := v.Number(); n != math.Trunc(n) || math.Abs(n) > maxInteger {
				return nil, "takes whole milliseconds since 1970, or new Date(…)"
			}
			t = time.UnixMilli(int64(v.Number()))
		} else if !v.IsTime() {
			return wrong("a time: write new Date(…)")
		}
		if _, err := instant(t); err != nil { // một thời điểm ghi được thì đọc lại được
			return nil, err.Error()
		}
		return t.UTC().Format(timestampLayout), ""
	}
	if !v.IsString() {
		return wrong("a string")
	}
	text := v.String()
	switch f.kind {
	case "choice":
		if !slices.Contains(f.choices, text) {
			return nil, "takes one of " + strings.Join(f.choices, ", ")
		}
	case "date":
		if day, err := time.Parse(time.DateOnly, text); err != nil || day.Format(time.DateOnly) != text {
			return nil, "takes a day written YYYY-MM-DD"
		}
	default: // string
		if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
			return nil, "takes text in UTF-8 without the NUL character"
		}
		if problem := f.bounds(float64(utf8.RuneCountInString(text)), " character"); problem != "" {
			return nil, problem
		}
		if f.has("email") && !emailAddress.MatchString(text) {
			return nil, "takes an email address"
		}
	}
	return text, ""
}

// number là số n như cột lưu: integer là số nguyên, decimal là số nguyên × 10^scale, không làm tròn lặng lẽ.
func (f *Field) number(n float64) (any, string) {
	switch f.kind {
	case "integer":
		if n != math.Trunc(n) {
			return nil, "takes a whole number"
		}
		if math.Abs(n) > maxInteger {
			return nil, "takes a whole number up to 2^53−1"
		}
		return int64(n), ""
	case "decimal":
		whole, fraction, _ := strings.Cut(strconv.FormatFloat(math.Abs(n), 'f', -1, 64), ".")
		if len(fraction) > f.scale {
			return nil, fmt.Sprintf("takes at most %d digits after the point: round it first", f.scale)
		}
		if len(strings.TrimPrefix(whole, "0")) > maxDigits-f.scale {
			return nil, fmt.Sprintf("takes at most %d digits before the point", maxDigits-f.scale)
		}
		return int64(math.Round(n * math.Pow10(f.scale))), ""
	}
	return n, ""
}

// bounds là .min(…), .max(…): của một số là giá trị, của một chuỗi là số ký tự.
func (f *Field) bounds(n float64, unit string) string {
	text := func(n float64) string {
		if unit != "" && n != 1 {
			unit += "s"
		}
		return strconv.FormatFloat(n, 'f', -1, 64) + unit
	}
	switch {
	case f.min != nil && n < *f.min:
		return "takes at least " + text(*f.min)
	case f.max != nil && n > *f.max:
		return "takes at most " + text(*f.max)
	}
	return ""
}

// kindOf là loại của v, không nhắc giá trị của nó.
func kindOf(v value.Value) string {
	switch {
	case v.IsNull():
		return "null"
	case v.IsTime():
		return "a time"
	case v.IsArray():
		return "an array"
	case v.Typeof() == "object":
		return "an object"
	}
	return "a " + v.Typeof()
}
