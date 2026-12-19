package value_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/core/value"
)

// Struct của bản thiết kế (RULES.md luật 4, 05/12/2026): nó giữ dấu shared của riêng nó và nói ra bằng Shared(); cha
// bật dấu khi nhận nó (Seal), FreezeShared bật khi đi qua nó ở cuối lượt nạp (Share). Từ đó bảng chữ từ chối mọi chữ
// của nó, một chỗ; khoá (đọc) vẫn chạy. Share trả value.Held(x) mỗi lần, không trả sớm: những gì một struct đã Seal
// giữ vẫn phải đóng băng ở cuối. Bộ đếm byte của một lượt chạy không đếm struct đã khoá, như object và mảng dùng chung.

type blueprint struct {
	shared bool
	shares int
	name   string
	guards []value.Value
	get    *blueprintRoute
	peer   *blueprint // hai struct giữ nhau: FreezeShared phải dừng
}

type blueprintRoute struct {
	guards  []value.Value
	handler value.Value
}

func (b *blueprint) Guard(guards ...value.Value) value.Value {
	b.guards = append(b.guards, guards...)
	return value.Struct(b)
}

func (b *blueprint) Name() value.Value { return value.String(b.name) } // khoá: đọc, không ghi

func (b *blueprint) Shared() bool { return b.shared }

func (b *blueprint) Share() []value.Value {
	b.shares++
	if b.shares > 10 { // chặn cho test: một vòng không dừng thành số đếm sai, không thành test treo
		return nil
	}
	b.shared = true
	return value.Held(b)
}

func TestASealedStructRefusesItsWords(t *testing.T) {
	b := &blueprint{name: "web"}
	words := value.WordsOfValue(value.Struct(b))
	guard, found := words.Word("guard")
	if !found {
		t.Fatal("no word guard")
	}
	if got := guard(b, nil, []value.Value{value.Number(1)}); got.IsInvalid() || len(b.guards) != 1 {
		t.Fatalf("guard before the seal: %v, %d guards", got.Error(), len(b.guards))
	}
	if _, found := words.Key("shared"); found {
		t.Error("Shared() bool is the seal of the struct, not a key .work reads")
	}
	b.shared = true // Seal: cha nhận nó
	got := guard(b, nil, []value.Value{value.Number(2)})
	if !got.IsInvalid() || !strings.Contains(got.Error().Error(), "blueprint is read only now") {
		t.Fatalf("guard after the seal gave %v, want the read-only error", got.Error())
	}
	if len(b.guards) != 1 {
		t.Errorf("guard after the seal still wrote: %d guards", len(b.guards))
	}
	if name, found := words.Key("name"); !found || name(b).String() != "web" {
		t.Error("a key of a sealed struct must still read")
	}
}

// Một struct không có Shared() là handle hành động (database, context): bảng chữ không bọc chữ của nó.
func TestAStructWithoutSharedIsNotWrapped(t *testing.T) {
	receiver := &askedFirst{}
	value.Struct(receiver)
	word, _ := value.WordsOf(receiver).Word("twice")
	arguments := []value.Value{value.Number(21)}
	if allocations := testing.AllocsPerRun(100, func() { word(receiver, nil, arguments) }); allocations != 0 {
		t.Errorf("a word of a struct without Shared() allocates %v times", allocations)
	}
}

func TestASealedStructIsNotCounted(t *testing.T) {
	b := &blueprint{name: "website"}
	count := func() uint64 {
		h := value.Holding{Limit: 1 << 20}
		h.Add(value.Struct(b))
		h.Walk()
		return h.Total
	}
	if before := count(); before != value.MadeBytes {
		t.Errorf("a struct of the run counts %d bytes, want %d", before, value.MadeBytes)
	}
	b.shared = true
	if after := count(); after != 0 {
		t.Errorf("a sealed struct counts %d bytes, want 0: it belongs to every run", after)
	}
}

// Cha Seal con trước khi file nạp xong; FreezeShared ở cuối vẫn đóng băng những gì con giữ, cả trong *Route.
func TestFreezeSharedFreezesWhatASealedStructHolds(t *testing.T) {
	guard := value.Object()
	handler := value.Object()
	b := &blueprint{guards: []value.Value{guard}, get: &blueprintRoute{handler: handler}}
	b.shared = true // Seal, trước cuối lượt nạp
	value.Struct(b).FreezeShared()
	if !guard.IsShared() {
		t.Error("a guard of a sealed struct was not frozen at the end of the load")
	}
	if !handler.IsShared() {
		t.Error("the handler of a route the struct points to was not frozen")
	}
}

func TestFreezeSharedStopsAtAStructCycle(t *testing.T) {
	first, second := &blueprint{name: "first"}, &blueprint{name: "second"}
	first.peer, second.peer = second, first
	value.Struct(first).FreezeShared()
	if first.shares != 1 || second.shares != 1 {
		t.Errorf("Share called %d and %d times, want once each", first.shares, second.shares)
	}
	if !first.shared || !second.shared {
		t.Error("both structs of the cycle must be sealed")
	}
}
