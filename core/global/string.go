package global

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// String của JavaScript, một struct gọi được (17/12/2026): String(x) là ToString của x; String.fromCharCode,
// String.fromCodePoint dựng chữ từ các đơn vị UTF-16, các code point. Chữ của một giá trị chuỗi ("a".slice) là
// StringPrototype bên dưới. Kitwork không có new String(…): object bọc một giá trị nguyên thuỷ.
type String struct{ value.Functions }

// Library là tên toàn cục của String (value.Library).
func (*String) Library() string { return "String" }

// Call là String(x): ToString của x, "" khi không có đối số (String(undefined) là "undefined"). Thời điểm và hàm không
// có chữ, như ToString của Kitwork. Khai ...Value để thấy "không có đối số", nên f.length là 0, JavaScript cho 1.
func (*String) Call(m *runtime.Machine, arguments ...value.Value) value.Value {
	if len(arguments) == 0 {
		return value.String("")
	}
	return runtime.ToString(m, arguments[0])
}

// FromCharCode là String.fromCharCode(…): mỗi đối số đổi thành số, theo thứ tự, rồi lấy 16 bit thấp (ToUint16) làm một
// đơn vị UTF-16; một nửa cao rồi một nửa thấp liền nhau là một ký tự. f.length là 0, JavaScript cho 1.
func (*String) FromCharCode(m *runtime.Machine, arguments ...value.Value) value.Value {
	units := make([]uint16, len(arguments))
	for i, a := range arguments {
		n, err := runtime.NumberOf(m, a)
		if err != nil {
			return value.Error(err)
		}
		units[i] = uint16(toUint32(n))
	}
	return builtText(value.EncodeUnits(units))
}

// FromCodePoint là String.fromCodePoint(…): mỗi đối số đổi thành số rồi kiểm, trước khi tới đối số sau, như JavaScript:
// một số nguyên từ 0 tới 0x10FFFF, khác là RangeError; trên 0xFFFF viết thành cặp của nó. f.length là 0, JavaScript cho
// 1.
func (*String) FromCodePoint(m *runtime.Machine, arguments ...value.Value) value.Value {
	units := make([]uint16, 0, len(arguments))
	for _, a := range arguments {
		n, err := runtime.NumberOf(m, a)
		if err != nil {
			return value.Error(err)
		}
		if n != math.Trunc(n) || n < 0 || n > 0x10FFFF { // NaN khác chính nó; vô cực ngoài khoảng
			return value.RangeError("invalid code point %s", runtime.NumberText(n))
		}
		if point := rune(n); point < 0x10000 {
			units = append(units, uint16(point))
		} else {
			point -= 0x10000
			units = append(units, uint16(0xD800+point>>10), uint16(0xDC00+point&0x3FF))
		}
	}
	return builtText(value.EncodeUnits(units))
}

// StringPrototype là chữ của một giá trị chuỗi, như String.prototype của JavaScript (18/12/2026, dời từ bảng
// stringMethods của runtime): "a".slice(1) là Slice với this là "a". Mỗi chữ nhận máy, this, rồi đúng các đối số
// JavaScript khai; vm đưa struct này vào máy (Prototypes). Vị trí và độ dài đếm bằng đơn vị UTF-16 (core/value/text.go).
// Đối số đổi theo đúng thứ tự JavaScript đổi, nên một valueOf riêng chạy đúng chỗ, đúng số lần. Không có RegExp: tham
// số mẫu là chuỗi.
//
// Cửa StructFor đếm cái một chữ làm ra (trừ khi nó là this hay một khúc của nó); năng lượng cho việc một chữ làm trên
// một chuỗi dài là của chính chữ ấy: chữ đi bằng con trỏ tính phần đã đi (Take), chữ chỉ chép tính theo chữ làm ra
// (making), chữ khác theo các chuỗi nó đọc (reading).
type StringPrototype struct{}

// At là s.at(i): i âm đếm từ cuối (độ dài: một lượt chạy nhớ nó); ngoài chuỗi là undefined.
func (*StringPrototype) At(m *runtime.Machine, this, index value.Value) value.Value {
	n, err := integer(m, index)
	if err != nil {
		return value.Error(err)
	}
	var local runtime.TextMemo
	t := m.Text(this.String(), &local)
	if n < 0 {
		n += float64(t.Length())
	}
	result := value.Undefined()
	if unit, _, ok := unitAtNumber(t, n); ok {
		result = value.String(value.UnitString(unit))
	}
	return spend(m, t.Take(), result)
}

// CharAt là s.charAt(i): ngoài chuỗi là "". Đọc bằng con trỏ: s.charAt(i) lần lượt đi tiếp từ chỗ trước.
func (*StringPrototype) CharAt(m *runtime.Machine, this, index value.Value) value.Value {
	n, err := integer(m, index)
	if err != nil {
		return value.Error(err)
	}
	var local runtime.TextMemo
	t := m.Text(this.String(), &local)
	result := value.String("")
	if unit, _, ok := unitAtNumber(t, n); ok {
		result = value.String(value.UnitString(unit))
	}
	return spend(m, t.Take(), result)
}

// CharCodeAt là s.charCodeAt(i): ngoài chuỗi là NaN.
func (*StringPrototype) CharCodeAt(m *runtime.Machine, this, index value.Value) value.Value {
	n, err := integer(m, index)
	if err != nil {
		return value.Error(err)
	}
	var local runtime.TextMemo
	t := m.Text(this.String(), &local)
	result := value.Number(math.NaN())
	if unit, _, ok := unitAtNumber(t, n); ok {
		result = value.Number(float64(unit))
	}
	return spend(m, t.Take(), result)
}

