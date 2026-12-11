package host_test

import (
	"os"
	"path/filepath"
	"testing"
)

// Cột timestamp của KitDB đọc ra một thời điểm, như Date(…) cho (10/12/2026; trước là số mili giây): so được với nhau
// và với Date(…) (engine3 chưa nhận new), có toISOString và getTime, typeof là "object", JSON viết chữ ISO.
const timestampPage = `import { router } from "router";
import { db } from "app/core/shop.work";

const route = router();

route.get((context) => {
  const orders = db.where((orders) => orders.status === "moi").descending((orders) => orders.createdAt).list(2);
  const first = orders[0].createdAt;
  return context.json({
    later: first > orders[1].createdAt,
    since: orders.filter((o) => o.createdAt > Date("2026-11-21T00:00:00.000Z")).length,
    iso: first.toISOString(),
    ms: first.getTime(),
    kind: typeof first,
    raw: first,
  });
});

return route;
`

func TestTimestampIsATime(t *testing.T) {
	folder := blueprintFolder(t)
	page := filepath.Join(folder, "apps", "03dt", "shop.vn", "thoi-gian")
	if err := os.MkdirAll(page, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(page, "router.work"), []byte(timestampPage), 0o644); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(folder, "application.work"))
	if err != nil {
		t.Fatal(err)
	}
	w, _, log := door(t, folder, string(source))
	rec := serve(w, "https://shop.vn/thoi-gian", "User-Agent", "k6")
	want := `{"later":true,"since":1,"iso":"2026-11-22T09:30:00.000Z","ms":1795339800000,"kind":"object","raw":"2026-11-22T09:30:00.000Z"}`
	if rec.Code != 200 || rec.Body.String() != want {
		t.Errorf("%d %s\nwant    %s\nlog %s", rec.Code, rec.Body.String(), want, log.String())
	}
}
