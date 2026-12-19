package value_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// WordsOf gọi trước Struct (26/11/2026): bảng nó dựng qua reflect cất riêng, nên Struct vẫn dựng bảng gọi thẳng hàm Go
// của loại ấy, và WordsOf từ đó trả bảng nhanh. Trước đó bảng chậm chiếm chỗ: mọi chữ của loại ấy gọi qua reflect mãi.

type askedFirst struct{}

func (*askedFirst) Twice(x value.Value) value.Value { return value.Number(2 * x.Number()) }

func TestWordsOfBeforeStructKeepsTheFastWords(t *testing.T) {
	receiver := &askedFirst{}
	if _, found := value.WordsOf(receiver).Word("twice"); !found { // trước khi loại này được gói lần nào
		t.Fatal("WordsOf does not see the word of a struct never wrapped")
	}
	value.Struct(receiver)
	word, found := value.WordsOf(receiver).Word("twice")
	if !found {
		t.Fatal("no word twice after Struct")
	}
	arguments := []value.Value{value.Number(21)}
	if got := word(receiver, nil, arguments).Number(); got != 42 {
		t.Fatalf("twice(21) is %v", got)
	}
	if allocations := testing.AllocsPerRun(100, func() { word(receiver, nil, arguments) }); allocations != 0 {
		t.Errorf("a word called after WordsOf then Struct allocates %v times: it goes through reflect", allocations)
	}
}

type chainable struct{ code int }

func (c *chainable) Status(v value.Value) error {
	if !v.IsNumber() {
		return value.Errorf(value.TypeCode, "expected number")
	}
	c.code = int(v.Number())
	return nil
}

type outerChain struct{ chainable }

func (o *outerChain) Code() value.Value { return value.Number(float64(o.code)) }

// Dạng (Value) error là chuyển tiếp (11/12/2026): đi qua reflect, có cấp phát; kết quả vẫn như trước.
func TestErrorWordReturnsThis(t *testing.T) {
	inner := &chainable{}
	innerVal := value.Struct(inner)
	innerWord, ok := value.WordsOfValue(innerVal).Word("status")
	if !ok {
		t.Fatal("missing error word status on chainable")
	}
	args := []value.Value{value.Number(201)}
	got := innerWord(inner, nil, args)
	if got.Struct() != any(inner) || inner.code != 201 {
		t.Fatalf("got %v (code=%d), want inner 201", got.Struct(), inner.code)
	}

	// Khi nhúng vào outerChain, cùng phương thức Status tự trả lại outerVal (không bị tụt về inner)!
	outer := &outerChain{}
	outerVal := value.Struct(outer)
	outerWord, ok := value.WordsOfValue(outerVal).Word("status")
	if !ok {
		t.Fatal("missing promoted error word status on outerChain")
	}
	gotOuter := outerWord(outer, nil, args)
	if gotOuter.Struct() != any(outer) || outer.code != 201 {
		t.Fatalf("promoted error word returned %T (code=%d), want *outerChain 201", gotOuter.Struct(), outer.code)
	}
	// Và chỉ số bảng WordsOfValue vẫn nguyên O(1) của outerChain!
	if key, ok := value.WordsOfValue(gotOuter).Key("code"); !ok || key(gotOuter.Struct()).Number() != 201 {
		t.Fatalf("returned Value lost outer Words index")
	}

	// Đường lỗi giữ nguyên mã lỗi TypeCode
	failed := outerWord(outer, nil, []value.Value{value.String("bad")})
	if !failed.IsInvalid() || failed.Code() != value.TypeCode {
		t.Fatalf("expected TypeCode failure, got %v (code=%q)", failed, failed.Code())
	}
}

// Một loại chưa từng được gói (như một struct tự trả lời khoá, mà Struct không dựng bảng cho): WordsOf dựng bảng của
// nó một lần rồi giữ, không dựng lại mỗi lời gọi.
type neverWrapped struct{}

func (*neverWrapped) Hello(x value.Value) value.Value { return x }

func TestWordsOfKeepsATableItBuilt(t *testing.T) {
	if value.WordsOf(&neverWrapped{}) != value.WordsOf(&neverWrapped{}) {
		t.Error("WordsOf builds the table of a struct never wrapped again on every call")
	}
}

type nativeReply struct {
	code int
	body string
	ok   bool
}

func (n *nativeReply) Status(code int) *nativeReply {
	n.code = code
	return n
}

func (n *nativeReply) Text(body string) *nativeReply {
	n.body = body
	n.ok = true
	return n
}

func (n *nativeReply) Code() int    { return n.code }
func (n *nativeReply) Body() string { return n.body }
func (n *nativeReply) Ok() bool     { return n.ok }

