# Ngôn ngữ `.work`

Tài liệu này tả ngôn ngữ của engine ở gốc repo này, đúng như code hôm nay (30/12/2026). Các app đang chạy vẫn dùng engine
trước, có tài liệu riêng: [archive/v0.2/docs/language.md](../archive/v0.2/docs/language.md).

**`.work` là JavaScript.** Biết JavaScript là viết được. Kitwork lấy phần người ta dùng hằng ngày, bỏ phần còn lại, và giữ
một luật duy nhất:

> Mỗi cách viết hoặc có đúng nghĩa của JavaScript, hoặc là lỗi. Không bao giờ lặng lẽ ra một giá trị khác.

Phần lớn câu báo lỗi nói luôn cách viết thay.

Vài chỗ câu trả lời có khác, và có lý do, được kể hết ở [mục 12](#12-chỗ-khác-javascript).

**Đọc ví dụ.** Sau `// →` là giá trị của dòng ấy. Sau `// lỗi biên dịch:` là lỗi báo khi file được đọc, trước khi chạy.
Sau `// lỗi TYPE:` là lỗi lúc chạy, kèm mã của nó. Các dòng của một ví dụ chạy nối
tiếp từ trên xuống, bỏ qua dòng báo lỗi. `test/vm/document_test.go` chạy mọi ví dụ và so các bảng tên với engine: đổi ngôn
ngữ mà không đổi tài liệu thì bài thử đỏ.

1. [Một file chạy thế nào](#1-một-file-chạy-thế-nào)
2. [Giá trị](#2-giá-trị)
3. [Khai báo](#3-khai-báo)
4. [Phép tính](#4-phép-tính)
5. [Object và mảng](#5-object-và-mảng)
6. [Câu lệnh](#6-câu-lệnh)
7. [Hàm](#7-hàm)
8. [Tách giá trị](#8-tách-giá-trị)
9. [Lỗi: `error` và `safe`](#9-lỗi-error-và-safe)
10. [Tên có sẵn](#10-tên-có-sẵn)
11. [Thời gian](#11-thời-gian)
12. [Chỗ khác JavaScript](#12-chỗ-khác-javascript)
13. [Không có, và cách viết thay](#13-không-có-và-cách-viết-thay)
14. [Giới hạn của một lượt chạy](#14-giới-hạn-của-một-lượt-chạy)

## 1. Một file chạy thế nào

Một file `.work` chạy **một lần**, từ trên xuống, rồi `return` thứ nó dựng được. Engine giữ thứ ấy lại và gọi các hàm
trong đó mỗi khi có việc: một request, một giờ hẹn, một lệnh.

```js
const greeting = "Xin chào";
return (name) => `${greeting}, ${name}`;
```

**Ngoài hàm là dựng, trong hàm là làm.** Mọi thứ dựng ngoài hàm được mọi lượt chạy sau dùng chung, nên sau khi file chạy
xong chúng chỉ đọc. Một hàm ghi vào chúng là lỗi:

```js
const seen = [];
return () => seen.push(1);
// gọi ở lượt sau → lỗi TYPE: cannot change the array: it is shared by every run
```

Cần đổi thì đổi một bản chép: `[...list]`, `{ ...o }`. Biến khai bằng `let` ngoài hàm cũng vậy: hàm đọc được, không ghi
được.

**Import** đứng ở đầu file, lấy một thư viện của engine theo tên. Ba cách viết:

```js
import { website } from "website";
import * as web from "website";
return [typeof website, typeof web.website];
```

File nào dùng được thư viện nào là do loại file ấy; tên sai thì lỗi kể đủ các tên dùng được. Tên thư viện không có
`kitwork/` ở đầu.

**Import một file `.work` khác** thì viết đường tới nó, tính từ thư mục của file đang viết: `./` là cùng thư mục, `../` là
thư mục trên. Viết đủ cả đuôi `.work`.

```js
// price.work
const rate = 1.1;
export const vat = (n) => Math.round(n * rate);
export const currency = "đ";

// main.work
import { vat, currency } from "./price.work";
return vat(200) + currency;
// → "220đ"
```

- File được import chỉ `export const` (hay `export function`), không `return`. Tên không `export` là của riêng nó.
- Lấy theo tên `{ vat }`, đổi tên `{ vat as tax }`, hay cả file `import * as price from "./price.work"`. Không có
  `export default`.
- Nó chạy một lần, trước thân của file import nó, dù nhiều file cùng import. Thứ nó đưa ra chỉ đọc ngay từ đó.
- Hai file import lẫn nhau là lỗi. Import ra ngoài thư mục của tenant, `apps/<tenant>/`, cũng vậy: các site của một tenant
  dùng chung file được, hai tenant thì không.
- File được import dùng được đúng những thư viện mà file import nó dùng được.

## 2. Giá trị

| Loại | `typeof` | Viết |
|---|---|---|
| undefined | `"undefined"` | `undefined` |
| null | `"object"` | `null` |
| boolean | `"boolean"` | `true`, `false` |
| số | `"number"` | `42`, `1.5`, `1_000`, `0xff`, `0o17`, `0b101`, `NaN`, `Infinity` |
| chuỗi | `"string"` | `"a"`, `'a'`, `` `a ${x}` `` |
| object | `"object"` | `{ a: 1 }` |
| mảng | `"object"` | `[1, 2]` |
| hàm | `"function"` | `(x) => x + 1` |
| thời gian | `"object"` | `new Date(…)`, [mục 11](#11-thời-gian) |
| bytes | `"object"` | do thư viện của engine trả về; đọc `length`, `[i]` |

- **Số** là số thực 64 bit như JavaScript. Không có BigInt.
- **Chuỗi** đếm theo đơn vị UTF-16, `for…of` và `...` đi theo từng ký tự.
- **Thật giả:** `false`, `0`, `NaN`, `""`, `null`, `undefined` là giả, mọi thứ khác là thật, kể cả `[]` và `{}`.

```js
0.1 + 0.2;                 // → 0.30000000000000004
"😀".length;               // → 2
[..."a😀"];                // → ["a","😀"]
"abc"[5];                  // → undefined
[] ? "thật" : "giả";       // → "thật"
```

**Đổi kiểu** như JavaScript:

```js
"5" * "2";                 // → 10
"a" + 1;                   // → "a1"
1 + 2 + "a";               // → "3a"
Number("");                // → 0
Number("12px");            // → NaN
String([1, null, [2]]);    // → "1,,2"
String({});                // → "[object Object]"
```

Hai loại không đổi thành chữ được. Một hàm: JavaScript viết mã nguồn của nó, Kitwork không giữ mã nguồn. Một thời gian:
JavaScript viết theo múi giờ của máy, nên cùng một đoạn mã ra chữ khác nhau ở mỗi máy.

```js
String((x) => x);          // lỗi TYPE: a function has no text
`${new Date(0)}`;          // lỗi TYPE: a time has no text of its own
```

## 3. Khai báo

`const` cho thứ không gán lại, `let` cho thứ gán lại. Cả hai sống trong khối `{ }` khai chúng. Không có `var`.

```js
const price = 100;
let total;
total;                     // → undefined
price = 200;               // lỗi biên dịch: cannot assign to price: it is a const
const price = 1;           // lỗi biên dịch: price is declared twice
const rate;                // lỗi biên dịch: const rate needs a value
var old = 1;               // lỗi biên dịch: Kitwork has no var
```

Một `const` giữ tên, không khoá giá trị: `const list = []` rồi `list.push(1)` trong cùng lượt chạy thì được.

**Tên phải được khai.** Viết sai tên là lỗi biên dịch, không phải `undefined`. Riêng `typeof` hỏi được một tên chưa khai.

```js
toatl + 1;                 // lỗi biên dịch: toatl is not defined
typeof toatl;              // → "undefined"
```

**Dùng trước dòng khai** trong cùng một hàm là lỗi biên dịch. Khi một hàm khác dùng nó, và hàm ấy chạy quá sớm, thì là lỗi
lúc chạy mã `NOT_INITIALIZED`:

```js
const read = () => limit;
read();                    // lỗi NOT_INITIALIZED: limit is used before its declaration
const limit = 10;
read();                    // → 10
```

Che một tên có sẵn được (`const Math = 5`), trừ `undefined`, `NaN`, `Infinity`. Tên có dấu dùng được (`const giá = 5`).

## 4. Phép tính

| Nhóm | Có |
|---|---|
| Số học | `+` `-` `*` `/` `%` `**` |
| So sánh | `===` `!==` `==` `!=` `<` `<=` `>` `>=` |
| Lôgic | `&&` `\|\|` `??` `!` |
| Gán | `=` `+=` `-=` `*=` `/=` `%=` `**=` `&&=` `\|\|=` `??=` `++` `--` |
| Khác | `a ? b : c`, `typeof`, `void`, `delete`, `?.`, `...` |

Thứ tự ưu tiên là của JavaScript.

```js
2 ** 10;                   // → 1024
-7 % 3;                    // → -1
0 || 1;                    // → 1
0 ?? 1;                    // → 0
1 == "1";                  // → true
null == undefined;         // → true
null == 0;                 // → false
[] === [];                 // → false
"10" < "9";                // → true
"10" < 9;                  // → false
void 0;                    // → undefined
```

Hai cách viết JavaScript cũng từ chối, vì dễ đọc nhầm:

```js
1 ?? 2 || 3;               // lỗi biên dịch: need parentheses
-2 ** 2;                   // lỗi biên dịch: write (-a) ** b or -(a ** b)
```

**`?.`** dừng cả chuỗi ở `undefined` khi bên trái là `null` hay `undefined`:

```js
const user = null;
user?.address.city;        // → undefined
user?.[0];                 // → undefined
user.name;                 // lỗi TYPE: cannot read properties of null (reading "name")
```

**`...`** trải một mảng hay chuỗi vào mảng, vào lời gọi; trải một object vào object:

```js
[...[1, 2], ..."ab"];      // → [1,2,"a","b"]
({ ...{ a: 1 }, b: 2 });   // → {"a":1,"b":2}
Math.max(...[1, 5, 2]);    // → 5
[...{ a: 1 }];             // lỗi TYPE: object is not iterable
```

**Xuống dòng** thay cho `;` như JavaScript, kể cả chỗ hay vấp: một dòng mở đầu bằng `(` hay `[` nối vào dòng trên. Viết
`;` ở cuối câu thì không gặp.

## 5. Object và mảng

```js
const key = "b";
const o = { a: 1, [key]: 2, "c-d": 3 };
o.a + o["b"] + o["c-d"];   // → 6
o.zzz;                     // → undefined
Object.keys(o);            // → ["a","b","c-d"]
const bad = { a: 1 b: 2 };   // lỗi biên dịch: a comma is missing before "b"
const wrong = { a: 1; b: 2 }; // lỗi biên dịch: a comma goes here, not ;
```

Khoá viết tắt `{ a, b }` có. Hàm trong object viết `name: (x) => …`; không có cách viết `name(x) { … }`, `get`, `set`.
Object không có prototype.

```js
const o = { a: 1 };
const copy = { ...o, b: 2 };
delete copy.a;             // → true
Object.keys(copy);         // → ["b"]
o.run();                   // lỗi TYPE: object has no method "run"
```

**Mảng** không có chỗ trống. Thêm vào cuối bằng `push`, hay ghi đúng vị trí ngay sau phần tử cuối; ghi xa hơn là lỗi:

```js
const list = [1, 2];
list.push(3);              // → 3
list.at(-1);               // → 3
list[5] = 9;               // lỗi RANGE: index 5 is outside an array of length 3
delete list[0];            // lỗi TYPE: write a.splice(0, 1) to take it out
list.length = 0;           // lỗi TYPE: write a.splice(n) to shorten it
list.name = "x";           // lỗi TYPE: an array holds items by index
```

`Array(n)` tạo `n` chỗ chờ lấp: lấp ngay bằng `fill`, hay viết `Array.from`.

```js
Array(3).fill(0);                          // → [0,0,0]
Array.from({ length: 3 }, (_, i) => i);    // → [0,1,2]
Array(3).map((x) => 1);                    // lỗi TYPE: still has holes
```

**`Object.freeze(o)`** khoá một object: ghi vào nó là lỗi, không phải im lặng.

```js
const fixed = Object.freeze({ a: 1 });
fixed.a = 2;               // lỗi TYPE: cannot assign to read only property "a" of a frozen object
```

## 6. Câu lệnh

`if`, `else`, `for`, `switch`, `break`, `continue`, `return`, khối `{ }`.

**Vòng lặp có hai dạng**, và cả hai đều có điểm dừng nhìn thấy được:

```js
const list = ["a", "b", "c"];
let text = "";
for (let i = 0; i < list.length; i++) {
  text += i + list[i];
}
for (const item of list) {
  if (item === "b") { continue; }
  text += item;
}
text;                      // → "0a1b2cac"
```

- Vòng đếm: khai một biến đếm bằng `let`; điều kiện so biến đếm ấy (`<` `<=` `>` `>=` `!==` `!=`); bước nhảy đổi biến đếm
  ấy (`i++`, `i--`, `i += 2`, `i *= 2`…).
- `for (const x of …)`, luôn là `const`, đi qua một mảng, một chuỗi hay bytes. Đi qua một object thì lặp khoá của nó.
- Muốn dừng sớm vì lý do khác thì viết `break` trong thân.

```js
const o = { a: 1, b: 2 };
let sum = 0;
for (const [key, n] of Object.entries(o)) { sum += n; }
sum;                                            // → 3
for (const x of o) { }                          // lỗi TYPE: object is not iterable
for (let i = 0, n = 9; i < n; i++) { }          // lỗi biên dịch: declare the others before the loop
for (const k in o) { }                          // lỗi biên dịch: write for (const key of Object.keys(o))
for (let i = 0; i < 9 && sum > 0; i++) { }      // lỗi biên dịch: to stop early, write if (…) { break; } inside
while (sum > 0) { sum--; }                      // lỗi biên dịch: Kitwork has no while
```

**`switch`** so bằng `===`, chạy tiếp sang `case` sau khi không có `break`:

```js
const label = (status) => {
  switch (status) {
    case 200: return "tốt";
    case 404:
    case 410: return "không thấy";
    default: return "khác";
  }
};
[label(200), label(410), label("200")];         // → ["tốt","không thấy","khác"]
```

Mọi `case` chung một khối. Dùng ở `case` này một biến khai ở `case` kia là lỗi biên dịch: khai nó trước `switch`, hay bọc
mỗi `case` trong `{ }`.

## 7. Hàm

```js
const add = (a, b = 1) => a + b;
const count = (...items) => items.length;
const pair = (id) => ({ id, done: false });
function twice(n) { return n * 2; }
add(5);                    // → 6
add(5, null);              // → 5
count(1, 2, 3);            // → 3
pair(7);                   // → {"id":7,"done":false}
twice(add(1, 2));          // → 6
add.name;                  // → "add"
const bad = (id) => { id: id };                 // lỗi biên dịch: write (x) => ({ id: x }), with ( ) around the object
```

- Mũi tên trả về một object phải có ngoặc: `(id) => ({ id })`. Không có ngoặc thì `{` mở một khối; JavaScript lặng lẽ trả
  `undefined`, ở đây là lỗi.
- `function` có tên gọi được từ trước dòng khai nó, trong cùng khối.
- Giá trị mặc định dùng khi đối số thiếu hay là `undefined`, không dùng cho `null`.
- Hàm nhớ các biến quanh nó; mỗi lượt của vòng lặp có biến riêng.
- Không có `this`, `arguments`, `class`, `new` cho hàm của mình, `async`, `await`. Một lời gọi của engine (database, mạng)
  tự chờ, nên viết thẳng như code thường.

```js
const list = [];
for (let i = 0; i < 3; i++) { list.push(() => i); }
list.map((f) => f());      // → [0,1,2]
```

## 8. Tách giá trị

Dùng được ở khai báo, ở phép gán, ở tham số và ở đầu `for…of`:

```js
const order = { id: 7, customer: { name: "An" }, items: ["bút", "vở", "thước"] };
const { id, customer: { name }, note = "không", ...rest } = order;
const [first, , third = "?", ...others] = order.items;
[id, name, note];          // → [7,"An","không"]
Object.keys(rest);         // → ["items"]
[first, third, others];    // → ["bút","thước",[]]
```

```js
let a = 1;
let b = 2;
[a, b] = [b, a];
[a, b];                                             // → [2,1]
const greet = ({ name, title = "bạn" }) => `Chào ${title} ${name}`;
greet({ name: "An" });                              // → "Chào bạn An"
const { x } = null;                                 // lỗi TYPE: cannot read properties of null
const [y] = {};                                     // lỗi TYPE: a pattern [a, b] takes an array or a string
```

Phép gán bằng mẫu ghi được vào một chỗ: `[list[0], list[1]] = [list[1], list[0]]`. Phép gán mở đầu bằng `{` cần ngoặc:
`({ a, b } = o);`.

## 9. Lỗi: `error` và `safe`

Lỗi dừng việc đang làm và đi lên, qua mọi hàm đang gọi, cho tới khi có `safe` giữ lại. Không ai giữ thì cả lượt chạy dừng ở
đó và engine nhận lỗi ấy.

**Báo lỗi** bằng `return error("…")`:

```js
const checkout = (items) => {
  if (items.length === 0) { return error("Giỏ hàng trống"); }
  return items.length;
};
checkout(["bút"]);         // → 1
checkout([]);              // lỗi FAIL: Giỏ hàng trống
```

`error("…");` viết một mình trong hàm, không có `return`, là lỗi biên dịch: người đọc phải thấy hàm dừng ở đó.

**Giữ lỗi** bằng `safe(() => …)`. Nó luôn trả `{ value, error }`: chạy xong thì `error` là `null`, lỗi thì `error` có
`code`, `message`, `at`.

```js
const good = safe(() => JSON.parse("[1]"));
const bad = safe(() => JSON.parse("{"));
[good.value, good.error];  // → [[1],null]
bad.error.code;            // → "INVALID_INPUT"
bad.error.message;         // → "JSON.parse: expected a key at byte 1"
safe(JSON.parse("1"));     // lỗi biên dịch: write safe(() => …)
```

```js
const { value, error: failure } = safe(() => null.name);
failure ? failure.code : value;                     // → "TYPE"
```

`at` là chỗ sinh ra lỗi, `file:dòng:cột`.

**Các mã:**

| Mã | Khi nào | `safe` giữ |
|---|---|---|
| `FAIL` | `error("…")` | có |
| `TYPE` | sai loại: đọc khoá của `null`, gọi thứ không phải hàm, ghi vào thứ đã khoá | có |
| `RANGE` | ngoài khoảng: `"a".repeat(-1)`, ngày không có thật | có |
| `NOT_INITIALIZED` | dùng biến khi dòng khai của nó chưa chạy | có |
| `INVALID_INPUT` | chữ từ ngoài vào không đọc được: `JSON.parse`, `decodeURIComponent` | có |
| `DATABASE` | một câu lệnh database không chạy được | có |
| `ENERGY_LIMIT` | hết năng lượng, [mục 14](#14-giới-hạn-của-một-lượt-chạy) | không |
| `MEMORY_LIMIT` | hết bộ nhớ | không |
| `EXECUTION_CANCELLED` | request bị huỷ hay hết giờ | không |

Gọi lồng nhau quá sâu mang mã `RANGE` như JavaScript, nhưng `safe` cũng không giữ: nó dừng cả lượt chạy. `error.code` là
`null` khi một thư viện của engine trả lỗi không có mã.

## 10. Tên có sẵn

Không cần import.

| Tên | Có |
|---|---|
| `Math` | mọi hàm và hằng của JavaScript: `abs` `acos` `acosh` `asin` `asinh` `atan` `atan2` `atanh` `cbrt` `ceil` `clz32` `cos` `cosh` `exp` `expm1` `floor` `fround` `hypot` `imul` `log` `log10` `log1p` `log2` `max` `min` `pow` `random` `round` `sign` `sin` `sinh` `sqrt` `tan` `tanh` `trunc`, `E` `LN10` `LN2` `LOG10E` `LOG2E` `PI` `SQRT1_2` `SQRT2` |
| `JSON` | `parse` `stringify` |
| `Object` | `assign` `entries` `freeze` `fromEntries` `groupBy` `hasOwn` `is` `isFrozen` `keys` `values` |
| `Array` | `Array(n)` `from` `isArray` `of` |
| `Number` | `Number(x)` `isFinite` `isInteger` `isNaN` `isSafeInteger` `parseFloat` `parseInt`, `EPSILON` `MAX_SAFE_INTEGER` `MAX_VALUE` `MIN_SAFE_INTEGER` `MIN_VALUE` `NEGATIVE_INFINITY` `NaN` `POSITIVE_INFINITY` |
| `String` | `String(x)` `fromCharCode` `fromCodePoint` |
| `Boolean` | `Boolean(x)` |
| `Date` | `new Date(…)` `now` `parse` `UTC` |
| `console` | `log` `info` `warn` `error` `debug`: mỗi lời gọi một dòng |
| gọi thẳng | `parseInt` `parseFloat` `isNaN` `isFinite` `encodeURIComponent` `decodeURIComponent` `encodeURI` `decodeURI` `error` `safe` |

Chữ gọi trên giá trị:

| Loại | Có |
|---|---|
| chuỗi | `length`, `at` `charAt` `charCodeAt` `codePointAt` `concat` `endsWith` `includes` `indexOf` `isWellFormed` `lastIndexOf` `padEnd` `padStart` `repeat` `replace` `replaceAll` `slice` `split` `startsWith` `substr` `substring` `toLowerCase` `toUpperCase` `toWellFormed` `trim` `trimEnd` `trimLeft` `trimRight` `trimStart` |
| số | `toExponential` `toFixed` `toPrecision` `toString(cơ số)` |
| mảng | `length`, `at` `concat` `copyWithin` `every` `fill` `filter` `find` `findIndex` `findLast` `findLastIndex` `flat` `flatMap` `forEach` `includes` `indexOf` `join` `lastIndexOf` `map` `pop` `push` `reduce` `reduceRight` `reverse` `shift` `slice` `some` `sort` `splice` `toReversed` `toSorted` `toSpliced` `unshift` `with` |
| hàm | `length` `name`, `call` `apply` |
| thời gian | `getTime` `toISOString` `format(mẫu)` |
| mọi loại | `toString` `valueOf` `hasOwnProperty` |

Chữ nào có thì chạy như JavaScript:

```js
[3, 10, 2].sort();                                  // → [10,2,3]
[3, 10, 2].toSorted((a, b) => a - b);               // → [2,3,10]
"x-y-z".replace("-", "+");                          // → "x+y-z"
"x-y-z".replaceAll("-", "+");                       // → "x+y+z"
Object.groupBy([1, 2, 3], (n) => n % 2 ? "lẻ" : "chẵn");   // → {"lẻ":[1,3],"chẵn":[2]}
(0.1 + 0.2).toFixed(2);                             // → "0.30"
JSON.stringify({ a: NaN, b: undefined });           // → "{\"a\":null}"
```

**Tên không có:** một chữ JavaScript có mà Kitwork không có là lỗi khi đọc cũng như khi gọi; một tên không ai có thì là
`undefined` như JavaScript.

```js
"abc".match;               // lỗi TYPE: a string has no "match" in Kitwork, and it has one in JavaScript
"abc".foo;                 // → undefined
Math.sqr(2);               // lỗi TYPE: Math has no word "sqr"
```

## 11. Thời gian

`new Date(…)` cho một thời điểm, tạo như JavaScript:

```js
new Date(0).toISOString();                          // → "1970-01-01T00:00:00.000Z"
new Date("2026-01-02").getTime();                   // → 1767312000000
new Date(5000) - new Date(2000);                    // → 3000
new Date(0) < new Date(1);                          // → true
JSON.stringify({ at: new Date(0) });                // → "{\"at\":\"1970-01-01T00:00:00.000Z\"}"
```

Tháng đếm từ 0, như JavaScript: `new Date(2026, 0, 31)` là 31 tháng 1. Bốn điều riêng của Kitwork:

- **Viết ra chữ** bằng `format`, theo mẫu của Go: mẫu là chính mốc 2/1/2006 15:04:05 viết theo dạng mình muốn.
- **Không so bằng `===`**: JavaScript so hai object, không so hai thời điểm, nên gần như luôn ra `false`. So bằng
  `getTime()`.
- **Không có** `getFullYear`, `setMonth` và các chữ cùng loại: lấy từng phần bằng `format("2006")`, tính bằng mili giây.
- **Ngày không có thật là lỗi**, không phải một `Invalid Date` đi tiếp. Khoảng dùng được: năm 1678 tới 2262.

```js
new Date(2026, 0, 31, 8, 30).format("02/01/2006 15:04");   // → "31/01/2026 08:30"
new Date(0) === new Date(0);                               // lỗi TYPE: write a.getTime() === b.getTime()
new Date("hello");                                         // lỗi RANGE: invalid date: "hello"
Date.parse("hello");                                       // → NaN
```

`format`, `new Date(năm, tháng, …)` và một chữ có giờ mà không có múi đọc theo múi giờ của nơi chạy: múi của ứng dụng khi
nó khai, không thì của máy.

## 12. Chỗ khác JavaScript

**Cùng chạy, khác câu trả lời.** Đây là tất cả những chỗ đã biết:

| Viết | Ở đây | JavaScript | Vì sao |
|---|---|---|---|
| `typeof Map`, `typeof globalThis` | `"undefined"` | `"function"`, `"object"` | Kitwork không có chúng |
| `console.log({ a: 1 })` | `[object Object]` | tuỳ nơi chạy | viết `JSON.stringify(o)` để xem |
| `"".trimLeft.name` | `"trimLeft"` | `"trimStart"` | tên của chính chữ ấy; `trimRight` cũng vậy |
| `sort` với hàm so tự mâu thuẫn | thứ tự của Kitwork | tuỳ engine | JavaScript không định nghĩa |

**JavaScript chạy, ở đây là lỗi.** Những chỗ hay gặp:

| Viết | Vì sao là lỗi |
|---|---|
| ghi vào khoá của mảng, xa hơn cuối mảng, `length` của mảng | mảng không có chỗ trống |
| `[1, 2,]` | dấu phẩy cuối trong mảng dễ là quên một phần tử; trong object, lời gọi, tham số thì được |
| `[1, , 2]` | viết `undefined` ở chỗ không có gì |
| một hàm hay một thời gian đổi thành chữ | [mục 2](#2-giá-trị) |
| hai thời gian so bằng `===` | [mục 11](#11-thời-gian) |
| `Object.keys(Math)`, `String(Math)` | thư viện không phải dữ liệu |
| `Object(5)`, `new String("a")` | không có object bọc một số, một chuỗi |
| điều kiện vòng đếm không so biến đếm | [mục 6](#6-câu-lệnh) |

## 13. Không có, và cách viết thay

| Không có | Viết |
|---|---|
| `var` | `const`, `let` |
| `while`, `do` | `for` đếm, `for…of`, hay `map`, `filter`, `find` |
| `for…in` | `for (const key of Object.keys(o))` |
| `try`, `catch`, `throw` | `safe(() => …)`, `return error("…")` |
| `class`, `this`, `new` cho hàm của mình | object và hàm mũi tên |
| `async`, `await`, `Promise` | viết thẳng; lời gọi của engine tự chờ |
| `function*`, `yield` | trả một mảng |
| `/…/` biểu thức chính quy | `includes`, `startsWith`, `split`, `replaceAll` |
| `&`, `\|`, `^`, `~`, `<<`, `>>` | `&&`, `\|\|`, `**`, `Math.trunc(a)`, `a * 2 ** n`, `Math.floor(a / 2 ** n)` |
| `k in o` | `Object.hasOwn(o, k)` |
| `x instanceof Array` | `Array.isArray(x)`, `typeof x` |
| `new Object()` | `{ }` |
| `Date()` không `new` | `new Date()` |
| `Map`, `Set` | object, mảng |
| `` tag`…` `` | `` tag(`…`) `` |
| `let i = 0, j = 0` trong `for` | khai `j` trước vòng |
| `a, b` (toán tử dấu phẩy), nhãn | hai câu lệnh; một hàm và `return` |
| `10n` | số thường, hay chuỗi |
| `setTimeout`, `fetch`, `require`, `process`, `window` | thư viện của engine, qua `import` |

```js
const o = { a: 1 };
"a" in o;                                           // lỗi biên dịch: write Object.hasOwn(o, key)
Object.hasOwn(o, "a");                              // → true
5.7 | 0;                                            // lỗi biên dịch: write Math.trunc(a)
Math.trunc(5.7);                                    // → 5
const p = { get a() { return 1; } };                // lỗi biên dịch: write a function, name: (…) => …
outer: for (const x of [1]) { }                     // lỗi biên dịch: put the loops in a function
Object(5);                                          // lỗi TYPE: only its words are called, Object.word(…)
try { } catch (e) { }                               // lỗi biên dịch: wrap one call in safe(() => …)
```

**Chưa có** (JavaScript có, sẽ tới hay còn bàn): khoá tính trong mẫu tách `{ [k]: x }`; mẫu lồng ở phần
còn lại `[a, ...[b, c]]`; `Object.getOwnPropertyNames`; che `NaN`, `Infinity`.

## 14. Giới hạn của một lượt chạy

Mỗi lượt chạy có trần, để một đoạn mã sai không giữ máy của mọi người:

| Trần | Mặc định | Quá thì |
|---|---|---|
| năng lượng: gần như số lệnh, việc lớn tính theo cỡ của nó | 10.000.000 | `ENERGY_LIMIT` |
| bộ nhớ lượt chạy làm ra và còn giữ | 64 MB | `MEMORY_LIMIT` |
| hàm gọi lồng nhau và dữ liệu lồng nhau | 1.000 tầng | `RANGE` |
| một mảng tạo một lần | 16.777.216 phần tử | `RANGE` |

Website đặt năng lượng và bộ nhớ cho mỗi request. Ba trần đầu dừng cả lượt chạy, `safe` không giữ.

```js
const deep = (n) => n === 0 ? 0 : 1 + deep(n - 1);
deep(900);                                          // → 900
deep(1100);                                         // lỗi RANGE: maximum call stack size exceeded
for (let i = 0; i < 100000000; i++) { }             // lỗi ENERGY_LIMIT: the run used all its energy
Array(20000000);                                    // lỗi RANGE: more than the 16777216 Kitwork makes at once
```

Nối chuỗi rất nhiều lần bằng `text += …` chép lại cả chuỗi mỗi lần, và năng lượng tính cả phần chép ấy khi nó lớn. Gom vào
một mảng rồi `join`:

```js
const parts = [];
for (let i = 0; i < 3; i++) { parts.push(`dòng ${i}`); }
parts.join(", ");                                   // → "dòng 0, dòng 1, dòng 2"
```
