package html

import (
	"embed"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/render"
)

// Phần sống của một trang. Trang vẽ xong ở server; phần tử nào còn đổi theo một trạng thái, hay nghe một sự kiện, thì mang
// data-kitwork-live="N", và mục N của page.<hash>.js nói nó đổi gì: các hàm render đã viết. browser/core.js chạy chúng.
// Trang không có phần tử nào như vậy thì không có JavaScript nào.

//go:embed browser/*.js
var browser embed.FS

// scripts là các file của browser, bỏ chú thích và thụt đầu dòng.
var scripts = func() map[string]string {
	list := map[string]string{}
	entries, _ := browser.ReadDir("browser")
	for _, e := range entries {
		text, _ := browser.ReadFile("browser/" + e.Name())
		text = regexp.MustCompile(`(?m)^\s*//.*$|\s+//.*$|/\*.*?\*/`).ReplaceAll(text, nil)
		text = regexp.MustCompile(`\s*\n\s*`).ReplaceAll(text, []byte("\n"))
		list[strings.TrimSuffix(e.Name(), ".js")] = strings.TrimSpace(string(text)) + "\n"
	}
	return list
}()

// program là phần chạy ở trình duyệt của một trang.
type program struct {
	entries    []string
	components map[string]bool
	alone      map[string]bool      // các file tự chạy: scrolled, progressbar
	drawn      map[*render.Tabs]int // của mỗi <tabs>: nó và bao nhiêu nội dung của nó đã viết
}

// remember đặt lại lựa chọn sáng tối của người xem, trước khi trang được vẽ lên màn hình (browser/appearance.js).
const remember = `<script>try{const a=localStorage.getItem("appearance");if(/^(light|dark|system)$/.test(a))document.documentElement.dataset.kitworkAppearance=a}catch{}</script>` + "\n"

// links là các dòng <head> gọi JavaScript của trang.
func (p *program) links(files *Files) (html string) {
	link := func(name, text string) {
		html += `<script defer src="` + files.add(name, ".js", "text/javascript; charset=utf-8", []byte(text)) + `"></script>` + "\n"
	}
	for _, name := range slices.Sorted(maps.Keys(p.alone)) {
		link(name, scripts[name])
	}
	if len(p.entries) == 0 {
		return html
	}
	link("core", scripts["core"])
	for _, name := range slices.Sorted(maps.Keys(p.components)) {
		link(name, scripts[name])
	}
	link("page", "kitwork.page([\n"+strings.Join(p.entries, ",\n")+"\n])\n")
	return html
}

// moving gom những gì đổi được của một phần tử, trong lúc thẻ mở của nó được viết.
type moving struct {
	scripts                     []*render.Script
	given                       int
	attributes, classes, events []string
	text, list                  string
}

// add là code của s ở phần tử này.
func (m *moving) add(s *render.Script) string {
	code := s.String(m.given)
	m.scripts, m.given = append(m.scripts, s), m.given+s.Given()
	return code
}

// value là biểu thức ghép một giá trị từ các phần của nó: undefined và null là chữ rỗng, như server viết.
func (m *moving) value(open string, parts []render.Node) string {
	list := []string{}
	if open != "" {
		list = append(list, quote(open))
	}
	for _, part := range parts {
		switch part := part.(type) {
		case render.Text:
			list = append(list, quote(string(part)))
		case *render.Hole:
			list = append(list, m.add(part.Rerun()))
		}
	}
	return "[" + strings.Join(list, ",") + `].join("")`
}

// attribute ghi thuộc tính HTML name đổi theo code: một chữ, hay đúng sai của một thuộc tính có hay không có.
func (m *moving) attribute(name, code string) {
	m.attributes = append(m.attributes, quote(name)+"(){return "+code+"}")
}

// class ghi một class đổi theo code, là một trong words.
func (m *moving) class(words []string, code string) {
	list := make([]string, len(words))
	for i, word := range words {
		list[i] = quote(word)
	}
	m.classes = append(m.classes, "[["+strings.Join(list, ",")+"],function(){return "+code+"}]")
}

// heard là tên của trình duyệt cho mỗi sự kiện của .ui có tên khác. click-outside nghe ở cả trang.
var heard = map[string]string{
	"double-click": "dblclick", "context-menu": "contextmenu", "click-outside": "click",
	"pointer-enter": "pointerenter", "pointer-leave": "pointerleave", "pointer-down": "pointerdown", "pointer-up": "pointerup",
	"focus-in": "focusin", "focus-out": "focusout",
}

