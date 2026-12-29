package runtime

import (
	"fmt"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/value"
)

// execute chạy closure trên ngăn xếp chung: closure ở stack[base-1], slot của khung là stack[base:base+Locals], rồi
// các ô của khung, ngăn xếp của phép tính ở trên đó (closure và các ô nằm đó cho holding, memory.go: không lệnh nào
// đọc chúng ở đó). at ≥ 0: CALL đã đặt closure và các đối số lên ngăn xếp, đối số bắt đầu ở at, và chúng thành slot
// tại chỗ, không chép; at < 0: Go đưa arguments (Run, Call), closure và chúng được đẩy lên. Khi trả, ngăn xếp về
// base-1. Mỗi lệnh tốn một đơn vị năng lượng. Một lỗi dừng khung và đi ra, mang chỗ của lệnh sinh ra nó
// (chỗ trong cùng thắng: lỗi từ một hàm được gọi giữ chỗ trong hàm ấy).
func (m *Machine) execute(closure *Closure, arguments []value.Value, at int) value.Value {
	if m.Depth >= value.MaxDepth {
		return value.RangeError("%w", value.ErrTooDeep)
	}
	m.Depth++
	defer func() { m.Depth-- }()

	f := closure.function
	base := at
	if at < 0 {
		m.Stack = append(m.Stack, value.Function(closure))
		base = len(m.Stack)
		m.Stack = append(m.Stack, arguments...)
	}
	if f.Rest {
		if failure := m.rest(f, base); failure.IsInvalid() {
			m.Stack = m.Stack[:base-1]
			return failure
		}
	} else if len(m.Stack) > base+f.Parameters {
		m.Stack = m.Stack[:base+f.Parameters] // đối số thừa không phải biến nào
	}
	for len(m.Stack) < base+f.Locals {
		m.Stack = append(m.Stack, value.Value{})
	}
	cellsAt := len(m.Stack)
	var cells []*cell
	if f.Cells > 0 {
		cells = make([]*cell, f.Cells)
		for range f.Cells {
			m.Stack = append(m.Stack, value.Value{})
		}
	}
	code := f.Code
	pc := 0
	fail := func(v value.Value) value.Value {
		m.Stack = m.Stack[:base-1]
		if v.Location() == "" {
			p := f.Positions[pc-1]
			v = v.Within(fmt.Sprintf("%s:%d:%d", f.File, p.Line, p.Column))
		}
		return v
	}
	pop := func() value.Value {
		v := m.Stack[len(m.Stack)-1]
		m.Stack = m.Stack[:len(m.Stack)-1]
		return v
	}
	push := func(v value.Value) { m.Stack = append(m.Stack, v) }

	for {
		if m.Units <= m.Watch { // watch là 0 khi không có context để xem: chỉ hết năng lượng, như trước
			if m.Units > 0 {
				m.look()
			}
			if m.Units <= 0 {
				pc++
				return fail(m.Ended())
			}
		}
		m.Units--
		in := code[pc]
		pc++
		switch in.Op {
		// --- Dữ liệu ---
		case compiler.PUSH:
			if in.B == compiler.Undefined {
				push(value.Value{})
			} else {
				push(f.Constants[in.A])
			}
		case compiler.POP:
			m.Stack = m.Stack[:len(m.Stack)-1]
		case compiler.DUP:
			n := len(m.Stack)
			m.Stack = append(m.Stack, m.Stack[n-int(in.A):n]...)
		case compiler.LOAD:
			switch in.B {
			case compiler.Slot:
				push(m.Stack[base+int(in.A)])
			case compiler.Cell:
				push(cells[in.A].value)
			default:
				v := closure.cells[in.A].value
				if v.IsInvalid() { // khai báo của nó chưa chạy: ô giữ lỗi của nó (compiler.cells)
					return fail(v)
				}
				push(v)
			}
		case compiler.STORE:
			switch in.B {
			case compiler.Slot:
				m.Stack[base+int(in.A)] = pop()
			case compiler.Cell:
				cells[in.A].value = pop()
			case compiler.FreshCell:
				if !m.Charge(cellBytes) {
					return fail(m.Stopped())
				}
				c := &cell{value: pop()}
				cells[in.A] = c
				m.Stack[cellsAt+int(in.A)] = value.Function(c)
			default:
				if closure.shared {
					return fail(value.TypeError("cannot assign to a variable this function holds: every run shares it " +
						"(made as the site booted) and only reads it; keep what a run writes in the run"))
				}
				held := closure.cells[in.A]
				if held.value.IsInvalid() { // khai báo của nó chưa chạy, như LOAD
					return fail(held.value)
				}
				held.value = pop()
			}

		// --- Cấu trúc ---
		case compiler.GET:
			var v value.Value
			if in.B == compiler.Named {
				v = m.get(pop(), f.Constants[in.A].String())
			} else if in.B == compiler.Held {
				if v = m.Stack[len(m.Stack)-1]; v.IsObject() || v.IsNullish() {
					v = hold(v, f.Constants[in.A].String())
				}
			} else {
				k := pop()
				object := pop()
				v = m.getKeyed(object, k)
				if in.B == compiler.Called {
					v = On(v, object)
				}
			}
			if v.IsInvalid() {
				return fail(v)
			}
			push(v)
		case compiler.SET:
			item := pop()
			var key string
			if in.B == compiler.Named {
				key = f.Constants[in.A].String()
			} else {
				var failure value.Value
				if key, failure = m.key(pop()); failure.IsInvalid() {
					return fail(failure)
				}
			}
			target := pop()
			before := target.Count()
			if r := set(target, key, item); r.IsInvalid() {
				return fail(r)
			}
			if target.Count() > before { // một khoá hay một phần tử mới
				grown := value.KeyBytes
				if target.IsArray() {
					grown = value.ItemBytes
				}
				if !m.Charge(grown) {
					return fail(m.Stopped())
				}
			}
			push(item)
		case compiler.DELETE:
			if v := m.remove(f, in); v.IsInvalid() {
				return fail(v)
			} else {
				push(v)
			}
		case compiler.MAKE:
			if v := m.make(f, in); v.IsInvalid() {
				return fail(v)
			} else {
				push(v)
			}

		// --- Phép toán ---
		case compiler.ADD:
			b, a := pop(), pop()
			if a.IsNumber() && b.IsNumber() {
				push(value.Number(a.Number() + b.Number()))
				continue
			}
			r := add(m, a, b)
			if r.IsInvalid() {
				return fail(r)
			}
			push(r)
		case compiler.SUB, compiler.MUL, compiler.DIV, compiler.MOD, compiler.POW:
			b, a := pop(), pop()
			if a.IsNumber() && b.IsNumber() {
				switch in.Op {
				case compiler.SUB:
					push(value.Number(a.Number() - b.Number()))
					continue
				case compiler.MUL:
					push(value.Number(a.Number() * b.Number()))
					continue
				case compiler.DIV:
					push(value.Number(a.Number() / b.Number()))
					continue
				case compiler.MOD:
					push(value.Number(remainder(a.Number(), b.Number())))
					continue
				}
			}
			r := arithmetic(m, arithmeticSigns[in.Op], a, b)
			if r.IsInvalid() {
				return fail(r)
			}
			push(r)
		case compiler.NOT:
			push(value.Boolean(!pop().Truthy()))
		case compiler.UNARY:
			a := pop()
			var r value.Value
			switch in.A {
			case compiler.Negate:
				if a.IsNumber() {
					push(value.Number(-a.Number()))
					continue
				}
				r = negate(m, a)
			case compiler.Plus:
				r = m.ToNumber(a)
			default:
				r = value.String(a.Typeof())
			}
			if r.IsInvalid() {
				return fail(r)
			}
			push(r)
		case compiler.COMPARE:
			b, a := pop(), pop()
			if in.A == compiler.Same || in.A == compiler.Different {
				if a.IsString() {
					// hai chuỗi dài cùng độ dài so từng byte: tốn năng lượng (bảng giá ở memory.go)
					if work := equalWork(a, b); work > 0 {
						if failure := m.Spend(work); failure.IsInvalid() {
							return fail(failure)
						}
					}
				} else if a.IsTime() && b.IsTime() { // cả case của switch
					return fail(value.Error(value.ErrTimesCompared))
				}
				push(value.Boolean(StrictEquals(a, b) == (in.A == compiler.Same)))
				continue
			}
			switch in.A {
			case compiler.Equal, compiler.Unequal:
				r := looseEquals(m, a, b)
				if r.IsInvalid() {
					return fail(r)
				}
				push(value.Boolean(r.Boolean() == (in.A == compiler.Equal)))
				continue
			}
			if a.IsNumber() && b.IsNumber() {
				x, y := a.Number(), b.Number()
				switch in.A {
				case compiler.Less:
					push(value.Boolean(x < y))
				case compiler.Greater:
					push(value.Boolean(x > y))
				case compiler.LessEqual:
					push(value.Boolean(x <= y))
				default:
					push(value.Boolean(x >= y))
				}
				continue
			}
			r := Relation(m, relationSigns[in.A], a, b)
			if r.IsInvalid() {
				return fail(r)
			}
			push(r)

		// --- Nhảy ---
		case compiler.JUMP:
			pc = int(in.A)
		case compiler.TRUE:
			switch in.B {
			case compiler.Pop:
				if pop().Truthy() {
					pc = int(in.A)
				}
			case compiler.Keep:
				if m.Stack[len(m.Stack)-1].Truthy() {
					pc = int(in.A)
				} else {
					m.Stack = m.Stack[:len(m.Stack)-1]
				}
			default: // Present
				if !m.Stack[len(m.Stack)-1].IsNullish() {
					pc = int(in.A)
				} else {
					m.Stack = m.Stack[:len(m.Stack)-1]
				}
			}
		case compiler.ITER:
			slot := base + int(in.B)
			list := m.Stack[slot]
			if list.IsString() { // một chuỗi lặp theo ký tự, như JavaScript: đổi một lần thành mảng
				if list = m.characters(list); list.IsInvalid() {
					return fail(list)
				}
				m.Stack[slot] = list
			}
			if !list.IsArray() {
				return fail(value.TypeError("%s is not iterable: for…of takes an array or a string", kindPhrase(list)))
			}
			i := int(m.Stack[slot+1].Number())
			if i >= list.Len() {
				pc = int(in.A)
				continue
			}
			m.Stack[slot+1] = value.Number(float64(i + 1))
			push(list.Index(i))
		case compiler.FALSE:
			if in.B == compiler.Pop {
				if !pop().Truthy() {
					pc = int(in.A)
				}
			} else if !m.Stack[len(m.Stack)-1].Truthy() { // Keep
				pc = int(in.A)
			} else {
				m.Stack = m.Stack[:len(m.Stack)-1]
			}

		// --- Thực thi ---
		case compiler.CALL:
			n := len(m.Stack)
			count := int(in.A)
			callee := m.Stack[n-count-1]
			var r value.Value
			if child, ok := callee.Function().(*Closure); ok {
				// closure và đối số nằm sẵn trên ngăn xếp: đối số thành slot của khung mới tại chỗ; khi trả ngăn xếp
				// về chỗ của closure
				r = m.execute(child, nil, n-count)
			} else {
				// hàm có sẵn: đối số là chính khúc ngăn xếp của chúng (không cấp mảng; holding thấy chúng khi nó gọi lại
				// chương trình), cap cắt ở đó nên một append của nó không ghi lên ngăn xếp; không hàm có sẵn nào giữ mảng
				// đối số quá lúc nó trả (23/11/2026)
				r = m.call(callee, m.Stack[n-count:n:n])
				m.Stack = m.Stack[:n-count-1]
			}
			if r.IsInvalid() {
				return fail(r)
			}
			push(r)
		case compiler.INVOKE:
			if r := m.invoke(f, in); r.IsInvalid() {
				return fail(r)
			} else {
				push(r)
			}
		case compiler.HELD:
			if r := m.held(f, in); r.IsInvalid() {
				return fail(r)
			} else {
				push(r)
			}
		case compiler.APPLY:
			if r := m.apply(f, in); r.IsInvalid() {
				return fail(r)
			} else {
				push(r)
			}
		case compiler.LAMBDA:
			child := f.Functions[in.A]
			if !m.Charge(closureBytes + uint64(len(child.Captures))*8) {
				return fail(m.Stopped())
			}
			held := make([]*cell, len(child.Captures))
			for i, c := range child.Captures {
				if c.FromCell {
					held[i] = cells[c.Index]
				} else {
					held[i] = closure.cells[c.Index]
				}
			}
			push(value.Function(&Closure{function: child, cells: held}))
		case compiler.RETURN:
			r := pop()
			m.Stack = m.Stack[:base-1]
			return r
		default:
			return fail(value.Invalid("runtime: no instruction %s", in.Op))
		}
	}
}

