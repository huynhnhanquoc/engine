package database_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/database"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// goods là khai báo có mọi loại cột và mọi luật insert đọc.
const goods = `import { struct, id, string, integer, float, decimal, boolean, date, timestamp, choice } from "schema";
import { connection } from "database";
const goods = struct({
  id: id(),
  name: string().min(1).max(5),
  email: string().email().nullable(),
  amount: integer().min(0).max(1000).default(1),
  weight: float().nullable(),
  cost: decimal(2).default(1.5),
  sale: boolean().default(false),
  day: date().nullable(),
  at: timestamp().nullable(),
  state: choice("moi", "cu").default("moi"),
  createdAt: timestamp().created(),
  updatedAt: timestamp().updated(),
});
const tokens = struct({ id: id("uuid"), note: string().nullable() });
const sheets = struct({ id: id("kitwork"), note: string().nullable() });
const empty = struct({ id: id() });
const ghosts = struct({ id: id(), name: string() });
const later = struct({ id: id(), color: string() });
const broken = struct({ id: id() });
const db = connection().tables({ goods, tokens, sheets, empty, ghosts, later, broken });
`

// goodsRoot là một gốc có file database của goods (ghosts không có trong file, later thiếu cột color, khoá của broken
// không phải số đếm của SQLite).
func goodsRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, ".database", "application", "kitwork.db")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	raw, err := sqlite.Open(ctx, file, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Migrate(ctx, "test",
		`CREATE TABLE goods (id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT UNIQUE, amount INTEGER NOT NULL, weight REAL, cost INTEGER NOT NULL,
			sale INTEGER NOT NULL, day TEXT, at TEXT, state TEXT NOT NULL, createdAt TEXT NOT NULL, updatedAt TEXT NOT NULL)`,
		`CREATE TABLE tokens (id TEXT PRIMARY KEY, note TEXT)`, `CREATE TABLE sheets (id TEXT PRIMARY KEY, note TEXT)`,
		`CREATE TABLE empty (id INTEGER PRIMARY KEY)`, `CREATE TABLE later (id INTEGER PRIMARY KEY)`, `CREATE TABLE broken (id INT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	return root
}

// work là lines chạy sau khai báo goods, như thân của một hàm trả lời.
func work(t *testing.T, files *database.Files, root, lines string) value.Value {
	t.Helper()
	return workWith(t, files, root, lines, runtime.Options{Context: context.Background()})
}

func workWith(t *testing.T, files *database.Files, root, lines string, options runtime.Options) value.Value {
	t.Helper()
	file := filepath.Join(t.TempDir(), "a.work")
	if err := os.WriteFile(file, []byte(goods+lines), 0o644); err != nil {
		t.Fatal(err)
	}
	return answerWith(t, files, root, file, options)
}

// Dòng insert trả đúng là dòng list đọc ra sau đó, mọi loại cột; cột không viết (hay undefined) nhận default hay null, khoá và
// hai thời điểm do engine điền.
func TestInsertWritesARowAndGivesIt(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	before := time.Now().UnixMilli()
	got := work(t, files, root, `
const name = "Áo";
const rows = [ // ({ goods: g }) đổi tên như JavaScript
  db.insert(({ goods: g }) => ({ name })),
  db.insert(({ goods }) => ({ name: "é".repeat(5), email: "an@x.vn", amount: 0, weight: 0.25, cost: 12345.67, sale: true,
    day: "2028-02-29", at: new Date("2027-01-02T03:04:05.678Z"), state: "cu" })),
  db.insert(({ goods }) => ({ name: name.toUpperCase(), amount: undefined, at: 1000, weight: 2, cost: 0.1, day: null }))
];
const same = JSON.stringify(rows) === JSON.stringify(db.list(({ goods }) => goods.id > 0));
const stamps = rows.every((r) => r.createdAt.getTime() === r.updatedAt.getTime());
return JSON.stringify({ same, stamps, at: rows[0].createdAt.getTime(), rows: rows.map(({ createdAt, updatedAt, ...r }) => r) });`)
	if got.IsInvalid() {
		t.Fatal(got.Error())
	}
	text := got.String()
	var at int64
	if _, err := fmt.Sscanf(text, `{"same":true,"stamps":true,"at":%d,`, &at); err != nil || at < before || at > time.Now().UnixMilli() {
		t.Errorf("the rows are not the rows of the file, or their times are wrong (%d): %s", before, text)
	}
	want := `"rows":[{"id":1,"name":"Áo","email":null,"amount":1,"weight":null,"cost":1.5,"sale":false,"day":null,"at":null,"state":"moi"},` +
		`{"id":2,"name":"ééééé","email":"an@x.vn","amount":0,"weight":0.25,"cost":12345.67,"sale":true,"day":"2028-02-29","at":"2027-01-02T03:04:05.678Z","state":"cu"},` +
		`{"id":3,"name":"ÁO","email":null,"amount":1,"weight":2,"cost":0.1,"sale":false,"day":null,"at":"1970-01-01T00:00:01.000Z","state":"moi"}]}`
	if !strings.HasSuffix(text, want) {
		t.Errorf("got  %s\nwant …%s", text, want)
	}
}

// Hai khoá engine sinh: đúng dạng, khác nhau, chữ sau lớn hơn chữ trước; bảng chỉ có khoá cũng ghi được.
func TestInsertMakesTheKeys(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	got := work(t, files, root, `
const made = { uuid: [], kit: [], count: [] };
for (let i = 0; i < 200; i++) {
  made.uuid.push(db.insert(({ tokens }) => ({ note: "" + i })).id);
  made.kit.push(db.insert(({ sheets }) => ({})).id);
  made.count.push(db.insert(({ empty }) => ({})).id);
}
const last = made.uuid[199];
return JSON.stringify([made.uuid.join(" "), made.kit.join(" "), made.count.at(-1), db.first(({ tokens }) => tokens.id === last).note]);`)
	if got.IsInvalid() {
		t.Fatal(got.Error())
	}
	parts := regexp.MustCompile(`^\["(.*)","(.*)",200,"199"\]$`).FindStringSubmatch(got.String())
	if parts == nil {
		t.Fatal(got.String())
	}
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	previous := ""
	for _, id := range strings.Fields(parts[1]) {
		if !uuid.MatchString(id) || id[:13] < previous {
			t.Errorf("uuid %s after %s", id, previous)
		}
		previous = id[:13] // mili giây: hai khoá cùng mili giây đứng thế nào cũng được
	}
	previous = ""
	for _, id := range strings.Fields(parts[2]) {
		letters := map[rune]bool{}
		for _, c := range id {
			letters[c] = true
		}
		if len(id) != 36 || len(letters) != 36 || strings.Trim(id, "0123456789abcdefghijklmnopqrstuvwxyz") != "" || id <= previous {
			t.Errorf("kitwork id %s after %s", id, previous)
		}
		previous = id
	}
}

// Mọi insert sai là một lỗi nêu cột, và không dòng nào được ghi.
func TestAWrongInsertWritesNothing(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	if r := work(t, files, root, `db.insert(({ goods }) => ({ name: "có", email: "an@x.vn" })); return 1;`); r.IsInvalid() {
		t.Fatal(r.Error())
	}
	const input, types = value.InvalidInputCode, value.TypeCode
	for _, c := range []struct{ insert, code, want string }{
		// đọc từ cú pháp: sai ở mọi lần chạy
		{`({ goods }) => ({ name: "a", nmae: "b" })`, types, `goods has no column nmae; its columns are id, name, email`},
		{`({ goods }) => ({ email: "b@x.vn" })`, types, `an insert into goods needs name: a column left out is .nullable() or has .default(…)`},
		{`({ goods }) => ({ name: "a", id: 9 })`, types, `the engine fills goods.id (id()): leave it out`},
		{`({ goods }) => ({ name: "a", createdAt: 1 })`, types, `the engine fills goods.createdAt (timestamp().created())`},
		{`({ goods }) => ({ name: "a", updatedAt: new Date() })`, types, `the engine fills goods.updatedAt (timestamp().updated())`},
		{`({ tokens }) => ({ id: "x" })`, types, `the engine fills tokens.id (id("uuid"))`},
		{`({ goods }) => ({ ...form })`, types, `could bring a column you did not name, one a client sent; goods has id, name, email`},
		{`({ goods }) => ({ name: "a", ...form })`, types, `could bring a column you did not name`},
		{`({ goods }) => ({ name: "a", [form.name]: "cu" })`, types, `could bring a column you did not name`},
		{`({ goods }) => form`, types, `insert takes its columns written out, ({ goods }) => ({ column: value })`},
		{`({ goods }) => [{ name: "a" }]`, types, `insert writes one row, ({ goods }) => ({ … }): several rows are a for loop`},
		{`({ goods }) => { return { name: "a" }; }`, types, `write the insert as an expression`},
		{`({ users }) => ({ name: "a" })`, types, `has no table users: it is one of goods, tokens`},
		{`(goods) => ({ name: "a" })`, types, `insert names its table in the function, ({ goods }) => ({ column: value })`}, // dạng cũ
		{`(tokens) => ({ note: "a" })`, types, `insert names its table in the function, ({ tokens }) =>`},
		{`(context) => ({ name: "a" })`, types, `insert names its table in the function, ({ goods }) =>`},
		{`({ goods, tokens }) => ({ name: "a" })`, types, `one statement reads one table`},
		{`() => ({ name: "a" })`, types, `insert takes a function of one table`},
		{`{ name: "a" }`, types, `insert takes a function written in the program, ({ goods }) => ({ column: value }), got object`},
		{``, types, `insert takes one function`},
		{`({ goods }) => ({ name: "a" }), ({ goods }) => ({ name: "b" })`, types, `insert takes one function`},
		{`({ goods }) => ({ name: goods.name })`, types, `goods is the table this insert writes, and it has no row yet: goods.name has no value`},
		// kiểm lúc chạy: giá trị từ ngoài
		{`({ goods }) => ({ name: form.nothing })`, input, `the row for goods is not valid: name: needs a value`},
		{`({ goods }) => ({ name: null })`, input, `name: needs a value`},
		{`({ goods }) => ({ name: "a", amount: null })`, input, `amount: needs a value`},
		{`({ goods }) => ({ name: goods })`, input, `name: takes a string, got an object`},
		{`({ goods }) => ({ name: 5 })`, input, `name: takes a string, got a number`},
		{`({ goods }) => ({ name: "" })`, input, `name: takes at least 1 character`},
		{`({ goods }) => ({ name: "é".repeat(6) })`, input, `name: takes at most 5 characters`},
		{`({ goods }) => ({ name: "a" + String.fromCharCode(0) })`, input, `name: takes text in UTF-8 without the NUL character`},
		{`({ goods }) => ({ name: "a", email: "an" })`, input, `email: takes an email address`},
		{`({ goods }) => ({ name: "a", amount: "5" })`, input, `amount: takes a number: write Number(…), got a string`},
		{`({ goods }) => ({ name: "a", amount: [5] })`, input, `amount: takes a number, got an array`},
		{`({ goods }) => ({ name: "a", amount: 1.5 })`, input, `amount: takes a whole number`},
		{`({ goods }) => ({ name: "a", amount: Number("x") })`, input, `amount: takes a number, got NaN`},
		{`({ goods }) => ({ name: "a", weight: 1 / 0 })`, input, `weight: takes a number, got +Inf`},
		{`({ goods }) => ({ name: "a", amount: -1 })`, input, `amount: takes at least 0`},
		{`({ goods }) => ({ name: "a", amount: 1001 })`, input, `amount: takes at most 1000`},
		{`({ goods }) => ({ name: "a", cost: 1.005 })`, input, `cost: takes at most 2 digits after the point: round it first`},
		{`({ goods }) => ({ name: "a", cost: 0.1 + 0.2 })`, input, `cost: takes at most 2 digits after the point`}, // 0.30000000000000004
		{`({ goods }) => ({ name: "a", cost: 12345678901234 })`, input, `cost: takes at most 13 digits before the point`},
		{`({ goods }) => ({ name: "a", sale: 1 })`, input, `sale: takes true or false, got a number`},
		{`({ goods }) => ({ name: "a", day: "2027-02-29" })`, input, `day: takes a day written YYYY-MM-DD`},
		{`({ goods }) => ({ name: "a", day: new Date() })`, input, `day: takes a string, got a time`},
		{`({ goods }) => ({ name: "a", at: "2027-01-01" })`, input, `at: takes a time: write new Date(…), got a string`},
		{`({ goods }) => ({ name: "a", at: 1.5 })`, input, `at: takes whole milliseconds`},
		{`({ goods }) => ({ name: "a", at: 99999999999999 })`, input, `at: `},
		{`({ goods }) => ({ name: "a", state: "secret" })`, input, `state: takes one of moi, cu`},
		{`({ goods }) => ({ name: "", amount: "5", state: "x" })`, input, `name: takes at least 1 character; amount: takes a number: write Number(…), got a string; state: takes one of moi, cu`},
		// file từ chối
		{`({ goods }) => ({ name: "a", email: "an@x.vn" })`, value.ConflictCode, `goods has a row with the same email already`},
		{`({ ghosts }) => ({ name: "a" })`, value.DatabaseCode, `lacks what struct ghosts declares (no such table: ghosts): migrate adds it`},
		{`({ later }) => ({ color: "đỏ" })`, value.DatabaseCode, `lacks what struct later declares`},
		{`({ broken }) => ({})`, value.DatabaseCode, `an id() is an INTEGER PRIMARY KEY in the file`},
	} {
		got := work(t, files, root, `
const form = { name: "state", state: "cu" };
const { error } = safe(() => db.insert(`+c.insert+`));
return JSON.stringify([error.code, db.count(({ goods }) => goods.id > 0), db.count(({ tokens }) => tokens.note === null), db.count(({ broken }) => broken.id === null)]) + " " + error.message;`)
		if got.IsInvalid() {
			t.Errorf("%s: %v", c.insert, got.Error())
		} else if s := got.String(); !strings.HasPrefix(s, `["`+c.code+`",1,0,0] `) || !strings.Contains(s, c.want) {
			t.Errorf("%s:\n  got  %s\n  want %s %s", c.insert, s, c.code, c.want)
		} else if strings.Contains(s, "secret") {
			t.Errorf("%s: the message says the value: %s", c.insert, s)
		}
	}
	// một insert sai từ cú pháp nói chỗ của cột
	if got := work(t, files, root, "db.insert(({ goods }) => ({ name: \"a\",\n  nmae: 1 }));"); !strings.Contains(fmt.Sprint(got.Error()), "a.work:25:3: goods has no column nmae") {
		t.Errorf("the place: %v", got.Error())
	}
}

// insert chỉ có trên db, không sau where; lời báo của chữ sai nêu nó.
func TestInsertStandsAlone(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	for source, want := range map[string]string{
		`db.where(({ goods }) => goods.id > 0).insert(({ goods }) => ({ name: "a" }));`: "an insert stands alone, db.insert(({ t }) => ({ … }))",
		`db.inserts((goods) => ({ name: "a" }));`:                                       "list, first, count, insert",
		`db.update((goods) => ({ name: "a" }));`:                                        "update comes in a later slice",
	} {
		if got := work(t, files, root, source); !got.IsInvalid() || !strings.Contains(got.Error().Error(), want) {
			t.Errorf("%s: got %v, want %q", source, got.Error(), want)
		}
	}
}

// Các luật của một cột sai thì lỗi ngay khi khai: một luật của loại khác, một giá trị không nghĩa, một default không hợp
// với chính cột ấy.
func TestTheRulesOfAColumnAreChecked(t *testing.T) {
	for column, want := range map[string]string{
		`integer().max(5).min(1)`:                   "",
		`string().default("a").max(3)`:              "",
		`string().nullable().default(null)`:         "",
		`boolean().max(5)`:                          ".max(value) is a rule of string(), integer(), float(), decimal(), not of boolean()",
		`integer().email()`:                         ".email() is a rule of string(), not of integer()",
		`date().created()`:                          ".created() is a rule of timestamp(), not of date()",
		`integer().max("5")`:                        ".max(value) takes a number",
		`string().max(1.5)`:                         "how many characters, a whole number",
		`string().min(-1)`:                          "how many characters, a whole number",
		`integer().min(5).max(1)`:                   ".min(…) is over .max(…)",
		`string().default("abcd").max(3)`:           "its .default(…) does not fit the column, which takes at most 3 characters",
		`integer().default("5")`:                    "does not fit the column, which takes a number",
		`string().default(null)`:                    "does not fit the column, which needs a value",
		`choice("a", "b").default("c")`:             "takes one of a, b",
		`timestamp().created().default(new Date())`: "the engine fills timestamp().created(), so its .default(…) would never be used",
	} {
		got := vm.New().Library("schema", database.SchemaLibrary()).Eval(`import { struct, string, integer, boolean, date, timestamp, choice } from "schema";
const s = struct({ x: ` + column + ` });
return "ok";`)
		if want == "" && (got.IsInvalid() || got.String() != "ok") || want != "" && (!got.IsInvalid() || !strings.Contains(got.Error().Error(), want)) {
			t.Errorf("%s: got %v %v, want %q", column, got, got.Error(), want)
		}
	}
}

// Nhiều lượt chạy cùng ghi: mỗi dòng một khoá, không mất dòng nào; một email chỉ một lượt ghi được.
func TestInsertsAtOnce(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	var wait sync.WaitGroup
	var mu sync.Mutex
	conflicts := 0
	for i := range 16 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			got := work(t, files, root, fmt.Sprintf(`
for (let i = 0; i < 20; i++) {
  const made = db.insert(({ goods }) => ({ name: "n%d", amount: i }));
  if (db.first(({ goods }) => goods.id === made.id).amount !== i) { return "lost"; }
}
const { error } = safe(() => db.insert(({ goods }) => ({ name: "one", email: "one@x.vn" })));
return error ? error.code : "ok";`, i))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case got.IsInvalid():
				t.Error(got.Error())
			case got.String() == "CONFLICT":
				conflicts++
			case got.String() != "ok":
				t.Error(got.String())
			}
		}()
	}
	wait.Wait()
	if got := work(t, files, root, `return db.count(({ goods }) => goods.id > 0);`); got.Number() != 16*20+1 || conflicts != 15 {
		t.Errorf("%v rows, %d conflicts; want 321 and 15", got.Number(), conflicts)
	}
}

// Một lượt chạy hết năng lượng hay đã bị huỷ không để lại dòng nào: dòng ghi xong khi và chỉ khi insert trả được nó.
func TestAnInsertThatIsStoppedWritesNothing(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	const insert = `return db.insert(({ goods }) => ({ name: "a" })).name;`
	rows, stopped, late := 0, 0, 0
	for energy, done := int64(1), false; !done && energy < 200; energy++ {
		got := workWith(t, files, root, insert, runtime.Options{Energy: energy})
		if got.IsInvalid() && got.Code() != value.EnergyCode {
			t.Fatal(got.Error())
		}
		count := int(work(t, files, root, `return db.count(({ goods }) => goods.id > 0);`).Number())
		switch done = !got.IsInvalid(); {
		case done:
		case count > rows: // insert đã xong, lệnh sau nó (.name, return) hết năng lượng
			late++
		default:
			stopped++
		}
		rows = count
	}
	if stopped < 20 || late > 3 || rows != late+1 {
		t.Errorf("%d runs stopped before the row, %d after it, %d rows", stopped, late, rows)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := workWith(t, files, root, insert, runtime.Options{Context: ctx}); got.Code() != value.CancelledCode {
		t.Errorf("a cancelled run: got %v %v", got, got.Error())
	}
	if got := work(t, files, root, `return db.count(({ goods }) => goods.id > 0);`); got.Number() != float64(rows) {
		t.Errorf("a cancelled run wrote: %v rows, want %d", got.Number(), rows)
	}
}
