package database

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// purchAt разносит закупку qty товара на amount на склад MAIN с датой dt.
func (e *fifoEnv) purchAt(dt int64, qty ledger.Quantity, amount ledger.Amount) ledger.PurchTable {
	e.t.Helper()
	in := e.in(e.goodsLine(qty, amount))
	in.DateTime = dt
	return e.postP(e.newP(in).ID)
}

// saleAt сохраняет продажу qty товара со склада loc с выручкой amount и датой dt, не разнося.
func (e *fifoEnv) saleAt(dt int64, loc ledger.LocationID, qty ledger.Quantity, amount ledger.Amount) ledger.SalesTable {
	e.t.Helper()
	in := e.sin(e.goodsSale(qty, amount))
	in.DateTime, in.LocationID = dt, loc
	return e.newS(in)
}

// jln возвращает строку журнала ТМЦ с товаром.
func (e *fifoEnv) jln(qty ledger.Quantity, amount ledger.Amount) ledger.InventLineInput {
	return ledger.InventLineInput{ItemID: e.item, Qty: qty, Amount: amount}
}

// writeoffJ возвращает списание со склада loc на счет EXP с датой dt.
func (e *fifoEnv) writeoffJ(dt int64, loc ledger.LocationID, lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: dt, OperationID: ledger.InventWriteoffOperation, FromLocationID: loc,
		ToAccountID: e.exp, Lines: lines}
}

// correctionJ возвращает корректировку склада MAIN (парные счета излишков и недостач - EXP) с датой dt.
func (e *fifoEnv) correctionJ(dt int64, lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: dt, OperationID: ledger.InventCorrectionOperation, FromLocationID: e.loc,
		FromAccountID: e.exp, ToAccountID: e.exp, Lines: lines}
}

// transferJ возвращает перемещение qty товара со склада from на склад to с датой dt (сумма строки не задана).
func (e *fifoEnv) transferJ(dt int64, from, to ledger.LocationID, qty ledger.Quantity) ledger.InventInput {
	return ledger.InventInput{DateTime: dt, OperationID: ledger.InventTransferOperation, FromLocationID: from,
		ToLocationID: to, Lines: []ledger.InventLineInput{e.jln(qty, 0)}}
}

// fifoDump - docDump плюс журналы ТМЦ, их строки и остатки партий: по нему проверяется отсутствие изменений.
func (e *fifoEnv) fifoDump() string {
	e.t.Helper()
	return e.docDump() + "#" + e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT j.id || '|' ||
	  ifnull(j.ledger_batch_id, 'N') || '|' || j.amount_sum || '|' || t.id || '|' || t.qty || '|' || t.amount AS x
	  FROM invent_journal j JOIN invent_trans t ON t.invent_journal_id = j.id ORDER BY t.id)`) + "#" +
		e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT item_id || '|' || location_id || '|' || item_lot_id || '|' ||
	  qty || '|' || amount AS x FROM item_stocks ORDER BY item_id, location_id, item_lot_id)`) + "#" +
		itoa(e.queryInt(`SELECT count(*) FROM item_lot`))
}

// journal создает и разносит журнал ТМЦ, ожидая успеха.
func (e *fifoEnv) journal(in ledger.InventInput) ledger.InventJournal {
	e.t.Helper()
	j, vs, err := e.svc.CreateInventJournal(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create journal: %+v, %v", vs, err)
	}
	if j, vs, err = e.svc.PostInventJournal(e.ctx, j.ID); err != nil || len(vs) > 0 || !j.Posted {
		e.t.Fatalf("post journal %d: %+v, %v", j.ID, vs, err)
	}
	return j
}

// journalViolations создает журнал ТМЦ и разносит его, ожидая нарушения; проверяет, что разноска БД не изменила.
func (e *fifoEnv) journalViolations(in ledger.InventInput) []ledger.Violation {
	e.t.Helper()
	j, vs, err := e.svc.CreateInventJournal(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create journal: %+v, %v", vs, err)
	}
	before := e.fifoDump()
	if _, vs, err = e.svc.PostInventJournal(e.ctx, j.ID); err != nil || len(vs) == 0 {
		e.t.Fatalf("post journal %d: violations = %+v, err = %v, want violations", j.ID, vs, err)
	}
	if e.fifoDump() != before {
		e.t.Errorf("post journal %d: the database changed", j.ID)
	}
	return vs
}

