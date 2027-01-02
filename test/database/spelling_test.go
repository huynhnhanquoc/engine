package database_test

import (
	"strings"
	"testing"

	"github.com/huynhnhanquoc/engine/database"
)

// Hàm của một câu lệnh nhận một object của mọi bảng, như JavaScript đọc nó (RULES.md luật 8, 02/01/2027): ({ goods }) =>
// goods.amount, đổi tên được, hay (context) => context.goods.amount. Dạng cũ (goods) => goods.amount là lỗi chỉ cách viết
// lại, không bao giờ là một bảng khác.
func TestAStatementTakesItsTableOutOfTheTables(t *testing.T) {
	root, files := goodsRoot(t), database.NewFiles()
	defer files.Close()
	setup := `for (const [name, amount, sale] of [["a", 3, true], ["b", 1, false], ["c", 2, true]]) { db.insert(({ goods }) => ({ name, amount, sale })); }
const goods2 = { limit: 2 }; const limit = 2; const names = (list) => list.map((g) => g.name).join("");
`
	if got := work(t, files, root, setup+"return 1;"); got.IsInvalid() {
		t.Fatal(got.Error())
	}
	setup = setup[strings.Index(setup, "\n")+1:]
	for _, c := range []struct{ statement, want string }{
		{`names(db.list(({ goods }) => goods.amount >= limit))`, "ac"},
		{`names(db.list(({ goods: g }) => g.amount >= goods2.limit && g.sale))`, "ac"},
		{`names(db.list((context) => context.goods.amount >= limit && context.goods.sale))`, "ac"},
		{`names(db.list((all) => limit > all.goods.amount))`, "b"},
		{`names(db.where(({ goods }) => !goods.sale).list())`, "b"},
		{`names(db.ascending(({ goods }) => goods.amount).list(2))`, "bc"},
		{`names(db.descending((context) => context.goods.amount).list(2))`, "ac"},
		{`names(db.where((context) => context.goods.sale).ascending(({ goods }) => goods.amount).list())`, "ca"},
		{`db.first(({ goods }) => goods.name === "b").amount`, "1"},
		{`db.count((context) => context.goods.email === null)`, "3"},
		{`(() => { const goods = { limit: 3 }; return db.count(({ goods: g }) => g.amount === goods.limit); })()`, "1"}, // goods ngoài là biến, g là bảng
		// dạng cũ
		{`db.list((goods) => goods.amount > 1)`, "!the function takes every table, and amount is not one of goods, tokens, sheets, empty, ghosts, later, broken: take the table out, ({ goods }) => goods.amount"},
		{`db.where((goods) => goods.sale)`, "!take the table out, ({ goods }) => goods.sale"},
		{`db.ascending((goods) => goods.amount)`, "!take the table out, ({ goods }) => goods.amount"},
		{`db.count((goods) => 1 < goods.amount)`, "!take the table out, ({ goods }) => goods.amount"},
		// sai
		{`db.list(({ good }) => good.amount > 1)`, "!has no table good: it is one of goods, tokens"},
		{`db.list((context) => context.good.amount > 1)`, "!has no table good: it is one of goods, tokens"},
		{`db.list(({ goods, tokens }) => goods.id === tokens.id)`, "!one statement reads one table: several in one, ({ a, b }) => …, come in a later slice"},
		{`db.list((context) => context.goods.id > 1 && context.tokens.note === "a")`, "!one statement reads one table, and this one reads goods"},
		{`db.where(({ goods }) => goods.sale).list((context) => context.tokens.note === "a")`, "!this statement reads goods; one statement reads one table"},
		{`db.list((context) => true)`, "!the condition names no table: like ({ goods }) => …"},
		{`db.list((context) => context.goods)`, "!context.goods is the whole table: name a column, context.goods.column"},
		{`db.list((context) => context === null)`, "!context is every table: name a column of one, context.goods.column"},
		{`db.list(({ goods }) => goods === null)`, "!goods is the whole table: name a column, goods.column"},
		{`db.list((context) => context.goods.amout > 1)`, "!context.goods has no column amout: id, name"},
		{`db.list((context) => context.goods.name.length > 1)`, "!context.goods.name.length: a column has no keys here"},
		{`db.list(({ goods }) => goods.name.length > 1)`, "!goods.name.length: a column has no keys here"},
		{`db.list(({ goods = 1 }) => goods.id > 1)`, "!condition takes its table by name, like ({ goods }) => …"},
		{`db.list(({ goods: { id } }) => id > 1)`, "!condition takes its table by name"},
		{`db.list(({ ...goods }) => goods.id > 1)`, "!condition takes its table by name"},
		{`db.list(([goods]) => goods.id > 1)`, "!condition takes its table by name"},
		{`db.list(({}) => true)`, "!condition takes its table by name"},
		{`db.list(({ goods }, x) => goods.id > 1)`, "!condition takes a function of one table, like ({ goods }) => …"},
		{`db.list((...goods) => goods.id > 1)`, "!condition takes a function of one table"},
		{`db.list(({ goods }) => { return goods.id > 1; })`, "!write the condition as an expression, ({ goods }) => …, not a block"},
		{`db.ascending(({ goods }) => 1)`, "!an order is one column, ({ goods }) => goods.column"},
	} {
		got := work(t, files, root, setup+"return \"\" + "+c.statement+";")
		if want, wrong := strings.CutPrefix(c.want, "!"); wrong {
			if !got.IsInvalid() || !strings.Contains(got.Error().Error(), want) {
				t.Errorf("%s:\n  got  %v %v\n  want %s", c.statement, got, got.Error(), want)
			}
		} else if got.IsInvalid() || got.String() != want {
			t.Errorf("%s: got %v %v, want %s", c.statement, got, got.Error(), want)
		}
	}
}
