package database

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// fifoDay возвращает момент 12:00 UTC дня d марта 2026 (YYYYMMDDhhmmss).
func fifoDay(d int64) int64 { return 20260300120000 + d*1_000_000 }

// fifoEnv - БД тестов закупок (docEnv), где группа DOCG ведется по FIFO.
type fifoEnv struct {
	*docEnv
}

func newFIFOEnv(t *testing.T) *fifoEnv {
	t.Helper()
	env := &fifoEnv{docEnv: newDocEnv(t)}
	env.setCostMethod(env.group, ledger.CostFIFO)
	return env
}

// setCostMethod задает собственный способ оценки группы напрямую в БД.
func (e *testEnv) setCostMethod(g ledger.ItemGroupID, m ledger.CostMethod) {
	e.t.Helper()
	if err := e.exec(`UPDATE item_group SET cost_method_id = ? WHERE id = ?`, m.DBValue(), int64(g)); err != nil {
		e.t.Fatal(err)
	}
}

// stockLn возвращает строку счета склада STOCK с товаром на складе loc.
func (e *fifoEnv) stockLn(loc ledger.LocationID, qty ledger.Quantity, amount ledger.Amount) ledger.BatchLineInput {
	return ledger.BatchLineInput{AccountID: e.stock, Amount: amount, ItemID: e.item, LocationID: loc, Qty: qty}
}

// general сохраняет непроведенную ручную операцию.
func (e *fifoEnv) general(dt int64, lines ...ledger.BatchLineInput) ledger.BatchID {
	e.t.Helper()
	return e.saveBatch(ledger.BatchInput{DateTime: dt, Lines: lines}).ID
}

// receiptAt сохраняет ручной приход товара на склад loc (кредит BANK), не проводя.
func (e *fifoEnv) receiptAt(dt int64, loc ledger.LocationID, qty ledger.Quantity, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	return e.general(dt, e.stockLn(loc, qty, amount), ledger.BatchLineInput{AccountID: e.bank, Amount: -amount})
}

// receipt проводит ручной приход товара на склад MAIN.
func (e *fifoEnv) receipt(dt int64, qty ledger.Quantity, amount ledger.Amount) ledger.Batch {
	e.t.Helper()
	return e.post(e.receiptAt(dt, e.loc, qty, amount))
}

// expenseAt сохраняет ручной расход qty товара со склада loc суммой amount (дебет EXP), не проводя.
func (e *fifoEnv) expenseAt(dt int64, loc ledger.LocationID, qty ledger.Quantity, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	return e.general(dt, e.stockLn(loc, -qty, -amount), ledger.BatchLineInput{AccountID: e.exp, Amount: amount})
}

// expense - expenseAt со склада MAIN.
func (e *fifoEnv) expense(dt int64, qty ledger.Quantity, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	return e.expenseAt(dt, e.loc, qty, amount)
}

// reval сохраняет ручную переоценку товара на складе MAIN на amount (кредит EXP), не проводя.
func (e *fifoEnv) reval(dt int64, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	return e.general(dt, e.stockLn(e.loc, 0, amount), ledger.BatchLineInput{AccountID: e.exp, Amount: -amount})
}

// lotOf возвращает партию, созданную операцией batch (ровно одну).
func (e *testEnv) lotOf(batch ledger.BatchID) ledger.LotID {
	e.t.Helper()
	if n := e.queryInt(`SELECT count(*) FROM item_lot WHERE ledger_batch_id = ?`, int64(batch)); n != 1 {
		e.t.Fatalf("lots of batch %d = %d, want 1", batch, n)
	}
	return ledger.LotID(e.queryInt(`SELECT id FROM item_lot WHERE ledger_batch_id = ?`, int64(batch)))
}

