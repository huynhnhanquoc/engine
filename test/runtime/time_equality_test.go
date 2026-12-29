package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Hai thời điểm không so bằng nhau được (engine2/docs/language.md mục 4.3, 29/12/2026): JavaScript so chỗ của hai object
// Date, một thời điểm của Kitwork không có chỗ. Mọi câu trả lời ở nửa sau là của node.
func TestTwoTimesHaveNoEquality(t *testing.T) {
	const given = "const a = new Date(0); const b = new Date(0); const later = new Date(1); "
	for _, source := range []string{
		"return a === b;", "return a !== b;", "return a == b;", "return a != b;", "return a === a;", "return a === later;", "return a != later;",
		"switch (a) { case b: return 1; } return 2;", "switch (a) { case null: return 1; case later: return 2; default: return 3; }",
		"return [a].includes(b);", "return [1, null, later].includes(a);", "return [a].indexOf(b);", "return [1, later].indexOf(a);",
		"return [a].lastIndexOf(b);", "return [later, 1].lastIndexOf(a);", "return Object.is(a, b);", "return Object.is(a, a);",
	} {
		if v := answer(given + source); v.Code() != value.TypeCode || !strings.Contains(v.Error().Error(), "a.getTime() === b.getTime()") {
			t.Errorf("%s: got %v %v, want the error about two times", source, v, v.Error())
		}
	}
	for _, c := range []struct{ source, want string }{
		{"return [a.getTime() === b.getTime(), a.getTime() === later.getTime(), +a === +b];", `[true,false,true]`},
		{"return [a < later, a > later, a <= b, a >= b, a - b, later - a];", `[true,false,true,true,0,1]`},
		{`return [a === null, a !== undefined, a == null, a != undefined, a === 0, 0 === a, a === "x", a === true, a === [], a == [], ({}) === a, a != {}];`,
			`[false,true,false,true,false,false,false,false,false,false,false,true]`},
		{`switch (a) { case null: return 1; case 0: return 2; case "x": return 3; default: return 4; }`, `4`},
		{`return [[1, null, "x"].includes(a), [a, later, 5].includes(5), [].includes(a), [a].includes(b, 1)];`, `[false,true,false,false]`},
		{`return [[1, "x"].indexOf(a), [a, 5].indexOf(5), [a].indexOf(b, 1), [1, "x"].lastIndexOf(a), [5, a].lastIndexOf(5), [1, a].lastIndexOf(b, 0)];`,
			`[-1,1,-1,-1,0,-1]`},
		{"return [Object.is(a, null), Object.is(a, 0), Object.is(undefined, a)];", `[false,false,false]`},
		{"const f = (at = b) => at.getTime(); const { x = later } = { x: a }; return [f(), f(later), x.getTime(), (a ?? b).getTime()];", `[0,1,0,0]`},
		{"return [later, a].findIndex((t) => t.getTime() === b.getTime());", `1`},
	} {
		if v := answer(given + c.source); v.String() != c.want {
			t.Errorf("%s: got %v %v, want %s", c.source, v, v.Error(), c.want)
		}
	}
}
