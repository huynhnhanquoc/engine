package html

import (
	"bytes"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/render"
	"github.com/huynhnhanquoc/engine/render/highlight"
)

// Head là điều nơi vẽ biết về trang mà .ui không viết: tiêu đề và mô tả cho <head>, và đường dẫn đang xem, để link trỏ
// tới nó nói vậy; Origin là phần đứng trước đường dẫn ấy (https://quan.vn). Chuỗi rỗng là không nói.
type Head struct{ Title, Description, Origin, Path string }

// Draw vẽ cả tài liệu với dữ liệu data trên run, máy của lượt chạy đang vẽ. Lỗi là một Value; khi lỗi thì không có HTML
// nào.
func (p *Page) Draw(run *runtime.Machine, data value.Value, about Head) ([]byte, value.Value) {
	begun, failure := p.page.Begin(run, data)
	if failure.IsInvalid() {
		return nil, failure
	}
	defer begun.End()
	d := &drawing{Drawing: begun, head: about}
	if failure := d.all(p.root); failure.IsInvalid() {
		return nil, failure
	}
	return d.out, value.Value{}
}

// drawing là một lượt vẽ và HTML đã viết của nó.
type drawing struct {
	*render.Drawing
	head   Head
	out    []byte
	fields int        // số <field> đã mở
	field  opened     // field đang mở
	chosen string     // giá trị của <select value> đang mở
	steps  []listItem // các bước của <breadcrumb> đang mở
}

// operation là một việc vẽ; trả lỗi, hay undefined.
type operation interface{ draw(*drawing) value.Value }

func (d *drawing) all(list []operation) value.Value {
	for _, o := range list {
		if failure := o.draw(d); failure.IsInvalid() {
			return failure
		}
	}
	return value.Value{}
}

// static là HTML không đổi.
type static string

func (s static) draw(d *drawing) value.Value {
	d.out = append(d.out, s...)
	return d.Wrote(len(s))
}

// head là tiêu đề và mô tả của trang.
type head struct{}

func (head) draw(d *drawing) value.Value {
	start := len(d.out)
	if d.head.Title != "" {
		d.out = append(appendEscaped(append(d.out, "<title>"...), d.head.Title), "</title>\n"...)
	}
	if d.head.Description != "" {
		d.out = append(d.out, `<meta name="description" content="`...)
		d.out = append(appendEscaped(d.out, d.head.Description), "\">\n"...)
	}
	return d.Wrote(len(d.out) - start)
}

// opened là một <field> đang vẽ.
type opened struct {
	number         int
	control        int  // chỗ trong out để viết thêm thuộc tính cho ô nhập, 0 khi field không có ô nào
	hinted         bool // chỗ ấy ở trong aria-describedby, ngay sau id của lời gợi ý
	invalid, named bool // có lời báo lỗi; lời ấy mang id của field
}

// numbered là một <field>, đếm lúc vẽ. Lời báo lỗi thường đứng sau ô nhập, nên ô được đánh dấu khi field đã vẽ xong.
type numbered struct{ body []operation }

func (n *numbered) draw(d *drawing) value.Value {
	outer := d.field
	d.fields++
	d.field = opened{number: d.fields}
	failure := d.all(n.body)
	f := d.field
	d.field = outer
	if failure.IsInvalid() || !f.invalid || f.control == 0 {
		return failure
	}
	mark := ` aria-invalid="true"`
	id := fieldName(f.number) + "-error"
	switch {
	case f.hinted && f.named:
		mark = " " + id + `" aria-invalid="true` // dấu nháy đóng đã đứng sau
	case f.hinted:
		mark = `" aria-invalid="true`
	case f.named:
		mark = ` aria-describedby="` + id + `"` + mark
	}
	return d.insert(f.control, mark)
}

// insert viết s vào giữa out, ở chỗ at.
func (d *drawing) insert(at int, s string) value.Value {
	d.out = slices.Insert(d.out, at, []byte(s)...)
	return d.Wrote(len(s))
}

