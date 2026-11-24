package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// stockKeys возвращает остатки в виде "номенклатура@место/валюта=количество/сумма".
func stockKeys(list []ledger.ItemStock) []string {
	res := make([]string, len(list))
	for i, s := range list {
		res[i] = s.Item.Name + "@" + s.Location.Code + "/" + string(s.Currency.ID) + "=" + itoa(int64(s.Qty)) + "/" + itoa(int64(s.Amount))
	}
	return res
}

func TestListItemStocks(t *testing.T) {
	env := itemEnv(t)
	a := env.group(0, "A")
	b := env.group(a.ID, "B")
	c := env.group(0, "C")
	pen := env.goods(a.ID, "Pen")
	ink := env.createItem(ledger.ItemInput{Group: b.ID, SKU: "INK-1", Name: "Ink", Type: ledger.ItemTypeItem, Unit: env.unitByCode("l")})
	box := env.goods(c.ID, "Box")
	main := env.mainLocation()
	wh, _, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		it       ledger.ItemID
		loc      ledger.LocationID
		cur      string
		qty, sum int64
	}{
		{box.ID, main, "USD", 3, 300}, {pen.ID, wh.ID, "USD", 10, 1000}, {pen.ID, main, "USD", 5, 500},
		{pen.ID, main, "EUR", 2, 150}, {ink.ID, main, "USD", 1500, 4500}, {ink.ID, wh.ID, "USD", 0, 0},
	} {
		if err = env.putStock(s.it, s.loc, s.cur, s.qty, s.sum); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		f    ledger.ItemStockFilter
		want []string
	}{
		{"all, by group tree, name, location, currency", ledger.ItemStockFilter{}, []string{
			"Pen@MAIN/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000", "Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0", "Box@MAIN/USD=3/300"}},
		{"hide zero", ledger.ItemStockFilter{HideZero: true}, []string{
			"Pen@MAIN/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000", "Ink@MAIN/USD=1500/4500", "Box@MAIN/USD=3/300"}},
		{"location", ledger.ItemStockFilter{Location: wh.ID}, []string{"Pen@WH/USD=10/1000", "Ink@WH/USD=0/0"}},
		{"currency", ledger.ItemStockFilter{Currency: "EUR"}, []string{"Pen@MAIN/EUR=2/150"}},
		{"item", ledger.ItemStockFilter{Item: ink.ID}, []string{"Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0"}},
		{"group includes subgroups", ledger.ItemStockFilter{Group: a.ID}, []string{
			"Pen@MAIN/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000", "Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0"}},
		{"subgroup", ledger.ItemStockFilter{Group: b.ID}, []string{"Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0"}},
		{"search by name", ledger.ItemStockFilter{Search: "pEn"}, []string{"Pen@MAIN/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000"}},
		{"search by sku", ledger.ItemStockFilter{Search: "ink-1", Location: main}, []string{"Ink@MAIN/USD=1500/4500"}},
		{"combined", ledger.ItemStockFilter{Group: a.ID, Location: main, Currency: "USD", HideZero: true, Search: "i"},
			[]string{"Ink@MAIN/USD=1500/4500"}},
		{"nothing", ledger.ItemStockFilter{Location: 999}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := env.svc.ListItemStocks(env.ctx, tt.f)
			if got := stockKeys(list); err != nil || len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Errorf("stocks = %v, err = %v, want %v", got, err, tt.want)
			}
		})
	}
	list, _ := env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Item: ink.ID, Location: main})
	if len(list) != 1 {
		t.Fatalf("stocks = %v", list)
	}
	st := list[0]
	if st.Item.ID != ink.ID || st.Item.SKU != "INK-1" || st.Item.GroupFullCode != "A~B" || st.Type.ID != "item" ||
		st.Type.Label != "item" || st.Location.Code != "MAIN" || st.Location.Name != "Main" || st.Currency.ID != "USD" ||
		st.Currency.Denom != 100 || st.Currency.Symbol != "$" || st.Unit.Code != "l" || st.Unit.Name != "l" || st.Unit.Denom != 1000 {
		t.Errorf("stock = %+v", st)
	}
}

