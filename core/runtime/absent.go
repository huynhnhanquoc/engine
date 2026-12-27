package runtime

import "github.com/huynhnhanquoc/engine/core/value"

// Tên JavaScript có mà Kitwork không có (27/12/2026, bài học của engine2: docs/language.md mục 4.4). Đọc một tên như vậy
// là TypeError, như gọi nó: undefined là một giá trị khác JavaScript mà không ai báo, "abc".match ? 1 : 2 ra 2. Tên không
// bên nào có ("abc".map) vẫn là undefined, như JavaScript.

// absent là v.name khi v không có name: undefined, hay lỗi khi JavaScript có tên ấy ở loại của v.
func absent(v value.Value, name string) value.Value {
	kind := kindOf(v)
	what, missing := kindNames[kind+1], onlyJavaScript(kind, name)
	if library, ok := libraryOf(v); ok { // hai tên tĩnh duy nhất; Math, Object là struct, thiếu tên thì lỗi ở readWord
		what = value.WordsOfValue(library).Name()
		missing = missing || what == "Array" && name == "fromAsync" || what == "String" && name == "raw"
	}
	if !missing {
		return value.Undefined()
	}
	return value.TypeError("%s has no %q in Kitwork, and it has one in JavaScript", what, name)
}

// onlyJavaScript là name là một tên như vậy của loại kind; switch đầu là của mọi loại (Object.prototype). Mỗi tên là một
// dòng của prototype trong node mà Kitwork không có chữ: thêm chữ thì bỏ tên ấy ở đây.
func onlyJavaScript(kind int, name string) bool {
	switch name {
	case "constructor", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "__proto__", "__defineGetter__",
		"__defineSetter__", "__lookupGetter__", "__lookupSetter__":
		return true
	}
	switch kind {
	case kindString:
		switch name {
		case "localeCompare", "match", "matchAll", "normalize", "search", "toLocaleLowerCase", "toLocaleUpperCase", "anchor",
			"big", "blink", "bold", "fixed", "fontcolor", "fontsize", "italics", "link", "small", "strike", "sub", "sup":
			return true
		}
	case kindArray:
		return name == "entries" || name == "keys" || name == "values"
	case kindTime:
		switch name {
		case "getDate", "getDay", "getFullYear", "getHours", "getMilliseconds", "getMinutes", "getMonth", "getSeconds",
			"getTimezoneOffset", "getUTCDate", "getUTCDay", "getUTCFullYear", "getUTCHours", "getUTCMilliseconds",
			"getUTCMinutes", "getUTCMonth", "getUTCSeconds", "getYear", "setDate", "setFullYear", "setHours",
			"setMilliseconds", "setMinutes", "setMonth", "setSeconds", "setTime", "setUTCDate", "setUTCFullYear",
			"setUTCHours", "setUTCMilliseconds", "setUTCMinutes", "setUTCMonth", "setUTCSeconds", "setYear",
			"toDateString", "toGMTString", "toJSON", "toLocaleDateString", "toLocaleTimeString", "toTimeString",
			"toUTCString":
			return true
		}
	case kindFunction: // prototype: JavaScript có ở function, không ở mũi tên; Kitwork không phân biệt hai cách viết
		switch name {
		case "bind", "caller", "arguments", "prototype":
			return true
		}
	}
	return false
}
