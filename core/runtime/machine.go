// Package runtime chạy bytecode của core/compiler trên value.Value: một Machine là một lượt chạy (thân application.work
// lúc boot, sau này một request, một job), với năng lượng, trần byte (memory.go) và độ sâu gọi của riêng nó. Ở đây chỉ
// có luật của JavaScript mà máy cần: phép đổi (convert.go: ToString, ToNumber; đúng sai là value.Truthy), phép toán và ===
// (convert.go), đọc và ghi khoá (property.go), lời gọi this.name(…), hàm Go và chữ của struct engine (invoke.go), số
// thành chữ và chữ thành số (convert.go). Máy, closure và lỗi ở đây; trần byte và bảng giá năng lượng ở memory.go;
// vòng lệnh ở interpreter.go.
// Chữ của các loại ("a".slice(1), [1].map(f)) ở core/value; các tên toàn cục (Math, JSON, Number…) là struct ở
// core/global, và bốn chữ còn cần struct ở đó máy nhận qua Options.Prototypes; Native là giá trị hàm của một hàm Go. Mỗi luật theo JavaScript đúng từng chữ, đối chiếu
// với node (test/javascript). Lời báo lỗi tiếng Anh.
//
// Mọi phép nhận máy của lượt chạy (*Machine), không bao giờ nil (18/12/2026): Go gọi một phép thì gọi trên một máy
// (New, Take). Đọc dữ liệu không cần máy (lúc biên dịch, code Go đọc một giá trị) là Member.
package runtime

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/value"
)

// maxSpread là số đối số nhiều nhất của một lời gọi có ...list: chúng nằm trên ngăn xếp, quá thì RangeError, như
// JavaScript (node dừng ở khoảng 120.000).
const maxSpread = 100_000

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
	value.Execution // ngăn xếp, năng lượng, bộ đếm byte: phần của lượt chạy các chữ của value dùng; đầu struct, vòng lệnh đọc nó

	done       <-chan struct{} // context.Done() của lượt chạy, lấy một lần; nil khi context không dừng được
	context    context.Context
	loading    bool        // Options.Loading
	prototypes *Prototypes // Options.Prototypes
}

