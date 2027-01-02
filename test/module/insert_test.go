package module_test

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// send là một POST tới url với Host host: mã và thân.
func send(t *testing.T, url, host, contentType, body string) (int, string) {
	t.Helper()
	r, err := http.NewRequest("POST", url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = host
	r.Header.Set("Content-Type", contentType)
	response, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(text)
}

// Một trang nhận JSON hay form rồi ghi vào database của tenant của nó: GET sau đó thấy dòng mới, tenant khác thì không;
// dữ liệu sai là lỗi trang ấy trả lời được, không ghi gì; một chữ SQL là một cái tên.
func TestARouteWritesTheDatabaseOfItsTenant(t *testing.T) {
	dir := t.TempDir()
	makeDatabase(t, filepath.Join(dir, "apps", "quan"), `INSERT INTO products VALUES (1, 'Đen', 25000)`)
	makeDatabase(t, filepath.Join(dir, "apps", "tiem"))
	list := `route.get((context) => context.text(db.list().map((p) => p.id + " " + p.name).join(", ")));`
	json := `route.post((context) => {
  const { name, price } = context.request.json();
  const { value, error } = safe(() => db.insert(({ products }) => ({ name, price })));
  return error ? context.status(400).text(error.code + " " + error.message) : context.status(201).json(value);
});`
	writeFiles(t, dir, map[string]string{
		"apps/quan/_shared/tables.work": tables,
		"apps/quan/a.vn/router.work":    reading("../_shared/tables.work", list, json),
		"apps/quan/form.vn/router.work": reading("../_shared/tables.work", list, `route.post((context) => {
  db.insert(({ products }) => ({ name: context.request.form("name"), price: Number(context.request.form("price")) }));
  return context.redirect("/");
});`),
		"apps/quan/load.vn/router.work": reading("../_shared/tables.work", `const first = db.insert(({ products }) => ({ name: "lúc nạp", price: 1 }));`, list),
		"apps/tiem/_shared/tables.work": tables,
		"apps/tiem/c.vn/router.work":    reading("../_shared/tables.work", list, json),
	})
	base, library := startIn(t, dir, `const web = website()
  .routes((context) => "apps/" + (context.request.hostname === "c.vn" ? "tiem/" : "quan/") + context.request.hostname)`+recording+`
web.listen("127.0.0.1:PORT");
return web;`)
	for _, c := range []struct {
		host, body string
		status     int
		want       string
	}{
		{"a.vn", `{"name":"Nâu","price":30000,"role":"admin","id":77}`, 201, `{"id":2,"name":"Nâu","price":30000}`}, // role, id người gửi thêm không tới được database
		{"a.vn", `{"name":"x'); DROP TABLE products; --","price":1}`, 201, `{"id":3,"name":"x'); DROP TABLE products; --","price":1}`},
		{"a.vn", `{"name":"thiếu giá"}`, 400, `INVALID_INPUT the row for products is not valid: price: needs a value`},
		{"a.vn", `{"name":["a"],"price":"5"}`, 400, `INVALID_INPUT the row for products is not valid: name: takes a string, got an array; price: takes a number: write Number(…), got a string`},
		{"c.vn", `{"name":"Áo","price":1}`, 201, `{"id":1,"name":"Áo","price":1}`},
	} {
		if status, body := send(t, base+"/", c.host, "application/json", c.body); status != c.status || body != c.want {
			t.Errorf("%s %s: got %d %q, want %d %q", c.host, c.body, status, body, c.status, c.want)
		}
	}
	library.waitLines(t, 5)
	if status, body := send(t, base+"/", "form.vn", "application/x-www-form-urlencoded", "name=B%E1%BA%A1c+x%E1%BB%89u&price=35000&id=9"); status != 200 && status != 303 && status != 302 {
		t.Errorf("the form: got %d %q", status, body)
	}
	if _, body, _ := fetch(t, "GET", base+"/", "a.vn"); body != "1 Đen, 2 Nâu, 3 x'); DROP TABLE products; --, 4 Bạc xỉu" {
		t.Errorf("the rows of quan: %q", body)
	}
	if _, body, _ := fetch(t, "GET", base+"/", "c.vn"); body != "1 Áo" {
		t.Errorf("the rows of tiem: %q", body)
	}
	for range 2 { // ở cấp file thì từ chối: nếu không, mỗi lần nạp lại file là thêm một dòng
		if status, _, _ := fetch(t, "GET", base+"/", "load.vn"); status != 500 {
			t.Errorf("an insert when the file loads: got %d, want 500", status)
		}
	}
	if _, body, _ := fetch(t, "GET", base+"/", "a.vn"); strings.Contains(body, "lúc nạp") {
		t.Errorf("the insert of a file that loads was made: %q", body)
	}
}
