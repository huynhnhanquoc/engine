// Package runtime chạy bytecode của core/compiler trên value.Value: một Machine là một lượt chạy (thân application.work
// lúc boot, sau này một request, một job), với năng lượng, trần byte (memory.go) và độ sâu gọi của riêng nó. Ở đây chỉ
// có luật của JavaScript mà máy cần: phép đổi (convert.go: ToString, ToNumber; đúng sai là value.Truthy), phép toán và ===
// (convert.go), đọc và ghi khoá (property.go), lời gọi this.name(…), hàm Go và chữ của struct engine (invoke.go), số
// thành chữ và chữ thành số (convert.go). Máy, closure và lỗi ở đây; trần byte và bảng giá năng lượng ở memory.go;
// vòng lệnh ở interpreter.go.
// Chữ của các loại ("a".slice(1), [1].map(f)) và các tên toàn cục (Math, JSON, Number…) là struct ở core/global, máy
// nhận qua Options.Prototypes; Native là giá trị hàm của một hàm Go. Mỗi luật theo JavaScript đúng từng chữ, đối chiếu
// với node (test/javascript). Lời báo lỗi tiếng Anh.
//
// Mọi phép nhận máy của lượt chạy (*Machine), không bao giờ nil (18/12/2026): Go gọi một phép thì gọi trên một máy
// (New, Take). Đọc dữ liệu không cần máy (lúc biên dịch, code Go đọc một giá trị) là Member.
package runtime

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/value"
)

// maxDepth là số khung gọi lồng nhau tối đa: quá thì RangeError, như JavaScript ("maximum call stack size exceeded").
const maxDepth = 1000

// Options là trần và nơi của một lượt chạy.
type Options struct {
	// Energy là số lệnh lượt chạy được chạy; hết là lỗi ENERGY_LIMIT ở lệnh ấy. 0 là defaultEnergy.
	Energy int64
	// Memory là trần byte của lượt chạy (memory.go): giữ quá nửa nó, hay làm ra một thứ không vừa nó, là lỗi
	// MEMORY_LIMIT ở lệnh ấy. 0 là defaultMemory.
	Memory int64
	// Location là múi giờ của nơi chạy: Date và t.format đọc nó. nil là múi của máy.
	Location *time.Location
	// Context là context của việc lượt chạy làm cho (request): một câu lệnh database chạy dưới nó, nên dừng khi request
	// dừng. nil là context.Background().
	Context context.Context
	// Loading là lượt chạy nạp một file (vm.Run): phần cấp cao nhất khai báo, không làm. Chữ hành động (một câu lệnh
	// database, gửi một job) đọc nó qua Loading và từ chối (RULES.md mục 2). Không đổi gì ở vòng lệnh.
	Loading bool
	// Prototypes là chữ của các loại giá trị ("a".slice(1)), mỗi loại một struct của core/global; vm đưa vào. nil là
	// các loại đã dời sang struct không có chữ nào.
	Prototypes *Prototypes
}

// defaultEnergy là năng lượng của một lượt chạy khi Options không nói: đủ cho mọi application.work thật, chặn một
// chương trình chạy mãi.
const defaultEnergy = 10_000_000

// Machine là một lượt chạy: ngăn xếp chung của mọi khung, năng lượng còn lại, độ sâu gọi, bộ đếm byte. Không dùng
// chung giữa hai goroutine.
type Machine struct {
	stack      []value.Value
	energy     int64
	watch      int64           // năng lượng mà tới đó máy xem context (look); 0 khi không có gì để xem
	done       <-chan struct{} // context.Done() của lượt chạy, lấy một lần; nil khi context không dừng được
	depth      int
	location   *time.Location
	context    context.Context
	loading    bool        // Options.Loading
	prototypes *Prototypes // Options.Prototypes

	memory  uint64      // trần byte
	made    uint64      // byte đã đếm: cái còn giữ ở lần đếm lại trước cộng cái làm ra từ đó
	counted uint64      // made ngay sau lần đếm lại trước: cái làm ra từ đó tốn năng lượng ở lần sau
	kept    []Kept      // cái code Go của engine đang giữ cho lượt chạy (Keep, LetGo)
	stopped value.Value // MEMORY_LIMIT, một khi đã có

	memos    [4]TextMemo // vài chuỗi dài lượt chạy vừa đọc (memo): độ dài, con trỏ; quên khi đếm lại byte
	nextMemo int         // chỗ thay tiếp theo, vòng quanh
}