// CodePointAt là s.codePointAt(i): một nửa cao có nửa thấp theo sau là cả ký tự; ngoài chuỗi là undefined.
func (*StringPrototype) CodePointAt(m *runtime.Machine, this, index value.Value) value.Value {
	n, err := integer(m, index)
	if err != nil {
		return value.Error(err)
	}
	var local runtime.TextMemo
	t := m.Text(this.String(), &local)
	result := value.Undefined()
	if unit, at, ok := unitAtNumber(t, n); ok {
		result = value.Number(float64(unit))
		if unit >= 0xD800 && unit < 0xDC00 {
			if low, ok := t.UnitAt(at + 1); ok && low >= 0xDC00 && low < 0xE000 {
				result = value.Number(float64(0x10000 + (rune(unit)-0xD800)<<10 + (rune(low) - 0xDC00)))
			}
		}
	}
	return spend(m, t.Take(), result)
}

// Concat là s.concat(…): nhận bao nhiêu đối số cũng được, nên khai ...Value; all là this rồi các đối số.
func (*StringPrototype) Concat(m *runtime.Machine, all ...value.Value) value.Value {
	this, pieces := all[0], all[1:]
	s := this.String()
	for _, item := range pieces {
		piece, err := runtime.Text(m, item)
		if err != nil {
			return value.Error(err)
		}
		if len(s)+len(piece) > runtime.MaxStringLength {
			return runtime.TooLong()
		}
		if failure := m.Room(uint64(len(s) + len(piece))); failure.IsInvalid() {
			return failure
		}
		s = value.ConcatText(s, piece)
	}
	return making(m, value.String(s), this, pieces...)
}

// Includes là s.includes(search, position).
func (*StringPrototype) Includes(m *runtime.Machine, this, search, position value.Value) value.Value {
	s := this.String()
	needle, from, err := searchAndPosition(m, s, search, position, 0)
	if err != nil {
		return value.Error(err)
	}
	return reading(m, value.Boolean(value.UnitIndex(s, needle, from) >= 0), 0, 0, this, search, position)
}

// IndexOf là s.indexOf(search, position).
func (*StringPrototype) IndexOf(m *runtime.Machine, this, search, position value.Value) value.Value {
	s := this.String()
	needle, from, err := searchAndPosition(m, s, search, position, 0)
	if err != nil {
		return value.Error(err)
	}
	return reading(m, value.Number(float64(value.UnitIndex(s, needle, from))), 0, 0, this, search, position)
}

// StartsWith là s.startsWith(search, position): chỉ đi tới position rồi bằng độ dài của search (con trỏ), không đếm
// độ dài của s.
func (*StringPrototype) StartsWith(m *runtime.Machine, this, search, position value.Value) value.Value {
	needle, err := runtime.Text(m, search)
	if err != nil {
		return value.Error(err)
	}
	start := 0.0
	if !position.IsUndefined() {
		if start, err = integer(m, position); err != nil {
			return value.Error(err)
		}
	}
	var local, searchLocal runtime.TextMemo
	t, ts := m.Text(this.String(), &local), m.Text(needle, &searchLocal)
	text := t.Text()
	from := atMost(max(start, 0), len(text)) // âm là 0; một chuỗi không có nhiều đơn vị hơn byte
	searchLength := ts.Length()
	at, reached, cutStart := t.Offset(from)
	result := false
	if reached < from { // position sau cuối: chỉ "" khớp ở đó
		result = searchLength == 0
	} else if to, reachedEnd, cutEnd := t.Offset(from + searchLength); reachedEnd == from+searchLength {
		if !cutStart && !cutEnd {
			result = text[at:to] == needle
		} else {
			result = t.Slice(from, from+searchLength) == needle
		}
	}
	return spend(m, t.Take()+ts.Take(), value.Boolean(result))
}

// EndsWith là s.endsWith(search, end): độ dài của s (một lượt chạy nhớ nó), rồi đi tới end − độ dài của search.
func (*StringPrototype) EndsWith(m *runtime.Machine, this, search, end value.Value) value.Value {
	needle, err := runtime.Text(m, search)
	if err != nil {
		return value.Error(err)
	}
	position := math.Inf(1)
	if !end.IsUndefined() {
		if position, err = integer(m, end); err != nil {
			return value.Error(err)
		}
	}
	var local, searchLocal runtime.TextMemo
	t, ts := m.Text(this.String(), &local), m.Text(needle, &searchLocal)
	last := clampIndex(position, t.Length())
	first := last - ts.Length()
	result := first >= 0 && t.Slice(first, last) == needle
	return spend(m, t.Take()+ts.Take(), value.Boolean(result))
}

// LastIndexOf là s.lastIndexOf(search, position): vị trí là NaN (hay vắng) thì tìm từ cuối. Đi từng ký tự cả với
// ASCII (2,5 ns/B).
func (*StringPrototype) LastIndexOf(m *runtime.Machine, this, search, position value.Value) value.Value {
	s := this.String()
	needle, err := runtime.Text(m, search)
	if err != nil {
		return value.Error(err)
	}
	n, err := runtime.NumberOf(m, position)
	if err != nil {
		return value.Error(err)
	}
	length := value.UnitLength(s)
	from := length
	if n == n {
		from = clampIndex(n, length)
	}
	return reading(m, value.Number(float64(value.UnitLastIndex(s, needle, from))), 1, 0, this, search, position)
}

