package runtime_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Lát runtime đầu (23/11/2026): mỗi ca là một chương trình chạy từ đầu tới return, kết quả so bằng chữ JSON của nó.
// Lỗi so bằng mã và chỗ.

// run biên dịch và chạy source, trả giá trị return (hay lỗi biên dịch, lỗi lúc chạy).
func run(t *testing.T, source string, energy int64) (value.Value, error) {
	t.Helper()
	program, err := syntax.Parse("test.work", source)
	if err != nil {
		return value.Value{}, err
	}
	main, err := compiler.Compile(program, compiler.Options{Globals: global.Table()})
	if err != nil {
		return value.Value{}, err
	}
	result := runtime.New(runtime.Options{Prototypes: global.Prototypes(), Energy: energy}).Run(main)
	if result.IsInvalid() {
		return result, nil
	}
	return result, nil
}

// text là chữ của v để so: JSON.stringify qua chính runtime.
func text(t *testing.T, v value.Value) string {
	t.Helper()
	program, _ := syntax.Parse("text.work", "return (x) => JSON.stringify(x);")
	main, _ := compiler.Compile(program, compiler.Options{Globals: global.Table()})
	m := runtime.New(runtime.Options{Prototypes: global.Prototypes()})
	stringify := m.Run(main)
	out := m.Call(stringify, v)
	if out.IsInvalid() {
		return "!" + out.Error().Error()
	}
	if out.IsUndefined() {
		return "undefined"
	}
	return out.String()
}