// memo là TextMemo của s, cái đã nhớ hay một cái mới thay cái cũ nhất. s.length trong điều kiện
// của một vòng for gặp lại cùng chuỗi mỗi vòng: lần thứ hai là O(1).
func (m *Machine) memo(s string) *TextMemo {
	for i := range m.memos {
		if m.memos[i].of(s) {
			return &m.memos[i]
		}
	}
	slot := &m.memos[m.nextMemo]
	m.nextMemo = (m.nextMemo + 1) % len(m.memos)
	*slot = remember(s)
	return slot
}

// New là một lượt chạy mới với options.
func New(options Options) *Machine {
	m := &Machine{stack: make([]value.Value, 0, startStack)}
	m.start(options)
	return m
}

// startStack là chỗ đầu của ngăn xếp một máy mới; keptStack là ngăn xếp lớn nhất một máy trả về kho còn giữ: một
// lượt chạy đệ quy sâu không để lại cho kho một mảng lớn.
const (
	startStack = 256
	keptStack  = 4096
)

// machines là các máy đã xong lượt chạy (Release), chờ lượt sau (25/11/2026): ngăn xếp 8 KB của một máy là hơn
// nửa số byte engine làm ra cho một request qua chuỗi của host (15,9 KB, test/engine/cost_test.go), nên mỗi request cấp
// lại nó là việc chính của GC.
var machines sync.Pool

// Take là New, với một máy đã trả về kho khi có: cùng trần, cùng nơi, ngăn xếp rỗng, không gì của lượt chạy trước.
func Take(options Options) *Machine {
	m, _ := machines.Get().(*Machine)
	if m == nil {
		return New(options)
	}
	m.start(options)
	return m
}

// Release trả m về kho cho một lượt chạy sau (Take). Chỉ gọi khi lượt chạy đã xong hẳn và không ai còn giữ m: code Go
// của engine dùng Run trong lời gọi, không giữ nó, và không giữ một khúc ngăn xếp (đối số của một hàm có
// sẵn) sau lời gọi. Mọi ô của ngăn xếp được xoá: lượt chạy sau không thấy, và GC không giữ, giá trị nào của lượt này.
func (m *Machine) Release() {
	if cap(m.stack) > keptStack {
		return
	}
	stack := m.stack[:cap(m.stack)]
	clear(stack)
	kept := m.kept[:cap(m.kept)]
	clear(kept)
	*m = Machine{stack: stack[:0], kept: kept[:0]}
	machines.Put(m)
}

// start đặt trần và nơi của lượt chạy, mặc định khi options không nói.
func (m *Machine) start(options Options) {
	energy := options.Energy
	if energy <= 0 {
		energy = defaultEnergy
	}
	memory := options.Memory
	if memory <= 0 {
		memory = defaultMemory
	}
	m.energy, m.memory, m.location, m.context = energy, uint64(memory), options.Location, options.Context
	m.loading = options.Loading
	m.prototypes = options.Prototypes
	m.done, m.watch = nil, 0
	if options.Context != nil {
		if m.done = options.Context.Done(); m.done != nil {
			m.watch = energy // xem ngay ở lệnh đầu: context đã dừng trước khi chạy thì không lệnh nào chạy
		}
	}
}

// watchEvery là số lệnh giữa hai lần máy xem context của lượt chạy (03/12/2026): request bị huỷ, hết giờ hay engine
// tắt thì code .work dừng trong chừng ấy lệnh, không chạy tiếp tới khi hết năng lượng.
const watchEvery = 64

// look là lần xem context ở vòng lệnh (interpreter.go), khi năng lượng xuống tới watch: context đã dừng thì lượt chạy
// dừng như MEMORY_LIMIT (lỗi ghi lại, năng lượng về 0 để lệnh sau cũng dừng dù một hàm có sẵn đã nuốt lỗi); chưa thì
// hẹn lần xem sau watchEvery lệnh nữa. Không context nào dừng được thì watch là 0: vòng lệnh chỉ dừng ở hết năng lượng,
// như trước, và không lệnh nào tốn thêm gì.
func (m *Machine) look() {
	select {
	case <-m.done:
		m.stopped = value.Fail(value.CancelledCode, "the run was cancelled: %w", context.Cause(m.context))
		m.energy = 0
	default:
		m.watch = max(m.energy-watchEvery, 0) // không dưới 0: hết năng lượng vẫn dừng ở đúng lệnh ấy
	}
}

// Energy là năng lượng còn lại.
func (m *Machine) Energy() int64 { return m.energy }

