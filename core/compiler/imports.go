package compiler

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/huynhnhanquoc/engine/core/value"
)

// imported là thứ file import từ from (03/12/2026: compiler tra bảng Options.Imports người gọi đưa xuống, không gọi
// ngược lên người gọi): tên name của nó (một chữ hay một khoá của struct, đọc bằng member nút đưa), hay chính nó khi name rỗng
// (import * as x from "from": x.name đọc lúc chạy). Tên default (import x from "from") là chữ default của struct khi nó
// có (phương thức Default), không thì chính struct ấy. Lỗi nêu những gì file import được.
func imported(imports map[string]value.Value, member func(value.Value, string) value.Value, from, name string) (value.Value, error) {
	library, found := imports[from]
	if !found {
		if len(imports) == 0 {
			return value.Value{}, fmt.Errorf("there is no library %q: this file imports nothing", from)
		}
		names := make([]string, 0, len(imports))
		for name := range imports {
			names = append(names, strconv.Quote(name))
		}
		slices.Sort(names)
		if strings.HasPrefix(from, "kitwork/") {
			return value.Value{}, fmt.Errorf("there is no library %q: libraries are imported by their name, without \"kitwork/\": %s", from, strings.Join(names, ", "))
		}
		return value.Value{}, fmt.Errorf("there is no library %q: %s", from, strings.Join(names, ", "))
	}
	if name == "" {
		return library, nil
	}
	if member == nil {
		return value.Value{}, fmt.Errorf("cannot import %q from %q here: nothing reads the members of a library", name, from)
	}
	item := member(library, name)
	if item.IsInvalid() && name == "default" {
		return library, nil
	}
	if item.IsInvalid() {
		return value.Value{}, item.Error()
	}
	return item, nil
}
