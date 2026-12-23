package runtime

import "github.com/huynhnhanquoc/engine/core/value"

// Lời gọi this.name(…): lệnh INVOKE và Invoke của Go đi một đường (Machine.method), HasMethod hỏi đường ấy có tìm ra
// một hàm không.

// Invoke là this.name(arguments…) Go gọi trên máy run, như lệnh INVOKE (Machine.method). Một đối số là lỗi thì lỗi ấy
// là kết quả, như một lỗi đưa vào phép tính đi ra lại (trong VM, một giá trị lỗi dừng chương trình ở lệnh làm ra nó,
// không thành đối số). Go không có khúc ngăn xếp, nên dựng this cùng các đối số thành một mảng.
func Invoke(run *Machine, this value.Value, name string, arguments []value.Value) value.Value {
	if this.IsInvalid() {
		return this
	}
	for _, argument := range arguments {
		if argument.IsInvalid() {
			return argument
		}
	}
	n := Name{text: name}
	return run.method(&n, append([]value.Value{this}, arguments...))
}

// method là this.name(arguments…), một đường cho lệnh INVOKE và cho Invoke: chữ của một struct của engine; một tên toàn cục gọi được thì khoá của nó trước (Math.max(1, 2), Number.isInteger(5)); khoá riêng của
// một object khi nó là hàm; rồi chữ của loại this (Prototypes), rồi chữ mọi giá trị có (Object.prototype:
// hasOwnProperty, toString, valueOf). all là this rồi các đối số, liền nhau (lệnh INVOKE đưa khúc ngăn xếp của
// chúng, không cấp gì; chữ của một loại nhận this là đối số đầu); n là tên đã tra (Name, cuối file).
func (m *Machine) method(n *Name, all []value.Value) value.Value {
	this, arguments := all[0], all[1:]
	name := n.text
	if engineStruct(this) { // chữ của nó, hay một hàm là khoá của nó (Keyed)
		words := value.WordsOfValue(this)
		if word, found := words.Word(name); found {
			return word(this.Struct(), m, arguments)
		}
		if _, getter := words.Key(name); getter {
			return value.TypeError("%s.%s is a value, not a function: read it, %s.%s", words.Name(), name, words.Name(), name)
		}
		if keyed, ok := this.Struct().(Keyed); ok {
			item := keyed.Key(name)
			if item.IsInvalid() {
				return item
			}
			if item.IsFunction() {
				return m.call(item, arguments)
			}
			return value.TypeError("%s is a key of the %s, a value, not a function", name, words.Name())
		}
		return value.TypeError("%s has no word %q: %s", words.Name(), name, words.Names())
	}
	if this.IsNullish() {
		return value.TypeError("cannot read properties of %s (reading %q)", this.Describe(), name)
	}
	if library, ok := libraryOf(this); ok { // Number.isInteger(x)
		if r, handled := invokeLibrary(m, library, name, arguments); handled {
			return r
		}
	}
	if this.IsObject() {
		if own, found := this.Get(name); found {
			if !own.IsFunction() {
				return value.TypeError("%s is not a function, it is %s", name, own.Describe())
			}
			return m.call(own, arguments) // chương trình gọi, như một lệnh CALL: không tốn CallbackUnits
		}
	}
	if k := kindOf(this); k >= 0 {
		if word := n.word(m, k); word != nil { // chữ của struct: cửa StructFor đếm cái nó làm ra, chữ tự tính năng lượng
			prototype, _ := m.prototypes.of(k)
			return word(prototype.Struct(), m, all)
		}
	}
	if word := n.everyWord(m); word != nil {
		return word(m.prototypes.object().Struct(), m, all)
	}
	return value.TypeError("%s has no method %q", this.Describe(), name)
}

// HasMethod là this có phương thức name không, như Invoke tìm trên máy run: khoá riêng của object, chữ của loại,
// phương thức mọi giá trị có. Runtime đọc nó để biết `"a".at` là một hàm hay undefined.
func HasMethod(run *Machine, this value.Value, name string) bool {
	if this.IsNullish() || this.IsInvalid() {
		return false
	}
	if engineStruct(this) {
		_, found := value.WordsOfValue(this).Word(name)
		return found
	}
	if library, ok := libraryOf(this); ok {
		if has, function := libraryHas(library, name); has {
			return function
		}
	}
	if this.IsObject() {
		if own, found := this.Get(name); found {
			return own.IsFunction()
		}
	}
	if k := kindOf(this); k >= 0 && run.prototypes.word(k, name) != nil {
		return true
	}
	return run.prototypes.objectWord(name) != nil
}

