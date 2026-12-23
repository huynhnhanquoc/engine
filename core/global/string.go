package global

import (
	"math"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// String của JavaScript, một struct gọi được (17/12/2026): String(x) là ToString của x; String.fromCharCode,
// String.fromCodePoint dựng chữ từ các đơn vị UTF-16, các code point. Chữ của một giá trị chuỗi ("a".slice) là
// chữ của Value (core/value/text.go). Kitwork không có new String(…): object bọc một giá trị nguyên thuỷ.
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
		units[i] = uint16(value.Number(n).Uint32())
	}
	return builtText(value.FromUnits(units))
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
			return value.RangeError("invalid code point %s", value.Number(n).NumberText())
		}
		if point := rune(n); point < 0x10000 {
			units = append(units, uint16(point))
		} else {
			point -= 0x10000
			units = append(units, uint16(0xD800+point>>10), uint16(0xDC00+point&0x3FF))
		}
	}
	return builtText(value.FromUnits(units))
}

// builtText là s đã dựng, hay lỗi khi nó dài quá value.MaxStringLength.
func builtText(s value.Value) value.Value {
	if len(s.String()) > value.MaxStringLength {
		return value.TooLong()
	}
	return s
}