// IsWellFormed là s.isWellFormed(): không có nửa cặp nào đứng một mình.
func (*StringPrototype) IsWellFormed(m *runtime.Machine, this value.Value) value.Value {
	return reading(m, value.Boolean(!value.HasLoneSurrogate(this.String())), 0, 0, this)
}

// ToWellFormed là s.toWellFormed(): mỗi nửa cặp đứng một mình thành U+FFFD.
func (*StringPrototype) ToWellFormed(m *runtime.Machine, this value.Value) value.Value {
	s := this.String()
	if !value.HasLoneSurrogate(s) {
		return reading(m, this, 0, 0, this)
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if _, ok := value.LoneSurrogateAt(s, i); ok {
			b.WriteString("\uFFFD")
			i += 3
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return reading(m, value.String(b.String()), 0, 0, this)
}

// PadStart là s.padStart(maxLength, fill).
func (*StringPrototype) PadStart(m *runtime.Machine, this, maxLength, fill value.Value) value.Value {
	return making(m, pad(m, this, maxLength, fill, true), this, maxLength, fill)
}

// PadEnd là s.padEnd(maxLength, fill).
func (*StringPrototype) PadEnd(m *runtime.Machine, this, maxLength, fill value.Value) value.Value {
	return making(m, pad(m, this, maxLength, fill, false), this, maxLength, fill)
}

// Repeat là s.repeat(count): count âm hay vô cực là RangeError.
func (*StringPrototype) Repeat(m *runtime.Machine, this, count value.Value) value.Value {
	s := this.String()
	n, err := integer(m, count)
	if err != nil {
		return value.Error(err)
	}
	if n < 0 || math.IsInf(n, 1) {
		return value.RangeError("invalid count value: %s", runtime.NumberText(n))
	}
	if n == 0 || s == "" {
		return making(m, value.String(""), this, count)
	}
	if n > float64(runtime.MaxStringLength/len(s)) {
		return runtime.TooLong()
	}
	if failure := m.Room(uint64(len(s)) * uint64(n)); failure.IsInvalid() {
		return failure
	}
	return making(m, value.String(value.MergeSurrogates(strings.Repeat(s, int(n)))), this, count)
}

// Replace là s.replace(search, replacement): chỗ khớp đầu tiên.
func (*StringPrototype) Replace(m *runtime.Machine, this, search, replacement value.Value) value.Value {
	return reading(m, replace(m, this, search, replacement, false), 0, 0, this, search, replacement)
}

// ReplaceAll là s.replaceAll(search, replacement): mọi chỗ khớp; chuỗi rỗng khớp ở mọi vị trí.
func (*StringPrototype) ReplaceAll(m *runtime.Machine, this, search, replacement value.Value) value.Value {
	return reading(m, replace(m, this, search, replacement, true), 0, 0, this, search, replacement)
}

// Slice là s.slice(start, end): hai đầu không âm thì chỉ đi tới end (slice(1) không đi gì ngoài một đơn vị); một đầu
// âm mới cần độ dài (con trỏ).
func (*StringPrototype) Slice(m *runtime.Machine, this, start, end value.Value) value.Value {
	from, err := integer(m, start)
	if err != nil {
		return value.Error(err)
	}
	to := math.Inf(1)
	if !end.IsUndefined() {
		if to, err = integer(m, end); err != nil {
			return value.Error(err)
		}
	}
	var local runtime.TextMemo
	t := m.Text(this.String(), &local)
	size := len(t.Text())
	var out string
	if end.IsUndefined() && from >= 0 {
		out = sliceFrom(t, atMost(from, size))
	} else if from >= 0 && to >= 0 {
		out = t.Slice(atMost(from, size), atMost(to, size))
	} else {
		length := t.Length()
		out = t.Slice(relativeIndex(from, length), relativeIndex(to, length))
	}
	return spend(m, t.Take(), value.String(out))
}

// Split là s.split(separator, limit): giới hạn đổi trước dấu ngăn, như JavaScript; dấu ngăn rỗng tách từng đơn vị (một
// emoji thành hai nửa).
func (*StringPrototype) Split(m *runtime.Machine, this, separator, limit value.Value) value.Value {
	result := split(m, this, separator, limit)
	pieces := uint64(0)
	if !result.IsInvalid() {
		pieces = uint64(result.Length()) * pieceUnits
	}
	return reading(m, result, 0, pieces, this, separator, limit)
}

// Substr là s.substr(start, length): start âm đếm từ cuối.
func (*StringPrototype) Substr(m *runtime.Machine, this, start, length value.Value) value.Value {
	s := this.String()
	size := value.UnitLength(s)
	n, err := integer(m, start)
	if err != nil {
		return value.Error(err)
	}
	from := relativeIndex(n, size)
	count := float64(size)
	if !length.IsUndefined() {
		if count, err = integer(m, length); err != nil {
			return value.Error(err)
		}
	}
	count = math.Max(0, math.Min(count, float64(size)))
	to := min(from+int(count), size)
	return reading(m, value.String(value.UnitSlice(s, from, to)), 0, 0, this, start, length)
}

// Substring là s.substring(start, end): âm là 0, hai đầu đổi chỗ khi start lớn hơn.
func (*StringPrototype) Substring(m *runtime.Machine, this, start, end value.Value) value.Value {
	n, err := integer(m, start)
	if err != nil {
		return value.Error(err)
	}
	e := math.Inf(1)
	if !end.IsUndefined() {
		if e, err = integer(m, end); err != nil {
			return value.Error(err)
		}
	}
	var local runtime.TextMemo
	t := m.Text(this.String(), &local)
	// kẹp ở số byte, không ở độ dài: một đầu sau cuối cho cùng kết quả (con trỏ), nên không phải đếm
	size := len(t.Text())
	from, to := clampIndex(n, size), clampIndex(e, size)
	out := t.Slice(min(from, to), max(from, to))
	return spend(m, t.Take(), value.String(out))
}

// ToLowerCase là s.toLowerCase() (lowerText, bên dưới). Đi từng ký tự cả với ASCII (1,65 ns/B).
func (*StringPrototype) ToLowerCase(m *runtime.Machine, this value.Value) value.Value {
	return reading(m, value.String(lowerText(this.String())), 2, 0, this)
}

// ToUpperCase là s.toUpperCase() (upperText, bên dưới). Đi từng ký tự cả với ASCII.
func (*StringPrototype) ToUpperCase(m *runtime.Machine, this value.Value) value.Value {
	return reading(m, value.String(upperText(this.String())), 2, 0, this)
}

// ToString là s.toString(): chính s.
func (*StringPrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	return making(m, this, this)
}

// ValueOf là s.valueOf(): chính s.
func (*StringPrototype) ValueOf(m *runtime.Machine, this value.Value) value.Value {
	return making(m, this, this)
}

// Trim là s.trim(): bỏ khoảng trắng hai đầu.
func (*StringPrototype) Trim(m *runtime.Machine, this value.Value) value.Value {
	return reading(m, value.String(value.TrimSpace(this.String())), 0, 0, this)
}

// TrimStart là s.trimStart(); TrimLeft là tên cũ của nó.
func (*StringPrototype) TrimStart(m *runtime.Machine, this value.Value) value.Value {
	return reading(m, value.String(value.TrimSpaceLeft(this.String())), 0, 0, this)
}

func (p *StringPrototype) TrimLeft(m *runtime.Machine, this value.Value) value.Value {
	return p.TrimStart(m, this)
}

// TrimEnd là s.trimEnd(); TrimRight là tên cũ của nó.
func (*StringPrototype) TrimEnd(m *runtime.Machine, this value.Value) value.Value {
	return reading(m, value.String(value.TrimSpaceRight(this.String())), 0, 0, this)
}

func (p *StringPrototype) TrimRight(m *runtime.Machine, this value.Value) value.Value {
	return p.TrimEnd(m, this)
}

// Cách làm của các chữ của chuỗi (string.go): năng lượng, và phần chung của các chữ.

// pieceUnits là một mảnh split làm ra (một chỗ của nó: 10–40 ns với split(""), theo GC của mảng; chuỗi không cấp phát),
// matchUnits một chỗ khớp replace thay (30–150 ns, theo GC của mảng chỗ khớp): việc của chúng theo số mảnh, số chỗ
// khớp, không theo số byte đọc.
const (
	pieceUnits = 4
	matchUnits = 15
)

// unitAtNumber là đơn vị UTF-16 ở chỉ số n của chuỗi t nhớ (một số nguyên đã đổi, có thể âm hay vô cực), chỉ số ấy, và
// nó có không.
func unitAtNumber(t *runtime.TextMemo, n float64) (uint16, int, bool) {
	if n < 0 || n >= float64(len(t.Text())) {
		return 0, 0, false
	}
	unit, ok := t.UnitAt(int(n))
	return unit, int(n), ok
}

// sliceFrom là các đơn vị từ start tới cuối (0 ≤ start): không cần độ dài, con trỏ của t dời tới start.
func sliceFrom(t *runtime.TextMemo, start int) string {
	text := t.Text()
	from, reached, cut := t.Offset(start)
	switch {
	case reached < start:
		return ""
	case cut:
		return value.EncodeUnits(value.Units(text)[start:])
	}
	return text[from:]
}

// given là tổng độ dài của this và các đối số đã là chuỗi khi được đưa (một chuỗi để tìm, một dấu tách), chưa đổi.
func given(this value.Value, arguments []value.Value) int {
	n := len(this.String())
	for _, argument := range arguments {
		if argument.IsString() {
			n += len(argument.String())
		}
	}
	return n
}

// reading tính năng lượng một chữ đọc this và các chuỗi nó được đưa, cộng pieces (mảnh split làm ra); slow là số byte
// ASCII một đơn vị của chữ đi từng ký tự cả với ASCII (0: như chữ khác). Dưới runtime.SmallText là giá của lệnh; từ
// đó mới hỏi s có phải ASCII không.
func reading(m *runtime.Machine, result value.Value, slow int, pieces uint64, this value.Value, arguments ...value.Value) value.Value {
	n := given(this, arguments)
	if n < runtime.SmallText {
		return spend(m, pieces, result)
	}
	ascii := value.IsASCII(this.String())
	if slow > 0 && ascii {
		return spend(m, pieces+uint64(n/slow), result)
	}
	return spend(m, pieces+runtime.TextReading(n, ascii), result)
}

// making tính năng lượng một chữ chỉ chép cái nó làm ra (concat, repeat, padStart, padEnd, toString, valueOf): theo chữ
// làm ra, như đọc một chuỗi ASCII (chép, rồi tìm nửa cặp để ghép: 0,5 ns/B), không theo chữ được đưa.
func making(m *runtime.Machine, result value.Value, this value.Value, arguments ...value.Value) value.Value {
	made := 0
	if result.IsString() {
		made = len(result.String())
	}
	if given(this, arguments) < runtime.SmallText && made < runtime.SmallText {
		return result
	}
	return spend(m, runtime.TextReading(made, true), result)
}

// ---- phần chung của các chữ ----

// searchAndPosition đổi chuỗi cần tìm rồi vị trí (kẹp vào 0..length; vắng thì whenAbsent), theo thứ tự của includes,
// indexOf.
func searchAndPosition(m *runtime.Machine, s string, search, position value.Value, whenAbsent int) (string, int, error) {
	needle, err := runtime.Text(m, search)
	if err != nil {
		return "", 0, err
	}
	length := value.UnitLength(s)
	from := whenAbsent
	if !position.IsUndefined() {
		n, err := integer(m, position)
		if err != nil {
			return "", 0, err
		}
		from = clampIndex(n, length)
	}
	return needle, from, nil
}

// atMost là một chỉ số không âm (n ≥ 0, có thể vô cực) kẹp ở limit: một chuỗi không có nhiều đơn vị hơn byte, nên kẹp
// ở số byte rồi đi là đủ, không cần độ dài.
func atMost(n float64, limit int) int {
	if n >= float64(limit) {
		return limit
	}
	return int(n)
}

// pad là s.padStart(maxLength, fill) và s.padEnd: fill lặp lại rồi cắt (theo đơn vị) cho đủ maxLength. fill chỉ được
// đổi khi phải đệm, như JavaScript.
func pad(m *runtime.Machine, this, maxLength, fillValue value.Value, atStart bool) value.Value {
	s := this.String()
	n, err := integer(m, maxLength)
	if err != nil {
		return value.Error(err)
	}
	length := value.UnitLength(s)
	if n <= float64(length) {
		return this
	}
	fill := " "
	if !fillValue.IsUndefined() {
		if fill, err = runtime.Text(m, fillValue); err != nil {
			return value.Error(err)
		}
	}
	if fill == "" {
		return this
	}
	if n > runtime.MaxStringLength {
		return runtime.TooLong()
	}
	missing := int(n) - length
	fillLength := value.UnitLength(fill)
	if failure := m.Room(uint64(len(s)) + uint64(missing/fillLength+1)*uint64(len(fill))); failure.IsInvalid() {
		return failure
	}
	filler := strings.Repeat(fill, missing/fillLength) + value.UnitSlice(fill, 0, missing%fillLength)
	if len(filler)+len(s) > runtime.MaxStringLength {
		return runtime.TooLong()
	}
	if atStart {
		return value.String(value.MergeSurrogates(filler + s))
	}
	return value.String(value.MergeSurrogates(s + filler))
}

// replace là s.replace(search, replacement) và s.replaceAll: replacement là một hàm (gọi với chữ khớp, vị trí, cả
// chuỗi, mỗi chỗ khớp một lần theo thứ tự) hay một chuỗi có $$, $&, $` và $'.
func replace(m *runtime.Machine, this, searchValue, replaceValue value.Value, all bool) value.Value {
	s := this.String()
	search, err := runtime.Text(m, searchValue)
	if err != nil {
		return value.Error(err)
	}
	functional := replaceValue.IsFunction()
	var replacement string
	if !functional {
		if replacement, err = runtime.Text(m, replaceValue); err != nil {
			return value.Error(err)
		}
	}
	text, needle := newUnitText(s), newUnitText(search)
	pattern := needle.allUnits()
	var positions []int
	g := runtime.NewGrower(m)
	for at := text.index(needle, pattern, 0); at >= 0; {
		positions = append(positions, at)
		if failure := g.Fits(uint64(len(positions)) * 8); failure.IsInvalid() {
			return failure
		}
		if !all {
			break
		}
		at = text.index(needle, pattern, at+max(1, len(pattern)))
	}
	if positions == nil {
		return this
	}
	if failure := m.Spend(uint64(len(positions)) * matchUnits); failure.IsInvalid() {
		return failure
	}
	var b strings.Builder
	end := 0
	buffer := make([]value.Value, 3)
	for _, at := range positions {
		b.WriteString(text.slice(end, at))
		if functional {
			buffer[0], buffer[1], buffer[2] = value.String(search), value.Number(float64(at)), this
			result := m.Callback(replaceValue, buffer...)
			if result.IsInvalid() {
				return result
			}
			piece, err := runtime.Text(m, result)
			if err != nil {
				return value.Error(err)
			}
			b.WriteString(piece)
		} else {
			b.WriteString(substitution(text, search, at, len(pattern), replacement))
		}
		if b.Len() > runtime.MaxStringLength {
			return runtime.TooLong()
		}
		if failure := g.Fits(uint64(len(positions))*8 + uint64(b.Len())); failure.IsInvalid() {
			return failure
		}
		end = at + len(pattern)
	}
	b.WriteString(text.slice(end, text.length()))
	if b.Len() > runtime.MaxStringLength {
		return runtime.TooLong()
	}
	return value.String(value.MergeSurrogates(b.String()))
}

// substitution là GetSubstitution không có nhóm bắt: $$ là $, $& là chữ khớp, $` là phần trước, $' là phần sau; mọi
// $ khác (kể cả $1, $<) giữ nguyên.
func substitution(text unitText, matched string, at, matchLength int, replacement string) string {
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
			b.WriteString(text.slice(0, at))
		case '\'':
			b.WriteString(text.slice(min(at+matchLength, text.length()), text.length()))
		default:
			b.WriteByte('$')
			continue
		}
		i++
	}
	return b.String()
}

