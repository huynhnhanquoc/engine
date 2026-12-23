package value_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// numbersOf là mảng các số n (mảng của test).
func numbersOf(n ...float64) value.Value {
	items := make([]value.Value, len(n))
	for i, x := range n {
		items[i] = value.Number(x)
	}
	return value.ArrayOf(items)
}

// numbersIn là các số của mảng v, NaN cho phần tử không phải số.
func numbersIn(v value.Value) []float64 {
	out := []float64{}
	for _, item := range v.ReadItems() {
		if item.IsNumber() {
			out = append(out, item.Number())
		} else {
			out = append(out, math.NaN())
		}
	}
	return out
}

// Chữ thuần của mảng: đối số đổi như JavaScript, kết quả như JavaScript, không gọi chương trình.
func TestArrayWords(t *testing.T) {
	n := value.Number
	same := func(name string, got value.Value, want ...float64) {
		t.Helper()
		if !got.IsArray() || !slices.Equal(numbersIn(got), want) {
			t.Errorf("%s = %v (array %v), want %v", name, numbersIn(got), got.IsArray(), want)
		}
	}
	number := func(name string, got value.Value, want float64) {
		t.Helper()
		if !got.IsNumber() || got.Number() != want {
			t.Errorf("%s = %v %q, want %v", name, got.Number(), got.Message(), want)
		}
	}
	a := numbersOf(10, 20, 30)
	number("at(-1)", call(a, "at", n(-1)), 30)
	number("at(1.9)", call(a, "at", n(1.9)), 20)
	number("at()", call(a, "at"), 10)
	if got := call(a, "at", n(-4)); !got.IsUndefined() {
		t.Errorf("at(-4) = %v, want undefined", got.Describe())
	}
	if got := call(a, "at", n(3)); !got.IsUndefined() {
		t.Errorf("at(3) = %v, want undefined", got.Describe())
	}

	nan := numbersOf(1, math.NaN(), 0)
	if got := call(nan, "includes", n(math.NaN())); !got.Truthy() {
		t.Error("includes(NaN) is false, want true (SameValueZero)")
	}
	number("indexOf(NaN)", call(nan, "indexOf", n(math.NaN())), -1)
	number("indexOf(-0)", call(nan, "indexOf", n(math.Copysign(0, -1))), 2)
	number("indexOf(x, -2)", call(numbersOf(5, 1, 5, 1), "indexOf", n(5), n(-2)), 2)
	number("indexOf(x, -99)", call(numbersOf(5, 1), "indexOf", n(5), n(-99)), 0)
	number("indexOf(x, Infinity)", call(numbersOf(5, 1), "indexOf", n(5), n(math.Inf(1))), -1)
	if got := call(numbersOf(5, 1), "includes", n(5), n(math.Inf(1))); got.Truthy() {
		t.Error("includes(x, Infinity) is true, want false")
	}
	if got := call(numbersOf(5, 1), "includes", n(5), n(1)); got.Truthy() {
		t.Error("includes(5, 1) is true, want false: the search starts at 1")
	}
	number("lastIndexOf(5)", call(numbersOf(5, 1, 5, 1), "lastIndexOf", n(5)), 2)
	number("lastIndexOf(5, 1)", call(numbersOf(5, 1, 5, 1), "lastIndexOf", n(5), n(1)), 0)
	number("lastIndexOf(5, undefined)", call(numbersOf(1, 5), "lastIndexOf", n(5), value.Undefined()), -1) // from present: 0
	number("lastIndexOf(5, -3)", call(numbersOf(5, 1, 5), "lastIndexOf", n(5), n(-3)), 0)
	number("lastIndexOf(5, -4)", call(numbersOf(5, 1, 5), "lastIndexOf", n(5), n(-4)), -1)

	same("slice(1, -1)", call(numbersOf(1, 2, 3, 4), "slice", n(1), n(-1)), 2, 3)
	same("slice(-2)", call(numbersOf(1, 2, 3, 4), "slice", n(-2)), 3, 4)
	same("slice(3, 1)", call(numbersOf(1, 2, 3, 4), "slice", n(3), n(1)))
	same("with(-1, 9)", call(numbersOf(1, 2, 3), "with", n(-1), n(9)), 1, 2, 9)
	if got := call(numbersOf(1, 2), "with", n(2), n(9)); got.Code() != value.RangeCode || got.Message() != "invalid index: 2" {
		t.Errorf("with(2) = %q %q, want RangeError invalid index: 2", got.Code(), got.Message())
	}
	original := numbersOf(1, 2, 3)
	same("toReversed", call(original, "toReversed"), 3, 2, 1)
	same("toSpliced(1, 1, 7, 8)", call(original, "toSpliced", n(1), n(1), n(7), n(8)), 1, 7, 8, 3)
	same("toSpliced(1)", call(original, "toSpliced", n(1)), 1)
	same("the array after toReversed and toSpliced", original, 1, 2, 3)

	b := numbersOf(1, 2, 3, 4, 5)
	same("splice(1, 2, 9)", call(b, "splice", n(1), n(2), n(9)), 2, 3)
	same("after splice(1, 2, 9)", b, 1, 9, 4, 5)
	same("splice()", call(b, "splice"))
	same("splice(-1)", call(b, "splice", n(-1)), 5)
	same("after splice(-1)", b, 1, 9, 4)

	same("fill(0, 1)", call(numbersOf(1, 2, 3), "fill", n(0), n(1)), 1, 0, 0)
	same("fill(0, -2, -1)", call(numbersOf(1, 2, 3), "fill", n(0), n(-2), n(-1)), 1, 0, 3)
	same("copyWithin(1, 0)", call(numbersOf(1, 2, 3, 4), "copyWithin", n(1), n(0)), 1, 1, 2, 3)
	same("copyWithin(0, 2)", call(numbersOf(1, 2, 3, 4), "copyWithin", n(0), n(2)), 3, 4, 3, 4)
	same("reverse", call(numbersOf(1, 2, 3), "reverse"), 3, 2, 1)

	c := numbersOf(1, 2, 3)
	number("pop", call(c, "pop"), 3)
	number("shift", call(c, "shift"), 1)
	number("unshift(7, 8)", call(c, "unshift", n(7), n(8)), 3)
	number("push(9)", call(c, "push", n(9)), 4)
	same("after pop, shift, unshift, push", c, 7, 8, 2, 9)
	if got := call(value.Array(), "pop"); !got.IsUndefined() {
		t.Errorf("[].pop() = %v, want undefined", got.Describe())
	}
	if got := call(value.Array(), "shift"); !got.IsUndefined() {
		t.Errorf("[].shift() = %v, want undefined", got.Describe())
	}
}

