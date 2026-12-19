package global

import (
	"fmt"
	"unicode/utf8"

	"github.com/huynhnhanquoc/engine/core/runtime"
	"github.com/huynhnhanquoc/engine/core/value"
)

// Object của JavaScript: các hàm tĩnh đọc và ghi khoá (keys, values, entries, fromEntries, assign, hasOwn, is,
// groupBy, freeze, isFrozen), theo JavaScript, đối chiếu với node. Chữ của một object ({}.hasOwnProperty) là
// ObjectPrototype bên dưới; { ...o } là của máy, ở core/runtime; Object là tên toàn cục (17/12/2026), gọi xuống phép
// của máy (runtime.OwnEntries, Spread, HasOwn). Chỗ Kitwork khác: Object không gọi được (Object(x)); Object.assign không bọc
// một số, một chuỗi, một boolean thành object, và không ghi khoá lên thứ không giữ khoá (mảng, thời điểm, hàm);
// Object.isFrozen của thứ Kitwork không bao giờ ghi khoá lên (thời điểm, hàm, struct…) là lỗi, vì JavaScript để chúng
// mở. Thuần, không chạm gì ngoài lượt chạy: một bản dùng chung cho mọi nút. Cách làm ở dưới các chữ.
type Object struct{ value.Functions }

// Library là tên toàn cục của Object (value.Library).
func (*Object) Library() string { return "Object" }

// Keys là Object.keys(v).
func (*Object) Keys(m *runtime.Machine, v value.Value) value.Value { return keys(m, v) }

// Values là Object.values(v).
func (*Object) Values(m *runtime.Machine, v value.Value) value.Value {
	_, items, err := runtime.OwnEntries(m, v)
	if err != nil {
		return value.Error(err)
	}
	return value.ArrayOf(items)
}

// Entries là Object.entries(v): mỗi khoá một mảng [khoá, giá trị].
func (*Object) Entries(m *runtime.Machine, v value.Value) value.Value { return entries(m, v) }

// FromEntries là Object.fromEntries(entries): entries là một mảng, mỗi phần tử là một mảng hay một object có phần tử 0
// (khoá, đổi thành chữ) và 1 (giá trị). Thứ khác là lỗi, như TypeError của JavaScript: không đi qua được, hay một phần
// tử không phải object. Chuỗi đi qua được nhưng mỗi ký tự của nó không phải object: chỉ "" cho {}.
func (*Object) FromEntries(m *runtime.Machine, entries value.Value) value.Value {
	switch {
	case entries.IsString():
		if points := runtime.CodePoints(entries.String()); len(points) > 0 {
			return value.TypeError("iterator value %q is not an entry object", points[0].String())
		}
		return value.Object()
	case !entries.IsArray():
		return value.TypeError("%s is not iterable", entries.Describe())
	}
	out := value.Object()
	for i := 0; i < entries.Length(); i++ {
		var k, v value.Value
		switch entry := entries.Index(i); {
		case entry.IsArray():
			k, v = entry.Index(0), entry.Index(1)
		case entry.IsObject():
			k, _ = entry.Get("0")
			v, _ = entry.Get("1")
		default:
			return value.TypeError("iterator value %s is not an entry object", entry.Describe())
		}
		name, err := runtime.Text(m, k)
		if err != nil {
			return value.Error(err)
		}
		out.Set(name, v)
	}
	return out
}

// Assign là Object.assign(target, …sources): khoá riêng của từng nguồn, theo thứ tự, ghi lên target rồi trả target;
// nguồn null hay undefined bị bỏ qua. target null hay undefined là lỗi, như JavaScript. target là một số, một chuỗi,
// một boolean là lỗi: JavaScript bọc nó thành object, Kitwork không có object bọc. target là thứ khác không giữ khoá
// (mảng, thời điểm, hàm) mà có nguồn ghi khoá lên nó là lỗi; không có gì để ghi thì trả nó như JavaScript. Khoá ghi
// thêm lên target đếm ở đây: cửa struct chỉ đếm một kết quả mới, mà target là một đối số. Khai ...Value nên f.length là
// 0, JavaScript cho 2.
func (*Object) Assign(m *runtime.Machine, arguments ...value.Value) value.Value {
	target := value.Value{}
	if len(arguments) > 0 {
		target = arguments[0]
	}
	sources := arguments[min(1, len(arguments)):]
	switch {
	case target.IsNullish():
		return value.Error(runtime.ErrNullishObject)
	case target.IsNumber(), target.IsString(), target.IsBoolean():
		return value.TypeError("Object.assign cannot write keys on a %s: Kitwork has no object wrapping one", target.Typeof())
	}
	before := target.Count()
	for _, source := range sources {
		if target.IsObject() {
			if r := runtime.Spread(m, target, source, 0); r.IsInvalid() {
				return r
			}
			continue
		}
		if source.IsNullish() {
			continue
		}
		names, _, err := runtime.OwnEntries(m, source)
		if err != nil {
			return value.Error(err)
		}
		if len(names) > 0 {
			return value.TypeError("Object.assign cannot write keys on %s: only an object holds keys", describeKind(target))
		}
	}
	if grown := target.Count() - before; grown > 0 {
		if failure := m.Made(uint64(grown) * value.KeyBytes); failure.IsInvalid() {
			return failure
		}
	}
	return target
}

