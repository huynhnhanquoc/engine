package module_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	result := vm.New().Libraries(testLibraries).Run(file)
	if result.IsInvalid() {
		return result, result.Error()
	}
	return result, nil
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
		{`website({ port: 80 });`, `website has no key "port": the addresses go to .listen(443, 80)`},
		{`website({ listen: 443 });`, `website has no key "listen": the addresses go to .listen(443, 80)`},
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
		{`.certificates(5)`, `website.certificates takes the folder of the TLS certificates, like ".certificates", got number`},
		{`.certificates("")`, `website.certificates takes the folder of the TLS certificates, like ".certificates", got string`},
		{`.concurrency(0)`, `website.concurrency takes a whole number from 1 to 1000000, got 0`},
		{`.concurrency(1.5)`, `website.concurrency takes`},
		{`.concurrency("16")`, `website.concurrency takes the most requests a site runs at once, a whole number like 16, got string`},
		{`.concurrency(2000000)`, `website.concurrency takes`},
		{`.memory("64MB")`, `website.memory: "64MB" is not a size: write "512kb", "64mb" or "2gb", or a function (context) => size`},
		{`.memory(64)`, `website.memory: a size is a string like "512kb", "64mb" or "2gb", got number`},
		{`.energy(-1)`, `website.energy takes a whole number of instructions like 10000000`},
		{`.warm("yes")`, `website.warm takes true, false, or a function (context) => boolean, got string`},
		{`.ssl(true)`, `website.ssl takes a function (context) => boolean, got boolean`},
		{`.guard((context) => 1, 5)`, `website.guard[1] takes a function, (context) => …, got number`},
		{`.routes("")`, `website.routes: the folder of the site`},
		{`.routes("../shop")`, `website.routes: "../shop" is not a folder below the folder of application.work`},
		{`.routes("apps/../shop")`, `website.routes: "apps/../shop" is not a folder below`},
		{`.routes("./apps/shop")`, `website.routes: "./apps/shop" is not a folder below`},
		{`.routes("apps/shop/")`, `website.routes: "apps/shop/" is not a folder below`},
		{`.routes(".")`, `website.routes: "." is not a folder below`},
		{`.routes("/apps/shop")`, `website.routes: "/apps/shop" is not a folder below`},
		{`.success("x")`, `website.success[0] takes a function, (context) => …, got string`},
		{`.error(1)`, `website.error[0] takes a function, (context) => …, got number`},
		{`.finally(true)`, `website.finally[0] takes a function, (context) => …, got boolean`},
		{`.concurrency("x").warm("y")`, `website.concurrency takes`},
	} {
		if _, err := run(t, "return website()"+c.chain+";"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.chain, err, c.want)
		}
	}
	for _, c := range []struct{ body, want string }{
		{`web.listen("127.0.0.1:8080", 70000);`, `website.listen[1]: port 70000 is not an integer from 1 to 65535`},
		{`web.port("shop.vn");`, `website.listen[0]: "shop.vn" is not an address`},
	} {
		if _, err := run(t, "const web = website();\n"+c.body+"\nreturn web;"); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}
