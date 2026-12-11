package javascript_test

import (
	"encoding/json"
	"math/rand/v2"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/javascript"
	"github.com/huynhnhanquoc/engine/core/value"
)

// So hai chuỗi bằng < (javascript.Relation, core/javascript/text.go compareTextWork): theo đơn vị UTF-16 như
// JavaScript, mà không dựng mảng đơn vị (10/12/2026). Đáp án là cách cũ: hai chuỗi thành mảng đơn vị rồi so.

// comparePieces là mảnh để ghép chuỗi: chỗ hai chuỗi khác nhau rơi vào giữa những thứ khó nhất của thứ tự UTF-16.
var comparePieces = []string{
	"", "a", "z", "~", "é", "ộ", "߿", "ࠀ", "퟿",
	"", "｡", "￿", // vùng U+E000–U+FFFF: byte UTF-8 lớn hơn emoji, đơn vị UTF-16 lại nhỏ hơn
	"😀", "𝄞", "\U0010ffff", // ngoài BMP: một cặp D800–DBFF, DC00–DFFF
	"\xed\xa0\xbd", "\xed\xb8\x80", "\xed\xbf\xbf", // nửa cặp đứng một mình, dạng ba byte của engine
	"\xff", "\x80", "\xe2\x82", "\xf0\x9f", // byte hỏng, chuỗi cụt: JavaScript thấy U+FFFD
}

// unitsOf là các đơn vị UTF-16 của s, theo luật của engine (core/javascript/text.go): một nửa cặp đứng một mình
// viết bằng ba byte ED A0..BF xx, một byte hỏng là U+FFFD.
func unitsOf(s string) []uint16 {
	out := []uint16{} // chuỗi rỗng là [] trong JSON cho node, không phải null
	for i := 0; i < len(s); {
		if i+3 <= len(s) && s[i] == 0xED && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2]&0xC0 == 0x80 {
			out = append(out, 0xD000|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F))
			i += 3
			continue
		}
		c, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if c < 0x10000 {
			out = append(out, uint16(c))
			continue
		}
		c -= 0x10000
		out = append(out, uint16(0xD800+c>>10), uint16(0xDC00+c&0x3FF))
	}
	return out
}

func randomText(r *rand.Rand) string {
	s := ""
	for range r.IntN(5) {
		s += comparePieces[r.IntN(len(comparePieces))]
	}
	return s
}

func relation(run javascript.Run, op, a, b string) value.Value {
	return javascript.Relation(run, op, value.String(a), value.String(b))
}

func TestRelationMatchesUnits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 200000 {
		a, b := randomText(r), randomText(r)
		if i%7 == 0 {
			b = a + randomText(r) // một chuỗi là đầu của chuỗi kia
		}
		want := slices.Compare(unitsOf(a), unitsOf(b))
		for _, c := range []struct {
			op   string
			want bool
		}{{"<", want < 0}, {">", want > 0}, {"<=", want <= 0}, {">=", want >= 0}} {
			if got := relation(run{}, c.op, a, b).Boolean(); got != c.want {
				t.Fatalf("%q %s %q = %v, want %v (units %v %v)", a, c.op, b, got, c.want, unitsOf(a), unitsOf(b))
			}
		}
	}
}

// Thứ tự của node, cho mọi cặp ghép từ hai mảnh (nửa cặp đứng một mình gửi bằng đơn vị, node dựng bằng fromCharCode;
// Go dựng lại bằng fromUnits của harness_test.go).
func TestRelationMatchesNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	var texts [][]uint16
	for _, p := range comparePieces {
		for _, q := range comparePieces {
			texts = append(texts, unitsOf(p+q))
		}
	}
	input, _ := json.Marshal(texts)
	script := "const t=" + string(input) + ".map((u)=>String.fromCharCode(...u));const out=[];" +
		"for(const a of t)for(const b of t)out.push(a<b?-1:a>b?1:0);console.log(JSON.stringify(out))"
	command := exec.Command(node)
	command.Stdin = strings.NewReader(script)
	out, err := command.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			t.Fatalf("node: %v\n%s", err, e.Stderr)
		}
		t.Fatal(err)
	}
	var want []int
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(texts)*len(texts) {
		t.Fatalf("node gave %d answers for %d pairs", len(want), len(texts)*len(texts))
	}
	i := 0
	for _, x := range texts {
		for _, y := range texts {
			a, b := fromUnits(x), fromUnits(y)
			got := 0
			switch {
			case relation(run{}, "<", a, b).Boolean():
				got = -1
			case relation(run{}, ">", a, b).Boolean():
				got = 1
			}
			if got != want[i] {
				t.Fatalf("%v vs %v: %d, node %d", x, y, got, want[i])
			}
			i++
		}
	}
}

func TestRelationAllocatesNothing(t *testing.T) {
	a, b := value.String("khách-hàng-001"), value.String("khách-hàng-002")
	long, longer := value.String(strings.Repeat("ệ", 1000)+"a"), value.String(strings.Repeat("ệ", 1000)+"b")
	if n := testing.AllocsPerRun(1000, func() {
		javascript.Relation(run{}, "<", a, b)
		javascript.Relation(run{}, "<", long, longer)
	}); n != 0 {
		t.Fatalf("%v allocations a comparison", n)
	}
}

// spending là một Run đếm năng lượng code Go của engine tiêu (javascript.Meter), không có trần.
type spending struct {
	run
	spent uint64
}

func (m *spending) Room(uint64) value.Value    { return value.Value{} }
func (m *spending) Made(uint64) value.Value    { return value.Value{} }
func (m *spending) Spend(n uint64) value.Value { m.spent += n; return value.Value{} }
func (m *spending) Keep(javascript.Kept) int   { return 0 }
func (m *spending) LetGo(int)                  {}

// Năng lượng theo việc đọc (core/javascript/work.go): phần đầu chung tính trước theo chuỗi ngắn hơn, 64 byte một
// đơn vị như ===; từ chỗ khác, các byte đọc từng đơn vị tính sau, một byte một đơn vị. Chuỗi dưới 256 byte là giá
// của lệnh.
func TestRelationChargesWhatItReads(t *testing.T) {
	viet := strings.Repeat("ệ", 1000) // 3000 byte
	for _, c := range []struct {
		name  string
		a, b  string
		spent uint64
	}{
		{"short", "khách-hàng-001", "khách-hàng-002", 0},
		{"equal megabyte", strings.Repeat("y", 1<<20), strings.Repeat("y", 1<<20), 1 << 20 / 64},
		{"long prefix, one letter apart", viet + "a", viet + "b", 3001 / 64},
		{"bad bytes all the way", strings.Repeat("\xff", 1000), strings.Repeat("\x80", 1000), 1000/64 + 2000},
	} {
		m := &spending{}
		if r := relation(m, "<", c.a, c.b); r.IsInvalid() {
			t.Fatalf("%s: %v", c.name, r.Error())
		}
		if m.spent != c.spent {
			t.Errorf("%s: spent %d, want %d", c.name, m.spent, c.spent)
		}
	}
}
