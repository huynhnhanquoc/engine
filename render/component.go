package render

import (
	"regexp"
	"slices"
	"strings"
)

// parts đọc các phần của một component từ chỗ người viết đặt chúng, trước khi biên dịch những gì ở trong nó. Chữ thì không
// đứng thẳng trong một component.
func (c *compile) parts(n *node) {
	read := map[string]func(*compile, *node){"breadcrumb": (*compile).breadcrumb, "accordion": (*compile).accordion, "toast": (*compile).toast}[n.tag]
	if read == nil {
		return
	}
	n.children = slices.DeleteFunc(n.children, func(child *node) bool { return child.tag == "" && strings.TrimSpace(child.text) == "" })
	for _, child := range n.children {
		if child.tag == "" {
			c.fail(child.at, "<%s> holds elements, not text", n.tag)
		}
	}
	read(c, n)
}

// breadcrumb là đường tới trang đang xem: mỗi <item> một bước, là <link> của nó, hay <text> của nó khi không có link (trang
// đang xem, nên chỉ ở bước cuối). Thứ khác trong <item> là dấu ngăn, người viết tự đặt.
func (c *compile) breadcrumb(n *node) {
	for i, child := range n.children {
		if child.tag != "item" {
			c.fail(child.at, "a <breadcrumb> holds its steps, each an <item>: put <%s> inside one", child.tag)
		}
		if within(child, func(m *node) bool { return m.tag == "link" }) {
			continue
		}
		if !within(child, func(m *node) bool { return m.tag == "text" }) {
			c.fail(child.at, "a step of a <breadcrumb> is a <link>, or a <text> for the page being read")
		}
		_, looped := child.attribute("for")
		_, perhaps := child.attribute("if")
		if looped || i < len(n.children)-1 && !perhaps {
			c.fail(child.at, "only the last step of a <breadcrumb>, the page being read, has no <link>")
		}
	}
}

// toast giữ một khuôn: một thông báo trông thế nào.
func (c *compile) toast(n *node) {
	for _, child := range n.children {
		if loop, written := child.attribute("for"); written {
			if _, _, list, _, _, _ := c.loop(loop); strings.TrimSpace(list) == "notices" {
				return
			}
		}
	}
	c.fail(n.at, `<toast> holds how a notice looks: <card for="notice of notices; key: notice.id">{{ notice.message }}</card>`)
}

// toggles là click của phần đầu: toggle(), rồi việc của trang nếu có.
var toggles = regexp.MustCompile(`^\s*toggle\(\)\s*(;\s*)?`)

// headers là các thẻ làm phần đầu của một accordion được: phần đầu là chỗ bấm, nên không phải một thứ bấm được sẵn.
var headers = words("box grid card text")

// accordion là một phần đầu luôn hiện và nội dung mở ra khi bấm vào nó. Phần đầu là con đầu tiên, mang click="toggle()":
// trong cây nó là Children[0], không còn click ấy.
func (c *compile) accordion(n *node) {
	if len(n.children) == 0 {
		c.fail(n.at, `an <accordion> begins with its header: <text click="toggle()">…</text>, then its content`)
	}
	header := n.children[0]
	click, _ := header.attribute("click")
	written := toggles.FindString(click.value)
	if written == "" {
		c.fail(header.at, `the first element of an <accordion> is its header, and opens it: write click="toggle()" on it`)
	}
	if !headers[header.tag] {
		c.fail(header.at, "the header of an <accordion> is a box, a grid, a card or a text, not <%s>", header.tag)
	}
	for _, word := range []string{"for", "if", "show"} {
		if a, found := header.attribute(word); found {
			c.fail(a.at, "the header of an <accordion> is always there: write %s on the <accordion>, or inside the header", word)
		}
	}
	within(header, func(m *node) bool {
		if slices.Contains([]string{"link", "button", "input", "select", "textarea", "accordion"}, m.tag) {
			c.fail(m.at, "the header of an <accordion> is already what is pressed: put <%s> in the content", m.tag)
		}
		return false
	})
	if !within(header, spoken) {
		c.fail(header.at, "the header of an <accordion> needs words, or an icon with alt: they say what it opens")
	}
	header.attributes = slices.DeleteFunc(header.attributes, func(a attribute) bool { return a.name == "click" })
	if click.value != written {
		c.pending["click"] = true // việc của trang sau toggle() cần JavaScript
	}
}

// spoken nói n là chữ, hay một hình có tên.
func spoken(n *node) bool {
	alt, _ := n.attribute("alt")
	return strings.TrimSpace(n.text) != "" || (n.tag == "icon" || n.tag == "image") && strings.TrimSpace(alt.value) != ""
}

// within nói trong n, không kể n, có một nút mà match đúng.
func within(n *node, match func(*node) bool) bool {
	return slices.ContainsFunc(n.children, func(child *node) bool { return match(child) || within(child, match) })
}
