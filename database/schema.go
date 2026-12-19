package database

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Field là một cột trong struct bảng: kiểu dữ liệu và các ràng buộc đi kèm.
type Field struct {
	kind     string
	key      string
	scale    int
	nullable bool
	choices  []string
	rules    []string
}

func (f *Field) Nullable(v ...value.Value) (*Field, error) { return f.rule0("nullable", v) }
func (f *Field) Index(v ...value.Value) (*Field, error)    { return f.rule0("index", v) }
func (f *Field) Unique(v ...value.Value) (*Field, error)   { return f.rule0("unique", v) }
func (f *Field) Email(v ...value.Value) (*Field, error)    { return f.rule0("email", v) }
func (f *Field) Created(v ...value.Value) (*Field, error)  { return f.rule0("created", v) }
func (f *Field) Updated(v ...value.Value) (*Field, error)  { return f.rule0("updated", v) }
func (f *Field) Readonly(v ...value.Value) (*Field, error) { return f.rule0("readonly", v) }
func (f *Field) Secret(v ...value.Value) (*Field, error)   { return f.rule0("secret", v) }

func (f *Field) Max(v ...value.Value) (*Field, error)     { return f.rule1("max", v) }
func (f *Field) Min(v ...value.Value) (*Field, error)     { return f.rule1("min", v) }
func (f *Field) Default(v ...value.Value) (*Field, error) { return f.rule1("default", v) }
func (f *Field) Label(v ...value.Value) (*Field, error)   { return f.rule1("label", v) }

func (f *Field) rule0(name string, arguments []value.Value) (*Field, error) {
	if len(arguments) > 0 {
		return nil, value.Errorf(value.TypeCode, ".%s() takes nothing", name)
	}
	next := *f
	next.rules = append(slices.Clip(f.rules), name)
	if name == "nullable" {
		next.nullable = true
	}
	return &next, nil
}

func (f *Field) rule1(name string, arguments []value.Value) (*Field, error) {
	if len(arguments) != 1 {
		return nil, value.Errorf(value.TypeCode, ".%s(value) takes one value", name)
	}
	next := *f
	next.rules = append(slices.Clip(f.rules), name)
	return &next, nil
}

// Struct là bảng các cột do struct({ … }) khai báo.
type Struct struct {
	names  []string
	fields []*Field
}

func (s *Struct) Key(name string) value.Value {
	return value.Fail(value.TypeCode, "a struct has no key %q: it declares a table in connection().tables({ … })", name)
}

// Schema là thư viện "schema" đưa vào vm.Library("schema", database.SchemaLibrary()).
type Schema struct{}

func SchemaLibrary() value.Value {
	return value.Struct(&Schema{})
}

func (*Schema) String(v ...value.Value) (*Field, error)    { return simpleField("string", v) }
func (*Schema) Integer(v ...value.Value) (*Field, error)   { return simpleField("integer", v) }
func (*Schema) Float(v ...value.Value) (*Field, error)     { return simpleField("float", v) }
func (*Schema) Timestamp(v ...value.Value) (*Field, error) { return simpleField("timestamp", v) }
func (*Schema) Date(v ...value.Value) (*Field, error)      { return simpleField("date", v) }
func (*Schema) Boolean(v ...value.Value) (*Field, error)   { return simpleField("boolean", v) }

func (*Schema) Id(arguments ...value.Value) (*Field, error) {
	f := &Field{kind: "id"}
	if len(arguments) > 0 {
		a := arguments[0]
		if len(arguments) > 1 || !a.IsString() || (a.String() != "uuid" && a.String() != "kitwork") {
			return nil, value.Errorf(value.TypeCode, `id() is a number counting up; id("uuid") and id("kitwork") are the other keys, got %s`, describe(a))
		}
		f.key = a.String()
	}
	return f, nil
}

func (*Schema) Decimal(arguments ...value.Value) (*Field, error) {
	if len(arguments) != 1 || !arguments[0].IsNumber() || arguments[0].Number() < 0 || arguments[0].Number() > 15 ||
		arguments[0].Number() != float64(int(arguments[0].Number())) {
		return nil, value.Errorf(value.TypeCode, "decimal(scale) takes the digits after the point, from 0 to 15: decimal(2)")
	}
	return &Field{kind: "decimal", scale: int(arguments[0].Number())}, nil
}

func (*Schema) Choice(arguments ...value.Value) (*Field, error) {
	f := &Field{kind: "choice"}
	for _, a := range arguments {
		if !a.IsString() || a.String() == "" {
			return nil, value.Errorf(value.TypeCode, `choice("a", "b") takes the choices as strings, got %s`, describe(a))
		}
		f.choices = append(f.choices, a.String())
	}
	if len(f.choices) < 2 {
		return nil, value.Errorf(value.TypeCode, `choice("a", "b") takes two choices or more`)
	}
	return f, nil
}

func (*Schema) Struct(arguments ...value.Value) (*Struct, error) {
	if len(arguments) != 1 || !arguments[0].IsObject() {
		return nil, value.Errorf(value.TypeCode, "struct({ … }) takes an object of columns: struct({ id: id(), email: string() })")
	}
	s := &Struct{}
	object := arguments[0]
	for _, name := range object.Keys() {
		item, _ := object.Get(name)
		f, ok := value.As[Field](item)
		if !ok {
			return nil, value.Errorf(value.TypeCode, "struct({ %s }): a column is string(), integer(), decimal(2)…, got %s", name, describe(item))
		}
		s.names, s.fields = append(s.names, name), append(s.fields, f)
	}
	if len(s.names) == 0 {
		return nil, value.Errorf(value.TypeCode, "struct({ … }) declares one column or more")
	}
	return s, nil
}

func simpleField(kind string, arguments []value.Value) (*Field, error) {
	if len(arguments) > 0 {
		return nil, value.Errorf(value.TypeCode, "%s() takes nothing", kind)
	}
	return &Field{kind: kind}, nil
}

func describe(v value.Value) string {
	switch {
	case v.IsString():
		return strconv.Quote(v.String())
	case v.IsStruct():
		return fmt.Sprintf("a struct of the engine (%T)", v.Struct())
	}
	return v.Typeof()
}