// unpostJournal отменяет разноску журнала ТМЦ; при нарушениях проверяет, что БД не изменилась.
func (e *fifoEnv) unpostJournal(id ledger.InventJournalID) []ledger.Violation {
	e.t.Helper()
	before := e.fifoDump()
	_, vs, err := e.svc.UnpostInventJournal(e.ctx, id)
	if err != nil {
		e.t.Fatalf("unpost journal %d: %v", id, err)
	}
	if len(vs) > 0 && e.fifoDump() != before {
		e.t.Errorf("unpost journal %d: the database changed after violations", id)
	}
	return vs
}

// accountAmounts возвращает суммы проводок операции b по счету acc по порядку.
func accountAmounts(b ledger.Batch, acc ledger.AccountID) []ledger.Amount {
	var res []ledger.Amount
	for _, l := range b.Lines {
		if l.AccountID == acc {
			res = append(res, l.Amount)
		}
	}
	return res
}

// Продажа FIFO: часть количества - себестоимость по первой партии; продажа, захватывающая обе партии, - две пары
// проводок (склад и себестоимость) по частям, себестоимость строки - их сумма, округление без потери копеек.
func TestFIFOSaleCost(t *testing.T) {
	env := newFIFOEnv(t)
	p1 := env.purchAt(fifoDay(1), 3, 100)
	p2 := env.purchAt(fifoDay(2), 7, 200)
	s1 := env.postS(env.saleAt(fifoDay(3), env.loc, 2, 500).ID)
	b1 := env.batchOf(s1.BatchID)
	if got := env.stockLines(b1); s1.Lines[0].Cost != 67 || !reflect.DeepEqual(got, []string{"-2/-67@" + bref(p1.BatchID)}) ||
		!reflect.DeepEqual(accountAmounts(b1, env.cogs), []ledger.Amount{67}) {
		t.Errorf("first sale: cost %d, lines %v, cogs %v", s1.Lines[0].Cost, got, accountAmounts(b1, env.cogs))
	}
	s2 := env.postS(env.saleAt(fifoDay(3), env.loc, 5, 900).ID)
	b2 := env.batchOf(s2.BatchID)
	if got := env.stockLines(b2); s2.Lines[0].Cost != 147 ||
		!reflect.DeepEqual(got, []string{"-1/-33@" + bref(p1.BatchID), "-4/-114@" + bref(p2.BatchID)}) ||
		!reflect.DeepEqual(accountAmounts(b2, env.cogs), []ledger.Amount{33, 114}) {
		t.Errorf("second sale: cost %d, lines %v, cogs %v", s2.Lines[0].Cost, got, accountAmounts(b2, env.cogs))
	}
	if got := env.queryInt(`SELECT cost FROM sales_line WHERE id = ?`, s2.Lines[0].ID); got != 147 {
		t.Errorf("stored cost = %d, want 147", got)
	}
	// 100 + 200 = 67 + 33 + 114 + 86: копейки не теряются.
	if got := env.lotStocks(env.item, env.loc); got != bref(p2.BatchID)+":3/86" {
		t.Errorf("lot stocks = %s", got)
	}
	if vs := env.postSViolations(env.saleAt(fifoDay(3), env.loc, 4, 100).ID); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockInsufficient}) {
		t.Errorf("sale over stock: %v", vs)
	}
}

// Продажа FIFO в двух валютах: шапка в EUR, склад в USD; себестоимость в EUR - по курсу документа на каждую часть,
// торговая пара закрывает небаланс.
func TestFIFOSaleTwoCurrencies(t *testing.T) {
	env := newFIFOEnv(t)
	env.purchAt(fifoDay(1), 3, 100)
	env.purchAt(fifoDay(2), 7, 200)
	incTotal, _ := env.currencyTotal("INCT", ledger.KindIncome, "USD", "EUR")
	costTotal, _ := env.currencyTotal("COGST", ledger.KindExpenses, "EUR")
	env.setGroup(ledger.ItemGroupInput{IncomeAccount: incTotal, CostAccount: costTotal, CostMethod: ledger.CostFIFO})
	in := env.sin(env.goodsSale(5, 100))
	in.DateTime, in.AccountID, in.LocationAmount = fifoDay(3), env.bankEUR, 110
	s := env.postS(env.newS(in).ID)
	// Части 100 (вся первая партия) и 57 (2/7 второй); в EUR: 100*100/110 -> 91, 57*100/110 -> 52.
	want := []string{"BANKE~1: 100", "INCT~1~EUR: -100", "COGST~1~EUR: 91", "STOCK~1: -100", "COGST~1~EUR: 52", "STOCK~1: -57",
		cTradingOf("EUR") + ": -143", cTradingOf("USD") + ": 157"}
	if got := lineCodes(env.batchOf(s.BatchID)); !reflect.DeepEqual(got, want) || s.Lines[0].Cost != 157 {
		t.Errorf("lines = %v, want %v; cost %d", got, want, s.Lines[0].Cost)
	}
}

