package compiler

import (
	"errors"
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
//
// Một file .work ("./price.work") nằm trong cùng bảng, dưới chữ viết sau from: người gọi đã chạy nó, và nó là object các
// export của nó.
func imported(imports map[string]value.Value, member func(value.Value, string) value.Value, from, name string) (value.Value, error) {
	library, found := imports[from]
	if !found {
		if len(imports) == 0 {
			return value.Value{}, fmt.Errorf("there is no library %q: this file imports nothing", from)
		}
		names := make([]string, 0, len(imports))
		for name := range imports {
			if !IsFile(name) {
				names = append(names, strconv.Quote(name))
			}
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
	if IsFile(from) { // các export của một file .work, một object
		item, found := library.Get(name)
		switch exports := library.Keys(); {
		case found:
			return item, nil
		case name == "default":
			return value.Value{}, errors.New("a file has no default: write import { name } from … or import * as name from …")
		case len(exports) == 0:
			return value.Value{}, fmt.Errorf("that file exports nothing: write export const %s = … in it", name)
		default:
			return value.Value{}, fmt.Errorf("that file does not export %s, only %s", name, strings.Join(exports, ", "))
		}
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

// IsFile là from gọi một file .work, không phải một thư viện của engine: thư viện là một tên trần ("website").
func IsFile(from string) bool {
	return strings.HasPrefix(from, ".") || strings.HasPrefix(from, "/") || strings.HasSuffix(from, ".work")
}
