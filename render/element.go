package render

import (
	"bytes"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/render/highlight"
)

// elements là từ vựng của .ui: mỗi thẻ và các thuộc tính nó nhận. Một từ nói giao diện có gì, không nói nó thành gì:
// giải thích được mà không nhắc tới HTML thì mới thuộc bảng này. for và if đứng được trên mọi thẻ (compile.go).
var elements = map[string]element{
	// khung và các vùng của nó
	"view": {}, "header": {}, "footer": {}, "navbar": {}, "content": {}, "overlay": {}, "sidebar": {}, "tabbar": {},

	// bố cục và danh sách
	"section": {takes: words("alt")}, "box": {takes: words("alt")}, "card": {takes: words("alt")},
	"grid": {takes: words("alt")}, "list": {takes: words("alt")}, "item": {takes: words("alt")}, "empty": {},

	// chữ
	"text":  {takes: words("alt heading strikethrough"), inline: true},
	"quote": {later: words("source")},
	"code":  {takes: words("language"), inline: true},
	"time":  {takes: words("value"), inline: true},
	"badge": {takes: words("alt"), inline: true},

	// đi tới, bấm, hình
	"link":   {takes: words("value new-tab exact"), later: words("reload"), inline: true},
	"button": {takes: words("name value type expanded disabled alt"), inline: true},
	"icon":   {takes: words("value alt"), empty: true},
	"image":  {takes: words("value alt"), empty: true},

	// component: các phần của nó có luật riêng (component.go)
	"breadcrumb": {takes: words("alt")}, "accordion": {takes: words("opened")},

	// component có trạng thái (life.go)
	"dropdown": {takes: words("alt")}, "popover": {takes: words("alt")},
	"appearance": {takes: words("alt disabled"), inline: true},
	"tabs":       {takes: words("alt selected persist")}, "terminal": {takes: words("alt typing")},
	"toast": {takes: words("alt place transition limit")}, "network": {takes: words("alt place transition delay duration")},

	// việc đang tới trang sau, trên mép trang
	"progressbar": {takes: words("alt thickness delay"), empty: true},

	// form
	"form": {takes: words("name method")}, "field": {},
	"label": {inline: true}, "hint": {inline: true}, "error": {inline: true},
	"input": {takes: words(`alt type value name min max step pattern placeholder autocomplete inputmode
		required readonly disabled autofocus checked`), empty: true},
	"textarea": {takes: words("alt value name placeholder rows required readonly disabled autofocus"), empty: true},
	"select":   {takes: words("alt name value required disabled multiple")},
	"option":   {takes: words("value disabled selected"), inline: true},
}

type element struct {
	takes  map[string]bool
	later  map[string]bool // chữ của thẻ này mà chưa bộ vẽ nào vẽ (Page.Pending)
	inline bool            // chứa một dòng chữ
	empty  bool            // không chứa gì bên trong
}

// Elements là mọi thẻ một cây có thể chứa: bộ vẽ đối chiếu bảng của nó với danh sách này.
func Elements() []string { return slices.Sorted(maps.Keys(elements)) }

// everywhere là thuộc tính của mọi thẻ.
var everywhere = words("id role show")

// regions là các vùng của một khung: viết rỗng (<header />) thì chỗ ấy là file header.ui (frame.go).
var regions = words("header footer navbar content overlay sidebar tabbar")

// components là các component của Kitwork chưa vẽ được ở đây.
var components = words(`carousel countdown editor reader accordions dialog autocomplete avatar avatars richtext group`)

// events là các sự kiện. Các sự kiện của laterEvents, và một sự kiện gọi hàm của trang, thì chưa bộ vẽ nào nghe: trang
// viết chúng vẫn vẽ, và Page.Pending nêu chúng.
var events = words(`click double-click context-menu click-outside keydown keyup pointer-enter pointer-leave pointer-down
	pointer-up focus-in focus-out intersect-enter intersect-leave submit input change scroll load error toggle ready
	online offline finish`)

var laterEvents = words(`intersect-enter intersect-leave submit input change scroll load error toggle ready online offline
	finish`)

func words(list string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(list) {
		set[word] = true
	}
	return set
}

// pending nói name là chữ của .ui mà chưa bộ vẽ nào vẽ, trên thẻ rule.
func pending(rule element, name string) bool {
	list, _, _ := strings.Cut(name, ":") // input:debounce(300), pointer-enter,focus-in
	return rule.later[name] || !slices.ContainsFunc(strings.Split(list, ","), func(event string) bool { return !events[event] })
}

// check là luật của giá trị một thuộc tính. Sai trong chữ người viết là lỗi biên dịch, takes nói phải viết gì.
type check struct {
	allowed func([]byte) bool
	takes   string
	literal bool            // không nhận {{ }}
	flag    bool            // "true", "false" hay một {{ }}: có hay không có
	names   func() []string // mọi giá trị nó nhận, khi là một danh sách dài: lời báo lỗi nêu tên gần nhất

	// của một thuộc tính trình bày (look.go)
	words   []string // các chữ nó nhận, khi đếm được: những giá trị một {{ }} có thể là
	colored bool     // nó nhận một màu
	still   bool     // không đổi theo trạng thái
}

