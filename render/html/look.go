package html

import (
	"cmp"
	_ "embed"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/render"
)

// Mỗi thuộc tính trình bày thành đúng một class, tên như người viết gõ (gap-4, medium:padding-6,
// large+hover:background-brand+15), và một luật CSS. Một trang chỉ mang luật của những class nó dùng.
//
// Thứ tự thắng thua nằm ở bốn layer và ở thứ tự các luật, không ở độ nặng của selector: reboot (khác biệt giữa các trình
// duyệt), elements (dáng của mỗi thẻ khi người viết chưa nói gì), page (các class), show (ẩn hiện theo độ rộng). Trong
// layer page: luật không tiền tố, độ rộng tăng dần, rồi từng trạng thái; cùng điều kiện thì theo thứ tự bảng looks.

//go:embed reboot.css
var rebootSource string

// reboot là reboot.css bỏ chú thích và khoảng trắng thừa.
var reboot = func() string {
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(rebootSource, "")
	css = regexp.MustCompile(`\s+`).ReplaceAllString(css, " ")
	css = regexp.MustCompile(` ?([{};,]) ?`).ReplaceAllString(css, "$1")
	return strings.TrimSpace(css) + "\n"
}()

// ground là phần CSS mọi trang cùng một design có chung: phông của hai vai, các màu, rồi reboot. Nền sáng hay tối là
// color-scheme của trang; mỗi màu có hai nền là một light-dark(). In ra giấy thì luôn sáng.
func ground(design *render.Design) string {
	scheme := "light"
	if design.Dark() {
		scheme = map[string]string{"system": "light dark", "light": "light", "dark": "dark"}[design.Appearance]
	}
	pages := []render.Color{{Name: "canvas"}, {Name: "paper"}, {Name: "panel"}}
	css := ":root{color-scheme:" + scheme +
		";--kitwork-body:'" + design.Body + "',system-ui,sans-serif;--kitwork-code:'" + design.Code + "',ui-monospace,monospace" +
		";--kitwork-focus:" + tone(design.Focus()) + ";--kitwork-error:" + tone(design.Readable("danger", 25, pages...))
	for _, name := range design.Names() {
		css += ";" + variable(name) + ":" + tone(design.Paint(render.Color{Name: name}))
	}
	css += "}\n"
	if design.Dark() { // người xem chọn thì <html> nói (browser/appearance.js)
		css += ":root[data-kitwork-appearance=light]{color-scheme:light}:root[data-kitwork-appearance=dark]{color-scheme:dark}" +
			":root[data-kitwork-appearance=system]{color-scheme:light dark}\n@media print{:root:root{color-scheme:light}}\n"
	}
	return css + reboot
}

// faces là @font-face của hai phông của design, các file của chúng đã ghi vào files, và đường dẫn phần chữ Latin của
// phông body: phần trang nào cũng cần ngay.
func faces(design *render.Design, files *Files) (css, body string) {
	families := []string{design.Code, design.Body}
	for _, family := range slices.Compact(families) {
		for _, face := range render.Faces(family) {
			body = files.add(face.File, ".woff2", "font/woff2", face.Content)
			css += "@font-face{font-family:'" + family + "';font-weight:" + face.Weights + ";font-display:swap;src:url(" + body +
				") format('woff2');unicode-range:" + face.Letters + "}\n"
		}
	}
	return css, body
}

// variable là biến CSS của một màu. _ thay dấu chấm, vì tên của một màu có thể có - mà không có _.
func variable(color string) string { return "--" + strings.ReplaceAll(color, ".", "_") }

// tone là CSS của một màu có hai nền.
func tone(t render.Tone) string {
	if t.Dark == "" || t.Dark == t.Light {
		return t.Light
	}
	return "light-dark(" + t.Light + "," + t.Dark + ")"
}

