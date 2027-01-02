package database_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/database"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// answer chạy file như engine chạy một router.work: nạp một lần, rồi chạy thân của nó ở một lượt sau, vì một câu lệnh
// database không chạy lúc nạp. Thân là mọi thứ sau dòng import cuối; số dòng trong lời báo không đổi.
func answer(t *testing.T, files *database.Files, root, file string) value.Value {
	t.Helper()
	return answerWith(t, files, root, file, runtime.Options{Context: context.Background()})
}

// answerWith là answer, lượt sau chạy với options (năng lượng, context).
func answerWith(t *testing.T, files *database.Files, root, file string, options runtime.Options) value.Value {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	end := strings.LastIndex(source, "\nimport ") + 1
	end += strings.Index(source[end:], "\n")
	wrapped := filepath.Join(t.TempDir(), filepath.Base(file))
	if err := os.WriteFile(wrapped, []byte(source[:end]+" return () => {"+source[end:]+"\n};"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := vm.New().
		Library("schema", database.SchemaLibrary()).
		Library("database", database.Library(files, root, "apps/shop")).
		Run(wrapped)
	if loaded.IsInvalid() {
		return loaded
	}
	options.Prototypes = global.Prototypes()
	return runtime.Take(options).Call(loaded)
}

func TestSchemaAndConnectionStructsInVM(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, ".database", "application", "kitwork.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rawDB, err := sqlite.Open(ctx, dbPath, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rawDB.Migrate(ctx, "test", `CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT NOT NULL, price INTEGER NOT NULL, status TEXT NOT NULL)`); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Write(ctx, "test", func(tx *sqlite.Transaction) error {
		_, err := tx.Exec(`INSERT INTO products (id, name, price, status) VALUES (1, 'Áo', 150, 'active'), (2, 'Quần', 300, 'active'), (3, 'Mũ', 80, 'draft')`)
		return err
	}); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	_ = rawDB.Close()

	files := database.NewFiles()
	defer files.Close()

	workFile := filepath.Join(root, "query.work")
	source := `import { id, string, integer, choice, struct } from "schema";
import { connection } from "database";

const products = struct({
  id: id(),
  name: string().max(120),
  price: integer(),
  status: choice("active", "draft"),
});

const db = connection().tables({ products });
const active = db.where(({ products }) => products.status === "active").descending(({ products }) => products.price).list();
const first = db.first(({ products }) => products.id === 1);
const total = db.count(({ products }) => products.status === "active");

return JSON.stringify({ total, firstName: first.name, names: active.map((p) => p.name) });
`
	if err := os.WriteFile(workFile, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	result := answer(t, files, root, workFile)
	if result.IsInvalid() {
		t.Fatalf("unexpected error: %v", result.Error())
	}
	want := `{"total":2,"firstName":"Áo","names":["Quần","Áo"]}`
	if result.String() != want {
		t.Fatalf("got %s, want %s", result.String(), want)
	}

	// Kiểm tra báo lỗi gợi ý chữ sai trên câu lệnh
	badFile := filepath.Join(root, "bad.work")
	_ = os.WriteFile(badFile, []byte(`import { id, struct } from "schema";
import { connection } from "database";
const items = struct({ id: id() });
const db = connection().tables({ items });
return db.filter((items) => items.id === 1);`), 0o644)
	bad := answer(t, files, root, badFile)
	if !bad.IsInvalid() || !strings.Contains(bad.Error().Error(), `write .where(({ t }) => …)`) {
		t.Fatalf("expected helpful statement word hint, got %v", bad.Error())
	}

	// safe thu lỗi của database: thiếu bảng là mã DATABASE, chương trình chạy tiếp
	safeFile := filepath.Join(root, "safe.work")
	_ = os.WriteFile(safeFile, []byte(`import { id, struct } from "schema";
import { connection } from "database";
const ghosts = struct({ id: id() });
const db = connection().tables({ ghosts });
const found = safe(() => db.first(({ ghosts }) => ghosts.id === 1));
return JSON.stringify([typeof found.value, found.error.code, found.error.at.slice(-4)]);`), 0o644)
	held := answer(t, files, root, safeFile)
	if held.String() != `["undefined","DATABASE","5:29"]` {
		t.Fatalf("safe of a statement that fails: %s %v", held.String(), held.Error())
	}

	// ...products là mọi đối số, không phải một bảng
	restFile := filepath.Join(root, "rest.work")
	_ = os.WriteFile(restFile, []byte(strings.Replace(source, "const first", "const all = db.first((...products) => products.id === 1);\nconst first", 1)), 0o644)
	all := answer(t, files, root, restFile)
	if !all.IsInvalid() || !strings.Contains(all.Error().Error(), "takes a function of one table, like ({ products }) => …") {
		t.Fatalf("expected the error of a condition without a table, got %v %v", all, all.Error())
	}

	// một ?. trong điều kiện là một giá trị phải tính: viết nó trước câu lệnh
	chainFile := filepath.Join(root, "chain.work")
	_ = os.WriteFile(chainFile, []byte(strings.Replace(source, "const first", "const user = { id: 1 };\nconst mine = db.first(({ products }) => products.id === user?.id);\nconst first", 1)), 0o644)
	mine := answer(t, files, root, chainFile)
	if !mine.IsInvalid() || !strings.Contains(mine.Error().Error(), "put it in a const before the statement") {
		t.Fatalf("expected the error of a value computed in a condition, got %v %v", mine, mine.Error())
	}

	// một điều kiện so bằng === và !==: SQL không có phép so lỏng của JavaScript
	looseFile := filepath.Join(root, "loose.work")
	_ = os.WriteFile(looseFile, []byte(strings.Replace(source, "const first", "const free = db.first(({ products }) => products.status == null);\nconst first", 1)), 0o644)
	free := answer(t, files, root, looseFile)
	if !free.IsInvalid() || !strings.Contains(free.Error().Error(), "a condition compares with === and !==: write ===") {
		t.Fatalf("expected the error of a loose comparison in a condition, got %v %v", free, free.Error())
	}

	// ({ id }) lấy một bảng tên id, không phải một cột
	patternFile := filepath.Join(root, "pattern.work")
	_ = os.WriteFile(patternFile, []byte(strings.Replace(source, "const first", "const picked = db.first(({ id }) => id === 1);\nconst first", 1)), 0o644)
	picked := answer(t, files, root, patternFile)
	if !picked.IsInvalid() || !strings.Contains(picked.Error().Error(), "has no table id: it is one of products") {
		t.Fatalf("expected the error of a condition without a table, got %v %v", picked, picked.Error())
	}

	// điều kiện đọc một biến khai sau câu lệnh: câu lệnh không chạy hàm ấy mà đọc biến của nó, vẫn cùng lỗi
	earlyFile := filepath.Join(root, "early.work")
	_ = os.WriteFile(earlyFile, []byte(strings.Replace(source, "const first", "const early = db.first(({ products }) => products.id === wanted);\nconst wanted = 1;\nconst first", 1)), 0o644)
	early := answer(t, files, root, earlyFile)
	if !early.IsInvalid() || !strings.Contains(early.Error().Error(), "wanted is used before its declaration at 14:7") {
		t.Fatalf("expected the error of a variable read too early, got %v %v", early, early.Error())
	}
}
