package render

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Look là một thuộc tính trình bày: tên và giá trị như người viết gõ, và nó có hiệu lực khi nào. Giá trị đã được kiểm;
// một bộ vẽ quyết định nó thành gì.
//
// Khi giá trị đến từ dữ liệu thì Hole là {{ }} ấy, Value rỗng, và Words là mọi giá trị nó có thể là, để bộ vẽ chuẩn bị
// trước. Lúc vẽ mà giá trị nằm ngoài Words thì thuộc tính coi như không viết.
type Look struct {
	Name, Value string
	Hole        *Hole
	Words       []string

	Targets []string // chỉ khi vẽ ra một trong các đích này; rỗng là mọi đích
	Width   string   // từ độ rộng này trở lên; "" là mọi độ rộng
	States  []string // ở một trong các trạng thái này; rỗng là lúc nào cũng vậy
}

// Các tiền tố của một thuộc tính trình bày, theo thứ tự viết: ios+large+hover:gap.
var (
	targets = strings.Fields("website desktop mobile ios android windows macos linux")
	widths  = strings.Fields("small medium large wide huge")
	states  = strings.Fields("opened active selected scrolled hover focus pressed disabled")
)

// Widths là các độ rộng, hẹp trước. States là các trạng thái: khi hai cái cùng đúng, cái đứng sau thắng.
func Widths() []string { return slices.Clone(widths) }
func States() []string { return slices.Clone(states) }

// looks là luật của mỗi thuộc tính trình bày, theo tên, hay theo "thẻ tên" khi trên thẻ ấy nó nhận chữ khác. Tên chỉ có
// "thẻ tên" là của riêng thẻ ấy.
var looks = map[string]check{
	// bố cục
	"flex": one("row column"), "wrap": one("true false"), "text wrap": one("true false balance pretty"),
	"align":      one("top-left top top-right left center right bottom-left bottom bottom-right"),
	"text align": one("left center right"), "space": one("between around evenly"), "gap": length,
	"columns": whole, "span": whole, "container": one(strings.Join(widths, " ")),
	"place": one(`top-left top top-right left center right bottom-left bottom bottom-right fill
		below-left below below-right above-left above above-right`),
	"pin":  still(one("top bottom none")),
	"lazy": still(matching(`true|false|\d+(\.\d+)?(px|rem|em|vw|vh|dvh)`, "true, false or the height to keep for it: 400px, 25rem")),

	// cỡ và khoảng đệm
	"width": wide("fit full"), "min-width": wide(""), "max-width": wide(""),
	"height": length, "min-height": length, "max-height": length,
	"aspect-ratio": matching(`square|auto|[1-9]\d{0,3}/[1-9]\d{0,3}`, "square, auto or width/height: 16/9"),
	"padding":      length, "padding-x": length, "padding-y": length,
	"padding-top": length, "padding-bottom": length, "padding-left": length, "padding-right": length,
	"scroll": one("x y"), "lines": whole, "image fit": one("cover contain"),

	// nền, viền, góc
	"background": color(""), "border": color("none"), "radius": radius,
	"material":   {allowed: matching(`none|glass(/([1-8]\d|9[0-5]))?`, "").allowed, takes: "none, glass, or how much its color covers: glass/30", words: strings.Fields("none glass")},
	"radius-top": radius, "radius-bottom": radius, "radius-left": radius, "radius-right": radius,
	"radius-top-left": radius, "radius-top-right": radius, "radius-bottom-left": radius, "radius-bottom-right": radius,
	"shadow":  one("small medium large"),
	"opacity": matching(`\d\d?|100`, "a whole number from 0 to 100"), "scale": matching(`\d{1,3}`, "a whole percentage: 95"),
	"rotate": matching(`-?\d{1,3}`, "a whole number of degrees: 45"),

	// chữ
	"font": one("body code"), "size": one("mini small medium large huge"),
	"weight": one("thin extralight light normal medium semibold bold extrabold black"),
	"italic": one("true false"), "case": one("upper lower"), "underline": one("true false"), "color": color(""),

	"show": still(one("true false")), // viết cứng; show="điều kiện" là một thuộc tính của mọi thẻ
}

