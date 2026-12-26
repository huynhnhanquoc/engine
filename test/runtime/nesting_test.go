package runtime_test

import (
	"strings"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Mã lồng quá sâu và giá trị lồng quá sâu là lỗi của file ấy, không bao giờ là một tiến trình chết hay một CPU treo
// (26/12/2026): ba triệu dấu - liền nhau làm tràn ngăn xếp Go, một mảng lồng 80.000 tầng giữ JSON.stringify 18 giây.

const tooNested = "the code is nested deeper than 1000 levels"

func TestNestedCode(t *testing.T) {
	kinds := []struct {
		name                      string
		before, open, inner, shut string
		levels                    int  // số tầng một lần lặp
		flat                      bool // parser đọc bằng vòng lặp, chỉ cây là sâu
	}{
		{"unary", "return ", "- ", "1", "", 1, false},
		{"not", "return ", "!", "1", "", 1, false},
		{"typeof", "return ", "typeof ", "1", "", 1, false},
		{"parentheses", "return ", "(", "1", ")", 1, false},
		{"array", "return ", "[", "1", "]", 1, false},
		{"object", "return ", "{a:", "1", "}", 1, false},
		{"index", "const a = [0]; return ", "a[", "0", "]", 1, false},
		{"call", "const f = (x) => x; return ", "f(", "1", ")", 1, false},
		{"arrow", "const f = ", "x=>", "1", "", 1, false},
		{"template", "return ", "`${", "1", "}`", 1, false},
		{"power", "return ", "1**", "1", "", 1, false},
		{"conditional", "return ", "0?1:", "1", "", 1, false},
		{"assignment", "let a; ", "a=", "1", "", 1, false},
		{"sum", "return ", "1+", "1", "", 1, true},
		{"and", "return ", "1&&", "1", "", 1, true},
		{"member", "const a = {}; return a?.b", ".b", "", "", 1, true},
		{"pattern", "const ", "[", "a", "] = []", 1, false},
		{"assigned pattern", "let a; ", "[", "a", "]", 1, false},
		{"block", "", "{", "", "}", 1, false},
		{"if", "", "if(1)", "{}", "", 1, false},
		{"else if", "", "if(0){}else ", "{}", "", 1, false},
		{"for", "", "for(const x of [1])", "{}", "", 1, false},
		{"switch", "", "switch(1){case 1:", "", "}", 1, false},
		{"function", "", "function f(){", "", "}", 1, false},
		{"arrow body", "const f = ", "()=>{return ", "1", "}", 2, false},
	}
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			source := func(n int) string {
				return k.before + strings.Repeat(k.open, n) + k.inner + strings.Repeat(k.shut, n)
			}
			if v := vm.New().Eval(source(900 / k.levels)); v.IsInvalid() && strings.Contains(v.Error().Error(), tooNested) {
				t.Errorf("900 levels: %v", v.Error())
			}
			if v := vm.New().Eval(source(1005)); !v.IsInvalid() || !strings.Contains(v.Error().Error(), tooNested) {
				t.Errorf("1005 levels: %.120v", v.Error())
			}
			// parser tự dừng, không đợi lượt phân giải: nó đệ quy trước. Một dãy a + b, a.b thì nó đọc bằng vòng lặp
			start := time.Now()
			_, err := syntax.Parse("test.work", source(100_000))
			if refused := err != nil && strings.Contains(err.Error(), tooNested); refused == k.flat {
				t.Errorf("the parser at 100000 levels: %.120v", err)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("the parser took %v", took)
			}
		})
	}
	// một tầng parser thấy là một cái cây ngắn, nhưng mỗi tầng có một phép cộng dài: cây sâu 810.000
	source := "return " + strings.Repeat("(1+", 900) + "1" + strings.Repeat(")"+strings.Repeat("+1", 900), 900)
	if v := vm.New().Eval(source); !v.IsInvalid() || !strings.Contains(v.Error().Error(), tooNested) {
		t.Errorf("a sum in each parenthesis: %.120v", v.Error())
	}
}

