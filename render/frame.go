package render

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/syntax"
)

// Open đọc trang của thư mục dir: content.ui của nó, trong view.ui gần nhất tính từ dir lên root. Không có view.ui nào
// thì trang là content.ui một mình.
func Open(dir, root string, design *Design) (*Page, error) {
	content := filepath.Join(dir, "content.ui")
	return compiled(content, design, func(c *compile) Node {
		c.dir, c.root = dir, root
		view := c.find(dir, "view")
		if view == "" {
			return c.place("content", content)
		}
		tree := c.place("view", view)
		if !c.placed {
			panic(failure{&syntax.Error{File: view, Pos: syntax.Pos{Line: 1, Column: 1},
				Message: "the frame places no <content />: the page of a folder has nowhere to stand"}})
		}
		return tree
	})
}

// find là file name.ui gần nhất, từ thư mục dir lên gốc site; "" khi không có.
func (c *compile) find(dir, name string) string {
	if c.root == "" {
		return ""
	}
	for ; ; dir = filepath.Dir(dir) {
		file := filepath.Join(dir, name+".ui")
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			return file
		}
		if dir == c.root || dir == filepath.Dir(dir) {
			return ""
		}
	}
}

// place biên dịch file, có gốc là <tag>.
func (c *compile) place(tag, file string) *Element {
	return c.inside(nil, file, nil, func() *Element { return c.tree(tag) })
}

// inside mở file, chạy read trong nó với các biến scope, rồi trở lại file đang đọc. n là thẻ gọi file ấy, nil với trang và
// khung của nó.
func (c *compile) inside(n *node, file string, scope []name, read func() *Element) *Element {
	if slices.Contains(c.open, file) {
		c.fail(n.at, "<%s /> places %s inside itself", n.tag, filepath.Base(file))
	}
	text, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			err = errors.New(file + ": the folder has no " + filepath.Base(file))
		}
		panic(failure{err})
	}
	outer, outside := c.source, c.scope
	c.open = append(c.open, file)
	c.source, c.scope = &source{file: file, text: string(text)}, scope
	tree := read()
	c.open = c.open[:len(c.open)-1]
	c.source, c.scope = outer, outside
	return tree
}

// region là một vùng viết rỗng: file của nó, tìm từ thư mục của trang lên gốc site. Chỗ gọi chỉ nói đặt file nào
// (source) và có hiện không (if, show); vẻ của vùng nằm trong file của nó. Các biến for ở chỗ gọi không lọt vào: vùng chỉ
// đọc dữ liệu của trang.
func (c *compile) region(n *node) Node {
	name := n.tag
	for _, a := range n.attributes {
		switch {
		case a.name == "if", lookName(a) == "show": // if là của conditional, show ở dưới
		case a.name == "source" && n.tag != "content":
			if !fileName(a.value) {
				c.fail(a.valueAt, "source is the name of a .ui file, in lower case, not a path: got %q", a.value)
			}
			name = a.value
		default:
			c.fail(a.at, "<%s /> takes source, if and show: %s is written in %s.ui", n.tag, a.name, name)
		}
	}
	file := c.find(c.dir, name)
	if n.tag == "content" && c.root != "" {
		if c.placed {
			c.fail(n.at, "<content /> stands twice: a page has one place for the content of its folder")
		}
		c.placed = true
		file = filepath.Join(c.dir, "content.ui") // của chính thư mục, không tìm lên
	}
	if file == "" {
		c.fail(n.at, "there is no %s.ui, from the folder of the page up to the root of the site", name)
	}
	tree := c.inside(n, file, nil, func() *Element { return c.tree(n.tag) })
	c.called(n, tree, file)
	return tree
}

func fileName(s string) bool {
	return s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}
