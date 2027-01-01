package render

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/syntax"
)

// node là một mẩu của file .ui như người viết: một thẻ, hay một đoạn chữ (tag rỗng). at là byte của nó trong file.
type node struct {
	tag        string
	text       string
	attributes []attribute
	children   []*node
	closed     bool // viết <tag />
	at         int
}

// attribute là name="value"; valueAt là byte đầu của value trong file, để lỗi trong biểu thức chỉ đúng cột.
type attribute struct {
	name, value string
	at, valueAt int
}

func (n *node) attribute(name string) (attribute, bool) {
	for _, a := range n.attributes {
		if a.name == name {
			return a, true
		}
	}
	return attribute{}, false
}

// failure là lỗi đọc hay biên dịch, ném lên Compile.
type failure struct{ err error }

// source là một file .ui đang đọc.
type source struct {
	file, text string
	at         int
}

// position là dòng và cột của byte at, cột đếm ký tự như core/syntax.
func (s *source) position(at int) syntax.Pos {
	before := s.text[:at]
	line := strings.LastIndexByte(before, '\n') + 1
	return syntax.Pos{Line: strings.Count(before, "\n") + 1, Column: utf8.RuneCountInString(before[line:]) + 1}
}

func (s *source) fail(at int, format string, arguments ...any) {
	panic(failure{&syntax.Error{File: s.file, Pos: s.position(at), Message: fmt.Sprintf(format, arguments...)}})
}

// parse đọc cả file: đúng một phần tử ở ngoài cùng.
func (s *source) parse() *node {
	top := s.children("", 0)
	var root *node
	for _, n := range top {
		switch {
		case n.tag == "":
			s.fail(n.at, "text outside the root: a .ui file holds one element")
		case root != nil:
			s.fail(n.at, "a second element at the top: a .ui file holds one, <%s> is it", root.tag)
		default:
			root = n
		}
	}
	if root == nil {
		s.fail(0, "the file is empty: a .ui file holds one element")
	}
	return root
}

// children đọc tới thẻ đóng của tag (mở ở opened), hay hết file khi tag rỗng. Khoảng trắng có xuống dòng là cách trình
// bày của file: ở hai đầu một thẻ nó là không gì cả, giữa hai thứ nó là một dấu cách, để chữ ở hai dòng không dính nhau.
func (s *source) children(tag string, opened int) []*node {
	var list []*node
	blank := -1 // chỗ của khoảng trắng có xuống dòng vừa đọc qua
	add := func(n *node) {
		if blank >= 0 && len(list) > 0 && tag != "" {
			list = append(list, &node{text: " ", at: blank})
		}
		blank = -1
		list = append(list, n)
	}
	for s.at < len(s.text) {
		rest := s.text[s.at:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			end := strings.Index(rest, "-->")
			if end < 0 {
				s.fail(s.at, "a comment <!-- is never closed")
			}
			s.at += end + len("-->")
		case strings.HasPrefix(rest, "</"):
			at := s.at
			s.at += 2
			name := s.name()
			s.space()
			if !s.accept('>') {
				s.fail(at, "</%s is never closed with >", name)
			}
			if tag == "" {
				s.fail(at, "</%s> closes nothing", name)
			}
			if name != tag {
				s.fail(at, "</%s> closes <%s>, opened at %s", name, tag, s.position(opened))
			}
			return list
		case opensTag(rest):
			add(s.element())
		default:
			n := s.run()
			if strings.TrimSpace(n.text) == "" && strings.Contains(n.text, "\n") {
				blank = n.at
			} else {
				add(n)
			}
		}
	}
	if tag != "" {
		s.fail(opened, "<%s> is never closed", tag)
	}
	return list
}

func opensTag(s string) bool { return len(s) > 1 && s[0] == '<' && letter(s[1]) }

// run đọc một đoạn chữ, tới thẻ kế tiếp; một < trong {{ }} là của biểu thức.
func (s *source) run() *node {
	start := s.at
	for s.at < len(s.text) {
		rest := s.text[s.at:]
		if strings.HasPrefix(rest, "{{") {
			end := closing(rest[2:])
			if end < 0 {
				s.fail(s.at, "{{ is never closed with }}")
			}
			s.at += 2 + end + 2
			continue
		}
		if s.at > start && (opensTag(rest) || strings.HasPrefix(rest, "</") || strings.HasPrefix(rest, "<!--")) {
			break
		}
		s.at++
	}
	return &node{text: s.text[start:s.at], at: start}
}

func (s *source) element() *node {
	n := &node{at: s.at}
	s.at++
	n.tag = s.name()
	for {
		spaced := s.space()
		if s.at >= len(s.text) {
			s.fail(n.at, "<%s is never closed with >", n.tag)
		}
		if strings.HasPrefix(s.text[s.at:], "/>") {
			s.at += 2
			n.closed = true
			return n
		}
		if s.accept('>') {
			n.children = s.children(n.tag, n.at)
			return n
		}
		if !spaced || !letter(s.text[s.at]) {
			r, _ := utf8.DecodeRuneInString(s.text[s.at:])
			s.fail(s.at, "%q is not an attribute of <%s>: write name=\"value\"", r, n.tag)
		}
		a := s.attribute()
		if _, twice := n.attribute(a.name); twice {
			s.fail(a.at, "%s is written twice on <%s>", a.name, n.tag)
		}
		n.attributes = append(n.attributes, a)
	}
}

func (s *source) attribute() attribute {
	a := attribute{at: s.at}
	for s.at < len(s.text) && (letter(s.text[s.at]) || strings.IndexByte("0123456789-:+,.()", s.text[s.at]) >= 0) {
		s.at++ // medium+hover:padding, input:debounce(300)
	}
	a.name = s.text[a.at:s.at]
	if s.at+1 >= len(s.text) || s.text[s.at] != '=' || s.text[s.at+1] != '"' && s.text[s.at+1] != '\'' {
		s.fail(a.at, "%s needs a value in quotes: %s=\"…\"", a.name, a.name)
	}
	quote := s.text[s.at+1]
	s.at += 2
	a.valueAt = s.at
	end := strings.IndexByte(s.text[s.at:], quote)
	if end < 0 {
		s.fail(a.at, "the value of %s is never closed with %c", a.name, quote)
	}
	a.value = s.text[s.at : s.at+end]
	s.at += end + 1
	return a
}

func (s *source) name() string {
	start := s.at
	for s.at < len(s.text) && (letter(s.text[s.at]) || s.at > start && (s.text[s.at] == '-' || s.text[s.at] >= '0' && s.text[s.at] <= '9')) {
		s.at++
	}
	return s.text[start:s.at]
}

func (s *source) space() bool {
	start := s.at
	for s.at < len(s.text) && strings.IndexByte(" \t\r\n", s.text[s.at]) >= 0 {
		s.at++
	}
	return s.at > start
}

func (s *source) accept(c byte) bool {
	if s.at < len(s.text) && s.text[s.at] == c {
		s.at++
		return true
	}
	return false
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// closing là chỗ của }} đóng một {{, -1 khi không có: }} trong một chuỗi hay của một object là của biểu thức.
func closing(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\'', '`':
			for i++; i < len(s) && s[i] != c; i++ {
				if s[i] == '\\' {
					i++
				}
			}
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			} else if strings.HasPrefix(s[i:], "}}") {
				return i
			}
		}
	}
	return -1
}