// looks là CSS của mỗi thuộc tính, theo thứ tự thắng thua: cùng điều kiện thì cái sau thắng cái trước.
var looks = []struct {
	name  string
	write func(value string) string
}{
	{"flex", words(map[string]string{
		"row":    "flex-direction:row;justify-content:var(--kitwork-space,var(--kitwork-horizontal,normal));align-items:var(--kitwork-vertical,normal)",
		"column": "flex-direction:column;justify-content:var(--kitwork-space,var(--kitwork-vertical,normal));align-items:var(--kitwork-horizontal,normal)",
	})},
	{"wrap", words(map[string]string{"true": "flex-wrap:wrap", "false": "flex-wrap:nowrap", "balance": "text-wrap:balance", "pretty": "text-wrap:pretty"})},
	{"align", func(v string) string {
		p := positions[v]
		return "--kitwork-vertical:" + p[0] + ";--kitwork-horizontal:" + p[1]
	}},
	{"space", as("--kitwork-space:space-$")},
	{"gap", sized("gap:$")},
	{"columns", as("grid-template-columns:repeat($,minmax(0,1fr))")},
	{"span", as("grid-column:span $/span $")},
	{"place", place},
	{"pin", words(map[string]string{
		"top": "position:sticky;inset-block-start:0;z-index:40", "bottom": "position:sticky;inset-block-end:0;z-index:40",
		"none": "position:revert-layer;inset-block:revert-layer;z-index:revert-layer",
	})},
	{"lazy", func(v string) string {
		switch v {
		case "false":
			return "content-visibility:visible;contain-intrinsic-size:none"
		case "true":
			v = "500px"
		}
		return "content-visibility:auto;contain-intrinsic-inline-size:auto none;contain-intrinsic-block-size:auto " + v
	}},
	{"container", sized("inline-size:100%;max-inline-size:$;margin-inline:auto")},
	{"width", sized("inline-size:$")}, {"min-width", sized("min-inline-size:$")}, {"max-width", sized("max-inline-size:$")},
	{"height", sized("block-size:$")}, {"min-height", sized("min-block-size:$")}, {"max-height", sized("max-block-size:$")},
	{"aspect-ratio", func(v string) string { return "aspect-ratio:" + strings.Replace(v, "square", "1", 1) }},
	{"fit", as("object-fit:$")},
	// trái và phải là của bản thiết kế, viết bằng CSS logic: tự lật trên một trang viết từ phải sang trái
	{"padding", sized("padding:$")}, {"padding-x", sized("padding-inline:$")}, {"padding-y", sized("padding-block:$")},
	{"padding-top", sized("padding-block-start:$")}, {"padding-bottom", sized("padding-block-end:$")},
	{"padding-left", sized("padding-inline-start:$")}, {"padding-right", sized("padding-inline-end:$")},
	{"scroll", as("overflow-$:auto")},
	{"lines", as("display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:$;overflow:hidden")},
	{"background", as("background-color:$")}, // giá trị của một màu đã là CSS (sheet.color)
	{"material", func(v string) string { // đứng sau background, và lấy màu của nó (class)
		if v == "none" {
			return "background-color:var(--kitwork-written,revert-layer);-webkit-backdrop-filter:none;backdrop-filter:none"
		}
		cover, blur := 75, 12
		if _, written, found := strings.Cut(v, "/"); found {
			cover, _ = strconv.Atoi(written)
			switch { // càng dày thì càng mờ
			case cover <= 60:
				blur = 8
			case cover < 75:
				blur = 8 + int(math.Round(float64(cover-60)*4/15))
			default:
				blur = min(20, 12+int(math.Round(float64(cover-75)*8/13)))
			}
		}
		filter := "backdrop-filter:blur(" + strconv.Itoa(blur) + "px) saturate(180%)"
		return "background-color:color-mix(in srgb,var(--kitwork-glass,var(--paper)) " + strconv.Itoa(cover) + "%,transparent);-webkit-" + filter + ";" + filter
	}},
	{"border", func(v string) string {
		if v == "none" {
			return "border-color:transparent" // ô 1px vẫn còn: một nút giữ nguyên cỡ
		}
		return "border-width:1px;border-color:" + v
	}},
	{"radius", radius("border-radius:$")},
	{"radius-top", radius("border-top-left-radius:$;border-top-right-radius:$")},
	{"radius-bottom", radius("border-bottom-left-radius:$;border-bottom-right-radius:$")},
	{"radius-left", radius("border-start-start-radius:$;border-end-start-radius:$")},
	{"radius-right", radius("border-start-end-radius:$;border-end-end-radius:$")},
	{"radius-top-left", radius("border-start-start-radius:$")}, {"radius-top-right", radius("border-start-end-radius:$")},
	{"radius-bottom-left", radius("border-end-start-radius:$")}, {"radius-bottom-right", radius("border-end-end-radius:$")},
	{"shadow", words(map[string]string{
		"small":  "box-shadow:0 1px 2px 0 rgb(0 0 0/5%)",
		"medium": "box-shadow:0 4px 6px -1px rgb(0 0 0/10%),0 2px 4px -2px rgb(0 0 0/10%)",
		"large":  "box-shadow:0 10px 15px -3px rgb(0 0 0/10%),0 4px 6px -4px rgb(0 0 0/10%)",
	})},
	{"opacity", as("opacity:$%")}, {"scale", as("scale:$%")}, {"rotate", as("rotate:$deg")},
	{"font", words(map[string]string{
		"body": "font-family:var(--kitwork-body)", "code": "font-family:var(--kitwork-code)",
	})},
	{"size", words(map[string]string{
		"mini": "font-size:.75rem", "small": "font-size:.875rem", "medium": "font-size:1rem", "large": "font-size:1.125rem", "huge": "font-size:1.5rem",
	})},
	{"weight", words(map[string]string{
		"thin": "font-weight:100", "extralight": "font-weight:200", "light": "font-weight:300", "normal": "font-weight:400",
		"medium": "font-weight:500", "semibold": "font-weight:600", "bold": "font-weight:700", "extrabold": "font-weight:800", "black": "font-weight:900",
	})},
	{"italic", words(map[string]string{"true": "font-style:italic", "false": "font-style:normal"})},
	{"case", words(map[string]string{"upper": "text-transform:uppercase;letter-spacing:.14em", "lower": "text-transform:lowercase"})},
	{"underline", words(map[string]string{"true": "text-decoration-line:underline", "false": "text-decoration-line:none"})},
	{"color", as("color:$")},
	{"show", words(map[string]string{"true": "display:revert-layer", "false": "display:none"})},
}

