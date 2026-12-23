// Package global là các tên toàn cục của JavaScript viết thành thư viện nằm trên máy (17/12/2026, như thư viện của
// Starlark nằm trên gói của máy): Math, JSON, Object, Number, String, Array, Boolean, Date, parseInt, parseFloat, isNaN,
// isFinite, bốn hàm URI, và console; và bốn chữ của giá trị còn cần struct (format của
// thời điểm, call và apply của hàm, hasOwnProperty), máy nhận qua Prototypes. Chữ khác của giá trị ở core/value. Luật của máy (các phép đổi, +, ===, đọc khoá) ở core/runtime.
//
// Mỗi tên là một struct: các chữ của nó (Math.abs, JSON.stringify) là phương thức nhận *value.Execution rồi đúng các
// đối số hàm JavaScript khai (value.Struct). Tên gọi được (Number(x), parseInt(s)) có thêm phương
// thức Call và Library, và được gói thành một hàm (runtime.NewCallable): typeof là "function", dùng làm hàm gọi lại
// được; struct không có Library thì Call là chữ call như mọi chữ (FunctionPrototype). Mỗi tên một file <tên>.go
// (19/12/2026): các chữ, rồi cách làm mà chỉ tên ấy dùng; phần chung của nhiều tên ở global_helper.go. Cách làm
// chỉ global dùng thì ở đây; core/runtime chỉ giữ luật máy cũng dùng (===, đọc khoá, { ...o }); ToString, ToNumber là của lượt chạy (value.Execution).
package global

import (
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// parseIntFunction, parseFloatFunction là hai hàm toàn cục, giữ riêng vì Number.parseInt, Number.parseFloat là chính
// chúng.
var (
	parseIntFunction   = runtime.NewCallable(value.Struct(&ParseInt{}))
	parseFloatFunction = runtime.NewCallable(value.Struct(&ParseFloat{}))
)

// table là các tên thuần của gói, dựng một lần, chỉ đọc: không chạm gì bên ngoài lượt chạy, nên là phần của gốc mọi
// nút dùng chung, như bytecode đã đóng băng. console không ở đây: nó viết ra ngoài, là một quyền, nên nút nào được cấp
// thì có (Console(w, lead); vm.New() cấp console viết ra os.Stdout, 17/12/2026).
var table = map[string]value.Value{
	"Math":   value.Struct(&Math{}),
	"JSON":   value.Struct(&JSON{}),
	"Object": value.Struct(&Object{}),

	"Number":  runtime.NewCallable(value.Struct(&Number{})),
	"String":  runtime.NewCallable(value.Struct(&String{})),
	"Array":   runtime.NewCallable(value.Struct(&Array{})),
	"Boolean": runtime.NewCallable(value.Struct(&Boolean{})),
	"Date":    runtime.NewCallable(value.Struct(&Date{})),

	"parseInt":           parseIntFunction,
	"parseFloat":         parseFloatFunction,
	"isNaN":              runtime.NewCallable(value.Struct(&IsNaN{})),
	"isFinite":           runtime.NewCallable(value.Struct(&IsFinite{})),
	"encodeURIComponent": runtime.NewCallable(value.Struct(&EncodeURIComponent{})),
	"decodeURIComponent": runtime.NewCallable(value.Struct(&DecodeURIComponent{})),
	"encodeURI":          runtime.NewCallable(value.Struct(&EncodeURI{})),
	"decodeURI":          runtime.NewCallable(value.Struct(&DecodeURI{})),
}

// prototypes là các chữ của giá trị còn viết bằng struct (chữ khác ở core/value), dựng một lần, chỉ đọc, mọi máy dùng chung như table.
var prototypes = &runtime.Prototypes{
	Time:     value.Struct(&DatePrototype{}),
	Function: value.Struct(&FunctionPrototype{}),
	Object:   value.Struct(&ObjectPrototype{}),
}

// Prototypes là chữ của các loại giá trị, cho runtime.Options.Prototypes (vm đưa vào mỗi máy).
func Prototypes() *runtime.Prototypes { return prototypes }

// Table là các tên thuần của gói, cho compiler.Options.Globals. Bảng dùng chung: không ghi vào nó, chép nó trước khi
// thêm (vm.Global).
func Table() map[string]value.Value { return table }
