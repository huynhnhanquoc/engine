package value

import (
	"math"
	"strings"
)

// Chuỗi của chương trình (22/12/2026). text là kiểu Go của nó: chữ JavaScript của chuỗi là phương thức viết hoa của text,
// nhận thẳng string nên không chữ nào phải hỏi loại; bảng tên → chữ dựng từ chính các phương thức ấy (wordsOf). Phép mà
// engine dùng ngoài gói (UnitCount, Compare, Cut, Concat…) ở trên Value: loại khác đọc như chuỗi rỗng, hay là TypeError.
// Luật đơn vị UTF-16 ở units.go.
type text string

// value là s làm một Value. Cùng byte với chuỗi được đưa: không cấp phát, và bộ đếm byte thấy là một.
func (s text) value() Value { return String(string(s)) }

// TextWords là chữ của chuỗi. Máy gọi chúng khi this là chuỗi. Chữ nhận lượt chạy đọc bằng con trỏ nó nhớ (Cursor), hỏi
// chỗ trước khi dựng, hay gọi lại hàm.
var TextWords = wordsOf(func(v Value) text { return text(v.rawText()) }, readingPrice(0), map[string]price{
	"lastIndexOf": readingPrice(1), // 2,5 ns/B
	"toLowerCase": readingPrice(2), // 1,65 ns/B
	"toUpperCase": readingPrice(2),
})

// FromUnit là chuỗi của một đơn vị, như String.fromCharCode(unit): tra bảng với ASCII, nên s[i] không cấp phát.
func FromUnit(unit uint16) Value { return String(unitString(unit)) }

// FromUnits là chuỗi của các đơn vị, nửa cao và nửa thấp đứng cạnh nhau ghép thành một ký tự.
func FromUnits(units []uint16) Value { return String(encodeUnits(units)) }

// ---- phép của engine, trên Value ----

// UnitCount là độ dài như chương trình thấy (đơn vị UTF-16), đếm không cấp phát. Chương trình đọc Length.
func (v Value) UnitCount() int {
	if v.kind != _text_ {
		return 0
	}
	return unitLength(v.rawText())
}

// IsASCII là chuỗi chỉ có byte ASCII: một đơn vị một byte.
func (v Value) IsASCII() bool {
	if v.kind != _text_ {
		return true
	}
	return isASCII(v.rawText())
}

// UnitAt là đơn vị thứ i (i ≥ 0) của chuỗi; ok false khi ngoài chuỗi.
func (v Value) UnitAt(i int) (unit uint16, ok bool) {
	if v.kind != _text_ {
		return 0, false
	}
	t := remember(v.rawText())
	return t.UnitAt(i)
}

// Units là các đơn vị UTF-16 của chuỗi.
func (v Value) Units() []uint16 {
	if v.kind != _text_ {
		return []uint16{}
	}
	return toUnits(v.rawText())
}

// LoneSurrogateAt là nửa cặp đứng một mình bắt đầu ở byte i, nếu có (dạng ba byte ED A0..BF xx).
func (v Value) LoneSurrogateAt(i int) (uint16, bool) {
	if v.kind != _text_ {
		return 0, false
	}
	return loneSurrogateAt(v.rawText(), i)
}

// Compare là thứ tự của v và other như < của JavaScript (order: -1, 0 hay 1), và số byte của hai chuỗi đã đọc từng
// đơn vị (walked), để máy tính năng lượng. Phần đầu chung đi tám byte một bước, không giải mã: byte giống nhau là đơn
// vị giống nhau. Từ chỗ khác đầu tiên, lùi về đầu ký tự chứa nó rồi đọc từng đơn vị UTF-16, vì thứ tự byte UTF-8 khác
// thứ tự đơn vị (U+E000–U+FFFF đứng sau một emoji theo byte, trước nó theo đơn vị), và nhiều byte hỏng khác nhau cùng
// là U+FFFD. Thường chỉ một hai đơn vị là ra thứ tự. Loại khác đọc như chuỗi rỗng.
//
// Thân luật viết thẳng ở đây, không qua một hàm rời: hai Value phải hỏi loại hai lần, nên phép không inline được, và một
// hàm rời ở dưới sẽ là lời gọi thứ hai (sort chậm 5–13%, đo 20/12/2026).
func (v Value) Compare(other Value) (order, walked int) {
	a, b := v.String(), other.String()
	p := commonPrefix(a, b)
	// p là đầu một ký tự trong cả hai chuỗi: một byte không phải byte tiếp nối (10xxxxxx) luôn bắt đầu một đơn vị khi
	// đọc từ đầu chuỗi, và mọi byte trước chỗ khác là chung
	for p > 0 && (continues(a, p) || continues(b, p)) {
		p--
	}
	x, y := unitReader{text: a, at: p}, unitReader{text: b, at: p}
	for {
		u, okU := x.Next()
		w, okW := y.Next()
		switch {
		case !okU && !okW:
			return 0, x.at + y.at - 2*p
		case !okU:
			return -1, x.at + y.at - 2*p
		case !okW:
			return 1, x.at + y.at - 2*p
		case u < w:
			return -1, x.at + y.at - 2*p
		case u > w:
			return 1, x.at + y.at - 2*p
		}
	}
}

