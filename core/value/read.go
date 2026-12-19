package value

import (
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

// Mỗi hàm đọc trả đúng thứ Go mà một loại mang, cùng tên với hàm tạo ra nó (Number và v.Number()), và giá trị rỗng
// của Go khi v là loại khác: hỏi loại trước bằng Is….

// Number là số của v; 0 khi v không phải số.
func (v Value) Number() float64 {
	if v.kind != number {
		return 0
	}
	return math.Float64frombits(v.number)
}

// Boolean là bool của v; false khi v không phải boolean.
func (v Value) Boolean() bool { return v.kind == boolean && v.number == 1 }

// String là chuỗi của v; "" khi v không phải chuỗi. Vì tên là String nên Value là một fmt.Stringer: fmt in một Value
// (%v, %s) bằng hàm này, nên một số in ra "". Trong lời báo, in v.Number() hay v.Typeof(), đừng in thẳng v.
func (v Value) String() string {
	if v.kind != text {
		return ""
	}
	return v.text()
}

// text là chuỗi v giữ (v.kind là text): byte đầu ở data, độ dài ở number. Đọc thẳng word dữ liệu của interface (với
// một con trỏ, word ấy là chính con trỏ), không ép kiểu, không rẽ nhánh: mỗi lần đọc thuộc tính dựng lại tên khoá qua
// đây, và một phép ép kiểu ở đó làm guard chậm 4% (đo 23/11/2026). Chuỗi rỗng là (nil, 0).
func (v Value) text() string {
	return unsafe.String((*byte)((*[2]unsafe.Pointer)(unsafe.Pointer(&v.data))[1]), int(v.number))
}

// Time là thời điểm v mang, ở UTC; time.Time{} khi v không phải thời điểm.
func (v Value) Time() time.Time {
	if v.kind != datetime {
		return time.Time{}
	}
	return time.Unix(0, int64(v.number)).UTC()
}

// Bytes là bản chép dãy byte v mang: sửa nó không sửa v. nil khi v không phải bytes.
func (v Value) Bytes() []byte {
	if v.kind != bytes {
		return nil
	}
	return slices.Clone(v.data.([]byte))
}

// Function là thứ runtime chạy mà v mang, như Function đã nhận; nil khi v không phải hàm.
func (v Value) Function() any {
	if v.kind != function {
		return nil
	}
	return v.data
}

// Struct là con trỏ v mang; nil khi v không phải struct của engine.
func (v Value) Struct() any {
	if v.kind != structure {
		return nil
	}
	return v.data
}

// As là con trỏ *T mà v mang, và v có mang một *T hay không; nil, false khi v không phải struct hoặc là struct loại
// khác (website: db hỏi As[website.Website] được nil, false).
func As[T any](v Value) (*T, bool) {
	if v.kind != structure {
		return nil, false
	}
	pointer, ok := v.data.(*T)
	return pointer, ok
}

// Error là lỗi v mang, đúng error mà Invalid hay Error đã cất (errors.Is, errors.As vẫn thấy lỗi gốc); nil khi v
// không phải lỗi. Trả error chứ không phải string: một phương thức Error() string sẽ biến mọi Value thành một error
// của Go, và fmt sẽ in mọi Value bằng nó.
func (v Value) Error() error {
	if v.kind != invalid {
		return nil
	}
	return v.data.(error)
}

// Scan đọc giá trị của v vào biến Go mà target trỏ tới (*string, *bool, *int, *int64, *float64, *time.Time,
// *time.Duration, *[]byte). Khác loại, hay số lẻ/ngoài khoảng của *int và *int64, là lỗi không nêu tên trường để chỗ
// gọi bọc bằng value.Invalid("tên: %w", err); lỗi mang mã TYPE (khác loại, số lẻ) hay RANGE (ngoài khoảng). Đường
// reflect của struct.go đổi đối số của một chữ bằng chính các luật này (readString, readInt…; 19/12/2026).
func (v Value) Scan(target any) error {
	switch dst := target.(type) {
	case *string:
		return store(dst, v, readString)
	case *bool:
		return store(dst, v, readBool)
	case *int:
		return store(dst, v, readInt)
	case *int64:
		return store(dst, v, readInt64)
	case *float64:
		return store(dst, v, readFloat)
	case *time.Time:
		return store(dst, v, readTime)
	case *time.Duration: // khoảng thời gian viết bằng chữ, như mọi chỗ khác ("30s"; TimeSpan)
		return store(dst, v, Value.TimeSpan)
	case *[]byte:
		return store(dst, v, readBytes)
	}
	return fmt.Errorf("cannot scan into %T", target)
}

// store ghi cái read đọc được từ v vào dst; lỗi thì dst giữ nguyên.
func store[T any](dst *T, v Value, read func(Value) (T, error)) error {
	x, err := read(v)
	if err == nil {
		*dst = x
	}
	return err
}

// Luật của Scan, mỗi kiểu Go một hàm: đường reflect của struct.go gọi thẳng chúng, không qua any (một con trỏ đưa vào
// any thoát ra heap). Lỗi thì giá trị trả về là giá trị rỗng của kiểu ấy.

func readString(v Value) (string, error) {
	if v.kind != text {
		return "", Errorf(TypeCode, "takes a string, got %s", v.Typeof())
	}
	return v.text(), nil
}

func readBool(v Value) (bool, error) {
	if v.kind != boolean {
		return false, Errorf(TypeCode, "takes a boolean, got %s", v.Typeof())
	}
	return v.number == 1, nil
}

func readInt(v Value) (int, error) {
	if v.kind != number {
		return 0, Errorf(TypeCode, "takes an integer, got %s", v.Typeof())
	}
	n := v.Number()
	if n != math.Trunc(n) {
		return 0, Errorf(TypeCode, "%v is not an integer", n)
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, Errorf(RangeCode, "%s is not an integer from %d to %d", whole(n), math.MinInt32, math.MaxInt32)
	}
	return int(n), nil
}

func readInt64(v Value) (int64, error) {
	if v.kind != number {
		return 0, Errorf(TypeCode, "takes an integer, got %s", v.Typeof())
	}
	n := v.Number()
	if n != math.Trunc(n) {
		return 0, Errorf(TypeCode, "%v is not an integer", n)
	}
	if n < -float64(safeInteger) || n > float64(safeInteger) {
		return 0, Errorf(RangeCode, "%s is not an integer from %d to %d", whole(n), -safeInteger, safeInteger)
	}
	return int64(n), nil
}

func readFloat(v Value) (float64, error) {
	if v.kind != number {
		return 0, Errorf(TypeCode, "takes a number, got %s", v.Typeof())
	}
	return v.Number(), nil
}

func readTime(v Value) (time.Time, error) {
	if v.kind != datetime {
		return time.Time{}, Errorf(TypeCode, "takes a time, got %s", v.Typeof())
	}
	return v.Time(), nil
}

func readBytes(v Value) ([]byte, error) {
	if v.kind != bytes {
		return nil, Errorf(TypeCode, "takes bytes, got %s", v.Typeof())
	}
	return v.Bytes(), nil
}

// safeInteger là số nguyên lớn nhất một số của JavaScript giữ đúng, Number.MAX_SAFE_INTEGER, 2^53 − 1: từ 2^53 hai số
// nguyên liền nhau là cùng một float64 (2^53 + 1 đọc ra 2^53), nên số chương trình viết có thể không phải số tới đây.
const safeInteger int64 = 1<<53 - 1

// whole là số nguyên n viết đủ chữ số cho lời báo ngoài khoảng: 3000000000, không phải 3e+09 như %v viết (26/11/2026:
// "3e+09 is not an integer" nói sai về một số nguyên). Từ 10^21 thì viết bằng mũ, như JavaScript viết một số.
func whole(n float64) string {
	switch {
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case math.Abs(n) >= 1e21:
		return strconv.FormatFloat(n, 'g', -1, 64)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// HostPort là địa chỉ lắng nghe v viết, ở dạng "host:port" net.Listen nhận:
//
//	8080               số: cổng trên mọi giao diện, ":8080"
//	":443"             chuỗi: cổng trên mọi giao diện
//	"127.0.0.1:8080"   chuỗi: một giao diện; IPv6 trong ngoặc vuông, "[::1]:8080"
//
// Cổng là số nguyên từ 1 tới 65535, viết lại không số 0 đứng đầu (":080" là ":80"). Lỗi không nêu chữ nào gọi nó
// (listen của website hay của database): chỗ gọi thêm vào, value.Invalid("listen: %w", err).
func (v Value) HostPort() (string, error) {
	switch v.kind {
	case number:
		n := v.Number()
		if n < 1 || n > 65535 || n != math.Trunc(n) {
			return "", fmt.Errorf("port %v is not an integer from 1 to 65535", n)
		}
		return net.JoinHostPort("", strconv.Itoa(int(n))), nil
	case text:
		address := v.String()
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return "", fmt.Errorf(`%q is not an address: write 8080, ":443" or "127.0.0.1:8080"`, address)
		}
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", fmt.Errorf("port of %q is not an integer from 1 to 65535", address)
		}
		return net.JoinHostPort(host, strconv.FormatUint(n, 10)), nil
	}
	return "", fmt.Errorf(`an address is a port 8080 or a string ":443", got %s`, v.Typeof())
}

// ByteSize là số byte v viết, ở dạng số nguyên dương ghép ngay với đơn vị chữ thường kb, mb hay gb ("512kb", "64mb",
// "2gb"; 1 kb = 1024 byte). Dùng chung cho memory của application, website, schedule, desktop và mobile.
func (v Value) ByteSize() (int64, error) {
	if v.kind != text {
		return 0, fmt.Errorf(`a size is a string like "512kb", "64mb" or "2gb", got %s`, v.Typeof())
	}
	s := v.String()
	for _, unit := range []struct {
		suffix string
		shift  uint
	}{
		{"kb", 10},
		{"mb", 20},
		{"gb", 30},
	} {
		if digits, ok := strings.CutSuffix(s, unit.suffix); ok {
			n, err := strconv.ParseUint(digits, 10, 64)
			if err != nil || n == 0 || n > math.MaxInt64>>unit.shift {
				break
			}
			return int64(n << unit.shift), nil
		}
	}
	return 0, fmt.Errorf(`%q is not a size: write "512kb", "64mb" or "2gb"`, s)
}

// TimeSpan là khoảng thời gian v viết, ở dạng số nguyên dương ghép ngay với đơn vị chữ thường ms, s, m, h hay d
// ("500ms", "30s", "2m", "1h", "1d"; 1 d = 24 h), như ByteSize cho byte. Dùng chung cho timeout của database, và
// cache, persist, timeout của http, queue, lịch khi engine làm tới (owner 23/11). Chặt hơn time.ParseDuration của Go:
// một đơn vị ("1h30m" là lỗi), không số lẻ, không số âm, và có d, mà Go không có.
func (v Value) TimeSpan() (time.Duration, error) {
	if v.kind != text {
		return 0, fmt.Errorf(`a time is a string like "500ms", "30s" or "2m", got %s`, v.Typeof())
	}
	s := v.String()
	for _, unit := range []struct {
		suffix string
		size   time.Duration
	}{
		{"ms", time.Millisecond}, // trước "s" và "m": "500ms" cũng tận cùng bằng "s"
		{"s", time.Second},
		{"m", time.Minute},
		{"h", time.Hour},
		{"d", 24 * time.Hour},
	} {
		if digits, ok := strings.CutSuffix(s, unit.suffix); ok {
			n, err := strconv.ParseUint(digits, 10, 64)
			if err != nil || n == 0 || n > uint64(math.MaxInt64/unit.size) {
				break
			}
			return time.Duration(n) * unit.size, nil
		}
	}
	return 0, fmt.Errorf(`%q is not a time: write "500ms", "30s", "2m", "1h" or "1d"`, s)
}