// Spend trừ units năng lượng cho việc code Go của engine làm cho lượt chạy (bảng giá ở memory.go).
// Hết thì ENERGY_LIMIT ngay, không đợi lệnh sau: một sort lớn dừng trước khi bắt đầu.
func (m *Machine) Spend(units uint64) value.Value {
	if units == 0 || units < uint64(max(m.energy, 0)) {
		m.energy -= int64(units)
		return value.Value{}
	}
	m.energy = 0
	if m.stopped.IsInvalid() {
		return m.stopped
	}
	return energyFailure()
}

// energyFailure là lỗi của một lượt chạy hết năng lượng.
func energyFailure() value.Value { return value.Fail(value.EnergyCode, "the run used all its energy") }

// Location là múi giờ của nơi chạy.
func (m *Machine) Location() *time.Location { return m.location }

// Loading là Loading: lượt chạy đang nạp một file (Options.Loading).
func (m *Machine) Loading() bool { return m.loading }

// Context là context của lượt chạy (Options.Context), context.Background() khi không có.
func (m *Machine) Context() context.Context {
	if m.context == nil {
		return context.Background()
	}
	return m.context
}

// Run chạy thân file main (đã biên dịch) và trả giá trị return của nó, hay lỗi có chỗ (file:dòng:cột).
func (m *Machine) Run(main *compiler.Function) value.Value {
	return m.execute(&Closure{function: main}, nil, -1)
}

// Call là Run: gọi một hàm của chương trình (closure), hay một hàm có sẵn, với các đối số.
func (m *Machine) Call(function value.Value, arguments ...value.Value) value.Value {
	return m.call(function, arguments)
}

// Callback là Call từ code Go của một thư viện (reviver, replacer, toJSON của JSON; 17/12/2026): tốn thêm giá một lời
// gọi lại (CallbackUnits), như map, sort gọi hàm của chương trình.
func (m *Machine) Callback(function value.Value, arguments ...value.Value) value.Value {
	if failure := m.Spend(CallbackUnits); failure.IsInvalid() {
		return failure
	}
	return m.call(function, arguments)
}

// Các đối số Go đưa vào không thoát khỏi lời gọi (25/11/2026): một closure chép chúng lên ngăn xếp khi vào khung; một
// hàm có sẵn nhận bản chép của chúng trên ngăn xếp, như đối số của INVOKE. Nhờ vậy m.Call(guard, this) của host không
// cấp một mảng đối số mỗi lời gọi (chín lần mỗi request qua chuỗi của host).
func (m *Machine) call(function value.Value, arguments []value.Value) value.Value {
	switch f := function.Function().(type) {
	case *Closure:
		return m.execute(f, arguments, -1)
	case *Native:
		n := len(m.stack)
		m.stack = append(m.stack, arguments...)
		r := f.Call(m, m.stack[n:len(m.stack):len(m.stack)]...)
		m.stack = m.stack[:n]
		return r
	}
	return value.TypeError("%s is not a function", kindPhrase(function))
}

// make là lệnh MAKE: mảng, object, [...a], { ...a }, template từ các phần trên đỉnh ngăn xếp; ngăn xếp bỏ các phần ấy,
// kết quả (hay lỗi MEMORY_LIMIT) trả về cho execute. Nằm ngoài execute như invoke: vòng lệnh gọn thì mọi lệnh khác
// nhanh hơn (giữ nó trong vòng lệnh, fib và guard chậm 3–4%).
//
//go:noinline
func (m *Machine) make(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.stack)
	var v value.Value
	switch in.B {
	case compiler.Shaped: // các khoá là một Shape của hàm: object mượn chúng, chỉ các giá trị là của nó
		shape, _ := f.Constants[in.A].Struct().(*value.Shape)
		count := shape.Len()
		if !m.charge(value.MadeBytes + uint64(count)*value.ItemBytes) {
			return m.stopped
		}
		items := make([]value.Value, count)
		copy(items, m.stack[n-count:])
		m.stack = m.stack[:n-count]
		return value.ObjectFrom(shape, items)
	case compiler.Array:
		if !m.charge(value.MadeBytes + uint64(in.A)*value.ItemBytes) {
			return m.stopped
		}
		items := make([]value.Value, in.A)
		copy(items, m.stack[n-int(in.A):])
		m.stack = m.stack[:n-int(in.A)]
		return value.ArrayOf(items)
	case compiler.Object:
		if !m.charge(value.MadeBytes + uint64(in.A)*value.KeyBytes) {
			return m.stopped
		}
		pairs := m.stack[n-2*int(in.A):]
		v = value.Object()
		for i := 0; i < len(pairs); i += 2 {
			v.Set(pairs[i].String(), pairs[i+1])
		}
		m.stack = m.stack[:n-2*int(in.A)]
		return v
	case compiler.Copy, compiler.Merge, compiler.Extend:
		return m.spread(f, in)
	case compiler.Join:
		v = m.join(m.stack[n-int(in.A):])
	default:
		v = m.template(m.stack[n-int(in.A):])
	}
	m.stack = m.stack[:n-int(in.A)]
	return v
}

