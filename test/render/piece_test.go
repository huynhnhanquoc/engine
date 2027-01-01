package render_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/html"
)

// open mở trang của thư mục a/b trong một site có các file files, tên tính từ gốc site.
func open(t testing.TB, texts map[string]string) (*html.Page, error) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range texts {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return html.Open(dir, root, render.Kit, files)
}

// Một mảnh của site là gốc của file nó, đứng ở chỗ gọi, và đọc những gì chỗ gọi đọc.
func TestPieces(t *testing.T) {
	const page = "a/b/content.ui"
	for _, c := range []struct {
		name  string
		files map[string]string
		given string
		want  string
	}{
		{"it reads the names of the call", map[string]string{page: `<content><p-card for="p of list; key: p.id" /></content>`, "p-card.ui": `<card>{{ p.name }} {{ shop }}</card>`},
			`{ shop: "An", list: [{ id: 1, name: "a" }, { id: 2, name: "b" }] }`, `<div>a An</div><div>b An</div>`},
		{"its inputs: a value stays what it is, text is joined", map[string]string{page: `<content><p-card for="p of list" product="{{ p }}" label="Mua {{ p.price }} đ" note="a &amp; b" none="" /></content>`,
			"p-card.ui": `<card>{{ product.name }}: {{ label }}, {{ note + none }}, {{ typeof product.price }}</card>`},
			`{ list: [{ name: "a", price: 5 }, { name: "b", price: 7 }] }`, `<div>a: Mua 5 đ, a &amp;amp; b, number</div><div>b: Mua 7 đ, a &amp;amp; b, number</div>`},
		{"an input hides a name of the call, inside the piece only", map[string]string{page: `<content><p-card title="{{ title + '!' }}" /><text>{{ title }}</text></content>`, "p-card.ui": `<card>{{ title }}</card>`},
			`{ title: "a" }`, `<div>a!</div><p>a</p>`},
		{"found from the folder of the file that calls it, up", map[string]string{
			page: `<content><p-top /><p-card /></content>`, "p-top.ui": `<box><p-card /></box>`,
			"p-card.ui": `<text>gốc</text>`, "a/p-card.ui": `<text>a</text>`},
			`{}`, `<div><p>gốc</p></div><p>a</p>`},
		{"a piece in a piece", map[string]string{page: `<content><p-list xs="{{ [1, 2] }}" /></content>`,
			"p-list.ui": `<list><p-row for="x of xs" n="{{ x * 10 }}" /></list>`, "p-row.ui": `<item>{{ x }}:{{ n }}/{{ xs.length }}</item>`},
			`{}`, `<ul role="list"><li>1:10/2</li><li>2:20/2</li></ul>`},
		{"a piece whose root is a piece", map[string]string{page: `<content><p-out a="{{ x }}" show="!x" /></content>`, "p-out.ui": `<p-in b="{{ a }}{{ a }}" />`, "p-in.ui": `<text>{{ b }}{{ a }}</text>`},
			`{ x: "k" }`, `<p hidden>kkk</p>`},
		{"if and show are read where the call stands", map[string]string{page: `<content><p-card if="on" on="{{ false }}" /><p-card show="on" on="{{ false }}" /></content>`, "p-card.ui": `<text>{{ on ? 'có' : 'không' }}</text>`},
			`{ on: true }`, `<p>không</p><p>không</p>`},
		{"in a line of text", map[string]string{page: `<content><text>a <p-mark /></text></content>`, "p-mark.ui": `<text weight="bold">b</text>`},
			`{}`, `<p>a <span>b</span></p>`},
		{"the input of a field", map[string]string{page: `<content><field><label>a</label><p-input called="email" /></field></content>`, "p-input.ui": `<input name="{{ called }}" />`},
			`{}`, `<div><label for="kitwork-field-1">a</label><input name="email" id="kitwork-field-1"></div>`},
	} {
		drawn, err := open(t, c.files)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		got, err := draw(drawn, runtime.Options{}, data(t, c.given))
		got = strings.TrimSuffix(strings.TrimPrefix(got, "<main>"), "</main>")
		if err != nil || got != c.want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", c.name, got, err, c.want)
		}
	}
}