// rank là chỗ của mỗi thuộc tính trong looks.
var rank = map[string]int{}

func init() {
	for i, look := range looks {
		rank[look.name] = i
	}
	for _, name := range render.Looks() {
		if _, found := rank[name]; !found {
			panic("html draws no " + name)
		}
	}
}

func words(css map[string]string) func(string) string { return func(v string) string { return css[v] } }

// as là khuôn CSS nhận giá trị như người viết gõ, ở chỗ $.
func as(css string) func(string) string {
	return func(v string) string { return strings.ReplaceAll(css, "$", v) }
}

// sized là khuôn CSS nhận một cỡ: một chữ, một bậc của thang (4 là 1rem), hay một số có đơn vị.
func sized(css string) func(string) string {
	return func(v string) string {
		if word, found := map[string]string{"fit": "fit-content", "full": "100%"}[v]; found {
			v = word
		} else if width, found := widths[v]; found {
			v = width
		} else if step, err := strconv.ParseFloat(v, 64); err == nil {
			v = strconv.FormatFloat(step/4, 'f', -1, 64) + "rem"
		}
		return strings.ReplaceAll(css, "$", v)
	}
}

func radius(css string) func(string) string {
	return func(v string) string {
		return strings.ReplaceAll(css, "$", map[string]string{
			"none": "0", "small": ".375rem", "medium": ".5rem", "large": ".75rem", "full": "999px",
		}[v])
	}
}

var widths = map[string]string{"small": "640px", "medium": "768px", "large": "1024px", "wide": "1280px", "huge": "1536px"}

// positions là chín vị trí, theo trục dọc rồi trục ngang.
var positions = map[string][2]string{
	"top-left": {"flex-start", "flex-start"}, "top": {"flex-start", "center"}, "top-right": {"flex-start", "flex-end"},
	"left": {"center", "flex-start"}, "center": {"center", "center"}, "right": {"center", "flex-end"},
	"bottom-left": {"flex-end", "flex-start"}, "bottom": {"flex-end", "center"}, "bottom-right": {"flex-end", "flex-end"},
}

// place đặt một phần tử so với cha của nó: ở trong (chín vị trí và fill), hay ngay trên, ngay dưới, nổi trên thứ khác.
func place(v string) string {
	if v == "fill" {
		return "position:absolute;inset:0;margin:0;translate:none"
	}
	if side, outside := map[string][3]string{"above": {"auto 100%", "0 0 .5rem", "top"}, "below": {"100% auto", ".5rem 0 0", "top"}}[strings.SplitN(v, "-", 2)[0]]; outside {
		_, along, corner := strings.Cut(v, "-")
		if corner {
			along = "-" + along
		}
		_, inline, move := inset(side[2] + along)
		return "position:absolute;inset-block:" + side[0] + ";" + inline + ";margin:" + side[1] + ";translate:" + move + ";z-index:50"
	}
	block, inline, move := inset(v)
	return "position:absolute;" + block + ";" + inline + ";margin:0;translate:" + move
}

