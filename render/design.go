package render

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Design là hình thức chung của các trang: màu, phông, mở ra sáng hay tối. Nó thuộc bản thiết kế; mỗi bộ vẽ quyết định
// dùng nó thế nào. Dựng xong thì không đổi.
type Design struct {
	Body, Code string // phông của chữ thường và của code
	Appearance string // "system" là theo máy người xem, "light", "dark"

	written map[string]Tone // các màu có người viết: của Kit Design, rồi của mỗi design.work
	colors  map[string]Tone // các màu ấy và chữ trên mỗi màu nhấn, đủ hai nền

	gradients map[string]Gradient // các dải màu, và màu của mỗi loại chữ trong code, mà design.work viết
	highlight map[string]Shade
}

// Tone là một màu ở nền sáng và ở nền tối, #rrggbb. Dark rỗng là chưa viết, hay trang không có nền tối.
type Tone struct{ Light, Dark string }

// Layer là phần một thư mục viết khác đi; trường để trống thì lấy của thư mục trên.
type Layer struct {
	Colors                 map[string]Tone
	Body, Code, Appearance string
	Gradients              map[string]Gradient
	Highlight              map[string]Shade
}

// Kit là hình thức của một trang khi không design.work nào nói gì: Kit Design.
var Kit = func() *Design {
	d := &Design{Body: "Google Sans Flex", Code: "Google Sans Code", Appearance: "system", written: map[string]Tone{
		"canvas": {Light: "#f6f9fc"}, "paper": {Light: "#ffffff"}, "panel": {Light: "#eff3f8"}, "line": {Light: "#e6ebf1"},
		"ink": {Light: "#0a2540"}, "brand": {Light: "#635bff"},
		"success": {Light: "#2f9e63"}, "warning": {Light: "#c98a1e"}, "danger": {Light: "#e5484d"}, "info": {Light: "#2f7dc9"},
	}}
	d.resolve()
	return d
}()

var hexPattern = regexp.MustCompile(`^#([0-9a-f]{3}|[0-9a-f]{6})$`)

// With là d với layer viết đè lên: màu gộp theo từng tên.
func (d *Design) With(layer Layer) (*Design, error) {
	next := &Design{Body: d.Body, Code: d.Code, Appearance: d.Appearance, written: maps.Clone(d.written),
		gradients: maps.Clone(d.gradients), highlight: maps.Clone(d.highlight)}
	for _, name := range slices.Sorted(maps.Keys(layer.Colors)) {
		if !nameable(name) {
			return nil, fmt.Errorf("colors: %q is not a name for a color: lower case words joined by - or ., like brand or chart.muted", name)
		}
		if name == "white" || name == "black" {
			return nil, fmt.Errorf("colors: %s is the same on every page: give this color another name", name)
		}
		tone, err := hexes(layer.Colors[name])
		if err != nil {
			return nil, fmt.Errorf("colors: %s is %v", name, err)
		}
		next.written[name] = tone
		if _, own := layer.Colors[name+".on"]; !own {
			delete(next.written, name+".on") // màu nhấn mới thì chữ trên nó tính lại
		}
	}
	for _, font := range []struct {
		role, name string
		to         *string
	}{{"body", layer.Body, &next.Body}, {"code", layer.Code, &next.Code}} {
		if font.name == "" {
			continue
		}
		if len(Faces(font.name)) == 0 {
			return nil, fmt.Errorf("fonts: %s is %q: the engine carries %s", font.role, font.name, strings.Join(Fonts(), ", "))
		}
		*font.to = font.name
	}
	switch layer.Appearance {
	case "":
	case "system", "light", "dark":
		next.Appearance = layer.Appearance
	default:
		return nil, fmt.Errorf("appearance is %q: one of system, light, dark", layer.Appearance)
	}
	next.resolve()
	return next, next.add(layer.Gradients, layer.Highlight)
}