// Dạng kiểu Go tự nhiên (int, string trả *T; khoá int, string, bool) là chuyển tiếp (11/12/2026): đi qua reflect.
func TestNativeGoPointerMethods(t *testing.T) {
	r := &nativeReply{}
	wrapped := value.Struct(r)
	words := value.WordsOfValue(wrapped)

	statusWord, ok := words.Word("status")
	if !ok {
		t.Fatal("missing status word")
	}
	textWord, ok := words.Word("text")
	if !ok {
		t.Fatal("missing text word")
	}
	codeArgs := []value.Value{value.Number(201)}
	bodyArgs := []value.Value{value.String("created")}

	next := statusWord(r, nil, codeArgs)
	textWord(next.Struct(), nil, bodyArgs)
	if codeKey, _ := words.Key("code"); codeKey(r).Number() != 201 {
		t.Fatalf("expected code getter 201, got %v", codeKey(r))
	}
	if bodyKey, _ := words.Key("body"); bodyKey(r).String() != "created" {
		t.Fatalf("expected body getter 'created', got %q", bodyKey(r).String())
	}
	if okKey, _ := words.Key("ok"); !okKey(r).Boolean() {
		t.Fatalf("expected ok getter true")
	}

	// Sai kiểu đầu vào tự báo lỗi ngay tại cầu nối
	bad := statusWord(r, nil, []value.Value{value.String("abc")})
	if !bad.IsInvalid() || bad.Code() != value.TypeCode {
		t.Fatalf("expected TypeCode on bad int argument, got %v", bad)
	}
}

// Ba dạng nền của bảng chữ (11/12/2026): chữ func(*T, Value) Value và func(*T, ...Value) Value, khoá func(*T) Value,
// gọi thẳng hàm Go, không cấp phát.
type foundation struct{ n float64 }

func (f *foundation) Set(v value.Value) value.Value { f.n = v.Number(); return value.Struct(f) }
func (f *foundation) Add(v ...value.Value) value.Value {
	f.n += float64(len(v))
	return value.Struct(f)
}
func (f *foundation) Total() value.Value { return value.Number(f.n) }

func TestFoundationShapesZeroAllocs(t *testing.T) {
	f := &foundation{}
	words := value.WordsOfValue(value.Struct(f))
	set, _ := words.Word("set")
	add, _ := words.Word("add")
	total, _ := words.Key("total")
	one, two := []value.Value{value.Number(5)}, []value.Value{value.Number(1), value.Number(2)}
	if allocs := testing.AllocsPerRun(100, func() {
		set(f, nil, one)
		add(f, nil, two)
		total(f)
	}); allocs != 0 {
		t.Errorf("the three foundation shapes allocated %v times, want 0", allocs)
	}
	if got := total(f).Number(); got != 7 {
		t.Errorf("total = %v, want 7", got)
	}
	if set(f, nil, nil); f.n != 0 {
		t.Errorf("set() with no argument passes undefined, whose number is 0; got n = %v", f.n)
	}
}

// Đối số kiểu Go của một chữ đi qua đường reflect đổi bằng chính value.Scan (19/12/2026; trước đó đường reflect có bản
// chép riêng của luật ấy): lời báo nêu struct và chữ, sai loại và số lẻ là TYPE, ngoài khoảng là RANGE.
type typedWords struct{}

func (*typedWords) Count(n int) value.Value      { return value.Number(float64(n)) }
func (*typedWords) Name(text string) value.Value { return value.String(text) }
func (*typedWords) Large(n int64) value.Value    { return value.Number(float64(n)) }
func (*typedWords) Flag(on bool) value.Value     { return value.Boolean(on) }
func (*typedWords) Ratio(x float64) value.Value  { return value.Number(x) }

func TestTypedArgumentsGoThroughScan(t *testing.T) {
	receiver := &typedWords{}
	value.Struct(receiver)
	call := func(name string, argument value.Value) value.Value {
		word, found := value.WordsOf(receiver).Word(name)
		if !found {
			t.Fatalf("no word %s", name)
		}
		return word(receiver, nil, []value.Value{argument})
	}
	for _, c := range []struct {
		name     string
		argument value.Value
		code     string
		message  string
	}{
		{"count", value.String("3"), value.TypeCode, "typedWords.count takes an integer, got string"},
		{"count", value.Number(1.5), value.TypeCode, "typedWords.count: 1.5 is not an integer"},
		{"count", value.Number(3e9), value.RangeCode, "typedWords.count: 3000000000 is not an integer from -2147483648 to 2147483647"},
		{"large", value.Number(1 << 60), value.RangeCode, "typedWords.large: 1152921504606847000 is not an integer from -9007199254740991 to 9007199254740991"},
		{"name", value.Number(1), value.TypeCode, "typedWords.name takes a string, got number"},
		{"flag", value.Number(1), value.TypeCode, "typedWords.flag takes a boolean, got number"},
		{"ratio", value.String("x"), value.TypeCode, "typedWords.ratio takes a number, got string"},
	} {
		got := call(c.name, c.argument)
		if !got.IsInvalid() || got.Code() != c.code || got.Message() != c.message {
			t.Errorf("%s(%v): %s %q, want %s %q", c.name, c.argument, got.Code(), got.Message(), c.code, c.message)
		}
	}
	if got := call("count", value.Number(7)); got.Number() != 7 {
		t.Errorf("count(7) is %v", got)
	}
	if got := call("name", value.String("shop")); got.String() != "shop" {
		t.Errorf("name(\"shop\") is %v", got)
	}
	if got := call("ratio", value.Number(0.5)); got.Number() != 0.5 {
		t.Errorf("ratio(0.5) is %v", got)
	}
}
