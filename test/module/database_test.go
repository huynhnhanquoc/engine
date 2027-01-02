package module_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/host"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// makeDatabase dựng database của application ở root: root/.database/application/kitwork.db, bằng các câu SQL.
func makeDatabase(t *testing.T, root string, statements ...string) {
	t.Helper()
	file := filepath.Join(root, ".database", "application", "kitwork.db")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	database, err := sqlite.Open(ctx, file, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Migrate(ctx, "test", `CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT NOT NULL, price INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Write(ctx, "test", func(tx *sqlite.Transaction) error {
		for _, statement := range statements {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// tables là file khai bảng và db, mọi router.work dưới đây import nó.
const tables = `import { connection } from "database";
import { struct, id, string, integer } from "schema";
const products = struct({ id: id(), name: string(), price: integer() });
export const db = connection().tables({ products });`

// reading là một router.work đọc db của file tables ở path.
func reading(path string, lines ...string) string {
	return "import { db } from \"" + path + "\";\n" + routeOf(lines...)
}

// Một router.work đọc database của tenant có nó, trong hàm trả lời và trong guard; không tenant nào đọc được của tenant
// khác hay của application (02/01/2027, RULES.md luật 5).
func TestARouteReadsTheDatabaseOfItsTenant(t *testing.T) {
	dir := t.TempDir()
	makeDatabase(t, dir, `INSERT INTO products VALUES (1, 'của application', 1)`)
	makeDatabase(t, filepath.Join(dir, "apps", "quan"), `INSERT INTO products VALUES (1, 'Đen', 25000), (2, 'Nâu', 30000), (3, 'Bạc xỉu', 35000)`)
	makeDatabase(t, filepath.Join(dir, "apps", "tiem"), `INSERT INTO products VALUES (1, 'Áo', 150000)`)
	names := `route.get((context) => context.text(db.list().map((p) => p.name).join(", ")));`
	writeFiles(t, dir, map[string]string{
		"apps/quan/_shared/tables.work":  tables,
		"apps/quan/a.vn/router.work":     reading("../_shared/tables.work", names),
		"apps/quan/b.vn/router.work":     reading("../_shared/tables.work", names),
		"apps/quan/trang.vn/router.work": reading("../_shared/tables.work", `route.get((context) => context.view({ products: db.descending(({ products }) => products.price).list(2) }));`),
		"apps/quan/trang.vn/content.ui":  `<content><text for="p of products">{{ p.name }} {{ p.price }}</text></content>`,
		"apps/quan/tim.vn/router.work": reading("../_shared/tables.work", `route.get((context) => {
  const name = context.request.query("name");
  const found = db.first(({ products }) => products.name === name);
  return found === null ? context.status(404).text("không có") : context.json(found);
});`),
		"apps/quan/khoa.vn/router.work": reading("../_shared/tables.work", `route.guard((context) => {
  const id = Number(context.request.query("id"));
  return db.count(({ products }) => products.id === id) === 1 ? context.next() : context.status(403).text("không phải khách");
}).get((context) => context.text("mời vào"));`),
		"apps/quan/system.vn/router.work": "import { connection } from \"database\";\n" + routeOf(`const db = connection("system");`, `route.get((context) => context.text("a"));`),
		"apps/quan/schema.vn/router.work": "import { connection } from \"database\";\n" + routeOf(`const db = connection().schema("../../tiem/.database/application/kitwork");`, `route.get((context) => context.text("a"));`),
		"apps/tiem/_shared/tables.work":   tables,
		"apps/tiem/c.vn/router.work":      reading("../_shared/tables.work", names),
	})
	base, library := startIn(t, dir, `const web = website()
  .routes((context) => "apps/" + (context.request.hostname === "c.vn" ? "tiem/" : "quan/") + context.request.hostname)`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	for _, c := range []struct {
		host, path string
		status     int
		body, line string
	}{
		{"a.vn", "/", 200, "Đen, Nâu, Bạc xỉu", "ok"},
		{"b.vn", "/", 200, "Đen, Nâu, Bạc xỉu", "ok"}, // cùng một file đang mở
		{"c.vn", "/", 200, "Áo", "ok"},
		{"tim.vn", "/?name=N%C3%A2u", 200, `{"id":2,"name":"Nâu","price":30000}`, "ok"},
		{"tim.vn", "/?name=%27%20OR%201%3D1%20--", 404, "không có", "ok"}, // ' OR 1=1 -- là một cái tên, không phải SQL
		{"khoa.vn", "/?id=3", 200, "mời vào", "ok"},
		{"khoa.vn", "/?id=9", 403, "không phải khách", "ok"},
		{"system.vn", "/", 500, "Internal Server Error", `connection("system")`},
		{"schema.vn", "/", 500, "Internal Server Error", ".schema(name) takes a name in lower case"},
	} {
		status, body, _ := fetch(t, "GET", base+c.path, c.host)
		if line := library.waitLines(t, 1)[0]; status != c.status || body != c.body || !strings.Contains(line, c.line) {
			t.Errorf("%s%s: got %d %q, recorded %q; want %d %q, %q", c.host, c.path, status, body, line, c.status, c.body, c.line)
		}
	}
	_, page, _ := fetch(t, "GET", base+"/", "trang.vn")
	if first, second := strings.Index(page, "Bạc xỉu 35000"), strings.Index(page, "Nâu 30000"); first < 0 || second < first || strings.Contains(page, "Đen") {
		t.Errorf("the page of two rows, the dearer first: %s", page)
	}
}

// Một website không có routes là của chính application: connection() là database của application (RULES.md luật 5).
func TestTheSiteOfTheApplicationReadsItsDatabase(t *testing.T) {
	dir := t.TempDir()
	makeDatabase(t, dir, `INSERT INTO products VALUES (1, 'của application', 1)`)
	writeFiles(t, dir, map[string]string{
		"tables.work": tables,
		"router.work": reading("./tables.work", `route.get((context) => context.text(db.first().name));`),
	})
	base, _ := startIn(t, dir, `const web = website().listen("127.0.0.1:PORT"); return web;`)
	if status, body, _ := fetch(t, "GET", base+"/", ""); status != 200 || body != "của application" {
		t.Errorf("got %d %q", status, body)
	}
}

// Câu lệnh ở cấp file chạy một lần lúc nạp, rồi mọi request thấy danh sách cũ ấy: engine từ chối, ở cả file được import.
func TestAFileDoesNotReadTheDatabaseWhenItLoads(t *testing.T) {
	dir := t.TempDir()
	makeDatabase(t, dir, `INSERT INTO products VALUES (1, 'a', 1)`)
	writeFiles(t, dir, map[string]string{
		"tables.work":        tables,
		"list/router.work":   reading("../tables.work", `const list = db.list();`, `route.get((context) => context.json(list));`),
		"first/router.work":  reading("../tables.work", `const read = () => db.first();`, `const one = read();`, `route.get((context) => context.json(one));`),
		"cached.work":        "import { db } from \"./tables.work\";\nexport const total = db.where(({ products }) => products.id > 0).count();",
		"import/router.work": "import { total } from \"../cached.work\";\n" + routeOf(`route.get((context) => context.text("a"));`),
	})
	base, library := startIn(t, dir, `const web = website()`+recording+` web.listen("127.0.0.1:PORT"); return web;`)
	for path, want := range map[string]string{"/list": "list() reads the database, and this line runs once", "/first": "first() reads", "/import": "count() reads"} {
		status, _, _ := fetch(t, "GET", base+path, "")
		if line := library.waitLines(t, 1)[0]; status != 500 || !strings.Contains(line, want) || !strings.Contains(line, "write it in the function that answers") {
			t.Errorf("%s: got %d, recorded %q; want 500, %q", path, status, line, want)
		}
	}
}

// Chưa có file database thì mỗi câu lỗi DATABASE; lỗi ấy không được nhớ: có file rồi thì request sau đọc được, không khởi
// động lại. Đóng host thì file xoá được.
func TestADatabaseMadeLaterIsRead(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"tables.work": tables,
		"router.work": reading("./tables.work", `route.get((context) => {
  const found = safe(() => db.count());
  return found.error ? context.status(503).text(found.error.code + " " + found.error.message) : context.text("" + found.value);
});`),
	})
	base, _ := startIn(t, dir, `const web = website().listen("127.0.0.1:PORT"); return web;`)
	if status, body, _ := fetch(t, "GET", base+"/", ""); status != 503 || !strings.HasPrefix(body, "DATABASE the database .database/application/kitwork.db does not exist") {
		t.Errorf("without the file: got %d %q", status, body)
	}
	makeDatabase(t, dir, `INSERT INTO products VALUES (1, 'a', 1), (2, 'b', 2)`)
	if status, body, _ := fetch(t, "GET", base+"/", ""); status != 200 || body != "2" {
		t.Errorf("with the file: got %d %q", status, body)
	}
}

// Host.Close đóng thật mọi file mà các tenant đã mở.
type closed struct{ times int }

func (c *closed) Close() error { c.times++; return nil }

func TestClosingTheHostClosesEveryDatabase(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"apps/a/x.txt": "", "apps/b/x.txt": ""})
	h, files := host.New(dir), &closed{}
	for _, identity := range []string{"", "a", "b"} {
		tenant, err := h.Tenants().Ensure(identity)
		if err != nil {
			t.Fatal(err)
		}
		tenant.Databases.Set("", files)
	}
	if err := h.Close(); err != nil || files.times != 3 {
		t.Errorf("closed %d times, %v; want 3", files.times, err)
	}
}