// Tên phương thức tra sẵn (23/11/2026). Một lời gọi this.name(…) tra name trong chữ của loại this, rồi trong chữ mọi
// giá trị có: mỗi lần một phép băm chuỗi, khoảng 15% thời gian của một lời gọi rẻ ("ab".slice(1), a.push(x)). Tên của
// một lệnh INVOKE là hằng, nên Name tra nó một lần cho mọi loại; runtime giữ Name của mỗi lệnh INVOKE cạnh hàm đã biên
// dịch (compiler.Function.Resolved), mọi lượt chạy đọc chung.

// Name là một tên phương thức đã tra trên một Prototypes: chữ của nó ở mỗi loại (nil khi loại ấy không có) và ở
// Object.prototype (hasOwnProperty, toString, valueOf). Đúng khi máy gọi có cùng Prototypes ấy; máy khác thì tra ngay.
// Chỉ đọc sau khi dựng.
type Name struct {
	text       string
	prototypes *Prototypes
	words      [kindCount]value.Word
	every      value.Word
}

// Prototypes là các chữ của giá trị còn viết bằng struct ở core/global (18/12/2026): format của thời điểm, call và apply
// của hàm, và hasOwnProperty mọi giá trị có (Object), tìm sau chữ của loại; this là đối số đầu của chữ. vm đưa nó vào
// máy (Options.Prototypes), như Globals. Mọi chữ khác là của core/value và máy nào cũng có (22/12/2026).
type Prototypes struct {
	Time     value.Value
	Function value.Value
	Object   value.Value
}

// of là struct chữ của loại k, và có không.
func (p *Prototypes) of(k int) (value.Value, bool) {
	if p == nil {
		return value.Value{}, false
	}
	var v value.Value
	switch k {
	case kindTime:
		v = p.Time
	case kindFunction:
		v = p.Function
	}
	return v, v.IsStruct()
}

// word là chữ name của loại k ở p, nil khi không có: chữ thuần của value trước (textWords, arrayWords, timeWords; số
// chỉ có numberWords), rồi struct của loại.
func (p *Prototypes) word(k int, name string) value.Word {
	switch k {
	case kindString:
		return textWords[name]
	case kindNumber:
		return numberWords[name]
	case kindArray:
		return arrayWords[name]
	case kindTime:
		if word := timeWords[name]; word != nil {
			return word
		}
	}
	v, ok := p.of(k)
	if !ok {
		return nil
	}
	word, _ := value.WordsOfValue(v).Word(name)
	return word
}

// object là struct của Object.prototype, undefined khi máy không được đưa.
func (p *Prototypes) object() value.Value {
	if p == nil {
		return value.Value{}
	}
	return p.Object
}

// objectWord là chữ name của Object.prototype ở p, nil khi không có: chữ thuần của value trước (objectWords), rồi struct.
func (p *Prototypes) objectWord(name string) value.Word {
	if word := objectWords[name]; word != nil {
		return word
	}
	object := p.object()
	if !object.IsStruct() {
		return nil
	}
	word, _ := value.WordsOfValue(object).Word(name)
	return word
}

// Các loại có chữ riêng.
const (
	kindString = iota
	kindNumber
	kindBoolean
	kindArray
	kindTime
	kindBytes
	kindFunction
	kindCount
)

// kindOf là loại của this trong chữ của các loại, −1 khi nó không có chữ riêng (object, null…).
func kindOf(this value.Value) int {
	switch {
	case this.IsString():
		return kindString
	case this.IsNumber():
		return kindNumber
	case this.IsBoolean():
		return kindBoolean
	case this.IsArray():
		return kindArray
	case this.IsTime():
		return kindTime
	case this.IsBytes():
		return kindBytes
	case this.IsFunction():
		return kindFunction
	}
	return -1
}

// named tra name một lần trong chữ của mọi loại và của Object.prototype ở prototypes (nil được).
func named(name string, prototypes *Prototypes) *Name {
	n := &Name{text: name, prototypes: prototypes, every: prototypes.objectWord(name)}
	for k := range n.words {
		n.words[k] = prototypes.word(k, name)
	}
	return n
}