// Остатки учитываются как ссылки на валюту: точность и удаление валюты блокируются.
func TestItemStocksLockCurrency(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	it := env.goods(g.ID, "Pen")
	if err := env.putStock(it.ID, env.mainLocation(), "EUR", 1, 1); err != nil {
		t.Fatal(err)
	}
	rows, err := env.svc.ListCurrencyRows(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Currency.ID == "EUR" && !r.Used {
			t.Error("EUR with stocks must be marked as used")
		}
	}
	eur, _ := readCurrency(env.ctx, env.svc.DB(), "EUR")
	eur.Denom = 1000
	if _, vs, err := env.svc.UpdateCurrency(env.ctx, "EUR", eur); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyCurrencyUsed ||
		vs[0].Params["tables"] != "item_stocks, ledger_accounts" {
		t.Errorf("change denom: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteCurrency(env.ctx, "EUR"); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyCurrencyUsed {
		t.Errorf("delete: %v, %v", vs, err)
	}
}

// Один товар в одном месте на двух счетах - две строки; список возвращает счет, фильтр по счету точный.
func TestListItemStocksByAccount(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	pen := env.goods(g.ID, "Pen")
	main := env.mainLocation()
	env.createOK(ledger.AccountInput{Code: "GOODS", Name: "Goods", Currency: "USD", Kind: ledger.KindAssets})
	env.createOK(ledger.AccountInput{Parent: env.accountID("GOODS"), Code: "SUB", Name: "Goods sub", Currency: "USD",
		Kind: ledger.KindAssets})
	goods, sub := env.accountID("GOODS"), env.accountID("GOODS"+ledger.FullCodeSeparator+"SUB")
	if err := env.putStockOn(pen.ID, main, goods, 5, 500); err != nil {
		t.Fatal(err)
	}
	if err := env.putStockOn(pen.ID, main, sub, 2, 300); err != nil {
		t.Fatal(err)
	}
	list, err := env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{})
	if err != nil || len(list) != 2 {
		t.Fatalf("stocks = %+v, err = %v", list, err)
	}
	if a := list[0].Account; a.ID != goods || a.FullCode != "GOODS" || a.Name != "Goods" || list[0].Qty != 5 {
		t.Errorf("first stock = %+v", list[0])
	}
	if a := list[1].Account; a.ID != sub || a.FullCode != "GOODS"+ledger.FullCodeSeparator+"SUB" || list[1].Amount != 300 {
		t.Errorf("second stock = %+v", list[1])
	}
	// Фильтр точный: подчиненные счета не включаются.
	list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Account: goods})
	if err != nil || len(list) != 1 || list[0].Account.ID != goods || list[0].Qty != 5 {
		t.Errorf("filter by account: %+v, err = %v", list, err)
	}
	list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Account: sub, Currency: "USD"})
	if err != nil || len(list) != 1 || list[0].Account.ID != sub {
		t.Errorf("filter by account and currency: %+v, err = %v", list, err)
	}
	if list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Account: goods, Currency: "EUR"}); err != nil || len(list) != 0 {
		t.Errorf("account of another currency: %+v, err = %v", list, err)
	}
}

// Остаток нельзя создать на счете другой валюты, виртуальном и торговом счете; такие счета нельзя и подставить
// в существующий остаток.
func TestItemStocksAccountRules(t *testing.T) {
	env := batchEnv(t)
	g := env.createGroup("G")
	pen := env.goods(g.ID, "Pen")
	main := env.mainLocation()
	usd := env.accountID(cFood)
	ins := `INSERT INTO item_stocks (item_id, location_id, ledger_account_id, currency_id, qty, amount) VALUES (?, ?, ?, ?, 1, 1)`
	// Валюта строки должна совпадать с валютой счета.
	if err := env.exec(ins, int64(pen.ID), int64(main), int64(usd), "EUR"); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("account of another currency: err = %v, want FOREIGN KEY", err)
	}
	// Виртуальный (группа торговых счетов) и торговый счета.
	for name, code := range map[string]string{"virtual": cTrading, "trading": cTradingOf("USD")} {
		id := env.accountID(code)
		if err := env.putStockOn(pen.ID, main, id, 1, 1); err == nil || !strings.Contains(err.Error(), "virtual or trading account") {
			t.Errorf("%s account: err = %v", name, err)
		}
	}
	if err := env.putStockOn(pen.ID, main, usd, 1, 1); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{cTrading, cTradingOf("USD")} {
		if err := env.exec(`UPDATE item_stocks SET ledger_account_id = ?`, int64(env.accountID(code))); err == nil {
			t.Errorf("move stock to %s: want an error", code)
		}
	}
	// Счет с остатками нельзя сменить на торговый или виртуальный, а валюту счета - сменить.
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(usd)); err == nil {
		t.Error("make an account with stock virtual: want an error")
	}
	if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, int64(usd)); err == nil {
		t.Error("make an account with stock trading: want an error")
	}
	if err := env.exec(`UPDATE ledger_accounts SET currency_id = 'EUR' WHERE id = ?`, int64(usd)); err == nil {
		t.Error("change the currency of an account with stock: want an error")
	}
	// Счет с остатками не удаляется.
	if err := env.exec(`DELETE FROM ledger_accounts WHERE id = ?`, int64(usd)); err == nil {
		t.Error("delete an account with stock: want an error")
	}
	// Один товар в одном месте на двух счетах - отдельные строки.
	if err := env.putStockOn(pen.ID, main, env.accountID(cChecking), 3, 9); err != nil {
		t.Errorf("second account: %v", err)
	}
	if err := env.putStockOn(pen.ID, main, env.accountID(cChecking), 1, 1); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("duplicate key: err = %v", err)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ? AND location_id = ?`, int64(pen.ID), int64(main)); got != 2 {
		t.Errorf("rows = %d, want 2", got)
	}
}