// Отмена: закупку, из партии которой продавали, отменить нельзя; отмена продажи, обнулившей партию, возвращает
// строку остатка партии с количеством и суммой и обнуляет себестоимость строки.
func TestFIFOSaleUnpost(t *testing.T) {
	env := newFIFOEnv(t)
	p1 := env.purchAt(fifoDay(1), 3, 100)
	p2 := env.purchAt(fifoDay(2), 7, 200)
	s := env.postS(env.saleAt(fifoDay(3), env.loc, 4, 500).ID)
	if got := env.lotStocks(env.item, env.loc); got != bref(p2.BatchID)+":6/171" {
		t.Fatalf("lot stocks after the sale = %s", got)
	}
	before := env.fifoDump()
	_, vs, err := env.svc.UnpostPurchTable(env.ctx, p1.ID)
	if err != nil || !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) {
		t.Errorf("unpost a used purchase: %+v, %v", vs, err)
	}
	if env.fifoDump() != before {
		t.Error("database changed after a rejected purchase unpost")
	}
	s = env.unpostS(s.ID)
	if got := env.lotStocks(env.item, env.loc); got != bref(p1.BatchID)+":3/100;"+bref(p2.BatchID)+":7/200" || s.Lines[0].Cost != 0 {
		t.Errorf("after unposting the sale: lot stocks %s, cost %d", got, s.Lines[0].Cost)
	}
	env.unpostP(p1.ID)
}

// Списание и недостача корректировки FIFO: сумма строки расчетная по партиям (введенная не учитывается) и
// записывается в строку журнала; парные проводки - на каждую часть; отмена возвращает остатки партий.
func TestFIFOWriteoffAndShortage(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 3, 100)
	r2 := env.receipt(fifoDay(2), 7, 200)
	wo := env.journal(env.writeoffJ(fifoDay(3), env.loc, env.jln(4, 999)))
	b := env.batchOf(wo.BatchID)
	if got := env.stockLines(b); wo.Lines[0].Amount != 129 || wo.AmountSum != 129 ||
		!reflect.DeepEqual(got, []string{"-3/-100@" + bref(r1.ID), "-1/-29@" + bref(r2.ID)}) ||
		!reflect.DeepEqual(accountAmounts(b, env.exp), []ledger.Amount{100, 29}) {
		t.Errorf("writeoff: amount %d/%d, lines %v, pair %v", wo.Lines[0].Amount, wo.AmountSum, got, accountAmounts(b, env.exp))
	}
	if got := env.queryInt(`SELECT amount FROM invent_trans WHERE id = ?`, wo.Lines[0].ID); got != -129 {
		t.Errorf("stored writeoff amount = %d, want -129", got)
	}
	corr := env.journal(env.correctionJ(fifoDay(4), env.jln(-2, 0)))
	b = env.batchOf(corr.BatchID)
	if got := env.stockLines(b); corr.Lines[0].Amount != -57 ||
		!reflect.DeepEqual(got, []string{"-2/-57@" + bref(r2.ID)}) || !reflect.DeepEqual(accountAmounts(b, env.exp), []ledger.Amount{57}) {
		t.Errorf("shortage: amount %d, lines %v, pair %v", corr.Lines[0].Amount, got, accountAmounts(b, env.exp))
	}
	if got := env.lotStocks(env.item, env.loc); got != bref(r2.ID)+":4/114" {
		t.Errorf("lot stocks = %s", got)
	}
	if vs := env.journalViolations(env.writeoffJ(fifoDay(5), env.loc, env.jln(5, 0))); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockInsufficient}) {
		t.Errorf("writeoff over stock: %v", vs)
	}
	if vs := env.unpostJournal(corr.ID); len(vs) > 0 {
		t.Fatalf("unpost the shortage: %v", vs)
	}
	if vs := env.unpostJournal(wo.ID); len(vs) > 0 {
		t.Fatalf("unpost the writeoff: %v", vs)
	}
	if got := env.lotStocks(env.item, env.loc); got != bref(r1.ID)+":3/100;"+bref(r2.ID)+":7/200" {
		t.Errorf("lot stocks after unpost = %s", got)
	}
}

