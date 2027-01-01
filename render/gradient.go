package render

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Gradient là một dải màu. Type là linear, có Direction (to-right), hay radial và conic, có Position là tâm (center khi
// để trống). Trái và phải là của bản thiết kế.
type Gradient struct {
	Type, Direction, Position string
	Stops                     []Stop
}

// Stop là một màu của dải, ở At phần trăm của nó.
type Stop struct {
	Shade
	At float64
}

// Shade là một màu trong design.work: Color gọi tên nó như trong .ui (brand, ink-30, black/55), hay Tone là màu của riêng
// nó. Design trả một Shade thì Tone và Alpha luôn có.
type Shade struct {
	Color string
	Tone  Tone
	Alpha int
}

var (
	sides     = strings.Fields("top bottom left right top-left top-right bottom-left bottom-right")
	gradients = readGradients()
)

// data/gradients.txt là các dải engine mang theo, mỗi dòng một dải: tên, loại, hướng hay tâm, rồi từng màu với chỗ của nó.
// Một cặp "#…,#…" là nền sáng và nền tối; brand! là brand đậm vừa đủ để đọc. Từ warm-flame trở đi là bộ WebGradients
// (data/LICENSE-webgradients).
//
//go:embed data/gradients.txt
var gradientData string

func readGradients() map[string]Gradient {
	list := map[string]Gradient{}
	for line := range strings.Lines(gradientData) {
		words := strings.Fields(line)
		g := Gradient{Type: words[1], Position: words[2]}
		if g.Type == "linear" {
			g.Direction, g.Position = words[2], ""
		}
		for stop := range slices.Chunk(words[3:], 2) {
			shade := Shade{Color: stop[0]}
			if light, dark, pair := strings.Cut(stop[0], ","); pair {
				shade = Shade{Tone: Tone{light, dark}}
			} else if stop[0][0] == '#' {
				shade = Shade{Tone: Tone{light, light}}
			}
			at, _ := strconv.ParseFloat(stop[1], 64)
			g.Stops = append(g.Stops, Stop{shade, at})
		}
		list[words[0]] = g
	}
	return list
}

// Gradient là dải màu c gọi tên, mỗi màu của nó đã tính, đi nhạt hay đậm theo c.Step. Một tên design.work viết thì thắng
// tên engine mang theo, dù là màu hay dải màu.
func (d *Design) Gradient(c Color) (Gradient, bool) {
	g, own := d.gradients[c.Name]
	if !own {
		carried, found := gradients[c.Name]
		if !found || d.Own(c.Name) {
			return Gradient{}, false
		}
		g = carried
	}
	g.Stops = slices.Clone(g.Stops)
	for i, stop := range g.Stops {
		shade, _ := d.shade(stop.Shade) // With đã kiểm
		shade.Tone = d.step(shade.Tone, c.Step)
		g.Stops[i].Shade = shade
	}
	return g, true
}

// shade tính Tone và Alpha của s.
func (d *Design) shade(s Shade) (Shade, error) {
	if s.Color == "" {
		tone, err := hexes(s.Tone)
		if tone.Dark == "" {
			tone.Dark = tone.Light
		}
		if !d.Dark() {
			tone.Dark = ""
		}
		return Shade{Tone: tone, Alpha: 100}, err
	}
	if name, readable := strings.CutSuffix(s.Color, "!"); readable { // chỉ trong gradients.txt
		return Shade{Tone: d.Readable(name, 40, Color{Name: "canvas"}, Color{Name: "paper"}, Color{Name: "panel"}, Color{Name: name, Step: -85}), Alpha: 100}, nil
	}
	c, ok := ParseColor(s.Color)
	if !ok || !d.Has(c) {
		return Shade{}, fmt.Errorf("%q is not a color: #rrggbb, or one a page may write: brand, ink-30, black/55%s", s.Color, near(c.Name, d.Names()))
	}
	return Shade{Tone: d.Paint(c), Alpha: c.Alpha}, nil
}

// check nói g sai ở đâu, "" khi dùng được.
func (g Gradient) check() string {
	switch {
	case g.Type != "linear" && g.Type != "radial" && g.Type != "conic":
		return fmt.Sprintf("type is %q: one of linear, radial, conic", g.Type)
	case g.Type == "linear" && (g.Position != "" || !strings.HasPrefix(g.Direction, "to-") || !slices.Contains(sides, g.Direction[3:])):
		return "a linear one takes a direction: to-" + strings.Join(sides, ", to-")
	case g.Type != "linear" && (g.Direction != "" || g.Position != "" && g.Position != "center" && !slices.Contains(sides, g.Position)):
		return "a " + g.Type + " one takes a position: center, " + strings.Join(sides, ", ")
	case len(g.Stops) < 2:
		return `takes two stops or more: { color: "brand", at: 0 }, { color: "brand/0", at: 100 }`
	}
	last := 0.0
	for _, stop := range g.Stops {
		if !(stop.At >= last && stop.At <= 100) {
			return "the stops stand from 0 to 100, in that order"
		}
		last = stop.At
	}
	return ""
}
