package render

import "embed"

// Các phông engine mang theo, từ Google Fonts (fonts/LICENSE), để trang không gọi tới máy nào khác.
//
//go:embed fonts/*.woff2
var fonts embed.FS

// fontFamilies là tên mỗi phông, tên file của nó, và các độ đậm nó vẽ được.
var fontFamilies = []struct{ name, file, weights string }{
	{"Outfit", "outfit", "100 900"},
	{"Google Sans Flex", "google-sans-flex", "1 1000"},
	{"Google Sans Code", "google-sans-code", "300 800"},
	{"Fira Code", "fira-code", "300 700"},
	{"JetBrains Mono", "jetbrains-mono", "100 800"},
}

// subsets là các phần của một phông, mỗi phần một file, và các chữ phần ấy có. Trình duyệt chỉ tải phần trang dùng tới.
var subsets = []struct{ name, letters string }{
	{"vietnamese", "U+0102-0103,U+0110-0111,U+0128-0129,U+0168-0169,U+01A0-01A1,U+01AF-01B0,U+0300-0301,U+0303-0304,U+0308-0309,U+0323,U+0329,U+1EA0-1EF9,U+20AB"},
	{"latin-ext", "U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C4,U+2113,U+2C60-2C7F,U+A720-A7FF"},
	{"latin", "U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD"},
}

// Face là một file của một phông (woff2): các độ đậm và các chữ nó có.
type Face struct {
	File, Weights, Letters string
	Content                []byte
}

// Fonts là tên các phông engine mang theo.
func Fonts() (names []string) {
	for _, f := range fontFamilies {
		names = append(names, f.name)
	}
	return names
}

// Faces là các file của phông name, phần chữ Latin cuối cùng; rỗng khi engine không có phông ấy.
func Faces(name string) (faces []Face) {
	for _, f := range fontFamilies {
		if f.name != name {
			continue
		}
		for _, subset := range subsets {
			file := f.file + "-" + subset.name
			if content, err := fonts.ReadFile("fonts/" + file + ".woff2"); err == nil { // không phông nào cũng có đủ ba phần
				faces = append(faces, Face{file, f.weights, subset.letters, content})
			}
		}
	}
	return faces
}
