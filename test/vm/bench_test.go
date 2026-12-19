package vm_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
	"github.com/huynhnhanquoc/engine/core/vm"
)

// Một chữ của thư viện gọi trong vòng lặp (25/11/2026): chữ một đối số và chữ nhiều đối số. ns/call là thời gian một
// vòng, gồm cả phép cộng và bước nhảy của vòng lặp.

type Counter struct{}

func (*Counter) Twice(x value.Value) value.Value { return value.Number(2 * x.Number()) }

func (*Counter) Step(x value.Value) error {
	if !x.IsNumber() {
		return value.Errorf(value.TypeCode, "expected number")
	}
	return nil
}

func (c *Counter) Code(n int) *Counter { return c }

func (*Counter) Number() value.Value { return value.Number(1) }

func (*Counter) Sum(arguments ...value.Value) value.Value {
	total := 0.0
	for _, a := range arguments {
		total += a.Number()
	}
	return value.Number(total)
}

const wordLoops = 10000

func benchmarkWord(b *testing.B, call string) {
	file := filepath.Join(b.TempDir(), "a.work")
	source := `import * as counter from "counter"; let s = 0; for (let i = 0; i < 10000; i++) { s = s + ` + call + `; } return s;`
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if result := vm.New().Library("counter", value.Struct(&Counter{})).Run(file); result.IsInvalid() {
			b.Fatal(result.Error())
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/wordLoops, "ns/call")
}

func BenchmarkWord(b *testing.B)         { benchmarkWord(b, "counter.twice(i)") }
func BenchmarkWordVariadic(b *testing.B) { benchmarkWord(b, "counter.sum(i, 1)") }
func BenchmarkWordError(b *testing.B)    { benchmarkWord(b, "counter.step(i).number") }
func BenchmarkWordPointer(b *testing.B)  { benchmarkWord(b, "counter.code(i).number") }
