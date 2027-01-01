package vm_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// import { vat } from "./price.work" (01/01/2027, core/vm/files.go): file được import chạy một lần, trước thân của file
// import nó, và đưa ra các export const của nó, đã đóng băng.

// folder viết các file vào một thư mục tạm và trả thư mục ấy.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Trace ghi lại thứ tự các file chạy.
type Trace struct{ seen []string }

func (l *Trace) Mark(arguments ...value.Value) value.Value {
	l.seen = append(l.seen, arguments[0].String())
	return value.Value{}
}

const price = "const rate = 1.1;\nexport const vat = (n) => n * rate;\nexport function half(n) { return n / 2; }\nexport const { a, b: [c] } = { a: 1, b: [2] };\nexport const list = [1, 2];"

func TestImportFile(t *testing.T) {
	for source, want := range map[string]string{
		`import { half } from "./price.work"; return half(8);`:                                                      "4",
		`import { half as h, list } from "./price.work"; return h(list[1]);`:                                        "1",
		`import * as price from "./price.work"; return [price.half(2), price.nothing];`:                             "[1,null]",
		`import * as price from "./price.work"; return Object.keys(price);`:                                         `["vat","half","a","c","list"]`,
		`import { a, c } from "./price.work"; return [a, c];`:                                                       "[1,2]",
		`import "./price.work"; return 1;`:                                                                          "1",
		`import "./empty.work"; return 1;`:                                                                          "1",
		`import { far } from "./deep/far.work"; return far;`:                                                        "9",
		`import { far } from "./deep/../deep/far.work"; return far;`:                                                "9",
		`import { half } from "./price.work"; import { hello } from "greet"; return hello() + half(2);`:             `"hi from a struct1"`,
		`import { hi } from "./greeting.work"; return hi;`:                                                          `"hi from a struct"`,
		`import { list } from "./price.work"; import { list as again } from "./price.work"; return list === again;`: "true",
		`import { list } from "./price.work"; import { same } from "./deep/far.work"; return same === list;`:        "true",
		`import { list } from "./price.work"; const { length } = list; return [...list, length].map((n) => n * 2);`: "[2,4,4]",
	} {
		head, shown, _ := strings.Cut(source, "return ")
		shown = head + "return JSON.stringify(" + strings.TrimSuffix(shown, ";") + ");"
		dir := folder(t, map[string]string{"main.work": shown, "price.work": price, "empty.work": "const a = 1;",
			"deep/far.work": `import { list } from "../price.work"; export const same = list; export const far = 9;`,
			"greeting.work": `import { hello } from "greet"; export const hi = hello();`})
		result := vm.New().Library("greet", value.Struct(&Greet{})).Run(filepath.Join(dir, "main.work"))
		if result.IsInvalid() || result.String() != want {
			t.Errorf("%s: got %q %q, want %q", source, result.String(), failed(result), want)
		}
	}
}

// Mỗi file chạy một lần dù nhiều file import nó, và chạy trước thân của file import nó, theo thứ tự các câu import.
func TestImportedFileRunsOnceAndFirst(t *testing.T) {
	trace := &Trace{}
	mark := "import { mark } from \"trace\";\n"
	dir := folder(t, map[string]string{
		"main.work": mark + "mark(\"main\");\nimport \"./left.work\";\nimport \"./right.work\";\nimport \"./base.work\";\nreturn 1;",
		"left.work": mark + "import \"./base.work\";\nmark(\"left\");", "right.work": mark + "import \"./base.work\";\nmark(\"right\");",
		"base.work": mark + "mark(\"base\");",
	})
	if result := vm.New().Library("trace", value.Struct(trace)).Run(filepath.Join(dir, "main.work")); result.IsInvalid() {
		t.Fatal(failed(result))
	}
	if got := strings.Join(trace.seen, " "); got != "base left right main" {
		t.Errorf("the files ran in the order %q", got)
	}
}

