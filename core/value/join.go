package value

import "unsafe"

// Nối chuỗi (24/12/2026; bài học Joiner của engine2). a + b làm ra một chuỗi mới, nên s = s + piece trong một vòng lặp
// chép lại cả s mỗi vòng: 100 KB HTML dựng như thế hết năng lượng của một request. Lượt chạy nhớ vài chuỗi dài nó vừa
// nối, mỗi chuỗi trong một vùng byte: nối tiếp đúng chuỗi ấy thì chỉ ghi phần thêm vào chỗ trống sau nó, như
// strings.Builder của Go. Không chuỗi nào đang có đổi byte nào: mọi chuỗi của một vùng là phần đầu của nó, và một phép
// nối chỉ ghi sau chuỗi dài nhất. Vùng chỉ có chỗ trống khi chuỗi của nó được nối tiếp lần nữa, một phần tư độ dài nó:
// chuỗi nối một lần không tốn thêm byte nào.

// Join là các chuỗi parts nối lại (+, template). Byte được đếm trước khi cấp, năng lượng theo số byte chép.
func (e *Execution) Join(parts ...Value) Value {
	for len(parts) > 1 && parts[0].number == 0 {
		parts = parts[1:]
	}
	first, total, meet, last := parts[0].rawText(), 0, false, ""
	for _, part := range parts {
		if s := part.rawText(); s != "" {
			meet = meet || surrogatesMeet(last, s)
			total, last = total+len(s), s
		}
	}
	if total == len(first) {
		return parts[0]
	}
	if total > MaxStringLength {
		return TooLong()
	}
	at := e.joinOf(first)
	size, copied := 0, total-len(first) // còn chỗ: chỉ ghi phần thêm
	if at < 0 || meet || cap(e.joins[at]) < total {
		size, copied = total, total
		if at >= 0 {
			size = min(total+total/4, MaxStringLength)
		}
		if !e.Charge(uint64(size)) {
			return e.stopped
		}
	}
	if total >= SmallText {
		if failure := e.Spend(uint64(copied) / ASCIIBytesPerUnit); failure.kind == _invalid_ {
			return failure
		}
	}
	var buffer []byte
	if size == total && len(parts) == 2 { // thường nhất, và phép + của Go không xoá trắng chỗ nó sắp ghi
		buffer = unsafe.Slice(unsafe.StringData(first+last), total)
	} else {
		if size == 0 {
			buffer = e.joins[at]
		} else {
			buffer = append(make([]byte, 0, size), first...)
		}
		for _, part := range parts[1:] {
			buffer = append(buffer, part.rawText()...)
		}
	}
	joined := unsafe.String(unsafe.SliceData(buffer), total)
	if meet { // một nửa cao và một nửa thấp gặp nhau ở chỗ nối thành lại ký tự của chúng
		return String(mergeSurrogates(joined))
	}
	if total >= SmallText {
		if at < 0 {
			at, e.nextJoin = e.nextJoin, (e.nextJoin+1)%len(e.joins)
		}
		e.joins[at] = buffer
	}
	return String(joined)
}

// joinOf là vùng byte mà s là cả chuỗi của nó, -1 khi không có.
func (e *Execution) joinOf(s string) int {
	if len(s) < SmallText {
		return -1
	}
	for i, buffer := range e.joins {
		if len(buffer) == len(s) && unsafe.SliceData(buffer) == unsafe.StringData(s) {
			return i
		}
	}
	return -1
}

// surrogatesMeet là a tận cùng bằng một nửa cao và b mở đầu bằng một nửa thấp: nối lại thì hai nửa là một ký tự.
func surrogatesMeet(a, b string) bool {
	if len(a) < 3 || len(b) < 3 || a[len(a)-3] != 0xED || b[0] != 0xED {
		return false
	}
	high, okHigh := loneSurrogateAt(a, len(a)-3)
	low, okLow := loneSurrogateAt(b, 0)
	return okHigh && okLow && high < 0xDC00 && low >= 0xDC00
}