// New là một lượt chạy mới với options.
func New(options Options) *Machine {
	m := &Machine{Execution: value.Execution{Stack: make([]value.Value, 0, startStack)}}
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
	if cap(m.Stack) > keptStack {
		return
	}
	m.Clear()
	*m = Machine{Execution: m.Execution}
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
	m.Start(m, energy, uint64(memory), options.Location)
	m.context = options.Context
	m.loading = options.Loading
	m.prototypes = options.Prototypes
	m.done = nil
	if options.Context != nil {
		if m.done = options.Context.Done(); m.done != nil {
			m.Watch = energy // xem ngay ở lệnh đầu: context đã dừng trước khi chạy thì không lệnh nào chạy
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
		m.Stop(value.Fail(value.CancelledCode, "the run was cancelled: %w", context.Cause(m.context)))
	default:
		m.Watch = max(m.Units-watchEvery, 0) // không dưới 0: hết năng lượng vẫn dừng ở đúng lệnh ấy
	}
}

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

// CallStacked là value.Caller: gọi hàm nằm dưới count đối số trên đỉnh ngăn xếp, như lệnh CALL, và bỏ cả chúng.
func (m *Machine) CallStacked(count int) value.Value {
	n := len(m.Stack)
	callee := m.Stack[n-count-1]
	var r value.Value
	if child, ok := callee.Function().(*Closure); ok {
		r = m.execute(child, nil, n-count) // đối số thành slot của khung tại chỗ
	} else {
		r = m.call(callee, m.Stack[n-count:n:n])
	}
	m.Stack = m.Stack[:n-count-1]
	return r
}

// Các đối số Go đưa vào không thoát khỏi lời gọi (25/11/2026): một closure chép chúng lên ngăn xếp khi vào khung; một
// hàm có sẵn nhận bản chép của chúng trên ngăn xếp, như đối số của INVOKE. Nhờ vậy m.Call(guard, this) của host không
// cấp một mảng đối số mỗi lời gọi (chín lần mỗi request qua chuỗi của host).
func (m *Machine) call(function value.Value, arguments []value.Value) value.Value {
	switch f := function.Function().(type) {
	case *Closure:
		return m.execute(f, arguments, -1)
	case *Native:
		n := len(m.Stack)
		m.Stack = append(m.Stack, arguments...)
		r := f.Call(m, m.Stack[n:len(m.Stack):len(m.Stack)]...)
		m.Stack = m.Stack[:n]
		return r
	case readMethod:
		return value.TypeError("%s was read out of its value and has none to work on: call it there, x.%s(…), or write (x) => x.%s(…)", f.name, f.name, f.name)
	}
	name := kindPhrase(function)
	if _, library := function.Struct().(value.Library); library {
		return value.TypeError("%s is not a function: only its words are called, %s.word(…)", name, name)
	}
	return value.TypeError("%s is not a function", name)
}

// make là lệnh MAKE: mảng, object, [...a], { ...a }, template từ các phần trên đỉnh ngăn xếp; ngăn xếp bỏ các phần ấy,
// kết quả (hay lỗi MEMORY_LIMIT) trả về cho execute. Nằm ngoài execute như invoke: vòng lệnh gọn thì mọi lệnh khác
// nhanh hơn (giữ nó trong vòng lệnh, fib và guard chậm 3–4%).
//
//go:noinline
func (m *Machine) make(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.Stack)
	var v value.Value
	switch in.B {
	case compiler.Shaped: // các khoá là một Shape của hàm: object mượn chúng, chỉ các giá trị là của nó
		shape, _ := f.Constants[in.A].Struct().(*value.Shape)
		count := shape.Len()
		if !m.Charge(value.MadeBytes + uint64(count)*value.ItemBytes) {
			return m.Stopped()
		}
		items := make([]value.Value, count)
		copy(items, m.Stack[n-count:])
		m.Stack = m.Stack[:n-count]
		return value.ObjectFrom(shape, items)
	case compiler.Array:
		if !m.Charge(value.MadeBytes + uint64(in.A)*value.ItemBytes) {
			return m.Stopped()
		}
		items := make([]value.Value, in.A)
		copy(items, m.Stack[n-int(in.A):])
		m.Stack = m.Stack[:n-int(in.A)]
		return value.ArrayOf(items)
	case compiler.Object:
		if !m.Charge(value.MadeBytes + uint64(in.A)*value.KeyBytes) {
			return m.Stopped()
		}
		pairs := m.Stack[n-2*int(in.A):]
		v = value.Object()
		for i := 0; i < len(pairs); i += 2 {
			v.Set(pairs[i].String(), pairs[i+1])
		}
		m.Stack = m.Stack[:n-2*int(in.A)]
		return v
	case compiler.Copy, compiler.Merge, compiler.Extend, compiler.Rest:
		return m.spread(f, in)
	case compiler.List:
		list := m.Stack[n-1]
		if list.IsString() {
			list = m.characters(list)
		} else if !list.IsArray() {
			return value.TypeError("%s is not iterable: a pattern [a, b] takes an array or a string", kindPhrase(list))
		}
		m.Stack = m.Stack[:n-1]
		return list
	case compiler.Open:
		if v = m.Stack[n-1]; v.IsNullish() {
			return value.TypeError("cannot destructure %s: a pattern {} takes a value", v.Describe())
		}
		m.Stack = m.Stack[:n-1]
		return v
	case compiler.Tail:
		items := m.Stack[n-1].ReadItems()
		items = items[min(int(in.A), len(items)):]
		if !m.Charge(value.MadeBytes + uint64(len(items))*value.ItemBytes) {
			return m.Stopped()
		}
		m.Stack = m.Stack[:n-1]
		return value.ArrayOf(slices.Clone(items))
	case compiler.Join:
		v = m.join(m.Stack[n-int(in.A):])
	default:
		v = m.template(m.Stack[n-int(in.A):])
	}
	m.Stack = m.Stack[:n-int(in.A)]
	return v
}

