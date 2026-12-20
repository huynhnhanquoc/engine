package value_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Chữ của chuỗi trên Value có ba nhánh: chuỗi giao xuống Text và ra chuỗi, lỗi đi qua nguyên vẹn, loại khác là
// TypeError có tên chữ và loại gặp.
func TestTextWordsOnValue(t *testing.T) {
	words := []struct {
		name string
		call func(value.Value) value.Value
		in   string
		want string
	}{
		{"TrimSpace", value.Value.TrimSpace, " \t\u00a0a b\u3000\n", "a b"},
		{"TrimSpaceLeft", value.Value.TrimSpaceLeft, " \ufeffa b ", "a b "},
		{"TrimSpaceRight", value.Value.TrimSpaceRight, " a b\u2028\u200a", " a b"},
		{"MergeSurrogates", value.Value.MergeSurrogates, "x\xed\xa0\xbd\xed\xb8\x80y", "x\U0001F600y"},
	}
	others := []struct {
		value value.Value
		kind  string
	}{
		{value.Number(5), "number"},
		{value.Null(), "null"},
		{value.Value{}, "undefined"},
		{value.Boolean(true), "boolean"},
	}
	for _, w := range words {
		got := w.call(value.String(w.in))
		if !got.IsString() || got.String() != w.want {
			t.Errorf("%s(%q) = %q (string %v), want %q", w.name, w.in, got.String(), got.IsString(), w.want)
		}
		// Text cho cùng kết quả: Value chỉ hỏi loại rồi giao xuống.
		failure := value.RangeError("first step failed")
		if got := w.call(failure); !got.IsInvalid() || got.Code() != value.RangeCode || got.Message() != failure.Message() {
			t.Errorf("%s(an error) = %v %q %q, want the same error back", w.name, got.IsInvalid(), got.Code(), got.Message())
		}
		for _, other := range others {
			got := w.call(other.value)
			want := w.name + ": expected a string, got " + other.kind
			if !got.IsInvalid() || got.Code() != value.TypeCode || got.Message() != want {
				t.Errorf("%s(%s) = %v %q %q, want TypeError %q", w.name, other.kind, got.IsInvalid(), got.Code(), got.Message(), want)
			}
		}
	}
}

// Nối được: hỏng ở bước đầu thì lỗi ấy tới cuối, không bước nào phải kiểm giữa chừng.
func TestTextWordsChain(t *testing.T) {
	if got := value.String("  \xed\xa0\xbd\xed\xb8\x80 ").MergeSurrogates().TrimSpace(); got.String() != "\U0001F600" {
		t.Errorf("chain = %q, want the emoji", got.String())
	}
	got := value.Number(1).TrimSpace().MergeSurrogates().TrimSpaceRight()
	if got.Code() != value.TypeCode || got.Message() != "TrimSpace: expected a string, got number" {
		t.Errorf("chain from a number = %q %q, want the first step's TypeError", got.Code(), got.Message())
	}
}

// Text làm việc thật và luôn là chuỗi: TextOf và v.Text() cho cùng kết quả như chữ trên Value.
func TestTextOfMatchesValue(t *testing.T) {
	s := " \u00a0chào\t"
	if a, b := value.TextOf(s).TrimSpace().String(), value.String(s).TrimSpace().String(); a != "chào" || a != b {
		t.Errorf("TextOf(s).TrimSpace() = %q, value.String(s).TrimSpace() = %q, want %q", a, b, "chào")
	}
	if got := value.Number(3).Text().String(); got != "" {
		t.Errorf("Number(3).Text() = %q, want empty as v.String()", got)
	}
}

