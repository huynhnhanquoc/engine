package mapping

// KeyValue là bảng tra đa luồng từ K sang V: Get, Find, Has, Set, Delete, Clear, All, Len (của items). Làm tập hợp thì
// V là struct{} (không tốn byte nào): KeyValue[string, struct{}].
type KeyValue[K comparable, V any] struct {
	items[K, V]
}

// Value là KeyValue khoá chuỗi.
type Value[V any] = KeyValue[string, V]