// Cut là các đơn vị [start, end) của chuỗi (0 ≤ start; một đầu quá cuối là cuối).
func (v Value) Cut(start, end int) Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return String(unitSlice(v.rawText(), start, end))
	}
	return notText("Cut", v)
}

// Concat là v + other: một nửa cao cuối v và một nửa thấp đầu other thành lại ký tự của chúng. Chỉ nhìn chỗ nối.
func (v Value) Concat(other Value) Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return String(concatText(v.rawText(), other.String()))
	}
	return notText("Concat", v)
}

// MergeSurrogates là chuỗi với mọi nửa cao có nửa thấp theo sau ghép lại thành ký tự của chúng, cho chuỗi dựng từ
// nhiều mảnh (join, repeat, padStart); không có cặp nào thì không chép.
func (v Value) MergeSurrogates() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return String(mergeSurrogates(v.rawText()))
	}
	return notText("MergeSurrogates", v)
}

// ---- chữ thuần ----

// Đối số của một chữ đổi ở trong chữ (textOf, numberOf), không gọi chương trình: object hay mảng là TypeError. Vị trí và
// độ dài đếm bằng đơn vị UTF-16. Không có RegExp: tham số mẫu là chuỗi. Chữ thuần thì cửa gọi của core/runtime tính
// năng lượng, như đọc các chuỗi được đưa; chữ nhận lượt chạy tự tính: chữ đi bằng con trỏ tính phần đã đi (Take), chữ chỉ
// chép tính theo chữ làm ra (making), chữ khác theo các chuỗi nó đọc (reading). Byte luôn tính ở cửa gọi.

// Trim là s.trim(): bỏ khoảng trắng hai đầu.
func (s text) Trim(_ ...Value) Value { return String(trimSpace(string(s))) }

// TrimStart là s.trimStart(); trimLeft là tên cũ của nó.
func (s text) TrimStart(_ ...Value) Value { return String(trimSpaceLeft(string(s))) }
func (s text) TrimLeft(_ ...Value) Value  { return s.TrimStart() }

// TrimEnd là s.trimEnd(); trimRight là tên cũ của nó.
func (s text) TrimEnd(_ ...Value) Value   { return String(trimSpaceRight(string(s))) }
func (s text) TrimRight(_ ...Value) Value { return s.TrimEnd() }

// Includes là s.includes(search, position).
func (s text) Includes(arguments ...Value) Value {
	needle, from, failure := s.searchFrom("includes", arguments)
	if failure.kind == _invalid_ {
		return failure
	}
	return Boolean(s.index(needle, from) >= 0)
}

// IndexOf là s.indexOf(search, position): vị trí đầu tiên từ position, −1 khi không có.
func (s text) IndexOf(arguments ...Value) Value {
	needle, from, failure := s.searchFrom("indexOf", arguments)
	if failure.kind == _invalid_ {
		return failure
	}
	return Number(float64(s.index(needle, from)))
}

// searchFrom là chuỗi cần tìm rồi vị trí bắt đầu (kẹp vào 0..độ dài, vắng là 0) của includes, indexOf, đổi theo thứ tự
// ấy; failure là lỗi khi có.
func (s text) searchFrom(word string, arguments []Value) (needle string, from int, failure Value) {
	search := textOf(word, argument(arguments, 0))
	if search.kind == _invalid_ {
		return "", 0, search
	}
	if position := argument(arguments, 1); position.kind != _undefined_ {
		n := integerOf(word, position)
		if n.kind == _invalid_ {
			return "", 0, n
		}
		from = clampUnits(n.Number(), unitLength(string(s)))
	}
	return search.rawText(), from, Value{}
}