// word là chữ n của loại k trên máy m: cái đã tra khi m có cùng prototypes, không thì tra ngay; nil khi không có.
func (n *Name) word(m *Machine, k int) value.Word {
	if m.prototypes == n.prototypes {
		return n.words[k]
	}
	return m.prototypes.word(k, n.text)
}

// everyWord là chữ n của Object.prototype trên máy m, như word.
func (n *Name) everyWord(m *Machine) value.Word {
	if m.prototypes == n.prototypes {
		return n.every
	}
	return m.prototypes.objectWord(n.text)
}

// Tên toàn cục của JavaScript (Math, JSON, Object, Number, String, Array, Boolean, Date, parseInt, console…) không ở
// gói này: chúng là struct ở core/global, nút nào được cấp thì có (vm, compiler.Options.Globals; 17/12/2026). Gói này
// giữ ngôn ngữ: giá trị và chữ của chúng, các phép đổi, và Native, giá trị hàm của một hàm Go.

// Native là một hàm Go trong value.Function: một chữ của struct đọc ra không gọi (const f = Math.max), một tên toàn
// cục gọi được (Number, NewCallable), một phương thức đọc ra ("a".toUpperCase, Get), một hàm của module (NewNative).
// Nó không đọc this, và không đếm gì: hàm nó bọc tự đếm thứ nó làm ra (cửa StructFor, NewNative), một chỗ đếm cho
// mỗi đường (17/12/2026: Native từng đếm lần nữa, nên một chữ đọc ra rồi gọi bị đếm hai lần).
type Native struct {
	name   string // f.name của JavaScript: "abs"
	length int    // f.length: số đối số khai báo
	run    func(run *Machine, arguments []value.Value) value.Value
	// library là struct của một tên toàn cục gọi được (Number): khoá và chữ của nó là khoá tĩnh của hàm (NewCallable)
	library value.Value
}

// Name là f.name: "abs".
func (n *Native) Name() string { return n.name }

// Length là f.length: số đối số hàm khai báo.
func (n *Native) Length() int { return n.length }

// Call gọi n với các đối số. run để n gọi lại hàm của chương trình và đếm; một chữ thư viện cần run là một máy. Một
// đối số là lỗi thì lỗi ấy là kết quả, như Invoke.
func (n *Native) Call(run *Machine, arguments ...value.Value) value.Value {
	for _, argument := range arguments {
		if argument.IsInvalid() {
			return argument
		}
	}
	return n.run(run, arguments)
}

// NewNative là một hàm Go của một module trong value.Function (db.list của database). Hàm nó dựng đếm thứ run làm
// ra trên máy, như cửa StructFor đếm cho một chữ (value.Count: kết quả, trừ khi nó là một đối số hay một khúc của
// chúng), thêm phần đối số đầu lớn thêm.
func NewNative(name string, length int, run func(run *Machine, arguments []value.Value) value.Value) value.Value {
	return value.Function(&Native{name: name, length: length, run: func(m *Machine, arguments []value.Value) value.Value {
		if len(arguments) == 0 {
			return value.Count(m, run(m, arguments), arguments)
		}
		before := arguments[0].Count()
		result := run(m, arguments)
		if result.IsInvalid() {
			return result
		}
		if grown := grownBy(arguments[0], before); grown > 0 {
			if failure := m.Made(grown); failure.IsInvalid() {
				return failure
			}
		}
		return value.Count(m, result, arguments)
	}})
}

// Tên toàn cục gọi được (thử 17/12/2026): Number vừa là một hàm (Number(x), typeof "function", arr.map(Number)) vừa
// có chữ (Number.isInteger, Number.MAX_SAFE_INTEGER). Nó là một struct như Math (core/global), thêm phương thức Call
// là lời gọi chính nó; NewCallable gói struct ấy trong một hàm, khoá và chữ của struct là khoá tĩnh của hàm. Tên của
// mọi hàm (Number.call, Number.name) không phải của struct: đọc tiếp như một hàm.

// NewCallable là hàm của struct library có phương thức Call (value.Words.Call): gọi nó là gọi Call, đọc một tên là
// khoá hay chữ của struct. library không gọi được là lỗi.
func NewCallable(library value.Value) value.Value {
	words := value.WordsOfValue(library)
	call, length := words.Call()
	if call == nil {
		return value.Invalid("%s has no Call method: it cannot be called", words.Name())
	}
	receiver := library.Struct()
	return value.Function(&Native{name: words.Name(), length: length, library: library,
		run: func(run *Machine, arguments []value.Value) value.Value { return call(receiver, run, arguments) }})
}

