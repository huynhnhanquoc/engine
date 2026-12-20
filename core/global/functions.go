package global

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Các hàm toàn cục trơn của JavaScript (17/12/2026): mỗi hàm một struct gọi được, không chữ nào, như Number không có
// chữ. Cùng một cửa với mọi tên toàn cục (runtime.NewCallable), nên cùng luật: đúng các đối số JavaScript khai, chạy
// trên máy, kết quả đếm một lần. Cách làm (parseInt, parseFloat, URI) ở dưới.

// ParseInt là parseInt(text, radix).
type ParseInt struct{}

func (*ParseInt) Library() string { return "parseInt" }
func (*ParseInt) Call(m *runtime.Machine, text, radix value.Value) value.Value {
	return parseInt(m, text, radix)
}

// ParseFloat là parseFloat(text).
type ParseFloat struct{}

func (*ParseFloat) Library() string { return "parseFloat" }
func (*ParseFloat) Call(m *runtime.Machine, text value.Value) value.Value {
	return parseFloat(m, text)
}

// IsNaN là isNaN(x): x đổi thành số trước (isNaN("abc") là true, khác Number.isNaN).
type IsNaN struct{}

func (*IsNaN) Library() string { return "isNaN" }
func (*IsNaN) Call(m *runtime.Machine, x value.Value) value.Value {
	return numberThen(m, x, math.IsNaN)
}

// IsFinite là isFinite(x): x đổi thành số trước.
type IsFinite struct{}

func (*IsFinite) Library() string { return "isFinite" }
func (*IsFinite) Call(m *runtime.Machine, x value.Value) value.Value {
	return numberThen(m, x, finite)
}

// EncodeURIComponent là encodeURIComponent(text).
type EncodeURIComponent struct{}

func (*EncodeURIComponent) Library() string { return "encodeURIComponent" }
func (*EncodeURIComponent) Call(m *runtime.Machine, text value.Value) value.Value {
	return uri(m, text, encodeURIText, "", 3)
}

// DecodeURIComponent là decodeURIComponent(text).
type DecodeURIComponent struct{}

func (*DecodeURIComponent) Library() string { return "decodeURIComponent" }
func (*DecodeURIComponent) Call(m *runtime.Machine, text value.Value) value.Value {
	return uri(m, text, decodeURIText, "", 1)
}

// EncodeURI là encodeURI(text).
type EncodeURI struct{}

func (*EncodeURI) Library() string { return "encodeURI" }
func (*EncodeURI) Call(m *runtime.Machine, text value.Value) value.Value {
	return uri(m, text, encodeURIText, uriReserved, 3)
}

// DecodeURI là decodeURI(text).
type DecodeURI struct{}

func (*DecodeURI) Library() string { return "decodeURI" }
func (*DecodeURI) Call(m *runtime.Machine, text value.Value) value.Value {
	return uri(m, text, decodeURIText, uriReserved, 1)
}

// numberThen là isNaN, isFinite toàn cục: x đổi thành số trước (isNaN("abc") là true, khác Number.isNaN).
func numberThen(m *runtime.Machine, x value.Value, test func(float64) bool) value.Value {
	n, err := runtime.NumberOf(m, x)
	if err != nil {
		return value.Error(err)
	}
	return value.Boolean(test(n))
}

// parseInt, parseFloat toàn cục, theo JavaScript, đối chiếu với node; mặt tiền ở functions.go. Dời từ core/runtime/parse.go
// (18/12/2026). Number.parseInt và
// Number.parseFloat là chính hai hàm này. Chép từ engine2 (core/builtins/number.go, core/value/number.go).

// parseInt là parseInt(text, radix): text đổi thành chữ trước, rồi radix thành số, như JavaScript; các chữ số của cơ số
// ở đầu chữ ("12px" là 12, "0x1f" là 31, ("ff", 16) là 255); không có chữ số nào là NaN. Chỗ Kitwork khác: một số quá
// 2^53 ở cơ số không phải 10 và không phải luỹ thừa của 2 là lỗi, vì JavaScript để mỗi engine tự làm tròn các chữ số
// cuối của nó (V8 có cách riêng); không ai viết nó, và chép cách làm tròn của V8 không đáng.
func parseInt(run *runtime.Machine, textValue, radixValue value.Value) value.Value {
	text, err := runtime.Text(run, textValue)
	if err != nil {
		return value.Error(err)
	}
	radix, err := runtime.NumberOf(run, radixValue)
	if err != nil {
		return value.Error(err)
	}
	n, base := parseIntText(text, radix)
	if math.Abs(n) >= 1<<53 && base != 10 && base&(base-1) != 0 {
		return value.RangeError("parseInt: a number past 2^53 in base %d is not exact, JavaScript leaves its last digits to each engine: read it in base 10 or a power of 2", base)
	}
	return value.Number(n)
}