// HasOwn là Object.hasOwn(v, key): v null hay undefined là lỗi trước khi key được đổi thành chữ, như JavaScript.
func (*Object) HasOwn(m *runtime.Machine, v, key value.Value) value.Value {
	if v.IsNullish() {
		return value.Error(runtime.ErrNullishObject)
	}
	if v.HasHoles() {
		return value.Error(runtime.HolesRefused("Object.hasOwn(a, i)")) // lỗ không phải khoá của JavaScript
	}
	name, err := runtime.Text(m, key)
	if err != nil {
		return value.Error(err)
	}
	return value.Boolean(runtime.HasOwn(v, name))
}

// Is là Object.is(a, b): SameValue của JavaScript.
func (*Object) Is(_ *runtime.Machine, a, b value.Value) value.Value {
	return value.Boolean(sameValue(a, b))
}

// GroupBy là Object.groupBy(items, callback): một object mà khoá là thứ callback(phần tử, chỉ số) cho, đổi thành chữ
// như JavaScript đổi một khoá, mỗi khoá giữ mảng các phần tử của nó theo thứ tự. items là một mảng (đọc dần, nên phần
// tử callback thêm vào cũng được đi qua, như JavaScript) hay một chuỗi (từng ký tự); thứ khác không đi qua được.
func (*Object) GroupBy(m *runtime.Machine, items, callback value.Value) value.Value {
	if items.IsNullish() {
		return value.Error(runtime.ErrNullishObject)
	}
	if !callback.IsFunction() {
		return value.Error(notAFunction(callback))
	}
	var walked []value.Value
	switch {
	case items.IsArray():
	case items.IsString():
		if failure := m.Room(uint64(utf8.RuneCountInString(items.String())) * value.ItemBytes); failure.IsInvalid() {
			return failure
		}
		walked = runtime.CodePoints(items.String())
	default:
		return value.TypeError("%s is not iterable", items.Describe())
	}
	groups := value.Object()
	defer m.LetGo(m.Keep(runtime.Kept{Items: &[]value.Value{groups}})) // các nhóm đã làm: máy thấy chúng khi callback chạy
	for i := 0; ; i++ {
		var item value.Value
		if items.IsArray() {
			if i >= items.Length() {
				return groups
			}
			item = items.Index(i)
		} else {
			if i >= len(walked) {
				return groups
			}
			item = walked[i]
		}
		got := m.Callback(callback, item, value.Number(float64(i)))
		if got.IsInvalid() {
			return got
		}
		name, err := runtime.Text(m, got)
		if err != nil {
			return value.Error(err)
		}
		if group, found := groups.Get(name); found {
			group.Push(item)
		} else {
			groups.Set(name, value.Array(item))
		}
	}
}

// Freeze là Object.freeze(v): object và mảng đóng băng (nông, value.Freeze) rồi trả chính nó; giá trị khác trả nguyên,
// như JavaScript trả một giá trị nguyên thuỷ. bytes có phần tử là lỗi như JavaScript (một Uint8Array có phần tử không
// đóng băng được). Thời điểm, hàm, struct của engine: Kitwork không ghi khoá lên chúng, không có gì để đóng băng.
func (*Object) Freeze(_ *runtime.Machine, v value.Value) value.Value {
	if v.IsBytes() && len(v.Bytes()) > 0 {
		return value.TypeError("cannot freeze array buffer views with elements")
	}
	return v.Freeze()
}