// Đối số là object hay mảng thì chữ của mảng không gọi valueOf: TypeError có tên chữ của JavaScript. Giá trị cần tìm
// thì không đổi gì: một object tìm theo chính nó.
func TestArrayWordsDoNotConvertObjects(t *testing.T) {
	object := value.Object()
	a := numbersOf(1, 2, 3)
	for name, got := range map[string]value.Value{
		"at":         call(a, "at", object),
		"slice":      call(a, "slice", object),
		"with":       call(a, "with", object, value.Number(1)),
		"fill":       call(numbersOf(1), "fill", value.Number(0), object),
		"copyWithin": call(numbersOf(1), "copyWithin", object),
		"indexOf":    call(a, "indexOf", value.Number(1), object),
		"toSpliced":  call(a, "toSpliced", value.Number(0), object),
	} {
		if got.Code() != value.TypeCode || !strings.HasPrefix(got.Message(), name+": the argument is object, not a number") {
			t.Errorf("%s(object) = %q %q, want its TypeError", name, got.Code(), got.Message())
		}
	}
	found := value.Array(value.Number(1), object)
	if got := call(found, "indexOf", object); !got.IsNumber() || got.Number() != 1 {
		t.Errorf("indexOf(the object itself) = %v, want 1", got.Describe())
	}
	if got := call(found, "includes", value.Object()); got.Truthy() {
		t.Error("includes(another object) is true, want false")
	}
}