// parseIntText là parseInt và cơ số nó đọc các chữ số: khoảng trắng đầu bỏ đi, một dấu, 0x khi radix là 0 hay 16, rồi
// các chữ số của cơ số. radix đổi bằng ToInt32: NaN và undefined là 0, nghĩa là 10; ngoài 2 tới 36 là NaN.
func parseIntText(text string, radix float64) (float64, int) {
	text = value.TextOf(text).TrimSpaceLeft().String()
	negative := false
	if text != "" && (text[0] == '+' || text[0] == '-') {
		negative = text[0] == '-'
		text = text[1:]
	}
	base := int(toInt32(radix))
	prefixed := true // 0x được đứng trước các chữ số
	switch {
	case base == 0:
		base = 10
	case base < 2 || base > 36:
		return math.NaN(), base
	default:
		prefixed = base == 16
	}
	if prefixed && len(text) >= 2 && text[0] == '0' && (text[1] == 'x' || text[1] == 'X') {
		text, base = text[2:], 16
	}
	end := 0
	for end < len(text) && runtime.DigitValue(text[end]) < base {
		end++
	}
	if end == 0 {
		return math.NaN(), base
	}
	var n float64
	if base == 10 {
		n, _ = strconv.ParseFloat(text[:end], 64) // làm tròn đúng, như V8; quá lớn là vô cực
	} else {
		n = runtime.IntegerText(text[:end], base)
	}
	if negative {
		n = -n
	}
	return n, base
}

// parseFloat là parseFloat(text): text đổi thành chữ trước; số thập phân dài nhất ở đầu chữ (khoảng trắng đầu bỏ đi),
// hay Infinity có dấu hoặc không; không có là NaN.
func parseFloat(run *runtime.Machine, textValue value.Value) value.Value {
	text, err := runtime.Text(run, textValue)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(parseFloatText(text))
}

