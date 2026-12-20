package value

import (
	"strings"
	"unicode/utf8"
)

// Chuỗi của chương trình là một dãy đơn vị UTF-16, như của JavaScript: "Phường".length là 6, "😀".length là 2. Thứ
// value.String mang là một string của Go viết UTF-8, thêm một điều: một nửa cặp đứng một mình (nửa emoji mà slice cắt
// ra) giữ ở dạng ba byte của nó (WTF-8), nên "😀".slice(0, 1) giữ đơn vị 0xD83D và nối lại thành "😀" khi nửa kia
// theo sau. Chuỗi ASCII đi đường byte; đường đơn vị không cấp phát để đếm hay so, chỉ để dựng chuỗi mới. Chép từ
// engine2 (text.go), nơi từng luật đã đối chiếu với node. Dời từ core/runtime xuống đây (18/12/2026): máy (s.length,
// s[i], +, <) và chữ của chuỗi (core/global) cùng dùng.

// ---- đọc đơn vị ----

// ReadUnits là UnitReader đọc s từ byte at (đầu một ký tự): con trỏ của runtime đọc một đơn vị ở chỗ nó dừng.
func ReadUnits(s string, at int) UnitReader { return UnitReader{text: s, at: at} }

// UnitReader đi qua một chuỗi từng đơn vị UTF-16, không cấp phát.
type UnitReader struct {
	text string
	at   int
	low  uint16 // đơn vị thứ hai của một cặp, đang chờ
}

func (r *UnitReader) Next() (uint16, bool) {
	if r.low != 0 {
		unit := r.low
		r.low = 0
		return unit, true
	}
	if r.at >= len(r.text) {
		return 0, false
	}
	b := r.text[r.at]
	if b < utf8.RuneSelf {
		r.at++
		return uint16(b), true
	}
	if unit, ok := LoneSurrogateAt(r.text, r.at); ok {
		r.at += 3
		return unit, true
	}
	c, size := utf8.DecodeRuneInString(r.text[r.at:])
	r.at += size
	if c < 0x10000 {
		return uint16(c), true // RuneError cho một byte hỏng, như JavaScript hiện U+FFFD
	}
	c -= 0x10000
	r.low = uint16(0xDC00 + c&0x3FF)
	return uint16(0xD800 + c>>10), true
}

// LoneSurrogateAt đọc dạng WTF-8 của một nửa cặp (ED A0..BF xx) ở i.
func LoneSurrogateAt(s string, i int) (uint16, bool) {
	if i+3 > len(s) || s[i] != 0xED || s[i+1] < 0xA0 || s[i+1] > 0xBF || s[i+2]&0xC0 != 0x80 {
		return 0, false
	}
	return 0xD000 | uint16(s[i+1]&0x3F)<<6 | uint16(s[i+2]&0x3F), true
}