// split là s.split(separator, limit) không tính năng lượng (Split tính).
func split(m *runtime.Machine, this, separatorValue, limitValue value.Value) value.Value {
	s := this.String()
	limit := uint32(math.MaxUint32)
	if !limitValue.IsUndefined() {
		n, err := runtime.NumberOf(m, limitValue)
		if err != nil {
			return value.Error(err)
		}
		limit = toUint32(n)
	}
	separator, err := runtime.Text(m, separatorValue)
	if err != nil {
		return value.Error(err)
	}
	switch {
	case limit == 0:
		return value.Array()
	case separatorValue.IsUndefined():
		return value.Array(this)
	}
	text, needle := newUnitText(s), newUnitText(separator)
	if separator == "" {
		count := min(int(min(limit, math.MaxInt32)), text.length())
		if failure := m.Room(uint64(count) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		parts := make([]value.Value, count)
		for i := range count {
			parts[i] = value.String(text.slice(i, i+1))
		}
		return value.ArrayOf(parts)
	}
	if s == "" {
		return value.Array(this)
	}
	pattern := needle.allUnits()
	var parts []value.Value
	start := 0
	g := runtime.NewGrower(m)
	for at := text.index(needle, pattern, 0); at >= 0; at = text.index(needle, pattern, start) {
		parts = append(parts, value.String(text.slice(start, at)))
		if failure := g.Fits(uint64(len(parts)) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		if uint32(len(parts)) == limit {
			return value.ArrayOf(parts)
		}
		start = at + len(pattern)
	}
	parts = append(parts, value.String(text.slice(start, text.length())))
	return value.ArrayOf(parts)
}

// unitText là một chuỗi đọc nhiều lần theo đơn vị (split, replace): ASCII đọc thẳng byte, chuỗi khác đổi ra đơn vị một
// lần, để mỗi lần tìm và cắt không phải đi lại từ đầu.
type unitText struct {
	s     string
	ascii bool
	u     []uint16 // nil khi ASCII
}

func newUnitText(s string) unitText {
	t := unitText{s: s, ascii: value.IsASCII(s)}
	if !t.ascii {
		t.u = value.Units(s)
	}
	return t
}

func (t unitText) length() int {
	if t.ascii {
		return len(t.s)
	}
	return len(t.u)
}

func (t unitText) slice(a, b int) string {
	if a >= b {
		return ""
	}
	if t.ascii {
		return t.s[a:b]
	}
	return value.EncodeUnits(t.u[a:b])
}

// allUnits là mọi đơn vị của t, kể cả khi t là ASCII (để so với một chuỗi không ASCII).
func (t unitText) allUnits() []uint16 {
	if !t.ascii {
		return t.u
	}
	out := make([]uint16, len(t.s))
	for i := 0; i < len(t.s); i++ {
		out[i] = uint16(t.s[i])
	}
	return out
}

// index là vị trí đầu tiên của needle (pattern là needle.allUnits()) trong t từ from trở đi, -1 khi không có.
func (t unitText) index(needle unitText, pattern []uint16, from int) int {
	if from > t.length() {
		return -1
	}
	if t.ascii {
		if !needle.ascii {
			return -1 // needle có một đơn vị ngoài ASCII, t không có
		}
		i := strings.Index(t.s[from:], needle.s)
		if i < 0 {
			return -1
		}
		return from + i
	}
	for at := from; at+len(pattern) <= len(t.u); at++ {
		if value.EqualUnits(t.u[at:at+len(pattern)], pattern) {
			return at
		}
	}
	return -1
}

// builtText là s đã dựng, hay lỗi khi nó dài quá runtime.MaxStringLength.
func builtText(s string) value.Value {
	if len(s) > runtime.MaxStringLength {
		return runtime.TooLong()
	}
	return value.String(s)
}

// toUpperCase and toLowerCase as JavaScript gives them (from engine2, 18/11/2026; checked against node): Unicode's full case
// mappings, a character to as many as it maps to ("ß" is "SS", "ﬁ" "FI", "İ" lower "i̇"), and the final sigma of
// lowercase ("ΑΣ" is "ας"). Go's strings.ToUpper and strings.ToLower map one character to one, so "ß" stayed "ß".
// upperDifferences and lowerDifferences (below) hold what node gives where Go's one-to-one mapping differs, taken once from node v22.20.0 (Unicode
// 16.0) and kept as it is, so a character Unicode added after Go's tables maps as node maps it too. A text of ASCII alone takes Go's fast path; a
// byte of no character (a lone surrogate's) is kept as it is, as JavaScript keeps a lone surrogate.

// upperText is s.toUpperCase().
func upperText(s string) string {
	if value.IsASCII(s) {
		return strings.ToUpper(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for at := 0; at < len(s); {
		if c := s[at]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b.WriteByte(c)
			at++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[at:])
		switch mapped, special := lookUp(&upperMarks, upperDifferences, r); {
		case r == utf8.RuneError && size == 1:
			b.WriteByte(s[at])
		case special:
			b.WriteString(mapped)
		default:
			b.WriteRune(unicode.ToUpper(r))
		}
		at += size
	}
	return b.String()
}

// lowerText is s.toLowerCase(): Σ is ς where it ends a word, a cased letter before it and none after it, the
// characters case ignores passed over both ways (Unicode's Final_Sigma), σ anywhere else.
func lowerText(s string) string {
	if value.IsASCII(s) {
		return strings.ToLower(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for at := 0; at < len(s); {
		if c := s[at]; c < utf8.RuneSelf {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
			at++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[at:])
		switch mapped, special := lookUp(&lowerMarks, lowerDifferences, r); {
		case r == utf8.RuneError && size == 1:
			b.WriteByte(s[at])
		case r == 0x03A3 && finalSigma(s, at, at+size): // capital sigma
			b.WriteRune(0x03C2) // final sigma
		case special:
			b.WriteString(mapped)
		default:
			b.WriteRune(unicode.ToLower(r))
		}
		at += size
	}
	return b.String()
}

// upperMarks and lowerMarks mark the code points of the basic plane the tables hold, so a character is looked up in a
// map only where it may be: a lookup of each character made a text of Vietnamese two and a half times as slow to
// convert as Go's one-to-one mapping.
var upperMarks, lowerMarks = planeMarks(upperDifferences), planeMarks(lowerDifferences)

func planeMarks(table map[rune]string) (marks [0x10000 / 64]uint64) {
	for r := range table {
		if r <= 0xFFFF {
			marks[r>>6] |= 1 << (r & 63)
		}
	}
	return marks
}

// lookUp is what table maps r to, when it does.
func lookUp(marks *[0x10000 / 64]uint64, table map[rune]string, r rune) (string, bool) {
	if r <= 0xFFFF && marks[r>>6]&(1<<(r&63)) == 0 {
		return "", false
	}
	mapped, ok := table[r]
	return mapped, ok
}

// finalSigma reports whether the Σ at s[start:end] ends a word: a cased letter before it and none after it, each
// looked for past the characters case ignores.
func finalSigma(s string, start, end int) bool {
	before := false
	for at := start; at > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:at])
		at -= size
		if caseIgnorable(r) {
			continue
		}
		before = cased(r)
		break
	}
	if !before {
		return false
	}
	for at := end; at < len(s); {
		r, size := utf8.DecodeRuneInString(s[at:])
		at += size
		if caseIgnorable(r) {
			continue
		}
		return !cased(r)
	}
	return true
}

// cased is Unicode's Cased: a lowercase letter, an uppercase one, a titlecase one, Other_Lowercase, Other_Uppercase.
func cased(r rune) bool {
	return unicode.IsLower(r) || unicode.IsUpper(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

// caseIgnorable is Unicode's Case_Ignorable: a nonspacing or enclosing mark, a format character, a modifier letter or
// symbol, or a character whose Word_Break is MidLetter, MidNumLet or Single_Quote.
func caseIgnorable(r rune) bool {
	switch r {
	// Word_Break MidLetter, MidNumLet and Single_Quote
	case 0x0027, 0x002E, 0x003A, 0x00B7, 0x0387, 0x055F, 0x05F4, 0x2018, 0x2019, 0x2024, 0x2027, 0xFE13, 0xFE52,
		0xFE55, 0xFF07, 0xFF0E, 0xFF1A:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// A fixed table, taken once from node v22.20.0 (ICU 77.1, Unicode 16.0) against Go's unicode 15.0.0: the case mappings
// node gives where Go's one-to-one mapping differs (upperText, lowerText above). Edited by hand when a Unicode version moves.

// upperDifferences and lowerDifferences are the code points whose toUpperCase and toLowerCase, as node gives them
// (Unicode's full mappings, SpecialCasing.txt's unconditional ones among them), are not what Go's one-to-one
// unicode.ToUpper and unicode.ToLower give: 129 and 28 of them (upperText, lowerText). Final sigma is finalSigma's rule.
var upperDifferences = map[rune]string{
	0x00DF:  "SS",
	0x0149:  "\u02BCN",
	0x019B:  "\uA7DC",
	0x01F0:  "J\u030C",
	0x0264:  "\uA7CB",
	0x0390:  "\u0399\u0308\u0301",
	0x03B0:  "\u03A5\u0308\u0301",
	0x0587:  "\u0535\u0552",
	0x1C8A:  "\u1C89",
	0x1E96:  "H\u0331",
	0x1E97:  "T\u0308",
	0x1E98:  "W\u030A",
	0x1E99:  "Y\u030A",
	0x1E9A:  "A\u02BE",
	0x1F50:  "\u03A5\u0313",
	0x1F52:  "\u03A5\u0313\u0300",
	0x1F54:  "\u03A5\u0313\u0301",
	0x1F56:  "\u03A5\u0313\u0342",
	0x1F80:  "\u1F08\u0399",
	0x1F81:  "\u1F09\u0399",
	0x1F82:  "\u1F0A\u0399",
	0x1F83:  "\u1F0B\u0399",
	0x1F84:  "\u1F0C\u0399",
	0x1F85:  "\u1F0D\u0399",
	0x1F86:  "\u1F0E\u0399",
	0x1F87:  "\u1F0F\u0399",
	0x1F88:  "\u1F08\u0399",
	0x1F89:  "\u1F09\u0399",
	0x1F8A:  "\u1F0A\u0399",
	0x1F8B:  "\u1F0B\u0399",
	0x1F8C:  "\u1F0C\u0399",
	0x1F8D:  "\u1F0D\u0399",
	0x1F8E:  "\u1F0E\u0399",
	0x1F8F:  "\u1F0F\u0399",
	0x1F90:  "\u1F28\u0399",
	0x1F91:  "\u1F29\u0399",
	0x1F92:  "\u1F2A\u0399",
	0x1F93:  "\u1F2B\u0399",
	0x1F94:  "\u1F2C\u0399",
	0x1F95:  "\u1F2D\u0399",
	0x1F96:  "\u1F2E\u0399",
	0x1F97:  "\u1F2F\u0399",
	0x1F98:  "\u1F28\u0399",
	0x1F99:  "\u1F29\u0399",
	0x1F9A:  "\u1F2A\u0399",
	0x1F9B:  "\u1F2B\u0399",
	0x1F9C:  "\u1F2C\u0399",
	0x1F9D:  "\u1F2D\u0399",
	0x1F9E:  "\u1F2E\u0399",
	0x1F9F:  "\u1F2F\u0399",
	0x1FA0:  "\u1F68\u0399",
	0x1FA1:  "\u1F69\u0399",
	0x1FA2:  "\u1F6A\u0399",
	0x1FA3:  "\u1F6B\u0399",
	0x1FA4:  "\u1F6C\u0399",
	0x1FA5:  "\u1F6D\u0399",
	0x1FA6:  "\u1F6E\u0399",
	0x1FA7:  "\u1F6F\u0399",
	0x1FA8:  "\u1F68\u0399",
	0x1FA9:  "\u1F69\u0399",
	0x1FAA:  "\u1F6A\u0399",
	0x1FAB:  "\u1F6B\u0399",
	0x1FAC:  "\u1F6C\u0399",
	0x1FAD:  "\u1F6D\u0399",
	0x1FAE:  "\u1F6E\u0399",
	0x1FAF:  "\u1F6F\u0399",
	0x1FB2:  "\u1FBA\u0399",
	0x1FB3:  "\u0391\u0399",
	0x1FB4:  "\u0386\u0399",
	0x1FB6:  "\u0391\u0342",
	0x1FB7:  "\u0391\u0342\u0399",
	0x1FBC:  "\u0391\u0399",
	0x1FC2:  "\u1FCA\u0399",
	0x1FC3:  "\u0397\u0399",
	0x1FC4:  "\u0389\u0399",
	0x1FC6:  "\u0397\u0342",
	0x1FC7:  "\u0397\u0342\u0399",
	0x1FCC:  "\u0397\u0399",
	0x1FD2:  "\u0399\u0308\u0300",
	0x1FD3:  "\u0399\u0308\u0301",
	0x1FD6:  "\u0399\u0342",
	0x1FD7:  "\u0399\u0308\u0342",
	0x1FE2:  "\u03A5\u0308\u0300",
	0x1FE3:  "\u03A5\u0308\u0301",
	0x1FE4:  "\u03A1\u0313",
	0x1FE6:  "\u03A5\u0342",
	0x1FE7:  "\u03A5\u0308\u0342",
	0x1FF2:  "\u1FFA\u0399",
	0x1FF3:  "\u03A9\u0399",
	0x1FF4:  "\u038F\u0399",
	0x1FF6:  "\u03A9\u0342",
	0x1FF7:  "\u03A9\u0342\u0399",
	0x1FFC:  "\u03A9\u0399",
	0xA7CD:  "\uA7CC",
	0xA7DB:  "\uA7DA",
	0xFB00:  "FF",
	0xFB01:  "FI",
	0xFB02:  "FL",
	0xFB03:  "FFI",
	0xFB04:  "FFL",
	0xFB05:  "ST",
	0xFB06:  "ST",
	0xFB13:  "\u0544\u0546",
	0xFB14:  "\u0544\u0535",
	0xFB15:  "\u0544\u053B",
	0xFB16:  "\u054E\u0546",
	0xFB17:  "\u0544\u053D",
	0x10D70: "\U00010D50",
	0x10D71: "\U00010D51",
	0x10D72: "\U00010D52",
	0x10D73: "\U00010D53",
	0x10D74: "\U00010D54",
	0x10D75: "\U00010D55",
	0x10D76: "\U00010D56",
	0x10D77: "\U00010D57",
	0x10D78: "\U00010D58",
	0x10D79: "\U00010D59",
	0x10D7A: "\U00010D5A",
	0x10D7B: "\U00010D5B",
	0x10D7C: "\U00010D5C",
	0x10D7D: "\U00010D5D",
	0x10D7E: "\U00010D5E",
	0x10D7F: "\U00010D5F",
	0x10D80: "\U00010D60",
	0x10D81: "\U00010D61",
	0x10D82: "\U00010D62",
	0x10D83: "\U00010D63",
	0x10D84: "\U00010D64",
	0x10D85: "\U00010D65",
}

var lowerDifferences = map[rune]string{
	0x0130:  "i\u0307",
	0x1C89:  "\u1C8A",
	0xA7CB:  "\u0264",
	0xA7CC:  "\uA7CD",
	0xA7DA:  "\uA7DB",
	0xA7DC:  "\u019B",
	0x10D50: "\U00010D70",
	0x10D51: "\U00010D71",
	0x10D52: "\U00010D72",
	0x10D53: "\U00010D73",
	0x10D54: "\U00010D74",
	0x10D55: "\U00010D75",
	0x10D56: "\U00010D76",
	0x10D57: "\U00010D77",
	0x10D58: "\U00010D78",
	0x10D59: "\U00010D79",
	0x10D5A: "\U00010D7A",
	0x10D5B: "\U00010D7B",
	0x10D5C: "\U00010D7C",
	0x10D5D: "\U00010D7D",
	0x10D5E: "\U00010D7E",
	0x10D5F: "\U00010D7F",
	0x10D60: "\U00010D80",
	0x10D61: "\U00010D81",
	0x10D62: "\U00010D82",
	0x10D63: "\U00010D83",
	0x10D64: "\U00010D84",
	0x10D65: "\U00010D85",
}