// add ghi các dải màu và màu của code, khi mọi màu chúng gọi tên đã có.
func (d *Design) add(list map[string]Gradient, highlight map[string]Shade) error {
	if d.gradients == nil {
		d.gradients, d.highlight = map[string]Gradient{}, map[string]Shade{}
	}
	for _, name := range slices.Sorted(maps.Keys(list)) {
		g := list[name]
		if !nameable(name) || strings.Contains(name, ".") {
			return fmt.Errorf("gradients: %q is not a name for a gradient: lower case words joined by -, like hero or card-glow", name)
		}
		if problem := g.check(); problem != "" {
			return fmt.Errorf("gradients: %s: %s", name, problem)
		}
		for _, stop := range g.Stops {
			if _, err := d.shade(stop.Shade); err != nil {
				return fmt.Errorf("gradients: %s: %v", name, err)
			}
		}
		d.gradients[name] = g
	}
	for name := range d.gradients {
		if _, taken := d.colors[name]; taken {
			return fmt.Errorf("gradients: %s is a color of this design: give the gradient another name", name)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(highlight)) {
		if _, known := kinds[kind]; !known {
			return fmt.Errorf("highlight: code has no %q: %s", kind, strings.Join(Kinds(), ", "))
		}
		if _, err := d.shade(highlight[kind]); err != nil {
			return fmt.Errorf("highlight: %s: %v", kind, err)
		}
		d.highlight[kind] = highlight[kind]
	}
	return nil
}

// nameable nói design.work đặt được tên này cho một màu của nó.
func nameable(name string) bool {
	c, ok := ParseColor(name)
	return ok && c.Name == name && name != "none" && !strings.HasPrefix(name, "kitwork-")
}

// hexes là t với mỗi nền là #rrggbb; người viết có thể gõ #rgb, hay một màu có tên. Dark để trống thì vẫn trống.
func hexes(t Tone) (Tone, error) {
	for _, side := range []*string{&t.Light, &t.Dark} {
		hex := strings.ToLower(*side)
		if side == &t.Dark && hex == "" {
			continue
		}
		if known, found := named[hex]; found {
			hex = known
		}
		if !hexPattern.MatchString(hex) {
			return t, fmt.Errorf("%q: a color is #rgb or #rrggbb, or a name like tomato%s", *side, near(hex, slices.Sorted(maps.Keys(named))))
		}
		if len(hex) == 4 {
			hex = string([]byte{'#', hex[1], hex[1], hex[2], hex[2], hex[3], hex[3]})
		}
		*side = hex
	}
	return t, nil
}

// Dark nói các trang có nền tối: có một màu viết cho nền tối, hay chúng luôn mở ra tối.
func (d *Design) Dark() bool {
	if d.Appearance == "dark" {
		return true
	}
	for _, tone := range d.written {
		if tone.Dark != "" {
			return true
		}
	}
	return false
}

// Names là tên các màu của riêng design này, theo thứ tự chữ cái; ngoài chúng, trang nào cũng gọi được các màu có tên
// (tomato), không đậm nhạt theo nền nào. Own nói name là một màu của Names, Has nói trang gọi được c.
func (d *Design) Names() []string { return slices.Sorted(maps.Keys(d.colors)) }

func (d *Design) Own(name string) bool { _, own := d.colors[name]; return own }

func (d *Design) Has(c Color) bool { return d.Own(c.Name) || named[c.Name] != "" && c.Step == 0 }

// Paint là màu c, chưa tính Alpha.
func (d *Design) Paint(c Color) Tone { return d.step(d.tone(c.Name), c.Step) }

// tone là màu name ở hai nền; Dark rỗng khi trang không có nền tối.
func (d *Design) tone(name string) Tone {
	tone, own := d.colors[name]
	if !own {
		tone = Tone{named[name], named[name]}
	}
	if !d.Dark() {
		tone.Dark = ""
	}
	return tone
}

// step đưa mỗi nền của t đi by phần trăm ra xa canvas của nền ấy.
func (d *Design) step(t Tone, by int) Tone {
	if by == 0 {
		return t
	}
	canvas := d.colors["canvas"]
	t.Light = away(oklab(t.Light), oklab(canvas.Light), by).hex()
	if t.Dark != "" {
		t.Dark = away(oklab(t.Dark), oklab(canvas.Dark), by).hex()
	}
	return t
}

// Readable là màu name đi ra xa canvas vừa đủ để chữ đọc được (4.5:1) trên mọi màu của grounds. Trên nền tối thì bắt đầu
// từ chính nó, để chữ giữ sắc; trên nền sáng thì ít nhất from phần trăm.
func (d *Design) Readable(name string, from int, grounds ...Color) Tone {
	return d.each(func(at func(string) string) string {
		text, canvas := oklab(at(name)), oklab(at("canvas"))
		start := from
		if canvas[0] <= text[0] {
			start = 0
		}
		for step := start; step <= 100; step += 5 {
			hex := away(text, canvas, step).hex()
			if !slices.ContainsFunc(grounds, func(g Color) bool {
				return contrast(hex, away(oklab(at(g.Name)), canvas, g.Step).hex()) < 4.5
			}) {
				return hex
			}
		}
		return away(text, canvas, start).hex()
	})
}

// Focus là màu viền của phần tử đang được bàn phím chọn: brand khi nó nổi (3:1) trên canvas và paper, không thì ink.
func (d *Design) Focus() Tone {
	return d.each(func(at func(string) string) string {
		if contrast(at("brand"), at("canvas")) >= 3 && contrast(at("brand"), at("paper")) >= 3 {
			return at("brand")
		}
		return at("ink")
	})
}

// each tính một màu ở mỗi nền; at là giá trị của một tên ở nền ấy.
func (d *Design) each(compute func(at func(string) string) string) Tone {
	tone := Tone{Light: compute(func(name string) string { return d.colors[name].Light })}
	if d.Dark() {
		tone.Dark = compute(func(name string) string { return d.colors[name].Dark })
	}
	return tone
}

// Accent nói name là một màu nhấn: nó có name.on, chữ trên nền đặc của nó.
func (d *Design) Accent(name string) bool { return d.Own(name + ".on") }

// night là độ sáng của mỗi nền ở trang tối, và phần sắc của ink nó mang: trang tối làm bằng mực.
var night = map[string][2]float64{"canvas": {0.204, 0.30}, "panel": {0.222, 0.44}, "paper": {0.249, 0.55}, "line": {0.317, 0.67}}

// resolve tính các màu không ai viết: chữ trên mỗi màu nhấn, rồi mọi màu ở nền tối.
func (d *Design) resolve() {
	d.colors = maps.Clone(d.written)
	ink := oklab(d.written["ink"].Light)
	sap := min(ink.chroma()*5, 0.08) // sắc của mực, bù phần chữ đã bớt đi
	dark := d.Dark()
	for name, tone := range d.written {
		ground, isGround := night[name]
		accent := !isGround && name != "ink" && !strings.Contains(name, ".")
		if dark && tone.Dark == "" {
			switch own := oklab(tone.Light); {
			case isGround:
				tone.Dark = ink.tinted(ground[0], min(sap*ground[1], 0.045)).hex()
			case name == "ink":
				tone.Dark = ink.tinted(0.846, sap*1.10).hex()
			case accent: // cùng tông, sáng lên một chút, nhạt sắc đi một chút
				tone.Dark = own.tinted(min(own[0]+0.085, 0.90), own.chroma()*0.76).hex()
			default:
				tone.Dark = tone.Light
			}
		}
		d.colors[name] = tone
		if _, written := d.written[name+".on"]; accent && !written {
			on := Tone{Light: label(tone.Light)}
			if dark {
				on.Dark = label(tone.Dark)
			}
			d.colors[name+".on"] = on
		}
	}
}

// label là chữ trên nền đặc fill: trắng khi đọc được (4.5:1), không thì một màu tối cùng tông.
func label(fill string) string {
	on := "#ffffff"
	color := oklab(fill)
	for light := 0.20; contrast(on, fill) < 4.5 && light > 0.03; light -= 0.02 {
		on = color.tinted(light, math.Min(color.chroma()*0.22, 0.05)).hex()
	}
	return on
}