// IsASCII đọc tám byte một bước, như unicode/utf8.
func IsASCII(s string) bool {
	for len(s) >= 8 {
		first := uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24
		second := uint32(s[4]) | uint32(s[5])<<8 | uint32(s[6])<<16 | uint32(s[7])<<24
		if (first|second)&0x80808080 != 0 {
			return false
		}
		s = s[8:]
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Units là chuỗi thành các đơn vị UTF-16.
func Units(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	r := UnitReader{text: s}
	for {
		unit, ok := r.Next()
		if !ok {
			return out
		}
		out = append(out, unit)
	}
}

// UnitLength là độ dài của chuỗi như chương trình thấy, đếm không cấp phát.
func UnitLength(s string) int {
	if IsASCII(s) {
		return len(s)
	}
	n := 0
	r := UnitReader{text: s}
	for {
		if _, ok := r.Next(); !ok {
			return n
		}
		n++
	}
}

// ---- viết đơn vị ----

// AppendUnit viết một đơn vị: ASCII và mặt phẳng cơ bản bằng UTF-8, một nửa cặp bằng dạng ba byte.
func AppendUnit(b []byte, unit uint16) []byte {
	switch {
	case unit < utf8.RuneSelf:
		return append(b, byte(unit))
	case unit >= 0xD800 && unit <= 0xDFFF:
		return append(b, 0xED, 0x80|byte(unit>>6)&0x3F, 0x80|byte(unit)&0x3F)
	}
	return utf8.AppendRune(b, rune(unit))
}

// EncodeUnits viết các đơn vị lại thành chuỗi, ghép nửa cao và nửa thấp đứng cạnh nhau thành một ký tự.
func EncodeUnits(u []uint16) string {
	b := make([]byte, 0, len(u)*3)
	for i := 0; i < len(u); i++ {
		if u[i] >= 0xD800 && u[i] < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] < 0xE000 {
			b = utf8.AppendRune(b, 0x10000+(rune(u[i])-0xD800)<<10+(rune(u[i+1])-0xDC00))
			i++
			continue
		}
		b = AppendUnit(b, u[i])
	}
	return string(b)
}

var asciiStrings = func() (table [utf8.RuneSelf]string) {
	for i := range table {
		table[i] = string(rune(i))
	}
	return
}()

// UnitString là một đơn vị thành chuỗi: tra bảng với ASCII, nên s[i] không cấp phát.
func UnitString(unit uint16) string {
	if unit < utf8.RuneSelf {
		return asciiStrings[unit]
	}
	return string(AppendUnit(nil, unit))
}

// ConcatText là a + b của chuỗi: khi a tận cùng bằng một nửa cao và b mở đầu bằng nửa thấp, hai nửa thành lại ký tự
// của chúng, như đơn vị của JavaScript.
func ConcatText(a, b string) string {
	if len(a) >= 3 && len(b) >= 3 && a[len(a)-3] == 0xED && b[0] == 0xED {
		high, okHigh := LoneSurrogateAt(a, len(a)-3)
		low, okLow := LoneSurrogateAt(b, 0)
		if okHigh && okLow && high < 0xDC00 && low >= 0xDC00 {
			return a[:len(a)-3] + EncodeUnits([]uint16{high, low}) + b[3:]
		}
	}
	return a + b
}

// MergeSurrogates ghép mọi nửa cao có nửa thấp theo sau, trong một chuỗi dựng từ nhiều mảnh (join, concat, repeat),
// thành ký tự của chúng; chuỗi không có dạng ba byte trả nguyên, không chép.
func MergeSurrogates(s string) string {
	if strings.IndexByte(s, 0xED) < 0 {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		if high, ok := LoneSurrogateAt(s, i); ok && high < 0xDC00 {
			if low, ok := LoneSurrogateAt(s, i+3); ok && low >= 0xDC00 {
				b = append(b, EncodeUnits([]uint16{high, low})...)
				i += 6
				continue
			}
		}
		b = append(b, s[i])
		i++
	}
	return string(b)
}

// ---- vị trí đơn vị ----

// byteOffset là chỗ đơn vị i bắt đầu trong s, và i có rơi vào đơn vị thứ hai của một cặp không (giữa một ký tự bốn
// byte), chỗ không byte nào chỉ được.
func byteOffset(s string, i int) (offset int, midPair bool) {
	if i <= 0 {
		return 0, false
	}
	r := UnitReader{text: s}
	for n := 0; n < i; n++ {
		if _, ok := r.Next(); !ok {
			return len(s), false
		}
	}
	return r.at, r.low != 0
}

// HasLoneSurrogate là s có dạng ba byte của một nửa cặp: chữ chỉ so từng đơn vị mới khớp được vào giữa một cặp.
// 0xED cũng mở đầu U+D000–U+D7FF (phần lớn âm tiết Hangul), không phải nửa cặp: tìm tiếp qua chúng.
func HasLoneSurrogate(s string) bool {
	for i := strings.IndexByte(s, 0xED); i >= 0; {
		if _, ok := LoneSurrogateAt(s, i); ok {
			return true
		}
		next := strings.IndexByte(s[i+1:], 0xED)
		if next < 0 {
			return false
		}
		i += next + 1
	}
	return false
}

// UnitSlice là s[start:end] theo đơn vị, hai đầu đã kẹp vào 0..độ dài. Hai đầu rơi đúng ranh giới ký tự thì kết quả
// dùng chung byte của chuỗi; chỉ khi cắt giữa một cặp mới viết lại.
func UnitSlice(s string, start, end int) string {
	if start >= end {
		return ""
	}
	if IsASCII(s) {
		return s[start:end]
	}
	from, cutStart := byteOffset(s, start)
	to, cutEnd := byteOffset(s, end)
	if !cutStart && !cutEnd {
		return s[from:to]
	}
	return EncodeUnits(Units(s)[start:end])
}

// UnitIndex là chỉ số đơn vị của needle đầu tiên trong s từ from trở đi, -1 khi không có. Byte tìm ra đúng những chỗ
// đơn vị tìm ra, trừ một needle là nửa cặp nằm trong một cặp: chỗ ấy đi từng đơn vị.
func UnitIndex(s, needle string, from int) int {
	if from > UnitLength(s) {
		return -1
	}
	if IsASCII(s) && IsASCII(needle) {
		i := strings.Index(s[from:], needle)
		if i < 0 {
			return -1
		}
		return from + i
	}
	if HasLoneSurrogate(needle) {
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
	return from + UnitLength(s[offset:offset+i])
}

func unitIndexSlow(s, needle string, from int) int {
	haystack, pattern := Units(s), Units(needle)
	for at := from; at+len(pattern) <= len(haystack); at++ {
		if EqualUnits(haystack[at:at+len(pattern)], pattern) {
			return at
		}
	}
	return -1
}

// UnitLastIndex là chỉ số đơn vị của needle cuối cùng trong s bắt đầu tại from hay trước đó, -1 khi không có.
func UnitLastIndex(s, needle string, from int) int {
	if IsASCII(s) && IsASCII(needle) {
		for at := min(from, len(s)-len(needle)); at >= 0; at-- {
			if s[at:at+len(needle)] == needle {
				return at
			}
		}
		return -1
	}
	if HasLoneSurrogate(needle) {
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
	return UnitLength(s[:i])
}

func unitLastIndexSlow(s, needle string, from int) int {
	haystack, pattern := Units(s), Units(needle)
	for at := min(from, len(haystack)-len(pattern)); at >= 0; at-- {
		if EqualUnits(haystack[at:at+len(pattern)], pattern) {
			return at
		}
	}
	return -1
}

func EqualUnits(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// CompareText xếp hai chuỗi theo đơn vị, như < của JavaScript: -1, 0 hay 1.
func CompareText(a, b string) int {
	order, _ := CompareTextWork(a, b)
	return order
}

// CompareTextWork là thứ tự của a và b, và số byte của hai chuỗi đã đọc từng đơn vị. Phần đầu chung đi tám byte một
// bước, không giải mã: byte giống nhau là đơn vị giống nhau. Từ chỗ khác đầu tiên, lùi về đầu ký tự chứa nó rồi đọc
// từng đơn vị UTF-16, vì thứ tự byte UTF-8 khác thứ tự đơn vị (U+E000–U+FFFF đứng sau một emoji theo byte, trước nó
// theo đơn vị), và nhiều byte hỏng khác nhau cùng là U+FFFD. Thường chỉ một hai đơn vị là ra thứ tự.
func CompareTextWork(a, b string) (order, walked int) {
	p := commonPrefix(a, b)
	// p là đầu một ký tự trong cả hai chuỗi: một byte không phải byte tiếp nối (10xxxxxx) luôn bắt đầu một đơn vị khi
	// đọc từ đầu chuỗi, và mọi byte trước chỗ khác là chung
	for p > 0 && (continues(a, p) || continues(b, p)) {
		p--
	}
	x, y := UnitReader{text: a, at: p}, UnitReader{text: b, at: p}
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

// continues là s[i] có là byte tiếp nối của một ký tự không; cuối chuỗi thì không.
func continues(s string, i int) bool { return i < len(s) && s[i]&0xC0 == 0x80 }

// commonPrefix là số byte đầu a và b giống nhau, so tám byte một bước.
func commonPrefix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for ; i+8 <= n; i += 8 {
		if word(a, i) != word(b, i) {
			break
		}
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

// word là tám byte của s từ i.
func word(s string, i int) uint64 {
	s = s[i : i+8]
	return uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
}

// ---- khoảng trắng ----

// TrimSpace bỏ những gì trim() và StringToNumber của JavaScript bỏ ở hai đầu: WhiteSpace và LineTerminator.
// unicode.isSpace của Go khác ở hai ký tự: U+0085 và U+FEFF.
func TrimSpace(text string) string { return TrimSpaceRight(TrimSpaceLeft(text)) }

func TrimSpaceLeft(text string) string {
	for text != "" {
		c, size := utf8.DecodeRuneInString(text)
		if !isSpace(c) {
			break
		}
		text = text[size:]
	}
	return text
}

func TrimSpaceRight(text string) string {
	for text != "" {
		c, size := utf8.DecodeLastRuneInString(text)
		if !isSpace(c) {
			break
		}
		text = text[:len(text)-size]
	}
	return text
}

func isSpace(c rune) bool {
	switch c {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00A0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return c >= 0x2000 && c <= 0x200A
}

// ---- Text: chữ của chuỗi ----

// Text là một chuỗi của chương trình, nhìn như một struct: chữ của chuỗi là phương thức của nó, và mỗi chữ trả về một
// Value, như mọi chữ của engine. Text luôn là chuỗi, nên chữ của nó không hỏi loại và không có lỗi loại; Value hỏi
// loại trước rồi giao xuống (chữ cùng tên trên Value, bên dưới). Luật đơn vị vẫn nằm ở các hàm phía trên: Text gọi
// chúng, nên mỗi luật chỉ viết một lần.
type Text struct{ s string }

// TextOf là Text của s.
func TextOf(s string) Text { return Text{s} }

// Text là Text của v; Text rỗng khi v không phải chuỗi, như v.String(). Chữ trên Value hỏi loại trước khi gọi nó.
func (v Value) Text() Text { return Text{v.String()} }

// String là chuỗi Text giữ.
func (t Text) String() string { return t.s }

// Indexed là t đọc sẵn để đọc nhiều lần theo đơn vị (split, replace tìm rồi cắt từng chỗ): ASCII thì đọc thẳng byte,
// chuỗi khác đổi ra đơn vị một lần, để mỗi lần tìm và cắt không phải đi lại từ đầu.
func (t Text) Indexed() IndexedText {
	x := IndexedText{s: t.s, ascii: IsASCII(t.s)}
	if !x.ascii {
		x.units = Units(t.s)
	}
	return x
}

// IndexedText là một Text đã đọc sẵn. Phép của nó là phép đọc ra Go (độ dài, lát cắt, chỗ tìm thấy) cho engine dùng
// giữa chừng, không phải chữ của chương trình.
type IndexedText struct {
	s     string
	ascii bool
	units []uint16 // nil khi ASCII
}

// Length là độ dài như chương trình thấy.
func (x IndexedText) Length() int {
	if x.ascii {
		return len(x.s)
	}
	return len(x.units)
}

// Slice là các đơn vị [start, end), hai đầu đã kẹp vào 0..độ dài.
func (x IndexedText) Slice(start, end int) string {
	if start >= end {
		return ""
	}
	if x.ascii {
		return x.s[start:end]
	}
	return EncodeUnits(x.units[start:end])
}

// Index là chỉ số đơn vị của needle đầu tiên trong x từ from trở đi, -1 khi không có.
func (x IndexedText) Index(needle IndexedText, from int) int {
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
			if EqualUnits(x.units[at:at+len(needle.units)], needle.units) {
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

// TrimSpace là trim() của t: bỏ khoảng trắng hai đầu.
func (t Text) TrimSpace() Value { return String(TrimSpace(t.s)) }

// TrimSpaceLeft là trimStart() của t.
func (t Text) TrimSpaceLeft() Value { return String(TrimSpaceLeft(t.s)) }

// TrimSpaceRight là trimEnd() của t.
func (t Text) TrimSpaceRight() Value { return String(TrimSpaceRight(t.s)) }

// MergeSurrogates là t với mọi nửa cao có nửa thấp theo sau ghép lại thành ký tự của chúng.
func (t Text) MergeSurrogates() Value { return String(MergeSurrogates(t.s)) }

// ---- chữ của chuỗi trên Value ----

// Mỗi chữ dưới đây có ba nhánh: lỗi đi qua nguyên vẹn (nên viết nối được, hỏng ở bước nào thì lỗi đó tới cuối), chuỗi
// giao xuống Text, loại khác là TypeError. Value không tự đổi số ra chữ: ToString của JavaScript là việc của runtime,
// làm trước khi gọi.

func (v Value) TrimSpace() Value {
	switch v.kind {
	case invalid:
		return v
	case text:
		return v.Text().TrimSpace()
	}
	return notText("TrimSpace", v)
}

func (v Value) TrimSpaceLeft() Value {
	switch v.kind {
	case invalid:
		return v
	case text:
		return v.Text().TrimSpaceLeft()
	}
	return notText("TrimSpaceLeft", v)
}

func (v Value) TrimSpaceRight() Value {
	switch v.kind {
	case invalid:
		return v
	case text:
		return v.Text().TrimSpaceRight()
	}
	return notText("TrimSpaceRight", v)
}

func (v Value) MergeSurrogates() Value {
	switch v.kind {
	case invalid:
		return v
	case text:
		return v.Text().MergeSurrogates()
	}
	return notText("MergeSurrogates", v)
}

// notText là lỗi của một chữ chuỗi gặp v không phải chuỗi.
func notText(word string, v Value) Value {
	return TypeError("%s: expected a string, got %s", word, v.Describe())
}