// libraryOf là struct của một tên toàn cục gọi được (NewCallable), và v có phải là một tên như vậy.
func libraryOf(v value.Value) (value.Value, bool) {
	if !v.IsFunction() {
		return value.Value{}, false
	}
	if n, ok := v.Function().(*Native); ok && n.library.IsStruct() {
		return n.library, true
	}
	return value.Value{}, false
}

// libraryMember là khoá hay chữ name của library (Number.MAX_SAFE_INTEGER, Number.isInteger đọc ra không gọi); found
// false khi struct không có tên ấy.
func libraryMember(library value.Value, name string) (value.Value, bool) {
	words := value.WordsOfValue(library)
	if key, found := words.Key(name); found {
		return key(library.Struct()), true
	}
	if _, found := words.Word(name); found {
		return readWord(library, name), true
	}
	return value.Value{}, false
}

// invokeLibrary là library.name(arguments…) của một tên toàn cục gọi được: chữ của struct, hay một khoá là hàm
// (Number.parseInt là chính parseInt); handled false khi struct không có tên ấy (Number.call: phương thức của hàm).
func invokeLibrary(run *Machine, library value.Value, name string, arguments []value.Value) (value.Value, bool) {
	words := value.WordsOfValue(library)
	if word, found := words.Word(name); found {
		return word(library.Struct(), run, arguments), true
	}
	if key, found := words.Key(name); found {
		item := key(library.Struct())
		if !item.IsFunction() {
			return value.TypeError("%s.%s is not a function", words.Name(), name), true
		}
		return run.call(item, arguments), true
	}
	return value.Value{}, false
}

// libraryHas là library có khoá hay chữ name, và nó có phải một hàm.
func libraryHas(library value.Value, name string) (has, function bool) {
	words := value.WordsOfValue(library)
	if _, found := words.Word(name); found {
		return true, true
	}
	if key, found := words.Key(name); found {
		return true, key(library.Struct()).IsFunction()
	}
	return false, false
}

// Đọc một tên không cần máy: compiler đọc qua đây các tên một file import từ một thư viện viết bằng struct (lúc biên
// dịch, thành hằng; vm đưa Member cho compiler.Options), code Go đọc một khoá của dữ liệu (database đọc biến một điều
// kiện nói tới).

// Keyed là một struct của engine đọc được theo tên khoá động: env.PORT, context.tenant.
type Keyed interface {
	Key(name string) value.Value
}

// Member là object.name không cần máy: một khoá hay một chữ của một struct của engine, một khoá của dữ liệu (own);
// không có là undefined. Chữ của một loại ("a".toUpperCase) là của máy: đọc nó là Get.
func Member(object value.Value, name string) value.Value {
	if engineStruct(object) {
		return structMember(object, name)
	}
	if item, found := own(object, name); found {
		return item
	}
	return value.Undefined()
}

// engineStruct là v là một struct của engine: một thư viện (Math, website…) hay một bản thiết kế; một tên toàn cục gọi
// được (Number) là một hàm, không phải struct.
func engineStruct(v value.Value) bool {
	return v.IsStruct()
}

// structMember là object.name của một struct của engine: khoá của nó (getter hoặc Keyed), hay một chữ của nó.
func structMember(object value.Value, name string) value.Value {
	words := value.WordsOfValue(object)
	if key, found := words.Key(name); found {
		return key(object.Struct())
	}
	if keyed, ok := object.Struct().(Keyed); ok {
		if _, word := words.Word(name); !word {
			return keyed.Key(name)
		}
	}
	return readWord(object, name)
}

// readWord là this.name không gọi ngay: trả một hàm gọi phương thức name trên receiver.
func readWord(this value.Value, name string) value.Value {
	words := value.WordsOfValue(this)
	word, found := words.Word(name)
	if !found {
		return value.TypeError("%s has no word %q: %s", words.Name(), name, words.Names())
	}
	receiver := this.Struct()
	return value.HeldFunction(receiver, name, func() value.Value { // Math.max === Math.max: thư viện giữ hàm (value.Functions)
		return value.Function(&Native{name: name, length: words.Length(name), // chữ tự đếm (cửa StructFor)
			run: func(run *Machine, arguments []value.Value) value.Value { return word(receiver, run, arguments) }})
	})
}

