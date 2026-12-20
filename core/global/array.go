package global

import (
	"math"
	"math/bits"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Array của JavaScript, một struct gọi được (17/12/2026): Array(…) dựng một mảng; Array.isArray, Array.from, Array.of.
// Chữ của một mảng (arr.map, arr.push) là ArrayPrototype bên dưới. Cách làm ở dưới các chữ.
type Array struct{ value.Functions }

// Library là tên toàn cục của Array (value.Library).
func (*Array) Library() string { return "Array" }

// Call là Array(…): Array() là [], Array(a, b, …) là mảng các đối số, Array("3") là ["3"], Array(n) của một số là n lỗ
// của JavaScript: n phần tử undefined mang dấu lỗ, nên Array(n).fill(0) là của JavaScript, còn Array(n).map(f) là lỗi
// cho tới khi mảng được điền kín. Một số không phải độ dài là RangeError như JavaScript; quá 2^24 là lỗi của Kitwork
// (maxArrayLength). f.length là 0, JavaScript cho 1.
func (*Array) Call(m *runtime.Machine, arguments ...value.Value) value.Value {
	if len(arguments) != 1 || !arguments[0].IsNumber() {
		return value.Array(arguments...)
	}
	n := arguments[0].Number()
	if n != math.Trunc(n) || n < 0 {
		return value.RangeError("invalid array length")
	}
	if err := arrayLength(n); err != nil {
		return value.Error(err)
	}
	if failure := m.Room(uint64(n) * value.ItemBytes); failure.IsInvalid() {
		return failure
	}
	holes := value.Array()
	holes.Push(make([]value.Value, int(n))...)
	return holes.WithHoles()
}

// IsArray là Array.isArray(x).
func (*Array) IsArray(_ *runtime.Machine, x value.Value) value.Value {
	return value.Boolean(x.IsArray())
}

// From là Array.from(items, map): các phần tử của một mảng (đọc dần, như iterator của mảng), các ký tự của một chuỗi,
// các byte của bytes (mỗi byte một số), hay các khoá 0 tới length − 1 của một object giống mảng ({ length: 2 } là
// [undefined, undefined]); mỗi phần tử qua map(phần tử, chỉ số) khi có map, ngay khi được đọc. Số, boolean, thời điểm
// không có phần tử: []. null và undefined là lỗi như JavaScript; một hàm cũng vậy (JavaScript đọc nó như một object có
// length là số tham số), và một struct của engine. f.length là 2, JavaScript cho 1.
func (*Array) From(m *runtime.Machine, items, mapper value.Value) value.Value {
	if !mapper.IsUndefined() && !mapper.IsFunction() {
		return value.Error(notAFunction(mapper))
	}
	length := func() int { return 0 }
	var at func(i int) value.Value
	switch {
	case items.IsNullish():
		return value.TypeError("%s is not iterable", items.Describe())
	case items.IsStruct():
		return value.Error(runtime.NotData(items))
	case items.IsFunction():
		return value.TypeError("Array.from cannot read a function as a list of items")
	case items.IsArray():
		length, at = items.Length, items.Index
	case items.IsString():
		if failure := m.Room(uint64(utf8.RuneCountInString(items.String())) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		points := runtime.CodePoints(items.String())
		length, at = func() int { return len(points) }, func(i int) value.Value { return points[i] }
	case items.IsBytes():
		data := items.Bytes()
		length, at = func() int { return len(data) }, func(i int) value.Value { return value.Number(float64(data[i])) }
	case items.IsObject():
		n, err := lengthOf(m, items)
		if err != nil {
			return value.Error(err)
		}
		if failure := m.Room(uint64(n) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		length = func() int { return n }
		at = func(i int) value.Value {
			item, _ := items.Get(strconv.Itoa(i))
			return item
		}
	}
	out := value.Array()
	if mapper.IsFunction() { // các phần tử map đã làm: runtime thấy chúng khi đếm lại trong lúc map chạy
		defer m.LetGo(m.Keep(runtime.Kept{Items: &[]value.Value{out}}))
	}
	if failure := m.Spend(uint64(length()) * runtime.FromItemUnits); failure.IsInvalid() {
		return failure
	}
	var buffer [2]value.Value
	for i := 0; i < length(); i++ {
		if i >= maxArrayLength {
			return value.Error(arrayLength(maxArrayLength + 1)) // map thêm vào mảng nguồn mãi
		}
		item := at(i)
		if mapper.IsFunction() {
			buffer[0], buffer[1] = item, value.Number(float64(i))
			if item = m.Callback(mapper, buffer[:]...); item.IsInvalid() {
				return item
			}
		}
		out.Push(item)
	}
	return out
}

// Of là Array.of(…): mảng các đối số.
func (*Array) Of(_ *runtime.Machine, arguments ...value.Value) value.Value {
	return value.Array(arguments...)
}

// ArrayPrototype là chữ của một mảng, như Array.prototype của JavaScript (18/12/2026, dời từ bảng của core/runtime):
// this là đối số đầu của mỗi chữ. Mảng của Kitwork không có lỗ: mọi chỗ từ 0 tới length − 1 đều có giá trị; Array(n)
// mang dấu lỗ, và chữ bỏ qua lỗ ở JavaScript từ chối mảng còn dấu (refusesHoles). Chữ sửa mảng (pop, push, shift,
// unshift, splice, sort, reverse, fill, copyWithin) sửa tại chỗ, nên mọi bản chép của mảng thấy, và tự đếm phần mảng
// lớn thêm (grown): cửa struct chỉ đếm kết quả; chữ to… (toSorted, toReversed, toSpliced, with) trả mảng mới. Hàm gọi
// lại nhận (phần tử, chỉ số, mảng); độ dài đọc một lần lúc bắt đầu, như JavaScript. Mỗi chữ tự tính năng lượng cho
// việc nó làm. Chữ khai ...Value khi JavaScript phân biệt đối số vắng với undefined (reduce, lastIndexOf, splice).
type ArrayPrototype struct{}

func (*ArrayPrototype) At(m *runtime.Machine, this, index value.Value) value.Value {
	n, err := integer(m, index)
	if err != nil {
		return value.Error(err)
	}
	length := float64(this.Length())
	if n < 0 {
		n += length
	}
	if n < 0 || n >= length {
		return value.Undefined()
	}
	return this.Index(int(n))
}

// Concat là a.concat(…items): all[0] là a.
func (*ArrayPrototype) Concat(m *runtime.Machine, all ...value.Value) value.Value {
	return copied(m, arrayConcat(m, all[0], all[1:]))
}

func (*ArrayPrototype) CopyWithin(m *runtime.Machine, this, target, start, end value.Value) value.Value {
	return items(m, this, this.Length(), arrayCopyWithin(m, this, target, start, end))
}

func (*ArrayPrototype) Every(m *runtime.Machine, this, callback value.Value) value.Value {
	if refused := refusesHoles(this, "every"); refused.IsInvalid() {
		return refused
	}
	all := true
	if failure := each(m, this, callback, false, func(_ value.Value, _ int, result value.Value) bool {
		all = runtime.ToBoolean(result)
		return all
	}); failure.IsInvalid() {
		return failure
	}
	return value.Boolean(all)
}

func (*ArrayPrototype) Fill(m *runtime.Machine, this, item, start, end value.Value) value.Value {
	return items(m, this, this.Length(), arrayFill(m, this, item, start, end))
}

func (*ArrayPrototype) Filter(m *runtime.Machine, this, callback value.Value) value.Value {
	if refused := refusesHoles(this, "filter"); refused.IsInvalid() {
		return refused
	}
	var out []value.Value // chỉ các phần tử của this: không cần Keep, this giữ chúng
	if failure := each(m, this, callback, false, func(item value.Value, _ int, result value.Value) bool {
		if runtime.ToBoolean(result) {
			out = append(out, item)
		}
		return true
	}); failure.IsInvalid() {
		return failure
	}
	return value.ArrayOf(out)
}

func (*ArrayPrototype) Find(m *runtime.Machine, this, callback value.Value) value.Value {
	return arrayFind(m, this, callback, false, false)
}

func (*ArrayPrototype) FindIndex(m *runtime.Machine, this, callback value.Value) value.Value {
	return arrayFind(m, this, callback, false, true)
}

func (*ArrayPrototype) FindLast(m *runtime.Machine, this, callback value.Value) value.Value {
	return arrayFind(m, this, callback, true, false)
}

func (*ArrayPrototype) FindLastIndex(m *runtime.Machine, this, callback value.Value) value.Value {
	return arrayFind(m, this, callback, true, true)
}

func (*ArrayPrototype) Flat(m *runtime.Machine, this, depth value.Value) value.Value {
	return arrayFlat(m, this, depth)
}

// FlatMap là a.flatMap(f): kết quả của f là mảng thì trải ra một tầng.
func (*ArrayPrototype) FlatMap(m *runtime.Machine, this, callback value.Value) value.Value {
	if refused := refusesHoles(this, "flatMap"); refused.IsInvalid() {
		return refused
	}
	var out []value.Value
	defer m.LetGo(m.Keep(runtime.Kept{Items: &out}))
	holes := false
	if failure := each(m, this, callback, false, func(_ value.Value, _ int, result value.Value) bool {
		if holes = result.HasHoles(); holes {
			return false // flatMap bỏ lỗ của mảng hàm cho
		}
		if result.IsArray() {
			out = append(out, result.ReadItems()...)
		} else {
			out = append(out, result)
		}
		return true
	}); failure.IsInvalid() {
		return failure
	}
	if holes {
		return value.Error(runtime.HolesRefused("a.flatMap(…)"))
	}
	return value.ArrayOf(out)
}

func (*ArrayPrototype) ForEach(m *runtime.Machine, this, callback value.Value) value.Value {
	if refused := refusesHoles(this, "forEach"); refused.IsInvalid() {
		return refused
	}
	return each(m, this, callback, false, func(value.Value, int, value.Value) bool { return true })
}

func (*ArrayPrototype) Includes(m *runtime.Machine, this, search, from value.Value) value.Value {
	return searched(m, this, search, arrayIncludes(m, this, search, from), false)
}

func (*ArrayPrototype) IndexOf(m *runtime.Machine, this, search, from value.Value) value.Value {
	return searched(m, this, search, arrayIndexOf(m, this, search, from), false)
}

func (*ArrayPrototype) Join(m *runtime.Machine, this, separator value.Value) value.Value {
	return spend(m, uint64(this.Length())*joinItemUnits, arrayJoin(m, this, separator))
}

// LastIndexOf là a.lastIndexOf(x, from): all[0] là a; from có mặt (kể cả undefined, là 0) thì tìm ngược từ đó.
func (*ArrayPrototype) LastIndexOf(m *runtime.Machine, all ...value.Value) value.Value {
	this, search := all[0], argument(all, 1)
	return searched(m, this, search, arrayLastIndexOf(m, this, search, all[min(2, len(all)):]), true)
}

func (*ArrayPrototype) Map(m *runtime.Machine, this, callback value.Value) value.Value {
	if refused := refusesHoles(this, "map"); refused.IsInvalid() {
		return refused
	}
	out := make([]value.Value, this.Length())
	defer m.LetGo(m.Keep(runtime.Kept{Items: &out}))
	if failure := each(m, this, callback, false, func(_ value.Value, i int, result value.Value) bool {
		out[i] = result
		return true
	}); failure.IsInvalid() {
		return failure
	}
	return value.ArrayOf(out)
}

// Pop, Shift, Push, Unshift ghi length cả khi mảng rỗng hay không có gì để thêm, như JavaScript: trên một
// mảng đã đóng băng chúng luôn là lỗi (value.Splice, value.Push).
func (*ArrayPrototype) Pop(m *runtime.Machine, this value.Value) value.Value {
	removed := this.Splice(this.Length()-1, 1)
	if removed.IsInvalid() {
		return removed
	}
	return removed.Index(0)
}

// Push là a.push(…items): all[0] là a.
func (*ArrayPrototype) Push(m *runtime.Machine, all ...value.Value) value.Value {
	this, before := all[0], all[0].Length()
	if pushed := this.Push(all[1:]...); pushed.IsInvalid() {
		return pushed
	}
	return grown(m, this, before, value.Number(float64(this.Length())))
}

// Reduce là a.reduce(f, initial): all[0] là a; không có initial thì phần tử đầu là giá trị đầu.
func (*ArrayPrototype) Reduce(m *runtime.Machine, all ...value.Value) value.Value {
	return arrayReduce(m, all[0], all[1:], "reduce", false)
}

// ReduceRight là a.reduceRight(f, initial): all[0] là a.
func (*ArrayPrototype) ReduceRight(m *runtime.Machine, all ...value.Value) value.Value {
	return arrayReduce(m, all[0], all[1:], "reduceRight", true)
}

func (*ArrayPrototype) Reverse(m *runtime.Machine, this value.Value) value.Value {
	return spend(m, uint64(this.Length())*reverseItemUnits, arrayReverse(this))
}

func (*ArrayPrototype) Shift(m *runtime.Machine, this value.Value) value.Value {
	return items(m, this, this.Length(), arrayShift(this))
}

func (*ArrayPrototype) Slice(m *runtime.Machine, this, start, end value.Value) value.Value {
	return copied(m, arraySlice(m, this, start, end))
}

func (*ArrayPrototype) Some(m *runtime.Machine, this, callback value.Value) value.Value {
	if refused := refusesHoles(this, "some"); refused.IsInvalid() {
		return refused
	}
	found := false
	if failure := each(m, this, callback, false, func(_ value.Value, _ int, result value.Value) bool {
		found = runtime.ToBoolean(result)
		return !found
	}); failure.IsInvalid() {
		return failure
	}
	return value.Boolean(found)
}

func (*ArrayPrototype) Sort(m *runtime.Machine, this, compare value.Value) value.Value {
	return arraySort(m, this, compare, true)
}

// Splice là a.splice(start, deleteCount, …items): all[0] là a; vắng deleteCount thì gỡ tới cuối.
func (*ArrayPrototype) Splice(m *runtime.Machine, all ...value.Value) value.Value {
	this, before := all[0], all[0].Length()
	result := arraySplice(m, this, all[1:], true)
	if result.IsInvalid() {
		return result
	}
	return grown(m, this, before, spend(m, uint64(max(before, this.Length()))*itemUnits, result))
}

func (*ArrayPrototype) ToReversed(m *runtime.Machine, this value.Value) value.Value {
	return spend(m, uint64(this.Length())*reverseItemUnits, arrayToReversed(this))
}

func (*ArrayPrototype) ToSorted(m *runtime.Machine, this, compare value.Value) value.Value {
	return arraySort(m, this, compare, false)
}

// ToSpliced là a.toSpliced(start, deleteCount, …items): all[0] là a.
func (*ArrayPrototype) ToSpliced(m *runtime.Machine, all ...value.Value) value.Value {
	return copied(m, arraySplice(m, all[0], all[1:], false))
}

func (*ArrayPrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	return runtime.ToString(m, this)
}

// Unshift là a.unshift(…items): all[0] là a.
func (*ArrayPrototype) Unshift(m *runtime.Machine, all ...value.Value) value.Value {
	this, before := all[0], all[0].Length()
	if spliced := this.Splice(0, 0, all[1:]...); spliced.IsInvalid() {
		return spliced
	}
	result := spend(m, uint64(this.Length())*itemUnits, value.Number(float64(this.Length())))
	return grown(m, this, before, result)
}

func (*ArrayPrototype) With(m *runtime.Machine, this, index, item value.Value) value.Value {
	return copied(m, arrayWith(m, this, index, item))
}

// Cách làm của Array và ArrayPrototype (array.go). Dời từ core/runtime (array.go, constructors.go, phần mảng của work.go
// và holes.go; 18/12/2026). Lỗ: Array(n) dựng n lỗ của JavaScript; mảng Kitwork giữ undefined ở đó và mang dấu lỗ
// (value.WithHoles). Đọc một lỗ ra undefined như JavaScript, nên Array(n).fill(0), Array(n).join("-"),
// Array.from(Array(n), f), JSON của nó là của JavaScript. Chữ JavaScript bỏ qua lỗ thì cho kết quả khác trên
// undefined (Array(3).every(f) là true ở JavaScript, f chưa từng được gọi), nên là lỗi trên mảng còn dấu: map,
// forEach, filter, some, every, reduce, reduceRight, indexOf, lastIndexOf, flat, flatMap (refusesHoles), và
// hasOwnProperty (object.go). slice, concat, splice giữ dấu như JavaScript giữ lỗ; fill cả mảng gỡ nó.

// Năng lượng của chữ mảng, cùng thang với bảng giá của core/runtime/memory.go (một đơn vị là một lệnh thường, 3,3 ns).
const (
	// itemUnits là một phần tử so (indexOf, includes), dời hay ghi (fill, splice, shift): 1–4 ns; reverseItemUnits
	// một phần tử reverse đổi chỗ (12 ns).
	itemUnits        = 1
	reverseItemUnits = 4
	// copyItemUnits là một phần tử chép sang mảng mới (slice, concat, with, toSpliced: 9–13 ns cả cấp phát và quét
	// của GC).
	copyItemUnits = 3
	// joinItemUnits là một phần tử join viết (26–35 ns), flatItemUnits một phần tử flat viết (38 ns); một phần tử
	// Array.from đọc là runtime.FromItemUnits (máy đi qua một chuỗi cùng giá).
	joinItemUnits = 8
	flatItemUnits = 11
	// sortUnits là một phép so của thứ tự mặc định (đổi thành chữ rồi so: 20–40 ns), tính trước khi sort bắt đầu.
	sortUnits = 10
)

// maxArrayLength là số phần tử nhiều nhất một hàm có sẵn dựng một mảng từ một độ dài (Array.from({ length: n })):
// 2^24 phần tử là 384 MB giá trị. Quá nó là lỗi trước khi cấp phát; quá 2^32 − 1 là RangeError của chính JavaScript.
const maxArrayLength = 1 << 24

// items là result của một chữ dời hay ghi các phần tử của this (fill, copyWithin, shift): một itemUnits mỗi phần tử,
// trên độ dài lớn hơn của trước (before) và sau.
func items(m *runtime.Machine, this value.Value, before int, result value.Value) value.Value {
	return spend(m, uint64(max(before, this.Length()))*itemUnits, result)
}

// copied là result của một chữ chép sang mảng mới (slice, concat, with, toSpliced): copyItemUnits mỗi phần tử chép.
func copied(m *runtime.Machine, result value.Value) value.Value {
	return spend(m, uint64(result.Length())*copyItemUnits, result)
}

// searched là result của indexOf, includes, lastIndexOf: một itemUnits mỗi phần tử đã so, tới chỗ tìm thấy; một chuỗi
// dài tìm thì mỗi phép so đọc nó.
func searched(m *runtime.Machine, this, search, result value.Value, last bool) value.Value {
	if result.IsInvalid() {
		return result
	}
	n := uint64(this.Length())
	compared := n
	if at := result.Number(); result.IsNumber() && at >= 0 && at < float64(n) {
		if last {
			compared = n - uint64(at)
		} else {
			compared = uint64(at) + 1
		}
	}
	if search.IsString() && len(search.String()) >= runtime.SmallText {
		compared += compared * uint64(len(search.String())) / runtime.EqualBytesPerUnit
	}
	return spend(m, compared*itemUnits, result)
}

// grown là result, sau khi đếm phần this lớn thêm từ before phần tử (push, unshift, splice sửa tại chỗ: cửa struct
// chỉ đếm kết quả).
func grown(m *runtime.Machine, this value.Value, before int, result value.Value) value.Value {
	if result.IsInvalid() {
		return result
	}
	if n := this.Length(); n > before {
		if failure := m.Made(uint64(n-before) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
	}
	return result
}

// refusesHoles là lỗi của a.name(…) trên một mảng còn dấu lỗ, không gì khi không.
func refusesHoles(this value.Value, name string) value.Value {
	if this.HasHoles() {
		return value.Error(runtime.HolesRefused("a." + name + "(…)"))
	}
	return value.Value{}
}

// relative là đối số a đổi thành chỉ số tương đối kẹp vào 0..length; vắng (undefined) là whenAbsent.
func relative(m *runtime.Machine, a value.Value, length, whenAbsent int) (int, error) {
	if a.IsUndefined() {
		return whenAbsent, nil
	}
	n, err := integer(m, a)
	if err != nil {
		return 0, err
	}
	return relativeIndex(n, length), nil
}

// arrayConcat là a.concat(…items): một mảng trải các phần tử của nó ra, giá trị khác thêm nguyên. Lỗ của a và của
// mảng được trải giữ nguyên trong kết quả, như JavaScript: kết quả mang dấu lỗ.
func arrayConcat(m *runtime.Machine, this value.Value, arguments []value.Value) value.Value {
	total := this.Length()
	for _, item := range arguments {
		total += max(item.Length(), 1)
	}
	if failure := m.Room(uint64(total) * value.ItemBytes); failure.IsInvalid() {
		return failure
	}
	// một mảng đủ chỗ cho cả kết quả, mỗi mảng chép vào đúng một lần (26/11/2026: Items chép, rồi append chép lần nữa)
	items, holes := make([]value.Value, 0, total), this.HasHoles()
	items = append(items, this.ReadItems()...)
	for _, item := range arguments {
		if item.IsArray() {
			items = append(items, item.ReadItems()...)
			holes = holes || item.HasHoles()
		} else {
			items = append(items, item)
		}
	}
	if holes {
		return value.ArrayOf(items).WithHoles()
	}
	return value.ArrayOf(items)
}

// arrayCopyWithin là a.copyWithin(target, start, end): chép một khúc của mảng đè lên chính nó, đọc từ bản chép trước
// khi ghi nên hai khúc chồng nhau vẫn đúng.
func arrayCopyWithin(m *runtime.Machine, this, target, start, end value.Value) value.Value {
	length := this.Length()
	to, err := relative(m, target, length, 0)
	if err != nil {
		return value.Error(err)
	}
	from, err := relative(m, start, length, 0)
	if err != nil {
		return value.Error(err)
	}
	last, err := relative(m, end, length, length)
	if err != nil {
		return value.Error(err)
	}
	items := this.Items()
	for i := range min(last-from, length-to) {
		if written := this.SetIndex(to+i, items[from+i]); written.IsInvalid() {
			return written // mảng đã đóng băng: JavaScript ném ở lần ghi đầu
		}
	}
	return this
}

func arrayFill(m *runtime.Machine, this, item, startValue, endValue value.Value) value.Value {
	length := this.Length()
	start, err := relative(m, startValue, length, 0)
	if err != nil {
		return value.Error(err)
	}
	end, err := relative(m, endValue, length, length)
	if err != nil {
		return value.Error(err)
	}
	for i := start; i < end; i++ {
		if written := this.SetIndex(i, item); written.IsInvalid() {
			return written // mảng đã đóng băng; không chỗ nào để điền thì không ghi gì, như JavaScript
		}
	}
	if start == 0 && end == length {
		this.WithoutHoles() // điền kín, như Array(n).fill(x): không còn lỗ
	}
	return this
}

// each gọi f(phần tử, chỉ số, mảng) cho từng chỗ còn trong mảng, từ đầu (hay từ cuối), độ dài đọc một lần; f trả
// false để dừng. Lỗi của f, hay hàm gọi lại không phải hàm, là kết quả. Mỗi lời gọi tốn giá một lời gọi lại
// (Machine.Callback).
func each(m *runtime.Machine, this value.Value, callback value.Value, backward bool, f func(item value.Value, i int, result value.Value) bool) value.Value {
	if !callback.IsFunction() {
		return value.Error(notAFunction(callback))
	}
	length := this.Length()
	var buffer [3]value.Value // một mảng cho cả vòng: bên được gọi chép đối số, không giữ mảng
	for step := range length {
		i := step
		if backward {
			i = length - 1 - step
		}
		if i >= this.Length() {
			continue
		}
		item := this.Index(i)
		buffer[0], buffer[1], buffer[2] = item, value.Number(float64(i)), this
		result := m.Callback(callback, buffer[:]...)
		if result.IsInvalid() {
			return result
		}
		if !f(item, i, result) {
			break
		}
	}
	return value.Undefined()
}

// arrayFind là find, findIndex, findLast, findLastIndex: một chỗ đã mất khi mảng ngắn đi được đọc là undefined, không
// bỏ qua, như JavaScript.
func arrayFind(m *runtime.Machine, this, callback value.Value, backward, wantIndex bool) value.Value {
	if !callback.IsFunction() {
		return value.Error(notAFunction(callback))
	}
	length := this.Length()
	var buffer [3]value.Value
	for step := range length {
		i := step
		if backward {
			i = length - 1 - step
		}
		item := this.Index(i)
		buffer[0], buffer[1], buffer[2] = item, value.Number(float64(i)), this
		result := m.Callback(callback, buffer[:]...)
		if result.IsInvalid() {
			return result
		}
		if runtime.ToBoolean(result) {
			if wantIndex {
				return value.Number(float64(i))
			}
			return item
		}
	}
	if wantIndex {
		return value.Number(-1)
	}
	return value.Undefined()
}

// arrayReduce là reduce và reduceRight (name): không có giá trị đầu thì phần tử đầu (hay cuối) là giá trị đầu; mảng
// rỗng mà không có giá trị đầu là TypeError.
func arrayReduce(m *runtime.Machine, this value.Value, arguments []value.Value, name string, backward bool) value.Value {
	if refused := refusesHoles(this, name); refused.IsInvalid() {
		return refused
	}
	callback := argument(arguments, 0)
	if !callback.IsFunction() {
		return value.Error(notAFunction(callback))
	}
	length := this.Length()
	step := 0
	var accumulator value.Value
	if len(arguments) > 1 {
		accumulator = arguments[1]
	} else {
		if length == 0 {
			return value.TypeError("reduce of empty array with no initial value")
		}
		accumulator = this.Index(position(0, length, backward))
		step = 1
	}
	var buffer [4]value.Value
	for ; step < length; step++ {
		i := position(step, length, backward)
		if i >= this.Length() {
			continue
		}
		buffer[0], buffer[1], buffer[2], buffer[3] = accumulator, this.Index(i), value.Number(float64(i)), this
		accumulator = m.Callback(callback, buffer[:]...)
		if accumulator.IsInvalid() {
			return accumulator
		}
	}
	return accumulator
}

// position là chỗ của bước step khi đi qua length chỗ, từ đầu hay từ cuối.
func position(step, length int, backward bool) int {
	if backward {
		return length - 1 - step
	}
	return step
}

// arrayFlat là a.flat(depth): depth vắng là 1. Một mảng chứa chính nó trên đường đi xuống là RangeError, như JavaScript
// tràn ngăn xếp, không phải vòng lặp mãi. flatItemUnits mỗi phần tử viết.
func arrayFlat(m *runtime.Machine, this, depthValue value.Value) value.Value {
	if refused := refusesHoles(this, "flat"); refused.IsInvalid() {
		return refused
	}
	depth := 1.0
	if !depthValue.IsUndefined() {
		var err error
		if depth, err = integer(m, depthValue); err != nil {
			return value.Error(err)
		}
	}
	if hasHolesWithin(this, depth, nil) {
		return value.Error(runtime.HolesRefused("a.flat(…)")) // flat bỏ lỗ của mảng nó trải ra
	}
	g := runtime.NewGrower(m)
	out, failure := flatten(&g, nil, this, depth, nil)
	if failure.IsInvalid() {
		return failure
	}
	return spend(m, uint64(len(out))*flatItemUnits, value.ArrayOf(out))
}

// hasHolesWithin là trong các mảng flat trải ra (v, và mảng bên trong tới depth tầng) có một mảng mang dấu lỗ. Một
// mảng chứa chính nó thì dừng ở đó: flatten báo nó.
func hasHolesWithin(v value.Value, depth float64, path []value.Value) bool {
	for _, outer := range path {
		if outer.Identical(v) {
			return false
		}
	}
	if v.HasHoles() {
		return true
	}
	path = append(path, v)
	for i := range v.Length() {
		if item := v.Index(i); item.IsArray() && depth > 0 && hasHolesWithin(item, depth-1, path) {
			return true
		}
	}
	return false
}

// flatten thêm các phần tử của v (trải các mảng bên trong tới depth tầng) vào out, hỏi g chỗ khi out lớn dần (một mảng
// lặp lại một mảng lớn trải ra nhiều hơn nó giữ). Một mảng chứa chính nó là RangeError.
func flatten(g *runtime.Grower, out []value.Value, v value.Value, depth float64, path []value.Value) ([]value.Value, value.Value) {
	for _, outer := range path {
		if outer.Identical(v) {
			return nil, value.RangeError("maximum call stack size exceeded")
		}
	}
	path = append(path, v)
	for i := range v.Length() {
		item := v.Index(i)
		if item.IsArray() && depth > 0 {
			var failure value.Value
			if out, failure = flatten(g, out, item, depth-1, path); failure.IsInvalid() {
				return nil, failure
			}
			continue
		}
		out = append(out, item)
		if failure := g.Fits(uint64(len(out)) * value.ItemBytes); failure.IsInvalid() {
			return nil, failure
		}
	}
	return out, value.Value{}
}

// fromIndex là chỗ bắt đầu tìm của includes và indexOf: âm đếm từ cuối (kẹp ở 0); +Infinity là không tìm.
func fromIndex(m *runtime.Machine, from value.Value, length int) (int, bool, error) {
	n, err := integer(m, from)
	if err != nil {
		return 0, false, err
	}
	switch {
	case math.IsInf(n, 1):
		return 0, false, nil
	case n < 0:
		return max(0, int(math.Max(n+float64(length), 0))), true, nil
	}
	return int(math.Min(n, float64(length))), true, nil
}

// arrayIncludes là a.includes(x, from): so như SameValueZero (NaN thấy NaN). Mảng rỗng trả false trước khi đổi from.
func arrayIncludes(m *runtime.Machine, this, search, from value.Value) value.Value {
	length := this.Length()
	if length == 0 {
		return value.Boolean(false)
	}
	start, ok, err := fromIndex(m, from, length)
	if err != nil {
		return value.Error(err)
	}
	for i := start; ok && i < length; i++ {
		if sameValueZero(this.Index(i), search) {
			return value.Boolean(true)
		}
	}
	return value.Boolean(false)
}

// arrayIndexOf là a.indexOf(x, from): so như === (NaN không thấy NaN).
func arrayIndexOf(m *runtime.Machine, this, search, from value.Value) value.Value {
	if refused := refusesHoles(this, "indexOf"); refused.IsInvalid() {
		return refused
	}
	length := this.Length()
	if length == 0 {
		return value.Number(-1)
	}
	start, ok, err := fromIndex(m, from, length)
	if err != nil {
		return value.Error(err)
	}
	for i := start; ok && i < length; i++ {
		if runtime.StrictEquals(this.Index(i), search) {
			return value.Number(float64(i))
		}
	}
	return value.Number(-1)
}

// arrayLastIndexOf là a.lastIndexOf(x, from): from có mặt (rest không rỗng; kể cả undefined, là 0) thì tìm ngược từ
// đó, vắng thì từ cuối.
func arrayLastIndexOf(m *runtime.Machine, this, search value.Value, rest []value.Value) value.Value {
	if refused := refusesHoles(this, "lastIndexOf"); refused.IsInvalid() {
		return refused
	}
	length := this.Length()
	if length == 0 {
		return value.Number(-1)
	}
	n := float64(length - 1)
	if len(rest) > 0 {
		var err error
		if n, err = integer(m, rest[0]); err != nil {
			return value.Error(err)
		}
	}
	start := int(math.Min(n, float64(length-1)))
	if n < 0 {
		if n+float64(length) < 0 {
			return value.Number(-1)
		}
		start = int(n + float64(length))
	}
	for i := start; i >= 0; i-- {
		if runtime.StrictEquals(this.Index(i), search) {
			return value.Number(float64(i))
		}
	}
	return value.Number(-1)
}

func arrayJoin(m *runtime.Machine, this, separatorValue value.Value) value.Value {
	separator := ","
	if !separatorValue.IsUndefined() {
		var err error
		if separator, err = runtime.Text(m, separatorValue); err != nil {
			return value.Error(err)
		}
	}
	text, err := runtime.Join(m, this, separator)
	if err != nil {
		return value.Error(err)
	}
	return value.String(text)
}

func arrayShift(this value.Value) value.Value {
	removed := this.Splice(0, 1)
	if removed.IsInvalid() {
		return removed
	}
	return removed.Index(0)
}

// arrayReverse là a.reverse(): dưới hai phần tử thì không ghi gì, như JavaScript (một mảng đã đóng băng không lỗi).
func arrayReverse(this value.Value) value.Value {
	items := this.Items()
	if len(items) < 2 {
		return this
	}
	slices.Reverse(items)
	if written := this.Splice(0, len(items), items...); written.IsInvalid() {
		return written
	}
	return this
}

func arrayToReversed(this value.Value) value.Value {
	items := this.Items()
	slices.Reverse(items)
	return value.ArrayOf(items)
}

func arraySlice(m *runtime.Machine, this, startValue, endValue value.Value) value.Value {
	length := this.Length()
	start, err := relative(m, startValue, length, 0)
	if err != nil {
		return value.Error(err)
	}
	end, err := relative(m, endValue, length, length)
	if err != nil {
		return value.Error(err)
	}
	if start >= end {
		return value.Array()
	}
	sliced := value.ArrayOf(this.ItemsBetween(start, end))
	if this.HasHoles() {
		sliced.WithHoles() // slice giữ lỗ, như JavaScript
	}
	return sliced
}

// arraySplice là a.splice(start, deleteCount, …items) (inPlace) và a.toSpliced: vắng deleteCount thì gỡ tới cuối,
// không đối số nào thì không gỡ gì. splice trả các phần tử đã gỡ, toSpliced trả mảng mới.
func arraySplice(m *runtime.Machine, this value.Value, arguments []value.Value, inPlace bool) value.Value {
	length := this.Length()
	start, err := relative(m, argument(arguments, 0), length, 0)
	if err != nil {
		return value.Error(err)
	}
	count := 0
	switch len(arguments) {
	case 0:
	case 1:
		count = length - start
	default:
		n, err := integer(m, arguments[1])
		if err != nil {
			return value.Error(err)
		}
		count = int(math.Max(0, math.Min(n, float64(length-start))))
	}
	inserted := arguments[min(2, len(arguments)):]
	target := this
	if !inPlace {
		target = value.ArrayOf(this.Items())
	}
	removed := target.Splice(start, count, inserted...)
	switch {
	case removed.IsInvalid():
		return removed // mảng đã đóng băng
	case !inPlace:
		return target // toSpliced đọc lỗ ra undefined: mảng mới liền
	}
	if this.HasHoles() {
		removed.WithHoles() // thứ splice gỡ ra giữ lỗ, như JavaScript
	}
	return removed
}

// arrayWith là a.with(i, x): mảng mới, chỗ i (âm đếm từ cuối) là x; i ngoài mảng là RangeError.
func arrayWith(m *runtime.Machine, this, index, item value.Value) value.Value {
	n, err := integer(m, index)
	if err != nil {
		return value.Error(err)
	}
	length := float64(this.Length())
	if n < 0 {
		n += length
	}
	if n < 0 || n >= length {
		return value.RangeError("invalid index: %s", value.NumericOf(n).String())
	}
	out := value.ArrayOf(this.Items())
	out.SetIndex(int(n), item)
	return out
}

// arraySort là a.sort(compare) (inPlace) và a.toSorted: ổn định; undefined luôn ở cuối, không đưa vào compare; không
// có compare thì so chữ của từng phần tử theo đơn vị, và tốn trước n·⌈log₂ n⌉ phép so (sortUnits; với compare thì
// mỗi lời gọi tốn của nó). Kết quả của compare là NaN thì coi như 0. Lỗi (của compare, hay của toString riêng một
// phần tử) để mảng như cũ.
func arraySort(m *runtime.Machine, this, compare value.Value, inPlace bool) value.Value {
	if !compare.IsFunction() {
		if n := uint64(this.Length()); n >= 2 {
			if failure := m.Spend(n * uint64(bits.Len64(n)) * sortUnits); failure.IsInvalid() {
				return failure
			}
		}
	}
	if !compare.IsUndefined() && !compare.IsFunction() {
		return value.TypeError("the comparison function must be either a function or undefined")
	}
	items := this.Items()
	if len(items) < 2 {
		// không so gì, không ghi gì, như V8: [x].sort() không gọi toString của x, và không lỗi trên mảng đã đóng băng
		if inPlace {
			return this
		}
		return value.ArrayOf(items)
	}
	var defined, undefined []value.Value
	for _, item := range items {
		if item.IsUndefined() {
			undefined = append(undefined, item)
		} else {
			defined = append(defined, item)
		}
	}
	var failure value.Value
	if compare.IsUndefined() {
		type keyed struct {
			key  string
			item value.Value
		}
		keys := make([]keyed, len(defined))
		for i, item := range defined {
			key, err := runtime.Text(m, item)
			if err != nil {
				return value.Error(err)
			}
			keys[i] = keyed{key, item}
		}
		slices.SortStableFunc(keys, func(a, b keyed) int {
			order, _ := value.TextOf(a.key).Compare(value.TextOf(b.key))
			return order
		})
		for i := range keys {
			defined[i] = keys[i].item
		}
	} else {
		var buffer [2]value.Value
		slices.SortStableFunc(defined, func(a, b value.Value) int {
			if failure.IsInvalid() {
				return 0
			}
			buffer[0], buffer[1] = a, b
			result := m.Callback(compare, buffer[:]...)
			if result.IsInvalid() {
				failure = result
				return 0
			}
			n, err := runtime.NumberOf(m, result)
			switch {
			case err != nil:
				failure = value.Error(err)
			case n < 0:
				return -1
			case n > 0:
				return 1
			}
			return 0
		})
	}
	if failure.IsInvalid() {
		return failure
	}
	sorted := append(defined, undefined...)
	if !inPlace {
		return value.ArrayOf(sorted)
	}
	if written := this.Splice(0, len(items), sorted...); written.IsInvalid() {
		return written // mảng đã đóng băng: JavaScript ném dù thứ tự không đổi
	}
	return this
}

// arrayLength kiểm một độ dài sắp dựng.
func arrayLength(length float64) error {
	switch {
	case length > math.MaxUint32:
		return value.Errorf(value.RangeCode, "invalid array length")
	case length > maxArrayLength:
		return value.Errorf(value.RangeCode, "an array of %s items is more than the %d Kitwork makes at once", value.NumericOf(length).String(), maxArrayLength)
	}
	return nil
}