// Переоценка корректировкой (qty = 0) по трем партиям вверх и вниз: доли по количеству, остаток округления - последней
// партии, по проводке на партию и парная на каждую; уход партии ниже нуля - нарушение; отмену переоценки после
// списания из затронутой партии запрещает нарушение, после отмены списания - разрешает.
func TestFIFORevaluation(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 1, 100)
	r2 := env.receipt(fifoDay(2), 2, 200)
	r3 := env.receipt(fifoDay(3), 3, 300)
	lots := func(a, b, c string) string {
		return bref(r1.ID) + ":" + a + ";" + bref(r2.ID) + ":" + b + ";" + bref(r3.ID) + ":" + c
	}
	up := env.journal(env.correctionJ(fifoDay(4), env.jln(0, 60)))
	b := env.batchOf(up.BatchID)
	if got := env.stockLines(b); !reflect.DeepEqual(got, []string{"0/10@" + bref(r1.ID), "0/20@" + bref(r2.ID), "0/30@" + bref(r3.ID)}) ||
		!reflect.DeepEqual(accountAmounts(b, env.exp), []ledger.Amount{-10, -20, -30}) || up.Lines[0].Amount != 60 {
		t.Errorf("revaluation up: lines %v, pair %v", got, accountAmounts(b, env.exp))
	}
	if got := env.lotStocks(env.item, env.loc); got != lots("1/110", "2/220", "3/330") {
		t.Errorf("lot stocks after up = %s", got)
	}
	// -61: -10.17 -> -10, -20.33 -> -20, остаток -31 - последней партии.
	down := env.journal(env.correctionJ(fifoDay(5), env.jln(0, -61)))
	b = env.batchOf(down.BatchID)
	if got := env.stockLines(b); !reflect.DeepEqual(got, []string{"0/-10@" + bref(r1.ID), "0/-20@" + bref(r2.ID), "0/-31@" + bref(r3.ID)}) ||
		!reflect.DeepEqual(accountAmounts(b, env.exp), []ledger.Amount{10, 20, 31}) {
		t.Errorf("revaluation down: lines %v, pair %v", got, accountAmounts(b, env.exp))
	}
	if got := env.lotStocks(env.item, env.loc); got != lots("1/100", "2/200", "3/299") {
		t.Errorf("lot stocks after down = %s", got)
	}
	if vs := env.journalViolations(env.correctionJ(fifoDay(6), env.jln(0, -700))); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockInsufficient}) {
		t.Errorf("revaluation below zero: %v", vs)
	}
	wo := env.journal(env.writeoffJ(fifoDay(6), env.loc, env.jln(1, 0)))
	if vs := env.unpostJournal(down.ID); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) {
		t.Errorf("unpost the revaluation after a writeoff: %v", vs)
	}
	if vs := env.unpostJournal(wo.ID); len(vs) > 0 {
		t.Fatalf("unpost the writeoff: %v", vs)
	}
	if vs := env.unpostJournal(down.ID); len(vs) > 0 {
		t.Fatalf("unpost the revaluation: %v", vs)
	}
	if got := env.lotStocks(env.item, env.loc); got != lots("1/110", "2/220", "3/330") {
		t.Errorf("lot stocks after unpost = %s", got)
	}
}

