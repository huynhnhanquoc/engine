package module_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/application"
	"github.com/huynhnhanquoc/engine/module/website"
)

var websiteSamples = map[string]string{
	"certificates": `".certificates"`, "concurrency": "16", "memory": `"64mb"`, "energy": "1000", "warm": "true",
	"ssl": "(c) => true", "guard": "(c) => c.next()", "routes": `"apps/shop"`, "success": "(c) => 1", "error": "(c) => 1",
	"finally": "(c) => 1", "listen": "8080", "port": "8080",
}

var applicationSamples = map[string]string{
	"memory":   `"1gb"`,
	"timezone": `"UTC"`,
	"website":  "web",
	"database": "db",
	"schedule": "cron",
	"command":  "cli",
	"run":      "",
	"check":    "",
}

func wordsOf(receiver any) []string {
	words := strings.Split(value.WordsOf(receiver).Names(), ", ")
	sort.Strings(words)
	return words
}

func TestALoadedBlueprintTakesNoWord(t *testing.T) {
	type call struct{ path, want string }
	var calls []call
	var branches strings.Builder
	for _, door := range []struct {
		variable, prefix string
		words            []string
		samples          map[string]string
		want             string
	}{
		{"web", "/website/", wordsOf(&website.Website{}), websiteSamples, "website is read only now: it was handed to its parent, or its file finished loading"},
		{"app", "/application/", wordsOf(&application.Application{}), applicationSamples, "application is read only now: it was handed to its parent, or its file finished loading"},
	} {
		for _, word := range door.words {
			sample, found := door.samples[word]
			if !found {
				t.Errorf("%s.%s has no sample in this test: add one", door.variable, word)
				continue
			}
			for i, argument := range []string{sample, "null"} {
				path := door.prefix + word + "/" + []string{"right", "wrong"}[i]
				branches.WriteString("    if (path === \"" + path + "\") {\n      return " + door.variable + "." + word + "(" + argument + ");\n    }\n")
				calls = append(calls, call{path, door.want})
			}
		}
	}
	base, library := start(t, "const db = database();\nconst cron = schedule();\nconst cli = command();\n"+
		"const web = website()\n  .guard((context) => {\n    const { path } = context.request;\n"+
		branches.String()+"    return context.next();\n  })\n"+
		"  .error((context) => record(context.response.status, context.response.error.message))\n"+
		"  .listen(\"127.0.0.1:PORT\");\n"+
		"app.website(web);\nkeep(app);\nreturn web;")
	for _, c := range calls {
		status, _, _ := get(t, base, c.path, "")
		line := library.waitLines(t, 1)[0]
		if status != 500 || !strings.HasPrefix(line, "500 ") || !strings.Contains(line, c.want) {
			t.Errorf("%s: got %d, recorded %q; want 500 and %q", c.path, status, line, c.want)
		}
	}
	if len(calls) < 2*(len(websiteSamples)+len(applicationSamples)) {
		t.Errorf("%d words called, want every word of website and application", len(calls))
	}
}

func TestALoadedWebsiteFreezesWhatItsGuardsHold(t *testing.T) {
	base, library := start(t, `let hits = 0;
const web = website()
  .guard((context) => {
    hits = hits + 1;
    return context.next();
  })
  .error((context) => record(context.response.error.message))
  .listen("127.0.0.1:PORT");
return web;`)
	if status, _, _ := get(t, base, "/", ""); status != 500 {
		t.Errorf("a guard that writes a variable of the file answered %d, want 500", status)
	}
	if line := library.waitLines(t, 1)[0]; !strings.Contains(line, "cannot assign to a variable this function holds") {
		t.Errorf("recorded %q, want the error of a shared variable", line)
	}
}