// Thứ một file đưa ra chỉ đọc, ngay khi file import nó còn đang chạy; hàm của nó gọi được ở mọi lượt sau.
func TestImportedValuesAreReadOnly(t *testing.T) {
	files := map[string]string{"shared.work": "export const list = [1];\nexport const o = { a: 1 };\nlet n = 0;\nexport const next = () => { n += 1; return n; };\nexport const count = () => n + list.length;"}
	for source, want := range map[string]string{
		`import { list } from "./shared.work"; list.push(2);`:    "main.work:1:44: cannot change the array: it is shared by every run",
		`import { o } from "./shared.work"; o.a = 2;`:            `main.work:1:38: cannot write property "a": the object is shared by every run`,
		`import * as shared from "./shared.work"; shared.o = 2;`: `main.work:1:49: cannot write property "o": the object is shared by every run`,
		`import { next } from "./shared.work"; next();`:          "shared.work:4:31: cannot assign to a variable this function holds: every run shares it",
		`import { list } from "./shared.work"; list = [];`:       "main.work:1:39: cannot assign to list: it is",
		`import { list } from "./shared.work"; const list = [];`: "list is declared twice: first imported at 1:10",
	} {
		files["main.work"] = source
		dir := folder(t, files)
		if got := strings.ReplaceAll(failed(vm.New().Run(filepath.Join(dir, "main.work"))), dir+string(filepath.Separator), ""); !strings.Contains(got, want) {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
	files["main.work"] = `import { count } from "./shared.work"; return () => count() + 1;`
	handler := vm.New().Run(filepath.Join(folder(t, files), "main.work"))
	for range 2 {
		m := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
		if got := m.Call(handler); got.Number() != 2 {
			t.Errorf("a later run: got %v %q", got, failed(got))
		}
		m.Release()
	}
}

// Mỗi câu import sai nói chỗ của nó và cách viết đúng; lỗi bên trong file được import mang tên và dòng của file ấy.
func TestImportFileRefused(t *testing.T) {
	files := map[string]string{
		"price.work": price, "empty.work": "const a = 1;", "data.json": "{}", "folder.work/x": "",
		"broken.work": "export const a = 1;\nexport const b = ;", "stops.work": "const o = null;\nexport const a = o.x;",
		"returns.work": "return 1;", "lets.work": "export let a = 1;",
		"one.work": `import { b } from "./two.work"; export const a = b;`, "two.work": `import { a } from "./one.work"; export const b = a;`,
		"back.work": `import { x } from "./main.work"; export const a = x;`, "self.work": `import { a } from "./self.work"; export const a = 1;`,
		"wrong.work": `import { nothing } from "./price.work"; export const a = 1;`,
	}
	for _, c := range []struct {
		source, want string
		runs         bool // lỗi lúc chạy, không phải lúc biên dịch
	}{
		{`import { a } from "./nothing.work";`, `main.work:1:1: import "./nothing.work": there is no such file`, false},
		{"\n" + `  import { a } from "./nothing.work";`, `main.work:2:3: import "./nothing.work": there is no such file`, false},
		{`import { a } from "./price";`, `main.work:1:1: import "./price": write the whole name of the file: "./price.work"`, false},
		{`import { a } from "price.work";`, `main.work:1:1: import "price.work": a file is named from the folder of this one: ./price.work, ../lib/price.work`, false},
		{`import { a } from "/price.work";`, `main.work:1:1: import "/price.work": a file is named from the folder of this one: ./price.work, ../lib/price.work`, false},
		{`import { a } from "/price";`, `main.work:1:1: import "/price": a file is named from the folder of this one: ./price.work, ../lib/price.work`, false},
		{`import { a } from ".\\price.work";`, `main.work:1:1: import ".\\price.work": a path is written with /`, false},
		{`import { a } from "./data.json";`, `main.work:1:1: import "./data.json": only a .work file can be imported`, false},
		{`import { a } from "../price.work";`, `main.work:1:1: import "../price.work": that is outside the folder this code may read`, false},
		{`import { a } from "./x/../../price.work";`, `main.work:1:1: import "./x/../../price.work": that is outside the folder this code may read`, false},
		{`import { a } from "./folder.work";`, `main.work:1:1: import "./folder.work": the file cannot be read: `, false},
		{`import { toString } from "./price.work";`, `main.work:1:10: import { toString } from "./price.work": that file does not export toString, only vat, half, a, c, list`, false},
		{`import { rate } from "./price.work";`, `main.work:1:10: import { rate } from "./price.work": that file does not export rate, only `, false},
		{`import { a } from "./empty.work";`, `main.work:1:10: import { a } from "./empty.work": that file exports nothing: write export const a = … in it`, false},
		{`import price from "./price.work";`, `main.work:1:8: import price from "./price.work": a file has no default: write import { name } from … or import * as name from …`, false},
		{`import { a } from "./broken.work";`, `broken.work:2:18: expected a value, found ";"`, false},
		{`import { a } from "./stops.work";`, `stops.work:2:20: `, true},
		{`import { a } from "./returns.work";`, `returns.work:1:1: a file another file imports returns nothing: write export const x = …`, false},
		{`import { a } from "./lets.work";`, `lets.work:1:1: export is written before a const or a function: export const x = …`, false},
		{`import { a } from "./wrong.work";`, `wrong.work:1:10: import { nothing } from "./price.work": that file does not export nothing, only `, false},
		{`import { a } from "./one.work";`, `two.work:1:1: import "./one.work": the files import each other: one.work → two.work → one.work`, false},
		{`import { a } from "./back.work";`, `back.work:1:1: import "./main.work": the files import each other: main.work → back.work → main.work`, false},
		{`import { a } from "./self.work";`, `self.work:1:1: import "./self.work": the files import each other: self.work → self.work`, false},
		{`import "./price.work"; import { a } from "website";`, `main.work:1:33: import { a } from "website": there is no library "website": "greet"`, false},
		{`export const a = 1;`, `main.work:1:14: this file exports nothing: it is the program, it returns its blueprint`, false},
	} {
		files["main.work"] = c.source
		dir := folder(t, files)
		v := vm.New().Library("greet", value.Struct(&Greet{})).Run(filepath.Join(dir, "main.work"))
		refused := (*syntax.Error)(nil)
		got := strings.ReplaceAll(failed(v), dir+string(filepath.Separator), "")
		if !strings.HasPrefix(got, c.want) || strings.Contains(got, dir) || errors.As(v.Error(), &refused) == c.runs {
			t.Errorf("%s:\n got %q\nwant %q", c.source, got, c.want)
		}
	}
	if got := failed(vm.New().Eval(`import { a } from "./price.work";`)); got != `eval:1:1: import "./price.work": this code is not a file: it has no folder to look in` {
		t.Errorf("Eval: got %q", got)
	}
}

// Root nới thư mục import được lên gốc của site, không xa hơn; một liên kết trỏ ra ngoài không mở được.
func TestImportRoot(t *testing.T) {
	dir := folder(t, map[string]string{"secret.work": "export const a = 1;", "site/lib/price.work": price,
		"site/shop/cart/main.work": `import { half } from "../../lib/price.work"; return half(4);`,
		"site/shop/cart/out.work":  `import { a } from "../../../secret.work"; return a;`,
		"site/con/main.work":       `import { half } from "./price.work"; return half(6);`, "site/con/price.work": price,
		"site/linked.work": `import { a } from "./link/secret.work"; return a;`, "away/secret.work": "export const a = 1;"})
	root := filepath.Join(dir, "site")
	main := filepath.Join(root, "shop", "cart", "main.work")
	if v := vm.New().Root(root).Run(main); v.Number() != 2 {
		t.Errorf("inside the root: got %v %q", v, failed(v))
	}
	con := vm.New().Root(root).Run(filepath.Join(root, "con", "main.work"))
	if windows := !filepath.IsLocal("con"); windows { // CON là một thiết bị: file trong thư mục ấy chạy được, không import được
		if got := failed(con); !strings.HasSuffix(got, "give the folder or the file another name") {
			t.Errorf("a folder named con: got %q", got)
		}
	} else if con.Number() != 3 {
		t.Errorf("a folder named con: got %v %q", con, failed(con))
	}
	if got := failed(vm.New().Run(main)); !strings.HasSuffix(got, "outside the folder this code may read") {
		t.Errorf("without Root: got %q", got)
	}
	if got := failed(vm.New().Root(root).Run(filepath.Join(root, "shop", "cart", "out.work"))); !strings.HasSuffix(got, "outside the folder this code may read") {
		t.Errorf("out of the root: got %q", got)
	}
	if got := failed(vm.New().Root(root).Run(filepath.Join(dir, "secret.work"))); !strings.Contains(got, "is outside its root") {
		t.Errorf("a file out of its root: got %q", got)
	}
	if err := os.Symlink(filepath.Join(dir, "away"), filepath.Join(root, "link")); err != nil { // Windows không cấp quyền: một junction
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "link"), filepath.Join(dir, "away")).CombinedOutput(); err != nil {
			t.Fatalf("no link here: %v %s", err, out)
		}
	}
	if _, err := os.ReadFile(filepath.Join(root, "link", "secret.work")); err != nil { // liên kết có thật
		t.Fatal(err)
	}
	if got := failed(vm.New().Root(root).Run(filepath.Join(root, "linked.work"))); !strings.Contains(got, "the file cannot be read") {
		t.Errorf("a link out of the root: got %q", got)
	}
}

