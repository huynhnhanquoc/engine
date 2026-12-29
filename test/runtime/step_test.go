package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Bước nhảy của vòng đếm (engine2/docs/language.md mục 3.4): i *= n, i /= n và i = … bên cạnh i++, i--, i += n, i -= n
// (27/12/2026). Các câu trả lời là của node.
func TestStepsOfACountingFor(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{`for (let i = 1; i <= 100; i *= 2) { t.push(i); } return t;`, `[1,2,4,8,16,32,64]`},
		{`for (let i = 8; i >= 1; i /= 2) { t.push(i); } return t;`, `[8,4,2,1]`},
		{`for (let i = 0; i < 10; i += 4) { t.push(i); } for (let i = 3; i > 0; i -= 2) { t.push(i); } return t;`, `[0,4,8,3,1]`},
		{`for (let i = 0; i < 10; i = i + 3) { t.push(i); } return t;`, `[0,3,6,9]`},
		{`for (let i = 100; i > 1; i = Math.floor(i / 3)) { t.push(i); } return t;`, `[100,33,11,3]`},
		{`for (let i = 1; i < 40; i *= 3) { if (i === 3) { continue; } t.push(i); } return t;`, `[1,9,27]`},
		{`for (let n = { v: 1, next: { v: 2, next: null } }; n !== null; n = n.next) { t.push(n.v); } return t;`, `[1,2]`},
		// mỗi lượt một biến đếm: hàm của lượt trước giữ giá trị của nó, và bước nhảy đọc cái thân vừa đổi
		{`for (let i = 1; i < 30; i *= 2) { t.push(() => i); i += 1; } return t.map((f) => f());`, `[2,5,11,23]`},
		{`for (let i = 0; i < 7; i = (() => i + 2)()) { t.push(() => { i = i + 1; return i; }); } return [t.map((f) => f()), t.map((f) => f())];`, `[[1,3,5,7],[2,4,6,8]]`},
	} {
		if v := answer("const t = []; " + c.source); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
	for _, update := range []string{"i %= 3", "i **= 0", "i &&= 0", "i ||= 0", "i ??= 0", "j = i", "j *= 2", "o.v = 1", "[i] = [1]", "i + 1", "i"} {
		source := "let j = 0; const o = { v: 0 }; for (let i = 5; i > 2; " + update + ") { return i; }"
		if v := answer(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), "changes its counter") {
			t.Errorf("%s: got %v %v, want an error about the counter", source, v, v.Error())
		}
	}
	// không bước nào chứng minh vòng dừng: năng lượng là chốt chặn
	for _, update := range []string{"i *= 2", "i /= 2", "i = i"} {
		if v := answer("for (let i = 0; i < 1; " + update + ") {}"); v.Code() != value.EnergyCode {
			t.Errorf("%s: got %v %v, want ENERGY_LIMIT", update, v, v.Error())
		}
	}
}

// Điều kiện của vòng đếm so sánh biến đếm (28/12/2026): thứ khác là một while viết kiểu khác.
func TestTheConditionOfACountingFor(t *testing.T) {
	for _, c := range []struct{ condition, want string }{
		{"i < 3", "3"}, {"i <= 3", "4"}, {"3 > i", "3"}, {"3 >= i", "4"}, {"i !== 3", "3"}, {"i != 3", "3"}, {"3 !== i", "3"}, {"3 != i", "3"},
		{"(i < 3)", "3"}, {"(i) < list.length", "2"}, {"i < (done ? 0 : 1)", "1"}, {"i > 3", "0"}, {"3 < i", "0"},
	} {
		source := "const list = [1, 2]; const done = false; let n = 0; for (let i = 0; " + c.condition + "; i++) { n++; } return n;"
		if v := answer(source); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", source, v, v.Error(), c.want)
		}
	}
	for _, condition := range []string{
		"i", "!i", "true", "ok", "ok < 3", "f()", "f(i)", "i < 3 && ok", "ok && i < 3", "i < 3 || ok", "i ?? ok", "!(i < 3)", "i === 0", "i == 0",
		"i + 1", "i + 1 < 3", "-i > -3", "o.i < 3", "i.v < 3", "ok ? i < 3 : false", "i = 0", "i++ < 3", "typeof i !== ok", "() => i < 3",
	} {
		source := "const ok = true; const o = { i: 0 }; const f = () => false; for (let i = 0; " + condition + "; i++) { return i; }"
		if v := answer(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), "compares its counter") {
			t.Errorf("%s: got %v %v, want an error about the condition", source, v, v.Error())
		}
	}
}
