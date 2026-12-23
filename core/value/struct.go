package value

import (
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// Word là một phương thức JS của struct engine. run là lượt chạy đang gọi nó.
type Word func(receiver any, run Run, arguments []Value) Value

// Run là lượt chạy đang gọi một chữ: để chữ gọi lại hàm của chương trình (valueOf riêng của một object, hàm gọi lại).
// Một chữ cần nó khai tham số đầu là Run: func(*T, Run, Value) Value, func(*T, Run, ...Value) Value.
type Run interface {
	Call(function Value, arguments ...Value) Value
}

// Key là một thuộc tính chỉ đọc (getter không tham số) của struct engine.
type Key func(receiver any) Value

// Words giữ bảng phương thức (words) và thuộc tính (keys) của một loại struct *T, dựng một lần duy nhất.
type Words struct {
	index uint64
	name  string
	words map[string]Word
	keys  map[string]Key
	// lengths là f.length của mỗi chữ: số tham số Value nó khai, không kể máy và phần ...Value (JSON.stringify là 3).
	lengths map[string]int
	names   string
	// call là lời gọi chính struct (Number(x)): phương thức Call nhận máy, như một chữ; nil khi struct không gọi được.
	// Không phải một chữ (Number.call là phương thức của mọi hàm, không phải Number(x)).
	call       Word
	callLength int
}

func (w *Words) Name() string                  { return w.name }
func (w *Words) Key(name string) (Key, bool)   { k, ok := w.keys[name]; return k, ok }
func (w *Words) Word(name string) (Word, bool) { fn, ok := w.words[name]; return fn, ok }
func (w *Words) Names() string                 { return w.names }

// Length là f.length của chữ name: số tham số Value nó khai, không kể máy và phần ...Value; 0 khi không có chữ ấy.
func (w *Words) Length(name string) int { return w.lengths[name] }

// Call là lời gọi chính struct (phương thức Call của một struct có Library) và f.length của nó; nil khi struct không gọi
// được.
func (w *Words) Call() (Word, int) { return w.call, w.callLength }

var (
	wordTables      sync.Map // *T → bảng của Struct[T] (gọi thẳng), có chỉ số
	reflectedTables sync.Map // *T → bảng của WordsOf cho struct chưa qua Struct[T] (reflect), không chỉ số
	tables          atomic.Pointer[[]*Words]
	tablesMutex     sync.Mutex
)

func register(words *Words) *Words {
	tablesMutex.Lock()
	defer tablesMutex.Unlock()
	var list []*Words
	if current := tables.Load(); current != nil {
		list = slices.Clone(*current)
	}
	list = append(list, words)
	words.index = uint64(len(list))
	tables.Store(&list)
	return words
}

// WordsOf trả bảng chữ của con trỏ struct receiver.
func WordsOf(receiver any) *Words {
	pointer := reflect.TypeOf(receiver)
	if words, found := wordTables.Load(pointer); found {
		return words.(*Words)
	}
	if words, found := reflectedTables.Load(pointer); found {
		return words.(*Words)
	}
	words, _ := reflectedTables.LoadOrStore(pointer, buildWords(pointer, nil, nil))
	return words.(*Words)
}

// WordsOfValue trả bảng chữ O(1) theo chỉ số đã gắn trong Value.
func WordsOfValue(v Value) *Words {
	if v.kind == _structure_ && v.number != 0 {
		if list := tables.Load(); list != nil && v.number <= uint64(len(*list)) {
			return (*list)[v.number-1]
		}
	}
	return WordsOf(v.data)
}

// wordsFor dựng bảng của *T một lần. Nền tảng là ba dạng, gọi thẳng (ép method.Func về đúng kiểu hàm, không reflect
// lúc chạy): chữ func(*T, Value) Value và func(*T, ...Value) Value, khoá func(*T) Value. Chữ tự kiểm đối số của nó.
// Dạng khác (nhận string, int…, trả *T, error) CHUYỂN TIẾP qua reflect (reflected): cùng kết quả, chậm hơn khoảng 85
// lần (đo 11/12/2026: 600 ns và 3–4 lần cấp phát một chữ); gỡ đường ấy khi các module đã viết lại theo ba dạng.
func wordsFor[T any]() *Words { return wordsWith[T](nil) }

// Metered là một lượt chạy có đồng hồ byte, thứ một thư viện nằm trên (StructFor): gọi lại hàm của chương trình (Run)
// và đếm byte lượt chạy làm ra (Made). *runtime.Machine là nó. Không gọi là Machine: chữ ấy để cho nút của cây
// (application.work là gốc, mỗi tenant, mỗi app con là một nút cha cấp xuống), không phải cho một lượt chạy (17/12/2026).
type Metered interface {
	Run
	Made(bytes uint64) Value
}

// StructFor là Struct cho một struct có chữ nhận máy M ở tham số đầu (17/12/2026: thư viện nằm trên máy, như
// Starlark). value không biết kiểu của máy (runtime import value, không ngược lại), nên máy nói nó qua M:
// runtime.Struct(&Math{}) là StructFor[*runtime.Machine]. Máy đưa chính nó (một Run) vào chữ; lớp bọc ép Run về M, một
// phép so kiểu.
//
// Chữ khai đúng các đối số của nó như hàm JavaScript khai (17/12/2026): sau máy là từ 0 tới 4 tham số Value, hay một
// ...Value cho hàm nhận bao nhiêu cũng được (Math.max, console.log). Đối số thiếu là undefined, thừa thì bỏ, như
// JavaScript; f.length là số tham số Value khai (Words.Length):
//
//	func (*Math) Random(m *runtime.Machine) value.Value                                   // Math.random()
//	func (*Math) Abs(m *runtime.Machine, x value.Value) value.Value                       // Math.abs(x)
//	func (*Math) Pow(m *runtime.Machine, x, y value.Value) value.Value                    // Math.pow(x, y)
//	func (*JSON) Stringify(m *runtime.Machine, item, replacer, space value.Value) value.Value
//	func (*Math) Max(m *runtime.Machine, arguments ...value.Value) value.Value
//
// Một chữ thư viện luôn chạy trên một máy: gọi nó không có máy (Run nil, hay không phải M) là lỗi nói rõ, nên chữ không
// bao giờ phải hỏi máy có không.
//
// Lớp bọc làm cho mọi chữ việc hàm có sẵn (runtime.Native) vẫn làm, để thư viện không phải nhớ: kết quả được đếm trên
// máy như nó tự giữ (Shallow), trừ khi nó là một đối số hay một khúc của chúng (Math.max(a) trả số: không đếm gì;
// JSON.stringify trả một chuỗi mới: đếm nó). Đối số lỗi không cần kiểm ở đây: runtime.Invoke trả nó trước khi tới
// chữ, và trong VM một giá trị lỗi dừng chương trình ở lệnh làm ra nó, không thành đối số.
func StructFor[M Metered, T any](p *T) Value {
	wordsWith[T](func(method reflect.Method) Word {
		name := lowerName(method.Name)
		switch fn := method.Func.Interface().(type) {
		case func(*T, M) Value:
			return func(receiver any, run Run, arguments []Value) Value {
				m, ok := run.(M)
				if !ok {
					return noRun(name)
				}
				return Count(m, fn(receiver.(*T), m), arguments)
			}
		case func(*T, M, Value) Value:
			return func(receiver any, run Run, arguments []Value) Value {
				m, ok := run.(M)
				if !ok {
					return noRun(name)
				}
				return Count(m, fn(receiver.(*T), m, at(arguments, 0)), arguments)
			}
		case func(*T, M, Value, Value) Value:
			return func(receiver any, run Run, arguments []Value) Value {
				m, ok := run.(M)
				if !ok {
					return noRun(name)
				}
				return Count(m, fn(receiver.(*T), m, at(arguments, 0), at(arguments, 1)), arguments)
			}
		case func(*T, M, Value, Value, Value) Value:
			return func(receiver any, run Run, arguments []Value) Value {
				m, ok := run.(M)
				if !ok {
					return noRun(name)
				}
				return Count(m, fn(receiver.(*T), m, at(arguments, 0), at(arguments, 1), at(arguments, 2)), arguments)
			}
		case func(*T, M, Value, Value, Value, Value) Value:
			return func(receiver any, run Run, arguments []Value) Value {
				m, ok := run.(M)
				if !ok {
					return noRun(name)
				}
				return Count(m, fn(receiver.(*T), m, at(arguments, 0), at(arguments, 1), at(arguments, 2), at(arguments, 3)), arguments)
			}
		case func(*T, M, ...Value) Value:
			return func(receiver any, run Run, arguments []Value) Value {
				m, ok := run.(M)
				if !ok {
					return noRun(name)
				}
				return Count(m, fn(receiver.(*T), m, arguments...), arguments)
			}
		}
		return nil
	})
	return Struct(p)
}

// maxArguments là số tham số Value cố định nhiều nhất một chữ nhận máy khai: hàm của JavaScript khai tới 4
// (setHours(h, m, s, ms), Reflect.set); hàm nhiều hơn (Date.UTC, 7) khai ...Value.
const maxArguments = 4

// at là đối số thứ i, undefined khi không có: chữ khai đối số không đòi đủ, như hàm JavaScript.
func at(arguments []Value, i int) Value {
	if i < len(arguments) {
		return arguments[i]
	}
	return Value{}
}

// noRun là lỗi của một chữ thư viện gọi không có máy (Go gọi thẳng với Run nil).
func noRun(word string) Value {
	return Invalid("%s cannot run here: a library word runs inside the run that calls it, and none was given", word)
}

// Count đếm result trên máy m như nó tự giữ, trừ khi nó là lỗi, không giữ gì, hay là một đối số hay một khúc của chúng:
// việc lớp bọc của StructFor và cửa của chữ thuần (core/runtime) làm cho mỗi chữ, và cửa Go của một thư viện
// (global.Stringify) gọi thẳng. Kết quả, hay lỗi MEMORY_LIMIT của máy. Một nguyên thuỷ 64-bit (số, boolean, thời
// điểm, null, undefined) và một lỗi không giữ byte nào: so kind ở đây, gọn để inline, rồi mới đếm (counting).
func Count[M Metered](m M, result Value, arguments []Value) Value {
	if result.kind <= _datetime_ || result.kind == _invalid_ {
		return result
	}
	return counting(m, result, arguments)
}

// counting là phần đếm của Count, cho result giữ byte.
func counting[M Metered](m M, result Value, arguments []Value) Value {
	size := result.Shallow()
	if size == 0 {
		return result
	}
	for _, a := range arguments {
		if result.sharesWith(a) {
			return result
		}
	}
	if failure := m.Made(size); failure.kind == _invalid_ {
		return failure
	}
	return result
}

// wordsWith là wordsFor với thêm các dạng gọi thẳng extra biết (nil: chỉ dạng của value).
func wordsWith[T any](extra func(method reflect.Method) Word) *Words {
	pointer := reflect.TypeFor[*T]()
	if words, found := wordTables.Load(pointer); found {
		return words.(*Words)
	}
	word := func(method reflect.Method) Word {
		if extra != nil {
			if w := extra(method); w != nil {
				return w
			}
		}
		switch fn := method.Func.Interface().(type) {
		case func(*T, ...Value) Value:
			return func(receiver any, _ Run, arguments []Value) Value { return fn(receiver.(*T), arguments...) }
		case func(*T, Value) Value:
			return func(receiver any, _ Run, arguments []Value) Value { return fn(receiver.(*T), at(arguments, 0)) }
		case func(*T, Run, ...Value) Value:
			return func(receiver any, run Run, arguments []Value) Value { return fn(receiver.(*T), run, arguments...) }
		case func(*T, Run, Value) Value:
			return func(receiver any, run Run, arguments []Value) Value { return fn(receiver.(*T), run, at(arguments, 0)) }
		}
		return nil
	}
	key := func(method reflect.Method) Key {
		if fn, ok := method.Func.Interface().(func(*T) Value); ok {
			return func(receiver any) Value { return fn(receiver.(*T)) }
		}
		return nil
	}
	words, _ := wordTables.LoadOrStore(pointer, register(buildWords(pointer, word, key)))
	return words.(*Words)
}

// --- Đối số của đường reflect (chuyển tiếp) ---

func arityError(structName, wordName string, want, got int) Value {
	switch want {
	case 0:
		return TypeError("%s.%s() takes no argument, got %d", structName, wordName, got)
	case 1:
		return TypeError("%s.%s takes 1 argument, got %d", structName, wordName, got)
	default:
		return TypeError("%s.%s takes %d arguments, got %d", structName, wordName, want, got)
	}
}

// --- Dựng bảng và đường reflect ---

// buildWords đọc các phương thức của pointer thành chữ (words) và khoá (keys). direct và directKey (nil được) cho cách
// gọi thẳng; dạng chúng không biết đi qua reflect.
func buildWords(pointer reflect.Type, direct func(reflect.Method) Word, directKey func(reflect.Method) Key) *Words {
	structName := pointer.String()
	if pointer.Kind() == reflect.Pointer {
		structName = pointer.Elem().Name()
	}
	structName = lowerName(structName)
	if pointer.Implements(libraryType) { // Math: tên toàn cục của nó, không theo luật tên
		structName = reflect.Zero(pointer).Interface().(Library).Library()
	}
	sealed := pointer.Implements(sealedStructType)

	words, keys, lengths := map[string]Word{}, map[string]Key{}, map[string]int{}
	var names []string
	var call Word
	callLength := 0
	for i := range pointer.NumMethod() {
		method := pointer.Method(i)
		name := lowerName(method.Name)
		switch {
		// Number(x): gọi chính struct, chỉ khi struct là một tên toàn cục (Library); không thì Call là chữ call như mọi chữ
		// (f.call(this, …) của FunctionPrototype, 18/12/2026)
		case method.Name == "Call" && pointer.Implements(libraryType) && takesMetered(method.Type) && isWord(method.Type):
			if direct != nil {
				call = direct(method)
			}
			if call == nil {
				call = needsMachine(structName, "call")
			}
			callLength = wordLength(method.Type)
			continue
		case isProtocolMethod(method):
			continue
		case isKey(method.Type):
			var key Key
			if directKey != nil {
				key = directKey(method)
			}
			if key == nil {
				key = reflectedKey(method)
			}
			keys[name] = key
		case isWord(method.Type):
			var word Word
			if direct != nil {
				word = direct(method)
			}
			switch {
			case word != nil:
			case takesMetered(method.Type):
				word = needsMachine(structName, name)
			default:
				word = reflected(structName, name, method)
			}
			if sealed {
				inner := word
				word = func(receiver any, run Run, arguments []Value) Value {
					if receiver.(sealedStruct).Shared() {
						return TypeError("%s is read only now: it was handed to its parent, or its file finished loading; write it before", structName)
					}
					return inner(receiver, run, arguments)
				}
			}
			words[name] = word
			lengths[name] = wordLength(method.Type)
		default:
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return &Words{name: structName, words: words, keys: keys, lengths: lengths, names: strings.Join(names, ", "),
		call: call, callLength: callLength}
}

var (
	valueType        = reflect.TypeFor[Value]()
	errorType        = reflect.TypeFor[error]()
	listType         = reflect.TypeFor[[]Value]()
	stringType       = reflect.TypeFor[string]()
	boolType         = reflect.TypeFor[bool]()
	intType          = reflect.TypeFor[int]()
	int64Type        = reflect.TypeFor[int64]()
	float64Type      = reflect.TypeFor[float64]()
	bytesType        = reflect.TypeFor[[]byte]()
	timeType         = reflect.TypeFor[time.Time]()
	sealedStructType = reflect.TypeFor[sealedStruct]()
	runType          = reflect.TypeFor[Run]()
	libraryType      = reflect.TypeFor[Library]()
)

// Library là một thư viện của JavaScript viết thành struct (Math, console): Library() là tên toàn cục của nó, tên bảng
// chữ và lời báo dùng ("Math has no word"), và là dấu thư viện không phải dữ liệu (JSON.stringify(Math) là lỗi). Gọi
// được trên con trỏ nil.
type Library interface {
	Library() string
}

// Functions là chỗ một thư viện giữ hàm của các chữ đã đọc ra không gọi (const max = Math.max), để Math.max ===
// Math.max như JavaScript. Thư viện nhúng nó (type Math struct{ value.Functions }): hàm nằm trong chính thư viện, nên
// đi theo nó và mất theo nó, như console của một nút bị gỡ (17/12/2026; trước đó một bảng chung của cả tiến trình giữ
// hàm của mọi thư viện mãi). Struct không nhúng nó dựng hàm mới mỗi lần đọc. Không chép một thư viện sau khi dùng nó.
type Functions struct {
	functions sync.Map // tên chữ → Value (hàm)
}

func (f *Functions) held() *Functions { return f }

// functionHolder là struct nhúng Functions: phương thức chữ thường, nên không phải một chữ của nó.
type functionHolder interface{ held() *Functions }

// HeldFunction là hàm của chữ name trên receiver: hàm receiver đã giữ, hay make() rồi giữ nếu receiver nhúng
// Functions; không nhúng thì make() mỗi lần.
func HeldFunction(receiver any, name string, make func() Value) Value {
	holder, ok := receiver.(functionHolder)
	if !ok {
		return make()
	}
	functions := &holder.held().functions
	if fn, found := functions.Load(name); found {
		return fn.(Value)
	}
	fn, _ := functions.LoadOrStore(name, make())
	return fn.(Value)
}

// sealedStruct là struct của một bản thiết kế (application, website, router…), RULES.md luật 4: nó tự giữ dấu shared
// (bật khi cha nhận nó, hay khi FreezeShared đi qua nó ở cuối lượt nạp) và nói ra bằng Shared(); từ đó bảng chữ từ chối
// mọi chữ của nó, ở đây, một chỗ. Handle hành động (database, context, request) không có Shared(): chữ của chúng chạy
// lúc phục vụ.
type sealedStruct interface {
	Shared() bool
}

func isProtocolMethod(m reflect.Method) bool {
	t := m.Type
	switch m.Name {
	case "Key":
		return t.NumIn() == 2 && t.In(1) == stringType && t.NumOut() == 1 && t.Out(0) == valueType
	case "Share":
		return t.NumIn() == 1 && t.NumOut() == 1 && t.Out(0) == listType
	case "Library": // tên của một thư viện JavaScript (Library), không phải khoá x.library
		return t.NumIn() == 1 && t.NumOut() == 1 && t.Out(0) == stringType
	case "Shared": // dấu của sealedStruct, không phải khoá x.shared của .work
		return t.NumIn() == 1 && t.NumOut() == 1 && t.Out(0) == boolType
	case "String":
		return t.NumIn() == 1 && t.NumOut() == 1 && t.Out(0) == stringType
	}
	return false
}

func isScalarType(t reflect.Type) bool {
	switch t {
	case valueType, stringType, boolType, intType, int64Type, float64Type, bytesType, timeType:
		return true
	}
	return false
}

func isStructPtr(t reflect.Type) bool {
	if t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct {
		return false
	}
	pkg := t.Elem().PkgPath()
	return strings.HasPrefix(pkg, "github.com/huynhnhanquoc/engine") || strings.HasSuffix(pkg, "_test")
}

// isWord là một phương thức thành chữ: trả Value hay một struct (kèm error được), hay chỉ error; nhận kiểu vô hướng
// hay struct. Không tham số thì phải trả chính nó hay kèm error: getter là khoá (isKey).
func isWord(t reflect.Type) bool {
	result := func(r reflect.Type) bool { return r == valueType || isStructPtr(r) }
	switch {
	case t.NumOut() == 1 && (result(t.Out(0)) || t.Out(0) == errorType):
	case t.NumOut() == 2 && result(t.Out(0)) && t.Out(1) == errorType:
	default:
		return false
	}
	if t.NumIn() == 1 {
		return t.NumOut() == 2 || t.Out(0) == t.In(0)
	}
	if t.In(1) == runType { // chữ nhận Run: (*T, Run, Value) Value, (*T, Run, ...Value) Value
		return t.NumIn() == 3 && t.NumOut() == 1 && t.Out(0) == valueType && (t.In(2) == valueType || t.IsVariadic() && t.In(2) == listType)
	}
	if takesMetered(t) { // chữ nhận máy (StructFor): 0 tới maxArguments tham số Value, hay một ...Value
		if t.NumOut() != 1 || t.Out(0) != valueType {
			return false
		}
		if t.IsVariadic() {
			return t.NumIn() == 3 && t.In(2) == listType
		}
		if t.NumIn() > 2+maxArguments {
			return false
		}
		for i := 2; i < t.NumIn(); i++ {
			if t.In(i) != valueType {
				return false
			}
		}
		return true
	}
	for i := 1; i < t.NumIn(); i++ {
		param := t.In(i)
		if i == t.NumIn()-1 && t.IsVariadic() {
			param = param.Elem()
		}
		if !isScalarType(param) && !isStructPtr(param) {
			return false
		}
	}
	return true
}

// takesMetered là t (một phương thức, In(0) là receiver) nhận một máy ở tham số đầu: một con trỏ là Run (StructFor).
func takesMetered(t reflect.Type) bool {
	return t.NumIn() >= 2 && t.In(1).Kind() == reflect.Pointer && t.In(1).Implements(runType)
}

// wordLength là f.length của một chữ: số tham số của nó, không kể receiver, Run hay máy, và phần ...Value.
func wordLength(t reflect.Type) int {
	n := t.NumIn() - 1
	if n > 0 && (t.In(1) == runType || takesMetered(t)) {
		n--
	}
	if t.IsVariadic() {
		n--
	}
	return n
}

func isKey(t reflect.Type) bool {
	return t.NumIn() == 1 && t.NumOut() == 1 && (isScalarType(t.Out(0)) || isStructPtr(t.Out(0))) && t.Out(0) != t.In(0)
}

func reflectedKey(method reflect.Method) Key {
	outType := method.Type.Out(0)
	return func(receiver any) Value {
		out := method.Func.Call([]reflect.Value{reflect.ValueOf(receiver)})[0]
		return packReflectValue(outType, out)
	}
}

// needsMachine là chữ nhận máy (StructFor) trong một bảng không phải StructFor dựng: bảng của một loại dựng một lần, và
// loại ấy lần đầu được gói bằng Struct, hay đọc qua WordsOf. Đường reflect sẽ coi máy là một đối số của chương trình
// ("takes 2 arguments, got 1"): lời báo nói thẳng chỗ sai thay vào đó.
func needsMachine(structName, wordName string) Word {
	return func(any, Run, []Value) Value {
		return Invalid("%s.%s takes the machine: wrap %s with runtime.Struct (value.StructFor) the first time, not value.Struct", structName, wordName, structName)
	}
}

// reflected là chữ gọi qua reflect. Chữ chỉ nhận Value (và chữ có tham số) không đòi đủ đối số, như hàm JavaScript:
// thiếu là undefined; chữ có tham số kiểu Go, hay không có tham số nào, đòi đúng số.
func reflected(structName, wordName string, method reflect.Method) Word {
	t := method.Type
	parameters := t.NumIn() - 1
	variadic := t.IsVariadic()
	fixed := parameters
	if variadic {
		fixed--
	}
	loose := parameters > 0
	for i := 1; i < t.NumIn(); i++ {
		p := t.In(i)
		if i == t.NumIn()-1 && variadic {
			p = p.Elem()
		}
		if p != valueType {
			loose = false
			break
		}
	}
	return func(receiver any, _ Run, arguments []Value) Value {
		if !loose && ((!variadic && len(arguments) != fixed) || (variadic && len(arguments) < fixed)) {
			return arityError(structName, wordName, fixed, len(arguments))
		}
		in := make([]reflect.Value, 0, 1+parameters+len(arguments))
		in = append(in, reflect.ValueOf(receiver))
		for i := range fixed {
			var arg Value
			if i < len(arguments) {
				arg = arguments[i]
			}
			converted, fail := unpackReflectArg(structName, wordName, t.In(1+i), arg)
			if fail.IsInvalid() {
				return fail
			}
			in = append(in, converted)
		}
		if variadic {
			elemType := t.In(t.NumIn() - 1).Elem()
			for i := fixed; i < len(arguments); i++ {
				converted, fail := unpackReflectArg(structName, wordName, elemType, arguments[i])
				if fail.IsInvalid() {
					return fail
				}
				in = append(in, converted)
			}
		}
		outs := method.Func.Call(in)
		if last := outs[len(outs)-1]; t.Out(t.NumOut()-1) == errorType && !last.IsNil() {
			return Error(last.Interface().(error))
		}
		if t.Out(0) == errorType {
			return wrapDynamicStruct(receiver)
		}
		return packReflectValue(t.Out(0), outs[0])
	}
}

// reflectedArgument là x đã đọc (readString, readInt… của helper.go, luật của Scan) gói cho reflect (19/12/2026: đường
// reflect từng có bản chép riêng của luật ấy).
func reflectedArgument[T any](x T, err error) (reflect.Value, error) {
	if err != nil {
		return reflect.Value{}, err
	}
	return reflect.ValueOf(x), nil
}

func unpackReflectArg(structName, wordName string, target reflect.Type, v Value) (reflect.Value, Value) {
	if target == valueType {
		return reflect.ValueOf(v), Value{}
	}
	if isStructPtr(target) {
		if v.kind == _structure_ && reflect.TypeOf(v.data) == target {
			return reflect.ValueOf(v.data), Value{}
		}
		got := v.Typeof()
		if v.kind == _structure_ && v.data != nil {
			got = lowerName(reflect.TypeOf(v.data).Elem().Name())
		}
		return reflect.Value{}, TypeError("%s.%s takes %s, got %s", structName, wordName, lowerName(target.Elem().Name()), got)
	}
	switch target {
	case stringType, intType, int64Type, boolType, float64Type, bytesType, timeType:
		var into reflect.Value
		var err error
		switch target {
		case stringType:
			into, err = reflectedArgument(readString(v))
		case intType:
			into, err = reflectedArgument(readInt(v))
		case int64Type:
			into, err = reflectedArgument(readInt64(v))
		case boolType:
			into, err = reflectedArgument(readBool(v))
		case float64Type:
			into, err = reflectedArgument(readFloat(v))
		case bytesType:
			into, err = reflectedArgument(readBytes(v))
		default:
			into, err = reflectedArgument(readTime(v))
		}
		if err == nil {
			return into, Value{}
		}
		text := err.Error()
		if !strings.HasPrefix(text, "takes ") {
			text = ": " + text
		} else {
			text = " " + text
		}
		if wrappedCode(err) == RangeCode {
			return reflect.Value{}, RangeError("%s.%s%s", structName, wordName, text)
		}
		return reflect.Value{}, TypeError("%s.%s%s", structName, wordName, text)
	}
	return reflect.Value{}, TypeError("%s.%s cannot convert %s", structName, wordName, v.Typeof())
}

func packReflectValue(outType reflect.Type, out reflect.Value) Value {
	switch outType {
	case valueType:
		return out.Interface().(Value)
	case stringType:
		return String(out.String())
	case boolType:
		return Boolean(out.Bool())
	case intType, int64Type:
		return Number(float64(out.Int()))
	case float64Type:
		return Number(out.Float())
	case bytesType:
		return Bytes(out.Bytes())
	case timeType:
		return Time(out.Interface().(time.Time))
	}
	if out.Kind() == reflect.Pointer {
		if out.IsNil() {
			return Null()
		}
		return wrapDynamicStruct(out.Interface())
	}
	return Undefined()
}

func wrapDynamicStruct(ptr any) Value {
	if words, found := wordTables.Load(reflect.TypeOf(ptr)); found {
		return Value{kind: _structure_, number: words.(*Words).index, data: ptr}
	}
	return Value{kind: _structure_, data: ptr}
}

// wordsOf dựng bảng chữ của một loại từ kiểu Go của nó (text, number, datetime, *list): mỗi phương thức viết hoa là một chữ, tên theo
// lowerName, pure là chữ thuần, run là chữ nhận lượt chạy; hình khác là lỗi viết engine, panic lúc khởi động. open mở
// Value thành T, và máy chỉ gọi khi this đúng loại ấy, nên chữ không hỏi lại. reflect chỉ dùng lúc dựng: mỗi chữ gọi
// thẳng.
func wordsOf[T any](open func(Value) T) (pure map[string]func(Value, ...Value) Value, run map[string]func(Value, *Execution, ...Value) Value) {
	pure, run = map[string]func(Value, ...Value) Value{}, map[string]func(Value, *Execution, ...Value) Value{}
	kind := reflect.TypeFor[T]()
	for i := range kind.NumMethod() {
		method := kind.Method(i)
		name := lowerName(method.Name)
		switch word := method.Func.Interface().(type) {
		case func(T, ...Value) Value:
			pure[name] = func(this Value, arguments ...Value) Value { return word(open(this), arguments...) }
		case func(T, *Execution, ...Value) Value:
			run[name] = func(this Value, e *Execution, arguments ...Value) Value { return word(open(this), e, arguments...) }
		default:
			panic("value: " + kind.String() + "." + method.Name + " is not a word: write its name in lower case")
		}
	}
	return pure, run
}

// lowerName là tên JavaScript của một tên Go (luật tên, 13/12/2026): tên có chữ thường thì hạ chữ đầu (RunAt → runAt,
// Json → json), tên viết hoa hết thì giữ nguyên (PI, UTC, MAX_SIZE). Vì vậy một chữ viết tắt viết như một từ ở Go:
// Json, Html, Url, Id; viết JSON thì tên JavaScript của nó là JSON.
func lowerName(s string) string {
	if s == "NaN" || strings.ToUpper(s) == s { // NaN: ngoại lệ của luật tên (Number.NaN)
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}
