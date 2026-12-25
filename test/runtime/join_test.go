package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Nối chuỗi tại chỗ (core/value/join.go, 24/12/2026).

// Một chuỗi dựng từng mảnh trong một vòng lặp xong với năng lượng mặc định: trước đây mỗi vòng chép lại cả chuỗi, nên
// 3.000 dòng HTML hết năng lượng.
func TestATextBuiltPieceByPiece(t *testing.T) {
	for _, c := range []struct {
		name, source string
		want         float64
	}{
		{"+", `let s = ""; for (let i = 0; i < 100000; i++) { s = s + "x"; } return s.length;`, 100000},
		{"+ of a number", `let s = ""; for (let i = 0; i < 100000; i++) { s = s + i; } return s.length;`, 488890},
		{"a template", "let s = \"\"; for (let i = 0; i < 100000; i++) { s = `${s}-${i}`; } return s.length;", 588890},
		{"rows of HTML", `let s = ""; for (let i = 0; i < 3000; i++) { s = s + "<li class='item'>" + i + "</li>"; } return s.length;`, 76890},
		{"two texts at once", `let s = "", u = ""; for (let i = 0; i < 50000; i++) { s = s + "x"; u = u + "yz"; } return s.length + u.length;`, 150000},
	} {
		v, err := run(t, c.source, 0)
		if err != nil || v.IsInvalid() || v.Number() != c.want {
			t.Errorf("%s: got %v %v %v, want %v", c.name, v, v.Error(), err, c.want)
		}
	}
}

// Các chuỗi từ cùng một chuỗi nối tiếp theo hai cách, và những bản cũ còn giữ, không thấy nhau.
func TestTextsJoinedInPlaceStayTheirOwn(t *testing.T) {
	source := `const long = "y".repeat(300);
let s = long + "a"; s = s + "b";
const t = s + "1", u = s + "2", kept = [s];
s = s + "c"; kept.push(s); s = s + "d";
return [t, u, kept[0], kept[1], s].map((x) => x.slice(300));`
	v, err := run(t, source, 0)
	if err != nil || text(t, v) != `["ab1","ab2","ab","abc","abcd"]` {
		t.Errorf("got %s %v", text(t, v), err)
	}
}

// Năng lượng và byte của một phép nối: cả chuỗi khi chép, chỉ phần thêm khi còn chỗ.
func TestJoinCountsWhatItCopies(t *testing.T) {
	var run value.Execution
	run.Start(nil, 1<<40, 1<<30, nil)
	cost := func(a, b value.Value) (joined value.Value, units int64, bytes uint64) {
		units, bytes = run.Energy(), run.Bytes()
		joined = run.Join(a, b)
		return joined, units - run.Energy(), run.Bytes() - bytes
	}
	first := value.String(strings.Repeat("f", 1600))
	piece := value.String(strings.Repeat("p", 160))
	for i, want := range []struct {
		units int64
		bytes uint64
	}{
		{1760 / 16, 1760},         // nối lần đầu: không chừa chỗ
		{1920 / 16, 1920 * 5 / 4}, // nối tiếp: chép lần nữa, chừa một phần tư
		{160 / 16, 0},             // còn chỗ: chỉ phần thêm
		{160 / 16, 0},
	} {
		joined, units, bytes := cost(first, piece)
		if units != want.units || bytes != want.bytes {
			t.Errorf("join %d: %d units %d bytes, want %d and %d", i, units, bytes, want.units, want.bytes)
		}
		first = joined
	}
	fresh := value.String(strings.Repeat("g", 1600))
	for _, side := range []value.Value{first, fresh} {
		for _, pair := range [][2]value.Value{{side, value.String("")}, {value.String(""), side}} {
			if whole, units, bytes := cost(pair[0], pair[1]); units != 0 || bytes != 0 || !whole.Identical(side) {
				t.Errorf("a side alone is itself: %d units %d bytes", units, bytes)
			}
		}
	}
	// hai nửa gặp nhau: chép cả chuỗi, dù còn chỗ
	half, _, _ := cost(first, value.String("😀").Cut(0, 1))
	if _, units, _ := cost(half, value.String("😀").Cut(1, 2)); units != int64(half.Length().Number()+5)/16 {
		t.Errorf("halves that meet: %d units", units)
	}
}

// Hai nửa của một ký tự gặp nhau ở chỗ nối thành lại ký tự ấy, cả khi chuỗi đang nối tại chỗ.
func TestJoinInPlaceMakesTheCharacter(t *testing.T) {
	v, err := run(t, `const e = "😀"; let s = "y".repeat(300) + "a"; s = s + "b"; s = s + e.slice(0, 1); s = s + e.slice(1); s = s + "z";
return [s.slice(300), s.length];`, 0)
	if err != nil || text(t, v) != `["ab😀z",305]` {
		t.Errorf("got %s %v", text(t, v), err)
	}
}

// Một lượt chạy giữ nhiều chuỗi dựng từng mảnh vẫn dừng ở trần của nó.
func TestMemoryOfTextsJoinedInPlace(t *testing.T) {
	wantMemoryLimit(t, runMetered(t, `const kept = [];
for (let i = 0; i < 100; i++) { let s = "y".repeat(1000000) + i; s = s + "a"; s = s + "b"; kept.push(s); }
return kept.length;`, 16*mib))
	wantMemoryLimit(t, runMetered(t, `let s = "y".repeat(100000); for (let i = 0; i < 1000; i++) { s = s + "y".repeat(100000); } return s.length;`, 16*mib))
}