// control ghi lại chỗ của ô nhập trong field đang mở.
type control struct{ hinted bool }

func (c control) draw(d *drawing) value.Value {
	d.field.control, d.field.hinted = len(d.out), c.hinted
	return value.Value{}
}

// problem là một <error>, từ sau các thuộc tính của nó: không có chữ, hay show sai, thì nó hidden; hiện ra thì ô nhập của
// field là ô sai.
type problem struct {
	show   *render.When // nil khi không viết
	body   []operation
	linked bool // nhận id của field
}

func (p *problem) draw(d *drawing) value.Value {
	shown := true
	if p.show != nil {
		var failure value.Value
		if shown, failure = d.When(p.show); failure.IsInvalid() {
			return failure
		}
	}
	at := len(d.out)
	d.out = append(d.out, '>')
	if failure := d.all(p.body); failure.IsInvalid() {
		return failure
	}
	if !shown || len(bytes.TrimSpace(d.out[at+1:])) == 0 {
		return d.insert(at, " hidden")
	}
	d.field.invalid = true
	if !p.linked || d.field.named {
		return value.Value{}
	}
	d.field.named = true
	return d.insert(at, ` id="`+fieldName(d.field.number)+`-error"`)
}

// fieldID viết id của ô nhập trong field đang mở.
type fieldID struct{}

func fieldName(number int) string { return "kitwork-field-" + strconv.Itoa(number) }

func (fieldID) draw(d *drawing) value.Value { return static(fieldName(d.field.number)).draw(d) }

// hole là một {{ }}: chữ của nó, đã escape.
type hole render.Hole

func (h *hole) draw(d *drawing) value.Value {
	text, failure := d.Show((*render.Hole)(h))
	if failure.IsInvalid() {
		return failure
	}
	start := len(d.out)
	d.out = appendEscaped(d.out, text)
	return d.Wrote(len(d.out) - start)
}

// property là một thuộc tính, hay một class, có {{ }}; giá trị ghép xong mà allowed từ chối thì cả nó không được viết
// (chữ vẫn còn, không có gì để bấm).
type property struct {
	open    string
	parts   []operation
	close   string
	allowed func([]byte) bool
}

func (p *property) draw(d *drawing) value.Value {
	start := len(d.out)
	d.out = append(d.out, p.open...)
	from := len(d.out)
	if failure := d.all(p.parts); failure.IsInvalid() {
		return failure
	}
	if p.allowed != nil && !p.allowed(d.out[from:]) {
		d.out = d.out[:start]
		return value.Value{}
	}
	d.out = append(d.out, p.close...)
	return value.Value{}
}

// text là chữ mà parts vẽ ra, không để lại gì trong tài liệu.
func (d *drawing) text(parts []operation) (string, value.Value) {
	start := len(d.out)
	failure := d.all(parts)
	text := html.UnescapeString(string(d.out[start:]))
	d.out = d.out[:start]
	return text, failure
}

// current nói một link trỏ tới trang đang xem ("page"), hay tới một thư mục trang ấy nằm trong ("true"; "/" và link exact
// thì không).
type current struct {
	address []operation
	exact   bool
}

func (c *current) draw(d *drawing) value.Value {
	if d.head.Path == "" {
		return value.Value{}
	}
	address, failure := d.text(c.address)
	if failure.IsInvalid() || !strings.HasPrefix(address, "/") {
		return failure
	}
	if end := strings.IndexAny(address, "?#"); end >= 0 {
		address = address[:end]
	}
	if decoded, err := url.PathUnescape(address); err == nil {
		address = decoded // đường dẫn đang xem đã giải mã
	}
	address = strings.TrimSuffix(address, "/")
	switch inside, under := strings.CutPrefix(d.head.Path, address); {
	case !under:
	case inside == "", inside == "/":
		return static(` aria-current="page"`).draw(d)
	case inside[0] == '/' && address != "" && !c.exact:
		return static(` aria-current="true"`).draw(d)
	}
	return value.Value{}
}

