package value

import (
	"fmt"
	"math"
	"time"
)

// Execution là một lượt chạy nhìn từ value (22/12/2026, dời từ core/runtime): ngăn xếp, năng lượng còn lại, bộ đếm byte
// và cái chữ đang giữ. runtime.Machine nhúng nó ở đầu và chạy bytecode trên nó; một chữ của Value gọi lại hàm của
// chương trình (map, filter, reduce…) nhận *Execution ở tham số đầu, chữ khác thì không. Không dùng chung giữa hai
// goroutine, và không ai giữ nó sau lời gọi: máy trả về kho cho lượt sau.
//
// Một struct, không phải interface: đối số của một lời gọi lại ghi thẳng lên ngăn xếp, không qua một slice (slice đi qua
// interface thì Go cấp nó trên heap), và thêm một phép của máy không làm interface nào phình ra.
type Execution struct {
	// Stack và hai số dưới nó là của vòng lệnh (runtime.execute): nó đọc và ghi chúng ở mỗi lệnh, nên để công khai. Chữ
	// không chạm vào chúng, dùng Callback và Spend.
	Stack []Value
	Units int64 // năng lượng còn lại
	Depth int   // số tầng đang ở trong: khung gọi hàm, và mảng, object lồng nhau một chữ đang đi qua (Enter)
	Watch int64 // năng lượng mà tới đó máy xem context; 0 khi không có gì để xem

	caller Caller

	memory  uint64 // trần byte
	made    uint64 // byte đã đếm: cái còn giữ ở lần đếm lại trước cộng cái làm ra từ đó
	counted uint64 // made ngay sau lần đếm lại trước: cái làm ra từ đó tốn năng lượng ở lần sau
	kept    []Kept // cái code Go của engine đang giữ cho lượt chạy (Keep, LetGo)
	lent    uint64 // byte các khúc chuỗi có thể đang giữ sống mà made không thấy (Lend)
	stopped Value  // MEMORY_LIMIT hay CANCELLED, một khi đã có

	memos    [4]TextMemo // vài chuỗi dài lượt chạy vừa đọc (Cursor): độ dài, con trỏ; quên khi đếm lại byte
	nextMemo int         // chỗ thay tiếp theo, vòng quanh

	joins    [4][]byte // vài chuỗi dài lượt chạy vừa nối, mỗi chuỗi một vùng byte (Join); quên khi đếm lại byte
	nextJoin int

	location *time.Location
}

// Caller là phần của máy value không có: chạy bytecode. *runtime.Machine là nó.
type Caller interface {
	// CallStacked gọi hàm nằm dưới count đối số trên đỉnh ngăn xếp, như lệnh CALL, và bỏ cả chúng khỏi ngăn xếp.
	CallStacked(count int) Value
}

// Kept là cái code Go đang giữ cho lượt chạy trong khi chương trình nó gọi lại chạy: các phần tử đã làm (đọc khi lớn
// dần), số byte của một chữ đang viết.
type Kept struct {
	Items *[]Value
	Bytes *int
}

// madeBytesPerUnit là số byte làm ra tốn một đơn vị năng lượng khi lượt chạy được đếm lại (engine2: 32).
const madeBytesPerUnit = 32

// CallbackUnits là một lời gọi hàm của chương trình từ code của engine (map, sort, replace…): ≈90 ns ngoài các
// lệnh của chính hàm ấy, mà lệnh CALL của VM thì gọi bằng giá của một lệnh.
const CallbackUnits = 27

// Start bắt đầu một lượt chạy trên e, mới hay vừa Clear: năng lượng energy, trần memory byte. Máy gọi nó mỗi lượt, nên
// một máy lấy lại từ kho luôn có caller.
func (e *Execution) Start(caller Caller, energy int64, memory uint64, location *time.Location) {
	e.caller, e.Units, e.memory, e.location = caller, energy, memory, location
}

// Location là múi giờ của nơi chạy, nil khi host không nói.
func (e *Execution) Location() *time.Location { return e.location }

// Clear xoá mọi giá trị của lượt chạy vừa xong, giữ lại chỗ đã cấp: lượt sau không thấy, và GC không giữ, gì của nó.
func (e *Execution) Clear() {
	stack, kept := e.Stack[:cap(e.Stack)], e.kept[:cap(e.kept)]
	clear(stack)
	clear(kept)
	*e = Execution{Stack: stack[:0], kept: kept[:0]}
}

// MaxDepth là số tầng nhiều nhất của một lượt chạy, khung gọi hàm và giá trị lồng nhau cộng lại: quá thì RangeError, như
// JavaScript ("maximum call stack size exceeded"). Cả hai là đệ quy của Go, nên một trần giữ ngăn xếp Go trong tầm.
const MaxDepth = 1000