// Trần lệnh là của cả lượt nạp: chia việc ra nhiều file không có thêm.
func TestImportedFilesShareTheCeiling(t *testing.T) {
	work := "let n = 0; for (let i = 0; i < 100; i++) { n += i; }\n"
	files := map[string]string{"alone.work": work + "return n;", "main.work": "import \"./a.work\";\nimport \"./b.work\";\n" + work + "return n;", "a.work": work, "b.work": work}
	dir := folder(t, files)
	base := vm.New().Energy(4000)
	if v := base.Run(filepath.Join(dir, "alone.work")); v.IsInvalid() {
		t.Fatalf("one file alone: %q", failed(v))
	}
	if got := failed(base.Run(filepath.Join(dir, "main.work"))); !strings.Contains(got, "energy") {
		t.Errorf("three files: got %q, want the energy to end", got)
	}
}

// Một VM dùng chung được trên nhiều goroutine, và không giữ file nào của một lượt.
func TestImportLeavesTheVMAlone(t *testing.T) {
	dir := folder(t, map[string]string{"main.work": `import { half } from "./price.work"; return half(8);`, "price.work": price})
	base := vm.New().Library("greet", value.Struct(&Greet{}))
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			if v := base.Run(filepath.Join(dir, "main.work")); v.Number() != 4 {
				t.Errorf("got %v %q", v, failed(v))
			}
		})
	}
	wait.Wait()
	if got := failed(base.Eval(`import { half } from "nothing";`)); !strings.HasSuffix(got, `there is no library "nothing": "greet"`) {
		t.Errorf("after the runs: got %q", got)
	}
}