// Struct là value.Struct cho một thư viện nằm trên máy (17/12/2026, như Starlark): các chữ của nó nhận thẳng máy rồi
// các đối số như hàm JavaScript khai, func(*T, *Machine, x, y Value) Value (0 tới 4 Value, hay ...Value; value.StructFor),
// và gọi m.Callback, m.Made, m.Room, m.Spend, m.Keep không qua gì. Chữ luôn có máy.
func Struct[T any](p *T) value.Value { return value.StructFor[*Machine](p) }

// Chữ thuần (20/12/2026, như engine1): chữ của một loại viết trên kiểu Go của nó trong core/value (value.TextWords, value.NumberWords,
// value.ArrayWords, value.TimeWords, value.ObjectWords), không nhận máy chạy. Cửa gọi tính cho nó: năng lượng theo
// bảng giá của loại (pricedDoors: mảng), hay theo chuỗi được đưa (doors: đọc chúng, từ SmallText); byte theo kết
// quả (value.Count) và phần this lớn thêm (push, unshift, splice sửa tại chỗ).

// textWords là value.TextWords bọc cửa, dựng một lần.
var textWords = runDoors(doors(value.TextWords, map[string]int{"lastIndexOf": 1, "toLowerCase": 2, "toUpperCase": 2}), value.TextRunWords)

// numberWords là value.NumberWords bọc cửa.
var numberWords = doors(value.NumberWords, nil)

// timeWords là value.TimeWords bọc cửa.
var timeWords = doors(value.TimeWords, nil)

// objectWords là value.ObjectWords bọc cửa: chữ mọi giá trị có.
var objectWords = doors(value.ObjectWords, nil)

// arrayWords là value.ArrayWords bọc cửa, giá theo arrayPrices, cùng value.ArrayRunWords bọc cửa của chữ gọi lại.
var arrayWords = runDoors(pricedDoors(value.ArrayWords, arrayPrices), value.ArrayRunWords)

// runDoors thêm vào out mỗi chữ gọi lại hàm, bọc cửa: máy đưa lượt chạy của nó (Execution) làm run; năng lượng là các lời gọi lại
// (Machine.Callback), byte theo kết quả (value.Count), như cửa của một chữ struct nhận máy.
func runDoors(out map[string]value.Word, words map[string]func(this value.Value, run *value.Execution, arguments ...value.Value) value.Value) map[string]value.Word {
	for name, word := range words {
		out[name] = func(_ any, run value.Run, all []value.Value) value.Value {
			m := run.(*Machine)
			return value.Count(m, word(all[0], &m.Execution, all[1:]...), all)
		}
	}
	return out
}

// doors bọc mỗi chữ thuần bằng cửa của máy chạy: năng lượng là đọc các chuỗi được đưa (handed). slow là số byte ASCII
// một đơn vị của chữ đi từng ký tự cả với ASCII (lastIndexOf 2,5 ns/B, toLowerCase 1,65 ns/B).
func doors(words map[string]func(this value.Value, arguments ...value.Value) value.Value, slow map[string]int) map[string]value.Word {
	out := make(map[string]value.Word, len(words))
	for name, word := range words {
		bytes := slow[name]
		out[name] = func(_ any, run value.Run, all []value.Value) value.Value {
			m := run.(*Machine)
			result := word(all[0], all[1:]...)
			if result.IsInvalid() {
				return result
			}
			if units := handed(all, bytes); units > 0 {
				if failure := m.Spend(units); failure.IsInvalid() {
					return failure
				}
			}
			return value.Count(m, result, all)
		}
	}
	return out
}

// pricedDoors bọc mỗi chữ thuần bằng cửa của máy chạy theo bảng giá prices: năng lượng là giá của tên ấy (không có
// tên là giá của lệnh); chữ measured thì cửa đọc số phần tử của this trước lời gọi, cho giá và để đếm phần this lớn
// thêm.
func pricedDoors(words map[string]func(this value.Value, arguments ...value.Value) value.Value, prices map[string]price) map[string]value.Word {
	out := make(map[string]value.Word, len(words))
	for name, word := range words {
		cost := prices[name]
		out[name] = func(_ any, run value.Run, all []value.Value) value.Value {
			m := run.(*Machine)
			this, before := all[0], 0
			if cost.measured {
				before = this.Count()
			}
			result := word(this, all[1:]...)
			if result.IsInvalid() {
				return result
			}
			if cost.units != nil {
				if units := cost.units(this, before, all[1:], result); units > 0 {
					if failure := m.Spend(units); failure.IsInvalid() {
						return failure
					}
				}
			}
			if cost.measured { // phần this lớn thêm: kết quả của push là một số
				if grown := grownBy(this, before); grown > 0 {
					if failure := m.Made(grown); failure.IsInvalid() {
						return failure
					}
				}
			}
			return value.Count(m, result, all)
		}
	}
	return out
}

