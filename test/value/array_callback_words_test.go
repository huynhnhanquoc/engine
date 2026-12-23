package value_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// goRun là một lượt chạy viết bằng Go: value.Execution với một Caller gọi func Go cất trong value.Function. Nó đếm số
// lời gọi lại, để test thấy chữ gọi lại của mảng chạy được không cần máy ảo.
type goRun struct {
	value.Execution
	calls int
}

func newRun(memory uint64) *goRun {
	r := &goRun{}
	r.Start(r, 1<<40, memory)
	return r
}

func (r *goRun) CallStacked(count int) value.Value {
	r.calls++
	n := len(r.Stack)
	f := r.Stack[n-count-1].Function().(func(...value.Value) value.Value)
	result := f(r.Stack[n-count : n : n]...)
	r.Stack = r.Stack[:n-count-1]
	return result
}

func goFunction(f func(...value.Value) value.Value) value.Value { return value.Function(f) }

// shown là v viết ngắn cho test: mảng [a,b], số, boolean, undefined.
func shown(v value.Value) string {
	switch {
	case v.IsArray():
		parts := make([]string, v.Len())
		for i := range parts {
			parts[i] = shown(v.Index(i))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case v.IsNumber():
		return v.NumberText()
	case v.IsBoolean():
		if v.Boolean() {
			return "true"
		}
		return "false"
	case v.IsUndefined():
		return "undefined"
	}
	return v.Describe()
}

func TestArrayCallbackWords(t *testing.T) {
	double := goFunction(func(a ...value.Value) value.Value { return value.Number(a[0].Number() * 2) })
	odd := goFunction(func(a ...value.Value) value.Value { return value.Boolean(int(a[0].Number())%2 == 1) })
	big := goFunction(func(a ...value.Value) value.Value { return value.Boolean(a[0].Number() > 2) })
	sum := goFunction(func(a ...value.Value) value.Value { return value.Number(a[0].Number() + a[1].Number()) })
	pair := goFunction(func(a ...value.Value) value.Value { return value.Array(a[0], a[1]) })
	index := goFunction(func(a ...value.Value) value.Value { return a[1] })
	list := numbersOf(1, 2, 3, 4)
	for _, c := range []struct {
		name string
		got  func(run *value.Execution) value.Value
		want string
	}{
		{"map", func(r *value.Execution) value.Value { return callOn(r, list, "map", double) }, "[2,4,6,8]"},
		{"filter", func(r *value.Execution) value.Value { return callOn(r, list, "filter", odd) }, "[1,3]"},
		{"every", func(r *value.Execution) value.Value { return callOn(r, list, "every", big) }, "false"},
		{"some", func(r *value.Execution) value.Value { return callOn(r, list, "some", big) }, "true"},
		{"find", func(r *value.Execution) value.Value { return callOn(r, list, "find", big) }, "3"},
		{"findIndex", func(r *value.Execution) value.Value { return callOn(r, list, "findIndex", big) }, "2"},
		{"findLast", func(r *value.Execution) value.Value { return callOn(r, list, "findLast", odd) }, "3"},
		{"findLastIndex", func(r *value.Execution) value.Value { return callOn(r, list, "findLastIndex", odd) }, "2"},
		{"findIndex none", func(r *value.Execution) value.Value {
			return callOn(r, list, "findIndex", goFunction(func(...value.Value) value.Value { return value.Boolean(false) }))
		}, "-1"},
		{"reduce", func(r *value.Execution) value.Value { return callOn(r, list, "reduce", sum) }, "10"},
		{"reduce initial", func(r *value.Execution) value.Value { return callOn(r, list, "reduce", sum, value.Number(5)) }, "15"},
		{"reduceRight", func(r *value.Execution) value.Value { return callOn(r, numbersOf(1, 2), "reduceRight", pair) }, "[2,1]"},
		{"flatMap", func(r *value.Execution) value.Value { return callOn(r, numbersOf(1, 2), "flatMap", pair) }, "[1,0,2,1]"},
		{"forEach", func(r *value.Execution) value.Value { return callOn(r, list, "forEach", index) }, "undefined"},
	} {
		run := newRun(1 << 30)
		got := c.got(&run.Execution)
		if got.IsInvalid() {
			t.Errorf("%s: %v", c.name, got.Error())
			continue
		}
		if text := shown(got); text != c.want {
			t.Errorf("%s = %s, want %s", c.name, shown(got), c.want)
		}
		if len(run.Stack) != 0 {
			t.Errorf("%s: %d values left on the stack", c.name, len(run.Stack))
		}
	}
}

func TestArrayCallbackWordsStopAndHold(t *testing.T) {
	list := numbersOf(1, 2, 3, 4)
	run := newRun(1 << 30)
	callOn(&run.Execution, list, "some", goFunction(func(a ...value.Value) value.Value { return value.Boolean(a[0].Number() == 2) }))
	if run.calls != 2 {
		t.Errorf("some called back %d times, want 2: it stops at the first true", run.calls)
	}
	// mỗi lời gọi lại làm một chuỗi 100 KB: map giữ chúng, nên trần 1 MB (giữ không quá nửa) phải thấy chúng khi f chạy
	for name, want := range map[string]bool{"map": true, "flatMap": true, "forEach": false} {
		run = newRun(1 << 20)
		big := goFunction(func(...value.Value) value.Value {
			text := value.String(strings.Repeat("y", 100_000))
			if failure := run.Made(100_000); failure.IsInvalid() {
				return failure
			}
			return text
		})
		got := callOn(&run.Execution, value.ArrayOf(make([]value.Value, 100)), name, big)
		if got.IsInvalid() != want || run.Bytes() > 1<<20 { // dưới trần: đã đếm lại
			t.Errorf("%s of 10 MB under 1 MB: refused %v with %d bytes counted, want refused %v", name, got.IsInvalid(), run.Bytes(), want)
		}
		if again := callOn(&run.Execution, numbersOf(1), "map", goFunction(func(a ...value.Value) value.Value { return a[0] })); again.IsInvalid() != want {
			t.Errorf("after %s: refused %v, want %v", name, again.IsInvalid(), want)
		}
	}
	failure := value.TypeError("boom")
	failing := goFunction(func(...value.Value) value.Value { return failure })
	for name, word := range value.ArrayRunWords {
		if name == "flat" || name == "concat" || name == "join" || name == "toString" {
			continue // không gọi lại hàm
		}
		run = newRun(1 << 30)
		if got := word(list, &run.Execution, failing); !got.IsInvalid() || run.calls != 1 {
			t.Errorf("%s after a failing callback = %v after %d calls, want the failure after 1", name, got, run.calls)
		}
	}
}

func TestArrayCallbackWordsRefuse(t *testing.T) {
	f := goFunction(func(a ...value.Value) value.Value { return a[0] })
	for _, c := range []struct {
		name string
		got  value.Value
		want string
	}{
		{"not a function on an empty array", callOn(&newRun(1<<30).Execution, value.Array(), "every", value.Number(1)), "number is not a function"},
		{"no callback", callOn(&newRun(1<<30).Execution, value.Array(), "forEach"), "undefined is not a function"},
		{"holes", callOn(&newRun(1<<30).Execution, value.Array(value.Undefined()).WithHoles(), "map", f), "a.map(…): the array Array(n) made still has holes"},
		{"holes are fine for find", callOn(&newRun(1<<30).Execution, value.Array(value.Undefined()).WithHoles(), "findIndex", goFunction(func(...value.Value) value.Value { return value.Boolean(true) })), ""},
		{"empty reduce", callOn(&newRun(1<<30).Execution, value.Array(), "reduce", f), "reduce of empty array with no initial value"},
	} {
		if c.want == "" {
			if c.got.IsInvalid() {
				t.Errorf("%s: %v", c.name, c.got.Error())
			}
			continue
		}
		if !c.got.IsInvalid() || !strings.Contains(c.got.Error().Error(), c.want) {
			t.Errorf("%s = %v, want an error with %q", c.name, c.got, c.want)
		}
	}
}

// sort, join, flat, concat của mảng.
func TestArrayRunWords(t *testing.T) {
	run := &newRun(1 << 30).Execution
	join := func(v value.Value) string {
		if v.IsInvalid() {
			return v.Error().Error()
		}
		if v = callOn(run, v, "join", value.String("|")); v.IsInvalid() {
			return v.Message()
		}
		return v.String()
	}
	descending := goFunction(func(a ...value.Value) value.Value { return value.Number(a[1].Number() - a[0].Number()) })
	list := numbersOf(10, 9, 1)
	nested := value.Array(value.Number(1), value.Array(value.Number(2), value.Array(value.Number(3))))
	for _, c := range []struct {
		name string
		got  string
		want string
	}{
		{"toSorted by text", join(callOn(run, list, "toSorted")), "1|10|9"},
		{"toSorted leaves the array", join(list), "10|9|1"},
		{"sort in place", join(callOn(run, list, "sort", descending)), "10|9|1"},
		{"sort writes the array", join(func() value.Value { a := numbersOf(1, 3, 2); callOn(run, a, "sort", descending); return a }()), "3|2|1"},
		{"undefined last", join(callOn(run, value.Array(value.Undefined(), value.Number(2), value.Number(1)), "sort")), "1|2|"},
		{"join null, undefined, nested", join(value.Array(value.Null(), value.Undefined(), nested)), "||1,2,3"},
		{"flat", join(callOn(run, nested, "flat")), "1|2|3"},
		{"concat", join(callOn(run, list, "concat", numbersOf(7, 8), value.Number(6))), "10|9|1|7|8|6"},
		{"toString", callOn(run, nested, "toString").String(), "1,2,3"},
	} {
		if !strings.Contains(c.got, c.want) || c.want != "" && len(c.want) < 12 && c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if n := callOn(run, nested, "flat").Len(); n != 3 {
		t.Errorf("flat() has %d items, want 3: 1, 2 and the inner array", n)
	}
}

// Một chuỗi dài đọc lại đúng chỗ vừa đọc thì không tốn gì: lượt chạy nhớ con trỏ của nó.
func TestTextReadsAreRemembered(t *testing.T) {
	long, run := value.String(strings.Repeat("a\U0001F600ệ", 500)+"end"), &newRun(1<<30).Execution
	first := callOn(run, long, "charAt", value.Number(1500))
	before := run.Energy()
	if again := callOn(run, long, "charAt", value.Number(1500)); !again.Identical(first) || first.String() != "a" || run.Energy() != before {
		t.Errorf("charAt(1500) = %q then %q, the second read costs %d", first.String(), again.String(), before-run.Energy())
	}
}

// Chữ dựng chuỗi hay gọi lại hàm: nó hỏi chỗ của lượt chạy trước khi dựng.
func TestTextRunWords(t *testing.T) {
	run := &newRun(1 << 20).Execution
	upper := goFunction(func(a ...value.Value) value.Value { return call(a[0], "toUpperCase") })
	comma, abc := value.String(","), value.String("abc")
	text := func(v value.Value) string {
		if v.IsInvalid() {
			return v.Message()
		}
		if v.IsArray() {
			return callOn(run, v, "join", value.String("|")).String()
		}
		return v.String()
	}
	for _, c := range []struct{ name, got, want string }{
		{"split", text(callOn(run, value.String("a,b,c"), "split", comma)), "a|b|c"},
		{"split limit", text(callOn(run, value.String("a,b,c"), "split", comma, value.Number(2))), "a|b"},
		{"replace", text(callOn(run, abc, "replace", value.String("b"), value.String("[$&]"))), "a[b]c"},
		{"replaceAll with a function", text(callOn(run, value.String("xax"), "replaceAll", value.String("x"), upper)), "XaX"},
		{"repeat", text(callOn(run, abc, "repeat", value.Number(2))), "abcabc"},
		{"padStart", text(callOn(run, abc, "padStart", value.Number(6), value.String("12"))), "121abc"},
		{"padEnd", text(callOn(run, abc, "padEnd", value.Number(5))), "abc  "},
		{"concat", text(callOn(run, abc, "concat", value.Number(1), value.Null())), "abc1null"},
		{"repeat past the ceiling", text(callOn(run, abc, "repeat", value.Number(1<<20))), "the run used all its memory (1mb)"},
	} {
		if !strings.HasPrefix(c.got, c.want) || len(c.want) < 10 && c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

// Giá của việc một chữ tự tính trên lượt chạy, và chỗ nó hỏi trước khi dựng.
func TestRunWordsChargeForTheirWork(t *testing.T) {
	short, long := value.String(strings.Repeat("a", 100)), value.String(strings.Repeat("ệ", 1000))
	for _, c := range []struct {
		name string
		word string
		this value.Value
		with []value.Value
		want int64
	}{
		{"split pays for each piece", "split", short, []value.Value{value.String("")}, 400},
		{"a long number argument is read", "at", short, []value.Value{value.String(strings.Repeat(" ", 1000) + "1")}, 500},
		{"substring pays for the way to its end", "substring", long, []value.Value{value.Number(1000), value.Number(0)}, 1500},
		{"slice pays for the way to its end", "slice", long, []value.Value{value.Number(0), value.Number(1000)}, 1500},
	} {
		run := &newRun(1 << 30).Execution
		before := run.Energy()
		if got := callOn(run, c.this, c.word, c.with...); got.IsInvalid() {
			t.Fatalf("%s: %v", c.name, got.Error())
		}
		if spent := before - run.Energy(); spent != c.want {
			t.Errorf("%s: spent %d, want %d", c.name, spent, c.want)
		}
	}
	run := &newRun(1 << 20).Execution
	list := value.ArrayOf(make([]value.Value, 50_000))
	if got := callOn(run, list, "concat"); got.Code() != value.MemoryCode {
		t.Errorf("a.concat() of 1.6 MB under 1 MB = %v, want MEMORY_LIMIT before it is made", got.Code())
	}
}
