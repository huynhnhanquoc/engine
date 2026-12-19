package vm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Context của vm là context của lượt chạy (03/12/2026): đã dừng thì file không chạy lệnh nào; Run trả một lỗi
// EXECUTION_CANCELLED, một Value, mà errors.Is thấy context.Canceled.
func TestRunWithAnEndedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := vm.New().Context(ctx).Run(write(t, "a.work", "return 1;"))
	if result.Code() != value.CancelledCode || !errors.Is(result.Error(), context.Canceled) {
		t.Fatalf("got %q (code %q)", failed(result), result.Code())
	}
}
