package runtime_test

import "testing"

// Chữ của mảng trên Value (value.ArrayWords, 21/12/2026) tính năng lượng ở cửa gọi, theo bảng giá của
// core/runtime/invoke.go (arrayPrices): mỗi chữ theo số phần tử nó đi qua, như khi nó còn ở core/global. Tắt một giá
// thì ca của nó đỏ.
func TestArrayWordsPricedAtTheDoor(t *testing.T) {
	// n là 100 000 số khác nhau (workInputs): mỗi chữ đi qua cả mảng tốn ít nhất 1000 đơn vị
	for _, body := range []string{
		`n.includes(-1)`, `n.indexOf(-1)`, `n.lastIndexOf(-1)`, `n.copyWithin(0, 1)`, `n.fill(0)`, `n.shift()`,
		`n.unshift(1)`, `n.splice(0, 1)`, `n.slice()`, `n.with(0, 1)`, `n.toSpliced(0, 1)`, `n.reverse()`, `n.toReversed()`,
	} {
		if used := spent(t, body); used < 1000 {
			t.Errorf("%s: %d units, want at least 1000", body, used)
		}
	}
	// tìm thấy sớm thì chỉ tốn các phần tử đã so: n[10] ở chỗ 10, n[99990] ở chỗ 99990 khi tìm ngược
	for _, body := range []string{`n.indexOf(n[10])`, `n.lastIndexOf(n[99990])`, `n.at(-1)`, `n.pop()`, `n.push(1)`} {
		if used := spent(t, body); used > 100 {
			t.Errorf("%s: %d units, want a few instructions and the items compared", body, used)
		}
	}
	// gỡ một phần tử dời cả mảng: một đơn vị mỗi phần tử trên độ dài trước lời gọi (100 000), hơn a.pop() đúng chừng ấy
	for _, body := range []string{`n.shift()`, `n.splice(0, 1)`} {
		if used, pop := spent(t, body), spent(t, `n.pop()`); used-pop < 100000 {
			t.Errorf("%s: %d units, n.pop() %d: want 100000 more, one for each item before the call", body, used, pop)
		}
	}
	// chép, đảo theo bảng: slice 3 đơn vị mỗi phần tử, reverse 4, so 1
	if copied, compared := spent(t, `n.slice()`), spent(t, `n.indexOf(-1)`); copied < 3*compared-100 {
		t.Errorf("n.slice() %d units, n.indexOf(-1) %d: a copied item costs less than three compared", copied, compared)
	}
	if reversed, compared := spent(t, `n.toReversed()`), spent(t, `n.indexOf(-1)`); reversed < 4*compared-100 {
		t.Errorf("n.toReversed() %d units, n.indexOf(-1) %d: a reversed item costs less than four compared", reversed, compared)
	}
	// một chuỗi dài tìm thì mỗi phép so đọc nó: t là 100 000 chuỗi ngắn, a là 1 MB
	if long, short := spent(t, `t.includes(a)`), spent(t, `t.includes("zz")`); long < 100*short {
		t.Errorf("t.includes(a) %d units, t.includes(\"zz\") %d: comparing a 1 MB string costs nothing more", long, short)
	}
}
