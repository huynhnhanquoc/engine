package render

import (
	_ "embed"
	"maps"
	"slices"
	"strings"
	"sync"
)

// data/icons.txt là bộ Tabler Icons (data/LICENSE-tabler), mỗi dòng một hình: tên, rồi nét vẽ trong một ô 24×24. Tên có
// -fill ở cuối là hình đặc.
//
//go:embed data/icons.txt
var iconData string

var icons = sync.OnceValue(func() map[string]string {
	list := make(map[string]string, strings.Count(iconData, "\n"))
	for line := range strings.Lines(iconData) {
		name, drawing, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		list[name] = drawing
	}
	return list
})

// Icon là hình name như một file SVG, vẽ bằng màu đen; false khi engine không có hình ấy.
func Icon(name string) (svg string, found bool) {
	drawing, found := icons()[name]
	if !found {
		return "", false
	}
	ink := `fill="none" stroke="#000" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"`
	if strings.HasSuffix(name, "-fill") {
		ink = `fill="#000"`
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" ` + ink + ">" + strings.ReplaceAll(drawing, "currentColor", "#000") + "</svg>", true
}

func iconNames() []string { return slices.Sorted(maps.Keys(icons())) }