// Mảng còn lỗ, mảng đã đóng băng như JavaScript.
func TestArrayWordsHolesAndFrozen(t *testing.T) {
	holes := value.Array(value.Undefined(), value.Undefined()).WithHoles()
	for name, got := range map[string]value.Value{"indexOf": call(holes, "indexOf", value.Undefined()), "lastIndexOf": call(holes, "lastIndexOf", value.Undefined())} {
		if got.Code() != value.TypeCode || !strings.HasPrefix(got.Message(), "a."+name+"(…): the array Array(n) made still has holes") {
			t.Errorf("%s on holes = %q %q, want the holes TypeError", name, got.Code(), got.Message())
		}
	}
	if got := call(holes, "includes", value.Undefined()); !got.Truthy() {
		t.Error("includes(undefined) on holes is false, want true: includes reads a hole as undefined")
	}
	if !call(holes, "slice", value.Number(1)).HasHoles() {
		t.Error("slice of an array with holes lost the mark")
	}
	if call(holes, "toSpliced", value.Number(0), value.Number(0)).HasHoles() {
		t.Error("toSpliced kept the holes mark, want a whole new array")
	}
	partly := value.Array(value.Undefined(), value.Undefined()).WithHoles()
	if call(partly, "fill", value.Number(0), value.Number(1)); !partly.HasHoles() {
		t.Error("fill of part of the array took the holes mark away")
	}
	if call(holes, "fill", value.Number(0)); holes.HasHoles() {
		t.Error("fill of the whole array kept the holes mark")
	}

	frozen := numbersOf(1, 2).Freeze()
	for name, got := range map[string]value.Value{
		"pop": call(frozen, "pop"), "shift": call(frozen, "shift"), "unshift": call(frozen, "unshift"),
		"push": call(frozen, "push"), "splice": call(frozen, "splice"),
		"fill": call(frozen, "fill", value.Number(0)), "reverse": call(frozen, "reverse"), "copyWithin": call(frozen, "copyWithin", value.Number(0), value.Number(1)),
	} {
		if got.Code() != value.TypeCode {
			t.Errorf("%s on a frozen array = %q %q, want a TypeError", name, got.Code(), got.Message())
		}
	}
	if got := call(numbersOf(1).Freeze(), "reverse"); got.IsInvalid() {
		t.Errorf("reverse of one frozen item = %q, want the array back (nothing to write)", got.Message())
	}
	if got := call(frozen, "fill", value.Number(0), value.Number(2)); got.IsInvalid() {
		t.Errorf("fill of nothing on a frozen array = %q, want the array back", got.Message())
	}
}

// slice, toReversed, toSpliced, with trả mảng mới: ghi vào nó không ghi vào mảng gốc.
func TestArrayWordsMakeNewArrays(t *testing.T) {
	n := value.Number
	for name, arguments := range map[string][]value.Value{"slice": nil, "toReversed": nil, "toSpliced": nil, "with": {n(1), n(2)}} {
		a := numbersOf(1, 2, 3)
		call(a, name, arguments...).SetIndex(1, n(9))
		if got := numbersIn(a); !slices.Equal(got, []float64{1, 2, 3}) {
			t.Errorf("writing to a.%s(…) changed a: %v", name, got)
		}
	}
}

// reduce bỏ qua những chỗ mảng không còn, khi hàm gọi lại làm nó ngắn đi.
func TestReduceSkipsWhatIsGone(t *testing.T) {
	for _, name := range []string{"reduce", "reduceRight"} {
		a := numbersOf(1, 2, 3, 4)
		calls := 0
		f := goFunction(func(arguments ...value.Value) value.Value {
			calls++
			a.Splice(0, 3)
			return value.Number(arguments[0].Number() + arguments[1].Number())
		})
		got := callOn(&newRun(1<<30).Execution, a, name, f, value.Number(0))
		want, times := 1.0, 1 // chỗ 0 rồi các chỗ 1, 2, 3 đã mất
		if name == "reduceRight" {
			want, times = 8, 2 // chỗ 3 là 4, rồi chỗ 0 là 4 (phần tử cuối dời lên)
		}
		if got.Number() != want || calls != times {
			t.Errorf("%s = %v after %d calls, want %v after %d", name, got.Number(), calls, want, times)
		}
	}
}
