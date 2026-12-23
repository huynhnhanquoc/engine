package value

import "reflect"

// Chữ của các loại: TextWords, NumberWords, TimeWords, ArrayWords, và ObjectWords mọi giá trị có. Mỗi bảng dựng một lần từ
// kiểu Go của loại; máy tìm chữ ở đây rồi gọi, this là đối số đầu (all[0]).

// wordsOf dựng bảng chữ của một loại từ kiểu Go T của nó (text, number, datetime, *list): mỗi phương thức viết hoa là
// một chữ, tên theo lowerName; hình khác hai hình dưới là lỗi viết engine, panic lúc khởi động. open mở Value thành T, và
// máy chỉ gọi khi this đúng loại ấy, nên chữ không hỏi lại. reflect chỉ dùng lúc dựng: mỗi chữ gọi thẳng.
//
//	func (T) Word(arguments ...Value) Value                    // chữ thuần: cửa tính cho nó (priced)
//	func (T) Word(run *Execution, arguments ...Value) Value    // chữ tự tính: gọi lại hàm, hỏi chỗ trước khi dựng
//
// usual là giá của mọi chữ thuần, trừ những chữ prices nêu.
func wordsOf[T any](open func(Value) T, usual price, prices map[string]price) map[string]Word {
	words := map[string]Word{}
	kind := reflect.TypeFor[T]()
	for i := range kind.NumMethod() {
		method := kind.Method(i)
		name := lowerName(method.Name)
		switch word := method.Func.Interface().(type) {
		case func(T, ...Value) Value:
			cost, own := prices[name]
			if !own {
				cost = usual
			}
			words[name] = priced(open, word, cost)
		case func(T, *Execution, ...Value) Value:
			words[name] = func(_ any, run *Execution, all []Value) Value {
				return run.Count(word(open(all[0]), run, all[1:]...), all)
			}
		default:
			panic("value: " + kind.String() + "." + method.Name + " is not a word: write its name in lower case")
		}
	}
	return words
}

// price là giá của một chữ thuần ở cửa gọi; giá rỗng là giá của lệnh.
type price struct {
	// units là năng lượng chữ đã làm, tính sau khi nó xong: all là this rồi các đối số, before là số phần tử của this
	// trước lời gọi (khi measured).
	units func(all []Value, before int, result Value) uint64
	// measured: cửa đọc số phần tử của this trước lời gọi, cho units và để đếm phần this lớn thêm (push, unshift,
	// splice). Chỉ chữ cần nó (lớn thêm, hay giá theo độ dài trước): đọc nó ở mọi lời gọi tốn 6–10% của một a.pop()
	// (đo 21/12/2026).
	measured bool
}

// priced là một chữ thuần bọc cửa: năng lượng theo cost, byte theo kết quả (Count) và phần this lớn thêm.
func priced[T any](open func(Value) T, word func(T, ...Value) Value, cost price) Word {
	return func(_ any, run *Execution, all []Value) Value {
		before := 0
		if cost.measured {
			before = all[0].Count()
		}
		result := word(open(all[0]), all[1:]...)
		if result.kind == _invalid_ {
			return result
		}
		if cost.units != nil {
			if units := cost.units(all, before, result); units > 0 {
				if failure := run.Spend(units); failure.kind == _invalid_ {
					return failure
				}
			}
		}
		if cost.measured { // kết quả của push là một số
			if failure := run.Grown(all[0], before); failure.kind == _invalid_ {
				return failure
			}
		}
		return run.Count(result, all)
	}
}

// Grown đếm số byte v lớn thêm từ khi có before phần tử hay khoá.
func (e *Execution) Grown(v Value, before int) Value {
	n := v.Count()
	if n <= before {
		return Value{}
	}
	if v.kind == _array_ {
		return e.Made(uint64(n-before) * ItemBytes)
	}
	return e.Made(uint64(n-before) * KeyBytes)
}

// readingPrice là giá đọc các chuỗi một chữ được đưa (this và đối số): dưới SmallText byte là giá của lệnh. slow là số
// byte ASCII một đơn vị của chữ đi từng ký tự cả với ASCII, 0 khi chữ đi nhanh.
func readingPrice(slow int) price {
	return price{units: func(all []Value, _ int, _ Value) uint64 {
		n := 0
		for _, v := range all {
			if v.kind == _text_ {
				n += len(v.rawText())
			}
		}
		if n < SmallText {
			return 0
		}
		ascii := all[0].IsASCII()
		if slow > 0 && ascii {
			return uint64(n / slow)
		}
		return TextReading(n, ascii)
	}}
}

// ObjectWords là chữ mọi giá trị có (methods.go), như Object.prototype của JavaScript. Máy tìm ở đây sau khoá riêng của
// object và chữ của loại, nên chữ cùng tên của một loại vẫn thắng (mảng viết chữ bằng join).
var ObjectWords = map[string]Word{
	"toString": priced(itself, Value.ToString, readingPrice(0)),
	"valueOf":  priced(itself, Value.ValueOf, readingPrice(0)),
}

func itself(v Value) Value { return v }
