package vm_test

import (
	"testing"

	"github.com/huynhnhanquoc/engine/core/vm"
)

// Hai nửa của một emoji nối bằng + thành lại ký tự của chúng, như đơn vị của JavaScript: độ dài 2, bằng chính emoji,
// và codePointAt(0) là cả ký tự chứ không phải nửa cao.
func TestPlusJoinsTwoHalves(t *testing.T) {
	result := vm.New().Eval(`const e = "😀"; const s = e.slice(0, 1) + e.slice(1);
return "" + s.length + " " + (s === e) + " " + s.codePointAt(0);`)
	if result.IsInvalid() || result.String() != "2 true 128512" {
		t.Fatalf("halves joined by +: %q %q", result.String(), failed(result))
	}
}

// padStart, padEnd ghép nửa của chuỗi đệm với nửa của chuỗi gốc: kết quả bằng (===) chuỗi viết sẵn ký tự ấy.
func TestPadJoinsTwoHalves(t *testing.T) {
	result := vm.New().Eval(`const e = "😀";
return "" + (e.slice(1).padStart(2, e.slice(0, 1)) === e) + " " + (e.slice(0, 1).padEnd(2, e.slice(1)) === e);`)
	if result.IsInvalid() || result.String() != "true true" {
		t.Fatalf("halves joined by padStart, padEnd: %q %q", result.String(), failed(result))
	}
}

// concat ghép nửa cuối của một mảnh với nửa đầu của mảnh sau, cả khi this là một nửa: bằng (===) chuỗi viết sẵn.
func TestConcatJoinsTwoHalves(t *testing.T) {
	result := vm.New().Eval(`const e = "😀";
return "" + (e.slice(0, 1).concat(e.slice(1)) === e) + " " + ("a".concat(e.slice(0, 1), e.slice(1), "b") === "a" + e + "b");`)
	if result.IsInvalid() || result.String() != "true true" {
		t.Fatalf("halves joined by concat: %q %q", result.String(), failed(result))
	}
}
