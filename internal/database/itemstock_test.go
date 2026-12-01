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
	eu, _, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "EU", Name: "Europe"})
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
		{pen.ID, eu.ID, "EUR", 2, 150}, {ink.ID, main, "USD", 1500, 4500}, {ink.ID, wh.ID, "USD", 0, 0},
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
		{"all, by group tree, name, location", ledger.ItemStockFilter{}, []string{
			"Pen@EU/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000", "Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0", "Box@MAIN/USD=3/300"}},
		{"hide zero", ledger.ItemStockFilter{HideZero: true}, []string{
			"Pen@EU/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000", "Ink@MAIN/USD=1500/4500", "Box@MAIN/USD=3/300"}},
		{"location", ledger.ItemStockFilter{Location: wh.ID}, []string{"Pen@WH/USD=10/1000", "Ink@WH/USD=0/0"}},
		{"currency of the location account", ledger.ItemStockFilter{Currency: "EUR"}, []string{"Pen@EU/EUR=2/150"}},
		{"item", ledger.ItemStockFilter{Item: ink.ID}, []string{"Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0"}},
		{"group includes subgroups", ledger.ItemStockFilter{Group: a.ID}, []string{
			"Pen@EU/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000", "Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0"}},
		{"subgroup", ledger.ItemStockFilter{Group: b.ID}, []string{"Ink@MAIN/USD=1500/4500", "Ink@WH/USD=0/0"}},
		{"search by name", ledger.ItemStockFilter{Search: "pEn"}, []string{"Pen@EU/EUR=2/150", "Pen@MAIN/USD=5/500", "Pen@WH/USD=10/1000"}},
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
		st.Currency.Denom != 100 || st.Currency.Symbol != "$" || st.Unit.Code != "l" || st.Unit.Name != "l" || st.Unit.Denom != 1000 ||
		st.Account.ID != env.stockAccount("USD") || st.Account.FullCode != "STUSD~1" || st.Account.Name != "Stock USD" {
		t.Errorf("stock = %+v", st)
	}
}

// Остаток склада без счета (счет снят в обход приложения) показывается с пустыми счетом и валютой.
func TestListItemStocksLocationWithoutAccount(t *testing.T) {
	env := itemEnv(t)
	pen := env.goods(env.createGroup("G").ID, "Pen")
	main := env.mainLocation()
	if err := env.exec(`INSERT INTO item_stocks (item_id, location_id, qty, amount) VALUES (?, ?, 1, 0)`,
		int64(pen.ID), int64(main)); err != nil {
		t.Fatal(err)
	}
	list, err := env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{})
	if err != nil || len(list) != 1 || list[0].Account.ID != 0 || list[0].Currency.ID != "" || list[0].Qty != 1 {
		t.Errorf("stocks = %+v, err = %v", list, err)
	}
}

// Валюта остатка - валюта счета склада: точность и удаление валюты блокирует счет.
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
			t.Error("EUR of a location account must be marked as used")
		}
	}
	eur, _ := readCurrency(env.ctx, env.svc.DB(), "EUR")
	eur.Denom = 1000
	if _, vs, err := env.svc.UpdateCurrency(env.ctx, "EUR", eur); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyCurrencyUsed ||
		vs[0].Params["tables"] != "ledger_accounts" {
		t.Errorf("change denom: %v, %v", vs, err)
	}
	if vs, err := env.svc.DeleteCurrency(env.ctx, "EUR"); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyCurrencyUsed {
		t.Errorf("delete: %v, %v", vs, err)
	}
}

// Несколько складов на одном счете: каждый склад - своя строка, фильтр по счету возвращает остатки всех его складов
// (точно, без подчиненных счетов).
func TestListItemStocksByAccount(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	pen := env.goods(g.ID, "Pen")
	goods := env.postableOK(ledger.AccountInput{Code: "GOODS", Name: "Goods", Currency: "USD", Kind: ledger.KindAssets}).ID
	sub := env.createOK(ledger.AccountInput{Parent: goods, Code: "SUB", Name: "Goods sub", Currency: "USD",
		Kind: ledger.KindAssets}).ID
	locs := map[string]ledger.AccountID{"A": goods, "B": goods, "C": sub}
	ids := map[string]ledger.LocationID{}
	for _, code := range []string{"A", "B", "C"} {
		l, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: code, Name: "Loc " + code, Account: locs[code]})
		if err != nil || len(vs) > 0 {
			t.Fatalf("create location %s: %v, %v", code, vs, err)
		}
		ids[code] = l.ID
		if err = env.putStock(pen.ID, l.ID, "USD", 1, 100); err != nil {
			t.Fatal(err)
		}
	}
	list, err := env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{})
	if err != nil || len(list) != 3 {
		t.Fatalf("stocks = %+v, err = %v", list, err)
	}
	if a := list[0].Account; a.ID != goods || a.FullCode != "GOODS~1" || a.Name != "Goods" || list[0].Location.ID != ids["A"] {
		t.Errorf("first stock = %+v", list[0])
	}
	if a := list[2].Account; a.ID != sub || a.FullCode != "GOODS~1"+ledger.FullCodeSeparator+"SUB" {
		t.Errorf("third stock = %+v", list[2])
	}
	list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Account: goods})
	if got := stockKeys(list); err != nil || !reflect.DeepEqual(got, []string{"Pen@A/USD=1/100", "Pen@B/USD=1/100"}) {
		t.Errorf("filter by account: %v, err = %v", got, err)
	}
	list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Account: sub, Currency: "USD"})
	if err != nil || len(list) != 1 || list[0].Account.ID != sub {
		t.Errorf("filter by account and currency: %+v, err = %v", list, err)
	}
	if list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{Account: goods, Currency: "EUR"}); err != nil || len(list) != 0 {
		t.Errorf("account of another currency: %+v, err = %v", list, err)
	}
}

