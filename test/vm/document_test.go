package vm_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// docs/language.md nói thật (30/12/2026): mọi ví dụ của nó được chạy, mọi bảng tên của nó được so với engine. Đổi ngôn ngữ
// mà không đổi tài liệu thì hai bài dưới đây đỏ.

// Thư viện của ví dụ import.
type documentLibrary struct{}

func (*documentLibrary) Website(...value.Value) value.Value { return value.Value{} }

// Một dòng của ví dụ và điều nó nói: "→ giá trị", "lỗi biên dịch: chữ", "lỗi MÃ: chữ".
var documentMark = regexp.MustCompile(`^(.*?)\s*// (→|lỗi biên dịch:|lỗi \w+:) (.*)$`)

// Dòng cuối của một ví dụ mà lỗi chỉ tới khi hàm file trả được gọi ở lượt sau.
var documentLater = regexp.MustCompile(`^// gọi ở lượt sau → (lỗi \w+:) (.*)$`)

var documentFile = regexp.MustCompile(`^// (\w+\.work)$`)

func document(t *testing.T) []string {
	raw, err := os.ReadFile("../../docs/language.md")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
}

func documentRun(source string) value.Value {
	return vm.New().Library("website", value.Struct(&documentLibrary{})).Eval(source)
}

// documentFiles chạy một ví dụ nhiều file: mỗi file mở bằng dòng // tên.work, file cuối là file chạy.
func documentFiles(t *testing.T, body []string) value.Value {
	files, name := map[string]string{}, ""
	for _, line := range body {
		if m := documentFile.FindStringSubmatch(line); m != nil {
			name = m[1]
		}
		files[name] += line + "\n"
	}
	return vm.New().Run(filepath.Join(folder(t, files), name))
}

func TestDocumentExamples(t *testing.T) {
	lines, examples := document(t), 0
	for start := 0; start < len(lines); start++ {
		if lines[start] != "```js" {
			continue
		}
		first := start + 1
		for start++; lines[start] != "```"; start++ {
		}
		body := lines[first:start]
		if m := documentLater.FindStringSubmatch(body[len(body)-1]); m != nil {
			examples++
			result := documentRun(strings.Join(body, "\n"))
			if !result.IsInvalid() {
				result = runtime.Take(runtime.Options{Prototypes: global.Prototypes()}).Call(result)
			}
			documentFails(t, first+len(body), m[1], m[2], result)
			continue
		}
		if documentFile.MatchString(body[0]) {
			examples++
			want, told := strings.CutPrefix(body[len(body)-1], "// → ")
			if result := documentFiles(t, body); !told || !result.IsString() || strconv.Quote(result.String()) != want {
				t.Errorf("docs/language.md:%d: got %q %v, the document says %s", first+len(body), result.String(), result.Error(), want)
			}
			continue
		}
		var before []string // các dòng đã qua, không tính dòng báo lỗi
		for i, line := range body {
			m := documentMark.FindStringSubmatch(line)
			if m == nil {
				before = append(before, line)
				continue
			}
			examples++
			head := strings.Join(before, "\n") + "\n"
			if m[2] == "→" {
				result := documentRun(head + "const shown = (" + strings.TrimSuffix(m[1], ";") + `);
return typeof shown === "number" || shown === undefined ? String(shown) : JSON.stringify(shown);`)
				if result.IsInvalid() || result.String() != m[3] {
					t.Errorf("docs/language.md:%d: %s: got %q %v, the document says %s", first+i+1, m[1], result.String(), result.Error(), m[3])
				}
				before = append(before, m[1])
				continue
			}
			source := head + m[1]
			if m[2] != "lỗi biên dịch:" { // những dòng khai sau nó vẫn là của chương trình
				for _, after := range body[i+1:] {
					if !documentMark.MatchString(after) {
						source += "\n" + after
					}
				}
			}
			documentFails(t, first+i+1, m[2], m[3], documentRun(source))
		}
		if len(before) > 0 { // cả ví dụ, bỏ dòng báo lỗi, là một chương trình chạy được
			if result := documentRun(strings.Join(before, "\n")); result.IsInvalid() {
				t.Errorf("docs/language.md:%d: the example does not run: %v", first, result.Error())
			}
		}
	}
	if examples < 100 { // đọc sót tài liệu thì bài thử xanh mà không thử gì
		t.Fatalf("only %d examples were read from docs/language.md", examples)
	}
}

func documentFails(t *testing.T, line int, kind, want string, result value.Value) {
	t.Helper()
	if !result.IsInvalid() {
		t.Errorf("docs/language.md:%d: got %v, the document says %s %s", line, result, kind, want)
		return
	}
	got := "lỗi " + result.Code() + ":"
	if refused := (*syntax.Error)(nil); errors.As(result.Error(), &refused) {
		got = "lỗi biên dịch:"
	}
	if got != kind || !strings.Contains(result.Error().Error(), want) {
		t.Errorf("docs/language.md:%d: got %s %v, the document says %s %s", line, got, result.Error(), kind, want)
	}
}

func TestDocumentNames(t *testing.T) {
	name := regexp.MustCompile("`(\\w+)[^`]*`")
	rows := map[string][]string{} // cột đầu của mục 10 → những tên ở cột sau
	inside := false
	for _, line := range document(t) {
		if strings.HasPrefix(line, "## ") {
			inside = strings.HasPrefix(line, "## 10.")
		}
		cells := strings.SplitN(line, "|", 3)
		if !inside || len(cells) != 3 {
			continue
		}
		for _, m := range name.FindAllStringSubmatch(cells[2], -1) {
			key := strings.Trim(cells[1], " `")
			rows[key] = append(rows[key], m[1])
		}
	}

	// Chữ của mỗi loại: hai chiều.
	for kind, c := range map[string]struct {
		words map[string]value.Word
		also  []string // có trong tài liệu, không nằm trong bảng của core/value
	}{
		"chuỗi":     {value.TextWords, []string{"length"}},
		"số":        {value.NumberWords, nil},
		"mảng":      {value.ArrayWords, []string{"length"}},
		"thời gian": {value.TimeWords, []string{"format"}},
		"mọi loại":  {value.ObjectWords, []string{"hasOwnProperty"}},
	} {
		told := map[string]bool{}
		for _, word := range rows[kind] {
			told[word] = true
		}
		for word := range c.words {
			if _, every := value.ObjectWords[word]; !told[word] && (!every || kind == "mọi loại") {
				t.Errorf("%s: %q is not in docs/language.md", kind, word)
			}
		}
		for _, word := range c.also {
			delete(told, word)
		}
		for word := range told {
			if _, has := c.words[word]; !has {
				t.Errorf("%s: docs/language.md names %q, and the engine has it not", kind, word)
			}
		}
	}

	// Tên có sẵn: tên nào tài liệu kể thì đọc được.
	read := 0
	for _, of := range []string{"Math", "JSON", "Object", "Array", "Number", "String", "Boolean", "Date", "console", "gọi thẳng", "hàm"} {
		for _, word := range rows[of] {
			source := of + "." + word
			switch {
			case word == of || word == "new": // Number(x), new Date(…)
				source = of
			case of == "gọi thẳng":
				source = word
			case of == "hàm": // chữ của một hàm
				source = "((x) => x)." + word
			}
			read++
			if result := documentRun("return typeof " + source + ";"); result.IsInvalid() || result.String() == "undefined" {
				t.Errorf("docs/language.md names %s: got %v %v", source, result, result.Error())
			}
		}
	}
	if read < 90 {
		t.Fatalf("only %d names were read from docs/language.md", read)
	}
}