// IsFrozen là Object.isFrozen(v): object và mảng là dấu của chúng; giá trị nguyên thuỷ là true, như JavaScript. Dữ liệu
// dùng chung (value.FreezeShared, thứ boot dựng) là lỗi: Kitwork đóng băng nó, JavaScript để nó mở. Thời điểm, bytes,
// hàm là lỗi: Kitwork không ghi khoá lên chúng, JavaScript để chúng mở (Object.isFrozen(new Date()) là false), nên
// không câu trả lời nào đúng ở cả hai. Một struct của engine (Math) không phải dữ liệu.
func (*Object) IsFrozen(_ *runtime.Machine, v value.Value) value.Value {
	switch {
	case v.IsShared():
		return value.TypeError("Object.isFrozen: Kitwork froze this %s because every run shares it (it was made as the site "+
			"booted), where JavaScript leaves it open, so neither answer is true of both", v.Describe())
	case v.IsObject(), v.IsArray():
		return value.Boolean(v.IsFrozen())
	case v.IsNullish(), v.IsNumber(), v.IsBoolean(), v.IsString():
		return value.Boolean(true)
	case v.IsStruct():
		return value.Error(fmt.Errorf("Object.isFrozen: %w", runtime.NotData(v)))
	}
	kind := "a time"
	switch {
	case v.IsBytes():
		kind = "bytes"
	case v.IsFunction():
		kind = "a function"
	}
	return value.TypeError("Object.isFrozen: Kitwork never writes keys on %s and JavaScript leaves it open, so neither answer is true of both: ask it of an object or an array", kind)
}

// ObjectPrototype là chữ mọi giá trị có, như Object.prototype của JavaScript (18/12/2026, dời từ bảng của core/runtime):
// máy tìm ở đây sau cùng, sau khoá riêng của object và chữ của loại, nên chữ cùng tên của loại thắng ((5).toString()
// viết số). Mọi giá trị trừ null và undefined.
type ObjectPrototype struct{}

// HasOwnProperty là v.hasOwnProperty(key): khoá của object; chỉ số và "length" của mảng và chuỗi. Một mảng còn dấu lỗ
// là lỗi: JavaScript nói lỗ không phải khoá.
func (*ObjectPrototype) HasOwnProperty(m *runtime.Machine, this, key value.Value) value.Value {
	if this.IsArray() {
		if refused := refusesHoles(this, "hasOwnProperty"); refused.IsInvalid() {
			return refused
		}
	}
	text, err := runtime.Text(m, key)
	if err != nil {
		return value.Error(err)
	}
	return value.Boolean(runtime.HasOwn(this, text))
}

// ToString là Object.prototype.toString: "[object Object]" của một object; loại khác đổi như String(v).
func (*ObjectPrototype) ToString(m *runtime.Machine, this value.Value) value.Value {
	if this.IsObject() {
		return value.String("[object Object]")
	}
	return runtime.ToString(m, this)
}

// ValueOf là v.valueOf(): chính v.
func (*ObjectPrototype) ValueOf(_ *runtime.Machine, this value.Value) value.Value { return this }

// Cách làm của Object (object.go): mỗi hàm một chữ, chép từ core/runtime/object.go (17/12/2026; nay core/runtime), đếm năng lượng và
// byte trên máy. Khoá riêng của một giá trị, { ...o }, luật lỗ là của ngôn ngữ, gọi xuống core/runtime.

// pairUnits là một cặp [khoá, giá trị] Object.entries làm ra (một mảng hai phần tử: ≈80 ns cả quét của GC).
const pairUnits = 25

// keys là Object.keys(v).
func keys(m *runtime.Machine, v value.Value) value.Value {
	names, _, err := runtime.OwnEntries(m, v)
	if err != nil {
		return value.Error(err)
	}
	out := make([]value.Value, len(names))
	for i, name := range names {
		out[i] = value.String(name)
	}
	return value.ArrayOf(out)
}

// entries là Object.entries(v): mỗi khoá một mảng [khoá, giá trị].
func entries(m *runtime.Machine, v value.Value) value.Value {
	names, items, err := runtime.OwnEntries(m, v)
	if err != nil {
		return value.Error(err)
	}
	pairs := uint64(len(names)) * (value.MadeBytes + 2*value.ItemBytes) // mỗi khoá một mảng hai phần tử, bên trong kết quả
	if failure := m.Room(pairs + uint64(len(names))*value.ItemBytes); failure.IsInvalid() {
		return failure
	}
	if failure := m.Spend(uint64(len(names)) * pairUnits); failure.IsInvalid() {
		return failure
	}
	out := make([]value.Value, len(names))
	for i, name := range names {
		out[i] = value.Array(value.String(name), items[i])
	}
	if failure := m.Made(pairs); failure.IsInvalid() {
		return failure
	}
	return value.ArrayOf(out)
}

// describeKind là loại của v có mạo từ, cho lời báo: "an array", "a function".
func describeKind(v value.Value) string {
	name := v.Describe()
	if name == "array" || name == "object" || name == "undefined" {
		return "an " + name
	}
	return "a " + name
}
