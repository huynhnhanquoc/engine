package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/huynhnhanquoc/engine"
)

// Boot là biên dịch và chạy một application.work thật (dời từ test/runtime/bench_test.go, 19/12/2026: test/runtime thử
// máy, không kéo các module theo).

const bootSource = `import { application } from "application";
import { website } from "website";
import { database } from "database";

const seen = {};
const https = (context) => context.request.secure ? context.next() : context.redirect("https://" + context.request.hostname);

const web = website({ certificates: ".certificates", concurrency: 16 })
  .guard(https)
  .guard((context) => { seen[context.request.ip] = true; return context.next(); })
  .routes((context) => ` + "`apps/${context.request.tenant.identity}/${context.request.hostname}`" + `)
  .memory((context) => context.request.tenant.memory ?? "64mb")
  .energy(10000000)
  .listen(443, 80);

const db = database({ port: "127.0.0.1:5445", password: "secret", timeout: "10s" }).open(".database");

return application({ memory: "2gb", timezone: "Asia/Ho_Chi_Minh" })
  .website(web)
  .database(db)
  .run();
`

func BenchmarkBoot(b *testing.B) {
	file := filepath.Join(b.TempDir(), "application.work")
	if err := os.WriteFile(file, []byte(bootSource), 0o644); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := engine.Load(file); err != nil {
			b.Fatal(err)
		}
	}
}