// lotStocks возвращает остатки партий номенклатуры на складе в порядке FIFO: "b<операция-источник>:qty/amount;...".
func (e *testEnv) lotStocks(item ledger.ItemID, loc ledger.LocationID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT 'b' || l.ledger_batch_id || ':' || s.qty || '/' ||
	  s.amount AS x FROM item_stocks s JOIN item_lot l ON l.id = s.item_lot_id WHERE s.item_id = ? AND s.location_id = ?
	  ORDER BY l.lot_date_time, l.id)`, int64(item), int64(loc))
}

// stockLines возвращает строки операции b по номенклатуре как "qty/amount@b<операция партии>" (без партии - "@-").
func (e *testEnv) stockLines(b ledger.Batch) []string {
	e.t.Helper()
	var res []string
	for _, l := range b.Lines {
		if l.Item.ID == 0 {
			continue
		}
		src := "-"
		if l.Lot != 0 {
			src = "b" + itoa(e.queryInt(`SELECT ledger_batch_id FROM item_lot WHERE id = ?`, int64(l.Lot)))
		}
		res = append(res, itoa(int64(l.Qty))+"/"+itoa(int64(l.Amount))+"@"+src)
	}
	return res
}

// bref возвращает "b<id>" для сравнения с lotStocks и stockLines.
func bref(id ledger.BatchID) string { return "b" + itoa(int64(id)) }

// vkeys возвращает ключи нарушений.
func vkeys(vs []ledger.Violation) []string {
	res := make([]string, len(vs))
	for i, v := range vs {
		res[i] = v.Key
	}
	return res
}

// unpostViolations снимает проведение операции, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *testEnv) unpostViolations(id ledger.BatchID) []ledger.Violation {
	e.t.Helper()
	before := e.dump() + e.stocksDump()
	_, vs, err := e.svc.UnpostBatch(e.ctx, id)
	if err != nil || len(vs) == 0 {
		e.t.Fatalf("unpost batch %d: violations = %v, err = %v, want violations", id, vs, err)
	}
	if after := e.dump() + e.stocksDump(); after != before {
		e.t.Errorf("database changed after rejected unposting")
	}
	return vs
}

// Ручная операция: приход создает партию (дата - дата операции, источник - операция), строка получает партию,
// остаток - строку партии; отмена прихода без движений удаляет партию и строку остатка и сбрасывает партию строки.
// Номенклатура со средней - как раньше: без партий, строка остатка item_lot_id = 0.
func TestFIFOGeneralReceipt(t *testing.T) {
	env := newFIFOEnv(t)
	b := env.receipt(fifoDay(1), 10, 1000)
	lot := env.lotOf(b.ID)
	if got := env.queryInt(`SELECT lot_date_time FROM item_lot WHERE id = ?`, int64(lot)); got != fifoDay(1) {
		t.Errorf("lot date = %d", got)
	}
	if b.Lines[0].Lot != lot || b.Lines[1].Lot != 0 {
		t.Errorf("line lots = %d, %d, want %d, 0", b.Lines[0].Lot, b.Lines[1].Lot, lot)
	}
	if got := env.lotStocks(env.item, env.loc); got != bref(b.ID)+":10/1000" {
		t.Errorf("lot stocks = %s", got)
	}
	u := env.unpost(b.ID)
	if u.Lines[0].Lot != 0 || env.queryInt(`SELECT count(*) FROM item_lot`) != 0 ||
		env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.item)) != 0 {
		t.Errorf("after unpost: line lot = %d, lots = %d, stocks = %s", u.Lines[0].Lot,
			env.queryInt(`SELECT count(*) FROM item_lot`), env.lotStocks(env.item, env.loc))
	}
	// Повторное проведение создает новую партию.
	env.post(b.ID)
	if got := env.lotStocks(env.item, env.loc); got != bref(b.ID)+":10/1000" {
		t.Errorf("lot stocks after repost = %s", got)
	}

	avg := env.goods(env.createGroup("AVG").ID, "Avg").ID
	in := env.stockLn(env.loc, 3, 300)
	in.ItemID = avg
	out := env.stockLn(env.loc, -1, -100)
	out.ItemID = avg
	lots := env.queryInt(`SELECT count(*) FROM item_lot`)
	r := env.post(env.general(fifoDay(2), in, ledger.BatchLineInput{AccountID: env.bank, Amount: -300}))
	x := env.post(env.general(fifoDay(1), out, ledger.BatchLineInput{AccountID: env.exp, Amount: 100}))
	if r.Lines[0].Lot != 0 || x.Lines[0].Lot != 0 || env.queryInt(`SELECT count(*) FROM item_lot`) != lots {
		t.Errorf("average lines got lots: %+v, %+v", r.Lines[0], x.Lines[0])
	}
	if got := env.queryStr(`SELECT item_lot_id || ':' || qty || '/' || amount FROM item_stocks WHERE item_id = ?`, int64(avg)); got != "0:2/200" {
		t.Errorf("average stock = %s", got)
	}
}

// Ручная операция, расход: количество снимается по FIFO, введенная сумма раскладывается по частям пропорционально
// количеству (остаток - последней части), части получают примечание строки, парная строка не меняется; уход партии
// ниже нуля и нехватка количества - нарушения. Отмена возвращает остатки партий, строки остаются раздробленными без
// партий; повторное проведение назначает партии заново.
func TestFIFOGeneralExpense(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 10, 1000)
	r2 := env.receipt(fifoDay(2), 10, 1200)
	if vs := env.postViolations(env.expense(fifoDay(3), 15, 3000)); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockInsufficient}) {
		t.Errorf("negative lot: %v", vs)
	}
	if vs := env.postViolations(env.expense(fifoDay(3), 25, 100)); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockInsufficient}) {
		t.Errorf("not enough: %v", vs)
	}
	out := env.stockLn(env.loc, -15, -1500)
	out.Note = "sold"
	id := env.general(fifoDay(3), out, ledger.BatchLineInput{AccountID: env.exp, Amount: 1500})
	b := env.post(id)
	want := []string{"-10/-1000@" + bref(r1.ID), "-5/-500@" + bref(r2.ID)}
	if got := env.stockLines(b); !reflect.DeepEqual(got, want) {
		t.Errorf("stock lines = %v, want %v", got, want)
	}
	if b.Lines[1].AccountID != env.exp || b.Lines[1].Amount != 1500 || b.Lines[0].Note != "sold" || b.Lines[2].Note != "sold" {
		t.Errorf("lines = %+v", b.Lines)
	}
	if got := env.lotStocks(env.item, env.loc); got != bref(r2.ID)+":5/700" {
		t.Errorf("lot stocks = %s", got)
	}
	u := env.unpost(id)
	if got := env.stockLines(u); !reflect.DeepEqual(got, []string{"-10/-1000@-", "-5/-500@-"}) {
		t.Errorf("unposted lines = %v", got)
	}
	if got, w := env.lotStocks(env.item, env.loc), bref(r1.ID)+":10/1000;"+bref(r2.ID)+":10/1200"; got != w {
		t.Errorf("lot stocks after unpost = %s, want %s", got, w)
	}
	if got := env.stockLines(env.post(id)); !reflect.DeepEqual(got, want) {
		t.Errorf("reposted lines = %v, want %v", got, want)
	}
}

// Ручная операция, переоценка: сумма раскладывается по трем партиям пропорционально количеству (остаток - последней
// партии), вверх и вниз; уход партии ниже нуля и отсутствие партий - нарушения; отмена переоценки после расхода из
// затронутой партии - нарушение, после отмены расхода - успешно.
func TestFIFOGeneralRevaluation(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 1, 100)
	r2 := env.receipt(fifoDay(2), 1, 100)
	r3 := env.receipt(fifoDay(3), 1, 100)
	up := env.post(env.reval(fifoDay(4), 100))
	want := []string{"0/33@" + bref(r1.ID), "0/33@" + bref(r2.ID), "0/34@" + bref(r3.ID)}
	if got := env.stockLines(up); !reflect.DeepEqual(got, want) {
		t.Errorf("revaluation lines = %v, want %v", got, want)
	}
	stocks := bref(r1.ID) + ":1/133;" + bref(r2.ID) + ":1/133;" + bref(r3.ID) + ":1/134"
	if got := env.lotStocks(env.item, env.loc); got != stocks {
		t.Errorf("lot stocks = %s, want %s", got, stocks)
	}
	down := env.post(env.reval(fifoDay(5), -100))
	if got := env.stockLines(down); !reflect.DeepEqual(got, []string{"0/-33@" + bref(r1.ID), "0/-33@" + bref(r2.ID), "0/-34@" + bref(r3.ID)}) {
		t.Errorf("revaluation down lines = %v", got)
	}
	if vs := env.postViolations(env.reval(fifoDay(6), -301)); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockInsufficient}) {
		t.Errorf("below zero: %v", vs)
	}
	wh2 := env.newLocation("WH2", env.stock)
	noLots := env.general(fifoDay(6), env.stockLn(wh2, 0, 50), ledger.BatchLineInput{AccountID: env.exp, Amount: -50})
	if vs := env.postViolations(noLots); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFONoLots}) {
		t.Errorf("no lots: %v", vs)
	}
	sale := env.post(env.expense(fifoDay(7), 1, 100))
	vs := env.unpostViolations(down.ID)
	if !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) || vs[0].Params[ledger.ParamBatch] != itoa(int64(sale.ID)) {
		t.Errorf("unpost revaluation after an outflow: %+v", vs)
	}
	env.unpost(sale.ID)
	env.unpost(down.ID)
	if got := env.lotStocks(env.item, env.loc); got != stocks {
		t.Errorf("lot stocks after unpost = %s, want %s", got, stocks)
	}
}

// Порядок FIFO - по дате партии: приход задним числом без выбытий разрешен, и расход берет сначала его партию.
func TestFIFOLotDateOrder(t *testing.T) {
	env := newFIFOEnv(t)
	today := env.receipt(fifoDay(5), 10, 1500)
	yesterday := env.receipt(fifoDay(4), 10, 1000)
	b := env.post(env.expense(fifoDay(6), 4, 400))
	if got := env.stockLines(b); !reflect.DeepEqual(got, []string{"-4/-400@" + bref(yesterday.ID)}) {
		t.Errorf("expense lines = %v", got)
	}
	if got, w := env.lotStocks(env.item, env.loc), bref(yesterday.ID)+":6/600;"+bref(today.ID)+":10/1500"; got != w {
		t.Errorf("lot stocks = %s, want %s", got, w)
	}
}

// Хронология: расход раньше последнего движения по ключу и приход раньше последнего выбытия или переоценки -
// error.stock_fifo_backdated с датой, раньше которой нельзя; на ту же дату - разрешено.
func TestFIFOChronology(t *testing.T) {
	env := newFIFOEnv(t)
	format := env.queryStr(`SELECT date_format FROM settings WHERE id = 1`)
	check := func(name string, id ledger.BatchID, day int64) {
		t.Helper()
		vs := env.postViolations(id)
		if !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.FieldBatchDateTime, ledger.KeyStockFIFOBackdated}}) ||
			vs[0].Params[ledger.ParamDate] != ledger.FormatDate(fifoDay(day)/1_000_000, format) || vs[0].Params["item"] != "Goods" ||
			vs[0].Params["location"] != "MAIN" {
			t.Errorf("%s: %+v", name, vs)
		}
	}
	env.receipt(fifoDay(5), 10, 1000)
	check("expense before the last receipt", env.expense(fifoDay(4), 1, 100), 5)
	env.post(env.expense(fifoDay(6), 1, 100))
	check("receipt before the last outflow", env.receiptAt(fifoDay(5), env.loc, 1, 100), 6)
	env.post(env.receiptAt(fifoDay(6), env.loc, 1, 100))
	env.post(env.reval(fifoDay(8), 50))
	check("receipt before the last revaluation", env.receiptAt(fifoDay(7), env.loc, 1, 100), 8)
	check("revaluation before the last move", env.reval(fifoDay(7), 10), 8)
	env.post(env.expense(fifoDay(8), 1, 100))
}

// Отмена: закупку, из партии которой расходовали, отменить нельзя; отмена расхода, обнулившего партию, восстанавливает
// строку остатка; отмена закупки без движений удаляет партию и строку остатка. Партия закупки создается штатной
// разноской документа.
func TestFIFOUnpostReceipt(t *testing.T) {
	env := newFIFOEnv(t)
	p := env.postP(env.newP(env.in(env.goodsLine(10, 1000))).ID)
	lot := env.lotOf(p.BatchID)
	if got := env.stockLines(env.batchOf(p.BatchID)); !reflect.DeepEqual(got, []string{"10/1000@" + bref(p.BatchID)}) {
		t.Errorf("purchase lines = %v", got)
	}
	sale := env.post(env.expense(fifoDay(5), 10, 1000))
	if sale.Lines[0].Lot != lot || env.lotStocks(env.item, env.loc) != "" {
		t.Errorf("sale line = %+v, stocks = %s", sale.Lines[0], env.lotStocks(env.item, env.loc))
	}
	before := env.docDump()
	_, vs, err := env.svc.UnpostPurchTable(env.ctx, p.ID)
	if err != nil || !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) ||
		vs[0].Params[ledger.ParamBatch] != itoa(int64(sale.ID)) {
		t.Errorf("unpost a used purchase: %+v, %v", vs, err)
	}
	if env.docDump() != before {
		t.Error("database changed after a rejected purchase unpost")
	}
	env.unpost(sale.ID)
	if got := env.lotStocks(env.item, env.loc); got != bref(p.BatchID)+":10/1000" {
		t.Errorf("lot stocks after unposting the sale = %s", got)
	}
	env.unpostP(p.ID)
	if env.queryInt(`SELECT count(*) FROM item_lot`) != 0 || env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.item)) != 0 {
		t.Errorf("lots = %d, stocks = %s after unposting the purchase", env.queryInt(`SELECT count(*) FROM item_lot`),
			env.stockOf(env.item, env.loc))
	}
}

// Закупка «сразу в расход» по FIFO: обе приходные строки получают партии, зеркальный расход - партию своего прихода;
// хронологию пара не задевает; отмена проходит.
func TestFIFOPurchaseExpensed(t *testing.T) {
	env := newFIFOEnv(t)
	env.setGroup(ledger.ItemGroupInput{ExpenseOnPurchase: ledger.ExpenseYes, ExpenseAccount: env.exp, IncomeAccount: env.inc,
		CostAccount: env.cogs, CostMethod: ledger.CostFIFO})
	exp := env.goodsLine(4, 800)
	exp.Expensed = true
	p := env.postP(env.newP(env.in(exp, env.goodsLine(1, 100))).ID)
	b := env.batchOf(p.BatchID)
	src := bref(p.BatchID)
	if got := env.stockLines(b); !reflect.DeepEqual(got, []string{"4/800@" + src, "1/100@" + src, "-4/-800@" + src}) ||
		b.Lines[1].Lot != b.Lines[4].Lot || b.Lines[1].Lot == b.Lines[2].Lot {
		t.Errorf("lines = %v", got)
	}
	if got := env.lotStocks(env.item, env.loc); got != src+":1/100" {
		t.Errorf("lot stocks = %s", got)
	}
	env.unpostP(p.ID)
	if env.queryInt(`SELECT count(*) FROM item_lot`) != 0 {
		t.Error("lots are left after unpost")
	}
}

// Поступление журнала ТМЦ и излишек корректировки по FIFO создают партии штатной разноской; отмена удаляет партию.
func TestFIFOInventReceipts(t *testing.T) {
	env := newJournalEnv(t)
	env.setCostMethod(ledger.ItemGroupID(env.queryInt(`SELECT id FROM item_group WHERE code = 'GOODS'`)), ledger.CostFIFO)
	env.receive(5, 1500)
	corr := env.postJ(env.newJ(env.corr(env.usd, env.usd, env.ln(2, 400))).ID)
	if got := env.queryInt(`SELECT count(*) FROM item_lot`); got != 2 {
		t.Errorf("lots = %d, want 2", got)
	}
	if got, w := env.lotStocks(env.item, env.main), ":5/1500;"+bref(corr.BatchID)+":2/400"; len(got) < len(w) || got[len(got)-len(w):] != w {
		t.Errorf("lot stocks = %s", got)
	}
	env.unpostJ(corr.ID)
	if got := env.queryInt(`SELECT count(*) FROM item_lot`); got != 1 {
		t.Errorf("lots after unpost = %d, want 1", got)
	}
}

// postTransfer разносит перемещение qty товара со склада from на склад to так, как это делает документ: части по
// партиям (fifoAllocator.transfer) и пара строк на часть (ledger.LotLines) в автоматической операции invent_transfer.
func (e *fifoEnv) postTransfer(dt int64, from, to ledger.LocationID, qty ledger.Quantity) (ledger.BatchID, []ledger.Violation) {
	e.t.Helper()
	tx, err := e.svc.DB().BeginTx(e.ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	parts, vs, err := newFIFOAllocator(tx).transfer(e.ctx, ledger.StockKey{Item: e.item, Location: from}, to, qty)
	if err != nil {
		e.t.Fatal(err)
	}
	if len(vs) > 0 {
		return 0, vs
	}
	var lines []ledger.BatchLineInput
	for i := range parts {
		lines = append(lines, ledger.LotLines(e.stockLn(from, 0, 0), parts[i:i+1], true)...)
		lines = append(lines, ledger.LotLines(e.stockLn(to, 0, 0), parts[i:i+1], false)...)
	}
	in := ledger.BatchInput{DateTime: dt, OperationID: ledger.InventTransfer, Lines: lines}
	var id ledger.BatchID
	err = withAutoBypass(e.ctx, tx, func() error {
		var werr error
		if id, werr = writeBatch(e.ctx, tx, in, in.StoredLines()); werr != nil {
			return werr
		}
		vs, werr = postBatchTx(e.ctx, tx, id)
		return werr
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if len(vs) > 0 {
		return 0, vs
	}
	if err = tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
	return id, nil
}

// unpostAuto снимает проведение автоматической операции так, как отмена разноски документа (без удаления операции);
// при нарушениях ничего не меняет.
func (e *testEnv) unpostAuto(id ledger.BatchID) []ledger.Violation {
	e.t.Helper()
	tx, err := e.svc.DB().BeginTx(e.ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var vs []ledger.Violation
	if err = withAutoBypass(e.ctx, tx, func() error {
		var uerr error
		vs, uerr = unpostBatchTx(e.ctx, tx, id)
		return uerr
	}); err != nil {
		e.t.Fatal(err)
	}
	if len(vs) == 0 {
		if err = tx.Commit(); err != nil {
			e.t.Fatal(err)
		}
	}
	return vs
}

// Перемещение по API документов: на получателе те же партии с теми же суммами частей, остатки обоих складов верны;
// расход на получателе берет перенесенную партию по ее дате; двойной перенос; отмена перемещения после расхода на
// получателе - нарушение, до него - успешно; склады в разных валютах и нехватка - нарушения.
func TestFIFOTransfer(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 10, 1000)
	r2 := env.receipt(fifoDay(2), 10, 1500)
	wh2 := env.newLocation("WH2", env.stock)
	wh3 := env.newLocation("WH3", env.stock)
	tr, vs := env.postTransfer(fifoDay(3), env.loc, wh2, 15)
	if len(vs) > 0 {
		t.Fatalf("transfer: %v", vs)
	}
	if got := env.stockLines(env.batchOf(tr)); !reflect.DeepEqual(got, []string{"-10/-1000@" + bref(r1.ID), "10/1000@" + bref(r1.ID),
		"-5/-750@" + bref(r2.ID), "5/750@" + bref(r2.ID)}) {
		t.Errorf("transfer lines = %v", got)
	}
	if env.lotStocks(env.item, env.loc) != bref(r2.ID)+":5/750" ||
		env.lotStocks(env.item, wh2) != bref(r1.ID)+":10/1000;"+bref(r2.ID)+":5/750" {
		t.Errorf("stocks: MAIN %s, WH2 %s", env.lotStocks(env.item, env.loc), env.lotStocks(env.item, wh2))
	}
	tr2, vs := env.postTransfer(fifoDay(4), wh2, wh3, 3)
	if len(vs) > 0 || env.lotStocks(env.item, wh3) != bref(r1.ID)+":3/300" {
		t.Fatalf("second transfer: %v, WH3 %s", vs, env.lotStocks(env.item, wh3))
	}
	sale := env.post(env.expenseAt(fifoDay(5), wh2, 8, 800))
	if got := env.stockLines(sale); !reflect.DeepEqual(got, []string{"-7/-700@" + bref(r1.ID), "-1/-100@" + bref(r2.ID)}) {
		t.Errorf("sale at the destination = %v", got)
	}
	if vs = env.unpostAuto(tr); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) {
		t.Errorf("unpost the transfer after outflows: %v", vs)
	}
	env.unpost(sale.ID)
	if vs = env.unpostAuto(tr2); len(vs) > 0 {
		t.Fatalf("unpost the second transfer: %v", vs)
	}
	if vs = env.unpostAuto(tr); len(vs) > 0 {
		t.Fatalf("unpost the transfer: %v", vs)
	}
	if env.lotStocks(env.item, env.loc) != bref(r1.ID)+":10/1000;"+bref(r2.ID)+":10/1500" || env.lotStocks(env.item, wh2) != "" ||
		env.lotStocks(env.item, wh3) != "" {
		t.Errorf("stocks after unpost: MAIN %s, WH2 %s", env.lotStocks(env.item, env.loc), env.lotStocks(env.item, wh2))
	}

	whEUR := env.newLocation("WHE", env.account("STOCKE", "EUR", ledger.KindAssets, 0))
	if _, vs = env.postTransfer(fifoDay(6), env.loc, whEUR, 1); !reflect.DeepEqual(vkeys(vs),
		[]string{ledger.KeyStockFIFOTransferCurrency}) || vs[0].Params[ledger.ParamTo] != "WHE" {
		t.Errorf("transfer to another currency: %+v", vs)
	}
	if _, vs = env.postTransfer(fifoDay(6), env.loc, wh2, 21); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockInsufficient}) {
		t.Errorf("transfer more than stock: %v", vs)
	}
}

// Аллокатор документа: расход по FIFO с себестоимостью по партиям (округление без потери копеек); несколько расходов
// одного ключа в одной операции берут партии по очереди; нехватка - нарушение.
func TestFIFOAllocatorExpense(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 3, 100)
	r2 := env.receipt(fifoDay(2), 7, 200)
	l1, l2 := env.lotOf(r1.ID), env.lotOf(r2.ID)
	k := ledger.StockKey{Item: env.item, Location: env.loc}
	env.inTx(func(tx *sql.Tx) {
		a := newFIFOAllocator(tx)
		p1, vs, err := a.expense(env.ctx, k, 2)
		if err != nil || len(vs) > 0 || !reflect.DeepEqual(p1, []ledger.LotPart{{Lot: l1, DateTime: fifoDay(1), Qty: 2, Amount: 67}}) {
			t.Errorf("first expense = %+v, %v, %v", p1, vs, err)
		}
		p2, vs, err := a.expense(env.ctx, k, 5)
		want := []ledger.LotPart{{Lot: l1, DateTime: fifoDay(1), Qty: 1, Amount: 33}, {Lot: l2, DateTime: fifoDay(2), Qty: 4, Amount: 114}}
		if err != nil || len(vs) > 0 || !reflect.DeepEqual(p2, want) {
			t.Errorf("second expense = %+v, %v, %v", p2, vs, err)
		}
		if _, vs, err = a.expense(env.ctx, k, 4); err != nil || !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockInsufficient}) {
			t.Errorf("not enough = %v, %v", vs, err)
		}
		r, vs, err := a.revaluation(env.ctx, k, 30)
		if err != nil || len(vs) > 0 || !reflect.DeepEqual(r, []ledger.LotPart{{Lot: l2, DateTime: fifoDay(2), Amount: 30}}) {
			t.Errorf("revaluation = %+v, %v, %v", r, vs, err)
		}
	})
	if got := env.lotStocks(env.item, env.loc); got != bref(r1.ID)+":3/100;"+bref(r2.ID)+":7/200" {
		t.Errorf("the allocator must not change stocks: %s", got)
	}
}