// inset là hai cặp mép và phần dời của một vị trí. Ở giữa trục ngang thì mép là left vật lý: dời nửa bề ngang không theo
// chiều viết.
func inset(v string) (block, inline, move string) {
	p, x, y := positions[v], "0", "0"
	block = map[string]string{"flex-start": "inset-block:0 auto", "center": "inset-block:50% auto", "flex-end": "inset-block:auto 0"}[p[0]]
	inline = map[string]string{"flex-start": "inset-inline:0 auto", "center": "left:50%;right:auto", "flex-end": "inset-inline:auto 0"}[p[1]]
	if p[1] == "center" {
		x = "-50%"
	}
	if p[0] == "center" {
		y = "-50%"
	}
	if x == "0" && y == "0" {
		return block, inline, "none"
	}
	return block, inline, x + " " + y
}

// shade là CSS của một màu đã tính: độ hiện thành hai số cuối của #rrggbbaa.
func shade(s render.Shade) string {
	if s.Alpha < 100 {
		alpha := fmt.Sprintf("%02x", (s.Alpha*255+50)/100)
		s.Tone.Light += alpha
		if s.Tone.Dark != "" {
			s.Tone.Dark += alpha
		}
	}
	return tone(s.Tone)
}

// gradient là CSS của một dải màu, và của nó trên một trang viết từ phải sang trái: trái phải đổi chỗ, "" khi như nhau.
func gradient(g render.Gradient) (image, mirrored string) {
	where := strings.ReplaceAll(g.Direction, "-", " ")
	if g.Type != "linear" {
		where = "at " + cmp.Or(strings.ReplaceAll(g.Position, "-", " "), "center")
	}
	write := func(where string) string {
		css := "background-image:" + g.Type + "-gradient(" + where
		for _, stop := range g.Stops {
			css += "," + shade(stop.Shade) + " " + strconv.FormatFloat(stop.At, 'f', -1, 64) + "%"
		}
		return css + ")"
	}
	if other := strings.NewReplacer("left", "right", "right", "left").Replace(where); other != where {
		mirrored = write(other)
	}
	return write(where), mirrored
}

// first là màu một dải hiện ra đầu tiên, đặc: khi vài màu đứng cùng chỗ thì là cái cuối.
func first(g render.Gradient) string {
	i := 0
	for i+1 < len(g.Stops) && g.Stops[i+1].At == g.Stops[0].At {
		i++
	}
	return tone(g.Stops[i].Tone)
}

// color là CSS của một màu render đã đọc được.
func (s *sheet) color(v string) string {
	c, _ := render.ParseColor(v)
	css := "var(" + variable(c.Name) + ")"
	switch {
	case c.Step < 0:
		css = "color-mix(in oklab," + css + " " + strconv.Itoa(100+c.Step) + "%,var(--canvas))"
	case c.Step != 0 || !s.design.Own(c.Name): // CSS không đi ra xa được; một màu có tên không là biến
		css = tone(s.design.Paint(c))
	}
	if c.Alpha < 100 {
		css = "color-mix(in srgb," + css + " " + strconv.Itoa(c.Alpha) + "%,transparent)"
	}
	return css
}

// stateSelectors là selector của mỗi trạng thái, trong :where() để không nặng thêm. pressed là :active của CSS; active là
// link của trang đang xem, hay một nút đang bật.
var stateSelectors = map[string]string{
	"opened":   ":where(:is(details[open],[aria-expanded=true]) *):not(:where(details:not([open]),[aria-expanded=false]) *)",
	"active":   ":where([aria-current]:not([aria-current=false]),[aria-pressed=true])",
	"selected": ":where([aria-selected=true])",
	"scrolled": ":where(:root[data-kitwork-scrolled] *)", // browser/scrolled.js
	"hover":    ":where(:hover)",
	"focus":    ":where(:focus-visible)",
	"pressed":  ":where(:active)",
	"disabled": ":where(:disabled,[aria-disabled=true])",
}