// Text đọc sẵn (Indexed) cho cùng độ dài, cùng lát cắt, cùng chỗ tìm thấy như Text: mọi cặp chuỗi ở những chỗ khó
// (ASCII, chữ có dấu, emoji, nửa cặp đứng một mình).
func TestTextReadsMatchTheFunctions(t *testing.T) {
	pieces := []string{"", "a", "ab", "-", "ờ", "Phường", "😀", "a😀b", "\xed\xa0\xbd", "\xed\xb8\x80", "x-y-z", "ờ-ờ", "😀-😀"}
	for _, s := range pieces {
		for _, form := range []value.IndexedText{value.TextOf(s).Indexed()} {
			n := value.TextOf(s).Length()
			if got := form.Length(); got != n {
				t.Errorf("Indexed(%q).Length() = %d, want %d", s, got, n)
			}
			for a := 0; a <= n; a++ {
				for b := a; b <= n; b++ {
					if got, want := form.Slice(a, b), value.TextOf(s).Slice(a, b).String(); got != want {
						t.Errorf("Indexed(%q).Slice(%d, %d) = %q, want %q", s, a, b, got, want)
					}
				}
			}
			for _, needle := range pieces {
				for _, other := range []value.IndexedText{value.TextOf(needle).Indexed()} {
					for from := 0; from <= n+1; from++ {
						if got, want := form.Index(other, from), value.TextOf(s).Index(value.TextOf(needle), from); got != want {
							t.Errorf("Indexed(%q).Index(%q, %d) = %d, want %d", s, needle, from, got, want)
						}
					}
				}
			}
		}
	}
}

// Slice nhận một đầu quá cuối là cuối, cả khi cắt giữa một cặp.
func TestTextSlicePastTheEnd(t *testing.T) {
	cases := []struct {
		s          string
		start, end int
		want       string
	}{
		{"ab", 1, 100, "b"},
		{"ab", 5, 100, ""},
		{"ờa", 1, 100, "a"},
		{"a😀", 2, 100, "\xed\xb8\x80"}, // nửa thấp của 😀
		{"😀b", 0, 1, "\xed\xa0\xbd"},   // nửa cao
		{"😀", 3, 100, ""},
	}
	for _, c := range cases {
		if got := value.TextOf(c.s).Slice(c.start, c.end).String(); got != c.want {
			t.Errorf("TextOf(%q).Slice(%d, %d) = %q, want %q", c.s, c.start, c.end, got, c.want)
		}
	}
}

// Concat ghép hai nửa ở chỗ nối, không đụng chữ Hàn (0xED mở đầu U+D000–U+D7FF, không phải nửa cặp).
func TestTextConcat(t *testing.T) {
	high, low := value.TextOf("😀").Slice(0, 1).Text(), value.TextOf("😀").Slice(1, 2).Text()
	if got := high.Concat(low).String(); got != "😀" {
		t.Errorf("high + low = %q, want the emoji", got)
	}
	if got := low.Concat(high).String(); got != "\xed\xb8\x80\xed\xa0\xbd" {
		t.Errorf("low + high = %q, want the two halves as they are", got)
	}
	if got := value.TextOf("한").Concat(value.TextOf("국")).String(); got != "한국" {
		t.Errorf("한 + 국 = %q", got)
	}
}

// MergeSurrogates không chép một chuỗi không có cặp nào để ghép, kể cả chữ Hàn có byte 0xED.
func TestMergeSurrogatesDoesNotCopy(t *testing.T) {
	for _, s := range []string{"abc", "Phường", "힣한국어", "\xed\xb8\x80\xed\xa0\xbd"} {
		text := value.TextOf(s)
		var got value.Value
		if n := testing.AllocsPerRun(10, func() { got = text.MergeSurrogates() }); n != 0 {
			t.Errorf("MergeSurrogates(%q) made %v allocations, want 0", s, n)
		}
		if got.String() != s {
			t.Errorf("MergeSurrogates(%q) = %q", s, got.String())
		}
	}
	if got := value.TextOf("힣\xed\xa0\xbd\xed\xb8\x80힣").MergeSurrogates().String(); got != "힣😀힣" {
		t.Errorf("merge after Hangul = %q, want 힣😀힣", got)
	}
}

// FromUnit và FromUnits: một nửa cặp giữ dạng ba byte, hai nửa đứng cạnh nhau là một ký tự.
func TestFromUnits(t *testing.T) {
	if got := value.FromUnit('a').String(); got != "a" {
		t.Errorf("FromUnit('a') = %q", got)
	}
	if got := value.FromUnit(0xD83D).String(); got != "\xed\xa0\xbd" {
		t.Errorf("FromUnit(0xD83D) = %q", got)
	}
	if got := value.FromUnits([]uint16{0xD83D, 0xDE00}).String(); got != "😀" {
		t.Errorf("FromUnits(D83D DE00) = %q", got)
	}
}