var (
	length = matching(sized, "a number of the scale (4 is 1rem) or one with its unit: 640px, 50%, 68ch")
	whole  = matching(`[1-9]\d?`, "a whole number from 1 to 99")
	radius = one("none small medium large full")
)

const sized = `\d{1,4}(\.\d{1,3})?(px|rem|em|%|ch|vw|vh|dvh)?`

// one là luật của một thuộc tính nhận một trong các chữ của list.
func one(list string) check {
	words := strings.Fields(list)
	return check{allowed: oneOf(words...), takes: "one of " + strings.Join(words, ", "), words: words}
}

// matching là luật của một thuộc tính mà cả giá trị khớp pattern.
func matching(pattern, takes string) check {
	return check{allowed: regexp.MustCompile("^(?:" + pattern + ")$").Match, takes: takes}
}

// wide là luật của bề ngang: các chữ thêm, một độ rộng, hay một cỡ.
func wide(more string) check {
	words := append(strings.Fields(more), widths...)
	rule := matching(strings.Join(words, "|")+"|"+sized, strings.Join(words, ", ")+", or "+length.takes)
	rule.words = words
	return rule
}

// color là luật của một màu, hay một trong các chữ thêm.
func color(more string) check {
	words := strings.Fields(more)
	return check{
		colored: true,
		allowed: func(v []byte) bool {
			_, ok := ParseColor(string(v))
			return ok || slices.Contains(words, string(v))
		},
		takes: "a color: ink, ink-30 (lighter), brand+15 (stronger), ink/80 (translucent)",
		words: words,
	}
}

// still là luật của một thuộc tính không đổi theo trạng thái.
func still(rule check) check {
	rule.still = true
	return rule
}

