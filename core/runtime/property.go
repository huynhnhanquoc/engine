package runtime

import (
	"strconv"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Đọc và ghi thuộc tính của JavaScript: v.key, v[key], v.key = x. Struct của engine đọc qua Member (invoke.go).

// Get là v[key] trên máy run: khoá của v như own đọc, rồi một phương thức đọc ra không gọi ("a".toUpperCase) là một hàm
// không gắn với v (readMethod), như JavaScript. Khoá không có là undefined, hay lỗi khi chỉ JavaScript có tên ấy (absent);
// đọc trên undefined hay null là TypeError.
func Get(run *Machine, v value.Value, key string) value.Value {
	if item, found := own(v, key); found {
		return item
	}
	if HasMethod(run, v, key) {
		return value.Function(readMethod{owner(v, key), key})
	}
	return absent(v, key)
}

// own là khoá của v không cần máy: khoá riêng của object; "length" và chỉ số của mảng và chuỗi (chỉ số của chuỗi là
// một đơn vị UTF-16, như JavaScript); "name" và "length" của hàm; khoá của một tên toàn cục (Math.PI) và khoá tĩnh (Number.MAX_SAFE_INTEGER).
// found true cả khi v là lỗi (lỗi ấy) hay null, undefined (TypeError).
func own(v value.Value, key string) (value.Value, bool) {
	switch {
	case v.IsInvalid():
		return v, true
	case v.IsNullish():
		return value.TypeError("cannot read properties of %s (reading %q)", v.Describe(), key), true
	}
	if library, ok := libraryOf(v); ok { // Number.isInteger, Number.MAX_SAFE_INTEGER
		if item, found := libraryMember(library, key); found {
			return item, true
		}
	}
	switch {
	case v.IsObject():
		if item, found := v.Get(key); found {
			return item, true
		}
	case v.IsArray():
		if key == "length" {
			return v.Length(), true
		}
		if i, ok := arrayIndex(key); ok {
			if i < v.Len() {
				return v.Index(i), true
			}
			return value.Undefined(), true
		}
	case v.IsString():
		if key == "length" {
			return v.Length(), true
		}
		if i, ok := arrayIndex(key); ok {
			if unit, found := v.UnitAt(i); found {
				return value.FromUnit(unit), true
			}
			return value.Undefined(), true
		}
	case v.IsFunction():
		f, ok := v.Function().(signature)
		if ok && key == "name" {
			if c, closure := f.(*Closure); closure && c.function.Unnamed {
				return value.TypeError("a function written as { [k]: … } has no name in Kitwork, and JavaScript names it by its key: keep the key beside it"), true
			}
			return value.String(f.Name()), true
		}
		if ok && key == "length" {
			return value.Number(float64(f.Length())), true
		}
	}
	return value.Value{}, false
}

// signature là một hàm nói được f.name và f.length của nó: Closure, Native, readMethod.
type signature interface {
	Name() string
	Length() int
}

// set là v[key] = item: một khoá của object; một chỉ số đã có của mảng. Object hay mảng đã đóng băng, hay dùng chung
// từ lúc boot, từ chối như value từ chối. Ghi lên một chuỗi, một số, một tên toàn cục, undefined, null là TypeError,
// như JavaScript trong một module (luôn strict). Đổi length của mảng chưa có.
func set(v value.Value, key string, item value.Value) value.Value {
	switch {
	case v.IsInvalid():
		return v
	case item.IsInvalid():
		return item
	case v.IsNullish():
		return value.TypeError("cannot set properties of %s (setting %q)", v.Describe(), key)
	case v.IsObject():
		return v.Set(key, item)
	case v.IsArray():
		if key == "length" {
			return value.TypeError("cannot set the length of an array: write a.splice(n) to shorten it")
		}
		if i, ok := arrayIndex(key); ok {
			if i == v.Len() {
				return v.Push(item)
			}
			return v.SetIndex(i, item)
		}
		return value.TypeError("cannot set property %q of an array: an array holds items by index", key)
	}
	return value.TypeError("cannot create property %q on %s", key, v.Describe())
}

// remove là delete v[key]: gỡ một khoá của object; khoá không có thì không làm gì. Object đã đóng băng hay dùng chung
// từ chối như value từ chối. Gỡ một phần tử của mảng để lại một lỗ, mà mảng của Kitwork không có lỗ: lỗi. Khoá của một
// chuỗi hay của một tên toàn cục, và null, undefined, là TypeError như JavaScript.
func remove(v value.Value, key string) value.Value {
	switch {
	case v.IsNullish():
		return value.TypeError("cannot delete properties of %s (deleting %q)", v.Describe(), key)
	case v.IsObject():
		return v.Delete(key)
	case !HasOwn(v, key):
		return v
	case v.IsArray() && key != "length":
		return value.TypeError("cannot delete item %s of an array, it would leave a hole: write a.splice(%s, 1) to take it out", key, key)
	}
	return value.TypeError("cannot delete property %q of %s", key, v.Describe())
}

// arrayIndex là key viết như một chỉ số của mảng: "0", "12", không số 0 đứng đầu, không dấu, nhỏ hơn 2^31.
func arrayIndex(key string) (int, bool) {
	if key == "" || len(key) > 10 || (len(key) > 1 && key[0] == '0') {
		return 0, false
	}
	n := 0 // không qua strconv: ParseUint cấp một lỗi cho mỗi khoá không phải số
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	if n >= 1<<31 {
		return 0, false
	}
	return n, true
}

// HasOwn là v có khoá riêng key không: khoá của object; chỉ số và "length" của mảng và chuỗi; "name", "length" của hàm; khoá của một tên toàn
// cục (Object.hasOwn(Math, "PI")).
func HasOwn(v value.Value, key string) bool {
	switch {
	case v.IsObject():
		_, found := v.Get(key)
		return found
	case v.IsArray():
		return key == "length" || isIndexBelow(key, v.Len())
	case v.IsString():
		return key == "length" || isIndexBelow(key, v.UnitCount())
	}
	if library, ok := libraryOf(v); ok {
		if has, _ := libraryHas(library, key); has {
			return true
		}
	}
	if v.IsFunction() && (key == "name" || key == "length") {
		return true
	}
	if v.IsStruct() { // Math.PI, Math.max: khoá và chữ của một struct là của riêng nó
		words := value.WordsOfValue(v)
		_, isKey := words.Key(key)
		_, isWord := words.Word(key)
		return isKey || isWord
	}
	return false
}

// isIndexBelow là key viết đúng một chỉ số từ 0 tới dưới length ("01" không phải).
func isIndexBelow(key string, length int) bool {
	if key == "" || len(key) > 10 || (key[0] == '0' && len(key) > 1) {
		return false
	}
	n := 0
	for i := 0; i < len(key); i++ {
		if key[i] < '0' || key[i] > '9' {
			return false
		}
		n = n*10 + int(key[i]-'0')
	}
	return n < length
}

// Phần ngôn ngữ của Object: khoá riêng của một giá trị (OwnEntries), { ...source } (Spread), các ký tự của một chuỗi.
// Các tên tĩnh (Object.keys, assign, groupBy…) nằm ở core/global (17/12/2026). Khoá riêng của một mảng và một chuỗi là
// các chỉ số của nó (một chuỗi tính theo đơn vị UTF-16, như "😀" có hai); loại khác (số, thời điểm, hàm…) không có khoá.

// ErrNullishObject là TypeError của JavaScript khi một hàm của Object cần một object và nhận null hay undefined.
var ErrNullishObject = value.Errorf(value.TypeCode, "cannot convert undefined or null to object")

// OwnEntries là các khoá riêng của v và giá trị của chúng, như Object.keys, values, entries đi qua: khoá của một object
// theo thứ tự của nó; chỉ số của một mảng; chỉ số của một chuỗi, mỗi đơn vị UTF-16 là một chuỗi; không có gì cho loại
// khác. null và undefined là lỗi, như JavaScript; một struct của engine cũng vậy: nó không phải dữ liệu.
func OwnEntries(run *value.Execution, v value.Value) ([]string, []value.Value, error) {
	switch {
	case v.HasHoles():
		return nil, nil, value.HolesRefused("Object.keys(a), values, entries, assign") // lỗ không phải khoá của JavaScript
	case v.IsNullish():
		return nil, nil, ErrNullishObject
	case v.IsStruct():
		return nil, nil, NotData(v)
	case v.IsObject():
		keys := v.Keys()
		if failure := run.Spend(uint64(len(keys)) * keyUnits); failure.IsInvalid() {
			return nil, nil, failure.Error()
		}
		items := make([]value.Value, len(keys))
		for i, key := range keys {
			items[i], _ = v.Get(key)
		}
		return keys, items, nil
	case v.IsArray():
		items := v.Items()
		keys := make([]string, len(items))
		for i := range items {
			keys[i] = strconv.Itoa(i)
		}
		return keys, items, nil
	case v.IsString():
		us := v.Units()
		keys, items := make([]string, len(us)), make([]value.Value, len(us))
		for i, unit := range us {
			keys[i], items[i] = strconv.Itoa(i), value.FromUnit(unit)
		}
		return keys, items, nil
	}
	return nil, nil, nil
}

// Spread viết các khoá riêng của source vào object target rồi trả target: CopyDataProperties của JavaScript, việc của
// { ...source } và của mỗi nguồn Object.assign. source null hay undefined không có gì; một object viết khoá của nó
// (value.Assign: target chưa có khoá thì mượn khoá của source, chỉ chép giá trị, với chỗ cho room giá trị nữa); một mảng,
// một chuỗi viết các chỉ số của nó (OwnEntries); một struct của engine, một mảng có lỗ là lỗi; loại khác không có khoá.
// target đã đóng băng mà source có khoá là lỗi ở khoá đầu tiên, như JavaScript. Bộ đếm byte là của bên gọi (MAKE, hay
// Object.assign: core/global).
func Spread(run *value.Execution, target, source value.Value, room int) value.Value {
	if source.IsObject() {
		n := uint64(source.Count())
		units := n * writeKeyUnits
		if target.Count() == 0 && !target.IsFrozen() {
			units = n * copyKeyUnits // mượn khoá: chỉ chép giá trị
		}
		if failure := run.Spend(units); failure.IsInvalid() {
			return failure
		}
		return target.Assign(source, room)
	}
	if source.IsNullish() {
		return target
	}
	keys, items, err := OwnEntries(run, source)
	if err != nil {
		return value.Error(err)
	}
	if failure := run.Spend(uint64(len(keys)) * writeKeyUnits); failure.IsInvalid() {
		return failure
	}
	for i, key := range keys {
		if written := target.Set(key, items[i]); written.IsInvalid() {
			return written // target đã đóng băng: JavaScript ném ở khoá đầu tiên nó ghi
		}
	}
	return target
}

// CodePoints là các ký tự của s như for…of đi qua một chuỗi: một cặp là một ký tự, một nửa cặp đứng một mình là một ký
// tự của riêng nó.
func CodePoints(s string) []value.Value {
	var out []value.Value
	for i := 0; i < len(s); {
		size := 3
		if _, lone := value.String(s).LoneSurrogateAt(i); !lone {
			_, size = utf8.DecodeRuneInString(s[i:])
		}
		out = append(out, value.String(value.Copied(s[i:i+size])))
		i += size
	}
	return out
}

// NotData là lỗi của một struct của engine dùng như dữ liệu (Object.keys, JSON.stringify): một thư viện thì nêu tên.
func NotData(v value.Value) error {
	if library, ok := v.Struct().(value.Library); ok {
		return value.Errorf(value.TypeCode, "%s is a library, not data", library.Library())
	}
	return value.Errorf(value.TypeCode, "a struct of the engine is not data")
}

// read là Get của một lượt chạy: như Get, và đọc một chuỗi dài (độ dài của nó, một chỉ số của nó) đi bằng con trỏ
// mà lượt chạy nhớ (value.TextMemo), tốn năng lượng theo phần đã đi. Lỗi ENERGY_LIMIT khi hết.
func read(run *Machine, v value.Value, key string) value.Value {
	if !v.IsString() || len(v.String()) < value.SmallText {
		return Get(run, v, key)
	}
	var local value.TextMemo
	t := run.Cursor(v.String(), &local) // một lượt chạy nhớ nó: lần sau O(1), s[i] lần lượt đi tiếp (TextMemo)
	var result value.Value
	if key == "length" {
		result = value.Number(float64(t.Length()))
	} else if i, ok := arrayIndex(key); ok {
		result = value.Undefined()
		if unit, ok := t.UnitAt(i); ok {
			result = value.FromUnit(unit)
		}
	} else {
		return Get(run, v, key)
	}
	if failure := run.Spend(t.Take()); failure.IsInvalid() {
		return failure
	}
	return result
}