// Enter là một chữ đi vào mảng hay object thứ above+1 lồng nhau (String, join, flat, JSON.stringify): xuống một tầng, và
// năng lượng của việc tìm nó trong above cái ở trên. Leave là đi ra; Enter lỗi thì không có Leave.
func (e *Execution) Enter(above int) Value {
	if e.Depth >= MaxDepth {
		return RangeError("%w", ErrTooDeep)
	}
	if failure := e.Spend(uint64(above) / aboveUnits); failure.kind == _invalid_ {
		return failure
	}
	e.Depth++
	return Value{}
}

// Leave là đi ra khỏi tầng Enter vào.
func (e *Execution) Leave() { e.Depth-- }

// aboveUnits là số mảng, object ở trên so được trong một đơn vị năng lượng (0,5–1 ns mỗi cái).
const aboveUnits = 4

// Callback là function(arguments…) từ code Go của engine (map, sort, reviver của JSON): tốn giá của một lời gọi lại
// ngoài các lệnh của hàm. Hàm và đối số ghi lên ngăn xếp, chỗ hàm được gọi đọc chúng.
func (e *Execution) Callback(function Value, arguments ...Value) Value {
	if failure := e.Spend(CallbackUnits); failure.kind == _invalid_ {
		return failure
	}
	e.Stack = append(append(e.Stack, function), arguments...)
	return e.caller.CallStacked(len(arguments))
}

// Energy là năng lượng còn lại.
func (e *Execution) Energy() int64 { return e.Units }

// Spend trừ units năng lượng cho việc code Go của engine làm cho lượt chạy (bảng giá ở core/runtime/memory.go).
// Hết thì ENERGY_LIMIT ngay, không đợi lệnh sau: một sort lớn dừng trước khi bắt đầu.
func (e *Execution) Spend(units uint64) Value {
	if units == 0 || units < uint64(max(e.Units, 0)) {
		e.Units -= int64(units)
		return Value{}
	}
	e.Units = 0
	return e.Ended()
}

// Stop dừng lượt chạy vì failure: lỗi ghi lại, và năng lượng về 0 để lệnh sau cũng dừng dù một hàm có sẵn đã nuốt lỗi.
func (e *Execution) Stop(failure Value) {
	e.stopped = failure
	e.Units = 0
}

// Stopped là lỗi đã dừng lượt chạy (MEMORY_LIMIT, CANCELLED), undefined khi chưa.
func (e *Execution) Stopped() Value { return e.stopped }

// Ended là lỗi của một lượt chạy không còn năng lượng: cái đã dừng nó, không thì ENERGY_LIMIT.
func (e *Execution) Ended() Value {
	if e.stopped.kind == _invalid_ {
		return e.stopped
	}
	return Fail(EnergyCode, "the run used all its energy")
}

// ---- bộ đếm byte (vì sao và luật: core/runtime/memory.go) ----

// Charge đếm n byte lượt chạy vừa làm ra (chưa nằm ở chỗ holding thấy); false khi quá trần, lượt chạy đã dừng.
func (e *Execution) Charge(n uint64) bool {
	if e.made += n; e.made <= e.memory {
		return true
	}
	return e.chargeAfterCount(n)
}

// chargeAfterCount là Charge khi quá trần: đếm lại bằng cái còn giữ, rồi n trên đó. Để ngoài, cho Charge inline được.
//
//go:noinline
func (e *Execution) chargeAfterCount(n uint64) bool {
	if !e.recount(n) {
		return false
	}
	e.made += n
	return true
}

// recount đếm lại lượt chạy bằng cái nó còn với tới; false (và lượt chạy dừng) khi nó giữ quá nửa trần, hay cái giữ
// cộng extra (cái sắp làm ra, hay vừa làm ra mà holding chưa thấy) quá trần.
func (e *Execution) recount(extra uint64) bool {
	if e.stopped.kind == _invalid_ {
		return false
	}
	// cái làm ra từ lần đếm trước tốn năng lượng: lệnh sau sẽ dừng ở ENERGY_LIMIT nếu hết
	if e.made > e.counted {
		e.Units -= int64((e.made - e.counted) / madeBytesPerUnit)
	}
	// quên các chuỗi nhớ (chúng là cache): giữ lại thì giữ cả chuỗi chương trình đã bỏ (một vòng làm chuỗi 3 MB rồi đọc
	// .length sẽ giữ bốn cái), đếm chúng thì dừng oan một lượt chạy chẳng giữ gì; cái nào cần sẽ nhớ lại
	e.memos, e.nextMemo = [len(e.memos)]TextMemo{}, 0
	e.joins, e.nextJoin = [len(e.joins)][]byte{}, 0 // chỗ trống sau một chuỗi không nằm trong phép đếm
	half := e.memory / 2
	held := e.holding(half)
	e.made, e.counted = held, held
	if held > half || extra > e.memory-held {
		e.Stop(Fail(MemoryCode, "the run used all its memory (%s)", byteSize(e.memory)))
		return false
	}
	return true
}

