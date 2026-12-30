package runtime_test

import (
	"strings"
	"testing"
)

// Lát hai của runtime (23/11/2026): vòng lặp, ++ và --, giải cấu trúc, spread, đủ cho application.work mẫu của
// docs/host/blueprint. Mỗi ca chạy từ đầu tới return, so bằng chữ JSON.

func TestLanguage(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		// --- vòng lặp ---
		{"counting for", `let sum = 0; for (let i = 0; i < 5; i++) { sum += i; } return sum;`, `10`},
		{"counting down", `const seen = []; for (let i = 3; i > 0; i -= 1) seen.push(i); return seen;`, `[3,2,1]`},
		{"for of", `let text = ""; for (const word of ["a", "b", "c"]) { text = text + word; } return text;`, `"abc"`},
		{"for of a string, by character", "const seen = []; for (const c of \"a😀b\") seen.push(c); return seen.length;", `3`},
		{"for of with a pattern", `let total = 0; for (const { price, count = 1 } of [{ price: 2, count: 3 }, { price: 5 }]) total += price * count; return total;`, `11`},
		{"break and continue", `const seen = []; for (let i = 0; i < 10; i++) { if (i === 2) continue; if (i === 5) break; seen.push(i); } return seen;`, `[0,1,3,4]`},
		{"break in for of", `let last = null; for (const x of [1, 2, 3, 4]) { last = x; if (x === 2) break; } return last;`, `2`},
		{"nested loops", `let n = 0; for (let i = 0; i < 3; i++) { for (const x of [1, 2]) { if (x === 2) continue; n++; } } return n;`, `3`},
		{"switch, compared with ===", `const f = (x) => { switch (x) { case 1: return "a"; case "1": return "b"; case NaN: return "c"; default: return "d"; } }; return [f(1), f("1"), f(NaN), f(2)];`, `["a","b","d","d"]`},
		{"switch falls through without break", `const f = (x) => { const o = []; switch (x) { case 1: o.push(1); case 2: case 3: o.push(3); break; case 4: o.push(4); } return o; }; return [f(1), f(2), f(4), f(5)];`, `[[1,3],[3],[4],[]]`},
		{"default anywhere", `const f = (x) => { const o = []; switch (x) { case 1: o.push(1); default: o.push("d"); case 2: o.push(2); } return o; }; return [f(0), f(1), f(2)];`, `[["d",2],[1,"d",2],[2]]`},
		{"switch computes its value once, each case until one matches", `const seen = []; const t = (x) => { seen.push(x); return x; }; switch (t(2)) { case t(1): case t(2): case t(3): } return seen;`, `[2,1,2]`},
		{"break and continue of a switch in a loop", `const seen = []; for (let i = 0; i < 5; i++) { switch (i) { case 1: continue; case 3: break; default: switch (i) { case 4: continue; } seen.push(i); } seen.push("a" + i); } return seen;`, `[0,"a0",2,"a2","a3"]`},
		{"break of a loop in a switch", `const seen = []; for (const x of [1, 2]) { switch (x) { case 1: for (const y of [1, 2]) { if (y === 2) break; seen.push(y); } seen.push("e"); } } return seen;`, `[1,"e"]`},
		{"a switch with nothing", `let n = 0; switch (n++) { } switch (n) { default: } return n;`, `1`},
		{"the cases of a switch share one block", `const x = 5; switch (x) { case 5: const x = 1; const f = () => g() + x; const g = () => 2; return f(); }`, `3`},
		{"a case that makes a function of a later case", `let g; switch (1) { case 1: g = () => y; case 2: const y = 7; } return g();`, `7`},
		{"a closure per turn of a switch in a loop", `const fs = []; for (let i = 0; i < 3; i++) { switch (i) { case 0: case 1: case 2: const k = i * 2; fs.push(() => k); } } return fs.map((f) => f());`, `[0,2,4]`},
		{"case and default as keys", `const o = { case: 1, default: 2 }; return [o.case, o.default];`, `[1,2]`},
		{"a closure per turn of for of", `const fs = []; for (const x of [1, 2, 3]) fs.push(() => x); return fs.map((f) => f());`, `[1,2,3]`},
		{"a closure per turn of a counting for", `const fs = []; for (let i = 0; i < 3; i++) fs.push(() => i); return fs.map((f) => f());`, `[0,1,2]`},
		{"a closure per turn of a block", `const fs = []; for (let i = 0; i < 2; i++) { const k = i * 10; fs.push(() => k); } return fs.map((f) => f());`, `[0,10]`},
		{"the list grows while it is read", `const l = [1]; for (const x of l) { if (x < 3) l.push(x + 1); } return l;`, `[1,2,3]`},
		// --- ++ và -- ---
		{"postfix and prefix", `let a = 1; const b = a++; const c = ++a; const d = a--; return [a, b, c, d];`, `[2,1,3,3]`},
		{"++ makes a number", `let s = "5"; s++; let n = null; n--; return [s, n];`, `[6,-1]`},
		{"++ on a member and an index", `const o = { n: 1 }; const l = [5]; const old = o.n++; ++l[0]; l[0]--; return [o.n, old, l[0], ++o.n];`, `[2,1,5,3]`},
		// --- giải cấu trúc ---
		{"pattern", `const { a, b: c, d = 4, e = 5 } = { a: 1, b: 2, e: null }; return [a, c, d, e];`, `[1,2,4,null]`},
		{"nested pattern", `const { request: { hostname, path = "/" } } = { request: { hostname: "shop.vn" } }; return [hostname, path];`, `["shop.vn","/"]`},
		{"a default reads the names before it", `const { a, b = a + 1 } = { a: 1 }; return b;`, `2`},
		{"let pattern", `let { x } = { x: 1 }; x = x + 1; return x;`, `2`},
		{"a key written as text", `const { "content-type": type } = { "content-type": "text/html" }; return type;`, `"text/html"`},
		// --- spread ---
		{"array spread", `const a = [2, 3]; return [1, ...a, 4, ..."ab"];`, `[1,2,3,4,"a","b"]`},
		{"object spread, the later key wins", `const o = { a: 1, b: 2 }; return { ...o, b: 3, ...null, c: 4 };`, `{"a":1,"b":3,"c":4}`},
		{"a copy of a frozen object is free", `const o = Object.freeze({ a: 1 }); const copy = { ...o }; copy.a = 2; return [o.a, copy.a];`, `[1,2]`},
		{"spread of a map", `const tenants = [{ id: "a" }, { id: "b" }]; return [".schedules", ...tenants.map((t) => "apps/" + t.id)];`, `[".schedules","apps/a","apps/b"]`},
		// --- object literal mượn khoá của một Shape (23/11/2026): kết quả như node ---
		{"a literal's objects are each their own", `const make = (i) => ({ id: i, name: "n" + i });
const a = make(1), b = make(2); a.extra = true; b.name = "changed";
return [JSON.stringify([a, b, make(3)]), Object.keys(a).join(), Object.keys(b).join()];`,
			`["[{\"id\":1,\"name\":\"n1\",\"extra\":true},{\"id\":2,\"name\":\"changed\"},{\"id\":3,\"name\":\"n3\"}]","id,name,extra","id,name"]`},
		{"a key written twice", `return JSON.stringify({ x: 1, y: 2, x: 3 });`, `"{\"x\":3,\"y\":2}"`},
		{"index keys come first", `const q = { 2: "two", b: "bee", 0: "zero" }; return [JSON.stringify(q), Object.keys(q).join()];`,
			`["{\"0\":\"zero\",\"2\":\"two\",\"b\":\"bee\"}","0,2,b"]`},
		{"a literal of ten keys", `const r = (i) => ({ k1: i, k2: i, k3: i, k4: i, k5: i, k6: i, k7: i, k8: i, k9: i, k10: i });
const s = r(1), t = r(2); s.k11 = 11; t.k5 = 50;
return [JSON.stringify(s), JSON.stringify(t), s.k9, s.k11, t.k3, t.k11];`,
			`["{\"k1\":1,\"k2\":1,\"k3\":1,\"k4\":1,\"k5\":1,\"k6\":1,\"k7\":1,\"k8\":1,\"k9\":1,\"k10\":1,\"k11\":11}","{\"k1\":2,\"k2\":2,\"k3\":2,\"k4\":2,\"k5\":50,\"k6\":2,\"k7\":2,\"k8\":2,\"k9\":2,\"k10\":2}",1,11,2,null]`},
		{"toJSON changes the object being written", `const o = { a: 1, b: { toJSON: () => { o.d = 4; o.c = 30; return "B"; } }, c: 3 };
return JSON.stringify(o);`, `"{\"a\":1,\"b\":\"B\",\"c\":30}"`},
		// --- { ...o } mượn khoá của o, dựng theo thứ tự viết (24/11/2026): kết quả như node ---
		{"a spread is copied where it is written", `const o = { x: 1 }; const set = () => { o.x = 5; return 2; };
const c = { ...o, a: set(), y: o.x }; return [c, o.x];`, `[{"x":1,"a":2,"y":5},5]`},
		{"keys written before a spread", `const o = { a: 9, b: 2 }; return { a: 1, ...o, c: 3 };`, `{"a":9,"b":2,"c":3}`},
		{"two spreads", `const o = { a: 1, b: 2 }; const p = { b: 3, c: 4 }; return { ...o, ...p, d: 5 };`, `{"a":1,"b":3,"c":4,"d":5}`},
		{"a key written twice after a spread", `const o = { a: 1 }; return { ...o, b: 1, b: 2, a: 3 };`, `{"a":3,"b":2}`},
		{"index keys of a spread come first", `const o = { b: 1, 2: "x" }; return [{ ...o, 1: "y" }, Object.keys({ ...o })];`,
			`[{"1":"y","2":"x","b":1},["2","b"]]`},
		{"spread of arrays, strings and the rest", `return { ...[7, 8, 9], ..."hi", ...null, ...undefined, ...5, ...true };`,
			`{"0":"h","1":"i","2":9}`},
		{"a copy and its source are each their own", `const o = { a: 1 }; const c = { ...o }; c.b = 2; o.c = 3; c.a = 10; return [o, c];`,
			`[{"a":1,"c":3},{"a":10,"b":2}]`},
		{"a copy of an object built key by key", `const o = {}; o.a = 1; o.b = 2; const c = { ...o }; o.d = 4; c.e = 5;
const d = { ...o }; return [o, c, d, Object.keys(c).join()];`,
			`[{"a":1,"b":2,"d":4},{"a":1,"b":2,"e":5},{"a":1,"b":2,"d":4},"a,b,e"]`},
		{"a copy of a wide object", `const o = {}; for (let i = 0; i < 12; i++) { o["k" + i] = i; }
const c = { ...o, k3: 30, extra: 1 }; const d = Object.assign({}, o); d.k0 = -1;
return [c.k11, c.k3, o.k3, o.extra, Object.keys(c).length, Object.keys(o).length, d.k0, o.k0, JSON.stringify(c)];`,
			`[11,30,3,null,13,12,-1,0,"{\"k0\":0,\"k1\":1,\"k2\":2,\"k3\":30,\"k4\":4,\"k5\":5,\"k6\":6,\"k7\":7,\"k8\":8,\"k9\":9,\"k10\":10,\"k11\":11,\"extra\":1}"]`},
		{"a spread in a function its calls share", `const tag = (row) => ({ ...row, seen: true });
const a = tag({ id: 1 }), b = tag({ id: 2, x: 0 }); a.more = 1; return [a, b, tag({})];`,
			`[{"id":1,"seen":true,"more":1},{"id":2,"x":0,"seen":true},{"seen":true}]`},
		// --- [a, b] = [b, a] (25/12/2026): kết quả như node ---
		{"[a, b] = [b, a]", `let a = 1; let b = 2; let c = 3; [a, b] = [b, a]; const swapped = [a, b]; [a, b, c] = [c, a, b]; return [swapped, a, b, c];`, `[[2,1],3,2,1]`},
		{"({ a } = o)", `const o = { a: 1, b: { c: 2 }, d: 3, e: 4 }; let a; let c; let x; let left; ({ a, b: { c }, x = a, ...left } = o); return [a, c, x, left];`, `[1,2,1,{"d":3,"e":4}]`},
		{"a pattern gives its value", `let a; let b; const l = [1, 2]; const o = { a: 3 }; const r = [a, b] = l; const kept = [a, b]; const s = [a] = "xy"; return [r === l, kept, s, a, ({ a } = o) === o, a, [b] = [a] = [7, 8], a, b];`, `[true,[1,2],"xy","x",true,3,[7,8],7,7]`},
		{"a pattern writes to the names of a function around", `let a = 1; let b = 2; const read = () => [a, b]; const swap = () => { [a, b] = [b, a]; }; swap(); const once = read(); [a, b] = [a + 5, 9]; return [once, read()];`, `[[2,1],[7,9]]`},
		{"a pattern with every form writes to the names a function reads", `let a; let b; let c; let d; const read = () => [a, b, c, d]; [[a], ...b] = [[1], 2, 3]; ({ x: { c }, ...d } = { x: { c: 4 }, y: 5 }); return read();`, `[1,[2,3],4,{"y":5}]`},
		{"a pattern in a loop, each turn its own name", `const out = []; for (let i = 0; i < 2; i++) { let x = i; out.push(() => { [x] = [x + 10]; return x; }); } let m = 0; let n = 1; for (const k of [1, 2, 3, 4, 5]) { [m, n] = [n, m + n]; } return [out.map((f) => f() + f()), m];`, `[[30,32],5]`},
		{"the defaults of a pattern see the names before them", `let a = 1; let b = 2; let c; [a = 5, b = a, , ...c] = [undefined, undefined, 0, 3, 4]; return [a, b, c];`, `[5,5,[3,4]]`},
		{"[l[0], l[1]] = [l[1], l[0]]", `const l = [3, 1, 2]; [l[0], l[1]] = [l[1], l[0]]; for (let i = 0; i < 2; i++) { if (l[i] > l[i + 1]) { [l[i], l[i + 1]] = [l[i + 1], l[i]]; } } return l;`, `[1,2,3]`},
		{"a pattern gives to o.x, o[k] and names", `const o = { p: {} }; const k = "k k"; let a; let b; ({ x: o.x, y: [o[k], a = 5, o.p.q = a], ...b } = { x: 1, y: [2], z: 3 }); return [o, a, b, ([o.x] = [9]).length, o.x];`,
			`[{"p":{"q":5},"x":9,"k k":2},5,{"z":3},1,9]`},
		{"a place of a pattern is made before its value is read", `const log = []; const t = (v) => { log.push(v); return v; }; const o = {}; const l = [0, 0]; let i = 0; [o[t("a")] = t(1), l[t(1)] = t(2), i, l[i]] = [undefined, t(3), 1, 7]; return [log, o, l];`,
			`[[3,"a",1,1],{"a":1},[0,7]]`},
		{"a pattern writes in the array it reads", `const l = [1, 2, 3]; [l[1], l[2], l[0]] = l; const f = () => { [l[0], l[1]] = [l[1], l[0]]; }; f(); return l;`, `[1,1,1]`},
		// --- new (25/12/2026): kết quả như node ---
		{"new Date", `const d = new Date(1700000000123); return [d.toISOString(), d.getTime(), new Date(d) - new Date(...[0]), new Date("2024-01-31T10:20:30Z").getTime(), new Date < new Date(5), typeof new Date(), { d }];`,
			`["2023-11-14T22:13:20.123Z",1700000000123,1700000000123,1706696430000,false,"object",{"d":"2023-11-14T22:13:20.123Z"}]`},
		{"new Date in expressions", `const o = { new: 1 }; return [o.new, -new Date(5), new Date(0)?.getTime(), [3, 1].map((n) => new Date(n)).sort((a, b) => a - b).map((d) => d.getTime())];`, `[1,-5,0,[1,3]]`},
		{"new Array", `return [new Array(3).length, new Array(1, 2)[1], new Array("3"), new Array, new Array(2).fill(0)];`, `[3,2,["3"],[],[0,0]]`},
		{"a name of the program called Date", `const Date = (x) => x + 1; return Date(5);`, `6`},
		// --- ngoặc cạnh ?? (25/12/2026): kết quả như node ---
		{"?? beside parentheses", `const n = null; return [n ?? (n ?? 3), n ?? (0 || 4), n ?? (1 && 5), (0 || n) ?? 6, (1 && n) ?? 7, ((0 || n)) ?? 8, (n ?? 0) || 9];`, `[3,4,5,6,7,8,9]`},
		{"?? beside parentheses, more than one", `const n = null; return [n ?? (n || n) ?? (n ?? 1), (n && 1) ?? (0 || 2), n ?? ((n ?? 0) || (n ?? 3)), (0 || (n ?? n)) ?? 4];`, `[1,2,3,4]`},
		{"** beside parentheses", `const a = 2; return [(-a) ** 2, (-2) ** 3, (+a) ** 2 ** 1, -(a ** 2), 2 ** -1];`, `[4,-8,4,-4,0.5]`},
		// --- [a, b] (25/12/2026): kết quả như node ---
		{"a list pattern", `const [a, , b = 5, c = 6, d] = [1, 2, undefined, null]; return [a, b, c, typeof d];`, `[1,5,null,"undefined"]`},
		{"a list pattern with ...rest", `const l = [1, 2, 3]; const [head, ...tail] = l; tail[0] = 7; tail.push(4); const [x, y, ...none] = [1]; none.push(0); return [head, tail, l, typeof y, none];`,
			`[1,[7,3,4],[1,2,3],"undefined",[0]]`},
		{"a list pattern of a text goes by its characters", `const [a, b, ...left] = "é😀xy"; return [a, b, left];`, `["é","😀",["x","y"]]`},
		{"a list pattern leaves its array", `const l = [1, 2]; let [a, b] = l; a = 9; b = a; return [l, a, b];`, `[[1,2],9,9]`},
		{"list and key patterns in each other", `const [[a, { b }], { c: [d], ...left }, ...more] = [[1, { b: 2 }], { c: [3], e: 4 }, 5]; const { list: [f = 9, ...g] = [] } = {}; return [a, b, d, left, more, f, g];`,
			`[1,2,3,{"e":4},[5],9,[]]`},
		{"a list pattern as a parameter", `const f = ([a, b] = [1, 2], [c] = [a]) => () => [a, b, c]; return [f()(), f([3])(), f([4, 5], [6])(), Object.entries({ x: 1, y: 2 }).map(([k, v]) => k + v)];`,
			`[[1,2,1],[3,null,3],[4,5,6],["x1","y2"]]`},
		{"a list pattern in a loop", `const out = []; for (const [key, { n }] of Object.entries({ x: { n: 1 }, y: { n: 2 } })) { out.push(() => key + n); } return out.map((f) => f());`, `["x1","y2"]`},
		{"a list pattern of two in a comparison", `return [[3, "c"], [1, "a"]].sort(([a], [b]) => a - b).map(([, name]) => name);`, `["a","c"]`},
		{"the defaults of a list pattern run in order, when needed", `const log = []; const t = (x) => { log.push(x); return x; }; const [a = t(1), b = t(2), c = t(3)] = [undefined, 0]; return [a, b, c, log];`, `[1,0,3,[1,3]]`},
		{"an empty list pattern, one with only places", `const [] = [1]; const [,] = [1]; const [, , a,] = [1, 2, 3]; return a;`, `3`},
		// --- ... trong mẫu, tham số, lời gọi (25/12/2026): kết quả như node ---
		{"...rest of an object", `const row = { id: 1, password: "x", name: "n" }; const { password, ...user } = row; user.age = 3; return [password, user, row];`,
			`["x",{"id":1,"name":"n","age":3},{"id":1,"password":"x","name":"n"}]`},
		{"...rest in nested patterns", `const { b: { c, ...inner }, x = 5, ...outer } = { a: 1, b: { c: 2, d: 3 }, e: null }; return [c, inner, x, outer];`, `[2,{"d":3},5,{"a":1,"e":null}]`},
		{"...rest of nothing left, a frozen object, an array and a text", `const { a, a: b, ...none } = Object.freeze({ a: 1 }); none.z = 1;
const { "0": first, ...list } = [5, 6]; const { length, ...text } = "ab"; return [a, b, none, first, list, length, text];`,
			`[1,1,{"z":1},5,{"1":6},2,{"0":"a","1":"b"}]`},
		{"...rest in a loop and in a parameter", `const rows = [{ id: 1, a: 2 }, { id: 3 }]; const out = []; for (const { id, ...left } of rows) { out.push(left); }
return [out, rows.map(({ a, ...left }) => left)];`, `[[{"a":2},{}],[{"id":1},{"id":3}]]`},
		{"...rest parameter", `const f = (a, b, ...more) => [a, b, more]; return [f(), f(1), f(1, 2), f(1, 2, 3, 4)];`, `[[null,null,[]],[1,null,[]],[1,2,[]],[1,2,[3,4]]]`},
		{"...rest parameter an inner function reads", `const f = (get = () => more, ...more) => { more.push(9); const n = () => more.length; return [get(), n()]; };
return [f(undefined, 1), f(undefined)];`, `[[[1,9],2],[[9],1]]`},
		{"...rest parameter of a callback", `return [[7, 8].map((...all) => all.length), [7].map((x, ...left) => left)];`, `[[3,3],[[0,[7]]]]`},
		{"f(...list)", `const f = (...all) => all; const l = [1, 2]; const got = f(0, ...l, 3, ..."hé", ...[]); got.push(4); return [got, f(...l), f(...[]), l];`,
			`[[0,1,2,3,"h","é",4],[1,2],[],[1,2]]`},
		{"f(...list) to a function with fewer and more parameters", `const f = (a, b) => [a, b]; return [f(...[1]), f(...[1, 2, 3])];`, `[[1,null],[1,2]]`},
		{"a method with ...list", `const o = { f: (...all) => all }; const a = [1]; a.push(...[2, 3], 4);
return [Math.max(...a), a, o.f(...a), o.f?.(...[1]), o.nope?.(...a), o["f"](...[2]), "abc".slice(...[1, 2])];`, `[4,[1,2,3,4],[1,2,3,4],[1],null,[2],"b"]`},
		{"...list runs its arguments in order", `const log = []; const t = (x) => { log.push(x); return x; }; const f = (...all) => all.length; return [f(t(1), ...t([2, 3]), t(4)), log];`, `[4,[1,[2,3],4]]`},
		{"rest passed on", `const f = (n, ...all) => n === 0 ? all : f(n - 1, ...all, n); return f(4);`, `[4,3,2,1]`},
		// --- a?.b (25/12/2026): kết quả như node ---
		{"?. of null and undefined", `const user = { address: { city: "Huế" }, boss: null }; const none = undefined;
return [user?.address?.city, user.boss?.city, user.bank?.name ?? "none", typeof none?.a, null?.[0], none?.()];`, `["Huế",null,"none","undefined",null,null]`},
		{"a ?. stops the rest of its chain", `const log = []; const t = (x) => { log.push(x); return x; }; const z = null;
return [z?.a.b.c, z?.[t(1)], z?.a(t(2)).b[t(3)], z?.(t(4)), log];`, `[null,null,null,null,[]]`},
		{"a ?. stops at zero, text and false only for null", `const zero = 0; return [zero?.a, ""?.length, false?.a, [0]?.[0]];`, `[null,0,null,0]`},
		{"?.[k] and ?.(…)", `const o = { list: [{ id: 1 }], double: (x) => x * 2 }; const k = "list";
return [o?.[k]?.[0]?.id, o[k][1]?.id, o.double?.(4), o["double"]?.(5), o.nope?.(6), o.nope?.(6).a.b];`, `[1,null,8,10,null,null]`},
		{"a method that may be missing", `return [" x ".trim?.(), " x ".nope?.(), [1, 2].map?.((x) => x * 2), [3]?.at(0)];`, `["x",null,[2,4],3]`},
		{"a chain in a chain", `const a = { k: null, b: { c: 1 } }; const z = null; return [a?.[z?.key ?? "b"]?.c, a.b?.[a.k?.x], [z?.a, 1], z?.[a?.b.c] ?? a?.b.c];`, `[1,null,[null,1],1]`},
		{"?. in a pattern's default and in a function", `const f = ({ a } = {}) => () => a?.b?.(a?.c); return [f({ a: { b: (x) => [x], c: 3 } })(), f()()];`, `[[3],null]`},
		{"?. before a digit is a ? and a number", `const t = true; return [t?.5:1, t?[1]:2];`, `[0.5,[1]]`},
		{"a word of the language after ?.", `const o = { if: 1, delete: 2 }; return [o?.if, o?.delete];`, `[1,2]`},
		// --- tham số { … } (25/12/2026): kết quả như node ---
		{"a destructured parameter", "return [{ id: 1, name: \"a\" }, { id: 2, name: \"b\" }].map(({ id, name }) => `${id}: ${name}`);", `["1: a","2: b"]`},
		{"its defaults, renames and nested patterns", `const f = ({ a, b: c, d: { e = 3 } = {} } = {}, x = a, { y } = { y: x }) => [a, c, e, x, y];
return [f(), f({ a: 1, b: 2, d: { e: 9 } }), f({ a: 1 }, 5, { y: 6 }), f(undefined, 1)];`, `[[null,null,3,null,null],[1,2,9,1,1],[1,null,3,5,6],[null,null,3,1,1]]`},
		{"among other parameters", `const f = (x, { a }, y, { b }) => [x, a, y, b]; return f(1, { a: 2 }, 3, { b: 4 }, 5);`, `[1,2,3,4]`},
		{"two in a comparison", `return [3, 1, 2].map((n) => ({ n })).sort(({ n: a }, { n: b }) => a - b).map(({ n }) => n);`, `[1,2,3]`},
		{"a name an inner function reads and writes", `const f = ({ a, get = () => a }) => { a = a + 1; const add = () => { a = a + 10; }; add(); return [a, get()]; };
return [f({ a: 1 }), f({ a: 2 })];`, `[[12,12],[13,13]]`},
		{"an earlier default reads it later", `const f = (get = () => a, { a }) => get(); return f(undefined, { a: 4 });`, `4`},
		{"each call has its own names", `const f = ({ k }) => () => k; const x = f({ k: 1 }), y = f({ k: 2 }); return [x(), y(), x()];`, `[1,2,1]`},
		{"writing a name leaves the argument", `const o = { a: 1 }; const f = ({ a }) => { a = 9; return a; }; return [f(o), o];`, `[9,{"a":1}]`},
		{"of a text and an array", `const f = ({ length }) => length; return [f("abc"), f([1, 2]), f({})];`, `[3,2,null]`},
		{"a parameter hides a name around it", `const id = 1; const f = ({ id }) => id; return [f({ id: 2 }), id];`, `[2,1]`},
		// --- delete (25/12/2026): kết quả như node ---
		{"delete a key", `const o = { a: 1, b: 2, c: 3 }; const k = "c"; return [delete o.a, delete o[k], o, Object.keys(o)];`, `[true,true,{"b":2},["b"]]`},
		{"delete a key it has not", `const o = Object.freeze({ a: 1 }); return [delete o.b, delete o["c"], o];`, `[true,true,{"a":1}]`},
		{"delete a key deep in a value", `const o = { a: { b: { c: 1, d: 2 } } }; delete o.a.b.c; const get = () => o.a; delete get().b.d; return o;`, `{"a":{"b":{}}}`},
		{"delete from a copy leaves its source", `const user = { id: 1, password: "x", name: "n" }; const sent = { ...user }; delete sent.password;
return [sent, user, { ...user }];`, `[{"id":1,"name":"n"},{"id":1,"password":"x","name":"n"},{"id":1,"password":"x","name":"n"}]`},
		{"delete leaves the literal's next object whole", `const make = () => ({ a: 1, b: 2 }); const x = make(); delete x.a; return [x, make()];`, `[{"b":2},{"a":1,"b":2}]`},
		{"a key written again goes last", `const o = { a: 1, b: 2 }; delete o.a; o.a = 3; return Object.keys(o).join();`, `"b,a"`},
		{"delete while its keys are read", `const o = {}; for (let i = 0; i < 12; i++) { o["k" + i] = i; }
for (const k of Object.keys(o)) { if (o[k] % 3 > 0) { delete o[k]; } } return [o, o.k9, o.k10];`, `[{"k0":0,"k3":3,"k6":6,"k9":9},9,null]`},
		{"delete of a value without the key", `return [delete (5).x, delete "ab".y, delete [1][3], delete (() => 1).z];`, `[true,true,true,true]`},
		{"delete binds as typeof does", `const o = { a: 1 }; return [typeof delete o.a, !delete o.a];`, `["boolean",false]`},
		{"delete is a name after a dot", `const o = { delete: 1, b: 2 }; delete o.delete; return o;`, `{"b":2}`},
		// --- [k]: v, khoá tính lúc chạy (25/12/2026): kết quả như node ---
		{"a computed key", `const k = "a"; return { [k]: 1, ["b" + 2]: 2, [` + "`c${3}`" + `]: 3 };`, `{"a":1,"b2":2,"c3":3}`},
		{"computed keys among written ones", `const k = "x"; return { a: 1, [k]: 2, b: 3, [k + 1]: 4, };`, `{"a":1,"x":2,"b":3,"x1":4}`},
		{"a computed key becomes text", `return { [null]: 1, [undefined]: 2, [true]: 3, [1.5]: 4, [[1, 2]]: 5, [-0]: 6 };`,
			`{"0":6,"null":1,"undefined":2,"true":3,"1.5":4,"1,2":5}`},
		{"a computed key written before keeps its place", `const k = "a"; return { a: 1, b: 2, [k]: 3 };`, `{"a":3,"b":2}`},
		{"a written key after the same computed one wins", `const k = "a"; return { [k]: 1, b: 2, a: 3 };`, `{"a":3,"b":2}`},
		{"computed keys and spreads", `const o = { a: 1, b: 2 }; const k = "b";
return [{ ...o, [k]: 3, c: 4 }, { [k]: 5, ...o }, { ...o, [k]: 6, ...{ b: 7 } }, o];`,
			`[{"a":1,"b":3,"c":4},{"b":2,"a":1},{"a":1,"b":7},{"a":1,"b":2}]`},
		{"key, its toString, then value, in the order written", `const log = []; const say = (x) => { log.push(x); return x; };
const key = (x) => { log.push("key " + x); return { toString: () => { log.push("text " + x); return x; } }; };
const o = { [key("a")]: say(1), b: say(2), [key("c")]: say(3) }; return [o, log];`,
			`[{"a":1,"b":2,"c":3},["key a","text a",1,2,"key c","text c",3]]`},
		{"each object with a computed key is its own", `const make = (k) => ({ id: 1, [k]: k }); const a = make("x"), b = make("y"); a.z = 0;
return [a, b, make("id")];`, `[{"id":1,"x":"x","z":0},{"id":1,"y":"y"},{"id":"id"}]`},
		{"rows grouped by a computed key", `return [{ id: 1, tag: "x" }, { id: 2, tag: "y" }, { id: 3, tag: "x" }]
  .reduce((groups, row) => ({ ...groups, [row.tag]: [...(groups[row.tag] ?? []), row.id] }), {});`, `{"x":[1,3],"y":[2]}`},
		{"a closure made with a computed key", `const makers = []; for (const k of ["a", "b"]) makers.push(() => ({ [k]: () => k }));
return makers.map((make) => { const o = make(); const name = Object.keys(o)[0]; return [name, o[name]()]; });`, `[["a","a"],["b","b"]]`},
		{"a state updated copy by copy", `let s = { n: 0, last: null }; const first = s;
for (let i = 0; i < 3; i++) { s = { ...s, n: s.n + 1, last: i }; } return [first, s];`, `[{"n":0,"last":null},{"n":3,"last":2}]`},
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

// Một biến một hàm con bắt sống trong một ô; ô ấy có trước mọi đoạn code nhìn thấy nó (23/12/2026). Trước đó giá trị mặc
// định của tham số đọc một ô chưa có và làm máy panic, còn mặc định trong pattern của for…of bắt ô của vòng trước. Kết
// quả như node.
func TestDefaultsSeeCapturedVariables(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"a default reads a parameter the body captures", `const f = (list, size = list.length) => list.map((x) => x + size + list.length); return f([1, 2]);`, `[5,6]`},
		{"a default captures a parameter before it", `const f = (a, b = () => a) => b(); return [f(3), f(3, () => 4)];`, `[3,4]`},
		{"a default captures a parameter after it", `const f = (a = () => b, b = 2) => a(); return [f(), f(undefined, 7)];`, `[2,7]`},
		{"a captured parameter takes its default", `const f = (a = 1, b = a + 1) => () => a + b; return [f()(), f(5)(), f(5, 6)()];`, `[3,11,11]`},
		{"null is not a missing argument", `const f = (a = 1, b = () => a) => b(); return [f(null), f(undefined)];`, `[null,1]`},
		{"a default writes the parameter the body reads", `const f = (a, b = () => { a = a + 1; return a; }) => { b(); return a; }; return f(3);`, `4`},
		{"the body writes the parameter a default captured", `const f = (a, b = () => a) => { a = 9; return b(); }; return f(3);`, `9`},
		{"each call has its own", `const f = (a, b = () => a) => b; const x = f(1), y = f(2); return [x(), y(), x()];`, `[1,2,1]`},
		{"for of: a default captures a name after it", `const fs = []; for (const { a = () => b, b } of [{ b: 1 }, { b: 2 }]) fs.push(a); return fs.map((f) => f());`, `[1,2]`},
		{"for of: a default called in its own turn", `const seen = []; for (const { a = () => b, b = 5 } of [{ b: 1 }, {}]) seen.push(a()); return seen;`, `[1,5]`},
		{"for of: a default captures its turn, not the one before", `const seen = []; for (const { a = () => b, b } of [{ a: () => 0, b: 1 }, { b: 2 }]) { const read = () => b; seen.push(a(), read()); } return seen;`, `[0,1,2,2]`},
		// một tên khai sau, đọc khi khai báo của nó đã chạy
		{"a function calls one declared after it", `const a = () => b(); const b = () => 7; return a();`, `7`},
		{"a let without a value is undefined, not unset", `const g = () => y; let y; return g() === undefined;`, `true`},
		{"each turn of a block has its own", `const fs = []; for (let i = 0; i < 2; i++) { const g = () => k; const k = i; fs.push(g); } return fs.map((f) => f());`, `[0,1]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, err := run(t, c.source, 0)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if got := text(t, v); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestLanguageErrors(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"an endless for", "for (;;) {}", "test.work:1:6: loops are for (let i = 0; i < n; i++) and for (const x of list)"},
		{"a for without a condition", "for (let i = 0; ; i++) {}", "test.work:1:17: a for takes a condition, i < n: Kitwork has no endless loop"},
		{"an update of another name", "let j = 0; for (let i = 0; i < 3; j++) {}", "test.work:1:36: the update of a counting for changes its counter: i++, i--, i += n, -=, *=, /= or i = …"},
		{"a const counter", "for (const i = 0; i < 3; i++) {}", "test.work:1:6: a counting for changes its counter: for (let i = 0; i < n; i++)"},
		{"let in for of", "for (let x of [1]) {}", "test.work:1:6: write for (const x of …): the name is new at each turn"},
		{"break outside a loop", "break;", "test.work:1:1: break is written inside a loop"},
		{"continue in a switch outside a loop", "switch (1) { case 1: continue; }", "test.work:1:22: continue is written inside a loop"},
		{"break in a function inside a switch", "switch (1) { case 1: const f = () => { break; }; }", "test.work:1:40: break is written inside a loop or a switch"},
		{"break after a switch", "switch (1) { case 1: break; }\nbreak;", "test.work:2:1: break is written inside a loop or a switch"},
		{"two defaults", "switch (1) { default: case 1: default: }", "test.work:1:31: a switch has one default: first at 1:14"},
		{"case outside a switch", "case 1: return 1;", "test.work:1:1: case is written inside a switch"},
		{"a switch that starts with no case", "switch (1) { f(); }", "test.work:1:14: expected case or default, found"},
		{"a switch never closed", "switch (1) { case 1:", "test.work:1:1: a switch { is never closed"},
		{"a name twice in a switch", "switch (1) { case 1: const a = 1; case 2: const a = 2; }", "test.work:1:49: a is declared twice: first at 1:28"},
		{"a const of an earlier case", "switch (2) { case 1: const a = 1; break; case 2: return a; }", "test.work:1:57: a is declared in another case, at 1:28, which may not have run: declare it before the switch"},
		{"a const of an earlier case, in a function", "switch (2) { case 1: const a = 1; break; case 2: return (() => a)(); }", "test.work:1:64: a is declared in another case, at 1:28"},
		{"a const of a case that did not run", "let g; switch (1) { case 1: g = () => y; break; case 2: const y = 7; }\nreturn g();", "NOT_INITIALIZED test.work:1:39: y is used before its declaration at 1:63"},
		{"a case that reads a const of the switch", "switch (1) { case a: const a = 1; }", "test.work:1:19: a is used before its declaration at 1:28"},
		{"break in a function inside a loop", "for (const x of [1]) { const f = () => { break; }; }", "test.work:1:42: break is written inside a loop"},
		{"??= on a const", "const a = 1;\na ??= 2;", "test.work:2:1: cannot assign to a: it is a const"},
		{"??= on o?.a", "const o = {};\no?.a ??= 1;", "test.work:2:6: ?. only reads: ??= takes a name, a.b or a[b] on its left"},
		{"||= on a value", "1 ||= 2;", "test.work:1:3: the left of ||= must be a name, a.b or a[b]"},
		{"++ on a const", "const a = 1;\na++;", "test.work:2:1: cannot assign to a: it is a const"},
		{"++ on a call", "const f = () => 1;\nf()++;", "test.work:2:4: ++ takes a name, a.b or a[b]"},
		{"a pattern without a value", "const { a };", "test.work:1:7: a pattern takes a value: const { … } = …"},
		{"a name twice in a pattern", "const { a, b: a } = {};", "test.work:1:15: a is declared twice: first at 1:9"},
		{"for of something not iterable", "for (const x of 5) {}", "TYPE test.work:1:1: number is not iterable: for…of takes an array or a string"},
		{"spread of a number", "return [...5];", "TYPE test.work:1:8: number is not iterable: ... spreads an array or a string"},
		{"spread of a library", "return { ...Math };", "TYPE test.work:1:10: Math is a library, not data"},
		{"spread of a library after a key", "return { a: 1, ...Math };", "TYPE test.work:1:16: Math is a library, not data"},
		{"a . after a ?. that found nothing", "const o = {};\nreturn o?.a.b;", "TYPE test.work:2:13: cannot read properties of undefined (reading \"b\")"},
		{"parentheses end a chain", "const z = null;\nreturn (z?.a).b;", "TYPE test.work:2:15: cannot read properties of undefined (reading \"b\")"},
		{"?.() of a value that is no function", "const o = { f: 1 };\nreturn o.f?.();", "TYPE test.work:2:10: "},
		{"?. written to", "const o = {};\no?.a = 1;", "test.work:2:6: ?. only reads: = takes a name, a.b or a[b] on its left"},
		{"?. counted up", "const o = {};\no?.a++;", "test.work:2:5: "},
		{"?. deleted", "const o = {};\ndelete o?.a;", "test.work:2:1: delete takes a key: delete a.b or delete a[b]"},
		{"?. before nothing", "const o = {};\nreturn o?.;", "test.work:2:11: expected a name, [ or ( after ?., found"},
		{"a destructured parameter without its argument", "const f = ({ a, b }) => a;\nf();", "TYPE test.work:1:14: cannot read properties of undefined (reading \"a\")"},
		{"a parameter twice, once in a pattern", "const f = ({ a }, a) => a;", "test.work:1:14: a is declared twice: first at 1:19"},
		{"a name twice in a parameter", "const f = ({ a, b: a }) => a;", "test.work:1:20: a is declared twice: first at 1:14"},
		{"let of a name a pattern took", "const f = ({ a }) => { let a = 1; return a; };", "test.work:1:28: a is declared twice: first as a parameter at 1:14"},
		{"a default that calls for a name after it", "const f = ({ a = (() => b)(), b }) => a;\nreturn f({ b: 1 });", "NOT_INITIALIZED test.work:1:25: b is used before its declaration at 1:31"},
		{"?? after || without parentheses", "const a = 1 || 2 ?? 3;", "test.work:1:18: ?? and || need parentheses to be written together: (a || b) ?? c"},
		{"?? before && without parentheses", "const a = 1 ?? 2 && 3;", "test.work:1:13: ?? and && need parentheses to be written together: a ?? (b && c)"},
		{"parentheses around a part only", "const a = (1) || (2) ?? (3);", "test.work:1:22: ?? and || need parentheses to be written together: (a || b) ?? c"},
		{"parentheses around the last part only", "const a = 1 ?? 2 || (3);", "test.work:1:13: ?? and || need parentheses to be written together: a ?? (b || c)"},
		{"parentheses before, not here", "const a = (1 || 2) + (0 || 1) || 2 ?? 3;", "test.work:1:36: ?? and || need parentheses to be written together: (a || b) ?? c"},
		{"** after a sign without parentheses", "const a = -2 ** 2;", "test.work:1:14: write (-a) ** b or -(a ** b): JavaScript does not read -a ** b"},
		{"a pattern gives to a const", "const a = 1; let b = 2;\n[b, a] = [1, 2];", "test.work:2:5: cannot assign to a: it is a const"},
		{"a pattern gives to a name nobody declared", "[a] = [1];", "test.work:1:2: a is not defined: declare it with const or let, or import it"},
		{"a pattern before the declaration", "[a] = [1];\nlet a = 2;", "test.work:1:2: a is used before its declaration at 2:5"},
		{"a pattern after a line without ;", "let a = 1\nlet b = 2\n[a, b] = [b, a]", "test.work:3:1: this [ goes on with the line above, as in JavaScript: end that line with ;"},
		{"a pattern that starts a line with {", "let a = 1; let b = 2;\n{ a, b } = { a: 3 };", "test.work:2:1: a line that starts with { is a block: write ({ a, b } = …) to give to names"},
		{"a declaration that gives to o.x", "const o = {};\nconst [o.x] = [1];", "test.work:2:9: this pattern declares names: an assignment, without const or let, gives to o.…"},
		{"a pattern that gives to a call", "const f = () => 1;\n[f()] = [1];", "test.work:2:2: a pattern gives to a name, a.b or a[b]"},
		{"a pattern that gives to o?.x", "const o = {};\n[o?.x] = [1];", "test.work:2:2: ?. only reads: a pattern gives to a name, a.b or a[b]"},
		{"a pattern that gives what is left to o.x", "const o = {};\n[...o.x] = [1];", "test.work:2:5: ... gives what is left to a name: take it in one, then write o.… = name"},
		{"a pattern that gives to a key of null", "const z = null;\n[z.a] = [1];", "TYPE test.work:2:4: cannot set properties of null (setting \"a\")"},
		{"a pattern that gives to a name nobody declared, o.x", "[o.x] = [1];", "test.work:1:2: o is not defined: declare it with const or let, or import it"},
		{"a pattern with +=", "let a = 1;\n[a] += [1];", "test.work:2:5: the left of += must be a name, a.b or a[b]"},
		{"a pattern of a number", "let a = 1;\n[a] = 5;", "TYPE test.work:2:1: number is not iterable: a pattern [a, b] takes an array or a string"},
		{"Date without new", "const a = Date(5);", "test.work:1:11: write new Date(…): Date(…) without new is a text of the present time in JavaScript"},
		{"new of a function of the program", "const f = () => 1;\nnew f();", "test.work:2:1: new makes a Date or an Array: new Date(…), new Array(n); an object is written { … }"},
		{"new Object", "const a = new Object();", "test.work:1:11: new makes a Date or an Array"},
		{"new Date.now()", "const a = new Date.now();", "test.work:1:11: new makes a Date or an Array"},
		{"new Date[0]", "const a = new Date[0];", "test.work:1:11: new makes a Date or an Array"},
		{"new Date?.()", "const a = new Date?.();", "test.work:1:11: new makes a Date or an Array"},
		{"new and nothing", "const a = new;", "test.work:1:11: new makes a Date or an Array"},
		{"new of a name of the program", "const Date = (x) => x;\nconst a = new Date(5);", "test.work:2:11: new Date makes a value of the language, and Date is a name of this program here"},
		{"new Date of a text that is no date", "const a = new Date(\"hello\");", "RANGE test.work:1:15: invalid date: \"hello\""},
		{"a list pattern of an object", "const o = { a: 1 };\nconst [a] = o;", "TYPE test.work:2:7: object is not iterable: a pattern [a, b] takes an array or a string"},
		{"a list pattern of undefined", "const f = ([a]) => a;\nf();", "TYPE test.work:1:12: undefined is not iterable: a pattern [a, b] takes an array or a string"},
		{"an empty list pattern of a number", "const [] = 5;", "TYPE test.work:1:7: number is not iterable: a pattern [a, b] takes an array or a string"},
		{"...rest not last in a list pattern", "const [...a, b] = [];", "test.work:1:12: ...a takes what is left: nothing comes after it, found"},
		{"a name twice in a list pattern", "const [a, a] = [];", "test.work:1:11: a is declared twice: first at 1:8"},
		{"a const of a list pattern written", "const [a] = [1];\na = 2;", "test.work:2:1: cannot assign to a: it is a const"},
		{"a list pattern without a value", "let [a];", "test.work:1:5: a pattern takes a value: let { … } = … or let [ … ] = …"},
		{"a list pattern never closed", "const [a = 1", "test.work:1:13: "},
		{"delete a name", "let a = 1;\ndelete a;", "test.work:2:1: delete takes a key: delete a.b or delete a[b]"},
		{"delete a call", "const f = () => 1; delete f();", "test.work:1:20: delete takes a key: delete a.b or delete a[b]"},
		{"delete on undefined", "const o = {};\ndelete o.a.b;", "TYPE test.work:2:12: cannot delete properties of undefined (deleting \"b\")"},
		{"delete a key of a frozen object", "const o = Object.freeze({ a: 1 });\ndelete o.a;", "TYPE test.work:2:10: cannot delete property \"a\" of a frozen object"},
		{"delete an item of an array", "const a = [1, 2];\ndelete a[1];", "TYPE test.work:2:9: cannot delete item 1 of an array, it would leave a hole: write a.splice(1, 1) to take it out"},
		{"delete the length of an array", "delete [1].length;", "TYPE test.work:1:12: cannot delete property \"length\" of"},
		{"delete a unit of a text", "delete \"ab\"[0];", "TYPE test.work:1:12: cannot delete property \"0\" of"},
		{"delete a key of a library", "delete Math.PI;", "TYPE test.work:1:13: cannot delete property \"PI\" of"},
		{"a computed key without a value", "const k = 1; return { [k] };", "test.work:1:27: expected :, found \"}\""},
		{"a method of a computed key", "const k = 1; return { [k]() { } };", "test.work:1:26: Kitwork has no method in an object: write [key]: (…) => …"},
		{"a computed key that has no text", "const k = { toString: () => ({}) };\nreturn { a: 1, [k]: 2 };", "TYPE test.work:2:16: cannot convert object to primitive value"},
		{"a computed key read before its declaration", "return { [k]: 1 };\nconst k = 1;", "test.work:1:11: k is used before its declaration at 2:7"},
		{"export in the program", "export const a = 1;", "test.work:1:14: this file exports nothing: it is the program, it returns its blueprint"},
		{"... of what is no list", "const f = () => 1;\nf(1, ...5);", "TYPE test.work:2:6: number is not iterable: ... spreads an array or a string"},
		{"...list to what is no function", "const x = 5;\nx(...[1]);", "TYPE test.work:2:1: "},
		{"...list to a method that is not there", "const o = {};\no.nope(...[1]);", "TYPE test.work:2:3: "},
		{"too many arguments", "const f = () => 1; const l = Array.from({ length: 100001 });\nf(...l);", "RANGE test.work:2:1: a call takes at most 100000 arguments, ... gives it 100001"},
		{"...rest of undefined", "const { ...left } = undefined;", "TYPE test.work:1:12: cannot destructure undefined"},
		{"...rest not last in a pattern", "const { ...left, a } = {};", "test.work:1:16: ...left takes what is left: nothing comes after it, found"},
		{"...rest not last in the parameters", "const f = (...left, a) => 1;", "test.work:1:19: ...left takes what is left: nothing comes after it, found"},
		{"...rest with a default", "const f = (...left = []) => 1;", "test.work:1:20: ...left takes what is left: nothing comes after it, found"},
		{"...rest of a name taken", "const f = (a, ...a) => 1;", "test.work:1:18: the parameter a is written twice"},
		{"... alone", "return (...[1]);", "test.work:1:9: "},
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