// chosen là một <select value>: mỗi choice bên trong, một <option>, được chọn khi giá trị của nó là value.
type chosen struct{ value, body []operation }

func (c *chosen) draw(d *drawing) value.Value {
	outer := d.chosen
	chosen, failure := d.text(c.value)
	if failure.IsInvalid() {
		return failure
	}
	d.chosen = chosen
	failure = d.all(c.body)
	d.chosen = outer
	return failure
}

type choice struct{ value []operation }

func (c *choice) draw(d *drawing) value.Value {
	text, failure := d.text(c.value)
	if failure.IsInvalid() || text != d.chosen {
		return failure
	}
	return static(" selected").draw(d)
}

// icon là hình của một <icon> mà tên đến từ dữ liệu: nó đi cùng phần tử, vì CSS của trang không biết trước. Tên lạ thì không
// vẽ gì.
type icon struct{ name []operation }

func (i *icon) draw(d *drawing) value.Value {
	name, failure := d.text(i.name)
	css := mask(name)
	if failure.IsInvalid() || css == "" {
		return failure
	}
	start := len(d.out)
	d.out = append(appendEscaped(append(d.out, ` style="--kitwork-icon:`...), css), '"')
	return d.Wrote(len(d.out) - start)
}

// code là chữ của một <code language> có dữ liệu bên trong. Ngôn ngữ lạ thì chữ không có màu.
type code struct{ language, text []operation }

func (c *code) draw(d *drawing) value.Value {
	language, failure := d.text(c.language)
	if failure.IsInvalid() {
		return failure
	}
	text, failure := d.text(c.text)
	if failure.IsInvalid() {
		return failure
	}
	start := len(d.out)
	d.out = appendTokens(d.out, highlight.Tokenize(language, text))
	return d.Wrote(len(d.out) - start)
}

// prompt là dấu nhắc trước một lệnh có ngôn ngữ đến từ dữ liệu.
type prompt struct{ language []operation }

func (p *prompt) draw(d *drawing) value.Value {
	language, failure := d.text(p.language)
	if failure.IsInvalid() {
		return failure
	}
	return static(prompted(language)).draw(d)
}

func appendTokens(out []byte, tokens []highlight.Token) []byte {
	for _, token := range tokens {
		if token.Kind == highlight.Plain {
			out = appendEscaped(out, token.Text)
			continue
		}
		out = append(append(append(out, `<span class="code-`...), token.Kind.String()...), `">`...)
		out = append(appendEscaped(out, token.Text), "</span>"...)
	}
	return out
}

// given là chỗ các đầu vào của một mảnh được đặt.
type given render.Element

func (g *given) draw(d *drawing) value.Value { return d.Give((*render.Element)(g)) }

type when struct {
	when *render.When
	body []operation
	not  bool // vẽ khi điều kiện sai
}

func (w *when) draw(d *drawing) value.Value {
	shown, failure := d.When(w.when)
	if failure.IsInvalid() || shown == w.not {
		return failure
	}
	return d.all(w.body)
}

type each struct {
	each *render.Each
	body []operation
}

func (e *each) draw(d *drawing) value.Value {
	return d.Each(e.each, func() value.Value { return d.all(e.body) })
}

// appendEscaped viết s vào out, năm ký tự có nghĩa trong HTML thành tham chiếu: dùng được trong chữ và trong một thuộc
// tính có dấu nháy.
func appendEscaped(out []byte, s string) []byte {
	from := 0
	for i := 0; i < len(s); i++ {
		reference := ""
		switch s[i] {
		case '&':
			reference = "&amp;"
		case '<':
			reference = "&lt;"
		case '>':
			reference = "&gt;"
		case '"':
			reference = "&#34;"
		case '\'':
			reference = "&#39;"
		default:
			continue
		}
		out = append(append(out, s[from:i]...), reference...)
		from = i + 1
	}
	return append(out, s[from:]...)
}
