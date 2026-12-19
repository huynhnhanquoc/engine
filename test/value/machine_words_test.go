package value_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ nhận máy (value.StructFor, 17/12/2026) khai đúng các đối số như hàm JavaScript khai: 0 tới 4 tham số Value, hay
// một ...Value. Đối số thiếu là undefined, thừa thì bỏ; f.length là số tham số Value khai; một chữ khai 5 tham số không
// là chữ; gọi không có máy là lỗi nói rõ. Máy ở đây là một máy giả chỉ đếm byte.

type countingMachine struct{ made uint64 }

func (*countingMachine) Call(value.Value, ...value.Value) value.Value { return value.Value{} }
func (m *countingMachine) Made(bytes uint64) value.Value              { m.made += bytes; return value.Value{} }

type shapes struct{}

func (*shapes) Library() string { return "shapes" }

func (*shapes) Zero(*countingMachine) value.Value { return value.Number(0) }
func (*shapes) One(_ *countingMachine, a value.Value) value.Value {
	return value.Array(a)
}
func (*shapes) Two(_ *countingMachine, a, b value.Value) value.Value { return value.Array(a, b) }
func (*shapes) Three(_ *countingMachine, a, b, c value.Value) value.Value {
	return value.Array(a, b, c)
}
func (*shapes) Four(_ *countingMachine, a, b, c, d value.Value) value.Value {
	return value.Array(a, b, c, d)
}
func (*shapes) Five(_ *countingMachine, a, b, c, d, e value.Value) value.Value {
	return value.Undefined()
}
func (*shapes) Many(_ *countingMachine, arguments ...value.Value) value.Value {
	return value.Number(float64(len(arguments)))
}

func TestMachineWordsTakeTheirArguments(t *testing.T) {
	library := value.StructFor[*countingMachine](&shapes{})
	words := value.WordsOfValue(library)
	for name, want := range map[string]int{"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "many": 0} {
		if _, found := words.Word(name); !found {
			t.Fatalf("%s is no word", name)
		}
		if got := words.Length(name); got != want {
			t.Errorf("%s.length is %d, want %d", name, got, want)
		}
	}
	if _, found := words.Word("five"); found {
		t.Error("a word of five arguments is taken: a library word declares at most four, or ...Value")
	}

	m := &countingMachine{}
	call := func(name string, arguments ...value.Value) value.Value {
		word, _ := words.Word(name)
		return word(library.Struct(), m, arguments)
	}
	one, two := value.Number(1), value.Number(2)
	if got := call("four", one); got.Length() != 4 || got.Index(0).Number() != 1 || !got.Index(1).IsUndefined() || !got.Index(3).IsUndefined() {
		t.Errorf("four(1): %v, want [1, undefined, undefined, undefined]", got)
	}
	if got := call("two", one, two, value.Number(3)); got.Length() != 2 || got.Index(1).Number() != 2 {
		t.Errorf("two(1, 2, 3): %v, want [1, 2]", got)
	}
	if got := call("many", one, two, one); got.Number() != 3 {
		t.Errorf("many(1, 2, 1): %v, want 3", got)
	}
	if got := call("zero", one); got.Number() != 0 {
		t.Errorf("zero(1): %v, want 0", got)
	}

	// kết quả được đếm trên máy như nó tự giữ: một mảng mới, không phải một số
	before := m.made
	call("two", one, two)
	if m.made == before {
		t.Error("two(1, 2) made an array and the machine counted nothing")
	}
	before = m.made
	call("zero")
	if m.made != before {
		t.Error("zero() gave a number and the machine counted bytes for it")
	}

	// không có máy
	word, _ := words.Word("one")
	if got := word(library.Struct(), nil, []value.Value{one}); !got.IsInvalid() ||
		got.Error().Error() != "one cannot run here: a library word runs inside the run that calls it, and none was given" {
		t.Errorf("one without a machine: %v", got)
	}
}

// Bảng của một loại dựng một lần, và lần đầu thắng: loại có chữ nhận máy mà lần đầu được gói bằng value.Struct thì
// bảng không biết dạng nhận máy. Chữ ấy không rơi xuống đường reflect (nơi máy thành một đối số của chương trình và lời
// báo là "takes 2 arguments, got 1"): nó nói thẳng phải gói bằng StructFor từ lần đầu.

type wrappedFirst struct{}

func (*wrappedFirst) Library() string                                   { return "wrappedFirst" }
func (*wrappedFirst) One(_ *countingMachine, a value.Value) value.Value { return a }

// Call của một tên toàn cục (Number(x)) theo cùng luật.
type calledFirst struct{}

func (*calledFirst) Library() string                                    { return "calledFirst" }
func (*calledFirst) Call(_ *countingMachine, a value.Value) value.Value { return a }

func TestMachineWordsInATableStructBuilt(t *testing.T) {
	_ = value.Struct(&calledFirst{})
	call, _ := value.WordsOfValue(value.StructFor[*countingMachine](&calledFirst{})).Call()
	if got := call(&calledFirst{}, &countingMachine{}, []value.Value{value.Number(7)}); !got.IsInvalid() ||
		got.Error().Error() != "calledFirst.call takes the machine: wrap calledFirst with runtime.Struct (value.StructFor) the first time, not value.Struct" {
		t.Errorf("calledFirst(7) in a table Struct built: %v %v", got.Number(), got.Error())
	}

	_ = value.Struct(&wrappedFirst{}) // lần đầu: Struct, không phải StructFor
	library := value.StructFor[*countingMachine](&wrappedFirst{})
	word, found := value.WordsOfValue(library).Word("one")
	if !found {
		t.Fatal("one is no word")
	}
	got := word(library.Struct(), &countingMachine{}, []value.Value{value.Number(7)})
	want := "wrappedFirst.one takes the machine: wrap wrappedFirst with runtime.Struct (value.StructFor) the first time, not value.Struct"
	if !got.IsInvalid() || got.Error().Error() != want {
		t.Errorf("one(7) in a table Struct built: %v %v", got.Number(), got.Error())
	}
}
