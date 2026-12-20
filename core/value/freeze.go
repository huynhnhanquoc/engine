package value

import (
	"reflect"
	"unsafe"
)

// Đóng băng (Object.freeze): một object hay mảng đã đóng băng không thêm, sửa, gỡ khoá hay phần tử nào nữa: Set,
// Delete, Push, SetIndex, Splice của nó là lỗi, lời báo như TypeError của JavaScript. Đóng băng nông, như JavaScript:
// object, mảng bên trong vẫn mở. Không mở lại được. Dấu nằm cạnh các phần tử (object.go, array.go), nên mọi bản chép
// của Value thấy nó; một thứ đã đóng băng chỉ được đọc, nên mọi lượt chạy đọc nó cùng lúc được.
//
// Dữ liệu dùng chung (FreezeShared) là thứ engine đóng băng, không phải chương trình: phần cấp cao nhất của mỗi file một
// site chạy một lần lúc boot, rồi mọi request, của mọi người dùng, cùng lúc đọc thứ nó dựng (engine2/docs/language.md
// mục 1.7). Engine đóng băng sâu nó sau boot: một request ghi vào nó là lỗi nói vì sao và cách viết thay (ghi vào một
// bản chép), không phải lời của JavaScript, vì ở JavaScript nó mở; Object.isFrozen của nó cũng vậy (core/global).

// Freeze đóng băng v rồi trả v: object và mảng mang dấu từ đây; loại khác không có gì để ghi, trả nguyên. Đóng băng lại
// một thứ đã đóng băng không ghi gì: thứ ấy có thể đang được nhiều lượt chạy đọc cùng lúc, ghi lại dấu là một cuộc đua
// dữ liệu (engine2, 05/11/2026).
func (v Value) Freeze() Value {
	switch v.kind {
	case _object_:
		v.freezeObject()
	case _array_:
		v.freezeArray()
	}
	return v
}

// IsFrozen là v là object hay mảng đã đóng băng, bởi chương trình hay bởi engine.
func (v Value) IsFrozen() bool {
	switch v.kind {
	case _object_:
		return v.objectFrozen()
	case _array_:
		return v.arrayFrozen()
	}
	return false
}

// Sharer là thứ một hàm (Function) hay một struct (Struct) mang mà còn giữ giá trị bên trong: các biến một closure của
// runtime giữ, trạng thái của một struct của bản thiết kế. FreezeShared gọi Share của nó: nó bật dấu shared của chính
// nó (từ đó bảng chữ từ chối mọi chữ của nó, RULES.md luật 4) và trả các giá trị nó giữ, để FreezeShared đóng băng
// tiếp. Struct trả value.Held(x) mỗi lần, không trả sớm khi dấu đã bật: cha có thể đã Seal nó (bật dấu) trước khi file
// nạp xong, mà những gì nó giữ vẫn phải đóng băng ở cuối. Một struct với tới được theo hai đường chỉ được đi qua một
// lần: FreezeShared nhớ nó. Closure thì tự nhớ (lần sau trả nil).
type Sharer interface {
	Share() []Value
}

// FreezeShared đóng băng sâu v như dữ liệu dùng chung rồi trả v: v, mọi object và mảng nó giữ, tới bất kỳ độ sâu nào,
// và những gì các Sharer (closure, struct) nó với tới giữ. Đi bằng một danh sách chờ, không đệ quy, nên một mảng lồng
// trăm nghìn tầng không tràn ngăn xếp; thứ đã dùng chung không đi lại, nên một vòng (object chứa chính nó, hai struct
// giữ nhau) dừng. Thứ chương trình đã Object.freeze cũng thành dùng chung, và những gì nó giữ cũng đóng băng. Engine
// gọi nó một lần, ở cuối vm.Run, khi file đã chạy xong và trước khi lượt nào đọc: chính nó ghi dấu, không chạy cùng
// lúc với một lượt đọc.
func (v Value) FreezeShared() Value {
	pending := []Value{v}
	var seen map[any]bool // struct Sharer đã đi qua; chỉ tạo khi gặp struct đầu tiên
	for len(pending) > 0 {
		item := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		switch item.kind {
		case _object_:
			pending = item.shareObject(pending)
		case _array_:
			pending = item.shareArray(pending)
		case _function_, _structure_:
			sharer, ok := item.data.(Sharer)
			if !ok {
				continue
			}
			if item.kind == _structure_ {
				if seen == nil {
					seen = map[any]bool{}
				}
				if seen[item.data] {
					continue
				}
				seen[item.data] = true
			}
			pending = append(pending, sharer.Share()...)
		}
	}
	return v
}

