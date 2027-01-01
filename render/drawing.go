package render

import (
	"cmp"
	"strings"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Drawing là một lượt vẽ: giá trị của các tên và các biến for, trên máy của lượt chạy đang vẽ. Mọi biểu thức chạy trên
// máy ấy, nên cả trang chịu chung một trần năng lượng, một trần byte và một context với nó. Lỗi là một Value.
type Drawing struct {
	run       *runtime.Machine
	slots     []value.Value
	arguments []value.Value
	size      int // số byte bộ vẽ đã viết, để lượt chạy đếm lại thấy nó
	counted   int // số byte đã tính vào trần
	mark      int
}

// Begin mở một lượt vẽ với dữ liệu data, một object: mỗi khoá là một tên trang đọc. Mọi tên được hỏi ngay ở đây: thiếu
// một tên là lỗi, kể cả khi chỗ đọc nằm trong một if sai. Lượt mở được thì phải End.
func (p *Page) Begin(run *runtime.Machine, data value.Value) (*Drawing, value.Value) {
	if !data.IsObject() && !data.IsNullish() {
		return nil, value.TypeError("%s: a page is given an object, got %s", p.file, kind(data))
	}
	d := &Drawing{run: run, slots: make([]value.Value, p.slots)}
	for _, n := range p.names {
		given := false
		if data.IsObject() {
			d.slots[n.slot], given = data.Get(n.name)
		}
		if !given {
			return nil, value.TypeError("%s: the page reads %s, and is not given it", n.at, n.name)
		}
	}
	for _, f := range p.firsts {
		d.slots[f.slot] = f.value
	}
	d.mark = run.Keep(value.Kept{Items: &d.slots, Bytes: &d.size})
	return d, value.Value{}
}

// End đóng lượt vẽ.
func (d *Drawing) End() { d.run.LetGo(d.mark) }

// step là khúc byte tính vào trần mỗi lần.
const step = 16 << 10

// Wrote tính n byte bộ vẽ vừa viết: một đơn vị năng lượng, thêm theo số byte, và byte vào trần của lượt chạy.
func (d *Drawing) Wrote(n int) value.Value {
	d.size += n
	if failure := d.run.Spend(1 + uint64(n)/value.ASCIIBytesPerUnit); failure.IsInvalid() {
		return failure
	}
	if d.size > d.counted {
		more := d.size - d.counted + step
		d.counted += more
		return d.run.Made(uint64(more))
	}
	return value.Value{}
}

// Show là chữ của một {{ }}: undefined và null là chữ rỗng.
func (d *Drawing) Show(h *Hole) (string, value.Value) {
	v := d.evaluate(h.expression)
	switch {
	case v.IsInvalid():
		return "", v
	case v.IsNullish():
		return "", value.Value{}
	case v.IsNumber(), v.IsBoolean():
		v = d.run.ToString(v)
	case !v.IsString():
		return "", value.TypeError("%s: {{ }} shows a string, a number or a boolean, got %s: write how it reads", h.at, kind(v))
	}
	return v.String(), value.Value{}
}

// When là điều kiện của một if.
func (d *Drawing) When(w *When) (bool, value.Value) {
	v := d.evaluate(w.condition)
	if v.IsInvalid() {
		return false, v
	}
	return v.Truthy(), value.Value{}
}

// Each gọi body một lần cho mỗi phần tử, biến của for đã đặt; undefined và null là không phần tử nào.
func (d *Drawing) Each(e *Each, body func() value.Value) value.Value {
	list := d.evaluate(e.list)
	switch {
	case list.IsInvalid():
		return list
	case list.IsNullish():
		return value.Value{}
	case !list.IsArray():
		return value.TypeError("%s: for goes through an array, got %s", e.at, kind(list))
	}
	for i, item := range list.Items() {
		if failure := d.run.Spend(1); failure.IsInvalid() {
			return failure
		}
		d.slots[e.item] = item
		if e.index >= 0 {
			d.slots[e.index] = value.Number(float64(i))
		}
		if failure := body(); failure.IsInvalid() {
			return failure
		}
	}
	return value.Value{}
}

// Give đặt các đầu vào của e, gốc của một mảnh của site, trước khi vẽ nó. Một {{ }} làm cả giá trị thì đầu vào là chính giá
// trị ấy, một object cũng vậy; còn lại là chữ.
func (d *Drawing) Give(e *Element) value.Value {
	for _, in := range e.Given {
		if hole, ok := single(in.value); ok {
			if d.slots[in.slot] = d.evaluate(hole.expression); d.slots[in.slot].IsInvalid() {
				return d.slots[in.slot]
			}
			continue
		}
		var b strings.Builder
		for _, part := range in.value {
			hole, ok := part.(*Hole)
			if !ok {
				b.WriteString(string(part.(Text)))
				continue
			}
			text, failure := d.Show(hole)
			if failure.IsInvalid() {
				return failure
			}
			b.WriteString(text)
		}
		d.slots[in.slot] = value.String(b.String())
		if failure := d.run.Made(uint64(b.Len())); failure.IsInvalid() {
			return failure
		}
	}
	return value.Value{}
}

// Given là các giá trị những phần chạy lại của một phần tử cần, theo thứ tự, thành một mảng JSON.
func (d *Drawing) Given(scripts []*Script) (string, value.Value) {
	out := "["
	for _, s := range scripts {
		for _, e := range s.given {
			v := d.evaluate(e)
			if !v.IsInvalid() {
				v = global.Stringify(d.run, v)
			}
			if v.IsInvalid() {
				return "", v
			}
			if len(out) > 1 {
				out += ","
			}
			out += cmp.Or(v.String(), "null") // undefined
		}
	}
	return out + "]", value.Value{}
}

func (d *Drawing) evaluate(e *expression) value.Value {
	d.arguments = d.arguments[:0]
	for _, slot := range e.reads {
		d.arguments = append(d.arguments, d.slots[slot])
	}
	return d.run.Call(e.function, d.arguments...)
}

// kind là loại của v như lời báo gọi nó: mảng và thời điểm có tên riêng, typeof của chúng là object.
func kind(v value.Value) string {
	switch {
	case v.IsArray():
		return "an array"
	case v.IsTime():
		return "a date"
	}
	return "a value of type " + v.Typeof()
}
