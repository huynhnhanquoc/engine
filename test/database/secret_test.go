package database_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/database"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// Một cột .secret() không rời database theo một dòng đọc ra hay vừa ghi: chỉ select nêu đích danh nó mới đọc được, và một
// điều kiện vẫn so được với nó (02/01/2027; trước đó .secret() không làm gì).
func TestASecretColumnIsReadOnlyBySelect(t *testing.T) {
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
	if _, err := raw.Migrate(ctx, "test", `CREATE TABLE users (id INTEGER PRIMARY KEY, hash TEXT NOT NULL, email TEXT NOT NULL, pin INTEGER)`,
		`CREATE TABLE logs (id INTEGER PRIMARY KEY, note TEXT)`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	files := database.NewFiles()
	defer files.Close()
	run := func(lines string) value.Value {
		t.Helper()
		work := filepath.Join(t.TempDir(), "a.work")
		if err := os.WriteFile(work, []byte(`import { struct, id, string, integer } from "schema";
import { connection } from "database";
const users = struct({ id: id(), hash: string().secret(), email: string(), pin: integer().nullable().secret() });
const logs = struct({ id: id(), note: string().nullable() });
const db = connection().tables({ users, logs });
`+lines), 0o644); err != nil {
			t.Fatal(err)
		}
		return answer(t, files, root, work)
	}
	if got := run(`return JSON.stringify([db.insert(({ users }) => ({ email: "an@x.vn", hash: "h1", pin: 7 })), db.insert(({ users }) => ({ email: "bo@x.vn", hash: "h2" }))]);`); got.String() != `[{"id":1,"email":"an@x.vn"},{"id":2,"email":"bo@x.vn"}]` {
		t.Fatalf("insert: %v %v", got, got.Error())
	}
	for _, c := range []struct{ expression, want string }{
		{`db.list(({ users }) => users.id > 0)`, `[{"id":1,"email":"an@x.vn"},{"id":2,"email":"bo@x.vn"}]`},
		{`db.first(({ users }) => users.hash === "h2")`, `{"id":2,"email":"bo@x.vn"}`},
		{`db.descending(({ users }) => users.hash).list(1)`, `[{"id":2,"email":"bo@x.vn"}]`},
		{`Object.keys(db.first(({ users }) => users.pin === 7))`, `["id","email"]`},
		{`[typeof db.first(({ users }) => users.id === 1).hash]`, `["undefined"]`},
		{`db.select(({ users }) => ({ id: users.id, hash: users.hash })).first(({ users }) => users.email === "an@x.vn")`, `{"id":1,"hash":"h1"}`},
		{`db.select(({ users: u }) => ({ secret: u.pin, who: u.email })).list()`, `[{"secret":7,"who":"an@x.vn"},{"secret":null,"who":"bo@x.vn"}]`},
		{`db.where(({ users }) => users.id === 2).select((tables) => ({ hash: tables.users.hash })).list()`, `[{"hash":"h2"}]`},
		{`db.select(({ users }) => ({ email: users.email })).where(({ users }) => users.id > 0).descending(({ users }) => users.id).list(2)`, `[{"email":"bo@x.vn"},{"email":"an@x.vn"}]`},
		{`db.select(({ users }) => ({ a: users.email, b: users.email })).first()`, `{"a":"an@x.vn","b":"an@x.vn"}`},
		{`db.select(({ users }) => ({ email: users.email })).first(({ users }) => users.id === 9)`, `null`},
		{`db.select(({ users }) => ({ email: users.email })).count()`, `2`},
		// hai câu cùng điều kiện, khác select: SQL nhớ của câu này không phải của câu kia
		{`((mine) => [db.first(mine), db.select(({ users }) => ({ pin: users.pin })).first(mine), db.first(mine)])(({ users }) => users.id === 1)`,
			`[{"id":1,"email":"an@x.vn"},{"pin":7},{"id":1,"email":"an@x.vn"}]`},
		// một câu giữ trong biến không đổi khi một câu khác thêm select
		{`((all) => [all.select(({ users }) => ({ pin: users.pin })).first(), all.first()])(db.where(({ users }) => users.id === 1))`, `[{"pin":7},{"id":1,"email":"an@x.vn"}]`},

		{`db.insert(({ users }) => ({ email: "c@x.vn" }))`, `!an insert into users needs hash`},
		{`db.select(({ users }) => ({ ...users }))`, `!select names each column, key: users.column: ...x and [x] come in a later slice`},
		{`db.select(({ users }) => ({ ["a"]: users.id }))`, `!select names each column`},
		{`db.select(({ users }) => ({ id: 1 }))`, `!id is not a column: select takes users.column, and a value computed from one is made after the statement`},
		{`db.select(({ users }) => ({ who: users.email + "!" }))`, `!who is not a column`},
		{`db.select(({ users }) => ({ users }))`, `!users is the whole table: name a column`},
		{`db.select(({ users }) => ({ name: users.name }))`, `!users has no column name: id, hash, email, pin`},
		{`db.select(({ users }) => ({ a: users.id, a: users.hash }))`, `!select has the key a twice`},
		{`db.select(({ users }) => ({}))`, `!select names the columns of a row, ({ users }) => ({ key: users.column })`},
		{`db.select(({ users }) => users.hash)`, `!select names the columns of a row`},
		{`db.select(({ users }) => ({ id: users.id })).select(({ users }) => ({ hash: users.hash }))`, `!a statement has one .select(…)`},
		{`db.where(({ users }) => users.id > 0).select(({ logs }) => ({ id: logs.id }))`, `!this statement reads users; one statement reads one table`},
		{`db.select(({ logs }) => ({ id: logs.id })).first(({ users }) => users.id === 1)`, `!this statement reads logs; one statement reads one table`},
		{`db.select((users) => ({ id: users.id }))`, `!take the table out, ({ users }) => users.id`},
		{`db.select("id")`, `!takes a function written in the program`},
	} {
		got := run("return JSON.stringify(" + c.expression + ");")
		if want, wrong := strings.CutPrefix(c.want, "!"); wrong {
			if !got.IsInvalid() || !strings.Contains(got.Error().Error(), want) {
				t.Errorf("%s:\n  got  %v %v\n  want %s", c.expression, got, got.Error(), want)
			}
		} else if got.IsInvalid() || got.String() != want {
			t.Errorf("%s:\n  got  %v %v\n  want %s", c.expression, got, got.Error(), want)
		}
	}
	if got := vm.New().Library("schema", database.SchemaLibrary()).Eval(`import { struct, string } from "schema";
return struct({ hash: string().secret() });`); !got.IsInvalid() || !strings.Contains(got.Error().Error(), "every column is .secret()") {
		t.Errorf("a struct of secrets: %v %v", got, got.Error())
	}
}
