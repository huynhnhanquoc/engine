package engine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine"
	"github.com/huynhnhanquoc/engine/core/value"
)

func file(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "application.work")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	e, err := engine.Load(file(t, `import { application } from "application";
import { website } from "website";
const web = website().guard((context) => context.next()).listen(443);
return application({ memory: "2gb" }).website(web).run();`))
	if err != nil {
		t.Fatal(err)
	}
	runWord, _ := value.WordsOf(e.Application()).Word("run")
	if r := runWord(e.Application(), nil, nil); !r.IsInvalid() || !strings.Contains(r.Error().Error(), "read only now") {
		t.Errorf("a word written on the application after Load is not refused: the blueprint is not frozen: %v", r.Error())
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := engine.Load(filepath.Join(t.TempDir(), "application.work")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no file: %v", err)
	}
	for _, c := range []struct{ name, source, want string }{
		{"syntax", "import { application } from \"application\";\nreturn application(;", "application.work:2:"},
		{"an unknown library", "import { website } from \"kitwork/host\";\nreturn 1;", "kitwork/host"},
		{"a run error", "import { application } from \"application\";\nreturn application().nothing();", "nothing"},
		{"not the application", "return 5;", "must return the application, got number"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := engine.Load(file(t, c.source)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	header := `import { application } from "application";
import { website } from "website";
import { database } from "database";
import { schedule } from "schedule";
import { command } from "command";
const app = application();
`
	for _, c := range []struct{ name, source, want string }{
		{"check", "return app.website(website().guard((context) => context.next()).listen(443)).check();", ""},
		{"check all modules", `return app
  .website(website().listen(443))
  .database(database({ port: 5445, password: "secret" }).open(".database"))
  .schedule(schedule().run(".schedules"))
  .command(command("kitcli").execute({ ping: (c) => 1 }))
  .check();`, ""},
		{"check without a door", "return app.check();", ""},
		{"run without a door", "return app.run();", ""},
		{"website not closed", "return app.website(website().guard((context) => context.next())).check();",
			"application.website: end the statement with .listen(443, 80)"},
		{"database not closed", "return app.database(database({ port: 5445, password: \"secret\" })).check();",
			`application.database: set the folder with .open(".database")`},
		{"schedule not closed", "return app.schedule(schedule()).check();",
			`application.schedule: set the folders with .run(".schedules")`},
		{"command not closed", "return app.command(command(\"kitcli\")).check();",
			`application.command: set the commands with .execute({ … })`},
		{"a wrong value", "return app.website(website().concurrency(0).listen(443)).check();", "website.concurrency takes a whole number"},
		{"no run nor check", "return app;", "end with return app.run(), or return app.check()"},
		{"run and check", "return app.run().check();", "not both"},
		{"run with an argument", "return app.run(5);", "application.run() takes no argument"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := engine.Run(file(t, header+c.source))
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
}
