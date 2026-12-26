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
			return word(this.Struct(), &m.Execution, arguments)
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
		if word := n.word(m, k); word != nil { // chữ của struct: cửa của nó đếm cái nó làm ra (value.Execution.Count)
			prototype, _ := m.prototypes.of(k)
			return word(prototype.Struct(), &m.Execution, all)
		}
	}
	if word := n.everyWord(m); word != nil {
		return word(m.prototypes.object().Struct(), &m.Execution, all)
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

// word là chữ name của loại k ở p, nil khi không có: chữ của core/value trước, rồi struct của loại.
func (p *Prototypes) word(k int, name string) value.Word {
	switch k {
	case kindString:
		return value.TextWords[name]
	case kindNumber:
		return value.NumberWords[name]
	case kindArray:
		return value.ArrayWords[name]
	case kindTime:
		if word := value.TimeWords[name]; word != nil {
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

// objectWord là chữ name của Object.prototype ở p, nil khi không có: chữ của core/value trước, rồi struct.
func (p *Prototypes) objectWord(name string) value.Word {
	if word := value.ObjectWords[name]; word != nil {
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

// readMethod là một phương thức của một loại đọc ra không gọi: const f = [].map. Nó chỉ là loại và tên, không giữ giá trị
// nó được đọc từ đó, như JavaScript: [1].map === [2].map (value.Identical so hai struct này bằng ==), và chạy trên giá
// trị nào là của lời gọi: a[k](…), f.call(a, …) (On). Gọi riêng, f(…) hay list.map(f), thì không có giá trị nào:
// TypeError. Chữ của một thư viện (Math.max) thì gắn với thư viện: readWord.
type readMethod struct {
	kind int // loại có chữ ấy, −1 là Object.prototype
	name string
}

// Name là f.name: "map".
func (f readMethod) Name() string { return f.name }

// Length là f.length như JavaScript khai: phần lớn là 1.
func (f readMethod) Length() int {
	if n, ok := methodLengths[f.name]; ok && !(f.kind == kindNumber && f.name == "toString") {
		return n
	}
	return 1
}

// methodLengths là f.length của những phương thức không phải 1.
var methodLengths = map[string]int{
	"flat": 0, "getTime": 0, "isWellFormed": 0, "pop": 0, "reverse": 0, "shift": 0, "toISOString": 0, "toLowerCase": 0,
	"toReversed": 0, "toString": 0, "toUpperCase": 0, "toWellFormed": 0, "trim": 0, "trimEnd": 0, "trimLeft": 0,
	"trimRight": 0, "trimStart": 0, "valueOf": 0,
	"apply": 2, "copyWithin": 2, "replace": 2, "replaceAll": 2, "slice": 2, "splice": 2, "split": 2, "substr": 2,
	"substring": 2, "toSpliced": 2, "with": 2,
}

// libraryLengths là f.length của những tên toàn cục khai ...Value ở Go mà JavaScript nói một số khác 0.
var libraryLengths = map[string]int{
	"Array": 1, "Array.from": 1, "Date": 7, "Date.UTC": 7, "Math.hypot": 2, "Math.max": 2, "Math.min": 2, "Number": 1, "Object.assign": 2,
	"String": 1, "String.fromCharCode": 1, "String.fromCodePoint": 1,
}

// owner là loại có chữ name mà v đọc: loại của v, hay −1 (Object.prototype) cho hasOwnProperty của mọi giá trị, cho
// valueOf của loại không có valueOf riêng, và cho mọi chữ của một object.
func owner(v value.Value, name string) int {
	k := kindOf(v)
	if name == "hasOwnProperty" || name == "valueOf" && (k == kindArray || k == kindFunction) {
		return -1
	}
	return k
}

// on là f chạy trên this (all[0]) với các đối số sau nó, không qua khoá riêng của this. this phải là giá trị mà đọc
// name ra chính f; chữ của mảng trên một chuỗi hay một object có length, JavaScript nhận, ở đây là lỗi.
func (m *Machine) on(f readMethod, all []value.Value) value.Value {
	this := all[0]
	if this.IsNullish() || owner(this, f.name) != f.kind {
		got := this.Describe()
		if !this.IsNullish() {
			got = kindNames[kindOf(this)+1]
		}
		return value.TypeError("this %s is a method of %s, and it was called on %s", f.name, kindNames[f.kind+1], got)
	}
	if word := m.prototypes.word(f.kind, f.name); word != nil {
		prototype, _ := m.prototypes.of(f.kind)
		return word(prototype.Struct(), &m.Execution, all)
	}
	if word := m.prototypes.objectWord(f.name); word != nil {
		return word(m.prototypes.object().Struct(), &m.Execution, all)
	}
	return value.TypeError("%s has no method %q", this.Describe(), f.name)
}

// kindNames là loại của một readMethod trong lời báo, theo kind+1.
var kindNames = [...]string{"an object", "a string", "a number", "a boolean", "an array", "a time", "bytes", "a function"}

// On là function để a[k](…), f.call(this, …), f.apply(this, …) gọi: một phương thức đọc ra thì gắn với this; hàm khác
// không đọc this, nên là chính nó.
func On(function, this value.Value) value.Value {
	f, ok := function.Function().(readMethod)
	if !ok {
		return function
	}
	return value.Function(&Native{name: f.name, run: func(run *Machine, arguments []value.Value) value.Value {
		return run.on(f, append([]value.Value{this}, arguments...))
	}})
}

// Tên toàn cục của JavaScript (Math, JSON, Object, Number, String, Array, Boolean, Date, parseInt, console…) không ở
// gói này: chúng là struct ở core/global, nút nào được cấp thì có (vm, compiler.Options.Globals; 17/12/2026). Gói này
// giữ ngôn ngữ: giá trị và chữ của chúng, các phép đổi, và Native, giá trị hàm của một hàm Go.

// Native là một hàm Go trong value.Function: một chữ của struct đọc ra không gọi (const f = Math.max), một tên toàn
// cục gọi được (Number, NewCallable), một phương thức đã gắn với this của nó (On), một hàm của module (NewNative).
// Nó không đọc this, và không đếm gì: hàm nó bọc tự đếm thứ nó làm ra (cửa của chữ, NewNative), một chỗ đếm cho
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
// ra trên máy, như cửa của một chữ (value.Execution.Count: kết quả, trừ khi nó là một đối số hay một khúc của
// chúng), thêm phần đối số đầu lớn thêm.
func NewNative(name string, length int, run func(run *Machine, arguments []value.Value) value.Value) value.Value {
	return value.Function(&Native{name: name, length: length, run: func(m *Machine, arguments []value.Value) value.Value {
		if len(arguments) == 0 {
			return m.Count(run(m, arguments), arguments)
		}
		before := arguments[0].Count()
		result := run(m, arguments)
		if result.IsInvalid() {
			return result
		}
		if failure := m.Grown(arguments[0], before); failure.IsInvalid() {
			return failure
		}
		return m.Count(result, arguments)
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
	if n, ok := libraryLengths[words.Name()]; ok {
		length = n
	}
	receiver := library.Struct()
	return value.Function(&Native{name: words.Name(), length: length, library: library,
		run: func(run *Machine, arguments []value.Value) value.Value {
			return call(receiver, &run.Execution, arguments)
		}})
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
		return word(library.Struct(), &run.Execution, arguments), true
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
		length, ok := libraryLengths[words.Name()+"."+name]
		if !ok {
			length = words.Length(name)
		}
		return value.Function(&Native{name: name, length: length, // chữ tự đếm
			run: func(run *Machine, arguments []value.Value) value.Value {
				return word(receiver, &run.Execution, arguments)
			}})
	})
}