// Перемещение журналом ТМЦ: вся партия и часть партии переносятся с теми же партиями и датами, сумма строки -
// расчетная; продажа на получателе берет перенесенную партию по ее дате раньше местной; двойной перенос (A -> B -> C);
// отмена перемещения после расхода на получателе - нарушение, до него - успешно; склады в разных валютах - нарушение.
func TestFIFOTransferJournal(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 10, 1000)
	r2 := env.receipt(fifoDay(2), 10, 1500)
	wh2 := env.newLocation("WH2", env.stock)
	wh3 := env.newLocation("WH3", env.stock)
	local := env.post(env.receiptAt(fifoDay(2), wh2, 1, 500))
	tr := env.journal(env.transferJ(fifoDay(3), env.loc, wh2, 15))
	if got := env.stockLines(env.batchOf(tr.BatchID)); tr.Lines[0].Amount != 1750 || !reflect.DeepEqual(got, []string{
		"-10/-1000@" + bref(r1.ID), "-5/-750@" + bref(r2.ID), "10/1000@" + bref(r1.ID), "5/750@" + bref(r2.ID)}) {
		t.Errorf("transfer: amount %d, lines %v", tr.Lines[0].Amount, got)
	}
	if env.lotStocks(env.item, env.loc) != bref(r2.ID)+":5/750" ||
		env.lotStocks(env.item, wh2) != bref(r1.ID)+":10/1000;"+bref(r2.ID)+":5/750;"+bref(local.ID)+":1/500" {
		t.Errorf("stocks: MAIN %s, WH2 %s", env.lotStocks(env.item, env.loc), env.lotStocks(env.item, wh2))
	}
	tr2 := env.journal(env.transferJ(fifoDay(4), wh2, wh3, 3))
	if got := env.lotStocks(env.item, wh3); got != bref(r1.ID)+":3/300" {
		t.Errorf("WH3 = %s", got)
	}
	s := env.postS(env.saleAt(fifoDay(5), wh2, 10, 5000).ID)
	if got := env.stockLines(env.batchOf(s.BatchID)); s.Lines[0].Cost != 1150 ||
		!reflect.DeepEqual(got, []string{"-7/-700@" + bref(r1.ID), "-3/-450@" + bref(r2.ID)}) {
		t.Errorf("sale at the destination: cost %d, lines %v", s.Lines[0].Cost, got)
	}
	if vs := env.unpostJournal(tr.ID); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) {
		t.Errorf("unpost the transfer after a sale: %v", vs)
	}
	env.unpostS(s.ID)
	if vs := env.unpostJournal(tr2.ID); len(vs) > 0 {
		t.Fatalf("unpost the second transfer: %v", vs)
	}
	if vs := env.unpostJournal(tr.ID); len(vs) > 0 {
		t.Fatalf("unpost the transfer: %v", vs)
	}
	if env.lotStocks(env.item, env.loc) != bref(r1.ID)+":10/1000;"+bref(r2.ID)+":10/1500" ||
		env.lotStocks(env.item, wh2) != bref(local.ID)+":1/500" || env.lotStocks(env.item, wh3) != "" {
		t.Errorf("stocks after unpost: MAIN %s, WH2 %s, WH3 %s", env.lotStocks(env.item, env.loc),
			env.lotStocks(env.item, wh2), env.lotStocks(env.item, wh3))
	}
	whEUR := env.newLocation("WHE", env.account("STOCKE", "EUR", ledger.KindAssets, 0))
	if vs := env.journalViolations(env.transferJ(fifoDay(6), env.loc, whEUR, 1)); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockFIFOTransferCurrency}) {
		t.Errorf("transfer to another currency: %v", vs)
	}
}

// transLog включает журнал изменений ledger_trans (тестовые триггеры) и возвращает функцию, которая отдает виды
// изменений ("insert", "update", "delete") с прошлого вызова без повторов и очищает журнал.
func (e *testEnv) transLog() func() []string {
	e.t.Helper()
	for _, q := range []string{`CREATE TABLE test_trans_log (op TEXT NOT NULL)`,
		`CREATE TRIGGER test_trans_log_insert AFTER INSERT ON ledger_trans BEGIN INSERT INTO test_trans_log VALUES ('insert'); END`,
		`CREATE TRIGGER test_trans_log_update AFTER UPDATE ON ledger_trans BEGIN INSERT INTO test_trans_log VALUES ('update'); END`,
		`CREATE TRIGGER test_trans_log_delete AFTER DELETE ON ledger_trans BEGIN INSERT INTO test_trans_log VALUES ('delete'); END`,
	} {
		if err := e.exec(q); err != nil {
			e.t.Fatal(err)
		}
	}
	return func() []string {
		e.t.Helper()
		var res []string
		if s := e.queryStr(`SELECT ifnull(group_concat(op, ','), '') FROM (SELECT DISTINCT op FROM test_trans_log ORDER BY op)`); s != "" {
			res = strings.Split(s, ",")
		}
		if err := e.exec(`DELETE FROM test_trans_log`); err != nil {
			e.t.Fatal(err)
		}
		return res
	}
}

