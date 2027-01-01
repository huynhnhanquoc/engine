package render

import (
	_ "embed"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Color là một màu như người viết gõ: ink, ink-30 đi 30% về phía canvas, brand+15 đi 15% ra xa canvas, rồi ink/80 hiện
// 80%.
type Color struct {
	Name  string
	Step  int // âm là nhạt hơn, dương là đậm hơn
	Alpha int // 100 là đặc
}

var colorPattern = regexp.MustCompile(`^([a-z][a-z0-9]*(?:[-.][a-z][a-z0-9]*)*)([-+]\d{1,3})?(?:/(\d{1,3}))?$`)

// ParseColor đọc cách viết của một màu; tên của nó có thể không có trong Design nào.
func ParseColor(s string) (Color, bool) {
	parts := colorPattern.FindStringSubmatch(s)
	if parts == nil {
		return Color{}, false
	}
	color := Color{Name: parts[1], Alpha: 100}
	if parts[2] != "" {
		color.Step, _ = strconv.Atoi(parts[2])
	}
	if parts[3] != "" {
		color.Alpha, _ = strconv.Atoi(parts[3])
	}
	still := color.Name == "white" || color.Name == "black"
	return color, color.Step >= -100 && color.Step <= 100 && color.Alpha <= 100 && !(still && parts[2] != "")
}

// data/colors.txt là các màu có tên mà trang nào cũng gọi được, giống nhau ở hai nền: 148 màu của CSS, với giá trị của CSS,
// và các tên chỉ danh sách màu của Figma có.
//
//go:embed data/colors.txt
var colorData string

var named = func() map[string]string {
	list := map[string]string{}
	for line := range strings.Lines(colorData) {
		name, hex, _ := strings.Cut(strings.TrimSpace(line), " ")
		list[name] = hex
	}
	return list
}()

// away đưa màu from đi step phần trăm ra xa canvas; step âm là về phía canvas.
func away(from, canvas lab, step int) lab {
	for i := range from {
		from[i] += float64(step) / 100 * (from[i] - canvas[i])
	}
	return from
}

// hex là #rrggbb của một màu. Ra ngoài sRGB thì bớt sắc, giữ độ sáng.
func (c lab) hex() string {
	c[0] = min(max(c[0], 0), 1)
	chroma := 1.0
	if _, inside := c.rgb(1); !inside {
		low := 0.0
		for range 40 {
			middle := (low + chroma) / 2
			if _, inside := c.rgb(middle); inside {
				low = middle
			} else {
				chroma = middle
			}
		}
		chroma = low
	}
	channels, _ := c.rgb(chroma)
	hex := "#"
	for _, c := range channels {
		if c = min(max(c, 0), 1); c <= 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		hex += fmt.Sprintf("%02x", int(math.Round(c*255)))
	}
	return hex
}

// chroma là sắc của màu; tinted là cùng tông ở độ sáng và sắc khác.
func (c lab) chroma() float64 { return math.Hypot(c[1], c[2]) }

func (c lab) tinted(light, chroma float64) lab {
	hue := math.Atan2(c[2], c[1])
	return lab{light, math.Cos(hue) * chroma, math.Sin(hue) * chroma}
}

// linear là ba kênh của #rrggbb trong sRGB tuyến tính.
func linear(hex string) (c [3]float64) {
	n, _ := strconv.ParseUint(hex[1:], 16, 32)
	for i := range c {
		v := float64(n>>(16-8*i)&0xff) / 255
		if v <= 0.04045 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return c
}

// contrast là độ tương phản của hai màu theo WCAG, từ 1 tới 21.
func contrast(a, b string) float64 {
	luminance := func(hex string) float64 {
		c := linear(hex)
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] + 0.05
	}
	x, y := luminance(a), luminance(b)
	return max(x, y) / min(x, y)
}

// lab là một màu trong OKLab: độ sáng, rồi hai trục của sắc.
type lab [3]float64

// oklab là #rrggbb trong OKLab (ma trận của Björn Ottosson).
func oklab(hex string) lab {
	c := linear(hex)
	l := math.Cbrt(0.4122214708*c[0] + 0.5363325363*c[1] + 0.0514459929*c[2])
	m := math.Cbrt(0.2119034982*c[0] + 0.6806995451*c[1] + 0.1073969566*c[2])
	s := math.Cbrt(0.0883024619*c[0] + 0.2817188376*c[1] + 0.6299787005*c[2])
	return lab{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// rgb là màu ấy, sắc nhân với chroma, trong sRGB tuyến tính; inside nói nó có nằm trong sRGB không.
func (c lab) rgb(chroma float64) (channels [3]float64, inside bool) {
	a, b := c[1]*chroma, c[2]*chroma
	l := c[0] + 0.3963377774*a + 0.2158037573*b
	m := c[0] - 0.1055613458*a - 0.0638541728*b
	s := c[0] - 0.0894841775*a - 1.2914855480*b
	l, m, s = l*l*l, m*m*m, s*s*s
	channels = [3]float64{
		4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	}
	inside = true
	for _, c := range channels {
		inside = inside && c >= -1e-6 && c <= 1+1e-6
	}
	return channels, inside
}
