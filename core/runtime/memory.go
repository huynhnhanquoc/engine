package runtime

import (
	"fmt"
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

// madeBytesPerUnit là số byte làm ra tốn một đơn vị năng lượng khi lượt chạy được đếm lại (engine2: 32).
const madeBytesPerUnit = 32

// closureBytes là một closure lượt chạy làm ra (chưa kể các ô nó bắt, mỗi ô một con trỏ); cellBytes là một ô của biến
// bị bắt.
const (
	closureBytes = uint64(unsafe.Sizeof(Closure{})) + value.MadeBytes
	cellBytes    = uint64(unsafe.Sizeof(cell{})) + 16
)

// charge đếm n byte lượt chạy vừa làm ra (chưa nằm ở chỗ holding thấy); false khi quá trần, lượt chạy đã dừng.
func (m *Machine) charge(n uint64) bool {
	if m.made += n; m.made <= m.memory {
		return true
	}
	return m.chargeAfterCount(n)
}

// chargeAfterCount là charge khi quá trần: đếm lại bằng cái còn giữ, rồi n trên đó. Để ngoài, cho charge inline được.
//
//go:noinline
func (m *Machine) chargeAfterCount(n uint64) bool {
	if !m.recount(n) {
		return false
	}
	m.made += n
	return true
}

// recount đếm lại lượt chạy bằng cái nó còn với tới; false (và lượt chạy dừng) khi nó giữ quá nửa trần, hay cái giữ
// cộng extra (cái sắp làm ra, hay vừa làm ra mà holding chưa thấy) quá trần.
func (m *Machine) recount(extra uint64) bool {
	if m.stopped.IsInvalid() {
		return false
	}
	m.spendMade()
	// các chỗ nhớ chuỗi là cache: giữ lại thì giữ cả chuỗi chương trình đã bỏ (một vòng làm chuỗi 3 MB rồi đọc .length
	// sẽ giữ bốn cái), đếm chúng thì dừng oan một lượt chạy chẳng giữ gì; nên quên chúng, cái nào cần sẽ nhớ lại
	m.memos, m.nextMemo = [len(m.memos)]TextMemo{}, 0
	half := m.memory / 2
	held := m.holding(half)
	m.made, m.counted = held, held
	if held > half || extra > m.memory-held {
		m.stop()
		return false
	}
	return true
}

// spendMade tính năng lượng cho cái làm ra từ lần đếm trước: lệnh sau sẽ dừng ở ENERGY_LIMIT nếu hết.
func (m *Machine) spendMade() {
	if m.made > m.counted {
		m.energy -= int64((m.made - m.counted) / madeBytesPerUnit)
	}
}

// stop là MEMORY_LIMIT: lỗi ghi lại, và năng lượng về 0 để lệnh sau cũng dừng dù một hàm có sẵn đã nuốt lỗi.
func (m *Machine) stop() {
	m.stopped = value.Fail(value.MemoryCode, "the run used all its memory (%s)", size(m.memory))
	m.energy = 0
}

// holding là cái lượt chạy còn với tới, đếm tới limit: ngăn xếp (slot của mọi khung, closure và các ô của mỗi khung
// nằm ngay sau slot của nó, phép tính đang dở, this và đối số của hàm có sẵn đang chạy), và cái code Go của engine
// đang giữ cho lượt chạy (kept). Thứ dùng chung từ lúc boot không đếm (value.Holding).
func (m *Machine) holding(limit uint64) uint64 {
	h := value.Holding{Limit: limit}
	for _, v := range m.stack {
		h.Add(v)
	}
	for _, kept := range m.kept {
		if kept.Items != nil {
			h.Bytes(uint64(len(*kept.Items)) * value.ItemBytes)
			for _, v := range *kept.Items {
				h.Add(v)
			}
		}
		if kept.Bytes != nil {
			h.Bytes(uint64(*kept.Bytes))
		}
	}
	h.Walk()
	return h.Total
}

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

// Room hỏi bytes nữa còn vừa trần không, đếm lại bằng cái còn giữ khi cần; không đếm gì.
func (m *Machine) Room(bytes uint64) value.Value {
	if !m.stopped.IsInvalid() && bytes <= m.memory-min(m.made, m.memory) {
		return value.Value{}
	}
	if m.recount(bytes) {
		return value.Value{}
	}
	return m.stopped
}

// Made đếm bytes một hàm có sẵn làm ra.
func (m *Machine) Made(bytes uint64) value.Value {
	if m.charge(bytes) {
		return value.Value{}
	}
	return m.stopped
}

// Keep giữ cái code Go đang giữ cho lượt chạy, tới LetGo.
func (m *Machine) Keep(kept Kept) int {
	m.kept = append(m.kept, kept)
	return len(m.kept) - 1
}

// LetGo quên cái giữ từ mark trở đi.
func (m *Machine) LetGo(mark int) {
	if mark < len(m.kept) {
		clear(m.kept[mark:])
		m.kept = m.kept[:mark]
	}
}

// Bytes là số byte lượt chạy đã đếm từ lần đếm lại trước (cho test: một máy có trần lớn không đếm lại).
func (m *Machine) Bytes() uint64 { return m.made }

// Memory là trần byte của lượt chạy.
func (m *Machine) Memory() uint64 { return m.memory }

// size viết một số byte như cách người viết viết memory: "64mb", "1gb", "512kb".
func size(n uint64) string {
	switch {
	case n >= 1<<30 && n%(1<<30) == 0:
		return fmt.Sprintf("%dgb", n>>30)
	case n >= 1<<20 && n%(1<<20) == 0:
		return fmt.Sprintf("%dmb", n>>20)
	case n >= 1<<10 && n%(1<<10) == 0:
		return fmt.Sprintf("%dkb", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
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

// Kept là cái code Go đang giữ cho lượt chạy trong khi chương trình nó gọi lại chạy: các phần tử đã làm (đọc khi lớn
// dần), số byte của một chữ đang viết.
type Kept struct {
	Items *[]value.Value
	Bytes *int
}

// Grower hỏi run chỗ khi code Go dựng một thứ lớn dần mà lượt chạy sẽ giữ (một chữ, các phần tử): mỗi khi nó lớn quá
// lần hỏi trước một phần tư (ít nhất 64 KB), nên hỏi O(log n) lần và đi quá chỗ được cho không hơn một phần tư.
type Grower struct {
	run  *Machine
	next uint64
}

// NewGrower là Grower hỏi chỗ của run.
func NewGrower(run *Machine) Grower { return Grower{run: run} }

// growStep là bước nhỏ nhất giữa hai lần hỏi.
const growStep = 64 << 10

// fits là size byte (cả thứ đang dựng) còn vừa; lỗi MEMORY_LIMIT khi không.
func (g *Grower) Fits(size uint64) value.Value {
	if size <= g.next {
		return value.Value{}
	}
	if failure := g.run.Room(size); failure.IsInvalid() {
		return failure
	}
	g.next = size + max(size/4, growStep)
	return value.Value{}
}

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
// Việc nhỏ (chuỗi dưới SmallText byte) là giá của lệnh, không tính thêm, không kiểm gì.
const (
	// SmallText là độ dài từ đó việc đọc một chuỗi được tính: dưới nó, đọc tốn ít hơn vài đơn vị.
	SmallText = 256
	// asciiBytesPerUnit là số byte ASCII một phương thức đọc một đơn vị: value.IsASCII, tìm, chép (0,07–0,25 ns/B).
	asciiBytesPerUnit = 16
	// textBytesPerUnit là số byte của một chuỗi có chữ ngoài ASCII đọc một đơn vị: đi từng ký tự (1,0–3,1 ns/B;
	// endsWith 6).
	textBytesPerUnit = 1
	// EqualBytesPerUnit là số byte hai chuỗi cùng độ dài so bằng nhau (===), hay một chuỗi ASCII đếm độ dài, một
	// đơn vị (0,03–0,07 ns/B).
	EqualBytesPerUnit = 64
	// unitsBytesPerUnit là số byte một chuỗi có chữ ngoài ASCII đếm độ dài hay đổi thành đơn vị UTF-16 (s.length,
	// s[i], <: 1,5–3,9 ns/B).
	unitsBytesPerUnit = 2
	// numberBytesPerUnit là số byte một chuỗi đổi thành số (Number, -, so với số: 2,1 ns/B).
	numberBytesPerUnit = 2

	// FromItemUnits là một phần tử Array.from đọc (8–50 ns), cũng là một ký tự máy đi qua một chuỗi (characters). Các
	// tỉ lệ chỉ chữ của loại dùng (mảng, split, replace, Object.entries) ở core/global, cạnh chữ của chúng.
	FromItemUnits = 10
	// CallbackUnits là một lời gọi hàm của chương trình từ code của engine (map, sort, replace…): ≈90 ns ngoài các
	// lệnh của chính hàm ấy, mà lệnh CALL của VM thì gọi bằng giá của một lệnh.
	CallbackUnits = 27
	// keyUnits là một khoá Object.keys, values, entries đọc (20–40 ns); writeKeyUnits một khoá Object.assign,
	// fromEntries, { ...o } ghi (≈165 ns cả đọc); copyKeyUnits một khoá { ...o } hay Object.assign({}, o) chép vào
	// một object chưa có khoá, mượn khoá của o (chỉ chép giá trị).
	keyUnits      = 10
	writeKeyUnits = 25
	copyKeyUnits  = 2
)

// TextReading là units năng lượng đọc n byte của một chuỗi, ascii hay không.
func TextReading(n int, ascii bool) uint64 {
	if ascii {
		return uint64(n) / asciiBytesPerUnit
	}
	return uint64(n) / textBytesPerUnit
}

// concatWork là units năng lượng của một phép nối làm ra n byte (+, template của hai chuỗi): chép rồi tìm nửa cặp để
// ghép, như chữ chỉ chép của chuỗi (core/global, making); 0 dưới SmallText.
func concatWork(n int) uint64 {
	if n < SmallText {
		return 0
	}
	return uint64(n) / asciiBytesPerUnit
}

// equalWork là units năng lượng của a === b khi cả hai là chuỗi cùng độ dài từ SmallText (so từng byte); 0 khác.
func equalWork(a, b value.Value) uint64 {
	if !a.IsString() || !b.IsString() {
		return 0
	}
	if n := len(a.String()); n >= SmallText && n == len(b.String()) {
		return uint64(n) / EqualBytesPerUnit
	}
	return 0
}
