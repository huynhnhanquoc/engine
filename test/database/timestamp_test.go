package database_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/database"
	"github.com/huynhnhanquoc/sqlitewire/sqlite"
)

// Cột timestamp đọc ra một thời điểm, như Date(…) cho (10/12/2026; trước là số mili giây): so được với nhau và với
// Date(…) (engine3 chưa nhận new), có toISOString và getTime, typeof là "object", JSON viết chữ ISO. Hai thời điểm
// trừ nhau ra số mili giây, như JavaScript.
func TestTimestampIsATime(t *testing.T) {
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
	if _, err := rawDB.Migrate(ctx, "test", `CREATE TABLE orders (id INTEGER PRIMARY KEY, createdAt TEXT NOT NULL)`); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	if _, err := rawDB.Write(ctx, "test", func(tx *sqlite.Transaction) error {
		_, err := tx.Exec(`INSERT INTO orders (id, createdAt) VALUES (1, '2026-11-20T08:00:00.000Z'), (3, '2026-11-22T09:30:00.000Z')`)
		return err
	}); err != nil {
		_ = rawDB.Close()
		t.Fatal(err)
	}
	_ = rawDB.Close()

	files := database.NewFiles()
	defer files.Close()
	workFile := filepath.Join(root, "time.work")
	source := `import { id, timestamp, struct } from "schema";
import { connection } from "database";

const orders = struct({ id: id(), createdAt: timestamp() });
const db = connection().tables({ orders });
const list = db.where((orders) => orders.id > 0).descending((orders) => orders.createdAt).list();
const first = list[0].createdAt;

return JSON.stringify({
  later: first > list[1].createdAt,
  since: list.filter((o) => o.createdAt > Date("2026-11-21T00:00:00.000Z")).length,
  iso: first.toISOString(),
  ms: first.getTime(),
  hours: (first - list[1].createdAt) / 3600000,
  kind: typeof first,
  raw: first,
});
`
	if err := os.WriteFile(workFile, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	result := vm.New().
		Library("schema", database.SchemaLibrary()).
		Library("database", database.Library(files, root, "apps/shop")).
		Context(ctx).
		Run(workFile)
	if result.IsInvalid() {
		t.Fatalf("unexpected error: %v", result.Error())
	}
	want := `{"later":true,"since":1,"iso":"2026-11-22T09:30:00.000Z","ms":1795339800000,"hours":49.5,"kind":"object","raw":"2026-11-22T09:30:00.000Z"}`
	if result.String() != want {
		t.Fatalf("got  %s\nwant %s", result.String(), want)
	}
}
