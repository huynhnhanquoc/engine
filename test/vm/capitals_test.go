package vm_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Luật tên (13/12/2026): tên JavaScript của một phương thức Go là chính tên ấy. Tên có chữ thường thì hạ chữ đầu
// (ToText là toText, Json là json); tên viết hoa hết thì giữ nguyên (E, UTC, MAX_SIZE, SQRT1_2). Vì vậy một chữ viết
// tắt viết như một từ ở Go (Json, Html, Url), không có danh sách từ đặc biệt.

// Units có khoá và chữ viết hoa hết, và hai chữ có chữ thường.
type Units struct{}

func (*Units) E() value.Value                   { return value.Number(2) }
func (*Units) MAX_SIZE() value.Value            { return value.Number(64) }
func (*Units) SQRT1_2() value.Value             { return value.Number(0.5) }
func (*Units) UTC(...value.Value) value.Value   { return value.String("utc") }
func (*Units) Json(x value.Value) value.Value   { return value.String("json") }
func (*Units) ToText(x value.Value) value.Value { return value.String("text") }

func TestAllCapitalsKeepTheirName(t *testing.T) {
	run := func(source string) value.Value {
		return vm.New().Library("units", value.Struct(&Units{})).Run(write(t, "a.work", source))
	}
	for source, want := range map[string]float64{
		"import * as units from \"units\";\nreturn units.E;":        2,
		"import * as units from \"units\";\nreturn units.MAX_SIZE;": 64,
		"import * as units from \"units\";\nreturn units.SQRT1_2;":  0.5,
		"import { MAX_SIZE } from \"units\";\nreturn MAX_SIZE + 1;": 65,
	} {
		result := run(source)
		if result.IsInvalid() || result.Number() != want {
			t.Errorf("%q: got %v %q, want %v", source, result.Number(), failed(result), want)
		}
	}
	for source, want := range map[string]string{
		"import * as units from \"units\";\nreturn units.UTC();":     "utc",
		"import * as units from \"units\";\nreturn units.json(1);":   "json",
		"import * as units from \"units\";\nreturn units.toText(1);": "text",
	} {
		result := run(source)
		if result.IsInvalid() || result.String() != want {
			t.Errorf("%q: got %q %q, want %q", source, result.String(), failed(result), want)
		}
	}
	// Tên viết thường của một tên viết hoa hết không có, và tên viết hoa của một chữ có chữ thường cũng không.
	for _, source := range []string{
		"import * as units from \"units\";\nreturn units.utc();",
		"import * as units from \"units\";\nreturn units.max_size;",
		"import * as units from \"units\";\nreturn units.JSON(1);",
	} {
		result := run(source)
		if !result.IsInvalid() && !result.IsUndefined() {
			t.Errorf("%q: got %q, want nothing", source, result.String())
		}
	}
}