// spread là ba lệnh MAKE của một object literal có ... (compiler.object), dựng dần theo thứ tự viết: Copy (o → bản
// chép của o, mượn khoá của nó: Spread vào một object rỗng, chỗ cho A khoá viết sau), Merge (target o →
// target, các khoá của o viết vào), Extend (target và các giá trị trên ngăn xếp → target, các khoá của Shape ở hằng A
// viết vào). target là object chính literal này dựng, chưa ai khác thấy, nên ghi lên nó không bao giờ lỗi. Đếm cái
// object lớn thêm như Shallow thấy: một khoá mới, các giá trị chép, các khoá mượn chép thành của riêng nó khi nó thêm
// khoá.
func (m *Machine) spread(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.stack)
	switch in.B {
	case compiler.Copy:
		target := Spread(m, value.Object(), m.stack[n-1], int(in.A))
		if !target.IsInvalid() && !m.charge(target.Shallow()) {
			target = m.stopped
		}
		m.stack = m.stack[:n-1]
		return target
	case compiler.Merge:
		target := m.stack[n-2]
		before := target.Shallow()
		if r := Spread(m, target, m.stack[n-1], 0); r.IsInvalid() {
			return r
		}
		m.stack = m.stack[:n-2]
		if after := target.Shallow(); after > before && !m.charge(after-before) {
			return m.stopped
		}
		return target
	}
	shape, _ := f.Constants[in.A].Struct().(*value.Shape)
	count := shape.Len()
	target, items := m.stack[n-count-1], m.stack[n-count:]
	before := target.Shallow()
	for i, key := range shape.Keys() {
		target.Set(key, items[i])
	}
	m.stack = m.stack[:n-count-1]
	if after := target.Shallow(); after > before && !m.charge(after-before) {
		return m.stopped
	}
	return target
}

// invoke là lệnh INVOKE: this và các đối số trên đỉnh ngăn xếp, tên đã tra (methodNames); ngăn xếp về chỗ của this, kết
// quả trả về cho execute đẩy lên. Đối số là khúc ngăn xếp của chúng, như CALL một hàm có sẵn: this, đối số còn trên
// ngăn xếp tới khi trả (holding thấy). Nằm ngoài execute: vòng lệnh gọn thì mọi lệnh khác nhanh hơn.
//
//go:noinline
func (m *Machine) invoke(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.stack)
	count := int(in.A)
	r := m.method(m.methodNames(f)[in.B], m.stack[n-count-1:n:n])
	m.stack = m.stack[:n-count-1]
	return r
}

// methodNames là Name của mỗi hằng của f mà một lệnh INVOKE gọi (nil ở hằng khác), theo chỉ số hằng: tra một lần cho
// hàm, giữ ở f.Resolved; hai lượt chạy cùng dựng lần đầu thì dựng cùng một thứ, cái nào lưu sau cũng đúng.
func (m *Machine) methodNames(f *compiler.Function) []*Name {
	if names, ok := f.Resolved.Load().([]*Name); ok {
		return names
	}
	names := make([]*Name, len(f.Constants))
	for _, in := range f.Code {
		if in.Op == compiler.INVOKE && names[in.B] == nil {
			names[in.B] = named(f.Constants[in.B].String(), m.prototypes)
		}
	}
	f.Resolved.Store(names)
	return names
}

// get là obj.name: một struct của engine qua Member (khoá hay chữ của nó), một chuỗi dài qua read (đọc nó
// tốn năng lượng, bảng giá ở memory.go), còn lại thẳng qua Get. Không gọi Member cho mọi lần đọc: Member
// không inline được, nên mọi lệnh GET sẽ thêm một lời gọi (03/12/2026).
func (m *Machine) get(object value.Value, name string) value.Value {
	if engineStruct(object) {
		return Member(object, name)
	}
	if object.IsString() {
		return read(m, object, name)
	}
	return Get(m, object, name)
}

