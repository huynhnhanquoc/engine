package design

import (
	"fmt"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/render"
)

// reader đọc một giá trị của design.work; path là chỗ của nó, cho lời báo lỗi.
type reader = func(v value.Value, path string) error

// layerOf đọc object của design(…): đúng khoá, đúng kiểu. Tên và giá trị có dùng được không thì render nói.
func layerOf(options value.Value) (layer render.Layer, err error) {
	layer.Colors, layer.Gradients, layer.Highlight = map[string]render.Tone{}, map[string]render.Gradient{}, map[string]render.Shade{}
	err = fields(options, "design", map[string]reader{
		"colors": each(func(name string, v value.Value, path string) error {
			color, err := tone(v, path)
			layer.Colors[name] = color
			return err
		}),
		"gradients": each(func(name string, v value.Value, path string) error {
			g := render.Gradient{}
			err := fields(v, path, map[string]reader{
				"type": text(&g.Type), "direction": text(&g.Direction), "position": text(&g.Position), "stops": stops(&g.Stops),
			})
			layer.Gradients[name] = g
			return err
		}),
		"highlight": each(func(kind string, v value.Value, path string) error {
			color, err := shade(v, path)
			layer.Highlight[kind] = color
			return err
		}),
		"fonts": func(v value.Value, path string) error {
			return fields(v, path, map[string]reader{"body": text(&layer.Body), "code": text(&layer.Code)})
		},
		"appearance": text(&layer.Appearance),
	})
	return layer, err
}

// each đọc một object mà khoá là tên người viết đặt.
func each(read func(name string, v value.Value, path string) error) reader {
	return func(v value.Value, path string) error {
		if !v.IsObject() {
			return fmt.Errorf("%s takes an object, got %s", path, v.Typeof())
		}
		for _, name := range v.Keys() {
			item, _ := v.Get(name)
			if err := read(name, item, path+"."+name); err != nil {
				return err
			}
		}
		return nil
	}
}

// tone đọc một màu "#f5225f", hay một cặp { light, dark }.
func tone(v value.Value, path string) (t render.Tone, err error) {
	if !v.IsObject() {
		return t, text(&t.Light)(v, path)
	}
	err = fields(v, path, map[string]reader{"light": text(&t.Light), "dark": text(&t.Dark)})
	if err == nil && (t.Light == "" || t.Dark == "") {
		err = fmt.Errorf("%s takes both { light, dark }, or one color for the light page", path)
	}
	return t, err
}

// shade đọc một màu của một dải màu hay của code: tên một màu của trang (brand, ink-30), "#f5225f", hay một cặp.
func shade(v value.Value, path string) (render.Shade, error) {
	t, err := tone(v, path)
	if err == nil && t.Dark == "" && t.Light[0] != '#' {
		return render.Shade{Color: t.Light}, nil
	}
	return render.Shade{Tone: t}, err
}

// stops đọc các màu của một dải: [{ color, at }, …].
func stops(to *[]render.Stop) reader {
	return func(v value.Value, path string) error {
		if !v.IsArray() {
			return fmt.Errorf("%s takes a list, [{ color: \"brand\", at: 0 }, …], got %s", path, v.Typeof())
		}
		for i, item := range v.Items() {
			stop := render.Stop{At: -1}
			if err := fields(item, fmt.Sprintf("%s[%d]", path, i), map[string]reader{
				"color": func(v value.Value, path string) (err error) {
					stop.Shade, err = shade(v, path)
					return err
				},
				"at": func(v value.Value, path string) error {
					if !v.IsNumber() {
						return fmt.Errorf("%s takes a number from 0 to 100, got %s", path, v.Typeof())
					}
					stop.At = v.Number()
					return nil
				},
			}); err != nil {
				return err
			}
			*to = append(*to, stop)
		}
		return nil
	}
}

// fields đọc từng khoá của object v bằng hàm của khoá ấy; khoá lạ là lỗi.
func fields(v value.Value, path string, known map[string]reader) error {
	if !v.IsObject() {
		return fmt.Errorf("%s takes an object, got %s", path, v.Typeof())
	}
	for _, key := range v.Keys() {
		read := known[key]
		if read == nil {
			return fmt.Errorf("%s has no key %q", path, key)
		}
		item, _ := v.Get(key)
		if err := read(item, path+"."+key); err != nil {
			return err
		}
	}
	return nil
}

func text(to *string) reader {
	return func(v value.Value, path string) error {
		if !v.IsString() || v.String() == "" {
			return fmt.Errorf("%s takes a string, got %s", path, v.Typeof())
		}
		*to = v.String()
		return nil
	}
}
