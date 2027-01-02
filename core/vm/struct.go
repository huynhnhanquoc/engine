// Package vm là cửa vào máy ảo: chạy một file .work (Run) hay một chuỗi code (Eval) và trả giá trị return của nó hay
// lỗi. Máy chạy nó là core/runtime; vm lo phần trước đó (đọc, phân tích, biên dịch) để người gọi không phải biết tới
// chúng.
package vm

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// VM là những gì một lượt chạy cần: các thư viện file import được, context, trần lệnh, trần byte. Trường nào để trống
// là mặc định của runtime.
//
// VM là một giá trị (03/12/2026): mỗi lời đặt (Library, Energy…) trả một VM mới và để nguyên VM nó được gọi trên. Nên
// một VM dựng xong là không đổi, giữ được và dùng chung được, cả trên nhiều goroutine cùng lúc: mỗi loại file có VM
// của nó (application.work có application, website…; router.work của một tenant có router, không có application),
// mỗi file thêm thứ của riêng nó rồi chạy.
//
//	base := vm.New().Library("database", database).Energy(e)             // một lần
//	base.Library("router", value.Struct(&router.Library{})).Run(file)  // mỗi file
//
// Thư viện ở một VM dùng chung phải không giữ trạng thái của một lượt chạy; thư viện gom thứ của một file (router)
// thêm vào lượt chạy của file ấy.
type VM struct {
	// context là context của việc lượt chạy làm cho: một câu lệnh database dừng khi nó dừng. nil là context.Background().
	context context.Context
	// libraries là các thư viện file import được, theo tên; mỗi thư viện là một struct (value.Struct(&Greet{})): các tên
	// nó đưa ra là các chữ của nó, phương thức chữ hoa nhận và trả value.Value, hay các khoá nó trả lời (Key). Không bao
	// giờ ghi vào bảng này: một VM khác có thể giữ chính nó; Library dựng bảng mới.
	libraries map[string]value.Value
	// globals là các tên toàn cục code thấy (Math, JSON, console), trước các tên của JavaScript. nil là rootGlobals.
	// Không bao giờ ghi vào bảng này, như libraries: Global dựng bảng mới.
	globals map[string]value.Value
	// energy là số lệnh lượt chạy được chạy. 0 là 10.000.000.
	energy int64
	// memory là trần byte của lượt chạy. 0 là 64 MiB.
	memory int64
	// root là thư mục mọi file được import phải nằm trong. Rỗng là thư mục của file Run chạy.
	root string
}

// New là một VM chưa đặt gì: không thư viện nào, context và các trần là mặc định của runtime.
func New() VM {
	return VM{}
}

// Context trả VM với context của lượt chạy: vm.New().Context(ctx).Run(file).
func (vm VM) Context(ctx context.Context) VM {
	vm.context = ctx
	return vm
}

// Libraries trả VM với thêm mọi thư viện của bảng, như gọi Library cho từng cái: tên đã có thì thư viện mới thay. Không
// giữ bảng của người gọi (một bảng dùng chung cho nhiều VM), chép nó.
func (vm VM) Libraries(libraries map[string]value.Value) VM {
	merged := make(map[string]value.Value, len(vm.libraries)+len(libraries))
	maps.Copy(merged, vm.libraries)
	maps.Copy(merged, libraries)
	vm.libraries = merged
	return vm
}

// Library trả VM với thêm một thư viện file import được, theo tên. Thư viện là một struct, gói bằng value.Struct để các
// chữ của nó là hàm Go gọi thẳng: vm.New().Library("greet", value.Struct(&Greet{})).Run(file). VM nó được gọi trên
// không đổi.
func (vm VM) Library(name string, library value.Value) VM {
	libraries := make(map[string]value.Value, len(vm.libraries)+1)
	maps.Copy(libraries, vm.libraries)
	libraries[name] = library
	vm.libraries = libraries
	return vm
}

// rootGlobals là các tên toàn cục của một VM chưa đặt: các tên thuần của core/global (Table, Program), cùng console viết ra os.Stdout,
// không đầu dòng (quyền của gốc). Một VM cấp console khác cho code của nó bằng Global("console", global.Console(w,
// lead)) (17/12/2026: console là quyền của nút, không của cả tiến trình).
var rootGlobals = func() map[string]value.Value {
	globals := maps.Clone(global.Table())
	maps.Copy(globals, global.Program())
	globals["console"] = global.Console(os.Stdout, "")
	return globals
}()