// Проведение и снятие проведения не меняют строки ledger_trans ни у одного типа операций: у ручной операции строки
// и партии до и после совпадают, а документы при разноске строки только создают (уже с партиями: приходы - новые
// партии, «сразу в расход» - партия прихода, расход, переоценка и перемещение - части по партиям), при отмене - только
// удаляют вместе с операцией; UPDATE строк не бывает.
func TestPostingKeepsLines(t *testing.T) {
	env := newFIFOEnv(t)
	env.setGroup(ledger.ItemGroupInput{ExpenseOnPurchase: ledger.ExpenseYes, ExpenseAccount: env.exp, IncomeAccount: env.inc,
		CostAccount: env.cogs, CostMethod: ledger.CostFIFO})
	log := env.transLog()
	general := func(name string, id ledger.BatchID) {
		t.Helper()
		log()
		before := env.transDump()
		env.post(id)
		if got := log(); len(got) > 0 || env.transDump() != before {
			t.Errorf("%s post: changes %v", name, got)
		}
		env.unpost(id)
		if got := log(); len(got) > 0 || env.transDump() != before {
			t.Errorf("%s unpost: changes %v", name, got)
		}
		env.post(id)
		log()
	}
	r := env.receiptAt(fifoDay(1), env.loc, 10, 1000)
	general("general receipt", r)
	general("general expense", env.expense(fifoDay(2), env.lotOf(r), 2, 200))
	general("general revaluation", env.reval(fifoDay(3), env.lotOf(r), 40))

	doc := func(name string, post func(), unpost func()) {
		t.Helper()
		log()
		post()
		if got := log(); slices.Contains(got, "update") || slices.Contains(got, "delete") {
			t.Errorf("%s post: changes %v, want inserts only", name, got)
		}
		unpost()
		if got := log(); slices.Contains(got, "update") || slices.Contains(got, "insert") {
			t.Errorf("%s unpost: changes %v, want deletes only", name, got)
		}
		post()
		log()
	}
	exp := env.goodsLine(4, 800)
	exp.Expensed = true
	pin := env.in(exp, env.goodsLine(5, 500))
	pin.DateTime = fifoDay(4)
	p := env.newP(pin)
	doc("purchase", func() { env.postP(p.ID) }, func() { env.unpostP(p.ID) })
	s := env.saleAt(fifoDay(5), env.loc, 3, 600)
	doc("sale", func() { env.postS(s.ID) }, func() { env.unpostS(s.ID) })
	wh2 := env.newLocation("WH2", env.stock)
	for _, c := range []struct {
		name string
		in   ledger.InventInput
	}{
		{"income", ledger.InventInput{DateTime: fifoDay(6), OperationID: ledger.InventIncomeOperation, ToLocationID: env.loc,
			FromAccountID: env.bank, Lines: []ledger.InventLineInput{env.jln(2, 300)}}},
		{"writeoff", env.writeoffJ(fifoDay(7), env.loc, env.jln(1, 0))},
		{"correction", env.correctionJ(fifoDay(8), env.jln(-1, 0), env.jln(1, 100))},
		{"transfer", env.transferJ(fifoDay(9), env.loc, wh2, 2)},
	} {
		name := c.name
		j, vs, err := env.svc.CreateInventJournal(env.ctx, c.in)
		if err != nil || len(vs) > 0 {
			t.Fatalf("%s: %+v, %v", name, vs, err)
		}
		doc(name, func() {
			if _, vs, err := env.svc.PostInventJournal(env.ctx, j.ID); err != nil || len(vs) > 0 {
				t.Fatalf("post %s: %+v, %v", name, vs, err)
			}
		}, func() {
			if vs := env.unpostJournal(j.ID); len(vs) > 0 {
				t.Fatalf("unpost %s: %+v", name, vs)
			}
		})
	}
}