func TestPrograms(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"numbers", `return 1 + 2 * 3 - 4 / 2 % 3;`, `5`},
		{"Number is a callable struct", "const f = Number.isInteger; return [typeof Number, [1, \"2\", \"x\"].map(Number), Number(), Number(undefined), Number(\"7\"), Number.isInteger(5), Number.isNaN(\"x\"), Number.parseInt === parseInt, Number.parseInt(\"12px\"), Number.MAX_SAFE_INTEGER, Number.NaN, Number.call(null, \"3\"), f === Number.isInteger, f(2.5), Object.hasOwn(Number, \"EPSILON\")];", `["function",[1,2,null],0,null,7,true,false,true,12,9007199254740991,null,3,true,false,true]`},
		{"the other callable globals", "return [String(), String(undefined), String.fromCharCode(104, 105), Array(2).length, Array.of(1, 2), Array.isArray([]), Array.from(\"ab\"), [0, 1, \"\"].filter(Boolean), typeof Date.now(), Date.UTC(2024, 0, 1), parseFloat(\"1.5x\"), isNaN(\"x\"), isFinite(\"2\"), encodeURIComponent(\"a b\"), decodeURI(\"a%20b\"), typeof parseInt, [\"1\", \"2\"].map(parseFloat)];", `["","undefined","hi",2,[1,2],true,["a","b"],[1],"number",1704067200000,1.5,true,true,"a%20b","a b","function",[1,2]]`},
		{"power is right to left", `return 2 ** 3 ** 2;`, `512`},
		// x % y theo JavaScript (19/12/2026: hai số nguyên dương dưới 2^53 lấy phần dư nguyên, còn lại math.Mod; mong
		// đợi lấy từ node). Hai vế qua biến, không phải chữ số viết sẵn; -0 viết ra bằng Object.is.
		{"remainder follows JavaScript", "const show = (x) => Object.is(x, -0) ? \"-0\" : String(x); " +
			"return [[7,3],[-7,3],[7,-3],[-7,-3],[6,3],[-6,3],[5.5,2],[-5.5,2],[7,2.5],[-0,5],[0,5],[0,-5],[5,0],[0,0],[-5,0],[NaN,2],[2,NaN],[Infinity,2],[-Infinity,2],[5,Infinity],[-5,Infinity],[5,-Infinity],[9007199254740991,2],[9007199254740992,3],[9007199254740994,7],[1e20,7],[7,9007199254740992],[6,7],[0.5,0.25],[2147483648,10],[4294967297,4294967296],[1,1]].map((p) => show(p[0] % p[1]));",
			`["1","-1","1","-1","0","-0","1.5","-1.5","2","-0","0","0","NaN","NaN","NaN","NaN","NaN","NaN","NaN","5","-5","5","1","2","6","2","7","6","0","8","1","0"]`},
		{"remainder of what is not a number", `const r = (a, b) => a % b; return [r("9", "4"), r(true, 2), r(null, 3), r("-6", 3), r([7], 4)];`,
			`[1,1,0,0,3]`},
		{"strings", `const a = "kit"; return a + "work" + 1;`, `"kitwork1"`},
		{"template", "const n = 3; return `n=${n} next=${n + 1}`;", `"n=3 next=4"`},
		{"template of an object", "return `${[1, 2]}|${null}|${undefined}`;", `"1,2|null|undefined"`},
		{"comparison", `return [1 < 2, "b" < "a", 2 <= 2, "10" > 9, NaN < 1];`, `[true,false,true,true,false]`},
		{"strict equality", `return [1 === 1, "1" === 1, null === undefined, NaN === NaN];`, `[true,false,false,false]`},
		{"loose equality, null and undefined", `const f = (x) => [x == null, x != undefined]; return [f(null), f(undefined), f(0), f(""), f(false), f([]), f({})];`,
			`[[true,false],[true,false],[false,true],[false,true],[false,true],[false,true],[false,true]]`},
		{"loose equality, texts, numbers and booleans", `return [1 == "1", " 1 " == 1, "0x10" == 16, "" == 0, "01" == "1", "a" == "a", "b" != "a", true == 1, true == "1", true == "true", false == "", true == true, NaN == NaN, NaN != NaN, 0 == -0];`,
			`[true,true,true,true,false,true,true,true,true,false,true,true,false,true,true]`},
		{"loose equality of objects", `const a = [1]; const t = new Date(5); return [a == a, a == [1], a == 1, "1" == a, [1, 2] == "1,2", [] == "", [] == [], ({}) == "[object Object]", ({}) == [], [1] == ({ toString: () => "1" }), t == [], t == null, Math == Math, Math != JSON];`,
			`[true,false,true,true,true,true,false,true,false,false,false,false,true,true]`},
		{"loose equality calls valueOf, then toString", `const seen = []; const o = { valueOf: () => { seen.push("v"); return 7; }, toString: () => { seen.push("s"); return "8"; } }; return [o == 7, o == "7", 8 == o, ({ toString: () => "8" }) == 8, ({ valueOf: () => true }) == "1", ({ valueOf: () => null }) == 0, ({ valueOf: () => null }) == "null", o == null, seen];`,
			`[true,true,false,true,true,false,false,false,["v","v","v"]]`},
		{"loose equality beside other operators", `return [1 < 2 == true, 1 == 1 == 1, 1 + 1 == "2" && 3 != 4, null == undefined ? "y" : "n"];`, `[true,true,true,"y"]`},
		{"what has no text, where JavaScript reads no text of it", `const f = () => 1; const t = new Date(5); return [f - 1, -f, f * "2", f < 1, 1 >= f, f < null, Math > undefined, t - 1, t < 6, "4" < t, t >= t, t < "x"];`,
			`[null,null,null,false,false,false,false,4,true,true,true,false]`},
		{"+ and < of an object are of its valueOf", `const o = { valueOf: () => 4 }; const w = { toString: () => "9" }; return [o + 1, o + o, w + 1, o + null, undefined + 1, true + true, o < 5, w > "10", w > 10, [1, 2] < "1,3", ({}) < "a"];`,
			`[5,8,"91",4,null,2,true,true,false,true,true]`},
		{"logical keeps the value", `return [0 || "x", 1 && "y", null ?? "z", 0 ?? "w", "" && 1];`, `["x","y","z",0,""]`},
		{"conditional", `const a = 5; return a > 3 ? "big" : "small";`, `"big"`},
		{"unary", `return [!0, -"3", +"4", typeof 1, typeof "a", typeof null, typeof undefined];`, `[true,-3,4,"number","string","object","undefined"]`},
		{"object and member", `const o = { a: 1, "b c": 2, 3: "x" }; return [o.a, o["b c"], o[3], o.missing];`, `[1,2,"x",null]`},
		{"shorthand", `const web = 1; const db = 2; return { web, db };`, `{"web":1,"db":2}`},
		{"assignment", `let a = 1; a = a + 1; a += 3; const o = { n: 1 }; o.n += 5; o.m = 2; const l = [1, 2]; l[0] = 9; l[2] = 3; return [a, o, l];`, `[5,{"n":6,"m":2},[9,2,3]]`},
		{"string index and length", `const s = "héllo"; return [s.length, s[1], s.toUpperCase(), [1, 2, 3].length];`, `[5,"é","HÉLLO",3]`},
		{"closure keeps its variable", `let count = 0; const next = () => { count = count + 1; return count; }; next(); next(); return [next(), count];`, `[3,3]`},
		{"a function calls one declared after it", `const f = () => g() + 1; const g = () => 41; return f();`, `42`},
		{"recursion", `const fib = (n) => n < 2 ? n : fib(n - 1) + fib(n - 2); return fib(15);`, `610`},
		{"default parameters", `const f = (a, b = a * 2) => [a, b]; return [f(1), f(1, 5), f(1, undefined)];`, `[[1,2],[1,5],[1,2]]`},
		{"missing arguments are undefined", `const f = (a, b) => b; return f(1) === undefined;`, `true`},
		{"nested closures", `const make = (a) => (b) => (c) => a + b + c; return make(1)(2)(3);`, `6`},
		{"if and else", `const sign = (n) => { if (n < 0) { return "-"; } else if (n === 0) return "0"; return "+"; }; return [sign(-2), sign(0), sign(5)];`, `["-","0","+"]`},
		{"block scope", `let a = 1; { let a = 2; a = 3; } return a;`, `1`},
		{"methods of JavaScript", `return [Math.max(1, 5, 3), [3, 1, 2].map((x) => x * 2), "a-b".split("-"), JSON.parse("[1]")];`, `[5,[6,2,4],["a","b"],[1]]`},
		{"Math calls valueOf through the run", `return [Math.abs({ valueOf: () => -7 }), Math.max({ valueOf: () => 2 }, 1), [-1, 2].map(Math.abs), Math.PI > 3];`, `[7,2,[1,2],true]`},
		{"a library word takes what it declares", `return [Math.pow(2), Math.pow(2, 3, 4), Math.abs(-1, "x"), JSON.stringify([1], null, 1)];`, `[null,8,1,"[\n 1\n]"]`},
		{"Math.max read twice is one function", `const f = Math.max; return [f === Math.max, f(1, 4), typeof Math, typeof Math.max];`, `[true,4,"object","function"]`},
		{"a method read twice is one function", `const { map } = [1]; return [[1].map === [2].map, map == [].map, "a".at === "b".at, [map].includes([].map), Object.is((5).toFixed, (6).toFixed), typeof map];`, `[true,true,true,true,true,"function"]`},
		{"a method of another kind is another function", `const o = {}; return ["a".at === [].at, [].map === [].filter, true.toString === o.toString, [].hasOwnProperty === "a".hasOwnProperty, [].valueOf === o.valueOf, "a".valueOf === o.valueOf];`, `[false,false,false,true,true,false]`},
		{"call and apply give a method its value", `return [[].slice.call([1, 2, 3], 1), [].concat.apply([1], [[2], [3]]), "".trim.call(" x "), [].map.call([1, 2], (x) => x * 2), [].slice.call.call([].at, [7, 8], 1)];`, `[[2,3],[1,2,3],"x",[2,4],8]`},
		{"hasOwnProperty of an object that has a key of that name", `const { hasOwnProperty } = {}; const o = { hasOwnProperty: 1, a: 2 }; return [hasOwnProperty.call(o, "a"), hasOwnProperty.call(o, "b"), hasOwnProperty.call([1], "0"), hasOwnProperty.apply("ab", ["length"])];`, `[true,false,true,true]`},
		{"a method by a computed key works on its value", `const a = [3, 1, 2]; const k = "slice"; const o = { list: a }; return [a[k](1), "abc"[k](1), a[k](...[0, 2]), o["list"][k](2), a?.[k](1), a[k]?.(1), a["nope"]?.(1), o.none?.[k](1), a[k](1)[k](1), a.slice(2)];`, `[[1,2],"bc",[3,1],[2],[1,2],[1,2],null,null,[2],[2]]`},
		{"a function by a computed key", `const fs = [(x) => x + 1, (...r) => r.length]; const o = { add: (a, b) => a + b, at: (i) => "own" + i }; const k = "add"; let n = 0; for (let i = 0; i < 3; i++) { n = o[k](n, i); } return [fs[0](1), fs[1](...[1, 2, 3]), o[k](1, 2), o["at"](0), Math["max"](1, 4), n];`, `[2,3,3,"own0",4,3]`},
		{"a computed call reads its key before its arguments, its object once", `const log = []; const t = (x) => { log.push(x); return x; }; [t([5])][t(0)][t("at")](t(0)); return log;`, `[[5],0,"at",0]`},
		{"the name a function is given", `const a = () => 1; let b = null; b = () => 1; const o = { c: () => 1, "d e": () => 1 }; const { f = () => 1 } = {}; const [g = () => 1] = []; const h = (i = () => 1) => i.name; function j() {} const k = a; return [a.name, b.name, o.c.name, o["d e"].name, f.name, g.name, h(), j.name, k.name];`, `["a","b","c","d e","f","g","i","j","a"]`},
		{"a function written with its name keeps it", `const f = function g() {}; const o = { m: function () {} }; return [f.name, o.m.name];`, `["g","m"]`},
		{"a function without a name", `const o = {}; o.f = () => 1; return [(() => 1).name, o.f.name, [() => 1][0].name];`, `["","",""]`},
		{"the length of a function", `return [() => 1, (a, b) => 1, (a, b = 1, c) => 1, (a, ...rest) => 1, (...rest) => 1, ({ a }, [b]) => 1, ({ a } = {}) => 1, function (a, b, c) {}].map((f) => f.length);`, `[0,2,1,1,0,2,0,3]`},
		{"name and length of what the engine has", `const f = (a) => 1; return [Math.max.name, Math.max.length, Date.name, Date.length, parseInt.length, [].map.name, [].map.length, "".trim.length, "".slice.length, (5).toString.length, [].toString.length, f.call.length, f.apply.length];`, `["max",2,"Date",7,2,"map",1,0,2,1,0,1,2]`},
		{"name and length are a function's own keys", `const f = (a) => 1; const { name, length } = f; const k = "length"; return [name, length, f[k], f?.name, Object.hasOwn(f, "name"), f.hasOwnProperty("length"), Object.hasOwn(f, "nope"), Object.keys(f), f.nope];`, `["f",1,1,"f",true,true,false,[],null]`},
		{"??= ||= &&= write only what is not decided", `let a = null; let b = 0; let c = 1; let d; let e = 0; return [a ??= 5, b ||= 6, c &&= 7, d ??= 8, e ??= 9, a, b, c, d, e];`, `[5,6,7,8,0,5,6,7,8,0]`},
		{"??= ||= &&= on a key", `const o = { a: 1, b: 0, c: 0 }; const k = "d"; return [o.a ??= 2, o.b ||= 3, o.c &&= 4, o[k] ??= 5, o[k] ??= 6, o];`, `[1,3,0,5,5,{"a":1,"b":3,"c":0,"d":5}]`},
		{"??= computes its right only when it writes", `let n = 0; const f = () => { n++; return 1; }; let a = 0; const o = Object.freeze({ a: 0 }); a ??= f(); o.a ??= f(); o["a"] &&= f(); return [n, a, o];`, `[0,0,{"a":0}]`},
		{"??= reads its left once", `let n = 0; const o = { a: null }; const f = () => { n++; return o; }; const k = () => { n += 10; return "a"; }; f()[k()] ??= 3; f()[k()] ??= 4; f().a ||= 5; return [n, o.a];`, `[23,3]`},
		{"??= inside another, and of a name a function holds", `let a = null; let b; const f = () => (a ??= b ??= 4); const o = {}; const r = [f(), o.x ??= o.y ??= f() + 1, 9]; return [r, a, b, o];`, `[[4,5,9],4,4,{"y":5,"x":5}]`},
		{"??= names a function", `let f; f ??= () => 1; const o = {}; o.g ??= () => 1; return [f.name, o.g.name];`, `["f",""]`},
		{"return without value", `return;`, `undefined`},
		{"asi", "const a = 1\nconst b = 2\nreturn a + b", `3`},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, err := run(t, c.source, 0)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if v.IsInvalid() {
				t.Fatalf("%v", v.Error())
			}
			if got := text(t, v); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		// lỗi biên dịch: chỗ của chúng
		{"not defined", "const a = 1;\nreturn b;", "test.work:2:8: b is not defined: declare it with const or let, or import it"},
		{"assign to const", "const a = 1;\na = 2;", "test.work:2:1: cannot assign to a: it is a const"},
		{"used before its declaration", "const a = b;\nconst b = 1;", "test.work:1:11: b is used before its declaration at 2:7"},
		{"declared twice", "let a = 1;\nlet a = 2;", "test.work:2:5: a is declared twice: first at 1:5"},
		{"trailing comma in an array", "return [1, 2,];", "test.work:1:14: an array takes no comma after its last item"},
		{"while", "while (true) {}", "test.work:1:1: Kitwork has no while: loops are for (let i = 0; i < n; i++) and for (const x of list)"},
		{"var", "var a = 1;", "test.work:1:1: Kitwork has no var: write const, or let when the name changes"},
		{"an unknown module", `import { x } from "kitwork/nope";`, `test.work:1:1: there is no module "kitwork/nope": `},
		{"a string never closed", `return "abc;`, "test.work:1:8: a string is never closed: end it with \""},
		// lỗi lúc chạy: mã và chỗ của lệnh
		{"a method called away from its value", `const up = "abc".toUpperCase; return up();`, `TYPE test.work:1:38: toUpperCase was read out of its value and has none to work on: call it there, x.toUpperCase(…), or write (x) => x.toUpperCase(…)`},
		{"a method passed as a callback", `return ["a"].map("b".concat);`, `TYPE test.work:1:14: concat was read out of its value and has none to work on`},
		{"a method called on another kind", `return [].slice.call("abc", 1);`, `TYPE test.work:1:17: this slice is a method of an array, and it was called on a string`},
		{"a method called on nothing", `return [].slice.call();`, `TYPE test.work:1:17: this slice is a method of an array, and it was called on undefined`},
		{"valueOf called on null", `return ({}).valueOf.call(null);`, `TYPE test.work:1:21: this valueOf is a method of an object, and it was called on null`},
		{"toString of an object on an array", `return ({}).toString.call([1]);`, `TYPE test.work:1:22: this toString is a method of an object, and it was called on an array`},
		{"a computed key without a function", `const a = [1]; return a["nope"](1);`, `TYPE test.work:1:24: undefined is not a function`},
		{"reading undefined", "const o = {};\nreturn o.a.b;", "TYPE test.work:2:12: cannot read properties of undefined (reading \"b\")"},
		// null và mảng có tên riêng trong lời báo (value.Describe), không phải "object" của typeof
		{"writing the name of a function", `const f = () => 1; f.name = "g";`, `TYPE test.work:1:22: cannot create property "name" on function`},
		{"deleting the length of a function", `const f = () => 1; delete f.length;`, `TYPE test.work:1:29: cannot delete property "length" of function`},
		{"??= on null", `const o = null; o.a ??= 1;`, `TYPE test.work:1:19: cannot read properties of null (reading "a")`},
		{"&&= on a frozen object", `const o = Object.freeze({ a: 1 }); o.a &&= 2;`, `TYPE test.work:1:38: cannot assign to read only property "a" of a frozen object`},
		{"reading null", "const o = null;\nreturn o.b;", "TYPE test.work:2:10: cannot read properties of null (reading \"b\")"},
		{"a method of null", "const o = null;\nreturn o.b();", "TYPE test.work:2:10: cannot read properties of null (reading \"b\")"},
		{"setting on null", "const o = null;\no.b = 1;", "TYPE test.work:2:3: cannot set properties of null (setting \"b\")"},
		{"a method an array lacks", "const a = [1];\nreturn a.nope();", "TYPE test.work:2:10: array has no method \"nope\""},
		{"calling what is not a function", "const a = 1;\nreturn a();", "TYPE test.work:2:8: number is not a function"},
		{"a time has no text to compare", `return new Date(5) == 0;`, `TYPE test.work:1:20: a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()`},
		{"a function has no text to compare", `return "x" != (() => 1);`, `TYPE test.work:1:12: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"a function plus a number", `const price = () => 100; return price + 1;`, `TYPE test.work:1:39: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"a number plus a function", `return 1 + (() => 100);`, `TYPE test.work:1:10: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"a function plus undefined", `return parseInt + undefined;`, `TYPE test.work:1:17: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"+= of a function", `let sum = 0; const f = () => 1; sum += f; return sum;`, `TYPE test.work:1:37: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"a time plus a number", `return new Date(5) + 1;`, `TYPE test.work:1:20: a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()`},
		{"null plus a time", `return null + new Date(5);`, `TYPE test.work:1:13: a time has no text of its own: JavaScript writes it in the zone of the machine; write t.toISOString()`},
		{"a library plus a number", `return Math + 1;`, `TYPE test.work:1:13: Math is a library, not data: it has no text`},
		{"a function before a text", `return (() => 1) < "x";`, `TYPE test.work:1:18: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"a text at or after a function", `return "x" >= parseInt;`, `TYPE test.work:1:12: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"two functions in order", `const f = () => 1; return f <= f;`, `TYPE test.work:1:29: a function has no text: JavaScript writes its source, which Kitwork does not keep`},
		{"a list after a library", `return [1] > Math;`, `TYPE test.work:1:12: Math is a library, not data: it has no text`},
		{"an object without a value to compare", `return ({ valueOf: () => ({}), toString: () => ({}) }) == 1;`, `TYPE test.work:1:56: cannot convert object to primitive value`},
		{"a valueOf that fails, compared", `const o = { valueOf: () => null.x }; return o == 1;`, `TYPE test.work:1:33: cannot read properties of null (reading "x")`},
		{"a range error", `return "x".repeat(-1);`, `RANGE test.work:1:12: invalid count value: -1`},
		// một hàm con chạy trước khai báo của tên nó đọc hay ghi: ReferenceError của JavaScript, cùng lời báo với lỗi biên dịch
		{"called before the declaration", "const f = () => b;\nconst a = f();\nconst b = 1;", "NOT_INITIALIZED test.work:1:17: b is used before its declaration at 3:7"},
		{"called in its own declaration", "const x = (() => x)();", "NOT_INITIALIZED test.work:1:18: x is used before its declaration at 1:7"},
		{"written before the declaration", "const f = () => { b = 5; };\nf();\nlet b = 1;", "NOT_INITIALIZED test.work:1:21: b is used before its declaration at 3:5"},
		{"in the second turn of a loop", "for (const i of [0, 1]) {\n  const f = () => k;\n  if (i === 1) f();\n  const k = i;\n}", "NOT_INITIALIZED test.work:2:19: k is used before its declaration at 4:9"},
		{"a default calls for a parameter after it", "const f = (a = (() => b)(), b) => a;\nreturn f(undefined, 5);", "NOT_INITIALIZED test.work:1:23: b is used before its declaration at 1:29"},
		{"a pattern's default calls for a name after it", "const { a = (() => b)(), b } = { b: 4 };", "NOT_INITIALIZED test.work:1:20: b is used before its declaration at 1:26"},
		{"a counter called for in its first value", "for (let i = (() => i)(); i < 1; i++) {}", "NOT_INITIALIZED test.work:1:21: i is used before its declaration at 1:10"},
		{"too deep", "const f = (n) => f(n + 1);\nreturn f(0);", "RANGE test.work:1:18: maximum call stack size exceeded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, err := run(t, c.source, 0)
			got := ""
			switch {
			case err != nil:
				got = err.Error()
			case v.IsInvalid():
				got = v.Code() + " " + v.Error().Error()
			default:
				got = "no error: " + text(t, v)
			}
			if !strings.HasPrefix(got, c.want) {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestEnergy(t *testing.T) {
	source := `const fib = (n) => n < 2 ? n : fib(n - 1) + fib(n - 2); return fib(20);`
	v, err := run(t, source, 1000)
	if err != nil || !v.IsInvalid() || v.Code() != value.EnergyCode || !strings.Contains(v.Error().Error(), "the run used all its energy") {
		t.Fatalf("a small energy stops the run: %v %v", err, v)
	}
	if v, _ := run(t, source, 0); v.IsInvalid() || v.Number() != 6765 {
		t.Errorf("the default energy runs it: %v", v)
	}
}
