package value_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Phép trả Value của chuỗi có ba nhánh: chuỗi ra chuỗi, lỗi đi qua nguyên vẹn, loại khác là TypeError có tên phép và
// loại gặp. Nhờ vậy viết nối được: hỏng ở bước đầu thì lỗi ấy tới cuối.
func TestMergeSurrogatesOnValue(t *testing.T) {
	merge := value.Value.MergeSurrogates
	if got := merge(value.String("x\xed\xa0\xbd\xed\xb8\x80y")); got.String() != "x\U0001F600y" {
		t.Errorf("MergeSurrogates = %q, want the emoji", got.String())
	}
	failure := value.RangeError("first step failed")
	if got := merge(failure); got.Code() != value.RangeCode || got.Message() != failure.Message() {
		t.Errorf("MergeSurrogates(an error) = %q %q, want the same error back", got.Code(), got.Message())
	}
	for kind, other := range map[string]value.Value{"number": value.Number(5), "null": value.Null(), "undefined": {}, "boolean": value.Boolean(true)} {
		if got := merge(other); got.Code() != value.TypeCode || got.Message() != "MergeSurrogates: expected a string, got "+kind {
			t.Errorf("MergeSurrogates(%s) = %q %q", kind, got.Code(), got.Message())
		}
	}
	if got := value.Number(1).Cut(0, 1).MergeSurrogates().Cut(0, 1); got.Message() != "Cut: expected a string, got number" {
		t.Errorf("chain from a number = %q, want the first step's TypeError", got.Message())
	}
}

// Bảng chữ dựng từ các phương thức viết hoa của kiểu Go mỗi loại (text, number, datetime, *list): đúng các tên này là chữ của chương trình, không hơn. Một
// phương thức mới viết hoa thành chữ JavaScript ngay, nên phải thêm tên nó ở đây.
func TestTheWordsOfEachKind(t *testing.T) {
	for _, c := range []struct {
		table string
		got   []string
		want  string
	}{
		{"TextWords", slices.Sorted(maps.Keys(value.TextWords)), "includes indexOf isWellFormed lastIndexOf substr toLowerCase toUpperCase toWellFormed trim trimEnd trimLeft trimRight trimStart"},
		{"TextRunWords", slices.Sorted(maps.Keys(value.TextRunWords)), "at charAt charCodeAt codePointAt concat endsWith padEnd padStart repeat replace replaceAll slice split startsWith substring"},
		{"NumberWords", slices.Sorted(maps.Keys(value.NumberWords)), "toExponential toFixed toPrecision toString"},
		{"TimeWords", slices.Sorted(maps.Keys(value.TimeWords)), "getTime toISOString"},
		{"ArrayWords", slices.Sorted(maps.Keys(value.ArrayWords)), "at copyWithin fill includes indexOf lastIndexOf pop push reverse shift slice splice toReversed toSpliced unshift with"},
		{"ArrayRunWords", slices.Sorted(maps.Keys(value.ArrayRunWords)), "concat every filter find findIndex findLast findLastIndex flat flatMap forEach join map reduce reduceRight some sort toSorted toString"},
	} {
		if got := strings.Join(c.got, " "); got != c.want {
			t.Errorf("%s = %s\nwant %s", c.table, got, c.want)
		}
	}
}

// Tìm và cắt cho đúng cái đọc từng đơn vị cho, ở mọi cặp chuỗi khó (ASCII, chữ có dấu, emoji, nửa cặp đứng một mình):
// indexOf và lastIndexOf từ mọi vị trí, split, replaceAll.
func TestTextSearchesMatchTheUnits(t *testing.T) {
	run := &newRun(1 << 30).Execution
	pieces := []string{"", "a", "ab", "-", "ờ", "Phường", "😀", "a😀b", "\xed\xa0\xbd", "\xed\xb8\x80", "x-y-z", "ờ-ờ", "😀-😀"}
	for _, a := range pieces {
		for _, b := range pieces {
			s, needle := value.String(a), value.String(b)
			units, search := s.Units(), needle.Units()
			at := func(i int) bool {
				return i+len(search) <= len(units) && slices.Equal(units[i:i+len(search)], search)
			}
			for from := 0; from <= len(units)+1; from++ {
				first, last := -1, -1
				for i := min(from, len(units)); i <= len(units) && first < 0; i++ {
					if at(i) {
						first = i
					}
				}
				for i := min(from, len(units)); i >= 0 && last < 0; i-- {
					if at(i) {
						last = i
					}
				}
				if got := call(s, "indexOf", needle, value.Number(float64(from))); got.Number() != float64(first) {
					t.Errorf("%q.indexOf(%q, %d) = %v, want %d", a, b, from, got.Number(), first)
				}
				if got := call(s, "lastIndexOf", needle, value.Number(float64(from))); got.Number() != float64(last) {
					t.Errorf("%q.lastIndexOf(%q, %d) = %v, want %d", a, b, from, got.Number(), last)
				}
			}
			if len(search) == 0 {
				continue
			}
			var want []string
			start := 0
			for i := 0; i <= len(units); {
				if at(i) {
					want = append(want, value.FromUnits(units[start:i]).String())
					i += len(search)
					start = i
				} else {
					i++
				}
			}
			want = append(want, value.FromUnits(units[start:]).String())
			var got []string
			for _, piece := range callOn(run, s, "split", needle).Items() {
				got = append(got, piece.String())
			}
			if !slices.Equal(got, want) {
				t.Errorf("%q.split(%q) = %q, want %q", a, b, got, want)
			}
			if got := callOn(run, s, "replaceAll", needle, value.String("+")); got.String() != strings.Join(want, "+") {
				t.Errorf("%q.replaceAll(%q, \"+\") = %q, want %q", a, b, got.String(), strings.Join(want, "+"))
			}
		}
	}
}

