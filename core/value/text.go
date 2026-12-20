package value

import "strings"

// Text là một chuỗi của chương trình, nhìn như một struct, và là cửa duy nhất tới luật đơn vị UTF-16 (units.go): bên
// ngoài gói value không ai gọi hàm rời nào trên string. Phép của Text có hai loại:
//   - phép đọc trả kiểu Go (Length, Index, Compare…): engine dùng giữa chừng, như độ dài để kẹp một vị trí;
//   - chữ trả Value (Slice, Concat, TrimSpace, MergeSurrogates): cái chương trình nhận được, như mọi chữ của engine.
//
// Text luôn là chuỗi, nên không hỏi loại và không có lỗi loại; Value hỏi loại rồi giao xuống (chữ cùng tên trên Value,
// cuối file). Một chuỗi đọc nhiều lần theo đơn vị (split, replace) thì đọc sẵn một lần: t.Indexed().
type Text struct{ s string }

// TextOf là Text của s.
func TextOf(s string) Text { return Text{s} }

// Text là Text của v; Text rỗng khi v không phải chuỗi, như v.String(). Chữ trên Value hỏi loại trước khi gọi nó.
func (v Value) Text() Text { return Text{v.String()} }

// FromUnit là chuỗi của một đơn vị, như String.fromCharCode(unit): tra bảng với ASCII, nên s[i] không cấp phát.
func FromUnit(unit uint16) Value { return String(unitString(unit)) }

// FromUnits là chuỗi của các đơn vị, nửa cao và nửa thấp đứng cạnh nhau ghép thành một ký tự.
func FromUnits(units []uint16) Value { return String(encodeUnits(units)) }

// ---- phép đọc ----

// String là chuỗi Text giữ.
func (t Text) String() string { return t.s }

// Length là độ dài như chương trình thấy (đơn vị UTF-16), đếm không cấp phát.
func (t Text) Length() int { return unitLength(t.s) }

// IsASCII là t chỉ có byte ASCII: một đơn vị một byte.
func (t Text) IsASCII() bool { return isASCII(t.s) }

// Units là các đơn vị UTF-16 của t.
func (t Text) Units() []uint16 { return toUnits(t.s) }

// Reader đọc t từng đơn vị từ byte at (đầu một ký tự), không cấp phát.
func (t Text) Reader(at int) UnitReader { return UnitReader{text: t.s, at: at} }

// LoneSurrogateAt là nửa cặp đứng một mình bắt đầu ở byte i, nếu có (dạng ba byte ED A0..BF xx).
func (t Text) LoneSurrogateAt(i int) (uint16, bool) { return loneSurrogateAt(t.s, i) }

// HasLoneSurrogate là t có một nửa cặp đứng một mình.
func (t Text) HasLoneSurrogate() bool { return hasLoneSurrogate(t.s) }

// Index là chỉ số đơn vị của needle đầu tiên trong t từ from trở đi, -1 khi không có.
func (t Text) Index(needle Text, from int) int { return unitIndex(t.s, needle.s, from) }

// LastIndex là chỉ số đơn vị của needle cuối cùng trong t bắt đầu tại from hay trước đó, -1 khi không có.
func (t Text) LastIndex(needle Text, from int) int { return unitLastIndex(t.s, needle.s, from) }

// Compare xếp t và other theo đơn vị, như < của JavaScript (order: -1, 0 hay 1), và số byte đã đọc từng đơn vị
// (walked), để máy tính năng lượng.
func (t Text) Compare(other Text) (order, walked int) { return compareText(t.s, other.s) }

// ---- chữ ----

// Slice là các đơn vị [start, end) của t (0 ≤ start; một đầu quá cuối là cuối).
func (t Text) Slice(start, end int) Value { return String(unitSlice(t.s, start, end)) }

// Concat là t + other: một nửa cao cuối t và một nửa thấp đầu other thành lại ký tự của chúng. Chỉ nhìn chỗ nối.
func (t Text) Concat(other Text) Value { return String(concatText(t.s, other.s)) }

// TrimSpace là trim() của t: bỏ khoảng trắng hai đầu.
func (t Text) TrimSpace() Value { return String(trimSpace(t.s)) }

// TrimSpaceLeft là trimStart() của t.
func (t Text) TrimSpaceLeft() Value { return String(trimSpaceLeft(t.s)) }

// TrimSpaceRight là trimEnd() của t.
func (t Text) TrimSpaceRight() Value { return String(trimSpaceRight(t.s)) }

// MergeSurrogates là t với mọi nửa cao có nửa thấp theo sau ghép lại thành ký tự của chúng, cho chuỗi dựng từ nhiều
// mảnh (join, repeat, padStart); không có cặp nào thì không chép.
func (t Text) MergeSurrogates() Value { return String(mergeSurrogates(t.s)) }

// ---- IndexedText: Text đọc sẵn ----

// Indexed là t đọc sẵn để đọc nhiều lần theo đơn vị (split, replace tìm rồi cắt từng chỗ): ASCII thì đọc thẳng byte,
// chuỗi khác đổi ra đơn vị một lần, để mỗi lần tìm và cắt không phải đi lại từ đầu.
func (t Text) Indexed() IndexedText {
	x := IndexedText{s: t.s, ascii: isASCII(t.s)}
	if !x.ascii {
		x.units = toUnits(t.s)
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
	return encodeUnits(x.units[start:end])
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

// ---- chữ của chuỗi trên Value ----

// Mỗi chữ dưới đây có ba nhánh: lỗi đi qua nguyên vẹn (nên viết nối được, hỏng ở bước nào thì lỗi đó tới cuối), chuỗi
// giao xuống Text, loại khác là TypeError. Value không tự đổi số ra chữ: ToString của JavaScript là việc của runtime,
// làm trước khi gọi.

func (v Value) TrimSpace() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return v.Text().TrimSpace()
	}
	return notText("TrimSpace", v)
}

func (v Value) TrimSpaceLeft() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return v.Text().TrimSpaceLeft()
	}
	return notText("TrimSpaceLeft", v)
}

func (v Value) TrimSpaceRight() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return v.Text().TrimSpaceRight()
	}
	return notText("TrimSpaceRight", v)
}

func (v Value) MergeSurrogates() Value {
	switch v.kind {
	case _invalid_:
		return v
	case _text_:
		return v.Text().MergeSurrogates()
	}
	return notText("MergeSurrogates", v)
}

// TextWords là chữ JavaScript của một chuỗi viết thuần trên Value (20/12/2026, như engine1): tên → chữ, this là
// chuỗi. Không gọi gì của chương trình; năng lượng và byte tính ở cửa gọi (core/runtime).
var TextWords = map[string]func(this Value, arguments []Value) Value{
	"trim":      func(this Value, _ []Value) Value { return this.TrimSpace() },
	"trimStart": func(this Value, _ []Value) Value { return this.TrimSpaceLeft() },
	"trimLeft":  func(this Value, _ []Value) Value { return this.TrimSpaceLeft() },
	"trimEnd":   func(this Value, _ []Value) Value { return this.TrimSpaceRight() },
	"trimRight": func(this Value, _ []Value) Value { return this.TrimSpaceRight() },
}

// notText là lỗi của một chữ chuỗi gặp v không phải chuỗi.
func notText(word string, v Value) Value {
	return TypeError("%s: expected a string, got %s", word, v.Describe())
}