// getKeyed là obj[k]: một chỉ số số nguyên của mảng đọc thẳng, còn lại qua chữ của khoá. Một object đọc bằng khoá tính ra
// là một từ điển: count[word] không có word là undefined, cả khi word là "constructor" (Get thì báo lỗi, xem absent).
func (m *Machine) getKeyed(object, k value.Value) value.Value {
	if object.IsArray() && k.IsNumber() {
		if n := k.Number(); n >= 0 && n == float64(int(n)) {
			if i := int(n); i < object.Len() {
				return object.Index(i)
			}
			return value.Value{}
		}
	}
	key, failure := m.key(k)
	if failure.IsInvalid() {
		return failure
	}
	if object.IsObject() {
		if item, found := own(object, key); found || !HasMethod(m, object, key) {
			return item
		}
	}
	return m.get(object, key)
}

// join là [...a, b]: nối các đoạn thành một mảng mới; một mảng trải các phần tử của nó, một chuỗi các ký tự của nó,
// thứ khác là TypeError như JavaScript. Các đoạn đổi thành mảng tại chỗ (chúng nằm trên ngăn xếp, holding thấy), rồi
// mảng mới được đếm trước khi dựng.
func (m *Machine) join(segments []value.Value) value.Value {
	total := 0
	for i, segment := range segments {
		if segment.IsString() {
			if segment = m.characters(segment); segment.IsInvalid() {
				return segment
			}
			segments[i] = segment
		}
		if !segment.IsArray() {
			return value.TypeError("%s is not iterable: ... spreads an array or a string", kindPhrase(segment))
		}
		total += segment.Len()
	}
	if !m.Charge(value.MadeBytes + uint64(total)*value.ItemBytes) {
		return m.Stopped()
	}
	items := make([]value.Value, 0, total)
	for _, segment := range segments {
		items = append(items, segment.ReadItems()...) // append chép: không chép thêm một lần trước đó (Items)
	}
	return value.ArrayOf(items)
}

