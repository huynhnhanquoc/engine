package runtime_test

import (
	goruntime "runtime"
	"testing"
)

// Go giữ cả một chuỗi khi còn một khúc của nó, nên một lượt chạy giữ các khúc nhỏ của nhiều chuỗi lớn từng vượt trần của
// nó nhiều lần mà bộ đếm chỉ thấy các khúc (25/12/2026). Mỗi chương trình ở đây làm ra 32 MB, giữ một phần của mỗi chuỗi,
// dưới trần 4 MB: hoặc dừng ở MEMORY_LIMIT, hoặc thật sự giữ không quá trần và một phần tám (value.Execution.Lend).
func TestMemoryAPieceHoldsItsText(t *testing.T) {
	const long = `const s = "y".repeat(320000) + "|" + i; `
	for _, c := range []struct {
		name, body string
		rounds     string
		finishes   bool
	}{
		{"a prefix beside its text", long + `kept.push(s, s.slice(0, 1024));`, "100", false},
		{"its text beside a prefix", long + `kept.push(s.slice(0, 1024), s);`, "100", false},
		{"one unit", long + `kept.push(s.slice(0, 1));`, "100", true},
		{"a short end", long + `kept.push(s.slice(-9));`, "100", true},
		{"substring", long + `kept.push(s.substring(9, 99));`, "100", true},
		{"trim", `const s = "y" + " ".repeat(320000) + i; kept.push(s.slice(0, 200000).trim());`, "100", true},
		{"a piece of split", long + `kept.push(s.split("|")[1]);`, "100", true},
		{"a unit of split", `const s = "y".repeat(40000) + i; kept.push(s.split("")[7]);`, "800", true},
		{"a character of a spread", long + `kept.push([...s.slice(0, 20)][3]);`, "100", true},
		{"the first character of for of", `const s = "é" + "y".repeat(3200) + i; for (const c of s) { kept.push(c); break; }`, "10000", true},
		{"a text JSON.parse read", long + `kept.push(JSON.parse("[\"" + s + "\",\"abc\"]")[1]);`, "100", true},
		{"a key JSON.parse read", long + `kept.push(Object.keys(JSON.parse("{\"k" + i + "\":\"" + s + "\"}"))[0]);`, "100", true},
		{"cut a little at a time", long + `let p = s; for (let j = 0; j < 15; j++) { p = p.slice(0, p.length * 0.6); } kept.push(p);`, "100", true},
		{"pieces of short texts", `const s = "y".repeat(250) + i; kept.push(s.slice(0, 1));`, "60000", false},
		{"pieces copied of one text", long + `for (let j = 0; j < 200; j++) { kept.push(s.slice(0, 200000 + j)); }`, "1", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var before, after goruntime.MemStats
			goruntime.GC()
			goruntime.ReadMemStats(&before)
			r := runMetered(t, `const kept = []; for (let i = 0; i < `+c.rounds+`; i++) { `+c.body+` } return kept;`, 4*mib)
			goruntime.GC()
			goruntime.ReadMemStats(&after)
			if r.IsInvalid() && r.Code() != "MEMORY_LIMIT" || c.finishes && r.IsInvalid() {
				t.Fatalf("got %v", r.Error())
			}
			if held := int64(after.HeapAlloc) - int64(before.HeapAlloc); held > 5*mib {
				t.Errorf("a run under 4 MB holds %d MB", held/mib)
			}
			goruntime.KeepAlive(r)
		})
	}
}

// Chỗ cho mượn hết thì khúc được chép, không phải một lỗi: cắt một nghìn chuỗi dài, giữ rất ít, vẫn chạy xong.
func TestMemoryPiecesPastWhatIsLent(t *testing.T) {
	r := runMetered(t, `let n = 0;
for (let i = 0; i < 1000; i++) {
	const s = "y".repeat(20000) + "|" + i;
	n += s.slice(5000).length + s.split("|")[1].length + JSON.parse("[\"" + s + "\"]")[0].length + s.trim().length;
}
return n;`, 4*mib)
	if r.Number() != 1000*(15001+20001+20001)+4*2890 {
		t.Errorf("got %v %v", r, r.Error())
	}
}
