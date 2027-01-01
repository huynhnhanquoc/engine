package render

import (
	"path/filepath"
	"slices"
	"strings"
)

// Input là một giá trị chỗ gọi đưa cho một mảnh của site, vào ô của tên mà file mảnh đọc.
type Input struct {
	slot  int
	value []Node
}

// callWords là các chữ của chỗ gọi, cùng for và if: hiện hay ẩn, và chỗ đứng trong thẻ bao quanh. Chúng đặt lên gốc của
// file được gọi. Mọi thuộc tính khác của chỗ gọi một mảnh là đầu vào của nó.
var callWords = words("show span place")

// piece là một thẻ có gạch ngang, <product-card />: gốc của file cùng tên, tìm từ thư mục của file đang viết lên gốc site.
// Khác một vùng, file ấy thấy mọi tên chỗ gọi thấy, rồi các đầu vào.
func (c *compile) piece(n *node, inline bool) *Element {
	if len(n.children) > 0 {
		c.fail(n.at, "<%s> holds content, so it is a component with logic of its own, which this engine does not run yet; a piece of the site is empty: <%s />", n.tag, n.tag)
	}
	file := ""
	if fileName(n.tag) {
		file = c.find(filepath.Dir(c.file), n.tag)
	}
	if file == "" {
		c.fail(n.at, "there is no %s.ui, from the folder of this file up to the root of the site", n.tag)
	}
	var given []Input
	inputs := map[int]attribute{} // theo ô
	scope := slices.Clone(c.scope)
	for _, a := range n.attributes {
		if a.name == "for" || a.name == "if" || callWords[lookName(a)] {
			continue
		}
		in := Input{slot: c.slot(), value: c.interpolate(a.value, a.valueAt)}
		if moving(in.value) {
			c.fail(a.valueAt, "an input is given once, and %q changes after the page is drawn: %s.ui reads the name itself", a.value, n.tag)
		}
		given, inputs[in.slot] = append(given, in), a
		scope = append(scope, name{name: a.name, slot: in.slot})
	}
	tree := c.inside(n, file, scope, func() *Element { return c.tag(c.top(), inline).(*Element) })
	for _, in := range given {
		if a := inputs[in.slot]; !c.read[in.slot] {
			c.fail(a.at, "%s.ui reads no %s: a call gives what the file reads, besides for, if, show, span and place", n.tag, a.name)
		}
	}
	c.called(n, tree, file)
	tree.Given = append(given, tree.Given...) // gốc cũng là một mảnh thì đầu vào của nó đọc các đầu vào này
	return tree
}

// called đặt các chữ của chỗ gọi n lên tree, gốc của file.
func (c *compile) called(n *node, tree *Element, file string) {
	written := map[string]bool{"show": tree.Attribute("show") != nil}
	for _, l := range tree.Looks {
		written[l.Name] = true
	}
	for _, a := range n.attributes {
		word := lookName(a)
		switch {
		case !callWords[word]:
		case written[word]:
			c.fail(a.at, "%s is written here and on the root of %s: keep one", word, filepath.Base(file))
		case c.look(tree, a):
		case a.name == "show":
			tree.Attributes = append(tree.Attributes, *c.show(a))
			c.panel(tree, a)
		default:
			c.fail(a.at, "%s is not an attribute of <%s>", a.name, n.tag)
		}
	}
}

// lookName là tên của a không kể tiền tố: show của medium:show.
func lookName(a attribute) string { return a.name[strings.LastIndexByte(a.name, ':')+1:] }