// Счет склада с остатками нельзя сделать виртуальным или торговым, сменить его валюту и удалить напрямую; одна
// строка остатка на (номенклатура, склад).
func TestItemStocksAccountRules(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	pen := env.goods(g.ID, "Pen")
	main := env.mainLocation()
	if err := env.putStock(pen.ID, main, "USD", 1, 1); err != nil {
		t.Fatal(err)
	}
	acc := int64(env.stockAccount("USD"))
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, acc); err == nil {
		t.Error("make a location account virtual: want an error")
	}
	if err := env.exec(`UPDATE ledger_accounts SET account_kind_id = 'trading' WHERE id = ?`, acc); err == nil {
		t.Error("make a location account trading: want an error")
	}
	if err := env.exec(`DELETE FROM ledger_accounts WHERE id = ?`, acc); err == nil {
		t.Error("delete a location account: want an error")
	}
	if err := env.putStock(pen.ID, main, "USD", 1, 1); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("duplicate key: err = %v", err)
	}
}

// Остатки по партиям: без ByLots партии складываются в строку (номенклатура, склад); с ByLots - строка средней без
// партии и строки партий по дате партии, затем id, с операцией-источником и ее документом (0 - ручная операция).
func TestListItemStocksByLots(t *testing.T) {
	env := newItemLotEnv(t)
	main := env.mainLocation()
	if err := env.putStock(ledger.ItemID(env.itemB), main, "USD", 1, 10); err != nil {
		t.Fatal(err)
	}
	// Закупка, разнесенная в операцию b3: в транзакции с признаком обхода ledger_auto_bypass, как у кода разноски.
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := tx.ExecContext(env.ctx, q, args...)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec(`INSERT INTO ledger_auto_bypass (id) VALUES (1)`)
	b3 := exec(`INSERT INTO ledger_batch (ledger_operation_id, date_time) VALUES ('purch', 20251231000000)`)
	doc := exec(`INSERT INTO purch_table (ledger_batch_id) VALUES (?)`, b3)
	exec(`DELETE FROM ledger_auto_bypass`)
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// Партии A: lotA (b1, 01.01), более ранняя по дате lot3 (b3, 31.12), lot4 (b2) с той же датой, что lotA.
	lot3 := env.insertID(`INSERT INTO item_lot (item_id, ledger_batch_id, lot_date_time) VALUES (?, ?, 20251231000000)`,
		env.itemA, b3)
	lot4 := env.insertID(`INSERT INTO item_lot (item_id, ledger_batch_id, lot_date_time) VALUES (?, ?, 20260101000000)`,
		env.itemA, env.b2)
	for _, r := range [][3]int64{{env.lotA, 2, 20}, {lot3, 3, 33}, {lot4, 4, 44}, {0, 1, 5}} {
		if err := env.exec(`INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES (?, ?, ?, ?, ?)`,
			env.itemA, int64(main), r[0], r[1], r[2]); err != nil {
			t.Fatal(err)
		}
	}
	list, err := env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{})
	if got := stockKeys(list); err != nil || !reflect.DeepEqual(got, []string{"A@MAIN/USD=10/102", "B@MAIN/USD=1/10"}) {
		t.Errorf("summary = %v, err = %v", got, err)
	}
	for _, st := range list {
		if st.Lot != (ledger.StockLot{}) {
			t.Errorf("summary row with a lot: %+v", st.Lot)
		}
	}
	list, err = env.svc.ListItemStocks(env.ctx, ledger.ItemStockFilter{ByLots: true, Item: ledger.ItemID(env.itemA)})
	if got := stockKeys(list); err != nil || !reflect.DeepEqual(got, []string{
		"A@MAIN/USD=1/5", "A@MAIN/USD=3/33", "A@MAIN/USD=2/20", "A@MAIN/USD=4/44"}) {
		t.Fatalf("by lots = %v, err = %v", got, err)
	}
	want := []ledger.StockLot{{},
		{ID: ledger.LotID(lot3), DateTime: 20251231000000, Batch: ledger.BatchID(b3),
			Operation: ledger.Operation{ID: ledger.Purch, Label: env.queryStr(`SELECT label FROM ledger_operation WHERE id = 'purch'`),
				IsAuto: true}, DocID: doc},
		{ID: ledger.LotID(env.lotA), DateTime: 20260101000000, Batch: ledger.BatchID(env.b1),
			Operation: ledger.Operation{ID: ledger.General, Label: env.queryStr(`SELECT label FROM ledger_operation WHERE id = 'general'`)}},
		{ID: ledger.LotID(lot4), DateTime: 20260101000000, Batch: ledger.BatchID(env.b2),
			Operation: ledger.Operation{ID: ledger.General, Label: env.queryStr(`SELECT label FROM ledger_operation WHERE id = 'general'`)}},
	}
	for i, st := range list {
		if st.Lot != want[i] {
			t.Errorf("lot %d = %+v, want %+v", i, st.Lot, want[i])
		}
	}
}
