package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// Files giữ các kết nối SQLite đang mở trong tiến trình (mỗi file đúng một sqlite.Database).
type Files struct {
	mu   sync.Mutex
	open map[string]*sqlite.Database
}

func NewFiles() *Files { return &Files{open: map[string]*sqlite.Database{}} }

func (f *Files) get(ctx context.Context, path, shown string) (*sqlite.Database, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if database, found := f.open[path]; found {
		return database, nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("the database %s does not exist: migrate makes it from the structs", shown)
	}
	database, err := sqlite.Open(ctx, path, sqlite.Options{})
	if err != nil {
		return nil, fmt.Errorf("the database %s: %w", shown, err)
	}
	f.open[path] = database
	return database, nil
}

func (f *Files) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var problems []error
	for path, database := range f.open {
		if err := database.Close(); err != nil {
			problems = append(problems, err)
		}
		delete(f.open, path)
	}
	return errors.Join(problems...)
}

// ConnectionLibrary là thư viện "database" của một gốc app/host: đưa ra connection().
type ConnectionLibrary struct {
	files *Files
	root  string
	label string
}

func Library(files *Files, root, label string) value.Value {
	return value.Struct(&ConnectionLibrary{files: files, root: root, label: label})
}

func (l *ConnectionLibrary) Connection(arguments ...value.Value) (*Connection, error) {
	if len(arguments) > 0 && !arguments[0].IsUndefined() {
		return nil, value.Errorf(value.TypeCode, `connection(%s): a database of the host's catalogue comes in a later slice; connection() is the app's own`, describe(arguments[0]))
	}
	return &Connection{files: l.files, root: l.root, label: l.label}, nil
}

// Connection là connection() của một gốc: chọn .schema(…) (tuỳ chọn) rồi .tables({ … }).
type Connection struct {
	files  *Files
	root   string
	label  string
	schema string
}

var (
	schemaName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	tableName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,62}$`)
)

func (c *Connection) Schema(argument value.Value) (*Connection, error) {
	if c.schema != "" {
		return nil, value.Errorf(value.TypeCode, ".schema(…) is written once, right after connection()")
	}
	if !argument.IsString() || !schemaName.MatchString(argument.String()) || argument.String() == "kitwork" {
		return nil, value.Errorf(value.TypeCode, `.schema(name) takes a name in lower case, like "billing", got %s`, describe(argument))
	}
	copied := *c
	copied.schema = argument.String()
	return &copied, nil
}

func (c *Connection) Tables(object value.Value) (*Handle, error) {
	if !object.IsObject() {
		return nil, value.Errorf(value.TypeCode, ".tables({ orders }) takes an object of structs, got %s", describe(object))
	}
	file := "kitwork.db"
	if c.schema != "" {
		file = c.schema + ".db"
	}
	h := &Handle{
		files:  c.files,
		path:   filepath.Join(c.root, ".database", "application", file),
		shown:  strings.TrimPrefix(c.label+"/.database/application/"+file, "./"),
		tables: map[string]*Table{},
	}
	for _, name := range object.Keys() {
		item, _ := object.Get(name)
		s, ok := value.As[Struct](item)
		if !ok {
			return nil, value.Errorf(value.TypeCode, ".tables({ %s }): a table is a struct({ … }), got %s", name, describe(item))
		}
		if !tableName.MatchString(name) {
			return nil, value.Errorf(value.TypeCode, ".tables({ %s }): a table's name is letters, digits and _", name)
		}
		h.tables[name] = newTable(name, s)
		h.names = append(h.names, name)
	}
	if len(h.names) == 0 {
		return nil, value.Errorf(value.TypeCode, ".tables({ … }) names one table or more")
	}
	return h, nil
}

type Table struct {
	name    string
	columns []column
	open    *selection // mọi cột không .secret(): dòng một câu không có select, và insert, trả
	key     string
}

// selection là các cột một câu đọc ra và khoá của mỗi cột trong dòng nó trả (shape, cùng thứ tự).
type selection struct {
	columns []column
	shape   *value.Shape
}

type column struct {
	name string
	*Field
}

func newTable(name string, s *Struct) *Table {
	t := &Table{name: name}
	var columns []column
	var names []string
	for i, field := range s.fields {
		t.columns = append(t.columns, column{s.names[i], field})
		if field.kind == "id" && t.key == "" {
			t.key = s.names[i]
		}
		if !field.has("secret") {
			columns, names = append(columns, column{s.names[i], field}), append(names, s.names[i])
		}
	}
	t.open = &selection{columns: columns, shape: value.NewShape(names)}
	return t
}

func (t *Table) column(name string) *column {
	for i := range t.columns {
		if t.columns[i].name == name {
			return &t.columns[i]
		}
	}
	return nil
}

func (t *Table) names() string {
	names := make([]string, len(t.columns))
	for i, c := range t.columns {
		names[i] = c.name
	}
	return strings.Join(names, ", ")
}

type Handle struct {
	files              *Files
	path               string
	shown              string
	tables             map[string]*Table
	names              []string
	conditions, orders sync.Map
	insertions         sync.Map // như conditions, cho hàm của insert
	selections         sync.Map // như conditions, cho hàm của select
	statements         statements
	database           atomic.Pointer[sqlite.Database]
}

var (
	statementWords = []string{"where", "ascending", "descending", "select", "list", "first", "count"}
	handleWords    = append(slices.Clone(statementWords), "insert")
)

func (h *Handle) Where(fn value.Value) (*Query, error)      { return (&Query{handle: h}).Where(fn) }
func (h *Handle) Ascending(fn value.Value) (*Query, error)  { return (&Query{handle: h}).Ascending(fn) }
func (h *Handle) Select(fn value.Value) (*Query, error)     { return (&Query{handle: h}).Select(fn) }
func (h *Handle) Descending(fn value.Value) (*Query, error) { return (&Query{handle: h}).Descending(fn) }

// Key là các chữ chạy câu. insert đứng một mình, chỉ có trên db: một câu đã có điều kiện không ghi dòng mới.
func (h *Handle) Key(name string) value.Value {
	switch name {
	case "insert":
		return runtime.NewNative(name, 1, func(run *runtime.Machine, arguments []value.Value) value.Value {
			return h.insert(run, arguments)
		})
	case "list", "first", "count":
		return (&Query{handle: h}).Key(name)
	}
	return noWord(name, handleWords)
}

func (h *Handle) open(ctx context.Context) (*sqlite.Database, error) {
	if database := h.database.Load(); database != nil {
		return database, nil
	}
	database, err := h.files.get(ctx, h.path, h.shown)
	if err != nil {
		return nil, err
	}
	h.database.Store(database)
	return database, nil
}
