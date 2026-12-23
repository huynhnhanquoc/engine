package runtime

import (
	"unsafe"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Bộ đếm byte của một lượt chạy (23/11/2026; bài học của engine2, core/runtime/memory.go, 12–14/11). Năng lượng đếm
// lệnh, mà một lệnh làm ra được một gigabyte: bốn mươi lần a.push("y".repeat(10_000_000)) giữ 400 MB với 0,13% năng
// lượng của một request. Go không nói khi nào một giá trị được thả, nên lượt chạy được đếm bằng cái nó làm ra:
//   - lệnh: chữ của + và của template, mảng và object (MAKE, cả [...a] và { ...a }), closure, ô của biến bị bắt, khoá
//     hay phần tử một phép ghi thêm vào;
//   - hàm có sẵn: kết quả như nó tự giữ trừ khi là một phần của cái nó được đưa, và cái nó thêm vào this, đối số đầu
//     (cuối file này); hàm làm ra nhiều từ ít hỏi chỗ trước khi cấp phát (Room).
//
// Quá trần thì lượt chạy được đếm lại bằng cái nó còn với tới (holding): phần lớn cái nó làm ra đã thả (s += piece làm
// ra mọi chuỗi ngắn hơn chuỗi cuối), nên đếm cộng dồn sẽ dừng một lượt chạy giữ rất ít. Giữ quá nửa trần là hết chỗ:
// giữa hai lần đếm lượt chạy làm ra ít nhất nửa trần, nên một lần đếm, tốn không hơn cái nó đếm, tốn không hơn cái làm
// ra từ lần trước. Vậy trần là đỉnh: cái lượt chạy giữ (không quá nửa) cộng cái nó làm ra từ lần đếm trước.
//
// Mỗi lần đếm lại, cái làm ra từ lần trước tốn năng lượng, một đơn vị mỗi madeBytesPerUnit byte (spendMade): một vòng
// làm ra chuỗi lớn rồi thả được bộ đếm cho đi vì giữ ít, nhưng mỗi byte nó chép tốn năng lượng, nên s += "x" trăm nghìn
// lần dừng ở ENERGY_LIMIT, không chạy vài giây. Lượt chạy không bao giờ quá trần thì không tốn gì thêm.
//
// Quá trần là MEMORY_LIMIT, như ENERGY_LIMIT: lượt chạy dừng ở lệnh ấy, và mọi lệnh sau đó cũng dừng (stop).
// Không đếm: cái engine làm cho chính nó (khung, ngăn xếp), cái host đưa vào (đối số của Call).

// defaultMemory là trần byte của một lượt chạy khi Options không nói, như một request của engine2.
const defaultMemory = 64 << 20

// closureBytes là một closure lượt chạy làm ra (chưa kể các ô nó bắt, mỗi ô một con trỏ); cellBytes là một ô của biến
// bị bắt.
const (
	closureBytes = uint64(unsafe.Sizeof(Closure{})) + value.MadeBytes
	cellBytes    = uint64(unsafe.Sizeof(cell{})) + 16
)

// Hold là value.Holder: một ô trên ngăn xếp của khung khai nó (execute).
func (c *cell) Hold(h *value.Holding) { holdCell(h, c) }

// holdCell đếm một ô (một lần, dù nhiều closure giữ nó) và giá trị của nó.
func holdCell(h *value.Holding, c *cell) {
	if c != nil && h.First(unsafe.Pointer(c)) {
		h.Bytes(cellBytes)
		h.Add(c.value)
	}
}

// Hold là value.Holder: closure đếm chính nó một lần và các ô nó bắt; closure dùng chung từ lúc boot không đếm.
func (c *Closure) Hold(h *value.Holding) {
	if c.shared || !h.First(unsafe.Pointer(c)) {
		return
	}
	h.Bytes(closureBytes + uint64(len(c.cells))*8)
	for _, held := range c.cells {
		holdCell(h, held)
	}
}

// Bộ đếm byte của lượt chạy, nhìn từ các hàm có sẵn (23/11/2026). Runtime đếm cái lệnh làm ra (chuỗi của +, mảng,
// object, closure); kết quả một hàm có sẵn làm ra thì cửa của nó đếm (value.Count: cửa StructFor cho một chữ,
// NewNative cho một hàm của module), trừ khi nó là một phần của cái lời gọi được đưa. Phần còn lại chữ tự làm, trên máy
// (memory.go):
//   - hỏi chỗ trước khi cấp phát cái làm ra nhiều từ ít ("y".repeat(5e8), Array(1e7), split(""), join, JSON.stringify):
//     Machine.Room, và Grower cho một thứ lớn dần;
//   - đếm cái bên trong kết quả mà Shallow không thấy (cây của JSON.parse, các cặp của Object.entries), và cái nó thêm
//     vào this (push, Object.assign): Made;
//   - cho runtime thấy cái nó đang giữ trong khi chương trình nó gọi lại chạy (các phần tử map đã làm): Keep.

// grownBy là số byte v lớn thêm từ khi có before phần tử hay khoá.
func grownBy(v value.Value, before int) uint64 {
	n := v.Count()
	if n <= before {
		return 0
	}
	if v.IsArray() {
		return uint64(n-before) * value.ItemBytes
	}
	return uint64(n-before) * value.KeyBytes
}

// Năng lượng cho việc của engine (23/11/2026; bài học của engine2, core/value/work.go, 15/11). Năng lượng đếm lệnh, mà
// một lệnh gọi một hàm có sẵn trên một chuỗi hay một mảng lớn làm việc hàng mili giây: s.endsWith("x") trên 1 MB
// tiếng Việt 6 ms, một sort trăm nghìn số 50 ms, mỗi cái một đơn vị. Việc ấy giờ tốn năng lượng của lượt chạy, tính từ
// kích thước, không bao giờ từ đồng hồ: một lượt chạy tốn như nhau trên mọi máy, lúc máy rảnh hay bận.
//
// Một đơn vị là một lệnh thường, 3,3 ns trên máy đo (vòng cộng, 23/11); mỗi loại việc một tỉ lệ, đo trên cùng máy
// (bench: test/runtime/work_test.go). Một tỉ lệ cho một loại việc mà các ca khác nhau, nên một lời gọi tốn đúng việc
// nó làm trong vài lần hơn kém: chuỗi ASCII đọc tám byte một bước, chuỗi tiếng Việt từng ký tự, nên hai tỉ lệ.
// Việc nhỏ (chuỗi dưới value.SmallText byte) là giá của lệnh, không tính thêm, không kiểm gì.
const (
	// FromItemUnits là một phần tử Array.from đọc (8–50 ns), cũng là một ký tự máy đi qua một chuỗi (characters). Các
	// tỉ lệ chỉ chữ của loại dùng (mảng, split, replace, Object.entries) ở core/global, cạnh chữ của chúng.
	FromItemUnits = 10
	// keyUnits là một khoá Object.keys, values, entries đọc (20–40 ns); writeKeyUnits một khoá Object.assign,
	// fromEntries, { ...o } ghi (≈165 ns cả đọc); copyKeyUnits một khoá { ...o } hay Object.assign({}, o) chép vào
	// một object chưa có khoá, mượn khoá của o (chỉ chép giá trị).
	keyUnits      = 10
	writeKeyUnits = 25
	copyKeyUnits  = 2
)

// concatWork là units năng lượng của một phép nối làm ra n byte (+, template của hai chuỗi): chép rồi tìm nửa cặp để
// ghép, như chữ chỉ chép của chuỗi (value, making); 0 dưới value.SmallText.
func concatWork(n int) uint64 {
	if n < value.SmallText {
		return 0
	}
	return uint64(n) / value.ASCIIBytesPerUnit
}

// equalWork là units năng lượng của a === b khi cả hai là chuỗi cùng độ dài từ value.SmallText (so từng byte); 0 khác.
func equalWork(a, b value.Value) uint64 {
	if !a.IsString() || !b.IsString() {
		return 0
	}
	if n := len(a.String()); n >= value.SmallText && n == len(b.String()) {
		return uint64(n) / value.EqualBytesPerUnit
	}
	return 0
}
