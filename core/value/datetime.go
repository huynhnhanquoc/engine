package value

import "time"

// datetime là kiểu Go của một thời điểm: nano giây từ 1970 UTC. Cách tạo (Time) ở make.go, cách đọc (v.Time()) ở read.go.
// Chữ JavaScript của nó là phương thức viết hoa, bảng tên → chữ dựng từ chúng (wordsOf); valueOf ở ObjectWords. format
// viết theo múi giờ của nơi chạy, máy giữ múi ấy, nên nó ở core/global.
type datetime int64

// ErrTimesCompared là lỗi của ===, !==, ==, !=, switch, includes, indexOf, lastIndexOf và Object.is khi hai bên đều là
// thời điểm. JavaScript so chỗ của hai object Date (new Date(0) === new Date(0) là false); một thời điểm của Kitwork là
// giá trị, không có chỗ, nên không trả lời được như JavaScript, kể cả t === t. Trả câu trả lời khác trong im lặng thì
// không, nên là lỗi. So trước sau (<, >=) và so với null, một số, một chuỗi thì vẫn như cũ.
var ErrTimesCompared = Errorf(TypeCode, "two times are not compared for equality: JavaScript compares the Date objects, not the moments; write a.getTime() === b.getTime()")

// TimeWords là chữ của thời điểm; không chữ nào cần lượt chạy.
var TimeWords = wordsOf(func(v Value) datetime { return datetime(v.number) }, readingPrice(0), nil)

// GetTime là t.getTime(): số mili giây từ 1970 UTC, phần dưới mili giây bỏ đi như Date giữ.
func (t datetime) GetTime(_ ...Value) Value {
	return Number(float64(time.Unix(0, int64(t)).UnixMilli()))
}

// ToISOString là t.toISOString(): "2026-11-22T16:00:00.000Z", luôn UTC, luôn ba chữ số mili giây. Cũng là chữ
// JSON.stringify và console viết cho một thời điểm.
func (t datetime) ToISOString(_ ...Value) Value {
	return String(string(t.appendISO(make([]byte, 0, ISOLength))))
}

// ISOLength là độ dài chữ của toISOString: "2006-01-02T15:04:05.000Z".
const ISOLength = 24

// AppendISO viết chữ toISOString của thời điểm v vào b, cho JSON và console của engine.
func (v Value) AppendISO(b []byte) []byte { return datetime(v.number).appendISO(b) }

// appendISO viết chữ toISOString vào b: mili giây, cắt (không làm tròn), như JavaScript. Viết tay thay
// t.AppendFormat của Go, mà đọc lại layout cho mỗi thời điểm: JSON một trang 200 dòng gọi nó 200 lần. Một thời điểm
// của Kitwork nằm trong năm 1678 tới 2262 (Time), nên năm luôn bốn chữ số.
func (at datetime) appendISO(b []byte) []byte {
	t := time.Unix(0, int64(at)).UTC()
	year, month, day := t.Date()
	hour, minute, second := t.Clock()
	ms := t.Nanosecond() / 1e6
	text := [ISOLength]byte{
		byte('0' + year/1000), byte('0' + year/100%10), byte('0' + year/10%10), byte('0' + year%10), '-',
		byte('0' + month/10), byte('0' + month%10), '-', byte('0' + day/10), byte('0' + day%10), 'T',
		byte('0' + hour/10), byte('0' + hour%10), ':', byte('0' + minute/10), byte('0' + minute%10), ':',
		byte('0' + second/10), byte('0' + second%10), '.', byte('0' + ms/100), byte('0' + ms/10%10), byte('0' + ms%10), 'Z',
	}
	return append(b, text[:]...)
}
