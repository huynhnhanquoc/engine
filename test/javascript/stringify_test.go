package javascript_test

import (
	"math"
	"testing"

	globals "github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Stringify (context.json của router) là JSON.stringify gọi thẳng từ Go: với mọi giá trị nó cho đúng chuỗi, đúng lỗi
// và đếm đúng số byte như JSON.stringify gọi theo tên (Invoke, đường của code). Đo trên hai máy riêng.
func TestStringifyIsJSONStringify(t *testing.T) {
	json, _ := lookup("JSON")
	parsed := func(text string) value.Value {
		return runtime.Invoke(newMachine(), json, "parse", []value.Value{value.String(text)})
	}
	cyclic := parsed(`{"a":1}`)
	if r := cyclic.Set("self", cyclic); r.IsInvalid() {
		t.Fatal(r.Error())
	}
	for _, tc := range []struct {
		name string
		v    value.Value
	}{
		{"object", parsed(`{"ok":true,"items":[1,"a",null,{"b":[]}],"n":-1.5e-7}`)},
		{"mảng", parsed(`[[],{},"",0]`)},
		{"chuỗi có dấu và ký tự đặc biệt", value.String("Sản phẩm \"x\"\n\t\u0001")},
		{"NaN và -0", value.ArrayOf([]value.Value{value.Number(math.NaN()), value.Number(math.Copysign(0, -1)), value.Number(math.Inf(1))})},
		{"undefined trong mảng", value.ArrayOf([]value.Value{value.Undefined(), value.Null()})},
		{"undefined", value.Undefined()},
		{"null", value.Null()},
		{"vòng lặp", cyclic},
		{"lỗi", value.Invalid("an error")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			direct, named := runtime.New(runtime.Options{Prototypes: globals.Prototypes(), Memory: 1 << 40}), runtime.New(runtime.Options{Prototypes: globals.Prototypes(), Memory: 1 << 40})
			got := globals.Stringify(direct, tc.v)
			want := runtime.Invoke(named, json, "stringify", []value.Value{tc.v})
			if shown(got) != shown(want) {
				t.Fatalf("Stringify: %s\nJSON.stringify: %s", shown(got), shown(want))
			}
			if direct.Bytes() != named.Bytes() {
				t.Errorf("Stringify counted %d bytes, JSON.stringify %d", direct.Bytes(), named.Bytes())
			}
		})
	}
}

// shown là v cho so sánh: chuỗi, undefined, hay lỗi kèm mã và lời báo.
func shown(v value.Value) string {
	switch {
	case v.IsInvalid():
		return "error " + v.Code() + ": " + v.Message()
	case v.IsUndefined():
		return "undefined"
	case v.IsString():
		return "string " + v.String()
	}
	return "other " + v.Typeof()
}
