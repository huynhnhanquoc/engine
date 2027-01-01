package render

import (
	"maps"
	"slices"
)

// kinds là các loại chữ của một khối code (render/highlight), và màu của mỗi loại: một màu của trang đi ra xa canvas ít
// nhất from phần trăm, tới khi đọc được. Vài màu rõ, không phải một cầu vồng.
var kinds = map[string]struct {
	color string
	from  int
}{
	"keyword": {"brand", 35}, "type": {"brand", 35},
	"string": {"success", 35}, "regular-expression": {"success", 35},
	"number": {"warning", 55}, "constant": {"warning", 55}, "attribute": {"warning", 55},
	"function": {"info", 25}, "property": {"info", 25},
	"variable": {"danger", 25}, "tag": {"danger", 25},
	"comment": {}, "operator": {}, "punctuation": {}, // chữ phụ: ink-30
}

// Kinds là tên các loại chữ có màu.
func Kinds() []string { return slices.Sorted(maps.Keys(kinds)) }

// Highlight là màu của loại chữ kind trong một khối code.
func (d *Design) Highlight(kind string) Shade {
	own, written := d.highlight[kind]
	if !written {
		role := kinds[kind]
		if role.color != "" {
			return Shade{Tone: d.Readable(role.color, role.from, Color{Name: "canvas"}, Color{Name: "paper"}, Color{Name: "panel"}), Alpha: 100}
		}
		own.Color = "ink-30"
	}
	shade, _ := d.shade(own) // With đã kiểm
	return shade
}
