package value

import (
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// Chỉ file này chạm vào bên trong một mảng. Bên ngoài dùng Length, Index, Items, Push, SetIndex, Splice, dấu lỗ
// (WithHoles, HasHoles), và Freeze, IsFrozen (freeze.go). Ba phép ghi ấy đủ cho mọi phương thức sửa mảng
// của JavaScript (pop, shift, sort, reverse, fill…); cả ba từ chối một mảng đã đóng băng.

// list là kiểu Go của mảng, thứ nó giữ sau con trỏ: chữ JavaScript của mảng là phương thức viết hoa của *list (dưới
// đây), bảng tên → chữ dựng từ chúng (wordsOf). Mọi bản chép của Value cùng trỏ tới nó, nên push vào một bản thấy ở mọi
// bản, và dấu cạnh các phần tử (holes, frozen) cũng vậy.
type list struct {
	items []Value
	// holes: Array(n) dựng mảng này và chưa có fill nào điền kín nó. Mảng JavaScript có lỗ ở đó; mảng Kitwork giữ
	// undefined (WithHoles). Như engine2 (19/11/2026).
	holes bool
	// frozen: Object.freeze, không thêm, sửa, gỡ phần tử nào nữa (freeze.go)
	frozen bool
	// shared: engine đóng băng nó vì mọi lượt chạy cùng đọc (FreezeShared); frozen cũng true
	shared bool
}

// Array là một mảng giữ bản chép của items: sửa items sau đó không sửa mảng.
func Array(items ...Value) Value {
	return Value{kind: _array_, data: &list{items: slices.Clone(items)}}
}

// ArrayOf là một mảng giữ chính items, không chép: cho một slice bên gọi vừa dựng và không dùng nữa (lệnh MAKE, kết
// quả của map, filter, split…), nơi Array chép một lần thừa. Một slice bên gọi còn giữ (đối số của một hàm có sẵn là
// một khúc ngăn xếp) phải qua Array.
func ArrayOf(items []Value) Value {
	return Value{kind: _array_, data: &list{items: items}}
}

// list là thứ mảng v giữ; nil khi v không phải mảng.
func (v Value) list() *list {
	if l, ok := v.data.(*list); ok && v.kind == _array_ {
		return l
	}
	return nil
}

// value là a làm một Value: cùng con trỏ, không cấp phát.
func (a *list) value() Value { return Value{kind: _array_, data: a} }

// Index là phần tử thứ i của mảng v; undefined ngoài mảng hay khi v không phải mảng.
func (v Value) Index(i int) Value {
	l := v.list()
	if l == nil || i < 0 || i >= len(l.items) {
		return Value{}
	}
	return l.items[i]
}

// Items là bản chép các phần tử của mảng v: sửa nó không sửa mảng. nil khi v không phải mảng.
func (v Value) Items() []Value {
	l := v.list()
	if l == nil {
		return nil
	}
	return slices.Clone(l.items)
}

// ReadItems là các phần tử của mảng v, chỉ để đọc, không chép (26/11/2026; như ReadKeys của object): cho code Go của
// engine chép chúng đi ngay, như append(out, v.ReadItems()...) của [...a], concat, flatMap, nơi Items chép một lần rồi
// append chép lần nữa. Bên gọi không ghi vào slice, không giữ nó sau lời gọi của mình, và không để mã của chương trình
// chạy giữa lúc lấy và lúc đọc: một push có thể cấp lại mảng, một phép gán ghi thẳng vào chính các ô này. Một phương
// thức Go nhận các phần tử làm đối số thì vẫn qua Items (struct.go): nó có thể giữ chúng. nil khi v không phải mảng.
func (v Value) ReadItems() []Value {
	l := v.list()
	if l == nil {
		return nil
	}
	return l.items
}

// List là các phần tử của v khi v là mảng, hay chính [v] khi v không phải mảng: cho một khoá của object cấu hình nhận
// một giá trị hay một mảng (listen: 8080 hay listen: [443, 80]).
func (v Value) List() []Value {
	if l := v.list(); l != nil {
		return slices.Clone(l.items)
	}
	return []Value{v}
}

// Push thêm items vào cuối mảng v rồi trả v; mọi bản chép của v thấy chúng. Lỗi khi v không phải mảng, và khi v đã
// đóng băng, kể cả khi không có gì để thêm (push() của JavaScript ghi length).
func (v Value) Push(items ...Value) Value {
	l := v.list()
	switch {
	case l == nil:
		return TypeError("cannot push to %s", v.Describe())
	case l.shared:
		return sharedArrayWrite()
	case l.frozen && len(items) > 0:
		return TypeError("cannot add property %q, object is not extensible", strconv.Itoa(len(l.items)))
	case l.frozen:
		return frozenLength()
	}
	l.items = append(l.items, items...)
	return v
}

// SetIndex đặt item vào chỗ i của mảng v rồi trả v; i bằng độ dài là thêm vào cuối. Một i xa hơn sẽ để lỗ ở giữa, mà
// mảng của Kitwork không có lỗ: lỗi, như i âm và khi v không phải mảng.
func (v Value) SetIndex(i int, item Value) Value {
	l := v.list()
	switch {
	case l == nil:
		return TypeError("cannot set index %d of %s", i, v.Describe())
	case i < 0 || i > len(l.items):
		return RangeError("index %d is outside an array of length %d", i, len(l.items))
	case l.shared:
		return sharedArrayWrite()
	case l.frozen && i == len(l.items):
		return TypeError("cannot add property %q, object is not extensible", strconv.Itoa(i))
	case l.frozen:
		return TypeError("cannot assign to read only property %q of a frozen array", strconv.Itoa(i))
	case i == len(l.items):
		l.items = append(l.items, item)
	default:
		l.items[i] = item
	}
	return v
}

// WithHoles đánh dấu mảng v (không rỗng) là mảng JavaScript có lỗ, như Array(n) của n > 0 dựng, rồi trả v. Mảng
// Kitwork giữ undefined ở đó, đọc ra như JavaScript đọc một lỗ (a[i], length, join, JSON, for…of, [...a],
// Array.from, find, includes); thứ JavaScript bỏ qua lỗ (map, forEach, filter, every, indexOf, Object.keys, { ...a }…)
// thì không bỏ qua undefined, nên core/global và core/runtime từ chối chúng trên mảng có dấu này. Dấu không gỡ khi một
// chỗ được ghi (a[i] = x): chỉ fill cả mảng gỡ nó. Một lời từ chối thừa còn hơn một kết quả khác
// JavaScript.
func (v Value) WithHoles() Value {
	if l := v.list(); l != nil && len(l.items) > 0 {
		l.holes = true
	}
	return v
}

// HasHoles là v là mảng mang dấu lỗ (WithHoles).
func (v Value) HasHoles() bool {
	l := v.list()
	return l != nil && l.holes
}

// Splice gỡ count phần tử từ chỗ start của mảng v, đặt items vào chỗ ấy, và trả một mảng mới các phần tử đã gỡ. start
// và count được kẹp vào trong mảng. Lỗi khi v không phải mảng, và khi v đã đóng băng, kể cả khi không gỡ hay đặt gì:
// pop, shift, unshift, splice của JavaScript ghi length, nên luôn ném trên một mảng đã đóng băng.
//
// Mảng còn dưới một phần ba chỗ của nó thì chép sang chỗ vừa đủ: Go giữ cả chỗ cũ, còn Holding chỉ đếm các phần tử, nên
// một mảng lớn đã rỗng từng giữ bộ nhớ mà trần không thấy (25/12/2026). Không cắt sớm hơn: append để sẵn chỗ gấp đôi,
// nên cắt từ một nửa thì một ngăn xếp nhỏ chép lại ở mỗi vòng push, pop.
func (v Value) Splice(start, count int, items ...Value) Value {
	l := v.list()
	switch {
	case l == nil:
		return TypeError("cannot splice %s", v.Describe())
	case l.shared:
		return sharedArrayWrite()
	case l.frozen && count == len(items) && count > 0:
		// thay đúng chừng ấy phần tử (reverse, sort): JavaScript ghi chỗ start, không ghi length
		return TypeError("cannot assign to read only property %q of a frozen array", strconv.Itoa(max(0, start)))
	case l.frozen:
		return frozenLength()
	}
	start = max(0, min(start, len(l.items)))
	count = max(0, min(count, len(l.items)-start))
	removed := slices.Clone(l.items[start : start+count])
	l.items = slices.Replace(l.items, start, start+count, items...)
	if cap(l.items) > roomKept && cap(l.items) > 3*len(l.items) {
		l.items = slices.Clone(l.items)
	}
	return Value{kind: _array_, data: &list{items: removed}}
}

// roomKept là chỗ một mảng nhỏ giữ lại dù rỗng: một ngăn xếp vài phần tử push rồi pop không cấp phát mỗi vòng.
const roomKept = 4

// frozenLength là lỗi của một phép ghi length lên mảng đã đóng băng.
func frozenLength() Value {
	return TypeError(`cannot assign to read only property "length" of a frozen array`)
}

// freezeArray đóng băng mảng v (freeze.go); đã đóng băng thì không ghi lại dấu.
func (v Value) freezeArray() {
	if l := v.list(); l != nil && !l.frozen {
		l.frozen = true
	}
}

// arrayFrozen là v là mảng đã đóng băng.
func (v Value) arrayFrozen() bool {
	l := v.list()
	return l != nil && l.frozen
}

// shareArray đánh dấu mảng v là dữ liệu dùng chung (FreezeShared) rồi thêm các phần tử của nó vào pending; đã dùng
// chung thì không ghi, không thêm gì.
func (v Value) shareArray(pending []Value) []Value {
	l := v.list()
	if l == nil || l.shared {
		return pending
	}
	l.frozen, l.shared = true, true
	return append(pending, l.items...)
}

// arrayShared là v là mảng dùng chung.
func (v Value) arrayShared() bool {
	l := v.list()
	return l != nil && l.shared
}

// sharedArrayWrite là lỗi của một phép ghi lên mảng dùng chung (sharedObjectWrite).
func sharedArrayWrite() Value {
	return TypeError("cannot change the array: it is shared by every run (made as the site booted) and only read; " +
		"change a copy, [...a]")
}

// HolesRefused là lỗi của written trên một mảng còn dấu lỗ (WithHoles): Object.keys, { ...a } (core/runtime), các chữ
// bỏ qua lỗ ở JavaScript (chữ của mảng dưới đây).
func HolesRefused(written string) error {
	return Errorf(TypeCode, "%s: the array Array(n) made still has holes, which JavaScript passes over here and a Kitwork "+
		"array does not have: fill it first, Array(n).fill(x), or write Array.from({ length: n }, (_, i) => …)", written)
}

// ---- chữ của mảng ----

// Đối số của một chữ đổi ở trong chữ (integerOf): object hay mảng là TypeError. Chữ thuần thì năng lượng tính ở cửa gọi
// theo bảng giá dưới đây (mỗi chữ một giá theo số phần tử; không nêu thì là giá của lệnh), byte theo kết quả và phần mảng lớn thêm (push,
// unshift, splice). Chữ nhận lượt chạy: gọi lại hàm (map, filter, reduce, sort…), hỏi chỗ trước khi dựng (concat, flat),
// hay đổi từng phần tử thành chữ (join).

// ArrayWords là chữ của mảng. Máy gọi chúng khi this là mảng.
var ArrayWords = wordsOf(Value.list, price{}, map[string]price{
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
})

const (
	// itemUnits là một phần tử so (indexOf, includes), dời hay ghi (fill, splice, shift): 1–4 ns; reverseItemUnits
	// một phần tử reverse đổi chỗ (12 ns).
	itemUnits        = 1
	reverseItemUnits = 4
)

// moved là giá của một chữ dời hay ghi các phần tử của this (fill, copyWithin, shift, unshift, splice): một itemUnits
// mỗi phần tử, trên độ dài lớn hơn của trước và sau.
func moved(all []Value, before int, _ Value) uint64 {
	return uint64(max(before, all[0].Len())) * itemUnits
}

// copied là giá của một chữ chép sang mảng mới (slice, with, toSpliced): CopyItemUnits mỗi phần tử chép.
func copied(_ []Value, _ int, result Value) uint64 { return uint64(result.Len()) * CopyItemUnits }

// reversed là giá của reverse, toReversed: reverseItemUnits mỗi phần tử.
func reversed(all []Value, _ int, _ Value) uint64 { return uint64(all[0].Len()) * reverseItemUnits }

// searched là giá của includes, indexOf (last false) và lastIndexOf: một itemUnits mỗi phần tử đã so, tới chỗ tìm
// thấy; một chuỗi dài tìm thì mỗi phép so đọc nó.
func searched(last bool) func([]Value, int, Value) uint64 {
	return func(all []Value, _ int, result Value) uint64 {
		n := uint64(all[0].Len())
		compared := n
		if at := result.Number(); result.IsNumber() && at >= 0 && at < float64(n) {
			if last {
				compared = n - uint64(at)
			} else {
				compared = uint64(at) + 1
			}
		}
		if len(all) > 1 && all[1].kind == _text_ && len(all[1].rawText()) >= SmallText {
			compared += compared * uint64(len(all[1].rawText())) / EqualBytesPerUnit
		}
		return compared * itemUnits
	}
}

// Push là a.push(…items): thêm vào cuối, trả độ dài mới (Value.Push của Go trả mảng).
func (a *list) Push(items ...Value) Value {
	if pushed := a.value().Push(items...); pushed.kind == _invalid_ {
		return pushed
	}
	return Number(float64(len(a.items)))
}

// Splice là a.splice(start, deleteCount, …items): trả các phần tử đã gỡ.
func (a *list) Splice(arguments ...Value) Value { return a.spliced("splice", arguments, true) }

// At là a.at(i): i âm đếm từ cuối; ngoài mảng là undefined.
func (a *list) At(arguments ...Value) Value {
	n := integerOf("at", argument(arguments, 0))
	if n.kind == _invalid_ {
		return n
	}
	i, length := n.Number(), float64(len(a.items))
	if i < 0 {
		i += length
	}
	if i < 0 || i >= length {
		return Value{}
	}
	return a.items[int(i)]
}

// Includes là a.includes(x, from): so như SameValueZero (NaN thấy NaN). Mảng rỗng trả false trước khi đổi from.
func (a *list) Includes(arguments ...Value) Value {
	length := len(a.items)
	if length == 0 {
		return Boolean(false)
	}
	start, ok, failure := searchStart("includes", argument(arguments, 1), length)
	if failure.kind == _invalid_ {
		return failure
	}
	search, items := argument(arguments, 0), a.items // không mã nào của chương trình chạy giữa chừng
	if ok && meetsTime(items[start:], search) {
		return Error(ErrTimesCompared)
	}
	for i := start; ok && i < length; i++ {
		if sameValueZero(items[i], search) {
			return Boolean(true)
		}
	}
	return Boolean(false)
}

// IndexOf là a.indexOf(x, from): so như === (NaN không thấy NaN).
func (a *list) IndexOf(arguments ...Value) Value {
	if refused := a.refusesHoles("indexOf"); refused.kind == _invalid_ {
		return refused
	}
	length := len(a.items)
	if length == 0 {
		return Number(-1)
	}
	start, ok, failure := searchStart("indexOf", argument(arguments, 1), length)
	if failure.kind == _invalid_ {
		return failure
	}
	search, items := argument(arguments, 0), a.items
	if ok && meetsTime(items[start:], search) {
		return Error(ErrTimesCompared)
	}
	for i := start; ok && i < length; i++ {
		if strictEquals(items[i], search) {
			return Number(float64(i))
		}
	}
	return Number(-1)
}

// LastIndexOf là a.lastIndexOf(x, from): from có mặt (kể cả undefined, là 0) thì tìm ngược từ đó, vắng thì từ cuối.
func (a *list) LastIndexOf(arguments ...Value) Value {
	if refused := a.refusesHoles("lastIndexOf"); refused.kind == _invalid_ {
		return refused
	}
	length := len(a.items)
	if length == 0 {
		return Number(-1)
	}
	n := float64(length - 1)
	if len(arguments) > 1 {
		from := integerOf("lastIndexOf", arguments[1])
		if from.kind == _invalid_ {
			return from
		}
		n = from.Number()
	}
	start := int(math.Min(n, float64(length-1)))
	if n < 0 {
		if n+float64(length) < 0 {
			return Number(-1)
		}
		start = int(n + float64(length))
	}
	search, items := argument(arguments, 0), a.items
	if meetsTime(items[:start+1], search) {
		return Error(ErrTimesCompared)
	}
	for i := start; i >= 0; i-- {
		if strictEquals(items[i], search) {
			return Number(float64(i))
		}
	}
	return Number(-1)
}

// Slice là a.slice(start, end): mảng mới, hai đầu tương đối (âm đếm từ cuối); giữ lỗ như JavaScript.
func (a *list) Slice(arguments ...Value) Value {
	length := len(a.items)
	start, failure := relativeArgument("slice", argument(arguments, 0), length, 0)
	if failure.kind == _invalid_ {
		return failure
	}
	end, failure := relativeArgument("slice", argument(arguments, 1), length, length)
	if failure.kind == _invalid_ {
		return failure
	}
	if start >= end {
		return Array()
	}
	sliced := ArrayOf(slices.Clone(a.items[start:end]))
	if a.holes {
		sliced.WithHoles()
	}
	return sliced
}

// With là a.with(i, x): mảng mới, chỗ i (âm đếm từ cuối) là x; i ngoài mảng là RangeError.
func (a *list) With(arguments ...Value) Value {
	index := integerOf("with", argument(arguments, 0))
	if index.kind == _invalid_ {
		return index
	}
	n, length := index.Number(), float64(len(a.items))
	if n < 0 {
		n += length
	}
	if n < 0 || n >= length {
		return RangeError("invalid index: %s", Number(n).NumberText())
	}
	items := slices.Clone(a.items)
	items[int(n)] = argument(arguments, 1)
	return ArrayOf(items)
}

// ToReversed là a.toReversed(): mảng mới, thứ tự ngược.
func (a *list) ToReversed(_ ...Value) Value {
	items := slices.Clone(a.items)
	slices.Reverse(items)
	return ArrayOf(items)
}

// ToSpliced là a.toSpliced(start, deleteCount, …items): mảng mới, như splice làm trên một bản chép.
func (a *list) ToSpliced(arguments ...Value) Value {
	return a.spliced("toSpliced", arguments, false)
}

// spliced là a.splice(start, deleteCount, …items) (inPlace) và a.toSpliced: vắng deleteCount thì gỡ tới cuối, không
// đối số nào thì không gỡ gì. splice trả các phần tử đã gỡ (giữ lỗ như JavaScript), toSpliced trả mảng mới (đọc lỗ ra
// undefined: mảng liền). Mảng đã đóng băng là lỗi (Splice).
func (a *list) spliced(word string, arguments []Value, inPlace bool) Value {
	length := len(a.items)
	start, failure := relativeArgument(word, argument(arguments, 0), length, 0)
	if failure.kind == _invalid_ {
		return failure
	}
	count := 0
	switch len(arguments) {
	case 0:
	case 1:
		count = length - start
	default:
		n := integerOf(word, arguments[1])
		if n.kind == _invalid_ {
			return n
		}
		count = int(math.Max(0, math.Min(n.Number(), float64(length-start))))
	}
	inserted := arguments[min(2, len(arguments)):]
	target := a.value()
	if !inPlace {
		target = ArrayOf(slices.Clone(a.items))
	}
	removed := target.Splice(start, count, inserted...)
	switch {
	case removed.kind == _invalid_:
		return removed
	case !inPlace:
		return target
	}
	if a.holes {
		removed.WithHoles()
	}
	return removed
}

// Fill là a.fill(x, start, end): ghi x vào [start, end) tại chỗ rồi trả a; điền kín cả mảng thì gỡ dấu lỗ. Mảng đã
// đóng băng là lỗi ở lần ghi đầu; không chỗ nào để điền thì không ghi gì, như JavaScript.
func (a *list) Fill(arguments ...Value) Value {
	length := len(a.items)
	start, failure := relativeArgument("fill", argument(arguments, 1), length, 0)
	if failure.kind == _invalid_ {
		return failure
	}
	end, failure := relativeArgument("fill", argument(arguments, 2), length, length)
	if failure.kind == _invalid_ {
		return failure
	}
	item := argument(arguments, 0)
	for i := start; i < end; i++ {
		if written := a.value().SetIndex(i, item); written.kind == _invalid_ {
			return written
		}
	}
	if start == 0 && end == length {
		a.holes = false
	}
	return a.value()
}

// CopyWithin là a.copyWithin(target, start, end): chép một khúc của mảng đè lên chính nó, đọc từ bản chép trước khi
// ghi nên hai khúc chồng nhau vẫn đúng.
func (a *list) CopyWithin(arguments ...Value) Value {
	length := len(a.items)
	to, failure := relativeArgument("copyWithin", argument(arguments, 0), length, 0)
	if failure.kind == _invalid_ {
		return failure
	}
	from, failure := relativeArgument("copyWithin", argument(arguments, 1), length, 0)
	if failure.kind == _invalid_ {
		return failure
	}
	last, failure := relativeArgument("copyWithin", argument(arguments, 2), length, length)
	if failure.kind == _invalid_ {
		return failure
	}
	items := slices.Clone(a.items)
	for i := range min(last-from, length-to) {
		if written := a.value().SetIndex(to+i, items[from+i]); written.kind == _invalid_ {
			return written
		}
	}
	return a.value()
}

// Reverse là a.reverse(): đảo tại chỗ rồi trả a; dưới hai phần tử thì không ghi gì, như JavaScript (một mảng đã đóng
// băng không lỗi).
func (a *list) Reverse(_ ...Value) Value {
	items := slices.Clone(a.items)
	if len(items) < 2 {
		return a.value()
	}
	slices.Reverse(items)
	if written := a.value().Splice(0, len(items), items...); written.kind == _invalid_ {
		return written
	}
	return a.value()
}

// Pop là a.pop(): gỡ phần tử cuối và trả nó; mảng rỗng là undefined. Pop, Shift, Unshift ghi length cả khi không có gì
// để gỡ hay thêm, như JavaScript: trên một mảng đã đóng băng chúng luôn là lỗi (Splice).
func (a *list) Pop(_ ...Value) Value {
	removed := a.value().Splice(len(a.items)-1, 1)
	if removed.kind == _invalid_ {
		return removed
	}
	return removed.Index(0)
}

// Shift là a.shift(): gỡ phần tử đầu và trả nó.
func (a *list) Shift(_ ...Value) Value {
	removed := a.value().Splice(0, 1)
	if removed.kind == _invalid_ {
		return removed
	}
	return removed.Index(0)
}

// Unshift là a.unshift(…items): thêm vào đầu, trả độ dài mới.
func (a *list) Unshift(items ...Value) Value {
	if spliced := a.value().Splice(0, 0, items...); spliced.kind == _invalid_ {
		return spliced
	}
	return Number(float64(len(a.items)))
}

// refusesHoles là lỗi của a.word(…) trên một mảng còn dấu lỗ, undefined khi không.
func (a *list) refusesHoles(word string) Value {
	if a.holes {
		return Error(HolesRefused("a." + word + "(…)"))
	}
	return Value{}
}

// searchStart là chỗ bắt đầu tìm của includes và indexOf trên mảng: âm đếm từ cuối (kẹp ở 0); +Infinity là không tìm
// (ok false). failure là lỗi khi có.
func searchStart(word string, from Value, length int) (start int, ok bool, failure Value) {
	n := integerOf(word, from)
	if n.kind == _invalid_ {
		return 0, false, n
	}
	switch x := n.Number(); {
	case math.IsInf(x, 1):
		return 0, false, Value{}
	case x < 0:
		return max(0, int(math.Max(x+float64(length), 0))), true, Value{}
	default:
		return int(math.Min(x, float64(length))), true, Value{}
	}
}

// relativeArgument là đối số a đổi thành chỉ số tương đối kẹp vào 0..length (relativeUnits); vắng (undefined) là
// absent. failure là lỗi khi có.
func relativeArgument(word string, a Value, length, absent int) (int, Value) {
	if a.kind == _undefined_ {
		return absent, Value{}
	}
	n := integerOf(word, a)
	if n.kind == _invalid_ {
		return 0, n
	}
	return relativeUnits(n.Number(), length), Value{}
}

// meetsTime là tìm một thời điểm trong items mà items có một thời điểm: hai cái không so được (ErrTimesCompared).
func meetsTime(items []Value, search Value) bool {
	return search.kind == _datetime_ && slices.ContainsFunc(items, Value.IsTime)
}

// strictEquals là a === b: số so như số (NaN khác NaN, 0 bằng -0), loại khác như Identical.
func strictEquals(a, b Value) bool {
	if a.kind == _number_ && b.kind == _number_ {
		return math.Float64frombits(a.number) == math.Float64frombits(b.number)
	}
	return a.Identical(b)
}

// sameValueZero là a và b bằng nhau như includes so: như === nhưng NaN bằng NaN.
func sameValueZero(a, b Value) bool {
	if a.kind == _number_ && b.kind == _number_ {
		x, y := math.Float64frombits(a.number), math.Float64frombits(b.number)
		return x == y || x != x && y != y
	}
	return a.Identical(b)
}

// ---- chữ gọi lại hàm của chương trình ----

// Chữ của mảng gọi lại một hàm của chương trình: run là lượt chạy đang gọi. Hàm gọi lại nhận (phần tử, chỉ số, mảng); độ dài đọc một lần lúc bắt đầu, như JavaScript.
// Mỗi lời gọi lại tốn giá của nó (Execution.Callback); phần tử chữ đang dựng thì máy thấy khi hàm gọi lại chạy (Execution.Keep).
// Hàm gọi lại không phải hàm là TypeError, cả trên mảng rỗng; chữ bỏ qua lỗ ở JavaScript từ chối mảng còn dấu lỗ.

// Every là a.every(f): f đúng với mọi phần tử; dừng ở phần tử đầu tiên sai.
func (a *list) Every(run *Execution, arguments ...Value) Value {
	callback := argument(arguments, 0)
	if failure := a.calling("every", true, callback); failure.kind == _invalid_ {
		return failure
	}
	all := true
	if failure := a.each(run, callback, func(_ Value, _ int, result Value) bool {
		all = result.Truthy()
		return all
	}); failure.kind == _invalid_ {
		return failure
	}
	return Boolean(all)
}

// Some là a.some(f): f đúng với một phần tử; dừng ở phần tử đầu tiên đúng.
func (a *list) Some(run *Execution, arguments ...Value) Value {
	callback := argument(arguments, 0)
	if failure := a.calling("some", true, callback); failure.kind == _invalid_ {
		return failure
	}
	found := false
	if failure := a.each(run, callback, func(_ Value, _ int, result Value) bool {
		found = result.Truthy()
		return !found
	}); failure.kind == _invalid_ {
		return failure
	}
	return Boolean(found)
}

// Filter là a.filter(f): mảng mới các phần tử f đúng.
func (a *list) Filter(run *Execution, arguments ...Value) Value {
	callback := argument(arguments, 0)
	if failure := a.calling("filter", true, callback); failure.kind == _invalid_ {
		return failure
	}
	var out []Value // chỉ các phần tử của a: không cần Keep, a giữ chúng
	if failure := a.each(run, callback, func(item Value, _ int, result Value) bool {
		if result.Truthy() {
			out = append(out, item)
		}
		return true
	}); failure.kind == _invalid_ {
		return failure
	}
	return ArrayOf(out)
}

// Find là a.find(f): phần tử đầu tiên f đúng, undefined khi không có.
func (a *list) Find(run *Execution, arguments ...Value) Value {
	return a.found(run, "find", argument(arguments, 0), false, false)
}

// FindIndex là a.findIndex(f): chỉ số của phần tử đầu tiên f đúng, -1 khi không có.
func (a *list) FindIndex(run *Execution, arguments ...Value) Value {
	return a.found(run, "findIndex", argument(arguments, 0), false, true)
}

// FindLast là a.findLast(f): như find, đi từ cuối.
func (a *list) FindLast(run *Execution, arguments ...Value) Value {
	return a.found(run, "findLast", argument(arguments, 0), true, false)
}

// FindLastIndex là a.findLastIndex(f): như findIndex, đi từ cuối.
func (a *list) FindLastIndex(run *Execution, arguments ...Value) Value {
	return a.found(run, "findLastIndex", argument(arguments, 0), true, true)
}

// ForEach là a.forEach(f): gọi f cho từng phần tử, trả undefined.
func (a *list) ForEach(run *Execution, arguments ...Value) Value {
	callback := argument(arguments, 0)
	if failure := a.calling("forEach", true, callback); failure.kind == _invalid_ {
		return failure
	}
	return a.each(run, callback, func(Value, int, Value) bool { return true })
}

// Map là a.map(f): mảng mới các kết quả của f. Máy thấy các kết quả đã làm khi f chạy (Keep).
func (a *list) Map(run *Execution, arguments ...Value) Value {
	callback := argument(arguments, 0)
	if failure := a.calling("map", true, callback); failure.kind == _invalid_ {
		return failure
	}
	out := make([]Value, len(a.items))
	defer run.LetGo(run.Keep(Kept{Items: &out}))
	if failure := a.each(run, callback, func(_ Value, i int, result Value) bool {
		out[i] = result
		return true
	}); failure.kind == _invalid_ {
		return failure
	}
	return ArrayOf(out)
}

// FlatMap là a.flatMap(f): kết quả của f là mảng thì trải ra một tầng; mảng còn dấu lỗ f cho là lỗi.
func (a *list) FlatMap(run *Execution, arguments ...Value) Value {
	callback := argument(arguments, 0)
	if failure := a.calling("flatMap", true, callback); failure.kind == _invalid_ {
		return failure
	}
	var out []Value
	defer run.LetGo(run.Keep(Kept{Items: &out}))
	holes := false
	if failure := a.each(run, callback, func(_ Value, _ int, result Value) bool {
		if holes = result.HasHoles(); holes {
			return false
		}
		if result.kind == _array_ {
			out = append(out, result.ReadItems()...)
		} else {
			out = append(out, result)
		}
		return true
	}); failure.kind == _invalid_ {
		return failure
	}
	if holes {
		return Error(HolesRefused("a.flatMap(…)"))
	}
	return ArrayOf(out)
}

// Reduce là a.reduce(f, initial): không có initial thì phần tử đầu là giá trị đầu; mảng rỗng mà không có initial là
// TypeError.
func (a *list) Reduce(run *Execution, arguments ...Value) Value {
	return a.reduced(run, "reduce", arguments, false)
}

// ReduceRight là a.reduceRight(f, initial): như reduce, đi từ cuối.
func (a *list) ReduceRight(run *Execution, arguments ...Value) Value {
	return a.reduced(run, "reduceRight", arguments, true)
}

// calling kiểm một chữ gọi lại trước khi nó làm: mảng không còn dấu lỗ khi chữ từ chối lỗ (holes), và hàm gọi lại là hàm
// (cả trên mảng rỗng).
func (a *list) calling(word string, holes bool, callback Value) Value {
	if holes {
		if refused := a.refusesHoles(word); refused.kind == _invalid_ {
			return refused
		}
	}
	if callback.kind != _function_ {
		return TypeError("%s is not a function", callback.Describe())
	}
	return Value{}
}

// each gọi f(phần tử, chỉ số, kết quả của hàm gọi lại) cho từng chỗ còn trong mảng, từ đầu, độ dài đọc một lần; f
// trả false để dừng. Lỗi của hàm gọi lại là kết quả.
func (a *list) each(run *Execution, callback Value, f func(item Value, i int, result Value) bool) Value {
	length := len(a.items)
	for i := range length {
		if i >= len(a.items) {
			break // mảng ngắn đi khi hàm gọi lại chạy: các chỗ sau cũng đã mất
		}
		item := a.value().Index(i)
		result := run.Callback(callback, item, Number(float64(i)), a.value())
		if result.kind == _invalid_ {
			return result
		}
		if !f(item, i, result) {
			break
		}
	}
	return Value{}
}

// found là find, findIndex, findLast, findLastIndex: một chỗ đã mất khi mảng ngắn đi được đọc là undefined, không bỏ
// qua, như JavaScript.
func (a *list) found(run *Execution, word string, callback Value, backward, wantIndex bool) Value {
	if failure := a.calling(word, false, callback); failure.kind == _invalid_ {
		return failure
	}
	length := len(a.items)
	for step := range length {
		i := position(step, length, backward)
		item := a.value().Index(i)
		result := run.Callback(callback, item, Number(float64(i)), a.value())
		if result.kind == _invalid_ {
			return result
		}
		if result.Truthy() {
			if wantIndex {
				return Number(float64(i))
			}
			return item
		}
	}
	if wantIndex {
		return Number(-1)
	}
	return Value{}
}

// reduced là reduce và reduceRight.
func (a *list) reduced(run *Execution, word string, arguments []Value, backward bool) Value {
	callback := argument(arguments, 0)
	if failure := a.calling(word, true, callback); failure.kind == _invalid_ {
		return failure
	}
	length := len(a.items)
	step := 0
	var accumulator Value
	if len(arguments) > 1 {
		accumulator = arguments[1]
	} else {
		if length == 0 {
			return TypeError("reduce of empty array with no initial value")
		}
		accumulator = a.value().Index(position(0, length, backward))
		step = 1
	}
	for ; step < length; step++ {
		i := position(step, length, backward)
		if i >= len(a.items) {
			continue
		}
		accumulator = run.Callback(callback, accumulator, a.value().Index(i), Number(float64(i)), a.value())
		if accumulator.kind == _invalid_ {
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

// ---- sort, join, concat, flat ----

// Năng lượng của chúng, cùng thang với bảng giá của core/runtime/memory.go (một đơn vị là một lệnh thường, 3,3 ns).
const (
	// joinItemUnits là một phần tử join viết (26–35 ns), flatItemUnits một phần tử flat viết (38 ns).
	joinItemUnits = 8
	flatItemUnits = 11
	// sortUnits là một phép so của thứ tự mặc định (đổi thành chữ rồi so: 20–40 ns), tính trước khi sort bắt đầu.
	sortUnits = 10
	// CopyItemUnits là một phần tử chép sang mảng mới (concat ở đây; slice, with, toSpliced ở cửa gọi của core/runtime:
	// 9–13 ns cả cấp phát và quét của GC).
	CopyItemUnits = 3
)

// Sort là a.sort(compare): sửa tại chỗ, nên mọi bản chép của mảng thấy; trả chính a.
func (a *list) Sort(run *Execution, arguments ...Value) Value {
	return a.sorted(run, argument(arguments, 0), true)
}

// ToSorted là a.toSorted(compare): như sort, trả mảng mới.
func (a *list) ToSorted(run *Execution, arguments ...Value) Value {
	return a.sorted(run, argument(arguments, 0), false)
}

// sorted là a.sort(compare) (inPlace) và a.toSorted: ổn định; undefined luôn ở cuối, không đưa vào compare; không
// có compare thì so chữ của từng phần tử theo đơn vị, và tốn trước n·⌈log₂ n⌉ phép so (sortUnits; với compare thì
// mỗi lời gọi tốn của nó). Kết quả của compare là NaN thì coi như 0. Lỗi (của compare, hay của toString riêng một
// phần tử) để mảng như cũ.
func (a *list) sorted(run *Execution, compare Value, inPlace bool) Value {
	if compare.kind != _function_ {
		if n := uint64(len(a.items)); n >= 2 {
			if failure := run.Spend(n * uint64(bits.Len64(n)) * sortUnits); failure.kind == _invalid_ {
				return failure
			}
		}
	}
	if compare.kind != _undefined_ && compare.kind != _function_ {
		return TypeError("the comparison function must be either a function or undefined")
	}
	items := slices.Clone(a.items)
	if len(items) < 2 {
		// không so gì, không ghi gì, như V8: [x].sort() không gọi toString của x, và không lỗi trên mảng đã đóng băng
		if inPlace {
			return a.value()
		}
		return ArrayOf(items)
	}
	var defined, undefined []Value
	for _, item := range items {
		if item.kind == _undefined_ {
			undefined = append(undefined, item)
		} else {
			defined = append(defined, item)
		}
	}
	var failure Value
	if compare.kind == _undefined_ {
		failure = sortByText(run, defined)
	} else {
		slices.SortStableFunc(defined, func(a, b Value) int {
			if failure.kind == _invalid_ {
				return 0
			}
			result := run.Callback(compare, a, b)
			if result.kind == _invalid_ {
				failure = result
				return 0
			}
			n, err := run.NumberOf(result)
			switch {
			case err != nil:
				failure = Error(err)
			case n < 0:
				return -1
			case n > 0:
				return 1
			}
			return 0
		})
	}
	if failure.kind == _invalid_ {
		return failure
	}
	sorted := append(defined, undefined...)
	if !inPlace {
		return ArrayOf(sorted)
	}
	if written := a.value().Splice(0, len(items), sorted...); written.kind == _invalid_ {
		return written // mảng đã đóng băng: JavaScript ném dù thứ tự không đổi
	}
	return a.value()
}

// sortByText xếp items theo chữ của từng phần tử (thứ tự mặc định của sort); lỗi của một toString riêng thì trả nó.
func sortByText(run *Execution, items []Value) Value {
	type keyed struct {
		key  string
		item Value
	}
	keys := make([]keyed, len(items))
	for i, item := range items {
		key, err := run.TextOf(item)
		if err != nil {
			return Error(err)
		}
		keys[i] = keyed{key, item}
	}
	slices.SortStableFunc(keys, func(a, b keyed) int {
		order, _ := String(a.key).Compare(String(b.key))
		return order
	})
	for i := range keys {
		items[i] = keys[i].item
	}
	return Value{}
}

// Join là a.join(separator): chữ của từng phần tử, null và undefined là ""; separator vắng là dấu phẩy.
func (a *list) Join(run *Execution, arguments ...Value) Value {
	separator := String(",")
	if given := argument(arguments, 0); given.kind != _undefined_ {
		if separator = textOf("join", given); separator.kind == _invalid_ {
			return separator
		}
	}
	text, err := run.joined(a, separator.rawText(), nil)
	if err != nil {
		return Error(err)
	}
	return String(text)
}

// ToString là a.toString(): như a.join().
func (a *list) ToString(run *Execution, _ ...Value) Value {
	text, err := run.TextOf(a.value())
	if err != nil {
		return Error(err)
	}
	return String(text)
}

// joined là các phần tử của mảng a, mỗi cái thành chữ (undefined và null là ""), nối bằng separator: join, và chữ của
// một mảng (String(a), `${a}`). seen là các mảng đang được nối ở trên: một mảng chứa chính nó là "" ở chỗ ấy, như V8,
// không phải vòng lặp mãi.
func (e *Execution) joined(a *list, separator string, seen []*list) (string, error) {
	if slices.Contains(seen, a) {
		return "", nil
	}
	if failure := e.Enter(len(seen)); failure.kind == _invalid_ {
		return "", failure.Error()
	}
	defer e.Leave()
	if failure := e.Spend(uint64(len(a.items)) * joinItemUnits); failure.kind == _invalid_ {
		return "", failure.Error()
	}
	seen = append(seen, a)
	var b strings.Builder
	g := Grower{run: e}
	for i := range len(a.items) {
		if i > 0 {
			b.WriteString(separator)
		}
		var piece string
		var err error
		switch item := a.value().Index(i); item.kind {
		case _undefined_, _null_:
		case _array_:
			if piece, err = e.joined(item.list(), ",", seen); err == nil {
				err = e.Spend(TextReading(len(piece), true)).Error() // chép một lần nữa ở mỗi tầng
			}
		default:
			piece, err = e.TextOf(item)
		}
		if err != nil {
			return "", err
		}
		if b.Len()+len(piece) > MaxStringLength {
			return "", TooLong().Error()
		}
		if failure := g.Fits(uint64(b.Len() + len(separator) + len(piece))); failure.kind == _invalid_ {
			return "", failure.Error()
		}
		b.WriteString(piece)
	}
	return mergeSurrogates(b.String()), nil
}

// Concat là a.concat(…items): một mảng trải các phần tử của nó ra, giá trị khác thêm nguyên. Lỗ của a và của
// mảng được trải giữ nguyên trong kết quả, như JavaScript: kết quả mang dấu lỗ.
func (a *list) Concat(run *Execution, arguments ...Value) Value {
	total := len(a.items)
	for _, item := range arguments {
		total += max(item.Len(), 1)
	}
	if failure := run.Room(uint64(total) * ItemBytes); failure.kind == _invalid_ {
		return failure
	}
	// một mảng đủ chỗ cho cả kết quả, mỗi mảng chép vào đúng một lần (26/11/2026: Items chép, rồi append chép lần nữa)
	items, holes := make([]Value, 0, total), a.holes
	items = append(items, a.items...)
	for _, item := range arguments {
		if item.kind == _array_ {
			items = append(items, item.ReadItems()...)
			holes = holes || item.HasHoles()
		} else {
			items = append(items, item)
		}
	}
	result := ArrayOf(items)
	if holes {
		result = result.WithHoles()
	}
	return run.spent(uint64(len(items))*CopyItemUnits, result)
}

// Flat là a.flat(depth): depth vắng là 1. Một mảng chứa chính nó trên đường đi xuống là RangeError, như JavaScript
// tràn ngăn xếp, không phải vòng lặp mãi. flatItemUnits mỗi phần tử viết.
func (a *list) Flat(run *Execution, arguments ...Value) Value {
	if refused := a.refusesHoles("flat"); refused.kind == _invalid_ {
		return refused
	}
	depth := 1.0
	if given := argument(arguments, 0); given.kind != _undefined_ {
		n := run.integer("flat", given)
		if n.kind == _invalid_ {
			return n
		}
		depth = n.Number()
	}
	g := NewGrower(run)
	out, failure := flatten(&g, nil, a, depth)
	if failure.kind == _invalid_ {
		return failure
	}
	return ArrayOf(out)
}

// flatten thêm các phần tử của a (trải các mảng bên trong tới depth tầng) vào out, hỏi g chỗ khi out lớn dần (một mảng
// lặp lại một mảng lớn trải ra nhiều hơn nó giữ). Một mảng chứa chính nó đi tới MaxDepth, và là RangeError ở đó.
func flatten(g *Grower, out []Value, a *list, depth float64) ([]Value, Value) {
	if a.holes {
		return nil, Error(HolesRefused("a.flat(…)")) // flat bỏ lỗ của mảng nó trải ra
	}
	if failure := g.run.Enter(0); failure.kind == _invalid_ {
		return nil, failure
	}
	defer g.run.Leave()
	if failure := g.run.Spend(uint64(len(a.items)) * flatItemUnits); failure.kind == _invalid_ {
		return nil, failure
	}
	for _, item := range a.items {
		if item.kind == _array_ && depth > 0 {
			var failure Value
			if out, failure = flatten(g, out, item.list(), depth-1); failure.kind == _invalid_ {
				return nil, failure
			}
			continue
		}
		out = append(out, item)
		if failure := g.Fits(uint64(len(out)) * ItemBytes); failure.kind == _invalid_ {
			return nil, failure
		}
	}
	return out, Value{}
}