// characters là các ký tự của một chuỗi, theo code point như JavaScript lặp nó: như Array.from(s), cùng giá (hỏi chỗ
// trước, FromItemUnits mỗi ký tự, value.Count đếm). Không đi qua tên toàn cục Array: đi qua một chuỗi là của máy.
func (m *Machine) characters(s value.Value) value.Value {
	text := s.String()
	if failure := m.Room(uint64(utf8.RuneCountInString(text)) * value.ItemBytes); failure.IsInvalid() {
		return failure
	}
	points := CodePoints(text)
	if failure := m.Spend(uint64(len(points)) * FromItemUnits); failure.IsInvalid() {
		return failure
	}
	arguments := [1]value.Value{s}
	return m.Count(value.ArrayOf(points), arguments[:])
}

// template nối các phần của một template thành chữ: ToString mỗi phần (tại chỗ: các phần nằm trên ngăn xếp), rồi nối
// như JavaScript nối chuỗi.
func (m *Machine) template(parts []value.Value) value.Value {
	for i, part := range parts {
		if !part.IsString() {
			if part = m.ToString(part); part.IsInvalid() {
				return part
			}
			parts[i] = part
		}
	}
	return m.Join(parts...)
}

var arithmeticSigns = map[compiler.Opcode]string{
	compiler.SUB: "-", compiler.MUL: "*", compiler.DIV: "/", compiler.MOD: "%", compiler.POW: "**",
}

var relationSigns = map[int32]string{
	compiler.Less: "<", compiler.Greater: ">", compiler.LessEqual: "<=", compiler.GreaterEqual: ">=",
}