// price là giá của một chữ ở cửa gọi.
type price struct {
	// units là năng lượng chữ đã làm, tính sau khi nó xong: this, số phần tử của this trước lời gọi (before, khi
	// measured), các đối số, kết quả; nil là giá của lệnh.
	units func(this value.Value, before int, arguments []value.Value, result value.Value) uint64
	// measured: cửa đọc số phần tử của this trước lời gọi, cho units và để đếm phần this lớn thêm (push, unshift,
	// splice). Chỉ chữ cần nó (lớn thêm, hay giá theo độ dài trước): đọc nó ở mọi lời gọi tốn 6–10% của một a.pop()
	// (đo 21/12/2026).
	measured bool
}

// arrayPrices là giá của chữ mảng (value.ArrayWords), theo số phần tử nó đi qua, cùng thang với bảng giá của
// memory.go. Chữ không có ở đây (at, pop) là giá của lệnh.
var arrayPrices = map[string]price{
	"includes":    {units: searched(false)},
	"indexOf":     {units: searched(false)},
	"lastIndexOf": {units: searched(true)},
	"slice":       {units: copied},
	"with":        {units: copied},
	"toSpliced":   {units: copied},
	"reverse":     {units: reversed},
	"toReversed":  {units: reversed},
	"fill":        {units: moved, measured: true},
	"copyWithin":  {units: moved, measured: true},
	"shift":       {units: moved, measured: true},
	"unshift":     {units: moved, measured: true},
	"splice":      {units: moved, measured: true},
	"push":        {measured: true},
}

const (
	// itemUnits là một phần tử so (indexOf, includes), dời hay ghi (fill, splice, shift): 1–4 ns; reverseItemUnits
	// một phần tử reverse đổi chỗ (12 ns).
	itemUnits        = 1
	reverseItemUnits = 4
)

// moved là giá của một chữ dời hay ghi các phần tử của this (fill, copyWithin, shift, unshift, splice): một itemUnits
// mỗi phần tử, trên độ dài lớn hơn của trước và sau.
func moved(this value.Value, before int, _ []value.Value, _ value.Value) uint64 {
	return uint64(max(before, this.Len())) * itemUnits
}

// copied là giá của một chữ chép sang mảng mới (slice, with, toSpliced): value.CopyItemUnits mỗi phần tử chép.
func copied(_ value.Value, _ int, _ []value.Value, result value.Value) uint64 {
	return uint64(result.Len()) * value.CopyItemUnits
}

// reversed là giá của reverse, toReversed: reverseItemUnits mỗi phần tử.
func reversed(this value.Value, _ int, _ []value.Value, _ value.Value) uint64 {
	return uint64(this.Len()) * reverseItemUnits
}

// searched là giá của includes, indexOf (last false) và lastIndexOf: một itemUnits mỗi phần tử đã so, tới chỗ tìm
// thấy; một chuỗi dài tìm thì mỗi phép so đọc nó.
func searched(last bool) func(value.Value, int, []value.Value, value.Value) uint64 {
	return func(this value.Value, _ int, arguments []value.Value, result value.Value) uint64 {
		n := uint64(this.Len())
		compared := n
		if at := result.Number(); result.IsNumber() && at >= 0 && at < float64(n) {
			if last {
				compared = n - uint64(at)
			} else {
				compared = uint64(at) + 1
			}
		}
		if len(arguments) > 0 && arguments[0].IsString() && len(arguments[0].String()) >= value.SmallText {
			compared += compared * uint64(len(arguments[0].String())) / value.EqualBytesPerUnit
		}
		return compared * itemUnits
	}
}

// handed là năng lượng đọc các chuỗi một chữ được đưa (this và đối số): dưới SmallText byte là giá của lệnh.
func handed(all []value.Value, slow int) uint64 {
	n := 0
	for _, v := range all {
		if v.IsString() {
			n += len(v.String())
		}
	}
	if n < value.SmallText {
		return 0
	}
	ascii := all[0].IsASCII()
	if slow > 0 && ascii {
		return uint64(n / slow)
	}
	return value.TextReading(n, ascii)
}