// spread là các lệnh MAKE của ... với object. Rest là ...rest của một mẫu: bản chép của o, như Copy, gỡ các khoá mẫu đã
// nêu, cùng giá với delete. Ba lệnh kia là của một object literal có ... (compiler.object), dựng dần theo thứ tự viết: Copy (o → bản
// chép của o, mượn khoá của nó: Spread vào một object rỗng, chỗ cho A khoá viết sau), Merge (target o →
// target, các khoá của o viết vào), Extend (target và các giá trị trên ngăn xếp → target, các khoá của Shape ở hằng A
// viết vào). target là object chính literal này dựng, chưa ai khác thấy, nên ghi lên nó không bao giờ lỗi. Đếm cái
// object lớn thêm như Shallow thấy: một khoá mới, các giá trị chép, các khoá mượn chép thành của riêng nó khi nó thêm
// khoá.
func (m *Machine) spread(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.Stack)
	switch in.B {
	case compiler.Copy:
		target := Spread(&m.Execution, value.Object(), m.Stack[n-1], int(in.A))
		if !target.IsInvalid() && !m.Charge(target.Shallow()) {
			target = m.Stopped()
		}
		m.Stack = m.Stack[:n-1]
		return target
	case compiler.Rest:
		source := m.Stack[n-1]
		if source.IsNullish() { // { ...rest } không đọc khoá nào trước nó
			return value.TypeError("cannot destructure %s", source.Describe())
		}
		target := Spread(&m.Execution, value.Object(), source, 0)
		if target.IsInvalid() {
			return target
		}
		shape, _ := f.Constants[in.A].Struct().(*value.Shape)
		for _, key := range shape.Keys() {
			if failure := m.Spend(uint64(target.Count()) * deleteKeyUnits); failure.IsInvalid() {
				return failure
			}
			target.Delete(key)
		}
		if !m.Charge(target.Shallow()) {
			return m.Stopped()
		}
		m.Stack = m.Stack[:n-1]
		return target
	case compiler.Merge:
		target := m.Stack[n-2]
		before := target.Shallow()
		if r := Spread(&m.Execution, target, m.Stack[n-1], 0); r.IsInvalid() {
			return r
		}
		m.Stack = m.Stack[:n-2]
		if after := target.Shallow(); after > before && !m.Charge(after-before) {
			return m.Stopped()
		}
		return target
	}
	shape, _ := f.Constants[in.A].Struct().(*value.Shape)
	count := shape.Len()
	target, items := m.Stack[n-count-1], m.Stack[n-count:]
	before := target.Shallow()
	for i, key := range shape.Keys() {
		target.Set(key, items[i])
	}
	m.Stack = m.Stack[:n-count-1]
	if after := target.Shallow(); after > before && !m.Charge(after-before) {
		return m.Stopped()
	}
	return target
}

// remove là lệnh DELETE: gỡ một khoá của giá trị trên đỉnh ngăn xếp (dưới khoá, khi khoá ở trên ngăn xếp). Gỡ một khoá
// dời các khoá sau nó, nên tốn năng lượng theo số khoá của object.
//
//go:noinline
func (m *Machine) remove(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.Stack) - 1
	var key string
	if in.B == compiler.Named {
		key = f.Constants[in.A].String()
	} else {
		var failure value.Value
		if key, failure = m.key(m.Stack[n]); failure.IsInvalid() {
			return failure
		}
		n--
	}
	target := m.Stack[n]
	m.Stack = m.Stack[:n]
	if failure := m.Spend(uint64(target.Count()) * deleteKeyUnits); failure.IsInvalid() {
		return failure
	}
	before := target.Shallow()
	if r := remove(target, key); r.IsInvalid() {
		return r
	}
	if after := target.Shallow(); after > before && !m.Charge(after-before) { // khoá mượn của một Shape chép thành của riêng nó
		return m.Stopped()
	}
	return value.Boolean(true)
}

// invoke là lệnh INVOKE: this và các đối số trên đỉnh ngăn xếp, tên đã tra (methodNames); ngăn xếp về chỗ của this, kết
// quả trả về cho execute đẩy lên. Đối số là khúc ngăn xếp của chúng, như CALL một hàm có sẵn: this, đối số còn trên
// ngăn xếp tới khi trả (holding thấy). Nằm ngoài execute: vòng lệnh gọn thì mọi lệnh khác nhanh hơn.
//
//go:noinline
func (m *Machine) invoke(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.Stack)
	count := int(in.A)
	r := m.method(m.methodNames(f)[in.B], m.Stack[n-count-1:n:n])
	m.Stack = m.Stack[:n-count-1]
	return r
}

// hold là lệnh GET Held: thứ this.name(…) gọi, đọc trước các đối số của nó như JavaScript: một đối số có thể ghi hay gỡ
// khoá ấy. Chỉ khoá riêng của một object đổi được, nên chỉ nó được đọc ở đây; chữ của mọi loại khác tìm lúc gọi
// (execute để m là this, không tới đây), và không có khoá ấy thì kết quả là chính this. Khoá không phải hàm là lỗi của lời gọi, sau các đối số: loại của nó, bằng chữ, chờ ở đó.
//
//go:noinline
func hold(this value.Value, name string) value.Value {
	if this.IsNullish() {
		return value.TypeError("cannot read properties of %s (reading %q)", this.Describe(), name)
	}
	item, found := this.Get(name)
	switch {
	case !found:
		return this
	case !item.IsFunction():
		return value.String(item.Describe())
	}
	return item
}

