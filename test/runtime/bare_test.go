package runtime_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/compiler"
	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/syntax"
)

// Chữ của chuỗi, mảng, số, boolean là của core/value: một máy không được đưa gì (không Prototypes) chạy đủ chúng.
func TestABareMachineHasTheWordsOfValues(t *testing.T) {
	for source, want := range map[string]string{
		`"abc".slice(1)`:                              "bc",
		`" a ".trim()`:                                "a",
		`"a,b".split(",").join("+")`:                  "a+b",
		`"abc".replace("b", (x) => x.toUpperCase())`:  "aBc",
		`"ab".repeat(2)`:                              "abab",
		`"abcb".lastIndexOf("b").toString()`:          "3",
		`[3, 1, 2].sort().map((x) => x * 2).join("")`: "246",
		`[1, [2, [3]]].flat().length.toString()`:      "3",
		`[1].concat([2], 3).toString()`:               "1,2,3",
		`(1.25).toFixed(1)`:                           "1.3",
		`true.toString()`:                             "true",
		`typeof "abc".slice`:                          "function",
	} {
		program, err := syntax.Parse("bare.work", "return "+source+";")
		if err != nil {
			t.Fatal(source, err)
		}
		main, err := compiler.Compile(program, compiler.Options{})
		if err != nil {
			t.Fatal(source, err)
		}
		if got := runtime.New(runtime.Options{}).Run(main); got.String() != want {
			t.Errorf("%s = %q %v, want %q", source, got.String(), got.Error(), want)
		}
	}
}
