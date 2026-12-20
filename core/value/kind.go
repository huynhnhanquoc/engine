package value

// kind là loại của một Value. Nó không ra khỏi gói: chương trình hỏi Typeof, Go hỏi IsNumber.
type kind uint8

const (
	// --- Rỗng (v.kind <= _null_) ---
	_undefined_ kind = iota // 0: undefined (Value{} mặc định)
	_null_                  // 1: null

	// --- Nguyên thuỷ 64-bit: giữ trong Value.number, không cấp phát Heap (v.kind <= _datetime_) ---
	_number_   // 2: float64 (bit IEEE-754 trong Value.number)
	_boolean_  // 3: bool (0 hoặc 1 trong Value.number)
	_datetime_ // 4: time.Time (nanosecond từ 1970 UTC trong Value.number)

	// --- Dữ liệu tham chiếu: giữ trong Value.data ---
	_text_   // 5: string
	_bytes_  // 6: []byte
	_object_ // 7: *properties (khoá và giá trị theo thứ tự thêm vào; object.go)
	_array_  // 8: *list (các phần tử; array.go)

	// --- Thực thể & Hàm của Engine: giữ trong Value.data ---
	_structure_ // 9: con trỏ tới một struct của engine (Application, Website, RequestContext, Decision, Schema, Query…)
	_function_  // 10: thứ runtime chạy (hàm Go hoặc hàm JS chờ kích hoạt); value chỉ mang nó

	// --- Lỗi: giữ trong Value.data ---
	_invalid_ // 11: error của Go, lời báo tiếng Anh: Invalid tạo bằng fmt.Errorf, Error nhận thẳng một error; Fail thêm mã, Within thêm chỗ (error.go)
)
