package runtime_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/global"
	"github.com/huynhnhanquoc/engine/core/runtime"
)

// Loading (05/12/2026, RULES.md mục 2): lượt chạy nạp một file nói ra bằng Options.Loading, chữ hành động đọc nó qua
// Machine.Loading và từ chối. Một máy lấy lại từ kho không mang dấu của lượt trước.

func TestLoadingIsWhatTheRunSays(t *testing.T) {
	oneProcessor(t, func() {
		loading := runtime.Take(runtime.Options{Prototypes: global.Prototypes(), Loading: true})
		if !loading.Loading() {
			t.Error("a run taken with Loading does not say it is loading")
		}
		loading.Release()
		serving := runtime.Take(runtime.Options{Prototypes: global.Prototypes()})
		defer serving.Release()
		if serving != loading {
			t.Fatal("the machine was not taken again from the pool")
		}
		if serving.Loading() {
			t.Error("a machine taken again carries the Loading of the run before")
		}
	})
	if runtime.New(runtime.Options{Prototypes: global.Prototypes()}).Loading() {
		t.Error("a new run without Loading says it is loading")
	}
}