// held là lệnh HELD: this, m của hold và các đối số trên đỉnh ngăn xếp; như invoke, chỉ khoá riêng của một object không
// đọc lại.
//
//go:noinline
func (m *Machine) held(f *compiler.Function, in compiler.Instruction) value.Value {
	n, count := len(m.Stack), int(in.A)
	all := m.Stack[n-count-1 : n : n] // m rồi các đối số
	name := m.methodNames(f)[in.B]
	var r value.Value
	switch this := m.Stack[n-count-2]; {
	case !this.IsObject(): // m là this
		r = m.method(name, all)
	case all[0].IsFunction():
		r = m.CallStacked(count)
	case all[0].IsString():
		r = value.TypeError("%s is not a function, it is %s", name.text, all[0].String())
	default: // không có khoá riêng: m là this
		if word := name.everyWord(m); word != nil {
			r = word(m.prototypes.object().Struct(), &m.Execution, all)
		} else {
			r = value.TypeError("%s has no method %q", this.Describe(), name.text)
		}
	}
	m.Stack = m.Stack[:n-count-2]
	return r
}

// apply là lệnh APPLY: f hay this, rồi mảng của mọi đối số, trên đỉnh ngăn xếp. Các đối số thay chỗ mảng, rồi gọi như
// CALL hay INVOKE.
//
//go:noinline
func (m *Machine) apply(f *compiler.Function, in compiler.Instruction) value.Value {
	n := len(m.Stack) - 1
	list := m.Stack[n]
	count := list.Len()
	if count > maxSpread {
		return value.RangeError("a call takes at most %d arguments, ... gives it %d", maxSpread, count)
	}
	m.Stack = append(m.Stack[:n], list.ReadItems()...)
	switch in.A {
	case compiler.Method:
		return m.invoke(f, compiler.Instruction{A: int32(count), B: in.B})
	case compiler.Ready:
		return m.held(f, compiler.Instruction{A: int32(count), B: in.B})
	}
	return m.CallStacked(count)
}

// rest gom các đối số từ slot Parameters của khung ở base thành mảng của tham số ...rest, ở chính slot ấy; thiếu đối số
// thì các tham số trước nó là undefined và mảng rỗng.
//
//go:noinline
func (m *Machine) rest(f *compiler.Function, base int) value.Value {
	for len(m.Stack) < base+f.Parameters {
		m.Stack = append(m.Stack, value.Value{})
	}
	list := m.make(f, compiler.Instruction{A: int32(len(m.Stack) - base - f.Parameters), B: compiler.Array})
	if list.IsInvalid() {
		return list.Within(fmt.Sprintf("%s:%d:%d", f.File, f.Pos.Line, f.Pos.Column))
	}
	m.Stack = append(m.Stack, list)
	return list
}

// methodNames là Name của mỗi hằng của f mà một lệnh INVOKE, HELD, APPLY gọi (nil ở hằng khác), theo chỉ số hằng: tra một lần cho
// hàm, giữ ở f.Resolved; hai lượt chạy cùng dựng lần đầu thì dựng cùng một thứ, cái nào lưu sau cũng đúng.
func (m *Machine) methodNames(f *compiler.Function) []*Name {
	if names, ok := f.Resolved.Load().([]*Name); ok {
		return names
	}
	names := make([]*Name, len(f.Constants))
	for _, in := range f.Code {
		if calls := in.Op == compiler.INVOKE || in.Op == compiler.HELD || in.Op == compiler.APPLY && in.A != compiler.Callee; calls && names[in.B] == nil {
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
	text := m.ToString(k)
	if text.IsInvalid() {
		return "", text
	}
	return text.String(), value.Value{}
}

// cell là một biến bị hàm con bắt: khung khai nó và mọi closure bắt nó cùng giữ một cell.
type cell struct{ value value.Value }

// Closure là một hàm của chương trình: mã của nó và các biến nó bắt. Nó là một value.Sharer: khi engine đóng
// băng bản thiết kế lúc boot (value.FreezeShared), các giá trị nó bắt được đóng băng theo (const seen = {} mà một guard
// đọc), và từ đó gán vào một biến nó bắt là lỗi: biến ấy mọi request cùng đọc.
type Closure struct {
	function *compiler.Function
	cells    []*cell
	shared   bool
}

// Name là tên của hàm (const f = … cho tên f), "" khi không có.
func (c *Closure) Name() string { return c.function.Name }

// Length là f.length: số tham số trước cái đầu tiên có giá trị mặc định hay là ...rest.
func (c *Closure) Length() int { return c.function.Length }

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

// kindPhrase là loại của v cho lời báo của máy: "an array", "Math", "a struct of the engine", hay typeof.
func kindPhrase(v value.Value) string {
	switch {
	case v.IsNull():
		return "null"
	case v.IsArray():
		return "an array"
	case v.IsStruct():
		if library, ok := v.Struct().(value.Library); ok {
			return library.Library()
		}
		return "a struct of the engine"
	}
	return v.Typeof()
}