// sheet gom các luật của một trang, mỗi luật một lần.
type sheet struct {
	design   *render.Design
	rules    map[string]rule
	graded   map[string]bool // background, color: trang có một dải màu ở thuộc tính ấy
	scrolled bool            // trang có một class scrolled:
}

func newSheet(design *render.Design) *sheet {
	return &sheet{design: design, rules: map[string]rule{}, graded: map[string]bool{}}
}

// rule là một luật: chỗ của nó trong thứ tự, điều kiện nó đứng trong, và CSS.
type rule struct {
	order    [5]int // layer show, trạng thái, độ rộng, độ rộng của class, thứ tự trong looks
	media    string
	selector string
	css      string
	solid    string // tên thuộc tính, khi đây là một màu đặc: nó phải che được một dải màu
}

// class là class của look trên e với giá trị value, các luật của nó đã ghi vào trang.
func (s *sheet) class(e *render.Element, look render.Look, value string) string {
	name := prefix(look) + look.Name + "-" + value
	written := value
	if look.Colored() && value != "none" {
		color, _ := render.ParseColor(value)
		if g, found := s.design.Gradient(color); found {
			s.gradient(e, look, name, g)
			return name
		}
		written = s.color(value)
	}
	s.add(look, look.Width, name, "", looks[rank[look.Name]].write(written))
	switch {
	case look.Name == "background" && slices.ContainsFunc(e.Looks, func(l render.Look) bool { return l.Name == "material" }):
		color, _, _ := strings.Cut(value, "/") // kính làm bằng màu ấy; độ hiện là của kính
		s.add(look, look.Width, name, ":where([class*=material-])", "--kitwork-written:"+written+";--kitwork-glass:"+s.color(color))
	case e.Name == "text" && look.Name == "align":
		s.add(look, look.Width, name, texts, "text-align:"+map[string]string{"left": "start", "center": "center", "right": "end"}[value])
	case e.Name == "text" && look.Name == "wrap" && value == "false": // giữ một cụm trong câu đi liền nhau
		s.add(look, look.Width, name, texts, "display:inline-block")
	case e.Name == "badge" && look.Name == "color": // một màu nhấn là viên thuốc nhạt của chính nó, chữ đậm đủ để đọc
		css := "--kitwork-tint:var(--panel)"
		if s.design.Accent(value) {
			tint := render.Color{Name: value, Step: -85}
			css = "--kitwork-tint:" + s.color(value+"-85") + ";color:" + tone(s.design.Readable(value, 15, tint))
		}
		s.add(look, look.Width, name, ":where(.badge)", css)
	case look.Name == "size" && e.Attribute("heading") != nil:
		steps := headingSizes[value]
		tracking := ";letter-spacing:" + steps.tracking
		if look.Width != "" { // từ độ rộng ấy trở lên là cỡ lớn nhất của bậc
			s.add(look, look.Width, name, headings, "font-size:"+steps.sizes[len(steps.sizes)-1]+tracking)
			break
		}
		for i, size := range steps.sizes {
			s.add(look, []string{"", "small", "large"}[i], name, headings, "font-size:"+size+tracking)
		}
	}
	return name
}

// gradient ghi các luật của một dải màu: sau lưng phần tử, hay trong chữ của nó. Chữ thì nền cắt theo nét và ruột chữ trong
// suốt; color vẫn là màu đầu của dải, cho gạch chân, cho bản in và cho chế độ tương phản cao (reboot.css).
func (s *sheet) gradient(e *render.Element, look render.Look, name string, g render.Gradient) {
	s.graded[look.Name] = true
	image, mirrored := gradient(g)
	if look.Name == "color" {
		image = "color:" + first(g) + ";" + image + ";-webkit-background-clip:text;background-clip:text;-webkit-text-fill-color:transparent"
		if e.Name == "icon" { // hình là một khuôn cắt, không phải chữ
			s.add(look, look.Width, name, ":where(i)", "-webkit-background-clip:border-box;background-clip:border-box")
		}
	}
	s.add(look, look.Width, name, "", image)
	if mirrored != "" {
		s.add(look, look.Width, name, ":where(:dir(rtl))", mirrored)
	}
}

