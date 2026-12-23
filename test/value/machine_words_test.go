package value_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ nhận lượt chạy (17/12/2026) khai đúng các đối số như hàm JavaScript khai: 0 tới 4 tham số Value, hay
// một ...Value. Đối số thiếu là undefined, thừa thì bỏ; f.length là số tham số Value khai; một chữ khai 5 tham số không
// là chữ.

type shapes struct{}

func (*shapes) Library() string { return "shapes" }

func (*shapes) Zero(*value.Execution) value.Value { return value.Number(0) }
func (*shapes) One(_ *value.Execution, a value.Value) value.Value {
	return value.Array(a)
}
func (*shapes) Two(_ *value.Execution, a, b value.Value) value.Value { return value.Array(a, b) }
func (*shapes) Three(_ *value.Execution, a, b, c value.Value) value.Value {
	return value.Array(a, b, c)
}
func (*shapes) Four(_ *value.Execution, a, b, c, d value.Value) value.Value {
	return value.Array(a, b, c, d)
}
func (*shapes) Five(_ *value.Execution, a, b, c, d, e value.Value) value.Value {
	return value.Undefined()
}
func (*shapes) Many(_ *value.Execution, arguments ...value.Value) value.Value {
	return value.Number(float64(len(arguments)))
}

func TestRunTakingWordsTakeTheirArguments(t *testing.T) {
	library := value.Struct(&shapes{})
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

	m := &newRun(1 << 30).Execution
	call := func(name string, arguments ...value.Value) value.Value {
		word, _ := words.Word(name)
		return word(library.Struct(), m, arguments)
	}
	one, two := value.Number(1), value.Number(2)
	if got := call("four", one); got.Len() != 4 || got.Index(0).Number() != 1 || !got.Index(1).IsUndefined() || !got.Index(3).IsUndefined() {
		t.Errorf("four(1): %v, want [1, undefined, undefined, undefined]", got)
	}
	if got := call("two", one, two, value.Number(3)); got.Len() != 2 || got.Index(1).Number() != 2 {
		t.Errorf("two(1, 2, 3): %v, want [1, 2]", got)
	}
	if got := call("many", one, two, one); got.Number() != 3 {
		t.Errorf("many(1, 2, 1): %v, want 3", got)
	}
	if got := call("zero", one); got.Number() != 0 {
		t.Errorf("zero(1): %v, want 0", got)
	}

	// kết quả được đếm trên lượt chạy như nó tự giữ: một mảng mới, không phải một số
	before := m.Bytes()
	call("two", one, two)
	if m.Bytes() == before {
		t.Error("two(1, 2) made an array and the run counted nothing")
	}
	before = m.Bytes()
	call("zero")
	if m.Bytes() != before {
		t.Error("zero() gave a number and the run counted bytes for it")
	}
}

// neverStruct chưa qua value.Struct: bảng của nó đọc bằng reflect, không gọi được chữ nhận lượt chạy, và nói thẳng.
type neverStruct struct{}

func (*neverStruct) One(_ *value.Execution, a value.Value) value.Value { return a }

func TestRunTakingWordsNeedStruct(t *testing.T) {
	word, found := value.WordsOf(&neverStruct{}).Word("one")
	if !found {
		t.Fatal("one is no word")
	}
	got := word(&neverStruct{}, &newRun(1<<30).Execution, []value.Value{value.Number(7)})
	if want := "neverStruct.one takes the run: wrap neverStruct with value.Struct"; !got.IsInvalid() || got.Error().Error() != want {
		t.Errorf("one(7) read by reflect: %v %v", got.Number(), got.Error())
	}
}

func (*shapes) List(_ *value.Execution, arguments ...value.Value) value.Value {
	return value.Array(arguments...)
}

// Mọi hình của một chữ nhận lượt chạy, và mọi chữ của một loại (thuần hay nhận lượt chạy), được cửa đếm byte của kết quả
// mới; kết quả là một đối số thì không đếm lần nữa.
func TestEveryWordCountsWhatItMakes(t *testing.T) {
	library := value.Struct(&shapes{})
	words := value.WordsOfValue(library)
	one := value.Number(1)
	for _, name := range []string{"one", "two", "three", "four", "list"} {
		run := &newRun(1 << 30).Execution
		word, _ := words.Word(name)
		if word(library.Struct(), run, []value.Value{one}); run.Bytes() == 0 {
			t.Errorf("%s made an array and the run counted nothing", name)
		}
	}
	list, text := value.Array(one, one, one), value.String("a long enough text")
	identity := goFunction(func(a ...value.Value) value.Value { return a[0] })
	for _, c := range []struct {
		name  string
		this  value.Value
		with  []value.Value
		makes bool
	}{
		{"slice", list, nil, true}, {"toReversed", list, nil, true}, {"map", list, []value.Value{identity}, true},
		{"toUpperCase", text, nil, true}, {"repeat", text, []value.Value{value.Number(2)}, true},
		{"reverse", list, nil, false}, {"at", list, []value.Value{one}, false}, {"trim", text, nil, false},
	} {
		run := &newRun(1 << 30).Execution
		if got := callOn(run, c.this, c.name, c.with...); got.IsInvalid() || (run.Bytes() > 0) != c.makes {
			t.Errorf("%s: %d bytes counted, want some %v (%v)", c.name, run.Bytes(), c.makes, got.Error())
		}
	}
}