// Cut nhận một đầu quá cuối là cuối, cả khi cắt giữa một cặp.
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
		if got := value.String(c.s).Cut(c.start, c.end).String(); got != c.want {
			t.Errorf("String(%q).Cut(%d, %d) = %q, want %q", c.s, c.start, c.end, got, c.want)
		}
	}
}

// Concat ghép hai nửa ở chỗ nối, không đụng chữ Hàn (0xED mở đầu U+D000–U+D7FF, không phải nửa cặp).
func TestTextConcat(t *testing.T) {
	high, low := value.String("😀").Cut(0, 1), value.String("😀").Cut(1, 2)
	if got := high.Concat(low).String(); got != "😀" {
		t.Errorf("high + low = %q, want the emoji", got)
	}
	if got := low.Concat(high).String(); got != "\xed\xb8\x80\xed\xa0\xbd" {
		t.Errorf("low + high = %q, want the two halves as they are", got)
	}
	if got := value.String("한").Concat(value.String("국")).String(); got != "한국" {
		t.Errorf("한 + 국 = %q", got)
	}
}

// MergeSurrogates không chép một chuỗi không có cặp nào để ghép, kể cả chữ Hàn có byte 0xED.
func TestMergeSurrogatesDoesNotCopy(t *testing.T) {
	for _, s := range []string{"abc", "Phường", "힣한국어", "\xed\xb8\x80\xed\xa0\xbd"} {
		text := value.String(s)
		var got value.Value
		if n := testing.AllocsPerRun(10, func() { got = text.MergeSurrogates() }); n != 0 {
			t.Errorf("MergeSurrogates(%q) made %v allocations, want 0", s, n)
		}
		if got.String() != s {
			t.Errorf("MergeSurrogates(%q) = %q", s, got.String())
		}
	}
	if got := value.String("힣\xed\xa0\xbd\xed\xb8\x80힣").MergeSurrogates().String(); got != "힣😀힣" {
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

// Chữ thuần của chuỗi: đối số đổi không gọi chương trình, một đối số là lỗi thì lỗi ấy là kết quả.
func TestTextReadingWords(t *testing.T) {
	s := value.String("ẹ😀ẹabc")
	for _, c := range []struct {
		name string
		got  value.Value
		want string
	}{
		{"includes", call(s, "includes", value.String("abc")), "true"},
		{"includes from", call(s, "includes", value.String("ẹ"), value.Number(4)), "false"},
		{"includes undefined", call(value.String("undefined"), "includes"), "true"},
		{"indexOf", call(s, "indexOf", value.String("ẹ"), value.Number(1)), "3"},
		{"indexOf number", call(value.String("a12"), "indexOf", value.Number(12)), "1"},
		{"indexOf past end", call(s, "indexOf", value.String(""), value.Number(99)), "7"},
		{"substr", call(s, "substr", value.Number(-3)), "abc"},
		{"substr length", call(s, "substr", value.Number(1), value.Number(2)), "😀"},
		{"trim", call(value.String(" \t\u00a0a b\u3000\n"), "trim"), "a b"},
		{"trimStart", call(value.String(" \ufeffa b "), "trimStart"), "a b "},
		{"trimLeft", call(value.String(" a "), "trimLeft"), "a "},
		{"trimEnd", call(value.String(" a b\u2028\u200a"), "trimEnd"), " a b"},
		{"trimRight", call(value.String(" a "), "trimRight"), " a"},
		{"toUpperCase", call(value.String("ờß"), "toUpperCase"), "ỜSS"},
		{"isWellFormed", call(value.FromUnits([]uint16{0x61, 0xD83D, 0x62}), "isWellFormed"), "false"},
		{"toWellFormed", call(value.FromUnits([]uint16{0x61, 0xD83D, 0x62}), "toWellFormed"), "a\uFFFDb"},
	} {
		got := c.got.NumberText()
		if c.got.IsString() {
			got = c.got.String()
		} else if c.got.IsBoolean() {
			got = c.got.ToString().String()
		}
		if c.got.IsInvalid() || got != c.want {
			t.Errorf("%s = %q (%s), want %q", c.name, got, c.got.Message(), c.want)
		}
	}
	if got := call(s, "indexOf", value.TypeError("boom")); got.Message() != "boom" {
		t.Errorf("indexOf(an error) = %q, want the error itself", got.Message())
	}
	if got := call(s, "indexOf", value.Object()); got.Code() != value.TypeCode {
		t.Errorf("indexOf(object) = %q, want a TypeError", got.Code())
	}
}
