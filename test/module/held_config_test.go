package module_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/module/application"
	"github.com/huynhnhanquoc/engine/module/website"
)

// Held của application phải tới được website nằm trong trường Config (struct giá trị, không phải con trỏ).
func TestHeldReachesConfig(t *testing.T) {
	w := &website.Website{}
	a := &application.Application{Config: application.Config{Website: w}}
	found := false
	for _, v := range value.Held(a) {
		if got, ok := value.As[website.Website](v); ok && got == w {
			found = true
		}
	}
	if !found {
		t.Fatal("Held does not reach the website inside Config")
	}
}
