package vm

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Một file .work import một file .work khác (01/01/2027): import { vat } from "./price.work". File được import chạy một
// lần trong một lượt nạp, trước thân của file import nó, chỉ export const, và những gì nó đưa ra đã đóng băng trước khi file
// kia đọc (RULES.md luật 2). Nó thấy đúng các thư viện và tên toàn cục của VM, như file gốc.

// load là một lượt nạp: một file và mọi file nó import, đi sâu trước. Một máy cho cả lượt, nên trần lệnh và trần byte
// tính chung: thêm file không thêm trần.
type load struct {
	vm      VM
	machine *runtime.Machine
	folder  string                 // gốc: không file nào ngoài nó import được. Rỗng là Eval: không có thư mục
	root    *os.Root               // folder, mở ở file đầu tiên được import; nó chặn cả liên kết trỏ ra ngoài
	done    map[string]value.Value // các file đã chạy xong, theo đường tính từ gốc
	chain   []string               // các file đang nạp, từ file gốc xuống: gặp lại một file trong nó là một vòng
}

// source là một file đang nạp: name là tên trong lời báo, at là đường tính từ gốc, dấu /.
type source struct{ name, at, text string }

// file chạy một file và những gì nó import. module là nó được một file khác import: kết quả là object các export của nó.
func (l *load) file(s source, module bool) value.Value {
	program, err := syntax.Parse(s.name, s.text)
	if err != nil {
		return value.Error(err)
	}
	l.chain = append(l.chain, s.at)
	files := map[string]value.Value{}
	for _, imp := range program.Imports {
		if !compiler.IsFile(imp.From) {
			continue
		}
		exports := l.imported(s, imp)
		if exports.IsInvalid() {
			return exports
		}
		files[imp.From] = exports
	}
	l.chain = l.chain[:len(l.chain)-1]
	imports := l.vm.libraries
	if len(files) > 0 {
		imports = l.vm.Libraries(files).libraries
	}
	main, err := compiler.Compile(program, compiler.Options{Imports: imports, Globals: l.vm.globalTable(), Member: runtime.Member, Module: module})
	if err != nil {
		return value.Error(err)
	}
	result := l.machine.Run(main)
	if result.IsInvalid() {
		return result
	}
	return result.FreezeShared()
}

// imported là các export của file mà câu imp của s gọi tới. Lỗi của câu import nằm ở chỗ của câu ấy; lỗi bên trong file kia
// mang tên và dòng của file kia.
func (l *load) imported(s source, imp *syntax.Import) value.Value {
	fail := func(format string, arguments ...any) value.Value {
		message := fmt.Sprintf("import %q: ", imp.From) + fmt.Sprintf(format, arguments...)
		return value.Error(&syntax.Error{File: s.name, Pos: imp.Pos, Message: message})
	}
	switch {
	case l.folder == "":
		return fail("this code is not a file: it has no folder to look in")
	case strings.Contains(imp.From, `\`):
		return fail("a path is written with /")
	case !strings.HasPrefix(imp.From, "./") && !strings.HasPrefix(imp.From, "../"):
		return fail("a file is named from the folder of this one: ./price.work, ../lib/price.work")
	case path.Ext(imp.From) == "":
		return fail("write the whole name of the file: %q", imp.From+".work")
	case path.Ext(imp.From) != ".work":
		return fail("only a .work file can be imported")
	}
	at := path.Join(path.Dir(s.at), imp.From)
	if strings.HasPrefix(at, "../") {
		return fail("that is outside the folder this code may read")
	}
	if !filepath.IsLocal(at) { // con, aux, nul: os.Root không mở chúng trên Windows; hệ khác không tới đây
		return fail("Windows keeps one of these names for a device: give the folder or the file another name")
	}
	if i := slices.Index(l.chain, at); i >= 0 {
		return fail("the files import each other: %s", strings.Join(append(slices.Clone(l.chain[i:]), at), " → "))
	}
	if exports, found := l.done[at]; found {
		return exports
	}
	if l.root == nil {
		root, err := os.OpenRoot(l.folder)
		if err != nil {
			return value.Error(err)
		}
		l.root, l.done = root, map[string]value.Value{}
	}
	text, err := l.root.ReadFile(filepath.FromSlash(at))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fail("there is no such file")
	case err != nil:
		return fail("the file cannot be read: %v", err)
	}
	exports := l.file(source{name: filepath.Join(filepath.Dir(s.name), filepath.FromSlash(imp.From)), at: at, text: string(text)}, true)
	if !exports.IsInvalid() {
		l.done[at] = exports
	}
	return exports
}

// close thả máy và thư mục của lượt nạp.
func (l *load) close() {
	l.machine.Release()
	if l.root != nil {
		l.root.Close()
	}
}
