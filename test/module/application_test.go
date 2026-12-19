package module_test

import (
	"context"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/application"
)

func TestApplicationWords(t *testing.T) {
	for _, body := range []string{
		"app.memory(\"2gb\").timezone(\"Asia/Ho_Chi_Minh\");\nreturn app;",
		"return app.timezone(\"UTC\").memory(\"512kb\");",
		"app.memory(\"64mb\");\napp.memory(\"2gb\");\napp.timezone(\"UTC\");\napp.timezone(\"Europe/Paris\");\nreturn app;",
		"return application().website(website().listen(443)).memory(\"1gb\").timezone(\"Asia/Tokyo\").run();",
		`const web = website().routes("apps/shop").listen(8080);
const db = database({ port: 5445, password: "secret" }).open(".database");
const cron = schedule().run(".schedules");
const cli = command("kitcli").execute({ ping: (c) => 1 });
return application({ memory: "2gb", timezone: "Asia/Ho_Chi_Minh" }).website(web).database(db).schedule(cron).command(cli).check();`,
		`return application({
  memory: "1gb",
  timezone: "UTC",
  website: website().listen(8080),
  database: database().open(".database"),
}).check();`,
	} {
		result, err := run(t, body)
		if _, ok := value.As[application.Application](result); err != nil || !ok {
			t.Errorf("%q: got %s, %v", body, result.Typeof(), err)
		}
	}
}

func TestApplicationWrongTypes(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`app.memory(2048);`, `application.memory takes a string, got number`},
		{`app.memory();`, `application.memory takes 1 argument, got 0`},
		{`app.timezone(7);`, `application.timezone takes a string, got number`},
		{`app.timezone();`, `application.timezone takes 1 argument, got 0`},
		{`app.website(123);`, `application.website takes website, got number`},
		{`app.website(null);`, `application.website takes website, got object`},
		{`app.website(database());`, `application.website takes website, got database`},
		{`app.database(website());`, `application.database takes database, got website`},
		{`app.run(5);`, `application.run() takes no argument`},
	} {
		if _, err := run(t, c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}

func TestApplicationStartChecksValues(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`return app.memory("2GB").check();`, `application.memory: "2GB" is not a size: write "512kb", "64mb" or "2gb"`},
		{`return app.memory("2 gb").check();`, `application.memory: "2 gb" is not a size`},
		{`return app.timezone("Saigon").check();`, `application.timezone: "Saigon" is no time zone: write one like "Asia/Ho_Chi_Minh"`},
		{`return app.timezone("Local").check();`, `application.timezone: "Local" is no time zone`},
		{`return app.timezone("").check();`, `application.timezone: "" is no time zone`},
	} {
		result, err := run(t, c.body)
		if err != nil {
			t.Fatalf("%s: unexpected load error: %v", c.body, err)
		}
		result.FreezeShared()
		app, _ := value.As[application.Application](result)
		if err := engine.Serve(context.Background(), app, ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}