func parseFloatText(text string) float64 {
	text = value.TextOf(text).TrimSpaceLeft().String()
	unsigned := text
	if unsigned != "" && (unsigned[0] == '+' || unsigned[0] == '-') {
		unsigned = unsigned[1:]
	}
	if strings.HasPrefix(unsigned, "Infinity") {
		if text[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	end := runtime.DecimalPrefix(text)
	if end == 0 {
		return math.NaN()
	}
	n, _ := strconv.ParseFloat(text[:end], 64)
	return n
}

// encodeURIComponent, decodeURIComponent, encodeURI, decodeURI theo Encode và Decode của ECMAScript (19.2.6), đối chiếu
// với node: mọi ký tự ngoài tập một hàm giữ viết thành %XX của từng byte UTF-8 của nó, chữ hex hoa; giải mã đọc các
// %XX lại thành ký tự. Hai cặp chỉ khác tập: cặp component giữ chữ cái, chữ số và -_.!~*'() và giải mã mọi thứ;
// encodeURI giữ thêm ;/?:@&=+$,# và decodeURI để nguyên %XX của các ký tự ấy, để một URI trọn vẹn giữ cấu trúc của nó.
// Một nửa cặp đứng một mình không mã hoá được, và một %XX hỏng không giải mã được: URIError của JavaScript ("URI
// malformed"). Chép từ engine2 (core/builtins/uri.go); dời từ core/runtime/uri.go (18/12/2026), mặt tiền ở functions.go.

const (
	uriMarks    = "-_.!~*'()"   // ký tự ngoài chữ cái và chữ số mà mọi hàm giữ
	uriReserved = ";/?:@&=+$,#" // ký tự làm nên cấu trúc của URI: encodeURI giữ, decodeURI để nguyên
	// uriBytesPerUnit: một đơn vị năng lượng cho mỗi bao nhiêu byte chữ (2,7 ns/B; dời từ bảng giá của core/runtime).
	uriBytesPerUnit = 1
)

// uri là một trong bốn hàm: đối số đổi thành chữ trước (encodeURIComponent(12.5) là "12.5"), rồi f với tập set. grows
// là kết quả dài gấp mấy lần chữ, nhiều nhất thường gặp: hỏi chỗ trước khi viết (một byte thành %XX là ba).
func uri(run *runtime.Machine, argument value.Value, f func(text, set string) (string, error), set string, grows uint64) value.Value {
	text, err := runtime.Text(run, argument)
	if err != nil {
		return value.Error(err)
	}
	if failure := run.Room(grows * uint64(len(text))); failure.IsInvalid() {
		return failure
	}
	if failure := run.Spend(uint64(len(text)) / uriBytesPerUnit); failure.IsInvalid() {
		return failure
	}
	out, err := f(text, set)
	if err != nil {
		return value.Error(err)
	}
	return value.String(out)
}

func malformedURI(what string) error {
	return value.Errorf(value.InvalidInputCode, "URI malformed: %s", what)
}

// unescaped là c nằm trong tập encode giữ: chữ cái, chữ số, uriMarks, và extra.
func unescaped(c byte, extra string) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
		strings.IndexByte(uriMarks, c) >= 0 || strings.IndexByte(extra, c) >= 0
}

const upperHex = "0123456789ABCDEF"

// encodeURIText là Encode của ECMAScript: chữ đã là UTF-8, nên mỗi byte của một ký tự ngoài tập là một %XX; một nửa
// cặp đứng một mình (dạng ba byte của nó) không phải ký tự: lỗi. Một byte hỏng là U+FFFD, như Kitwork đọc nó. Kết quả
// dài quá runtime.MaxStringLength là lỗi trước khi viết gì: mỗi byte có thể thành ba.
func encodeURIText(text, extra string) (string, error) {
	if len(text) > runtime.MaxStringLength/3 {
		length := 0
		for i := 0; i < len(text); i++ {
			if c := text[i]; c < utf8.RuneSelf && unescaped(c, extra) {
				length++
			} else {
				length += 9 // một byte hỏng thành ba byte của U+FFFD, mỗi byte ba chữ
			}
		}
		if length > runtime.MaxStringLength {
			return "", runtime.TooLong().Error()
		}
	}
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		c := text[i]
		if c < utf8.RuneSelf && unescaped(c, extra) {
			b.WriteByte(c)
			i++
			continue
		}
		if _, lone := value.TextOf(text).LoneSurrogateAt(i); lone {
			return "", malformedURI("a lone surrogate cannot be encoded")
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		character := text[i : i+size]
		if r == utf8.RuneError && size == 1 {
			character = string(utf8.RuneError)
		}
		for j := 0; j < len(character); j++ {
			b.WriteByte('%')
			b.WriteByte(upperHex[character[j]>>4])
			b.WriteByte(upperHex[character[j]&0xF])
		}
		i += size
	}
	return b.String(), nil
}

// decodeURIText là Decode của ECMAScript: mỗi %XX là một byte; byte 0xxxxxxx là một ký tự (để nguyên %XX khi ký tự ấy
// trong preserve), byte khác mở một chuỗi UTF-8 hai tới bốn byte, mỗi byte sau là một %XX dạng 10xxxxxx, cả chuỗi phải
// là một ký tự hợp lệ (không dạng dài thừa, không nửa cặp, không quá 0x10FFFF). Thứ không phải % chép nguyên.
func decodeURIText(text, preserve string) (string, error) {
	if strings.IndexByte(text, '%') < 0 {
		return text, nil
	}
	b := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		if text[i] != '%' {
			b = append(b, text[i])
			i++
			continue
		}
		first, ok := hexOctet(text, i)
		if !ok {
			return "", malformedURI("% is not followed by two hexadecimal digits")
		}
		if first < utf8.RuneSelf {
			if strings.IndexByte(preserve, first) >= 0 {
				b = append(b, text[i:i+3]...)
			} else {
				b = append(b, first)
			}
			i += 3
			continue
		}
		var length int
		switch {
		case first&0xE0 == 0xC0:
			length = 2
		case first&0xF0 == 0xE0:
			length = 3
		case first&0xF8 == 0xF0:
			length = 4
		default:
			return "", malformedURI("a byte that begins no UTF-8 character")
		}
		sequence := []byte{first}
		at := i + 3
		for range length - 1 {
			octet, ok := hexOctet(text, at)
			if !ok || octet&0xC0 != 0x80 {
				return "", malformedURI("a UTF-8 sequence cut short")
			}
			sequence = append(sequence, octet)
			at += 3
		}
		// bộ giải mã của Go từ chối đúng thứ ECMAScript từ chối (dạng dài thừa, nửa cặp, quá 0x10FFFF) bằng RuneError cỡ 1;
		// các byte của chính U+FFFD giải mã trọn
		if r, size := utf8.DecodeRune(sequence); r == utf8.RuneError && size != length {
			return "", malformedURI("an invalid UTF-8 sequence")
		}
		b = append(b, sequence...)
		i = at
	}
	return string(b), nil
}

// hexOctet đọc %XX ở i: byte hai chữ hex viết, và có đủ hai chữ hay không.
func hexOctet(text string, i int) (byte, bool) {
	if i+2 >= len(text) || text[i] != '%' {
		return 0, false
	}
	high, low := runtime.DigitValue(text[i+1]), runtime.DigitValue(text[i+2])
	return byte(high<<4 | low), high < 16 && low < 16
}
