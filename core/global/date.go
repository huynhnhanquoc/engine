package global

import (
	"math"
	"time"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Date của Kitwork, một struct gọi được (17/12/2026): Date(…) cho một thời điểm (value.Time; new Date(…) là Date(…),
// compiler bỏ new), Date.now, Date.parse, Date.UTC cho số mili giây như JavaScript. Giờ địa phương là múi của nơi chạy,
// máy cho (Machine.Location). Cách làm (dựng, đọc chữ ngày) ở dưới các chữ (dời từ
// core/runtime 18/12/2026).
type Date struct{ value.Functions }

// Library là tên toàn cục của Date (value.Library).
func (*Date) Library() string { return "Date" }

// Call là Date(…). Một đối số: thời điểm thì là chính nó; object, mảng thành giá trị nguyên thuỷ trước, như Date của
// JavaScript (valueOf riêng trước toString, mảng là chữ của nó); chữ thì đọc như Date.parse; khác thì đổi thành số mili
// giây. Hai đối số trở lên là các phần, theo múi của nơi chạy. f.length là 0, JavaScript cho 7.
func (*Date) Call(m *runtime.Machine, arguments ...value.Value) value.Value {
	switch len(arguments) {
	case 0:
		return value.Time(time.Now())
	case 1:
		a := arguments[0]
		if a.IsTime() {
			return a
		}
		if a.IsObject() || a.IsArray() {
			primitive, err := runtime.ToPrimitive(m, a, "default")
			if err != nil {
				return value.Error(err)
			}
			a = primitive
		}
		if a.IsString() {
			return instant(parseDate(a.String(), locationOf(m)), a.String())
		}
		n, err := runtime.NumberOf(m, a)
		if err != nil {
			return value.Error(err)
		}
		return instant(timeClip(n), "")
	}
	local, err := dateParts(m, arguments)
	if err != nil {
		return value.Error(err)
	}
	return instant(localTime(local, locationOf(m)), "")
}

// Now là Date.now(): số mili giây của bây giờ.
func (*Date) Now(*runtime.Machine) value.Value { return value.Number(float64(time.Now().UnixMilli())) }

// Parse là Date.parse(text).
func (*Date) Parse(m *runtime.Machine, text value.Value) value.Value {
	s, err := runtime.Text(m, text)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(parseDate(s, locationOf(m)))
}

// UTC là Date.UTC(năm, tháng, ngày, giờ, phút, giây, ms). f.length là 0, JavaScript cho 7.
func (*Date) UTC(m *runtime.Machine, arguments ...value.Value) value.Value {
	ms, err := dateParts(m, arguments)
	if err != nil {
		return value.Error(err)
	}
	return value.Number(timeClip(ms))
}

// DatePrototype là chữ của một thời điểm (18/12/2026): getTime, valueOf, toISOString (UTC) và format (theo múi của nơi
// chạy); không có getter, setter của Date, như engine2.
type DatePrototype struct{}

// GetTime là t.getTime(): số mili giây từ 1970 UTC, phần dưới mili giây bỏ đi như Date giữ.
func (*DatePrototype) GetTime(_ *runtime.Machine, this value.Value) value.Value {
	return value.Number(float64(this.Time().UnixMilli()))
}

// ValueOf là t.valueOf(): như getTime.
func (p *DatePrototype) ValueOf(m *runtime.Machine, this value.Value) value.Value {
	return p.GetTime(m, this)
}

// ToISOString là t.toISOString(): "2026-11-22T16:00:00.000Z", luôn UTC, luôn ba chữ số mili giây.
func (*DatePrototype) ToISOString(_ *runtime.Machine, this value.Value) value.Value {
	return value.String(isoText(this.Time()))
}

// ToString là t.toString(): lỗi, như String(t): JavaScript viết nó theo múi của máy; viết t.toISOString().
func (*DatePrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	return runtime.ToString(m, this)
}

// Format là t.format(layout): layout của Go ("2006-01-02 15:04", "15:04 MST"), viết theo múi giờ của nơi chạy
// (Options.Location: múi của app với một request của site), như Date(năm, tháng, …) đọc; engine2 luôn viết theo UTC.
// Mốc là một, chỉ cách viết theo múi: t.toISOString() vẫn là UTC. layout không phải chữ là lỗi, không đổi thành chữ:
// t.format() hay t.format(5) là viết nhầm.
func (*DatePrototype) Format(m *runtime.Machine, this, layout value.Value) value.Value {
	if !layout.IsString() {
		return value.TypeError(`format takes a layout of Go, as "2006-01-02 15:04", got %s`, layout.Describe())
	}
	if len(layout.String()) > runtime.MaxStringLength/2 { // một chữ của layout viết ra tới chín byte ("Wednesday" cho "Monday")
		return runtime.TooLong()
	}
	if failure := m.Room(9 * uint64(len(layout.String()))); failure.IsInvalid() {
		return failure
	}
	text := this.Time().In(locationOf(m)).Format(layout.String())
	if len(text) > runtime.MaxStringLength {
		return runtime.TooLong()
	}
	return value.String(text)
}

// Chữ toISOString của một thời điểm, cũng là chữ JSON.stringify và console viết cho nó. Dời từ core/runtime/kinds.go
// (18/12/2026): máy không viết một thời điểm thành chữ (String(t) là lỗi), chỉ các chữ ở đây.

// isoText là chữ của toISOString, cũng là chữ JSON.stringify viết cho một thời điểm (toJSON của Date).
func isoText(t time.Time) string {
	return string(appendISO(make([]byte, 0, isoLength), t))
}

// isoLength là độ dài chữ của toISOString: "2006-01-02T15:04:05.000Z".
const isoLength = 24

// appendISO viết chữ của toISOString vào b: mili giây, cắt (không làm tròn), như JavaScript. Viết tay thay
// t.AppendFormat của Go, mà đọc lại layout cho mỗi thời điểm: JSON một trang 200 dòng gọi nó 200 lần. Một thời điểm
// của Kitwork nằm trong năm 1678 tới 2262 (value.Time), nên năm luôn bốn chữ số.
func appendISO(b []byte, t time.Time) []byte {
	t = t.UTC()
	year, month, day := t.Date()
	hour, minute, second := t.Clock()
	ms := t.Nanosecond() / 1e6
	text := [isoLength]byte{
		byte('0' + year/1000), byte('0' + year/100%10), byte('0' + year/10%10), byte('0' + year%10), '-',
		byte('0' + month/10), byte('0' + month%10), '-', byte('0' + day/10), byte('0' + day%10), 'T',
		byte('0' + hour/10), byte('0' + hour%10), ':', byte('0' + minute/10), byte('0' + minute%10), ':',
		byte('0' + second/10), byte('0' + second%10), '.', byte('0' + ms/100), byte('0' + ms/10%10), byte('0' + ms%10), 'Z',
	}
	return append(b, text[:]...)
}

// Date của Kitwork, không phải object Date của JavaScript (engine2/docs/language.md mục 4.3): new Date(…) là Date(…)
// (compiler bỏ new) và cho một thời điểm (value.Time), so được thứ tự, trừ nhau ra số mili giây, có getTime,
// valueOf, toISOString, format (DatePrototype ở date.go); không có getter, setter (getFullYear, setMonth…). Date() là bây giờ;
// Date(ms) là mốc ấy; Date(chữ) là mốc chữ viết, đọc như Date.parse; Date(năm, tháng, ngày, giờ, phút, giây, ms) là các
// phần ấy theo múi của nơi chạy, tháng đếm từ 0 như JavaScript. Chữ hay số không phải một mốc là RangeError, nơi
// JavaScript cho một "Invalid Date" để NaN lan đi không báo; mốc ngoài 1678–2262 (value.Time) cũng là lỗi.
// Date.parse và Date.UTC cho số như JavaScript, NaN khi không đọc được. Giờ địa phương là múi của nơi chạy, Run cho
// (Options.Location): một Date cho mọi site, không dựng lại cho từng site.
//
// Phép tính từ các phần là MakeDay, MakeTime, MakeDate, TimeClip của ECMAScript trên float64, như V8 làm: phần quá
// khoảng của nó thì tràn sang (tháng 12 là tháng 1 năm sau), kết quả quá ±8.64e15 ms không là mốc, không số nguyên nào
// của Go tràn giữa đường. Chép từ engine2 (core/builtins/date.go); chỗ khác: giờ địa phương mà một lần chuyển giờ mùa
// hè bỏ qua hay lặp lại đọc như V8 đọc (fromLocal), engine2 đọc như Go.

// Múi giờ của nơi đang chạy (Options.Location), mà Date(năm, tháng, …), chữ ngày có giờ không có múi, và t.format(…)
// đọc: nút cài nó theo nơi chạy (engine2/docs/language.md mục 4.3): một request, job, lịch của một site
// là múi của app (module.timezone), không có thì app.timezone của host, không có thì UTC; module.work, design.work,
// config.work ở gốc app là UTC; application.work và app.commands là múi của máy chạy host. Location nil là múi
// của máy chạy host (time.Local).
//
// locationOf là múi giờ ấy, đọc ở mỗi lời gọi.
func locationOf(run *runtime.Machine) *time.Location {
	if location := run.Location(); location != nil {
		return location
	}
	return time.Local
}

// instant là thời điểm ms mili giây từ 1970; RangeError khi ms là NaN (text là chữ không đọc được, nêu trong lời báo),
// và lỗi của value.Time khi ngoài 1678–2262.
func instant(ms float64, text string) value.Value {
	if ms != ms {
		if text != "" {
			return value.RangeError("invalid date: %q", text)
		}
		return value.RangeError("invalid date")
	}
	return value.Time(time.UnixMilli(int64(ms)))
}

// ---- phép tính thời gian của ECMAScript (21.4.1), như V8 tính ----

const (
	millisecondsPerDay = 86_400_000
	// maxMilliseconds là khoảng thời gian của JavaScript: ±8.64e15 ms (100 triệu ngày) quanh 1970.
	maxMilliseconds = 8.64e15
	// maxLocalMilliseconds là giờ địa phương xa nhất trước khi đổi sang UTC: thêm mười ngày, để một mốc ở mép khoảng đọc
	// được ở mọi múi (kMaxTimeBeforeUTCInMs của V8).
	maxLocalMilliseconds = maxMilliseconds + 10*millisecondsPerDay
)

// truncated là ToIntegerOrInfinity không có luật -0 của nó: NaN là 0, bỏ phần lẻ về phía 0.
func truncated(x float64) float64 {
	if x != x {
		return 0
	}
	return math.Trunc(x)
}

// dateParts là mốc Date.UTC(năm, tháng, ngày, giờ, phút, giây, ms) viết, trước TimeClip: mỗi phần đổi thành số theo thứ
// tự, phần sau thứ bảy JavaScript không đọc; vắng năm là NaN, vắng ngày là 1, còn lại 0; năm 0 tới 99 là 1900 + nó.
func dateParts(run *runtime.Machine, arguments []value.Value) (float64, error) {
	parts := [7]float64{math.NaN(), 0, 1, 0, 0, 0, 0}
	for i := 0; i < len(arguments) && i < len(parts); i++ {
		n, err := runtime.NumberOf(run, arguments[i])
		if err != nil {
			return 0, err
		}
		parts[i] = n
	}
	year := parts[0]
	if y := truncated(year); year == year && y >= 0 && y <= 99 {
		year = 1900 + y
	}
	return makeDate(makeDay(year, parts[1], parts[2]), makeTime(parts[3], parts[4], parts[5], parts[6])), nil
}

// makeDay là số ngày từ 1970 của năm, tháng (từ 0, tràn sang năm) và ngày: MakeDay của V8, với giới hạn riêng của nó
// cho năm và tháng, quá đó là NaN.
func makeDay(year, month, date float64) float64 {
	if !(year >= -1_000_000 && year <= 1_000_000 && month >= -10_000_000 && month <= 10_000_000) || math.IsInf(date, 0) || date != date {
		return math.NaN()
	}
	y, m := int64(year), int64(month)
	y += m / 12
	m %= 12
	if m < 0 {
		m += 12
		y--
	}
	// yearDelta giữ mọi năm của khoảng dương, để phép chia nguyên dưới đây làm tròn xuống
	const yearDelta = 399_999
	days := func(y int64) int64 {
		y += yearDelta
		return 365*y + y/4 - y/100 + y/400
	}
	day := days(y) - days(1970)
	if y%4 != 0 || y%100 == 0 && y%400 != 0 {
		day += [12]int64{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}[m]
	} else {
		day += [12]int64{0, 31, 60, 91, 121, 152, 182, 213, 244, 274, 305, 335}[m]
	}
	return float64(day-1) + truncated(date)
}

// makeTime là số mili giây của giờ, phút, giây, ms, mỗi phần bỏ phần lẻ trước; NaN khi một phần không hữu hạn.
func makeTime(hours, minutes, seconds, milliseconds float64) float64 {
	for _, part := range []float64{hours, minutes, seconds, milliseconds} {
		if part != part || math.IsInf(part, 0) {
			return math.NaN()
		}
	}
	// mỗi tích làm tròn riêng (float64(…)), như V8 tính: gộp nhân cộng sẽ làm tròn một lần
	return float64(truncated(hours)*3_600_000) + float64(truncated(minutes)*60_000) + float64(truncated(seconds)*1000) + truncated(milliseconds)
}

func makeDate(day, milliseconds float64) float64 {
	if day != day || milliseconds != milliseconds || math.IsInf(day, 0) || math.IsInf(milliseconds, 0) {
		return math.NaN()
	}
	return float64(day*millisecondsPerDay) + milliseconds
}

// timeClip là giá trị một mốc có thể có: NaN quá ±8.64e15, còn lại là mili giây nguyên, 0 cho -0.
func timeClip(ms float64) float64 {
	if !(math.Abs(ms) <= maxMilliseconds) {
		return math.NaN()
	}
	return truncated(ms) + 0
}

// localTime là một giờ địa phương của location, viết bằng mili giây, đổi sang UTC rồi TimeClip, như Date(năm, tháng, …).
func localTime(local float64, location *time.Location) float64 {
	if !(math.Abs(local) <= maxLocalMilliseconds) {
		return math.NaN()
	}
	return timeClip(fromLocal(local, location))
}

// fromLocal là mốc UTC (ms) của giờ địa phương local của location: bớt độ lệch của múi ở giờ ấy. Giờ mà một lần chuyển
// giờ mùa hè bỏ qua hay lặp lại đọc như V8 (ICU, UCAL_TZ_LOCAL_FORMER) và như ECMAScript: giờ bị bỏ qua đọc theo độ
// lệch trước lần chuyển, nên tiến lên (02:30 ngày 10/3/2024 ở New York là 03:30 EDT); giờ lặp lại là lần đầu (01:30
// ngày 3/11/2024 là EDT). time.Date của Go đọc giờ bị bỏ qua theo độ lệch sau, lùi về 01:30 EST. nil là time.Local.
func fromLocal(local float64, location *time.Location) float64 {
	if location == nil {
		location = time.Local
	}
	wall := int64(local)
	offset := func(utc int64) int64 {
		_, seconds := time.UnixMilli(utc).In(location).Zone()
		return int64(seconds) * 1000
	}
	// độ lệch một ngày trước và một ngày sau: bằng nhau là không có lần chuyển nào quanh giờ ấy
	before, after := offset(wall-millisecondsPerDay), offset(wall+millisecondsPerDay)
	if before == after {
		return float64(wall - before)
	}
	earlier, later := wall-before, wall-after
	earlierHolds, laterHolds := offset(earlier) == before, offset(later) == after
	switch {
	case earlierHolds && laterHolds:
		return float64(min(earlier, later)) // giờ lặp lại: lần đầu
	case laterHolds:
		return float64(later)
	case earlierHolds:
		return float64(earlier)
	}
	return float64(wall - before) // giờ bị bỏ qua: độ lệch trước lần chuyển
}

// Chép nguyên từ engine2 (core/builtins/dateparse.go), nơi nó đã đối chiếu với node; chú thích giữ tiếng Anh để đọc
// song song với bộ đọc ngày của V8 mà nó chép.

// parseDate is Date.parse(text): the milliseconds since 1970 the text writes, NaN when it writes none.
// It is V8's date parser (src/date/dateparser*), so that a text node reads, Kitwork reads the same:
//
//   - first the ISO form of ECMAScript (21.4.1.32), [+-YY]YYYY[-MM[-DD]][THH:mm[:ss[.sss]][Z|+hh:mm]],
//     with V8's extensions: any number of digits after the point (the first three count), the offset
//     written +hhmm, the letters T and Z in either case, 24:00 for the end of a day. A date alone is
//     UTC, a date with a time and no offset is the host's local time.
//   - then, for what the ISO form does not read to its end, the legacy reading V8 shares with other
//     browsers: numbers, month names, AM and PM, zone names (UTC, GMT, Z, EST…), signed offsets after a
//     time, words in parentheses skipped ("Tue Jan 02 2024 10:04:05 GMT+0700 (Indochina Time)",
//     "2024/01/02", "Jan 2, 2024 10:30 PM"). Without a zone it is local time.
//
// Local time is location's: the zone of where the program runs (locationOf), the host's when location is nil.
func parseDate(text string, location *time.Location) float64 {
	var (
		day     dayComposer
		clock   = timeComposer{hourOffset: none}
		zone    = zoneComposer{sign: none, hour: none, minute: none}
		scanner = newDateScanner(text)
		next    = parseISODate(scanner, &day, &clock, &zone)
		hasRead = day.index > 0
	)
	if next.kind == tokenInvalid {
		return math.NaN()
	}
	for token := next; token.kind != tokenEnd; token = scanner.next() {
		switch {
		case token.kind == tokenNumber:
			hasRead = true
			n := token.number
			switch {
			case scanner.skipSymbol(':'):
				if scanner.skipSymbol(':') {
					// n followed by "::": hours, and the minutes 0
					if clock.index > 0 {
						return math.NaN()
					}
					clock.add(n)
					clock.add(0)
				} else {
					if !clock.add(n) {
						return math.NaN()
					}
					if scanner.peek().isSymbol('.') {
						scanner.next()
					}
				}
			// the point is consumed whether or not the time expects n, as V8's && does
			case scanner.skipSymbol('.') && clock.expecting(n):
				clock.add(n)
				if scanner.peek().kind != tokenNumber {
					return math.NaN()
				}
				clock.addFinal(readMilliseconds(scanner.next()))
			case zone.expecting(n):
				zone.minute = n
			case clock.expecting(n):
				clock.addFinal(n)
				// the end of a time is followed by the end, a space, Z or a sign, nothing else
				if peek := scanner.peek(); peek.kind != tokenEnd && peek.kind != tokenSpace && !peek.isZ() && !peek.isSign() {
					return math.NaN()
				}
			default:
				if !day.add(n) {
					return math.NaN()
				}
				scanner.skipSymbol('-')
			}
		case token.kind == tokenKeyword:
			switch {
			case token.keyword == keywordAMPM && clock.index > 0:
				clock.hourOffset = token.number // 0 for AM, 12 for PM
			case token.keyword == keywordMonth:
				day.namedMonth = token.number
				scanner.skipSymbol('-')
			case token.keyword == keywordZone && hasRead:
				zone.set(token.number)
			default:
				// a word is garbage: none may follow a number, and none may touch the first number
				if hasRead || scanner.peek().kind == tokenNumber {
					return math.NaN()
				}
			}
		case token.isSign() && (zone.isUTC() || clock.index > 0):
			// an offset, after a time or after UTC/GMT: +7, +07, +0700, +07:00
			zone.sign = token.sign()
			n, length := 0, 0
			if scanner.peek().kind == tokenNumber {
				number := scanner.next()
				n, length = number.number, number.length
			}
			hasRead = true
			switch {
			case scanner.peek().isSymbol(':'):
				zone.hour, zone.minute = n, none
			case length == 1 || length == 2:
				zone.hour, zone.minute = n, 0
			case length == 3 || length == 4:
				zone.hour, zone.minute = n/100, n%100
			default:
				return math.NaN()
			}
		case (token.isSign() || token.isSymbol(')')) && hasRead:
			return math.NaN()
		}
		// anything else, a space, a slash or a comma, separates and is skipped
	}
	var parts [8]float64
	if !day.write(&parts) || !clock.write(&parts) || !zone.write(&parts) {
		return math.NaN()
	}
	date := makeDate(makeDay(parts[0], parts[1], parts[2]), makeTime(parts[3], parts[4], parts[5], parts[6]))
	if offset := parts[7]; offset != offset {
		// local time: V8 checks the range before the zone is taken away, not after
		if !(math.Abs(date) <= maxLocalMilliseconds) {
			return math.NaN()
		}
		return fromLocal(date, location)
	}
	date -= float64(parts[7] * 1000)
	if !(math.Abs(date) <= maxMilliseconds) {
		return math.NaN()
	}
	return date
}

// parseISODate reads the ISO form (V8's ParseES5DateTime). It returns the end token when it read the
// whole text, the invalid token when the text breaks the ISO form past the point of no return (a time
// begun), else the first token it did not read, for the legacy reading to go on from.
func parseISODate(scanner *dateScanner, day *dayComposer, clock *timeComposer, zone *zoneComposer) dateToken {
	switch {
	case scanner.peek().isSign():
		// ±YYYYYY; -000000 is not a year (year zero is +000000)
		sign := scanner.next()
		if !scanner.peek().fixedLength(6) {
			return sign
		}
		year := scanner.next().number
		if sign.sign() < 0 && year == 0 {
			return sign
		}
		day.add(sign.sign() * year)
	case scanner.peek().fixedLength(4):
		day.add(scanner.next().number)
	default:
		return scanner.next()
	}
	if scanner.skipSymbol('-') {
		if !scanner.peek().fixedLength(2) || !isMonth(scanner.peek().number) {
			return scanner.next()
		}
		day.add(scanner.next().number)
		if scanner.skipSymbol('-') {
			if !scanner.peek().fixedLength(2) || !isDay(scanner.peek().number) {
				return scanner.next()
			}
			day.add(scanner.next().number)
		}
	}
	if !scanner.peek().isKeyword(keywordTime) {
		if scanner.peek().kind != tokenEnd {
			return scanner.next()
		}
	} else {
		scanner.next()
		if !scanner.peek().fixedLength(2) || !between(scanner.peek().number, 0, 24) {
			return dateToken{kind: tokenInvalid}
		}
		// 24:00, 24:00:00 and 24:00:00.000 are the end of the day; no other time begins with 24
		hourIs24 := scanner.peek().number == 24
		clock.add(scanner.next().number)
		if !scanner.skipSymbol(':') {
			return dateToken{kind: tokenInvalid}
		}
		if !scanner.peek().fixedLength(2) || !isMinute(scanner.peek().number) || hourIs24 && scanner.peek().number > 0 {
			return dateToken{kind: tokenInvalid}
		}
		clock.add(scanner.next().number)
		if scanner.skipSymbol(':') {
			if !scanner.peek().fixedLength(2) || !isSecond(scanner.peek().number) || hourIs24 && scanner.peek().number > 0 {
				return dateToken{kind: tokenInvalid}
			}
			clock.add(scanner.next().number)
			if scanner.skipSymbol('.') {
				if scanner.peek().kind != tokenNumber || hourIs24 && scanner.peek().number > 0 {
					return dateToken{kind: tokenInvalid}
				}
				clock.add(readMilliseconds(scanner.next()))
			}
		}
		switch {
		case scanner.peek().isZ():
			scanner.next()
			zone.set(0)
		case scanner.peek().isSign():
			zone.sign = scanner.next().sign()
			if scanner.peek().fixedLength(4) {
				// the +hhmm extension
				hourMinute := scanner.next().number
				hour, minute := hourMinute/100, hourMinute%100
				if !isHour(hour) || !isMinute(minute) {
					return dateToken{kind: tokenInvalid}
				}
				zone.hour, zone.minute = hour, minute
			} else {
				if !scanner.peek().fixedLength(2) || !isHour(scanner.peek().number) {
					return dateToken{kind: tokenInvalid}
				}
				zone.hour = scanner.next().number
				if !scanner.skipSymbol(':') {
					return dateToken{kind: tokenInvalid}
				}
				if !scanner.peek().fixedLength(2) || !isMinute(scanner.peek().number) {
					return dateToken{kind: tokenInvalid}
				}
				zone.minute = scanner.next().number
			}
		}
		if scanner.peek().kind != tokenEnd {
			return dateToken{kind: tokenInvalid}
		}
	}
	// a date alone is UTC; a date and a time without an offset are local time
	if zone.empty() && clock.index == 0 {
		zone.set(0)
	}
	day.iso = true
	return dateToken{kind: tokenEnd}
}

// readMilliseconds is the first three digits of a fraction of a second, from a number token: "1" is
// 100, "12" 120, "123456" 123 (the token keeps nine digits at most, and its length tells the zeros it
// began with).
func readMilliseconds(token dateToken) int {
	n, length := token.number, token.length
	switch {
	case length == 1:
		return n * 100
	case length == 2:
		return n * 10
	case length > 3:
		length = min(length, maxSignificantDigits)
		for ; length > 3; length-- {
			n /= 10
		}
	}
	return n
}

// ---- what the reading composes ----

// none is a part not read yet (V8's kNone).
const none = math.MaxInt32

func between(x, low, high int) bool { return x >= low && x <= high }
func isMonth(x int) bool            { return between(x, 1, 12) }
func isDay(x int) bool              { return between(x, 1, 31) }
func isHour(x int) bool             { return between(x, 0, 23) }
func isMinute(x int) bool           { return between(x, 0, 59) }
func isSecond(x int) bool           { return between(x, 0, 59) }
func isMillisecond(x int) bool      { return between(x, 0, 999) }

// dayComposer gathers up to three numbers of the date and a month name, and decides at the end which
// is the year, the month and the day.
type dayComposer struct {
	parts      [3]int
	index      int
	namedMonth int // 0 for none, else 1 to 12
	iso        bool
}

func (d *dayComposer) add(n int) bool {
	if d.index == len(d.parts) {
		return false
	}
	d.parts[d.index] = n
	d.index++
	return true
}

func (d *dayComposer) write(out *[8]float64) bool {
	if d.index < 1 {
		return false
	}
	for ; d.index < len(d.parts); d.index++ {
		d.parts[d.index] = 1 // the month and the day default to 1
	}
	year, month, day := 0, none, none // no year is 0, which is 2000
	switch {
	case d.namedMonth == 0 && (d.iso || !isDay(d.parts[0])):
		year, month, day = d.parts[0], d.parts[1], d.parts[2]
	case d.namedMonth == 0:
		month, day, year = d.parts[0], d.parts[1], d.parts[2]
	case !isDay(d.parts[0]):
		month, year, day = d.namedMonth, d.parts[0], d.parts[1]
	default:
		month, day, year = d.namedMonth, d.parts[0], d.parts[1]
	}
	if !d.iso {
		switch {
		case between(year, 0, 49):
			year += 2000
		case between(year, 50, 99):
			year += 1900
		}
	}
	if !isMonth(month) || !isDay(day) {
		return false
	}
	out[0], out[1], out[2] = float64(year), float64(month-1), float64(day)
	return true
}

// timeComposer gathers hours, minutes, seconds and milliseconds, and the hour offset AM (0) or PM
// (12) gave, none without one.
type timeComposer struct {
	parts      [4]int
	index      int
	hourOffset int
}

func (t *timeComposer) add(n int) bool {
	if t.index == len(t.parts) {
		return false
	}
	t.parts[t.index] = n
	t.index++
	return true
}

func (t *timeComposer) addFinal(n int) bool {
	if !t.add(n) {
		return false
	}
	for ; t.index < len(t.parts); t.index++ {
		t.parts[t.index] = 0
	}
	return true
}

// expecting reports that n fits the part the time waits for after its hours.
func (t *timeComposer) expecting(n int) bool {
	return t.index == 1 && isMinute(n) || t.index == 2 && isSecond(n) || t.index == 3 && isMillisecond(n)
}

func (t *timeComposer) write(out *[8]float64) bool {
	for ; t.index < len(t.parts); t.index++ {
		t.parts[t.index] = 0
	}
	hour, minute, second, millisecond := t.parts[0], t.parts[1], t.parts[2], t.parts[3]
	if t.hourOffset != none {
		if !between(hour, 0, 12) {
			return false
		}
		hour = hour%12 + t.hourOffset
	}
	if !isHour(hour) || !isMinute(minute) || !isSecond(second) || !isMillisecond(millisecond) {
		// the 24th hour only as the end of the day
		if hour != 24 || minute != 0 || second != 0 || millisecond != 0 {
			return false
		}
	}
	out[3], out[4], out[5], out[6] = float64(hour), float64(minute), float64(second), float64(millisecond)
	return true
}

// zoneComposer gathers the offset from UTC: a sign, hours and minutes, each none until read; no sign
// at the end means local time.
type zoneComposer struct {
	sign, hour, minute int
}

func (z *zoneComposer) empty() bool { return z.hour == none }

// set is a zone name's offset in whole hours (0 for Z, UTC and GMT, -5 for EST).
func (z *zoneComposer) set(hours int) {
	z.sign = 1
	if hours < 0 {
		z.sign = -1
	}
	z.hour, z.minute = hours*z.sign, 0
}

func (z *zoneComposer) isUTC() bool { return z.hour == 0 && z.minute == 0 }

// expecting reports that n is the minutes of an offset whose hours came before a colon.
func (z *zoneComposer) expecting(n int) bool {
	return z.hour != none && z.minute == none && isMinute(n)
}

func (z *zoneComposer) write(out *[8]float64) bool {
	if z.sign == none {
		out[7] = math.NaN()
		return true
	}
	hour, minute := z.hour, z.minute
	if hour == none {
		hour = 0
	}
	if minute == none {
		minute = 0
	}
	seconds := int64(hour)*3600 + int64(minute)*60
	if seconds > 1<<30-1 {
		return false // V8 refuses an offset past a small integer of seconds
	}
	out[7] = float64(seconds * int64(z.sign))
	return true
}

// ---- the tokens ----

type tokenKind uint8

const (
	tokenInvalid tokenKind = iota
	tokenEnd
	tokenNumber
	tokenSymbol
	tokenKeyword
	tokenSpace
	tokenUnknown
)

type keywordKind uint8

const (
	keywordNone keywordKind = iota
	keywordMonth
	keywordAMPM
	keywordZone
	keywordTime
)

// dateToken is one token: a number (its value and how many digits wrote it), a symbol, a word (its
// kind, its value in number, its length), a space, anything else, or the end.
type dateToken struct {
	kind    tokenKind
	number  int
	length  int
	symbol  byte
	keyword keywordKind
}

func (t dateToken) isSymbol(c byte) bool         { return t.kind == tokenSymbol && t.symbol == c }
func (t dateToken) isSign() bool                 { return t.isSymbol('+') || t.isSymbol('-') }
func (t dateToken) fixedLength(n int) bool       { return t.kind == tokenNumber && t.length == n }
func (t dateToken) isKeyword(k keywordKind) bool { return t.kind == tokenKeyword && t.keyword == k }

// isZ is the one-letter zone name Z, the only zone the ISO form takes.
func (t dateToken) isZ() bool { return t.isKeyword(keywordZone) && t.length == 1 && t.number == 0 }

func (t dateToken) sign() int {
	if t.symbol == '-' {
		return -1
	}
	return 1
}

// keywords are the words V8 knows, by their first three letters in lower case: a month name may be
// longer ("january"), any other word must be the keyword itself.
var keywords = []struct {
	prefix string
	kind   keywordKind
	value  int
}{
	{"jan", keywordMonth, 1}, {"feb", keywordMonth, 2}, {"mar", keywordMonth, 3}, {"apr", keywordMonth, 4},
	{"may", keywordMonth, 5}, {"jun", keywordMonth, 6}, {"jul", keywordMonth, 7}, {"aug", keywordMonth, 8},
	{"sep", keywordMonth, 9}, {"oct", keywordMonth, 10}, {"nov", keywordMonth, 11}, {"dec", keywordMonth, 12},
	{"am", keywordAMPM, 0}, {"pm", keywordAMPM, 12},
	{"ut", keywordZone, 0}, {"utc", keywordZone, 0}, {"z", keywordZone, 0}, {"gmt", keywordZone, 0},
	{"cdt", keywordZone, -5}, {"cst", keywordZone, -6}, {"edt", keywordZone, -4}, {"est", keywordZone, -5},
	{"mdt", keywordZone, -6}, {"mst", keywordZone, -7}, {"pdt", keywordZone, -7}, {"pst", keywordZone, -8},
	{"t", keywordTime, 0},
}

// maxSignificantDigits is how many digits of a number V8 keeps; the rest still count in its length.
const maxSignificantDigits = 9

// dateScanner reads tokens with one of lookahead.
type dateScanner struct {
	text      string
	at        int
	lookahead dateToken
}

func newDateScanner(text string) *dateScanner {
	s := &dateScanner{text: text}
	s.lookahead = s.scan()
	return s
}

func (s *dateScanner) peek() dateToken { return s.lookahead }

func (s *dateScanner) next() dateToken {
	token := s.lookahead
	s.lookahead = s.scan()
	return token
}

func (s *dateScanner) skipSymbol(c byte) bool {
	if s.lookahead.isSymbol(c) {
		s.next()
		return true
	}
	return false
}

// character is the character at the reading position and its size in bytes; 0 at the end.
func (s *dateScanner) character() (rune, int) {
	if s.at >= len(s.text) {
		return 0, 0
	}
	if c := s.text[s.at]; c < utf8.RuneSelf {
		return rune(c), 1
	}
	if _, lone := value.TextOf(s.text).LoneSurrogateAt(s.at); lone {
		return 0xD800, 3 // a surrogate: a letter to the scanner, as any unit past 'A' is
	}
	return utf8.DecodeRuneInString(s.text[s.at:])
}

func (s *dateScanner) scan() dateToken {
	c, size := s.character()
	switch {
	case size == 0:
		return dateToken{kind: tokenEnd}
	case c >= '0' && c <= '9':
		n, length := 0, 0
		for ; s.at < len(s.text) && s.text[s.at] >= '0' && s.text[s.at] <= '9'; s.at++ {
			if length < maxSignificantDigits {
				n = n*10 + int(s.text[s.at]-'0')
			}
			length++
		}
		return dateToken{kind: tokenNumber, number: n, length: length}
	case c == ':' || c == '-' || c == '+' || c == '.' || c == ')':
		s.at++
		return dateToken{kind: tokenSymbol, symbol: byte(c)}
	case c >= 'A' && !dateSpace(c):
		var prefix [3]byte
		length := 0
		for {
			c, size := s.character()
			if size == 0 || c < 'A' || dateSpace(c) {
				break
			}
			if length < len(prefix) {
				prefix[length] = byte(c) | 0x20 // V8's lowering: right for ASCII letters, and no other character matches a keyword
				if c >= utf8.RuneSelf {
					prefix[length] = 0xFF
				}
			}
			length++
			s.at += size
		}
		word := string(prefix[:min(length, len(prefix))])
		for _, k := range keywords {
			if word == k.prefix && (length <= len(prefix) || k.kind == keywordMonth) {
				return dateToken{kind: tokenKeyword, keyword: k.kind, number: k.value, length: length}
			}
		}
		return dateToken{kind: tokenKeyword, keyword: keywordNone, length: length}
	case dateSpace(c):
		s.at += size
		return dateToken{kind: tokenSpace}
	case c == '(':
		// a parenthesised comment, nested ones included, is skipped as one token
		for balance := 0; ; {
			c, size := s.character()
			if size == 0 {
				break
			}
			switch c {
			case ')':
				balance--
			case '(':
				balance++
			}
			s.at += size
			if balance <= 0 {
				break
			}
		}
		return dateToken{kind: tokenUnknown}
	}
	s.at += size
	return dateToken{kind: tokenUnknown}
}

// dateSpace is ECMAScript's white space and line terminators.
func dateSpace(c rune) bool {
	switch c {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00A0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return c >= 0x2000 && c <= 0x200A
}