func (m *moving) event(e render.Event) {
	name, renamed := heard[e.Name]
	if !renamed {
		name = e.Name
	}
	end := ""
	if e.Name == "click-outside" {
		end = ",true"
	}
	m.events = append(m.events, "["+quote(name)+","+quote(e.Key)+",function(){"+m.add(e.Run)+"}"+end+"]")
}

// live viết các thuộc tính nối phần tử vừa mở với mục của nó trong page.<hash>.js. e là phần tử ấy, nil với một khúc chữ.
func (b *block) live(e *render.Element) {
	m := b.moving
	b.moving = nil
	var fields []string
	if e != nil {
		for _, event := range e.Events {
			m.event(event)
		}
		if e.Name == "progressbar" {
			b.program.alone[e.Name] = true
		}
		if e.Lives() {
			b.program.components[e.Name] = true
			b.write(` data-kitwork-component="` + e.Name + `"`)
		}
		if e.As != "" {
			fields = append(fields, "as:"+quote(e.As))
		}
	}
	for _, field := range []struct {
		name, open, end string
		list            []string
	}{{"attributes", "{", "}", m.attributes}, {"classes", "[", "]", m.classes}, {"events", "[", "]", m.events}} {
		if len(field.list) > 0 {
			fields = append(fields, field.name+":"+field.open+strings.Join(field.list, ",")+field.end)
		}
	}
	if m.text != "" {
		fields = append(fields, "text(){return "+m.text+"}")
	}
	if m.list != "" {
		fields = append(fields, m.list)
	}
	if len(fields) == 0 && (e == nil || !e.Lives()) {
		return
	}
	b.write(` data-kitwork-live="` + strconv.Itoa(len(b.program.entries)) + `"`)
	b.program.entries = append(b.program.entries, "{"+strings.Join(fields, ",")+"}")
	if m.given > 0 {
		b.add(gift(m.scripts))
	}
}

// gift viết các giá trị phần sống của một phần tử cần, tính lúc vẽ.
type gift []*render.Script

func (g gift) draw(d *drawing) value.Value {
	given, failure := d.Given(g)
	if failure.IsInvalid() {
		return failure
	}
	start := len(d.out)
	d.out = append(appendEscaped(append(d.out, ` data-kitwork-given="`...), given), '"')
	return d.Wrote(len(d.out) - start)
}

// children là các việc vẽ của những gì đứng trong một thẻ. Một khúc chữ có phần đổi được thì đứng trong một <span>: một chỗ
// để ghi, mà không đổi cách nó được xếp.
func (b *block) children(nodes []render.Node) []operation {
	body := b.within()
	for i := 0; i < len(nodes); {
		end := i
		for end < len(nodes) && wordy(nodes[end]) {
			end++
		}
		if end == i {
			body.node(nodes[i])
			i++
			continue
		}
		run := nodes[i:end]
		i = end
		if !changes(run) {
			body.add(b.inside(run...)...)
			continue
		}
		body.moving = &moving{}
		body.write("<span")
		body.moving.text = body.moving.value("", run)
		body.live(nil)
		body.write(">")
		if !b.blueprint {
			body.add(b.inside(run...)...)
		}
		body.write("</span>")
	}
	return body.list
}

// grow viết một danh sách đổi ở chỗ người xem: khuôn của một phần tử, trong một <template>, thứ trình duyệt không vẽ. Trong
// khuôn không có gì đọc phần tử ấy được viết sẵn: chưa có phần tử nào.
func (b *block) grow(e *render.Each) {
	b.moving = &moving{}
	b.write("<template")
	names := quote(e.Item)
	if e.Index != "" {
		names += "," + quote(e.Index)
	}
	b.moving.list = "list(){return " + b.moving.add(e.Script()) + "},item:[" + names + "],key(){return " + b.moving.add(e.Key) + "}"
	b.live(nil)
	b.write(">")
	body := b.within()
	body.blueprint = true
	body.node(e.Body)
	b.add(body.list...)
	b.write("</template>")
}

func wordy(n render.Node) bool {
	switch n.(type) {
	case render.Text, *render.Hole:
		return true
	}
	return false
}

// changes nói một trong các {{ }} của nodes đọc một trạng thái.
func changes(nodes []render.Node) bool {
	return slices.ContainsFunc(nodes, func(n render.Node) bool {
		hole, ok := n.(*render.Hole)
		return ok && hole.Script() != nil
	})
}

func quote(s string) string {
	text, _ := json.Marshal(s)
	return string(text)
}