// key là tên thuộc tính của một giá trị dùng làm khoá (a[k]): chữ của nó, như JavaScript.
func (m *Machine) key(k value.Value) (string, value.Value) {
	if k.IsString() {
		return k.String(), value.Value{}
	}
	text := ToString(m, k)
	if text.IsInvalid() {
		return "", text
	}
	return text.String(), value.Value{}
}

// cell là một biến bị hàm con bắt: khung khai nó và mọi closure bắt nó cùng giữ một cell.
type cell struct{ value value.Value }

// Closure là một hàm mũi tên của chương trình: mã của nó và các biến nó bắt. Nó là một value.Sharer: khi engine đóng
// băng bản thiết kế lúc boot (value.FreezeShared), các giá trị nó bắt được đóng băng theo (const seen = {} mà một guard
// đọc), và từ đó gán vào một biến nó bắt là lỗi: biến ấy mọi request cùng đọc.
type Closure struct {
	function *compiler.Function
	cells    []*cell
	shared   bool
}

// Name là tên của hàm (const f = … cho tên f), "" khi không có.
func (c *Closure) Name() string { return c.function.Name }

// At là chỗ của hàm trong file của nó: "application.work:15:9".
func (c *Closure) At() string {
	return fmt.Sprintf("%s:%d:%d", c.function.File, c.function.Pos.Line, c.function.Pos.Column)
}

// Share là value.Sharer: đánh dấu closure dùng chung và trả các giá trị nó bắt; lần sau trả nil.
func (c *Closure) Share() []value.Value {
	if c.shared {
		return nil
	}
	c.shared = true
	held := make([]value.Value, len(c.cells))
	for i, cell := range c.cells {
		held[i] = cell.value
	}
	return held
}

// Shared là closure đã được đóng băng cùng bản thiết kế.
func (c *Closure) Shared() bool { return c.shared }

// Function là hàm đã biên dịch của closure: thứ đọc thân hàm mà không chạy nó (Syntax của nó) dùng, như điều kiện của
// một câu lệnh database dịch sang SQL.
func (c *Closure) Function() *compiler.Function { return c.function }

// Captured là giá trị hiện tại của biến name mà closure bắt (một biến của hàm bao nó, hay của cấp file), và có bắt nó
// hay không.
func (c *Closure) Captured(name string) (value.Value, bool) {
	for i, capture := range c.function.Captures {
		if capture.Name == name && i < len(c.cells) && c.cells[i] != nil {
			return c.cells[i].value, true
		}
	}
	return value.Value{}, false
}

// Lỗi của các luật JavaScript, mỗi loại một mã của value (core/value/error.go): TypeError là TYPE, RangeError là
// RANGE, SyntaxError của JSON.parse và URIError là INVALID_INPUT. Bộ đối chiếu với node (test/javascript) so mã ấy với
// loại lỗi node ném. Lỗi dựng bằng value.TypeError, value.RangeError; code trả error của Go thì dùng value.Errorf cùng
// mã.

// HolesRefused là lỗi của written trên một mảng còn dấu lỗ (Array(n) dựng n lỗ của JavaScript; core/global
// array.go nói luật): Object.keys, { ...a } ở đây, các chữ bỏ qua lỗ ở core/global.
func HolesRefused(written string) error {
	return value.Errorf(value.TypeCode, "%s: the array Array(n) made still has holes, which JavaScript passes over here and a Kitwork "+
		"array does not have: fill it first, Array(n).fill(x), or write Array.from({ length: n }, (_, i) => …)", written)
}

// MaxStringLength là của JavaScript (V8): một chuỗi dài hơn là RangeError, không phải một gigabyte. Đếm bằng byte, mà
// chuỗi ngoài ASCII có nhiều byte hơn đơn vị: chuỗi ấy chạm trần sớm hơn. Mọi cách dựng chuỗi dài (concat, join,
// repeat, padStart, padEnd, replace) kiểm nó trước khi cấp phát.
const MaxStringLength = 1<<29 - 24

// TooLong là lỗi của một chuỗi quá MaxStringLength.
func TooLong() value.Value { return value.RangeError("invalid string length") }

// kindPhrase là loại của v cho lời báo của máy: "an array", "a struct of the engine", hay typeof.
func kindPhrase(v value.Value) string {
	switch {
	case v.IsNull():
		return "null"
	case v.IsArray():
		return "an array"
	case v.IsStruct():
		return "a struct of the engine"
	}
	return v.Typeof()
}