// index là chỉ số đơn vị của needle đầu tiên trong chuỗi từ from trở đi, -1 khi không có. Byte tìm ra đúng những chỗ
// đơn vị tìm ra, trừ một needle là nửa cặp nằm trong một cặp: chỗ ấy đi từng đơn vị.
func (t text) index(needle string, from int) int {
	s := string(t)
	if from > unitLength(s) {
		return -1
	}
	if isASCII(s) && isASCII(needle) {
		i := strings.Index(s[from:], needle)
		if i < 0 {
			return -1
		}
		return from + i
	}
	if hasLoneSurrogate(needle) {
		return unitIndexSlow(s, needle, from)
	}
	offset, midPair := byteOffset(s, from)
	if midPair {
		return unitIndexSlow(s, needle, from)
	}
	i := strings.Index(s[offset:], needle)
	if i < 0 {
		return -1
	}
	return from + unitLength(s[offset:offset+i])
}

// lastIndex là chỉ số đơn vị của needle cuối cùng trong chuỗi bắt đầu tại from hay trước đó, -1 khi không có.
func (t text) lastIndex(needle string, from int) int {
	s := string(t)
	if isASCII(s) && isASCII(needle) {
		for at := min(from, len(s)-len(needle)); at >= 0; at-- {
			if s[at:at+len(needle)] == needle {
				return at
			}
		}
		return -1
	}
	if hasLoneSurrogate(needle) {
		return unitLastIndexSlow(s, needle, from)
	}
	limit, midPair := byteOffset(s, from)
	if midPair {
		return unitLastIndexSlow(s, needle, from)
	}
	i := strings.LastIndex(s[:min(len(s), limit+len(needle))], needle)
	if i < 0 {
		return -1
	}
	return unitLength(s[:i])
}

// IsWellFormed là s.isWellFormed(): không có nửa cặp nào đứng một mình.
func (s text) IsWellFormed(_ ...Value) Value { return Boolean(!hasLoneSurrogate(string(s))) }