// Chữ của chỗ gọi đứng trên gốc của mảnh; link trong một mảnh vẫn là một bước của breadcrumb, đọc được tên của nó.
func TestPieceLooks(t *testing.T) {
	page, err := open(t, map[string]string{
		"a/b/content.ui": `<content><grid><p-card medium:span="2" place="top" medium:show="false" /></grid><breadcrumb><item><link value="/"><p-name word="Nhà" /></link></item></breadcrumb></content>`,
		"p-card.ui":      `<card gap="2">a</card>`, "p-name.ui": `<text>{{ word }}</text>`})
	if err != nil {
		t.Fatal(err)
	}
	m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
	defer m.Release()
	out, failure := page.Draw(m, data(t, `{}`), html.Head{Origin: "https://quan.vn", Path: "/x"})
	for _, want := range []string{`<div class="grid place-anchor"><div class="card flex-column gap-2 medium:span-2 place-top medium:show-false">a</div></div>`, `"position":1,"name":"Nhà"`} {
		if failure.IsInvalid() || !strings.Contains(string(out), want) {
			t.Errorf("got %s (%v)\nwant it to hold %s", out, failure, want)
		}
	}
}

func TestPieceErrors(t *testing.T) {
	const text = `<text>{{ a }}</text>`
	for _, c := range []struct{ name, call, piece, want string }{
		{"no file", `<q-card />`, text, "content.ui:1:10: there is no q-card.ui"},
		{"a name in capitals", `<P-Card />`, text, "there is no P-Card.ui"},
		{"content", `<p-card>a</p-card>`, text, "content.ui:1:10: <p-card> holds content, so it is a component"},
		{"what the file does not read", `<p-card a="1" gap="2" />`, text, "content.ui:1:24: p-card.ui reads no gap"},
		{"an event", `<p-card a="1" click="go()" />`, text, "p-card.ui reads no click"},
		{"inside itself", `<p-card />`, `<box><p-card /></box>`, "p-card.ui:1:6: <p-card /> places p-card.ui inside itself"},
		{"it is itself", `<p-card />`, `<p-card />`, "p-card.ui:1:1: <p-card /> places p-card.ui inside itself"},
		{"its root is a component", `<p-card />`, `<p-card><text>a</text></p-card>`, "p-card.ui:1:1: <p-card> holds content"},
		{"its root may be gone", `<p-card />`, `<text if="a">a</text>`, "p-card.ui:1:7: the root of a file is always there"},
		{"its root is nothing", `<p-card />`, `<cart>a</cart>`, "p-card.ui:1:1: <cart> is not an element"},
		{"a word twice", `<p-card a="1" span="2" />`, `<text medium:span="3">{{ a }}</text>`, "content.ui:1:24: span is written here and on the root of p-card.ui"},
		{"a word of the call that is wrong", `<p-card a="1" span="x" />`, text, `content.ui:1:30: span="x"`},
		{"show under an event", `<p-card a="1" click:show="x" />`, text, "click:show is not an attribute of <p-card>"},
		{"a name nobody gives", `<p-card />`, text, "p-card.ui:1:10: the page reads a, and is not given it"},
		{"an error in the piece", `<p-card a="{{ null }}" />`, "<text>\n{{ a.b }}</text>", "p-card.ui:2:6: cannot read"},
		{"an error in the call", `<p-card a="{{ null.b }}" />`, text, "content.ui:1:29: cannot read"},
		{"an object is no text", `<p-card a="x{{ [1] }}" />`, text, "content.ui:1:24: {{ }} shows a string"},
		{"an input is not of the page", `<p-card a="1" /><text>{{ a }}</text>`, text, "content.ui:1:35: the page reads a"},
	} {
		page, err := open(t, map[string]string{"a/b/content.ui": "<content>" + c.call + "</content>", "p-card.ui": c.piece})
		if err == nil {
			_, err = draw(page, runtime.Options{}, data(t, `{}`))
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n got %v\nwant it to hold %s", c.name, err, c.want)
		}
	}
}

// Vài file gọi nhau nhiều lần không giữ được host: trang bị từ chối lúc đọc. Chữ một mảnh nhận tính vào trần của lượt vẽ.
func TestPieceCeilings(t *testing.T) {
	texts := map[string]string{"a/b/content.ui": `<content><x-a /></content>`, "x-i.ui": `<text>a</text>`}
	for c := 'a'; c < 'i'; c++ {
		texts["x-"+string(c)+".ui"] = "<box>" + strings.Repeat("<x-"+string(c+1)+" />", 10) + "</box>"
	}
	begun := time.Now()
	if _, err := open(t, texts); err == nil || !strings.Contains(err.Error(), "more than 10000 elements") || time.Since(begun) > 10*time.Second {
		t.Errorf("a hundred million elements: %v, %v", err, time.Since(begun))
	}
	page, err := open(t, map[string]string{"a/b/content.ui": `<content><p-card a="{{ x }}{{ x }}" /></content>`, "p-card.ui": `<text>{{ a.length }}</text>`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := draw(page, runtime.Options{Memory: 1 << 20}, data(t, `{ x: "a".repeat(1000000) }`)); err == nil || !strings.Contains(err.Error(), "memory") {
		t.Errorf("a text of 2 MB on 1 MB: %v", err)
	}
}