// checks là luật của các thuộc tính có luật, theo tên, hay theo "thẻ tên" khi cùng một tên có luật khác nhau. show là một
// biểu thức như if, có luật riêng (compile.condition).
var checks = map[string]check{
	"disabled": {flag: true}, "required": {flag: true}, "readonly": {flag: true}, "autofocus": {flag: true},
	"checked": {flag: true}, "selected": {flag: true}, "multiple": {flag: true}, "new-tab": {flag: true},
	"opened": {flag: true},

	"heading":       {literal: true, takes: "a heading is 1 to 6", allowed: oneOf("1", "2", "3", "4", "5", "6")},
	"strikethrough": {literal: true, takes: "true or false", allowed: oneOf("true", "false")},
	"exact":         {literal: true, takes: "true or false", allowed: oneOf("true", "false")},
	"button type":   {literal: true, takes: "a button is button, submit or reset", allowed: oneOf("button", "submit", "reset")},
	"method":        {literal: true, takes: "a form is sent with get or post", allowed: oneOf("get", "post")},
	"link value":    {allowed: safeLink, takes: "a link goes to a path, http, https, mailto or tel"},
	"icon value": {names: iconNames, takes: "the engine has no such icon",
		allowed: func(name []byte) bool { _, found := Icon(string(name)); return found }},
	"code language": {names: highlight.Languages, takes: "one of " + strings.Join(highlight.Languages(), ", "),
		allowed: func(name []byte) bool { return slices.Contains(highlight.Languages(), string(name)) }},
	"tabs selected": {literal: true, takes: "the name of a tab"},
	"persist": {literal: true, takes: "true, or a name to keep the choice under, that begins with a letter",
		allowed: matching(`[A-Za-z][\w.-]*`, "").allowed},
	"place": {literal: true, takes: "one of " + strings.Join(edges, ", "), allowed: oneOf(edges...)},
	"transition": {literal: true, takes: "slide, fade or none: how a notice comes and goes",
		allowed: oneOf("slide", "fade", "none")},
	"limit":     {literal: true, takes: "how many notices show at once, from 1 to 10", allowed: matching(`[1-9]|10`, "").allowed},
	"thickness": {literal: true, takes: "a number of pixels from 1 to 8", allowed: matching(`[1-8]`, "").allowed},
	"typing":    period, "delay": period, "duration": period,
	"image value": {allowed: safeImage, takes: "an image is at a path, http, https or data:image/"},
}

// edges là các chỗ một thông báo đứng ở mép màn hình.
var edges = strings.Fields("bottom-right bottom bottom-left top-right top top-left")

// period là luật của một khoảng thời gian.
var period = check{literal: true, takes: "a time with its unit: 3s, 800ms, or 0",
	allowed: matching(`0|\d{1,5}(\.\d{1,3})?(ms|s)`, "").allowed}

// Milliseconds đọc một khoảng thời gian đã qua luật ấy.
func Milliseconds(text string) float64 {
	number, seconds := strings.CutSuffix(text, "s")
	number, thousandth := strings.CutSuffix(number, "m")
	n, _ := strconv.ParseFloat(number, 64)
	if seconds && !thousandth {
		n *= 1000
	}
	return n
}

func checkOf(tag, name string) check {
	if own, found := checks[tag+" "+name]; found {
		return own
	}
	return checks[name]
}

func oneOf(list ...string) func([]byte) bool {
	return func(value []byte) bool { return slices.Contains(list, string(value)) }
}

func safeLink(address []byte) bool {
	switch scheme(address) {
	case "", "http", "https", "mailto", "tel":
		return true
	}
	return false
}

func safeImage(address []byte) bool {
	switch scheme(address) {
	case "", "http", "https":
		return true
	case "data":
		return bytes.HasPrefix(bytes.ToLower(bytes.TrimSpace(address)), []byte("data:image/"))
	}
	return false
}

// scheme là phần trước dấu : của một địa chỉ, chữ thường, đọc như trình duyệt đọc: tab và xuống dòng ở giữa, khoảng
// trắng và ký tự điều khiển ở đầu bị bỏ ("java\tscript:" là javascript:). "" cho một đường dẫn, #… hay ?….
func scheme(address []byte) string {
	var b strings.Builder
	for _, c := range address {
		switch {
		case c == '\t', c == '\n', c == '\r', b.Len() == 0 && c <= ' ':
		case c == ':':
			return strings.ToLower(b.String())
		case letter(c), b.Len() > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
			b.WriteByte(c)
		default:
			return ""
		}
	}
	return ""
}
