package database

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// balanceDiffs возвращает расхождения остатков счетов в виде "полный код: было -> стало".
func balanceDiffs(r ledger.BalanceRecount) []string {
	var res []string
	for _, d := range r.Diffs {
		res = append(res, fmt.Sprintf("%s: %d -> %d", d.FullCode, d.Was, d.Became))
	}
	return res
}

// stockDiffs возвращает расхождения остатков номенклатуры в виде "номенклатура/место/партия: было -> стало".
func stockDiffs(r ledger.StockRecount) []string {
	var res []string
	for _, d := range r.Diffs {
		res = append(res, fmt.Sprintf("%d/%d/%d: %d/%d -> %d/%d", d.Item, d.Location, d.Lot,
			d.WasQty, d.WasAmount, d.BecameQty, d.BecameAmount))
	}
	return res
}

// recountBalances пересчитывает остатки счетов и проверяет отсутствие ошибки.
func (e *testEnv) recountBalances(mode ledger.RecountMode) ledger.BalanceRecount {
	e.t.Helper()
	r, err := e.svc.RecountAccountBalances(e.ctx, mode)
	if err != nil {
		e.t.Fatalf("recount balances: %v", err)
	}
	return r
}

// recountStocks пересчитывает остатки номенклатуры и проверяет отсутствие ошибки.
func (e *testEnv) recountStocks(mode ledger.RecountMode) ledger.StockRecount {
	e.t.Helper()
	r, err := e.svc.RecountItemStocks(e.ctx, mode)
	if err != nil {
		e.t.Fatalf("recount stocks: %v", err)
	}
	return r
}

// Остатки счетов: проверка сообщает расхождения и ничего не меняет, исправление приводит остатки к сумме проводок
// проведенных операций (непроведенные не учитываются), повторный пересчет расхождений не находит.
func TestRecountAccountBalances(t *testing.T) {
	env := newStockEnv(t)
	// Тестовые данные задают остатки без проводок: приводим к проведенной истории и начинаем с чистого состояния.
	env.recountBalances(ledger.RecountFix)
	if r := env.recountBalances(ledger.RecountCheck); len(r.Diffs) != 0 || r.Checked == 0 {
		t.Fatalf("baseline recount = %+v", r)
	}
	base := env.snapshot()
	pen := env.pen.ID
	env.post(env.newBatch(env.stockLine(cGoods, 1000, pen, env.main, 10), env.line(cChecking, -1000)))
	env.post(env.newBatch(env.stockLine(cGoods, -400, pen, env.main, -4), env.line(cChecking, 400)))
	env.post(env.newBatch(env.line(cCash, 70), env.line(cChecking, -70)))
	env.newBatch(env.line(cCash, 5), env.line(cChecking, -5)) // черновик не учитывается
	if r := env.recountBalances(ledger.RecountCheck); len(r.Diffs) != 0 {
		t.Fatalf("recount after posting = %v", balanceDiffs(r))
	}
	goods, checking, cash := env.balance(cGoods), env.balance(cChecking), env.balance(cCash)
	if goods != base[cGoods]+600 || checking != base[cChecking]-670 || cash != base[cCash]+70 {
		t.Fatalf("balances = %d, %d, %d", goods, checking, cash)
	}

	// Портим остатки напрямую: один счет с проводками, один без.
	for _, c := range []struct {
		code string
		v    int64
	}{{cGoods, 1}, {cReceivables, base[cReceivables] + 99}} {
		if err := env.execBalance(`UPDATE ledger_accounts SET balance = ? WHERE full_code = ?`, c.v, c.code); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		fmt.Sprintf("%s: 1 -> %d", cGoods, goods),
		fmt.Sprintf("%s: %d -> %d", cReceivables, base[cReceivables]+99, base[cReceivables]),
	}
	r := env.recountBalances(ledger.RecountCheck)
	got := balanceDiffs(r)
	slices.Sort(got)
	slices.Sort(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("check diffs = %v, want %v", got, want)
	}
	if r.Checked != int(env.queryInt(`SELECT count(*) FROM ledger_accounts`)) {
		t.Errorf("checked = %d", r.Checked)
	}
	if env.balance(cGoods) != 1 || env.balance(cReceivables) != base[cReceivables]+99 {
		t.Error("check mode must not change balances")
	}
	// Режим проверки повторяем: тот же результат.
	if again := env.recountBalances(ledger.RecountCheck); len(again.Diffs) != 2 {
		t.Errorf("second check = %v", balanceDiffs(again))
	}

	fixed := env.recountBalances(ledger.RecountFix)
	if len(fixed.Diffs) != 2 || fixed.Diffs[0].Account >= fixed.Diffs[1].Account {
		t.Errorf("fix diffs = %v", balanceDiffs(fixed))
	}
	if env.balance(cGoods) != goods || env.balance(cChecking) != checking || env.balance(cCash) != cash ||
		env.balance(cReceivables) != base[cReceivables] {
		t.Error("balances not restored")
	}
	if r = env.recountBalances(ledger.RecountFix); len(r.Diffs) != 0 {
		t.Errorf("recount after fix = %v", balanceDiffs(r))
	}
	// Снятие проведения возвращает остатки, пересчет согласован с ним.
	env.unpost(ledger.BatchID(env.queryInt(`SELECT max(id) FROM ledger_batch WHERE posted = 1`)))
	if r = env.recountBalances(ledger.RecountCheck); len(r.Diffs) != 0 {
		t.Errorf("recount after unpost = %v", balanceDiffs(r))
	}
}

