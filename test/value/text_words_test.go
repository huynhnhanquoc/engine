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

// Text đọc sẵn (Indexed) cho cùng độ dài, cùng lát cắt, cùng chỗ tìm thấy như các hàm UnitLength,
// UnitSlice, UnitIndex: mọi cặp chuỗi ở những chỗ khó (ASCII, chữ có dấu, emoji, nửa cặp đứng một mình).
func TestTextReadsMatchTheFunctions(t *testing.T) {
	pieces := []string{"", "a", "ab", "-", "ờ", "Phường", "😀", "a😀b", "\xed\xa0\xbd", "\xed\xb8\x80", "x-y-z", "ờ-ờ", "😀-😀"}
	for _, s := range pieces {
		for _, form := range []value.IndexedText{value.TextOf(s).Indexed()} {
			n := value.UnitLength(s)
			if got := form.Length(); got != n {
				t.Errorf("Indexed(%q).Length() = %d, want %d", s, got, n)
			}
			for a := 0; a <= n; a++ {
				for b := a; b <= n; b++ {
					if got, want := form.Slice(a, b), value.UnitSlice(s, a, b); got != want {
						t.Errorf("Indexed(%q).Slice(%d, %d) = %q, want %q", s, a, b, got, want)
					}
				}
			}
			for _, needle := range pieces {
				for _, other := range []value.IndexedText{value.TextOf(needle).Indexed()} {
					for from := 0; from <= n+1; from++ {
						if got, want := form.Index(other, from), value.UnitIndex(s, needle, from); got != want {
							t.Errorf("Indexed(%q).Index(%q, %d) = %d, want %d", s, needle, from, got, want)
						}
					}
				}
			}
		}
	}
}
