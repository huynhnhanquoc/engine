package module_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/huynhnhanquoc/engine"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/module/application"
	"github.com/huynhnhanquoc/engine/module/command"
	"github.com/huynhnhanquoc/engine/module/database"
	"github.com/huynhnhanquoc/engine/module/schedule"
	"github.com/huynhnhanquoc/engine/module/website"
)

var testLibraries = map[string]value.Value{
	"application": value.Struct(&application.Library{}),
	"website":     value.Struct(&website.Library{}),
	"database":    value.Struct(&database.Library{}),
	"schedule":    value.Struct(&schedule.Library{}),
	"command":     value.Struct(&command.Library{}),
}

// run chạy body sau 6 dòng import + const app = application(): dòng đầu của body là dòng 7.
func run(t *testing.T, body string) (value.Value, error) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "application.work")
	header := `import { application } from "application";
import { website } from "website";
import { database } from "database";
import { schedule } from "schedule";
import { command } from "command";
const app = application();
`
	if err := os.WriteFile(file, []byte(header+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return vm.Read(file).Libraries(testLibraries).Run()
}

func TestWebsiteWords(t *testing.T) {
	for name, body := range map[string]string{
		"chained": `const web = website()
  .certificates(".certificates")
  .concurrency(16)
  .memory("64mb")
  .memory((context) => "32mb")
  .energy(10000000)
  .energy((context) => 5000)
  .warm(true)
  .warm((context) => context.site.hostname === "shop.vn")
  .ssl((context) => true)
  .guard((context) => context.next(), (context) => context.next())
  .guard((context) => context.next())
  .routes("apps/shop")
  .routes((context) => "apps/shop")
  .success((context) => 1)
  .error((context) => 1)
  .finally((context) => 1)
  .listen(443, ":80", "127.0.0.1:8080");
return app.website(web);`,
		"an object": `const web = website({
  certificates: ".certificates",
  concurrency: 16,
  memory: "64mb",
  energy: 1000,
  warm: false,
  ssl: (context) => true,
  guard: [(context) => context.next(), (context) => context.next()],
  routes: "apps/shop",
  success: (context) => 1,
  error: (context) => 1,
  finally: (context) => 1,
}).port(8080);
return app.website(web);`,
	} {
		result, err := run(t, body)
		if _, ok := value.As[application.Application](result); err != nil || !ok {
			t.Errorf("%s: got %s, %v", name, result.Typeof(), err)
		}
	}
}

func TestWebsiteSettingsAreItsWords(t *testing.T) {
	var settings []string
	for _, name := range strings.Split(value.WordsOf(&website.Website{}).Names(), ", ") {
		if name == "listen" || name == "port" {
			continue
		}
		settings = append(settings, name)
		sample, found := websiteSamples[name]
		if !found {
			t.Errorf("website.%s has no sample in shared_test.go: add one", name)
			continue
		}
		if _, err := run(t, "return website({ "+name+": "+sample+" });"); err != nil {
			t.Errorf("website({ %s: %s }): %v", name, sample, err)
		}
	}
	_, err := run(t, "return website({ nothing: 1 });")
	if want := `website has no key "nothing": ` + strings.Join(settings, ", "); err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestWebsiteWrongNames(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`return website({ concurency: 16 });`, `7:8: website has no key "concurency": certificates, concurrency,`},
		{`website({ port: 80 });`, `website has no key "port": port is set by calling .port(…)`},
		{`website({ listen: 443 });`, `website has no key "listen": listen is set by calling .listen(…)`},
		{`website(443);`, `website(…) takes website() or website({ … })`},
		{`website(1, 2);`, `website(…) takes website() or website({ … })`},
		{`website().nothing(1);`, `website has no word "nothing"`},
	} {
		if _, err := run(t, c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}

func TestRunChecksValues(t *testing.T) {
	for _, c := range []struct{ chain, want string }{
		{`.certificates(5)`, `application.website.certificates: the folder of the TLS certificates, like ".certificates", got number`},
		{`.certificates("")`, `application.website.certificates: the folder of the TLS certificates, like ".certificates", got string`},
		{`.concurrency(0)`, `application.website.concurrency: the most requests a site runs at once, a whole number like 16, got number`},
		{`.concurrency(1.5)`, `application.website.concurrency:`},
		{`.concurrency("16")`, `application.website.concurrency: the most requests a site runs at once, a whole number like 16, got string`},
		{`.concurrency(2000000)`, `application.website.concurrency:`},
		{`.memory("64MB")`, `application.website.memory: "64MB" is not a size: write "512kb", "64mb" or "2gb", or a function (context) => size`},
		{`.memory(64)`, `application.website.memory: a size is a string like "512kb", "64mb" or "2gb", got number`},
		{`.energy(-1)`, `application.website.energy: a whole number of instructions like 10000000`},
		{`.warm("yes")`, `application.website.warm: true, false, or a function (context) => boolean, got string`},
		{`.ssl(true)`, `application.website.ssl: a function (context) => boolean, got boolean`},
		{`.guard((context) => 1, 5)`, `application.website.guard[1]: a function (context) => …, got number`},
		{`.routes("")`, `application.website.routes: the folder of the site`},
		{`.routes("../shop")`, `application.website.routes: "../shop" is not a folder below the folder of application.work`},
		{`.routes("apps/../shop")`, `application.website.routes: "apps/../shop" is not a folder below`},
		{`.routes("./apps/shop")`, `application.website.routes: "./apps/shop" is not a folder below`},
		{`.routes("apps/shop/")`, `application.website.routes: "apps/shop/" is not a folder below`},
		{`.routes(".")`, `application.website.routes: "." is not a folder below`},
		{`.routes("/apps/shop")`, `application.website.routes: "/apps/shop" is not a folder below`},
		{`.success("x")`, `application.website.success[0]: a function (context) => …, got string`},
		{`.error(1)`, `application.website.error[0]: a function (context) => …, got number`},
		{`.finally(true)`, `application.website.finally[0]: a function (context) => …, got boolean`},
		{`.concurrency("x").warm("y")`, `application.website.concurrency:`},
	} {
		app, _, port := load(t, "const web = website()"+c.chain+`;
web.listen("127.0.0.1:PORT");
return web;`)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := engine.Serve(ctx, app, "")
		cancel()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.chain, err, c.want)
		}
		if conn, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			conn.Close()
			t.Errorf("%s: a port is open after Run refused the website", c.chain)
		}
	}
	for _, c := range []struct{ body, want string }{
		{`web.listen("127.0.0.1:PORT", 70000);`, `application.website.listen[1]: port 70000 is not an integer from 1 to 65535`},
		{`web.port("shop.vn");`, `application.website.listen[0]: "shop.vn" is not an address`},
	} {
		app, _, _ := load(t, "const web = website();\n"+c.body+"\nreturn web;")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := engine.Serve(ctx, app, "")
		cancel()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}