// icon là class của hình name, luật của nó đã ghi vào trang; kind là của một loại chữ trong code.
func (s *sheet) icon(name string) string {
	return s.plain("icon-"+name, "--kitwork-icon:"+mask(name))
}

func (s *sheet) kind(name string) string {
	css := "color:" + shade(s.design.Highlight(name))
	if name == "comment" {
		css += ";font-style:italic"
	}
	return s.plain("code-"+name, css)
}

// plain ghi luật của một class không đến từ thuộc tính trình bày nào.
func (s *sheet) plain(name, css string) string {
	s.rules["."+name] = rule{selector: "." + name, css: css}
	return name
}

// mask là hình name như một url() của CSS, "" khi engine không có nó.
func mask(name string) string {
	svg, found := render.Icon(name)
	if !found {
		return ""
	}
	return `url("data:image/svg+xml,` + maskEscapes.Replace(svg) + `")`
}

var maskEscapes = strings.NewReplacer(`"`, "'", "%", "%25", "#", "%23", "<", "%3C", ">", "%3E")

const (
	headings = ":where(h1,h2,h3,h4,h5,h6)"
	texts    = ":where(p,span,s,h1,h2,h3,h4,h5,h6)"
)

// headingSizes là các bậc size của một tiêu đề, lớn dần theo màn hình: mọi độ rộng, từ small, từ large.
var headingSizes = map[string]struct {
	tracking string
	sizes    []string
}{
	"mini": {"-.02em", []string{"1.125rem"}}, "small": {"-.03em", []string{"1.5rem"}},
	"medium": {"-.04em", []string{"1.875rem", "2.25rem"}}, "large": {"-.045em", []string{"2.25rem", "3rem"}},
	"huge": {"-.05em", []string{"3rem", "3.75rem", "4.5rem"}},
}

func prefix(look render.Look) string {
	when := strings.Join(look.States, ",")
	if look.Width != "" && when != "" {
		when = "+" + when
	}
	if when = look.Width + when; when != "" {
		when += ":"
	}
	return when
}

// add ghi luật của class name từ độ rộng width: một luật cho mỗi trạng thái của look; element thu selector vào một loại
// phần tử.
func (s *sheet) add(look render.Look, width, name, element, css string) {
	layer := 0
	if look.Name == "show" {
		layer = 1
	}
	at := func(width string) int { return slices.Index(render.Widths(), width) + 1 }
	states := look.States
	if len(states) == 0 {
		states = []string{""}
	}
	for _, state := range states {
		s.scrolled = s.scrolled || state == "scrolled"
		var media []string
		if width != "" {
			media = append(media, "(min-width:"+widths[width]+")")
		}
		if state == "hover" { // một lần chạm trên điện thoại không để lại màu
			media = append(media, "(hover:hover)")
		}
		r := rule{
			order:    [5]int{layer, slices.Index(render.States(), state) + 1, at(width), at(look.Width), rank[look.Name]},
			media:    strings.Join(media, " and "),
			selector: "." + escaped.ReplaceAllString(name, `\$0`) + element + stateSelectors[state],
			css:      css,
		}
		if element == "" && (look.Name == "background" || look.Name == "color") && !strings.Contains(css, "-gradient(") {
			r.solid = look.Name
		}
		s.rules[r.media+r.selector] = r
	}
}

var escaped = regexp.MustCompile(`[:+,./%]`)

// String là CSS của riêng trang.
func (s *sheet) String() string {
	var out strings.Builder
	rules := slices.SortedFunc(maps.Values(s.rules), func(a, b rule) int {
		return cmp.Or(slices.Compare(a.order[:], b.order[:]), cmp.Compare(a.selector, b.selector))
	})
	for layer, name := range []string{"page", "show"} {
		media := ""
		out.WriteString("@layer " + name + "{\n")
		for _, r := range rules {
			if r.order[0] != layer {
				continue
			}
			if r.media != media {
				if media != "" {
					out.WriteString("}\n")
				}
				if media = r.media; media != "" {
					out.WriteString("@media " + media + "{\n")
				}
			}
			if s.graded[r.solid] {
				r.css += map[string]string{"background": ";background-image:none", "color": ";-webkit-text-fill-color:currentcolor"}[r.solid]
			}
			out.WriteString(r.selector + "{" + r.css + "}\n")
		}
		if media != "" {
			out.WriteString("}\n")
		}
		out.WriteString("}\n")
	}
	return out.String()
}
