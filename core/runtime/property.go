package runtime

import (
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Đọc và ghi thuộc tính của JavaScript: v.key, v[key], v.key = x. Struct của engine đọc qua Member (invoke.go).

// Get là v[key] trên máy run: khoá của v như own đọc, rồi một phương thức đọc như một giá trị ("a".toUpperCase không
// gọi) là một hàm gọi lại nó trên v, như JavaScript cho một hàm (chữ của một loại là của máy: Prototypes). Khoá không
// có là undefined; đọc trên undefined hay null là TypeError.
func Get(run *Machine, v value.Value, key string) value.Value {
	if item, found := own(v, key); found {
		return item
	}
	if HasMethod(run, v, key) {
		return value.Function(&Native{name: key, run: func(run *Machine, arguments []value.Value) value.Value {
			return Invoke(run, v, key, arguments)
		}})
	}
	return value.Undefined()
}

// own là khoá của v không cần máy: khoá riêng của object; "length" và chỉ số của mảng và chuỗi (chỉ số của chuỗi là
// một đơn vị UTF-16, như JavaScript); khoá của một tên toàn cục (Math.PI) và khoá tĩnh (Number.MAX_SAFE_INTEGER).
// found true cả khi v là lỗi (lỗi ấy) hay null, undefined (TypeError).
func own(v value.Value, key string) (value.Value, bool) {
	switch {
	case v.IsInvalid():
		return v, true
	case v.IsNullish():
		return value.TypeError("cannot read properties of %s (reading %q)", v.Describe(), key), true
	}
	if library, ok := libraryOf(v); ok { // Number.isInteger, Number.MAX_SAFE_INTEGER
		if item, found := libraryMember(library, key); found {
			return item, true
		}
	}
	switch {
	case v.IsObject():
		if item, found := v.Get(key); found {
			return item, true
		}
	case v.IsArray():
		if key == "length" {
			return value.Number(float64(v.Length())), true
		}
		if i, ok := arrayIndex(key); ok {
			if i < v.Length() {
				return v.Index(i), true
			}
			return value.Undefined(), true
		}
	case v.IsString():
		s := v.String()
		if key == "length" {
			return value.Number(float64(value.UnitLength(s))), true
		}
		if i, ok := arrayIndex(key); ok {
			t := remember(s)
			if unit, found := t.UnitAt(i); found {
				return value.String(value.UnitString(unit)), true
			}
			return value.Undefined(), true
		}
	}
	return value.Value{}, false
}

// set là v[key] = item: một khoá của object; một chỉ số đã có của mảng. Object hay mảng đã đóng băng, hay dùng chung
// từ lúc boot, từ chối như value từ chối. Ghi lên một chuỗi, một số, một tên toàn cục, undefined, null là TypeError,
// như JavaScript trong một module (luôn strict). Đổi length của mảng chưa có.
func set(v value.Value, key string, item value.Value) value.Value {
	switch {
	case v.IsInvalid():
		return v
	case item.IsInvalid():
		return item
	case v.IsNullish():
		return value.TypeError("cannot set properties of %s (setting %q)", v.Describe(), key)
	case v.IsObject():
		return v.Set(key, item)
	case v.IsArray():
		if key == "length" {
			return value.TypeError("cannot set the length of an array: write a.splice(n) to shorten it")
		}
		if i, ok := arrayIndex(key); ok {
			if i == v.Length() {
				return v.Push(item)
			}
			return v.SetIndex(i, item)
		}
		return value.TypeError("cannot set property %q of an array: an array holds items by index", key)
	}
	return value.TypeError("cannot create property %q on %s", key, v.Describe())
}

// arrayIndex là key viết như một chỉ số của mảng: "0", "12", không số 0 đứng đầu, không dấu, nhỏ hơn 2^31.
func arrayIndex(key string) (int, bool) {
	if key == "" || len(key) > 10 || (len(key) > 1 && key[0] == '0') {
		return 0, false
	}
	n := 0 // không qua strconv: ParseUint cấp một lỗi cho mỗi khoá không phải số
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	if n >= 1<<31 {
		return 0, false
	}
	return n, true
}

// HasOwn là v có khoá riêng key không: khoá của object; chỉ số và "length" của mảng và chuỗi; khoá của một tên toàn
// cục (Object.hasOwn(Math, "PI")).
func HasOwn(v value.Value, key string) bool {
	switch {
	case v.IsObject():
		_, found := v.Get(key)
		return found
	case v.IsArray():
		return key == "length" || isIndexBelow(key, v.Length())
	case v.IsString():
		return key == "length" || isIndexBelow(key, value.UnitLength(v.String()))
	}
	if library, ok := libraryOf(v); ok {
		if has, _ := libraryHas(library, key); has {
			return true
		}
	}
	if v.IsStruct() { // Math.PI, Math.max: khoá và chữ của một struct là của riêng nó
		words := value.WordsOfValue(v)
		_, isKey := words.Key(key)
		_, isWord := words.Word(key)
		return isKey || isWord
	}
	return false
}

// isIndexBelow là key viết đúng một chỉ số từ 0 tới dưới length ("01" không phải).
func isIndexBelow(key string, length int) bool {
	if key == "" || len(key) > 10 || (key[0] == '0' && len(key) > 1) {
		return false
	}
	n := 0
	for i := 0; i < len(key); i++ {
		if key[i] < '0' || key[i] > '9' {
			return false
		}
		n = n*10 + int(key[i]-'0')
	}
	return n < length
}

// Phần ngôn ngữ của Object: khoá riêng của một giá trị (OwnEntries), { ...source } (Spread), các ký tự của một chuỗi.
// Các tên tĩnh (Object.keys, assign, groupBy…) nằm ở core/global (17/12/2026). Khoá riêng của một mảng và một chuỗi là
// các chỉ số của nó (một chuỗi tính theo đơn vị UTF-16, như "😀" có hai); loại khác (số, thời điểm, hàm…) không có khoá.

// ErrNullishObject là TypeError của JavaScript khi một hàm của Object cần một object và nhận null hay undefined.
var ErrNullishObject = value.Errorf(value.TypeCode, "cannot convert undefined or null to object")

// OwnEntries là các khoá riêng của v và giá trị của chúng, như Object.keys, values, entries đi qua: khoá của một object
// theo thứ tự của nó; chỉ số của một mảng; chỉ số của một chuỗi, mỗi đơn vị UTF-16 là một chuỗi; không có gì cho loại
// khác. null và undefined là lỗi, như JavaScript; một struct của engine cũng vậy: nó không phải dữ liệu.
func OwnEntries(run *Machine, v value.Value) ([]string, []value.Value, error) {
	switch {
	case v.HasHoles():
		return nil, nil, HolesRefused("Object.keys(a), values, entries, assign") // lỗ không phải khoá của JavaScript
	case v.IsNullish():
		return nil, nil, ErrNullishObject
	case v.IsStruct():
		return nil, nil, NotData(v)
	case v.IsObject():
		keys := v.Keys()
		if failure := run.Spend(uint64(len(keys)) * keyUnits); failure.IsInvalid() {
			return nil, nil, failure.Error()
		}
		items := make([]value.Value, len(keys))
		for i, key := range keys {
			items[i], _ = v.Get(key)
		}
		return keys, items, nil
	case v.IsArray():
		items := v.Items()
		keys := make([]string, len(items))
		for i := range items {
			keys[i] = strconv.Itoa(i)
		}
		return keys, items, nil
	case v.IsString():
		us := value.Units(v.String())
		keys, items := make([]string, len(us)), make([]value.Value, len(us))
		for i, unit := range us {
			keys[i], items[i] = strconv.Itoa(i), value.String(value.UnitString(unit))
		}
		return keys, items, nil
	}
	return nil, nil, nil
}

// Spread viết các khoá riêng của source vào object target rồi trả target: CopyDataProperties của JavaScript, việc của
// { ...source } và của mỗi nguồn Object.assign. source null hay undefined không có gì; một object viết khoá của nó
// (value.Assign: target chưa có khoá thì mượn khoá của source, chỉ chép giá trị, với chỗ cho room giá trị nữa); một mảng,
// một chuỗi viết các chỉ số của nó (OwnEntries); một struct của engine, một mảng có lỗ là lỗi; loại khác không có khoá.
// target đã đóng băng mà source có khoá là lỗi ở khoá đầu tiên, như JavaScript. Bộ đếm byte là của bên gọi (MAKE, hay
// Object.assign: core/global).
func Spread(run *Machine, target, source value.Value, room int) value.Value {
	if source.IsObject() {
		n := uint64(source.Count())
		units := n * writeKeyUnits
		if target.Count() == 0 && !target.IsFrozen() {
			units = n * copyKeyUnits // mượn khoá: chỉ chép giá trị
		}
		if failure := run.Spend(units); failure.IsInvalid() {
			return failure
		}
		return target.Assign(source, room)
	}
	if source.IsNullish() {
		return target
	}
	keys, items, err := OwnEntries(run, source)
	if err != nil {
		return value.Error(err)
	}
	if failure := run.Spend(uint64(len(keys)) * writeKeyUnits); failure.IsInvalid() {
		return failure
	}
	for i, key := range keys {
		if written := target.Set(key, items[i]); written.IsInvalid() {
			return written // target đã đóng băng: JavaScript ném ở khoá đầu tiên nó ghi
		}
	}
	return target
}

// CodePoints là các ký tự của s như for…of đi qua một chuỗi: một cặp là một ký tự, một nửa cặp đứng một mình là một ký
// tự của riêng nó.
func CodePoints(s string) []value.Value {
	var out []value.Value
	for i := 0; i < len(s); {
		size := 3
		if _, lone := value.LoneSurrogateAt(s, i); !lone {
			_, size = utf8.DecodeRuneInString(s[i:])
		}
		out = append(out, value.String(s[i:i+size]))
		i += size
	}
	return out
}

// NotData là lỗi của một struct của engine dùng như dữ liệu (Object.keys, JSON.stringify): một thư viện thì nêu tên.
func NotData(v value.Value) error {
	if library, ok := v.Struct().(value.Library); ok {
		return value.Errorf(value.TypeCode, "%s is a library, not data", library.Library())
	}
	return value.Errorf(value.TypeCode, "a struct of the engine is not data")
}

// read là Get của một lượt chạy: như Get, và đọc một chuỗi dài (độ dài của nó, một chỉ số của nó) đi bằng con trỏ
// mà lượt chạy nhớ (TextMemo, cuối file), tốn năng lượng theo phần đã đi. Lỗi ENERGY_LIMIT khi hết.
func read(run *Machine, v value.Value, key string) value.Value {
	if !v.IsString() || len(v.String()) < SmallText {
		return Get(run, v, key)
	}
	var local TextMemo
	t := run.Text(v.String(), &local) // một lượt chạy nhớ nó: lần sau O(1), s[i] lần lượt đi tiếp (TextMemo)
	var result value.Value
	if key == "length" {
		result = value.Number(float64(t.Length()))
	} else if i, ok := arrayIndex(key); ok {
		result = value.Undefined()
		if unit, ok := t.UnitAt(i); ok {
			result = value.String(value.UnitString(unit))
		}
	} else {
		return Get(run, v, key)
	}
	if failure := run.Spend(t.Take()); failure.IsInvalid() {
		return failure
	}
	return result
}

// Con trỏ chữ (23/11/2026; bài học TextCursor của engine2). Chỉ số của một chuỗi là đơn vị UTF-16 (core/value/text.go), còn
// string của Go là byte: s.length, s[i], s.slice(a, b), s.startsWith(x) phải đi từ đầu để biết đơn vị i ở byte nào.
// Trước lát này mỗi phép đi cả chuỗi, có khi ba bốn lần (value.IsASCII cả chuỗi, đếm độ dài, đổi cả chuỗi thành đơn vị),
// nên for (let i = 0; i < s.length; i++) { s[i] } trên 100 KB là hàng trăm mili giây. Bây giờ:
//   - mỗi phép chỉ đi tới chỗ nó cần (slice(1) không đếm độ dài, startsWith(x) đi bằng độ dài của x), đoạn ASCII
//     tám byte một bước;
//   - một lượt chạy nhớ vài chuỗi dài nó vừa đọc (TextMemo, Machine.memo): độ dài, có phải ASCII không, và chỗ con trỏ dừng,
//     nên s.length lần thứ hai là O(1), s[i] lần lượt đi tiếp từ chỗ trước, chuỗi ASCII đọc thẳng byte;
//   - năng lượng tính theo đúng phần đã đi (bảng giá ở memory.go): nhớ rồi thì không tốn gì.
// Luật đơn vị giữ đúng như unitReader: dạng ba byte của một nửa cặp là một đơn vị, một byte hỏng là một đơn vị
// U+FFFD, một ký tự bốn byte là hai.

// TextMemo là cái một lượt chạy biết về một chuỗi nó đọc: độ dài (−1 khi chưa biết), có phải ASCII không, và con trỏ:
// đơn vị thứ unit bắt đầu ở byte at, mọi byte trước at là ASCII hay không (prefixASCII). Nó giữ chính chuỗi ấy (text):
// khi còn trong bộ nhớ của lượt chạy, byte của nó không thể thuộc chuỗi nào khác, nên so địa chỉ là đủ.
type TextMemo struct {
	text        string
	length      int
	ascii       bool // chỉ có nghĩa khi length ≥ 0
	unit, at    int
	prefixASCII bool
	work        uint64 // năng lượng của phần đã đi mà chưa tính (take)
}

// Máy nhớ chuỗi dài nó đọc nhiều lần (Machine.memo). memo trả TextMemo của s: cái đã nhớ, hay một
// cái mới (remember) thay cái cũ nhất. Một lần đếm lại byte của lượt chạy quên mọi chỗ nhớ (chúng là cache, và giữ
// chuỗi chương trình đã bỏ), nên con trỏ memo trả chỉ dùng được tới lần đếm byte hay lời gọi chương trình tiếp theo:
// một hàm đổi đối số của nó (valueOf có thể chạy) trước, rồi mới lấy con trỏ.

// remember là TextMemo mới của s, chưa đi byte nào.
func remember(s string) TextMemo { return TextMemo{text: s, length: -1, prefixASCII: true} }

// of là t nhớ đúng chuỗi s: cùng chỗ, cùng độ dài.
func (t *TextMemo) of(s string) bool {
	return len(t.text) == len(s) && unsafe.StringData(t.text) == unsafe.StringData(s)
}

// Text là chuỗi t giữ (bộ đếm byte đếm nó như cái lượt chạy giữ).
func (t *TextMemo) Text() string { return t.text }

// Text là con trỏ chữ của s cho một phép: cái máy nhớ khi s dài (từ SmallText; memo), không thì local, mới.
func (m *Machine) Text(s string, local *TextMemo) *TextMemo {
	if len(s) >= SmallText {
		return m.memo(s)
	}
	*local = remember(s)
	return local
}

// Take là năng lượng của phần t đã đi từ lần take trước, và quên nó; 0 với chuỗi ngắn (giá của lệnh).
func (t *TextMemo) Take() uint64 {
	work := t.work
	t.work = 0
	if len(t.text) < SmallText {
		return 0
	}
	return work
}

// walked thêm năng lượng của các byte đã đi: ASCII một lần quét (EqualBytesPerUnit), chữ khác từng ký tự
// (unitsBytesPerUnit).
func (t *TextMemo) walked(ascii, other int) {
	t.work += uint64(ascii)/EqualBytesPerUnit + uint64(other)/unitsBytesPerUnit
}

// Length là số đơn vị UTF-16 của chuỗi: đếm một lần, từ chỗ con trỏ.
func (t *TextMemo) Length() int {
	if t.length < 0 {
		units, ascii, asciiBytes, other := countUnits(t.text, t.at)
		t.walked(asciiBytes, other)
		t.length = t.unit + units
		t.ascii = t.prefixASCII && ascii
	}
	return t.length
}

// offset là byte bắt đầu đơn vị i (i ≥ 0) và số đơn vị đi được tới đó (reached < i khi chuỗi ngắn hơn i: offset là
// cuối chuỗi). midPair: i rơi vào đơn vị thứ hai của một ký tự bốn byte, offset là chỗ ký tự ấy bắt đầu. Chuỗi đã
// biết là ASCII thì không đi; không thì đi từ con trỏ (hay từ đầu, khi i ở trước nó) và dời con trỏ tới đó.
func (t *TextMemo) Offset(i int) (at, reached int, midPair bool) {
	if t.length >= 0 && t.ascii {
		i = min(i, t.length)
		return i, i, false
	}
	if i < t.unit {
		t.unit, t.at, t.prefixASCII = 0, 0, true
	}
	to, done, mid, ascii, other := advance(t.text, t.at, i-t.unit)
	t.walked(ascii, other)
	t.prefixASCII = t.prefixASCII && other == 0
	t.unit, t.at = t.unit+done, to
	if t.at == len(t.text) && t.length < 0 && !mid {
		t.length, t.ascii = t.unit, t.prefixASCII
	}
	return t.at, t.unit + boolInt(mid), mid
}

// unitAt là đơn vị thứ i và nó có không (i ≥ 0).
func (t *TextMemo) UnitAt(i int) (uint16, bool) {
	at, reached, mid := t.Offset(i)
	if reached < i || at >= len(t.text) {
		return 0, false
	}
	r := value.ReadUnits(t.text, at)
	unit, _ := r.Next()
	if mid {
		unit, _ = r.Next()
	}
	return unit, true
}

// slice là các đơn vị [start, end) (0 ≤ start, kẹp ở độ dài): byte của chuỗi khi hai đầu rơi đúng ranh giới ký tự,
// không thì viết lại các đơn vị (cắt giữa một cặp, hiếm), như value.UnitSlice. Con trỏ dừng ở start, không ở end: đoạn
// start..end đi riêng, nên s.slice(-3) hay s.endsWith(x) lần sau bắt đầu ngay ở chỗ con trỏ, không đi lại từ đầu.
func (t *TextMemo) Slice(start, end int) string {
	if start >= end {
		return ""
	}
	from, reached, cut := t.Offset(start)
	switch {
	case reached < start:
		return ""
	case cut:
		return value.EncodeUnits(value.Units(t.text)[start:min(end, t.Length())])
	case t.length >= 0 && t.ascii:
		return t.text[from:min(end, t.length)]
	}
	to, _, cut, ascii, other := advance(t.text, from, end-start)
	t.walked(ascii, other)
	if cut {
		return value.EncodeUnits(value.Units(t.text)[start:min(end, t.Length())])
	}
	return t.text[from:to]
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- đi byte ----

// asciiRun là số byte ASCII liền nhau của s từ at, nhiều nhất limit: tám byte một bước.
func asciiRun(s string, at, limit int) int {
	end := min(len(s), at+limit)
	i := at
	for i+8 <= end {
		chunk := uint64(s[i]) | uint64(s[i+1])<<8 | uint64(s[i+2])<<16 | uint64(s[i+3])<<24 |
			uint64(s[i+4])<<32 | uint64(s[i+5])<<40 | uint64(s[i+6])<<48 | uint64(s[i+7])<<56
		if chunk&0x8080808080808080 != 0 {
			break
		}
		i += 8
	}
	for i < end && s[i] < utf8.RuneSelf {
		i++
	}
	return i - at
}

// step là một bước của value.UnitReader ở byte at (s[at] không phải ASCII): bao nhiêu byte, bao nhiêu đơn vị. Hai và ba
// byte đúng luật (phần lớn chữ có dấu, chữ Hán) đi thẳng; còn lại như unitReader: nửa cặp ba byte, rồi DecodeRune
// (byte hỏng là một byte một đơn vị, ký tự bốn byte là hai đơn vị).
func step(s string, at int) (size, units int) {
	b := s[at]
	switch {
	case b >= 0xC2 && b <= 0xDF:
		if at+1 < len(s) && s[at+1]&0xC0 == 0x80 {
			return 2, 1
		}
	case b >= 0xE1 && b <= 0xEF: // ED với hai byte tiếp: một ký tự (80..9F) hay một nửa cặp (A0..BF), cả hai ba byte
		if at+2 < len(s) && s[at+1]&0xC0 == 0x80 && s[at+2]&0xC0 == 0x80 {
			return 3, 1
		}
	}
	if _, ok := value.LoneSurrogateAt(s, at); ok {
		return 3, 1
	}
	c, size := utf8.DecodeRuneInString(s[at:])
	if c >= 0x10000 {
		return size, 2
	}
	return size, 1
}

// advance đi n đơn vị từ byte at: chỗ dừng, số đơn vị đã đi (ít hơn n khi hết chuỗi), và mid khi đơn vị thứ n là
// nửa sau của một ký tự bốn byte (to là chỗ ký tự ấy bắt đầu, done là n−1); ascii, other là số byte đã đi mỗi loại.
func advance(s string, at, n int) (to, done int, mid bool, ascii, other int) {
	for done < n && at < len(s) {
		if s[at] < utf8.RuneSelf {
			k := asciiRun(s, at, n-done)
			at, done, ascii = at+k, done+k, ascii+k
			continue
		}
		size, units := step(s, at)
		if done+units > n {
			return at, done, true, ascii, other
		}
		at, done, other = at+size, done+units, other+size
	}
	return at, done, false, ascii, other
}

// countUnits là số đơn vị từ byte at tới cuối, các byte ấy có toàn ASCII không, và số byte đã đi mỗi loại.
func countUnits(s string, at int) (units int, allASCII bool, ascii, other int) {
	for at < len(s) {
		if s[at] < utf8.RuneSelf {
			k := asciiRun(s, at, len(s))
			at, units, ascii = at+k, units+k, ascii+k
			continue
		}
		size, n := step(s, at)
		at, units, other = at+size, units+n, other+size
	}
	return units, other == 0, ascii, other
}
