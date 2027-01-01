// Package design đọc design.work: màu, phông và nền của các trang trong một thư mục và mọi thư mục dưới nó.
//
//	import { design } from "design";
//	return design({
//	  colors: { brand: "#f5225f", canvas: { light: "#f6f9fc", dark: "#16161e" } },
//	  fonts: { body: "Outfit", code: "Fira Code" },
//	  appearance: "system",
//	  gradients: { hero: { type: "linear", direction: "to-right", stops: [{ color: "brand", at: 0 }, { color: "ink-30", at: 100 }] } },
//	  highlight: { keyword: "brand+20" }
//	});
package design

import (
	"fmt"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
	"github.com/huynhnhanquoc/engine/render"
)

var _ = value.Struct(&Design{})

// Design là design của một thư mục: của thư mục trên nó, với phần file này viết khác đi.
type Design struct {
	shared bool
	look   *render.Design
}

func (d *Design) Share() []value.Value { d.shared = true; return value.Held(d) }
func (d *Design) Shared() bool         { return d.shared }

// Library là thư viện "design" của một design.work; mỗi file một thư viện, vì above là của thư mục trên nó.
type Library struct{ above *render.Design }

func (l *Library) Design(options ...value.Value) value.Value {
	if len(options) != 1 || !options[0].IsObject() {
		return value.Fail(value.TypeCode, "design(…) takes one object: design({ colors, fonts, appearance, gradients, highlight })")
	}
	layer, err := layerOf(options[0])
	if err != nil {
		return value.Fail(value.TypeCode, "%v", err)
	}
	look, err := l.above.With(layer)
	if err != nil {
		return value.Fail(value.TypeCode, "design.%v", err)
	}
	return value.Struct(&Design{look: look})
}

// Read chạy file, một design.work; root là thư mục file nó import phải nằm trong, above là hình thức của thư mục trên nó.
func Read(root, file string, above *render.Design) (*render.Design, error) {
	result := vm.New().Library("design", value.Struct(&Library{above})).Root(root).Run(file)
	if result.IsInvalid() {
		return nil, result.Error()
	}
	d, ok := value.As[Design](result)
	if !ok {
		return nil, fmt.Errorf("%s: must return the design of the folder, design({ … }), got %s", file, result.Typeof())
	}
	return d.look, nil
}