// holding là cái lượt chạy còn với tới, đếm tới limit: ngăn xếp (slot của mọi khung, closure và các ô của mỗi khung
// nằm ngay sau slot của nó, phép tính đang dở, this và đối số của hàm có sẵn đang chạy), và cái code Go của engine
// đang giữ cho lượt chạy (kept). Thứ dùng chung từ lúc boot không đếm (Holding).
func (e *Execution) holding(limit uint64) uint64 {
	h := Holding{Limit: limit}
	h.Bytes(uint64(len(e.Stack)) * ItemBytes) // chính ngăn xếp: đối số của f(...list) dài bằng cả một mảng
	for _, v := range e.Stack {
		h.Add(v)
	}
	for _, kept := range e.kept {
		if kept.Items != nil {
			h.Bytes(uint64(len(*kept.Items)) * ItemBytes)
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

// Room hỏi bytes nữa còn vừa trần không, đếm lại bằng cái còn giữ khi cần; không đếm gì.
func (e *Execution) Room(bytes uint64) Value {
	if e.stopped.kind != _invalid_ && bytes <= e.memory-min(e.made, e.memory) {
		return Value{}
	}
	if e.recount(bytes) {
		return Value{}
	}
	return e.stopped
}

// Made đếm bytes một hàm có sẵn làm ra.
func (e *Execution) Made(bytes uint64) Value {
	if e.Charge(bytes) {
		return Value{}
	}
	return e.stopped
}

// Keep giữ cái code Go đang giữ cho lượt chạy, tới LetGo.
func (e *Execution) Keep(kept Kept) int {
	e.kept = append(e.kept, kept)
	return len(e.kept) - 1
}

// LetGo quên cái giữ từ mark trở đi.
func (e *Execution) LetGo(mark int) {
	if mark < len(e.kept) {
		clear(e.kept[mark:])
		e.kept = e.kept[:mark]
	}
}

// Bytes là số byte lượt chạy đã đếm từ lần đếm lại trước (cho test: một máy có trần lớn không đếm lại).
func (e *Execution) Bytes() uint64 { return e.made }

// Memory là trần byte của lượt chạy.
func (e *Execution) Memory() uint64 { return e.memory }

// byteSize viết một số byte như cách người viết viết memory: "64mb", "1gb", "512kb".
func byteSize(n uint64) string {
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

// Grower hỏi run chỗ khi code Go dựng một thứ lớn dần mà lượt chạy sẽ giữ (một chữ, các phần tử): mỗi khi nó lớn quá
// lần hỏi trước một phần tư (ít nhất 64 KB), nên hỏi O(log n) lần và đi quá chỗ được cho không hơn một phần tư.
type Grower struct {
	run  *Execution
	next uint64
}

// NewGrower là Grower hỏi chỗ của run.
func NewGrower(run *Execution) Grower { return Grower{run: run} }

// growStep là bước nhỏ nhất giữa hai lần hỏi.
const growStep = 64 << 10

// Fits là size byte (cả thứ đang dựng) còn vừa; lỗi MEMORY_LIMIT khi không.
func (g *Grower) Fits(size uint64) Value {
	if size <= g.next {
		return Value{}
	}
	if failure := g.run.Room(size); failure.kind == _invalid_ {
		return failure
	}
	g.next = size + max(size/4, growStep)
	return Value{}
}

// ---- năng lượng đọc chữ (luật và cách đo: core/runtime/memory.go) ----

const (
	// SmallText là độ dài từ đó việc đọc một chuỗi được tính: dưới nó, đọc tốn ít hơn vài đơn vị.
	SmallText = 256
	// ASCIIBytesPerUnit là số byte ASCII một phương thức đọc một đơn vị: IsASCII, tìm, chép (0,07–0,25 ns/B).
	ASCIIBytesPerUnit = 16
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
)

// TextReading là units năng lượng đọc n byte của một chuỗi, ascii hay không.
func TextReading(n int, ascii bool) uint64 {
	if ascii {
		return uint64(n) / ASCIIBytesPerUnit
	}
	return uint64(n) / textBytesPerUnit
}

// spent tính units năng lượng cho việc một chữ đã làm rồi trả result, hay lỗi ENERGY_LIMIT khi hết; result là lỗi
// thì không tính.
func (e *Execution) spent(units uint64, result Value) Value {
	if units == 0 || result.kind == _invalid_ {
		return result
	}
	if failure := e.Spend(units); failure.kind == _invalid_ {
		return failure
	}
	return result
}

// number là đối số a của chữ word đổi thành số (numberOf), tính năng lượng đọc khi nó là một chuỗi dài.
func (e *Execution) number(word string, a Value) Value {
	if a.kind == _text_ && len(a.rawText()) >= SmallText {
		if failure := e.Spend(uint64(len(a.rawText())) / numberBytesPerUnit); failure.kind == _invalid_ {
			return failure
		}
	}
	return numberOf(word, a)
}

// integer là number rồi bỏ phần lẻ (ToIntegerOrInfinity).
func (e *Execution) integer(word string, a Value) Value {
	if a.kind == _number_ { // thường nhất: không gọi gì
		return Number(a.Integer())
	}
	n := e.number(word, a)
	if n.kind == _invalid_ {
		return n
	}
	return Number(n.Integer())
}

// ---- đổi một giá trị ra số, ra chữ như JavaScript, gọi valueOf và toString riêng của object ----

// Phép của máy (+, `${x}`, Number(x), String(x)) và hai chỗ một chữ đọc cái không phải đối số của nó: phần tử của mảng
// (join, sort) và kết quả của hàm gọi lại (sort, replace). Đối số của một chữ thì không: object hay mảng là TypeError
// (textOf, numberOf).

// ToNumber là Number(v), ToString là String(v): NumberOf và TextOf dạng Value, một lỗi khi valueOf hay toString riêng của
// một object ném.
func (e *Execution) ToNumber(v Value) Value {
	n, err := e.NumberOf(v)
	if err != nil {
		return Error(err)
	}
	return Number(n)
}

func (e *Execution) ToString(v Value) Value {
	if v.kind == _text_ {
		return v
	}
	s, err := e.TextOf(v)
	if err != nil {
		return Error(err)
	}
	return String(s)
}

// NumberOf là ToNumber(v) dạng Go: số, hay lỗi khi đổi không được (valueOf riêng ném, struct của engine).
func (e *Execution) NumberOf(v Value) (float64, error) {
	switch v.kind {
	case _number_:
		return v.Number(), nil
	case _null_:
		return 0, nil
	case _boolean_:
		if v.Boolean() {
			return 1, nil
		}
		return 0, nil
	case _text_:
		if s := v.rawText(); len(s) >= SmallText {
			if failure := e.Spend(uint64(len(s)) / numberBytesPerUnit); failure.kind == _invalid_ {
				return 0, failure.Error()
			}
		}
		return v.ToNumber().Number(), nil
	case _datetime_:
		return float64(v.Time().UnixMilli()), nil
	case _invalid_:
		return 0, v.Error()
	case _object_, _array_:
		primitive, err := e.Primitive(v, "number")
		if err != nil {
			return 0, err
		}
		return e.NumberOf(primitive)
	}
	return math.NaN(), nil
}

// TextOf là ToString(v) dạng Go: chữ, hay lỗi khi đổi không được (thời điểm, hàm, struct không có chữ: ToString).
func (e *Execution) TextOf(v Value) (string, error) {
	switch v.kind {
	case _text_:
		return v.rawText(), nil
	case _undefined_:
		return "undefined", nil
	case _null_:
		return "null", nil
	case _array_:
		return e.joined(v.list(), ",", nil)
	case _object_:
		primitive, err := e.Primitive(v, "string")
		if err != nil {
			return "", err
		}
		return e.TextOf(primitive)
	}
	text := v.ToString()
	if text.kind == _invalid_ {
		return "", text.Error()
	}
	return text.rawText(), nil
}

// Primitive là ToPrimitive của một object hay một mảng; loại khác là chính nó. Mảng là các phần tử nối bằng dấu
// phẩy. Object qua valueOf và toString riêng của nó, theo thứ tự của gợi ý (hint "string": toString trước); không có
// toString riêng thì là "[object Object]" của Object.prototype, còn valueOf của Object.prototype trả chính object, không
// phải giá trị nguyên thuỷ. Một khoá cùng tên không phải hàm thì bị bỏ qua, như JavaScript.
func (e *Execution) Primitive(v Value, hint string) (Value, error) {
	switch v.kind {
	case _array_:
		s, err := e.joined(v.list(), ",", nil)
		return String(s), err
	case _object_:
	default:
		return v, nil
	}
	order := [2]string{"valueOf", "toString"}
	if hint == "string" {
		order = [2]string{"toString", "valueOf"}
	}
	for _, name := range order {
		own, found := v.Get(name)
		if !found {
			if name == "toString" {
				return String("[object Object]"), nil
			}
			continue
		}
		if own.kind != _function_ {
			continue
		}
		result := e.Callback(own) // valueOf, toString của chương trình: một lời gọi lại từ code của máy
		switch result.kind {
		case _invalid_:
			return Value{}, result.Error()
		case _undefined_, _null_, _number_, _boolean_, _text_:
			return result, nil
		}
	}
	return Value{}, Errorf(TypeCode, "cannot convert object to primitive value")
}
