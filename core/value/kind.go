package value

// kind là loại của một Value. Nó không ra khỏi gói: chương trình hỏi Typeof, Go hỏi IsNumber.
type kind uint8

const (
	// --- Rỗng (v.kind <= null) ---
	undefined kind = iota // 0: undefined (Value{} mặc định)
	null                  // 1: null

	// --- Nguyên thuỷ 64-bit: giữ trong Value.number, không cấp phát Heap (v.kind <= datetime) ---
	number   // 2: float64 (bit IEEE-754 trong Value.number)
	boolean  // 3: bool (0 hoặc 1 trong Value.number)
	datetime // 4: time.Time (nanosecond từ 1970 UTC trong Value.number)

	// --- Dữ liệu tham chiếu: giữ trong Value.data ---
	text   // 5: string
	bytes  // 6: []byte
	object // 7: *properties (khoá và giá trị theo thứ tự thêm vào; object.go)
	array  // 8: *list (các phần tử; array.go)

	// --- Thực thể & Hàm của Engine: giữ trong Value.data ---
	structure // 9: con trỏ tới một struct của engine (Application, Website, RequestContext, Decision, Schema, Query…)
	function  // 10: thứ runtime chạy (hàm Go hoặc hàm JS chờ kích hoạt); value chỉ mang nó

	// --- Lỗi: giữ trong Value.data ---
	invalid // 11: error của Go, lời báo tiếng Anh: Invalid tạo bằng fmt.Errorf, Error nhận thẳng một error; Fail thêm mã, Within thêm chỗ (error.go)
)

// Typeof là chữ typeof của JavaScript cho v. Những loại JavaScript không có (datetime, bytes, structure,
// invalid) là "object", như một Date.
func (v Value) Typeof() string {
	switch v.kind {
	case undefined:
		return "undefined"
	case number:
		return "number"
	case boolean:
		return "boolean"
	case text:
		return "string"
	case function:
		return "function"
	}
	return "object"
}

// Describe là loại của v cho lời báo: Typeof, trừ null và mảng, vì typeof của cả hai là "object" và lời báo
// "cannot set property of object" khi v là null thì đọc sai. Runtime, global dùng chung nó (18/12/2026; trước đó mỗi
// gói một bản).
func (v Value) Describe() string {
	switch v.kind {
	case null:
		return "null"
	case array:
		return "array"
	}
	return v.Typeof()
}