// Остатки номенклатуры (средняя): проверка не меняет данные, исправление создает, меняет и обнуляет строки.
func TestRecountItemStocksAverage(t *testing.T) {
	env := newStockEnv(t)
	pen := env.pen.ID
	ink := env.goods(env.group.ID, "Ink").ID
	svc := env.createItem(ledger.ItemInput{Group: env.group.ID, Name: "Repair", Type: ledger.ItemTypeService,
		Unit: env.unitByCode("pcs")})
	env.post(env.newBatch(env.stockLine(cGoods, 1000, pen, env.main, 10), env.line(cChecking, -1000)))
	env.post(env.newBatch(env.stockLine(cGoods, -400, pen, env.main, -4), env.line(cChecking, 400)))
	env.post(env.newBatch(env.stockLine(cGoods, 70, pen, env.other, 7), env.stockLine(cGoods, 30, ink, env.main, 3),
		env.line(cChecking, -100)))
	// Проведенная и снятая операция: строка остатка остается с нулями.
	gone := env.newBatch(env.stockLine(cGoods, 50, ink, env.other, 5), env.line(cChecking, -50))
	env.post(gone)
	env.unpost(gone)
	// Услуга и непроведенная операция остатков не создают.
	env.post(env.newBatch(env.stockLine(cGoods, 9, svc.ID, 0, 0), env.line(cChecking, -9)))
	env.newBatch(env.stockLine(cGoods, 5, pen, env.main, 1), env.line(cChecking, -5))
	if r := env.recountStocks(ledger.RecountCheck); len(r.Diffs) != 0 || r.Checked < 4 {
		t.Fatalf("recount after posting = %+v", r)
	}

	// Портим: неверное количество, потерянная строка, строка с нулями, ставшая ненулевой, лишняя строка склада без проводок.
	loc, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH3", Name: "Warehouse 3",
		Account: env.accountID(cGoods)})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create location: %v, %v", vs, err)
	}
	for _, q := range []string{
		fmt.Sprintf(`UPDATE item_stocks SET qty = 99 WHERE item_id = %d AND location_id = %d`, pen, env.main),
		fmt.Sprintf(`DELETE FROM item_stocks WHERE item_id = %d AND location_id = %d`, pen, env.other),
		fmt.Sprintf(`UPDATE item_stocks SET qty = 1, amount = 1 WHERE item_id = %d AND location_id = %d`, ink, env.other),
		fmt.Sprintf(`INSERT INTO item_stocks (item_id, location_id, qty, amount) VALUES (%d, %d, 2, 20)`, ink, loc.ID),
	} {
		if err = env.execStock(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	broken := env.stocksDump()
	r := env.recountStocks(ledger.RecountCheck)
	if len(r.Diffs) != 4 {
		t.Fatalf("check diffs = %v", stockDiffs(r))
	}
	if env.stocksDump() != broken {
		t.Error("check mode must not change stocks")
	}
	for i := 1; i < len(r.Diffs); i++ {
		a, b := r.Diffs[i-1], r.Diffs[i]
		if a.Item > b.Item || (a.Item == b.Item && a.Location >= b.Location) {
			t.Errorf("diffs are not ordered: %v", stockDiffs(r))
		}
	}
	if got := env.stockRow(pen, env.main, "USD"); got != "99/600" {
		t.Errorf("stock after check = %s", got)
	}

	if fixed := env.recountStocks(ledger.RecountFix); !reflect.DeepEqual(fixed.Diffs, r.Diffs) {
		t.Errorf("fix diffs = %v, want %v", stockDiffs(fixed), stockDiffs(r))
	}
	if r = env.recountStocks(ledger.RecountCheck); len(r.Diffs) != 0 {
		t.Errorf("recount after fix = %v", stockDiffs(r))
	}
	if got := env.stockRow(pen, env.main, "USD"); got != "6/600" {
		t.Errorf("fixed stock = %s", got)
	}
	if got := env.stockRow(pen, env.other, "USD"); got != "7/70" {
		t.Errorf("restored stock = %s", got)
	}
	if got := env.stockRow(ink, env.other, "USD"); got != "0/0" {
		t.Errorf("zeroed stock = %s", got)
	}
	// Лишняя строка склада без проводок обнулена, а не удалена (как при снятии проведения).
	if got := env.stockRow(ink, loc.ID, "USD"); got != "0/0" {
		t.Errorf("extra stock = %s", got)
	}
}

// Остатки партий FIFO: строки партий восстанавливаются из item_lot_id проведенных проводок; нулевой итог партии - нет
// строки; непроведенные операции не учитываются.
func TestRecountItemStocksLots(t *testing.T) {
	env := newStockEnv(t)
	pen, main := int64(env.pen.ID), int64(env.main)
	cur := func(code string) (int64, string) {
		return int64(env.accountID(code)), env.queryStr(`SELECT currency_id FROM ledger_accounts WHERE full_code = ?`, code)
	}
	goodsID, goodsCur := cur(cGoods)
	chkID, chkCur := cur(cChecking)
	batch := func(date int64) int64 {
		res, err := env.svc.DB().ExecContext(env.ctx, `INSERT INTO ledger_batch (ledger_operation_id, date_time) VALUES ('general', ?)`, date)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	lot := func(b int64) int64 {
		res, err := env.svc.DB().ExecContext(env.ctx, `INSERT INTO item_lot (item_id, ledger_batch_id) VALUES (?, ?)`, pen, b)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	// move добавляет проводку по товарам с партией (0 - средняя) и встречную по счету расчетов.
	move := func(b, lotID, qty, amount int64) {
		var l any
		if lotID != 0 {
			l = lotID
		}
		if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, currency_id, amount, location_id, item_id, qty, item_lot_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, b, goodsID, goodsCur, amount, main, pen, qty, l); err != nil {
			t.Fatal(err)
		}
		if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, currency_id, amount) VALUES (?, ?, ?, ?)`,
			b, chkID, chkCur, -amount); err != nil {
			t.Fatal(err)
		}
	}
	b1, b2, b3, draft := batch(20260101000000), batch(20260102000000), batch(20260103000000), batch(20260104000000)
	l1, l2, l3 := lot(b1), lot(b2), lot(draft)
	move(b1, l1, 10, 1000)
	move(b2, l2, 5, 500)
	move(b2, 0, 2, 20) // средняя в той же операции
	move(b3, l1, -4, -400)
	move(b3, l2, -5, -500) // партия l2 израсходована полностью
	move(draft, l3, 1, 10)
	// Признак ставится при обходе остатков: триггер проведения их не создает.
	for _, b := range []int64{b1, b2, b3} {
		env.setPostedWithoutStocks(ledger.BatchID(b))
	}
	// Остатков нет вообще: проверка находит строки партии l1 и средней, исправление создает их.
	r := env.recountStocks(ledger.RecountCheck)
	want := []string{
		fmt.Sprintf("%d/%d/0: 0/0 -> 2/20", pen, main),
		fmt.Sprintf("%d/%d/%d: 0/0 -> 6/600", pen, main, l1),
	}
	if got := stockDiffs(r); !reflect.DeepEqual(got, want) || r.Checked < 2 {
		t.Fatalf("check diffs = %v (checked %d), want %v", got, r.Checked, want)
	}
	if env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, pen) != 0 {
		t.Fatal("check mode must not change stocks")
	}
	// Порча: неверная партия, лишняя строка израсходованной партии (должна исчезнуть), строка партии черновика.
	if err := env.execStock(`INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount) VALUES
		(?, ?, ?, 3, 30), (?, ?, ?, 1, 5), (?, ?, ?, 1, 10)`, pen, main, l1, pen, main, l2, pen, main, l3); err != nil {
		t.Fatal(err)
	}
	r = env.recountStocks(ledger.RecountFix)
	want = []string{
		fmt.Sprintf("%d/%d/0: 0/0 -> 2/20", pen, main),
		fmt.Sprintf("%d/%d/%d: 3/30 -> 6/600", pen, main, l1),
		fmt.Sprintf("%d/%d/%d: 1/5 -> 0/0", pen, main, l2),
		fmt.Sprintf("%d/%d/%d: 1/10 -> 0/0", pen, main, l3),
	}
	if got := stockDiffs(r); !reflect.DeepEqual(got, want) {
		t.Errorf("fix diffs = %v, want %v", got, want)
	}
	if got := env.queryStr(`SELECT group_concat(item_lot_id || ':' || qty || '/' || amount, ';') FROM
		(SELECT * FROM item_stocks WHERE item_id = ` + strconv.FormatInt(pen, 10) + ` ORDER BY item_lot_id)`); got != fmt.Sprintf("0:2/20;%d:6/600", l1) {
		t.Errorf("stocks = %s", got)
	}
	if r = env.recountStocks(ledger.RecountCheck); len(r.Diffs) != 0 {
		t.Errorf("recount after fix = %v", stockDiffs(r))
	}
}

// Итог истории, недопустимый как остаток (расход без прихода), исправить нельзя: ошибка, остатки не меняются.
func TestRecountItemStocksInvalidHistory(t *testing.T) {
	env := newStockEnv(t)
	b := env.newBatch(env.stockLine(cGoods, -100, env.pen.ID, env.main, -1), env.line(cChecking, 100))
	env.setPostedWithoutStocks(b)
	if r := env.recountStocks(ledger.RecountCheck); len(r.Diffs) != 1 {
		t.Fatalf("check diffs = %v", stockDiffs(r))
	}
	before := env.stocksDump()
	_, err := env.svc.RecountItemStocks(env.ctx, ledger.RecountFix)
	if err == nil || !strings.Contains(err.Error(), "invalid stock") {
		t.Fatalf("fix err = %v", err)
	}
	if env.stocksDump() != before {
		t.Error("failed fix must not change stocks")
	}
}