// Looks là tên mọi thuộc tính trình bày: bộ vẽ đối chiếu bảng của nó với danh sách này, như Elements.
func Looks() []string {
	var names []string
	for key := range looks {
		names = append(names, key[strings.LastIndexByte(key, ' ')+1:])
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// lookOf là luật của thuộc tính trình bày name trên thẻ tag.
func lookOf(tag, name string) (check, bool) {
	if own, found := looks[tag+" "+name]; found {
		return own, true
	}
	rule, found := looks[name]
	return rule, found
}

// quoted là các chữ trong dấu nháy của một biểu thức: những giá trị trang tự nêu ({{ done ? 'ink-30' : 'ink' }}).
var quoted = regexp.MustCompile("'([^']*)'|\"([^\"]*)\"|`([^`]*)`")

// look đọc a như một thuộc tính trình bày của e; false khi nó không phải.
func (c *compile) look(e *Element, a attribute) bool {
	at := strings.LastIndexByte(a.name, ':')
	prefix, name := a.name[:max(at, 0)], a.name[at+1:]
	if event, _, _ := strings.Cut(prefix, ":"); events[event] {
		return false // keydown:space là một sự kiện
	}
	if elements[e.Name].takes[name] { // chữ này trên thẻ này là một thuộc tính của riêng thẻ (place của <toast>)
		if at >= 0 {
			c.fail(a.at, "%s of <%s> is the same at every width and in every state", name, e.Name)
		}
		return false
	}
	rule, found := lookOf(e.Name, name)
	bare := a.value == "true" || a.value == "false"
	if !found || name == "show" && at < 0 && !bare || name == "scroll" && at < 0 && !rule.allowed([]byte(a.value)) {
		return false // show="điều kiện"; scroll="lời gọi()" là một sự kiện
	}
	if name == "show" && at < 0 && a.value == "true" {
		return true // như mọi phần tử
	}
	look := Look{Name: name, Value: a.value}
	if at >= 0 {
		c.condition(&look, a, prefix)
	}
	if rule.still && len(look.States) > 0 {
		c.fail(a.at, "%s does not change with a state, only with a width: medium:%s", name, name)
	}
	parts := c.interpolate(a.value, a.valueAt)
	switch hole, single := single(parts); {
	case fixed(parts):
		if !rule.allowed([]byte(a.value)) {
			c.fail(a.valueAt, "%s=%q: %s", name, a.value, rule.takes)
		}
		if problem := c.color(rule, name, a.value); problem != "" {
			c.fail(a.valueAt, "%s=%q: %s", name, a.value, problem)
		}
	case single:
		look.Hole, look.Value, look.Words = hole, "", c.named(rule, name, a.value)
		if len(look.Words) > 0 {
			break
		}
		fallthrough
	default:
		c.fail(a.valueAt, "%s=%q: %s, written as it is, or one {{ }} that names each: {{ dense ? '2' : '4' }}", name, a.value, rule.takes)
	}
	e.Looks = append(e.Looks, look)
	return true
}

// color nói vì sao trang không gọi được màu v cho thuộc tính name; "" khi gọi được. Một dải màu là nền hay màu chữ.
func (c *compile) color(rule check, name, v string) string {
	if !rule.colored || slices.Contains(rule.words, v) {
		return ""
	}
	color, _ := ParseColor(v)
	_, gradient := c.design.Gradient(color)
	switch {
	case gradient && name == "border":
		return color.Name + " is a gradient: it paints a background or a color"
	case gradient && color.Alpha < 100:
		return color.Name + " is a gradient: it is lighter with " + color.Name + "-50, and has no /"
	case gradient || c.design.Has(color):
		return ""
	case named[color.Name] != "":
		return color.Name + " is the same on every page, and has no step: a design.work gives it a name that does"
	}
	names := slices.Concat(c.design.Names(), slices.Sorted(maps.Keys(named)))
	if name != "border" {
		names = slices.Concat(names, slices.Sorted(maps.Keys(c.design.gradients)), slices.Sorted(maps.Keys(gradients)))
	}
	if close := near(color.Name, names); close != "" {
		return "there is no color " + color.Name + close
	}
	return "there is no color " + color.Name + " here: " + strings.Join(c.design.Names(), ", ") + "; a design.work adds one"
}

// Colored nói giá trị của l là một màu, hay "none".
func (l Look) Colored() bool { return looks[l.Name].colored }

// named là các giá trị một {{ }} có thể là: các chữ của luật, mọi màu khi nó nhận màu, và những chữ biểu thức tự nêu mà
// luật nhận.
func (c *compile) named(rule check, name, code string) []string {
	words := slices.Clone(rule.words)
	if rule.colored {
		words = append(words, c.design.Names()...)
	}
	for _, word := range quotedIn(code, rule.allowed) {
		if !slices.Contains(words, word) && c.color(rule, name, word) == "" {
			words = append(words, word)
		}
	}
	return words
}

// quotedIn là các chữ trong dấu nháy của code mà allowed nhận.
func quotedIn(code string, allowed func([]byte) bool) []string {
	var words []string
	for _, found := range quoted.FindAllStringSubmatch(code, -1) {
		if word := found[1] + found[2] + found[3]; allowed([]byte(word)) && !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	return words
}

// single là {{ }} duy nhất làm cả giá trị.
func single(parts []Node) (*Hole, bool) {
	if len(parts) != 1 {
		return nil, false
	}
	hole, ok := parts[0].(*Hole)
	return hole, ok
}

// condition đọc tiền tố của a vào look: đích, độ rộng, trạng thái theo thứ tự ấy, mỗi loại một lần, nối bằng +; các chữ
// cùng loại nối bằng dấu phẩy.
func (c *compile) condition(look *Look, a attribute, prefix string) {
	last := -1
	for _, group := range strings.Split(prefix, "+") {
		words := strings.Split(group, ",")
		kind := slices.IndexFunc([][]string{targets, widths, states}, func(list []string) bool {
			return !slices.ContainsFunc(words, func(word string) bool { return !slices.Contains(list, word) })
		})
		if kind <= last {
			c.fail(a.at, "%s is not an attribute: before : stand a target, a width and a state, in that order: ios+large+hover:%s", a.name, look.Name)
		}
		last = kind
		switch kind {
		case 0:
			look.Targets = words
		case 1: // từ large hay từ wide là từ large
			look.Width = slices.MinFunc(words, func(a, b string) int { return slices.Index(widths, a) - slices.Index(widths, b) })
		case 2:
			look.States = words
		}
	}
}