// IsShared là v là object hay mảng dùng chung (FreezeShared): engine đóng băng nó, không phải chương trình.
func (v Value) IsShared() bool {
	switch v.kind {
	case _object_:
		return v.objectShared()
	case _array_:
		return v.arrayShared()
	}
	return false
}

// Held là mọi giá trị một struct giữ, để Share của nó trả mà không liệt kê tay từng trường: return value.Held(w). Đọc
// mọi trường, viết thường cũng vậy (struct của module giữ trường viết thường, RULES.md luật 4), theo thứ tự khai:
//   - Value và []Value: lấy;
//   - con trỏ tới một struct là Sharer (website trong application): lấy chính nó như một Struct, để FreezeShared gọi
//     Share của nó;
//   - con trỏ tới struct khác (*Route trong router), struct nằm trong, mảng hay slice các thứ ấy: đi vào, mỗi con trỏ
//     một lần (một vòng dừng);
//   - interface, map, hàm Go, kênh: bỏ qua. Bản thiết kế chỉ giữ dữ liệu của bản thiết kế (luật 4), nên không có gì
//     cần với tới qua chúng.
//
// structure là con trỏ tới struct hay một struct; khác thì nil. Dùng reflect (và unsafe để đọc trường viết thường): gọi
// một lần mỗi struct ở cuối lượt nạp, không phải mỗi request.
func Held(structure any) []Value {
	v := reflect.ValueOf(structure)
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || v.Elem().Kind() != reflect.Struct {
			return nil
		}
		v = v.Elem()
	case reflect.Struct:
		copied := reflect.New(v.Type()).Elem() // một struct truyền theo giá trị không có địa chỉ: chép để đọc được
		copied.Set(v)
		v = copied
	default:
		return nil
	}
	var held []Value
	heldIn(v, &held, map[any]bool{v.Addr().Interface(): true}) // chính nó: một trường trỏ về nó dừng
	return held
}

var sharerType = reflect.TypeFor[Sharer]()

// heldIn thêm vào held những gì struct v (có địa chỉ) giữ, theo luật của Held.
func heldIn(v reflect.Value, held *[]Value, seen map[any]bool) {
	for i := range v.NumField() {
		heldField(readable(v.Field(i)), held, seen)
	}
}

// heldField thêm vào held những gì một trường (hay một phần tử của mảng, slice) giữ.
func heldField(field reflect.Value, held *[]Value, seen map[any]bool) {
	switch field.Type() {
	case valueType:
		*held = append(*held, field.Interface().(Value))
		return
	case listType:
		*held = append(*held, field.Interface().([]Value)...)
		return
	}
	switch field.Kind() {
	case reflect.Pointer:
		if field.IsNil() || field.Elem().Kind() != reflect.Struct {
			return
		}
		pointer := field.Interface()
		if seen[pointer] {
			return
		}
		seen[pointer] = true
		if field.Type().Implements(sharerType) {
			*held = append(*held, wrapDynamicStruct(pointer))
			return
		}
		heldIn(field.Elem(), held, seen)
	case reflect.Struct:
		heldIn(field, held, seen)
	case reflect.Slice, reflect.Array:
		switch field.Type().Elem().Kind() {
		case reflect.Pointer, reflect.Struct:
			for j := range field.Len() {
				heldField(readable(field.Index(j)), held, seen)
			}
		}
	}
}

// readable trả field đọc được bằng Interface(), kể cả khi nó là trường viết thường của một package khác. field phải có
// địa chỉ: trường của một struct có địa chỉ, phần tử của một slice hay của một mảng có địa chỉ.
func readable(field reflect.Value) reflect.Value {
	if field.CanInterface() {
		return field
	}
	return reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
}