func TestNestedValues(t *testing.T) {
	array := "let a = []; for (let i = 0; i < 100000; i++) { a = [a]; } return "
	deep := "RANGE maximum call stack size exceeded"
	for _, c := range []struct{ name, source, want string }{
		{"String", array + "String(a);", deep},
		{"template", array + "`${a}`;", deep},
		{"join", array + "a.join();", deep},
		{"toString", array + "a.toString();", deep},
		{"==", array + "a == 1;", deep},
		{"flat", array + "a.flat(Infinity).length;", deep},
		{"flat to a depth", array + "String(a.flat(500).length);", "1"},
		{"JSON.stringify", array + "JSON.stringify(a);", deep},
		{"JSON.stringify of objects", "let a = {}; for (let i = 0; i < 100000; i++) { a = { a }; } return JSON.stringify(a);", deep},
		{"900 levels", "let a = []; for (let i = 0; i < 900; i++) { a = [a]; } return [JSON.stringify(a).length, String(a), a.flat(Infinity).length].join();", "1802,,0"},
		{"each walk leaves the levels it entered", "let a = []; for (let i = 0; i < 900; i++) { a = [a]; } for (let i = 0; i < 20; i++) { JSON.stringify(a); String(a); a.flat(Infinity); safe(() => JSON.stringify([[Math]])); safe(() => String([[Math]])); safe(() => [[Array(2)]].flat(3)); } return JSON.stringify([[JSON.stringify(a).length]]);", "[[1802]]"},
		{"safe does not hold it, as it holds no limit", "let a = []; for (let i = 0; i < 2000; i++) { a = [a]; } safe(() => JSON.stringify(a)); return \"went on\";", deep},
		// lời gọi và giá trị lồng nhau cùng một trần: mỗi chữ gọi lại chương trình, chương trình lại gọi chữ ấy
		{"calls and arrays together", "let a; const o = { toString: () => String(a) }; a = o; for (let i = 0; i < 300; i++) { a = [a]; } return String(a);", deep},
		{"calls and JSON together", "let a; const o = { toJSON: () => JSON.stringify(a) }; a = o; for (let i = 0; i < 300; i++) { a = [a]; } return JSON.stringify(a);", deep},
		{"an array that holds itself", "const a = [1]; a.push(a, 2); return [String(a), a.flat(2).length].join(\" \");", "1,,2 7"},
		{"an array that holds itself, all the way", "const a = [1]; a.push(a, 2); return a.flat(Infinity);", deep},
		{"holes at the bottom", "return [[[Array(2)]]].flat(3);", "TYPE a.flat(…): the array Array(n) made still has holes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			v := vm.New().Eval(c.source)
			got := v.String()
			if v.IsInvalid() {
				got = v.Code() + " " + v.Error().Error()
			}
			code, message, _ := strings.Cut(c.want, " ")
			if v.IsInvalid() && (v.Code() != code || !strings.Contains(got, message)) || !v.IsInvalid() && got != c.want {
				t.Errorf("got %.200q, want %q", got, c.want)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}

// Việc của một giá trị dùng chung nhiều lần tính theo số lần đi qua, không theo số byte viết ra: hết năng lượng thì dừng.
func TestNestedWorkIsSpent(t *testing.T) {
	for _, c := range []struct{ name, source string }{
		{"flat of empty arrays", "let a = []; for (let i = 0; i < 30; i++) { a = [a, a, a]; } return a.flat(Infinity);"},
		{"one long chain many times", "let a = []; for (let i = 0; i < 900; i++) { a = [a]; } return String(Array(100000).fill(a));"},
		{"the chain in JSON", "let a = []; for (let i = 0; i < 900; i++) { a = [a]; } return JSON.stringify(Array(100000).fill(a));"},
		{"a long text under many arrays", "let a = \"x\".repeat(4000000); for (let i = 0; i < 900; i++) { a = [a]; } return String(a);"},
		{"the text of a large array", "const a = Array(100000).fill(1); for (let i = 0; i < 100; i++) { String(a); } return 1;"},
		{"keys JSON drops", "const o = {}; for (let i = 0; i < 1000; i++) { o[\"k\" + i] = undefined; } return JSON.stringify(Array(100000).fill(o));"},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			if v := vm.New().Eval(c.source); v.Code() != "ENERGY_LIMIT" {
				t.Errorf("got %.80q %.80v, want ENERGY_LIMIT", v.Code(), v.Error())
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("took %v", took)
			}
		})
	}
}