// Global trả VM với tên toàn cục name là v: thêm một tên, hay thay một tên đã có (console của một site). VM nó được gọi
// trên không đổi.
func (vm VM) Global(name string, v value.Value) VM {
	globals := maps.Clone(vm.globalTable())
	globals[name] = v
	vm.globals = globals
	return vm
}

// globalTable là các tên toàn cục của VM: rootGlobals khi chưa đặt.
func (vm VM) globalTable() map[string]value.Value {
	if vm.globals == nil {
		return rootGlobals
	}
	return vm.globals
}

// Energy trả VM với số lệnh lượt chạy được chạy.
func (vm VM) Energy(units int64) VM {
	vm.energy = units
	return vm
}

// Memory trả VM với trần byte của lượt chạy.
func (vm VM) Memory(bytes int64) VM {
	vm.memory = bytes
	return vm
}

// Root trả VM với thư mục mọi file được import phải nằm trong (gốc của một site): một file sâu hơn import được
// "../lib/price.work" tới đó, không xa hơn.
func (vm VM) Root(folder string) VM {
	vm.root = folder
	return vm
}

// Run chạy file .work ở đường dẫn file và trả giá trị return của nó. file là tên của nó trong lời báo (shop.work:2:5).
func (vm VM) Run(file string) value.Value {
	text, err := os.ReadFile(file)
	if err != nil {
		return value.Error(err)
	}
	folder := vm.root
	if folder == "" {
		folder = filepath.Dir(file)
	}
	at, err := within(folder, file)
	if err != nil {
		return value.Error(err)
	}
	return vm.run(folder, source{name: file, at: at, text: string(text)})
}

// within là đường của file tính từ folder, dấu /. Lỗi khi file nằm ngoài folder.
func within(folder, file string) (string, error) {
	from, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	to, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	at, err := filepath.Rel(from, to)
	at = filepath.ToSlash(at)
	if err != nil || strings.HasPrefix(at, "../") { // không filepath.IsLocal: trên Windows nó chê cả thư mục tên con
		return "", fmt.Errorf("vm: %s is outside its root %s", file, folder)
	}
	return at, nil
}

// Eval chạy một chuỗi code và trả giá trị return của nó. Chuỗi không có tên, nên lời báo gọi nó là eval (eval:1:5); nó
// cũng không có thư mục, nên khi file .work import được file .work ("./shop.work", tính từ thư mục của file), Eval
// không import được file nào.
func (vm VM) Eval(code string) value.Value {
	return vm.run("", source{name: "eval", at: "eval", text: code})
}

// run phân tích, biên dịch và chạy s, rồi trả giá trị return của nó. Bốn bước, đi một chiều từ trên xuống (03/12/2026):
// phân tích; dựng bảng những gì code import được, file .work nó import thì chạy trước (files.go); biên dịch với bảng ấy
// (compiler chỉ tra bảng, không gọi ngược lên vm); chạy. Giá trị trả về đã đóng băng như dữ liệu dùng chung
// (value.FreezeShared): file chạy một lần, rồi mọi lượt chạy sau (request, lượt lịch) cùng gọi các hàm nó để lại, nên
// không lượt nào ghi được vào thứ nó dựng. Lỗi (đọc file, cú pháp, biên dịch, lúc chạy) cũng là một Value (IsInvalid),
// như mọi lỗi của engine: Message, Code, At đọc nó; Error() là error của Go, errors.Is thấy lỗi gốc (fs.ErrNotExist,
// context.Canceled). Máy chạy nó mượn từ kho của runtime và trả lại ngay: giá trị trả về không cần máy (closure giữ
// bytecode và biến của nó).
func (vm VM) run(folder string, s source) value.Value {
	for name, library := range vm.libraries {
		if !library.IsStruct() || reflect.TypeOf(library.Struct()).Elem().Kind() != reflect.Struct {
			return value.Invalid("vm: the library %q is %s: a library is a struct, given as value.Struct(&Greet{})", name, describe(library))
		}
	}
	machine := runtime.Take(runtime.Options{Loading: true, Context: vm.context, Energy: vm.energy, Memory: vm.memory, Prototypes: global.Prototypes()})
	l := load{vm: vm, machine: machine, folder: folder}
	defer l.close()
	return l.file(s, false)
}

// describe là thứ một thư viện sai là, cho lời báo: kiểu Go của một struct không trỏ tới struct (*int), typeof của
// giá trị khác (number, object, undefined).
func describe(library value.Value) string {
	if library.IsStruct() {
		return fmt.Sprintf("%T", library.Struct())
	}
	return library.Typeof()
}
