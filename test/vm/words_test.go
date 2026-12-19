package vm_test

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Chữ của một struct (25/11/2026): value.Struct dựng các chữ của mỗi loại một lần. Một đối số và một danh sách là hàm
// Go gọi thẳng; dạng khác (hai đối số, một đối số rồi một danh sách) gọi qua reflect. Ở cả hai đường, thiếu đối số là
// undefined và thừa thì bỏ, như JavaScript.

// Shapes có một chữ mỗi dạng, và một phương thức không phải chữ (Plain nhận io.Writer, thứ JS không đưa được; từ
// 28/11/2026 string, int, bool là kiểu một chữ nhận, typed_test.go).
type Shapes struct{}

func (*Shapes) One(x value.Value) value.Value             { return listed(x) }
func (*Shapes) List(arguments ...value.Value) value.Value { return listed(arguments...) }
func (*Shapes) Two(a, b value.Value) value.Value          { return listed(a, b) }
func (*Shapes) Then(first value.Value, rest ...value.Value) value.Value {
	return listed(append([]value.Value{first}, rest...)...)
}
func (*Shapes) Plain(writer io.Writer) value.Value { return value.String(fmt.Sprint(writer)) }

// listed là các đối số viết thành chữ: số là số, thứ khác là typeof của nó.
func listed(arguments ...value.Value) value.Value {
	parts := make([]string, len(arguments))
	for i, a := range arguments {
		parts[i] = a.Typeof()
		if a.IsNumber() {
			parts[i] = strconv.FormatFloat(a.Number(), 'f', -1, 64)
		}
	}
	return value.String(strings.Join(parts, ","))
}

func TestWordShapes(t *testing.T) {
	for _, c := range []struct{ call, want string }{
		{"s.one(1)", "1"},
		{"s.one()", "undefined"},
		{"s.one(1, 2)", "1"},
		{"s.list()", ""},
		{"s.list(1, 2, 3)", "1,2,3"},
		{"s.two(1)", "1,undefined"},
		{"s.two(1, 2, 3)", "1,2"},
		{"s.then()", "undefined"},
		{"s.then(1, 2, 3)", "1,2,3"},
		{"(() => { const f = s.list; return f(4, 5); })()", "4,5"}, // một chữ đọc ra rồi mới gọi
	} {
		source := "import * as s from \"shapes\";\nreturn " + c.call + ";"
		result := vm.New().Library("shapes", value.Struct(&Shapes{})).Run(write(t, "a.work", source))
		if result.IsInvalid() || result.String() != c.want {
			t.Errorf("%s: got %q, %q; want %q", c.call, result.String(), failed(result), c.want)
		}
	}
	got := failed(vm.New().Library("shapes", value.Struct(&Shapes{})).Run(write(t, "a.work", "import * as s from \"shapes\";\nreturn s.plain(\"x\");")))
	if want := `shapes has no word "plain": list, one, then, two`; !strings.Contains(got, want) {
		t.Errorf("a method that is not a word: %q, want %q", got, want)
	}
}

// Một chữ gọi thẳng không cấp phát: một vòng gọi chữ nghìn lần nữa thì số lần cấp phát của lượt chạy gần như không
// đổi (qua reflect, mỗi lời gọi cấp phát bốn, năm lần).
func TestWordsAllocateNothing(t *testing.T) {
	for _, call := range []string{"counter.twice(i)", "counter.sum(i, 1)"} {
		allocations := func(loops int) float64 {
			file := write(t, "a.work", fmt.Sprintf(
				"import * as counter from \"counter\";\nlet s = 0;\nfor (let i = 0; i < %d; i++) { s = s + %s; }\nreturn s;", loops, call))
			return testing.AllocsPerRun(5, func() {
				if result := vm.New().Library("counter", value.Struct(&Counter{})).Run(file); result.IsInvalid() {
					t.Fatal(result.Error())
				}
			})
		}
		if more := allocations(2000) - allocations(1000); more > 50 {
			t.Errorf("%s: a thousand calls more allocate %v times more, want about none", call, more)
		}
	}
}

// Sized tự trả lời khoá của nó (Key) mà không tự trả lời chữ (không Word): value.Struct không tra bảng cho nó, vì các
// struct tự trả lời khoá sinh ra mỗi request; chữ của nó dựng lần đầu gọi (WordsOf), gọi qua reflect.
type Sized struct{}

func (*Sized) Key(name string) value.Value {
	if name == "size" {
		return value.Number(3)
	}
	return value.Value{}
}

func (*Sized) Twice(x value.Value) value.Value { return value.Number(2 * x.Number()) }

func TestWordsOfAStructThatAnswersItsKeys(t *testing.T) {
	source := "import * as sized from \"sized\";\nreturn sized.size + sized.twice(4);"
	result := vm.New().Library("sized", value.Struct(&Sized{})).Run(write(t, "a.work", source))
	if result.IsInvalid() || result.Number() != 11 {
		t.Errorf("got %v, %q; want 11", result.Number(), failed(result))
	}
}

// Unwrapped là một struct không gói bằng value.Struct: WordsOf vẫn cho các chữ của nó, gọi qua reflect.
type Unwrapped struct{}

func (*Unwrapped) Hello(name value.Value) value.Value { return value.String("hello " + name.String()) }

func TestWordsOfAStructNotWrapped(t *testing.T) {
	words := value.WordsOf(&Unwrapped{})
	word, found := words.Word("hello")
	if !found || words.Name() != "unwrapped" || words.Names() != "hello" {
		t.Fatalf("got %q %q %v", words.Name(), words.Names(), found)
	}
	if got := word(&Unwrapped{}, nil, []value.Value{value.String("shop.vn")}).String(); got != "hello shop.vn" {
		t.Errorf("got %q", got)
	}
}

type ChainChild struct{ code int }

func (c *ChainChild) Status(v value.Value) error {
	if !v.IsNumber() {
		return value.Errorf(value.TypeCode, "status takes a number, got %s", v.Typeof())
	}
	c.code = int(v.Number())
	return nil
}

type ChainParent struct {
	ChainChild
	label string
}

func (p *ChainParent) Label(v value.Value) error {
	p.label = v.String()
	return nil
}

func (p *ChainParent) Summary() value.Value {
	return value.String(fmt.Sprintf("%d:%s", p.code, p.label))
}

type ChainLib struct{}

func (*ChainLib) Make(value.Value) value.Value { return value.Struct(&ChainParent{}) }

func TestErrorWordsChainInVM(t *testing.T) {
	source := `import { make } from "chain";
const c = make();
return c.status(201).label("created").summary;`
	result := vm.New().Library("chain", value.Struct(&ChainLib{})).Run(write(t, "a.work", source))
	if result.IsInvalid() || result.String() != "201:created" {
		t.Fatalf("got %q, %q; want \"201:created\"", result.String(), failed(result))
	}

	bad := `import { make } from "chain";
return make().status("oops");`
	if got := failed(vm.New().Library("chain", value.Struct(&ChainLib{})).Run(write(t, "b.work", bad))); !strings.Contains(got, "b.work:2:15: status takes a number") {
		t.Fatalf("expected file:line:col error from error word, got %q", got)
	}
}
