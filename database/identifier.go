package database

import (
	"crypto/rand"
	"encoding/hex"
	shuffle "math/rand/v2"
	"time"
)

// Hai khoá engine sinh ngoài số đếm của SQLite: id("uuid") và id("kitwork"). Cả hai có thời điểm đứng trước, nên so chữ
// là so lúc tạo.

// uuidV7 là một UUID bản 7 (RFC 9562): 48 bit mili giây rồi 74 bit ngẫu nhiên.
func uuidV7(now time.Time) string {
	var b [16]byte
	rand.Read(b[6:]) // không bao giờ lỗi (Go 1.24)
	for i, ms := 5, uint64(now.UnixMilli()); i >= 0; i, ms = i-1, ms>>8 {
		b[i] = byte(ms)
	}
	b[6], b[8] = 0x70|b[6]&0x0f, 0x80|b[8]&0x3f
	t := hex.EncodeToString(b[:])
	return t[:8] + "-" + t[8:12] + "-" + t[12:16] + "-" + t[16:20] + "-" + t[20:]
}

const (
	kitAlphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	// kitTime là số ký tự đầu của một KitID giữ thời điểm: 36·35·…·24 là tích lớn nhất còn vừa 64 bit.
	kitTime = 13
)

// kitEpoch là mốc thời gian của mọi KitID đã có (engine đầu tiên, engine2): đổi nó là đổi thứ tự.
var kitEpoch = time.Date(2025, 12, 16, 8, 35, 0, 0, time.UTC)

// kitID là 36 ký tự 0-9a-z, mỗi ký tự đúng một lần: 13 ký tự đầu là nano giây từ kitEpoch, 23 ký tự
// còn lại xáo ngẫu nhiên, nên hai khoá cùng lúc vẫn khác nhau.
func kitID(now time.Time) string {
	t := uint64(max(now.Sub(kitEpoch), 0))
	var places [kitTime]uint64
	for i := kitTime - 1; i >= 0; i-- {
		base := uint64(len(kitAlphabet) - i)
		places[i], t = t%base, t/base
	}
	id := []byte(kitAlphabet)
	for i, place := range places { // ký tự thứ place trong những ký tự còn lại lên đứng ở i, thứ tự phần còn lại giữ nguyên
		at := i + int(place)
		c := id[at]
		copy(id[i+1:at+1], id[i:at])
		id[i] = c
	}
	rest := id[kitTime:]
	shuffle.Shuffle(len(rest), func(a, b int) { rest[a], rest[b] = rest[b], rest[a] })
	return string(id)
}