// ToWellFormed là s.toWellFormed(): mỗi nửa cặp đứng một mình thành U+FFFD.
func (s text) ToWellFormed(_ ...Value) Value {
	if !hasLoneSurrogate(string(s)) {
		return s.value()
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if _, ok := loneSurrogateAt(string(s), i); ok {
			b.WriteString("\uFFFD")
			i += 3
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return String(b.String())
}

// Substr là s.substr(start, length): start âm đếm từ cuối; length vắng là tới cuối.
func (s text) Substr(arguments ...Value) Value {
	size := unitLength(string(s))
	start := integerOf("substr", argument(arguments, 0))
	if start.kind == _invalid_ {
		return start
	}
	from := relativeUnits(start.Number(), size)
	count := float64(size)
	if length := argument(arguments, 1); length.kind != _undefined_ {
		n := integerOf("substr", length)
		if n.kind == _invalid_ {
			return n
		}
		count = n.Number()
	}
	count = math.Max(0, math.Min(count, float64(size)))
	return String(unitSlice(string(s), from, min(from+int(count), size)))
}

// ToLowerCase là s.toLowerCase(), ToUpperCase là s.toUpperCase() (casing.go).
func (s text) ToLowerCase(_ ...Value) Value { return String(lowerText(string(s))) }
func (s text) ToUpperCase(_ ...Value) Value { return String(upperText(string(s))) }

// LastIndexOf là s.lastIndexOf(search, position): vị trí là NaN (hay vắng) thì tìm từ cuối.
func (s text) LastIndexOf(arguments ...Value) Value {
	needle := textOf("lastIndexOf", argument(arguments, 0))
	if needle.kind == _invalid_ {
		return needle
	}
	position := numberOf("lastIndexOf", argument(arguments, 1))
	if position.kind == _invalid_ {
		return position
	}
	length := unitLength(string(s))
	from := length
	if n := position.Number(); n == n {
		from = clampUnits(position.Integer(), length)
	}
	return Number(float64(s.lastIndex(needle.rawText(), from)))
}

// ---- chữ đọc bằng con trỏ ----

// unitAt là đơn vị ở chỉ số argument (đổi thành số nguyên) của s và con trỏ đã đi tới nó; fromEnd: âm đếm từ cuối (độ
// dài: một lượt chạy nhớ nó). ok false khi ngoài chuỗi.
func (s text) unitAt(run *Execution, word string, index Value, fromEnd bool, local *TextMemo) (t *TextMemo, unit uint16, at int, ok bool, failure Value) {
	i := run.integer(word, index)
	if i.kind == _invalid_ {
		return nil, 0, 0, false, i
	}
	n := i.Number()
	t = run.Cursor(string(s), local)
	if fromEnd && n < 0 {
		n += float64(t.Length())
	}
	if n < 0 || n >= float64(len(t.text)) {
		return t, 0, 0, false, Value{}
	}
	unit, ok = t.UnitAt(int(n))
	return t, unit, int(n), ok, Value{}
}

// At là s.at(i): i âm đếm từ cuối; ngoài chuỗi là undefined.
func (s text) At(run *Execution, arguments ...Value) Value {
	var local TextMemo
	t, unit, _, ok, failure := s.unitAt(run, "at", argument(arguments, 0), true, &local)
	if failure.kind == _invalid_ {
		return failure
	}
	var result Value
	if ok {
		result = FromUnit(unit)
	}
	return run.spent(t.Take(), result)
}

// CharAt là s.charAt(i): ngoài chuỗi là ""; đọc lần lượt thì đi tiếp từ chỗ con trỏ dừng lần trước.
func (s text) CharAt(run *Execution, arguments ...Value) Value {
	var local TextMemo
	t, unit, _, ok, failure := s.unitAt(run, "charAt", argument(arguments, 0), false, &local)
	if failure.kind == _invalid_ {
		return failure
	}
	result := String("")
	if ok {
		result = FromUnit(unit)
	}
	return run.spent(t.Take(), result)
}

// CharCodeAt là s.charCodeAt(i): ngoài chuỗi là NaN.
func (s text) CharCodeAt(run *Execution, arguments ...Value) Value {
	var local TextMemo
	t, unit, _, ok, failure := s.unitAt(run, "charCodeAt", argument(arguments, 0), false, &local)
	if failure.kind == _invalid_ {
		return failure
	}
	result := Number(math.NaN())
	if ok {
		result = Number(float64(unit))
	}
	return run.spent(t.Take(), result)
}

// CodePointAt là s.codePointAt(i): ngoài chuỗi là undefined; một nửa cao có nửa thấp theo sau là cả ký tự.
func (s text) CodePointAt(run *Execution, arguments ...Value) Value {
	var local TextMemo
	t, unit, at, ok, failure := s.unitAt(run, "codePointAt", argument(arguments, 0), false, &local)
	if failure.kind == _invalid_ {
		return failure
	}
	var result Value
	if ok {
		result = Number(float64(unit))
		if unit >= 0xD800 && unit < 0xDC00 {
			if low, ok := t.UnitAt(at + 1); ok && low >= 0xDC00 && low < 0xE000 {
				result = Number(float64(0x10000 + (rune(unit)-0xD800)<<10 + (rune(low) - 0xDC00)))
			}
		}
	}
	return run.spent(t.Take(), result)
}

// StartsWith là s.startsWith(search, position): chỉ đi tới position rồi bằng độ dài của search (con trỏ), không đếm độ dài của s.
func (s text) StartsWith(run *Execution, arguments ...Value) Value {
	search := textOf("startsWith", argument(arguments, 0))
	if search.kind == _invalid_ {
		return search
	}
	start := 0.0
	if a := argument(arguments, 1); a.kind != _undefined_ {
		n := run.integer("startsWith", a)
		if n.kind == _invalid_ {
			return n
		}
		start = n.Number()
	}
	needle := search.rawText()
	var local, searchLocal TextMemo
	t, ts := run.Cursor(string(s), &local), run.Cursor(needle, &searchLocal)
	from := clampUnits(start, len(t.text)) // một chuỗi không có nhiều đơn vị hơn byte
	searchLength := ts.Length()
	at, reached, cutStart := t.offset(from)
	result := false
	if reached < from { // position sau cuối: chỉ "" khớp ở đó
		result = searchLength == 0
	} else if to, reachedEnd, cutEnd := t.offset(from + searchLength); reachedEnd == from+searchLength {
		if !cutStart && !cutEnd {
			result = t.text[at:to] == needle
		} else {
			result = t.Slice(from, from+searchLength) == needle
		}
	}
	return run.spent(t.Take()+ts.Take(), Boolean(result))
}

// EndsWith là s.endsWith(search, end): đọc độ dài của s (một lượt chạy nhớ nó), rồi đi tới end − độ dài của search.
func (s text) EndsWith(run *Execution, arguments ...Value) Value {
	search := textOf("endsWith", argument(arguments, 0))
	if search.kind == _invalid_ {
		return search
	}
	end, failure := run.endOf("endsWith", argument(arguments, 1))
	if failure.kind == _invalid_ {
		return failure
	}
	needle := search.rawText()
	var local, searchLocal TextMemo
	t, ts := run.Cursor(string(s), &local), run.Cursor(needle, &searchLocal)
	last := clampUnits(end, t.Length())
	first := last - ts.Length()
	result := first >= 0 && t.Slice(first, last) == needle
	return run.spent(t.Take()+ts.Take(), Boolean(result))
}

// endOf là đối số cuối (slice, substring, endsWith) đổi thành số nguyên, vắng là vô cực: tới cuối chuỗi.
func (e *Execution) endOf(word string, a Value) (float64, Value) {
	if a.kind == _undefined_ {
		return math.Inf(1), Value{}
	}
	n := e.integer(word, a)
	if n.kind == _invalid_ {
		return 0, n
	}
	return n.Number(), Value{}
}

// Slice là s.slice(start, end): hai đầu không âm thì chỉ đi tới end (slice(1) không đi gì ngoài một đơn vị); một
// đầu âm mới cần độ dài (con trỏ).
func (s text) Slice(run *Execution, arguments ...Value) Value {
	start := run.integer("slice", argument(arguments, 0))
	if start.kind == _invalid_ {
		return start
	}
	from := start.Number()
	to, failure := run.endOf("slice", argument(arguments, 1))
	if failure.kind == _invalid_ {
		return failure
	}
	var local TextMemo
	t := run.Cursor(string(s), &local)
	size := len(t.text)
	var out string
	if argument(arguments, 1).kind == _undefined_ && from >= 0 {
		out = t.from(clampUnits(from, size))
	} else if from >= 0 && to >= 0 {
		out = t.Slice(clampUnits(from, size), clampUnits(to, size))
	} else {
		length := t.Length()
		out = t.Slice(relativeUnits(from, length), relativeUnits(to, length))
	}
	return run.spent(t.Take(), String(out))
}

// Substring là s.substring(start, end): âm là 0, hai đầu đổi chỗ khi start lớn hơn.
func (s text) Substring(run *Execution, arguments ...Value) Value {
	start := run.integer("substring", argument(arguments, 0))
	if start.kind == _invalid_ {
		return start
	}
	end, failure := run.endOf("substring", argument(arguments, 1))
	if failure.kind == _invalid_ {
		return failure
	}
	var local TextMemo
	t := run.Cursor(string(s), &local)
	// kẹp ở số byte, không ở độ dài: một đầu sau cuối cho cùng kết quả (con trỏ), nên không phải đếm
	size := len(t.text)
	from, to := clampUnits(start.Number(), size), clampUnits(end, size)
	out := t.Slice(min(from, to), max(from, to)) // cắt trước, Take sau: Take là phần vừa đi
	return run.spent(t.Take(), String(out))
}

// ---- chữ cần lượt chạy ----

// pieceUnits là một mảnh split làm ra (một chỗ của nó: 10–40 ns với split(""), theo GC của mảng; chuỗi không cấp phát),
// matchUnits một chỗ khớp replace thay (30–150 ns, theo GC của mảng chỗ khớp): việc của chúng theo số mảnh, số chỗ
// khớp, không theo số byte đọc.
const (
	pieceUnits = 4
	matchUnits = 15
)

// givenText là tổng độ dài của các giá trị đã là chuỗi khi được đưa (this, một chuỗi để tìm, một dấu tách), chưa đổi.
func givenText(this text, arguments []Value) int {
	n := len(this)
	for _, a := range arguments {
		if a.kind == _text_ {
			n += len(a.rawText())
		}
	}
	return n
}

// reading tính năng lượng một chữ đọc this và các chuỗi nó được đưa, cộng pieces (mảnh split làm ra). Dưới SmallText là
// giá của lệnh; từ đó mới hỏi s có phải ASCII không.
func (e *Execution) reading(result Value, pieces uint64, this text, arguments []Value) Value {
	if n := givenText(this, arguments); n >= SmallText {
		pieces += TextReading(n, isASCII(string(this)))
	}
	return e.spent(pieces, result)
}

// making tính năng lượng một chữ chỉ chép cái nó làm ra (concat, repeat, padStart, padEnd): theo chữ
// làm ra, như đọc một chuỗi ASCII (chép, rồi tìm nửa cặp để ghép: 0,5 ns/B), không theo chữ được đưa.
func (e *Execution) making(result Value, this text, arguments []Value) Value {
	made := len(result.String())
	if made < SmallText && givenText(this, arguments) < SmallText {
		return result
	}
	return e.spent(TextReading(made, true), result)
}

// Concat là s.concat(…).
func (s text) Concat(run *Execution, arguments ...Value) Value {
	out := string(s)
	for _, item := range arguments {
		piece := textOf("concat", item)
		if piece.kind == _invalid_ {
			return piece
		}
		length := len(out) + len(piece.rawText())
		if length > MaxStringLength {
			return TooLong()
		}
		if failure := run.Room(uint64(length)); failure.kind == _invalid_ {
			return failure
		}
		out += piece.rawText()
	}
	return run.making(String(mergeSurrogates(out)), s, arguments)
}

// Repeat là s.repeat(count): count âm hay vô cực là RangeError.
func (s text) Repeat(run *Execution, arguments ...Value) Value {
	count := run.integer("repeat", argument(arguments, 0))
	if count.kind == _invalid_ {
		return count
	}
	n := count.Number()
	if n < 0 || math.IsInf(n, 1) {
		return RangeError("invalid count value: %s", count.NumberText())
	}
	if n == 0 || s == "" {
		return run.making(String(""), s, arguments)
	}
	if n > float64(MaxStringLength/len(s)) {
		return TooLong()
	}
	if failure := run.Room(uint64(len(s)) * uint64(n)); failure.kind == _invalid_ {
		return failure
	}
	return run.making(String(mergeSurrogates(strings.Repeat(string(s), int(n)))), s, arguments)
}

// PadStart là s.padStart(maxLength, fill).
func (s text) PadStart(run *Execution, arguments ...Value) Value {
	return run.making(s.padded(run, "padStart", arguments, true), s, arguments)
}

// PadEnd là s.padEnd(maxLength, fill).
func (s text) PadEnd(run *Execution, arguments ...Value) Value {
	return run.making(s.padded(run, "padEnd", arguments, false), s, arguments)
}

// padded là s.padStart(maxLength, fill) và s.padEnd: fill lặp lại rồi cắt (theo đơn vị) cho đủ maxLength. fill chỉ được
// đổi khi phải đệm, như JavaScript.
func (s text) padded(run *Execution, word string, arguments []Value, atStart bool) Value {
	target := run.integer(word, argument(arguments, 0))
	if target.kind == _invalid_ {
		return target
	}
	n, length := target.Number(), unitLength(string(s))
	if n <= float64(length) {
		return s.value()
	}
	fill := String(" ")
	if a := argument(arguments, 1); a.kind != _undefined_ {
		if fill = textOf(word, a); fill.kind == _invalid_ {
			return fill
		}
	}
	if fill.rawText() == "" {
		return s.value()
	}
	if n > MaxStringLength {
		return TooLong()
	}
	missing := int(n) - length
	fillLength := unitLength(fill.rawText())
	if failure := run.Room(uint64(len(s)) + uint64(missing/fillLength+1)*uint64(len(fill.rawText()))); failure.kind == _invalid_ {
		return failure
	}
	filler := strings.Repeat(fill.rawText(), missing/fillLength) + unitSlice(fill.rawText(), 0, missing%fillLength)
	if len(filler)+len(s) > MaxStringLength {
		return TooLong()
	}
	if atStart {
		return String(mergeSurrogates(filler + string(s)))
	}
	return String(mergeSurrogates(string(s) + filler))
}

// Split là s.split(separator, limit): giới hạn đổi trước dấu ngăn, như JavaScript; dấu ngăn rỗng tách từng đơn vị (một
// emoji thành hai nửa).
func (s text) Split(run *Execution, arguments ...Value) Value {
	result := s.pieces(run, argument(arguments, 0), argument(arguments, 1))
	return run.reading(result, uint64(result.Len())*pieceUnits, s, arguments)
}

// pieces là các mảnh của split, chưa tính năng lượng.
func (s text) pieces(run *Execution, separatorValue, limitValue Value) Value {
	limit := uint32(math.MaxUint32)
	if limitValue.kind != _undefined_ {
		n := run.number("split", limitValue)
		if n.kind == _invalid_ {
			return n
		}
		limit = n.Uint32()
	}
	separator := textOf("split", separatorValue)
	switch {
	case separator.kind == _invalid_:
		return separator
	case limit == 0:
		return Array()
	case separatorValue.kind == _undefined_:
		return Array(s.value())
	}
	in, needle := indexed(string(s)), indexed(separator.rawText())
	if separator.rawText() == "" {
		count := min(int(min(limit, math.MaxInt32)), in.Length())
		if failure := run.Room(uint64(count) * ItemBytes); failure.kind == _invalid_ {
			return failure
		}
		parts := make([]Value, count)
		for i := range count {
			parts[i] = String(in.Slice(i, i+1))
		}
		return ArrayOf(parts)
	}
	if s == "" {
		return Array(s.value())
	}
	width := needle.Length()
	var parts []Value
	start := 0
	g := NewGrower(run)
	for at := in.Index(needle, 0); at >= 0; at = in.Index(needle, start) {
		parts = append(parts, String(in.Slice(start, at)))
		if failure := g.Fits(uint64(len(parts)) * ItemBytes); failure.kind == _invalid_ {
			return failure
		}
		if uint32(len(parts)) == limit {
			return ArrayOf(parts)
		}
		start = at + width
	}
	parts = append(parts, String(in.Slice(start, in.Length())))
	return ArrayOf(parts)
}

// Replace là s.replace(search, replacement): chỗ khớp đầu tiên.
func (s text) Replace(run *Execution, arguments ...Value) Value {
	return run.reading(s.replaced(run, "replace", arguments, false), 0, s, arguments)
}

// ReplaceAll là s.replaceAll(search, replacement): mọi chỗ khớp; chuỗi rỗng khớp ở mọi vị trí.
func (s text) ReplaceAll(run *Execution, arguments ...Value) Value {
	return run.reading(s.replaced(run, "replaceAll", arguments, true), 0, s, arguments)
}

// replaced là s.replace(search, replacement) và s.replaceAll: replacement là một hàm (gọi với chữ khớp, vị trí, cả
// chuỗi, mỗi chỗ khớp một lần theo thứ tự) hay một chuỗi có $$, $&, $` và $'.
func (s text) replaced(run *Execution, word string, arguments []Value, all bool) Value {
	search, replacement := textOf(word, argument(arguments, 0)), argument(arguments, 1)
	if search.kind == _invalid_ {
		return search
	}
	functional := replacement.kind == _function_
	if !functional {
		if replacement = textOf(word, replacement); replacement.kind == _invalid_ {
			return replacement
		}
	}
	in, needle := indexed(string(s)), indexed(search.rawText())
	width := needle.Length()
	var positions []int
	g := NewGrower(run)
	for at := in.Index(needle, 0); at >= 0; {
		positions = append(positions, at)
		if failure := g.Fits(uint64(len(positions)) * 8); failure.kind == _invalid_ {
			return failure
		}
		if !all {
			break
		}
		at = in.Index(needle, at+max(1, width))
	}
	if positions == nil {
		return s.value()
	}
	if failure := run.Spend(uint64(len(positions)) * matchUnits); failure.kind == _invalid_ {
		return failure
	}
	var b strings.Builder
	end := 0
	for _, at := range positions {
		b.WriteString(in.Slice(end, at))
		if functional {
			result := run.Callback(replacement, search, Number(float64(at)), s.value())
			if result.kind == _invalid_ {
				return result
			}
			piece, err := run.TextOf(result)
			if err != nil {
				return Error(err)
			}
			b.WriteString(piece)
		} else {
			b.WriteString(substitution(in, search.rawText(), at, width, replacement.rawText()))
		}
		if b.Len() > MaxStringLength {
			return TooLong()
		}
		if failure := g.Fits(uint64(len(positions))*8 + uint64(b.Len())); failure.kind == _invalid_ {
			return failure
		}
		end = at + width
	}
	b.WriteString(in.Slice(end, in.Length()))
	if b.Len() > MaxStringLength {
		return TooLong()
	}
	return String(mergeSurrogates(b.String()))
}

// substitution là GetSubstitution không có nhóm bắt: $$ là $, $& là chữ khớp, $` là phần trước, $' là phần sau; mọi
// $ khác (kể cả $1, $<) giữ nguyên.
func substitution(in indexedText, matched string, at, matchLength int, replacement string) string {
	if strings.IndexByte(replacement, '$') < 0 {
		return replacement
	}
	var b strings.Builder
	for i := 0; i < len(replacement); i++ {
		if replacement[i] != '$' || i+1 == len(replacement) {
			b.WriteByte(replacement[i])
			continue
		}
		switch replacement[i+1] {
		case '$':
			b.WriteByte('$')
		case '&':
			b.WriteString(matched)
		case '`':
			b.WriteString(in.Slice(0, at))
		case '\'':
			b.WriteString(in.Slice(min(at+matchLength, in.Length()), in.Length()))
		default:
			b.WriteByte('$')
			continue
		}
		i++
	}
	return b.String()
}

// textOf là đối số a đổi thành chữ cho một chữ của chuỗi, như ToString của JavaScript nhưng không gọi chương trình:
// object hay mảng là TypeError; thời điểm, hàm, struct không có chữ (ToString).
func textOf(word string, a Value) Value {
	switch a.kind {
	case _undefined_:
		return String("undefined")
	case _null_:
		return String("null")
	case _object_, _array_:
		return TypeError("%s: the argument is %s, not a string: Kitwork does not call its toString, pass a string", word, a.Describe())
	}
	return a.ToString()
}

// clampUnits là chỉ số n (đã là số nguyên, có thể vô cực) kẹp vào 0..length, như substring, includes.
func clampUnits(n float64, length int) int {
	if n < 0 {
		return 0
	}
	if n > float64(length) {
		return length
	}
	return int(n)
}

// relativeUnits là chỉ số tương đối n (đã là số nguyên): âm đếm từ cuối, kết quả kẹp vào 0..length, như slice, substr.
func relativeUnits(n float64, length int) int {
	if n < 0 {
		n += float64(length)
	}
	return clampUnits(n, length)
}

// ---- indexedText: chuỗi đọc sẵn ----

// indexed là chuỗi đọc sẵn để đọc nhiều lần theo đơn vị (split, replace tìm rồi cắt từng chỗ): ASCII thì đọc thẳng
// byte, chuỗi khác đổi ra đơn vị một lần, để mỗi lần tìm và cắt không phải đi lại từ đầu.
func indexed(s string) indexedText {
	x := indexedText{s: s, ascii: isASCII(s)}
	if !x.ascii {
		x.units = toUnits(s)
	}
	return x
}

// indexedText là một chuỗi đã đọc sẵn (indexed). Phép của nó là phép đọc ra Go (độ dài, lát cắt, chỗ tìm thấy) cho engine dùng
// giữa chừng, không phải chữ của chương trình.
type indexedText struct {
	s     string
	ascii bool
	units []uint16 // nil khi ASCII
}

// Length là độ dài như chương trình thấy.
func (x indexedText) Length() int {
	if x.ascii {
		return len(x.s)
	}
	return len(x.units)
}

// Slice là các đơn vị [start, end), hai đầu đã kẹp vào 0..độ dài.
func (x indexedText) Slice(start, end int) string {
	if start >= end {
		return ""
	}
	if x.ascii {
		return x.s[start:end]
	}
	return encodeUnits(x.units[start:end])
}

// Index là chỉ số đơn vị của needle đầu tiên trong x từ from trở đi, -1 khi không có.
func (x indexedText) Index(needle indexedText, from int) int {
	if from > x.Length() {
		return -1
	}
	if x.ascii {
		if !needle.ascii {
			return -1 // needle có một đơn vị ngoài ASCII, x không có
		}
		i := strings.Index(x.s[from:], needle.s)
		if i < 0 {
			return -1
		}
		return from + i
	}
	if !needle.ascii {
		for at := from; at+len(needle.units) <= len(x.units); at++ {
			if equalUnits(x.units[at:at+len(needle.units)], needle.units) {
				return at
			}
		}
		return -1
	}
	for at := from; at+len(needle.s) <= len(x.units); at++ {
		if asciiUnits(x.units[at:at+len(needle.s)], needle.s) {
			return at
		}
	}
	return -1
}

// asciiUnits là các đơn vị u có đúng là các byte của chuỗi ASCII s không (cùng độ dài): so từng byte với từng đơn
// vị, không phải đổi s ra đơn vị.
func asciiUnits(u []uint16, s string) bool {
	for k := 0; k < len(s); k++ {
		if u[k] != uint16(s[k]) {
			return false
		}
	}
	return true
}

// notText là lỗi của một chữ chuỗi gặp v không phải chuỗi.
func notText(word string, v Value) Value {
	return TypeError("%s: expected a string, got %s", word, v.Describe())
}

// MaxStringLength là của JavaScript (V8): một chuỗi dài hơn là RangeError, không phải một gigabyte. Đếm bằng byte, mà
// chuỗi ngoài ASCII có nhiều byte hơn đơn vị: chuỗi ấy chạm trần sớm hơn. Mọi cách dựng chuỗi dài (concat, join,
// repeat, padStart, padEnd, replace) kiểm nó trước khi cấp phát.
const MaxStringLength = 1<<29 - 24

// TooLong là lỗi của một chuỗi quá MaxStringLength.
func TooLong() Value { return RangeError("invalid string length") }
