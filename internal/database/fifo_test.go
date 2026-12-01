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

// newLot создает партию номенклатуры item операции batch (createLot) - так, как это сделает явное действие
// пользователя «создать партию»; дата партии - дата операции.
func (e *testEnv) newLot(item ledger.ItemID, batch ledger.BatchID) ledger.LotID {
	e.t.Helper()
	var lot ledger.LotID
	e.inTx(func(tx *sql.Tx) {
		var err error
		if lot, err = createLot(e.ctx, tx, item, batch); err != nil {
			e.t.Fatal(err)
		}
	})
	return lot
}

// receiptAt сохраняет ручной приход товара на склад loc (кредит BANK), не проводя: черновик сохраняется, для него
// создается партия (newLot), и строка прихода сохраняется уже с ней.
func (e *fifoEnv) receiptAt(dt int64, loc ledger.LocationID, qty ledger.Quantity, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	bank := ledger.BatchLineInput{AccountID: e.bank, Amount: -amount}
	id := e.general(dt, e.stockLn(loc, qty, amount), bank)
	in := e.stockLn(loc, qty, amount)
	in.LotID = e.newLot(e.item, id)
	e.saveBatch(ledger.BatchInput{ID: id, DateTime: dt, Lines: []ledger.BatchLineInput{in, bank}})
	return id
}

// receipt проводит ручной приход товара на склад MAIN.
func (e *fifoEnv) receipt(dt int64, qty ledger.Quantity, amount ledger.Amount) ledger.Batch {
	e.t.Helper()
	return e.post(e.receiptAt(dt, e.loc, qty, amount))
}

// expenseAt сохраняет ручной расход qty товара партии lot со склада loc суммой amount (дебет EXP), не проводя.
func (e *fifoEnv) expenseAt(dt int64, loc ledger.LocationID, lot ledger.LotID, qty ledger.Quantity, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	out := e.stockLn(loc, -qty, -amount)
	out.LotID = lot
	return e.general(dt, out, ledger.BatchLineInput{AccountID: e.exp, Amount: amount})
}

// expense - expenseAt со склада MAIN.
func (e *fifoEnv) expense(dt int64, lot ledger.LotID, qty ledger.Quantity, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	return e.expenseAt(dt, e.loc, lot, qty, amount)
}

// reval сохраняет ручную переоценку партии lot на складе MAIN на amount (кредит EXP), не проводя.
func (e *fifoEnv) reval(dt int64, lot ledger.LotID, amount ledger.Amount) ledger.BatchID {
	e.t.Helper()
	l := e.stockLn(e.loc, 0, amount)
	l.LotID = lot
	return e.general(dt, l, ledger.BatchLineInput{AccountID: e.exp, Amount: -amount})
}

// transDump возвращает все столбцы всех строк ledger_trans: по нему проверяется, что проведение и снятие проведения
// строки не меняют.
func (e *testEnv) transDump() string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' || ledger_batch_id || '|' ||
	  ifnull(ledger_account_id, '') || '|' || amount || '|' || ifnull(analytic_set_id, '') || '|' || ifnull(currency_id, '') || '|' ||
	  ifnull(location_id, '') || '|' || ifnull(item_id, '') || '|' || qty || '|' || note || '|' || ifnull(item_lot_id, '') AS x
	  FROM ledger_trans ORDER BY id)`) + "#" + e.queryStr(`SELECT ifnull(group_concat(x, ';'), '') FROM (SELECT id || '|' ||
	  item_id || '|' || ledger_batch_id AS x FROM item_lot ORDER BY id)`)
}

// lotDate возвращает дату партии: дату ее операции-источника.
func (e *testEnv) lotDate(lot ledger.LotID) int64 {
	e.t.Helper()
	return e.queryInt(`SELECT b.date_time FROM item_lot l JOIN ledger_batch b ON b.id = l.ledger_batch_id WHERE l.id = ?`, int64(lot))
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
	  s.amount AS x FROM item_stocks s JOIN item_lot l ON l.id = s.item_lot_id
	  JOIN ledger_batch b ON b.id = l.ledger_batch_id WHERE s.item_id = ? AND s.location_id = ?
	  ORDER BY b.date_time, l.id)`, int64(item), int64(loc))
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

// Ручная операция: сохранение партию не создает (приход без партии не проводится - error.item_lot_receipt_missing);
// приход с партией, созданной для операции, проводится, проведение и снятие проведения строки и партии не меняют,
// остаток - строка партии; повторное проведение - та же партия. Номенклатура со средней - как раньше: без партий,
// строка остатка item_lot_id = 0.
func TestFIFOGeneralReceipt(t *testing.T) {
	env := newFIFOEnv(t)
	bank := ledger.BatchLineInput{AccountID: env.bank, Amount: -1000}
	id := env.general(fifoDay(1), env.stockLn(env.loc, 10, 1000), bank)
	if saved := env.batchOf(id); saved.Lines[0].Lot != 0 || env.queryInt(`SELECT count(*) FROM item_lot`) != 0 {
		t.Errorf("save created a lot: %+v", saved.Lines[0])
	}
	if vs := env.postViolations(id); !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(0), ledger.KeyItemLotReceiptMissing}}) {
		t.Errorf("post a receipt without a lot: %+v", vs)
	}
	in := env.stockLn(env.loc, 10, 1000)
	in.LotID = env.newLot(env.item, id)
	env.saveBatch(ledger.BatchInput{ID: id, DateTime: fifoDay(1), Lines: []ledger.BatchLineInput{in, bank}})
	lot := env.lotOf(id)
	before := env.transDump()
	env.post(id)
	if env.transDump() != before {
		t.Error("posting changed the lines or lots")
	}
	if got := env.lotStocks(env.item, env.loc); got != bref(id)+":10/1000" {
		t.Errorf("lot stocks = %s", got)
	}
	env.unpost(id)
	if env.transDump() != before {
		t.Error("unposting changed the lines or lots")
	}
	if n := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ?`, int64(env.item)); n != 0 {
		t.Errorf("stocks after unpost = %s", env.lotStocks(env.item, env.loc))
	}
	if b := env.post(id); b.Lines[0].Lot != lot || env.lotStocks(env.item, env.loc) != bref(id)+":10/1000" {
		t.Errorf("repost: line lot = %d, stocks = %s", b.Lines[0].Lot, env.lotStocks(env.item, env.loc))
	}

	avg := env.goods(env.createGroup("AVG").ID, "Avg").ID
	ain := env.stockLn(env.loc, 3, 300)
	ain.ItemID = avg
	out := env.stockLn(env.loc, -1, -100)
	out.ItemID = avg
	lots := env.queryInt(`SELECT count(*) FROM item_lot`)
	r := env.post(env.general(fifoDay(2), ain, ledger.BatchLineInput{AccountID: env.bank, Amount: -300}))
	x := env.post(env.general(fifoDay(1), out, ledger.BatchLineInput{AccountID: env.exp, Amount: 100}))
	if r.Lines[0].Lot != 0 || x.Lines[0].Lot != 0 || env.queryInt(`SELECT count(*) FROM item_lot`) != lots {
		t.Errorf("average lines got lots: %+v, %+v", r.Lines[0], x.Lines[0])
	}
	if got := env.queryStr(`SELECT item_lot_id || ':' || qty || '/' || amount FROM item_stocks WHERE item_id = ?`, int64(avg)); got != "0:2/200" {
		t.Errorf("average stock = %s", got)
	}
}

// Сохранение хранит партии строк ровно так, как их ввел пользователь: не создает, не подставляет и не сбрасывает (в
// том числе после смены даты и знака количества), партии операции не удаляет; неизвестная партия и партия другой
// номенклатуры - нарушения сохранения; приход может вернуть товар в существующую партию; партия позже даты операции
// (дату черновика сдвинули назад) - нарушение проведения.
func TestFIFOSaveKeepsLots(t *testing.T) {
	env := newFIFOEnv(t)
	other := env.goods(env.group, "Other").ID
	id := env.receiptAt(fifoDay(2), env.loc, 10, 1000)
	lot := env.lotOf(id)
	bank := ledger.BatchLineInput{AccountID: env.bank, Amount: -1000}
	resave := func(dt int64, lines ...ledger.BatchLineInput) ledger.Batch {
		t.Helper()
		return env.saveBatch(ledger.BatchInput{ID: id, DateTime: dt, Lines: lines})
	}
	recv := env.stockLn(env.loc, 10, 1000)
	recv.LotID = lot
	// Дата партии - дата операции-источника: она сдвигается вместе с датой черновика, партия остается своей.
	if b := resave(fifoDay(1), recv, bank); b.Lines[0].Lot != lot || env.lotDate(lot) != fifoDay(1) {
		t.Errorf("date change: line lot = %d (want %d), lot date = %d", b.Lines[0].Lot, lot, env.lotDate(lot))
	}
	if b := resave(fifoDay(2), env.stockLn(env.loc, 10, 1000), bank); b.Lines[0].Lot != 0 || env.lotOf(id) != lot {
		t.Errorf("resave without a lot: line lot = %d", b.Lines[0].Lot)
	}
	flipped := env.stockLn(env.loc, -10, -1000)
	flipped.LotID = lot
	if b := resave(fifoDay(2), flipped, ledger.BatchLineInput{AccountID: env.bank, Amount: 1000}); b.Lines[0].Lot != lot {
		t.Errorf("sign change: line lot = %d", b.Lines[0].Lot)
	}
	if vs := env.postViolations(id); !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(0), ledger.KeyItemLotInsufficient}}) {
		t.Errorf("post an outflow of an empty own lot: %+v", vs)
	}
	resave(fifoDay(2), recv, bank)
	env.post(id)

	// Возврат в существующую партию: приход с партией проведенной операции.
	ret := env.stockLn(env.loc, 1, 100)
	ret.LotID = lot
	r := env.post(env.general(fifoDay(3), ret, ledger.BatchLineInput{AccountID: env.bank, Amount: -100}))
	if r.Lines[0].Lot != lot || env.queryInt(`SELECT count(*) FROM item_lot`) != 1 || env.lotStocks(env.item, env.loc) != bref(id)+":11/1100" {
		t.Errorf("return into a lot: line lot = %d, stocks = %s", r.Lines[0].Lot, env.lotStocks(env.item, env.loc))
	}

	for name, tc := range map[string]struct {
		lot  ledger.LotID
		item ledger.ItemID
		want string
	}{
		"unknown lot":       {999, env.item, ledger.KeyItemLotUnknown},
		"another item":      {lot, other, ledger.KeyItemLotWrongItem},
		"line without item": {lot, 0, ledger.KeyItemLotWrongItem},
	} {
		l := env.stockLn(env.loc, -1, -100)
		l.LotID, l.ItemID = tc.lot, tc.item
		if tc.item == 0 {
			l.LocationID, l.Qty = 0, 0
		}
		_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{DateTime: fifoDay(4), Lines: []ledger.BatchLineInput{l,
			{AccountID: env.exp, Amount: 100}}})
		if err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(0), tc.want}}) {
			t.Errorf("%s: %+v, %v", name, vs, err)
		}
	}

	// Ручная операция: приход и зеркальный расход партии не получают.
	mirror := env.saveBatch(ledger.BatchInput{DateTime: fifoDay(5), Lines: []ledger.BatchLineInput{env.stockLn(env.loc, 2, 200),
		env.stockLn(env.loc, -2, -200)}})
	if mirror.Lines[0].Lot != 0 || mirror.Lines[1].Lot != 0 {
		t.Errorf("general mirror lines: %+v", mirror.Lines)
	}
}

// Удаление черновика вместе с его партиями: если партию выбрала строка другой операции - нарушение
// error.item_lot_used, ничего не удаляется.
func TestFIFODeleteDraftWithUsedLot(t *testing.T) {
	env := newFIFOEnv(t)
	draft := env.receiptAt(fifoDay(1), env.loc, 5, 500)
	lot := env.lotOf(draft)
	user := env.expense(fifoDay(2), lot, 1, 100)
	vs, err := env.svc.DeleteBatch(env.ctx, draft)
	if err != nil || !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyItemLotUsed}) || vs[0].Params[ledger.ParamBatch] != itoa(int64(user)) ||
		vs[0].Params[ledger.ParamLot] != itoa(int64(lot)) {
		t.Errorf("delete a draft with a used lot: %+v, %v", vs, err)
	}
	if vs := env.postViolations(user); !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(0), ledger.KeyItemLotUnposted}}) {
		t.Errorf("post with a lot of a draft: %+v", vs)
	}
	if vs, err = env.svc.DeleteBatch(env.ctx, user); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	if vs, err = env.svc.DeleteBatch(env.ctx, draft); err != nil || len(vs) > 0 || env.queryInt(`SELECT count(*) FROM item_lot`) != 0 {
		t.Errorf("delete the draft: %+v, %v", vs, err)
	}
}

// Ручная операция, расход: пользователь сам делит количество по партиям; строки одной партии и склада складываются;
// нехватка количества или суммы партии, сумма без количества и расход без партии - нарушения на поле партии строки.
// Проведение и снятие проведения строки не меняют.
func TestFIFOGeneralExpense(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 10, 1000)
	r2 := env.receipt(fifoDay(2), 10, 1200)
	l1, l2 := env.lotOf(r1.ID), env.lotOf(r2.ID)
	lotKey := func(lot ledger.LotID) string { return itoa(int64(lot)) }
	for name, tc := range map[string]struct {
		id   ledger.BatchID
		want string
		lot  ledger.LotID
	}{
		"not enough qty":     {env.expense(fifoDay(3), l1, 11, 1100), ledger.KeyItemLotInsufficient, l1},
		"not enough amount":  {env.expense(fifoDay(3), l1, 5, 1100), ledger.KeyItemLotInsufficient, l1},
		"amount without qty": {env.expense(fifoDay(3), l1, 10, 900), ledger.KeyItemLotAmountWithoutQty, l1},
		"no lot":             {env.expense(fifoDay(3), 0, 1, 100), ledger.KeyItemLotRequired, 0},
	} {
		vs := env.postViolations(tc.id)
		if !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(0), tc.want}}) ||
			(tc.lot != 0 && vs[0].Params[ledger.ParamLot] != lotKey(tc.lot)) {
			t.Errorf("%s: %+v", name, vs)
		}
	}
	// Две строки одной партии вместе превышают остаток.
	a, b := env.stockLn(env.loc, -6, -600), env.stockLn(env.loc, -6, -600)
	a.LotID, b.LotID = l1, l1
	twice := env.general(fifoDay(3), a, b, ledger.BatchLineInput{AccountID: env.exp, Amount: 1200})
	if vs := env.postViolations(twice); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyItemLotInsufficient}) {
		t.Errorf("two lines of one lot: %+v", vs)
	}

	x1, x2 := env.stockLn(env.loc, -10, -1000), env.stockLn(env.loc, -5, -600)
	x1.LotID, x2.LotID, x1.Note = l1, l2, "sold"
	id := env.general(fifoDay(3), x1, x2, ledger.BatchLineInput{AccountID: env.exp, Amount: 1600})
	before := env.transDump()
	p := env.post(id)
	if env.transDump() != before {
		t.Error("posting changed the lines")
	}
	want := []string{"-10/-1000@" + bref(r1.ID), "-5/-600@" + bref(r2.ID)}
	if got := env.stockLines(p); !reflect.DeepEqual(got, want) || p.Lines[0].Note != "sold" {
		t.Errorf("stock lines = %v, want %v", got, want)
	}
	if got := env.lotStocks(env.item, env.loc); got != bref(r2.ID)+":5/600" {
		t.Errorf("lot stocks = %s", got)
	}
	env.unpost(id)
	if env.transDump() != before {
		t.Error("unposting changed the lines")
	}
	if got, w := env.lotStocks(env.item, env.loc), bref(r1.ID)+":10/1000;"+bref(r2.ID)+":10/1200"; got != w {
		t.Errorf("lot stocks after unpost = %s, want %s", got, w)
	}
}

// Нарушения партий строк при проведении: партия у номенклатуры, ставшей средней, партия позже операции, партия черновика, приход FIFO без партии (номенклатура стала FIFO после сохранения).
func TestFIFOLotViolations(t *testing.T) {
	env := newFIFOEnv(t)
	r := env.receipt(fifoDay(2), 10, 1000)
	lot := env.lotOf(r.ID)
	check := func(name string, id ledger.BatchID, field int, key string) {
		t.Helper()
		vs := env.postViolations(id)
		if !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(field), key}}) {
			t.Errorf("%s: %+v", name, vs)
		}
	}
	check("lot dated after the batch", env.expense(fifoDay(1), lot, 1, 100), 0, ledger.KeyItemLotAfterBatch)
	draft := env.receiptAt(fifoDay(2), env.loc, 1, 100)
	check("lot of a draft", env.expense(fifoDay(3), env.lotOf(draft), 1, 100), 0, ledger.KeyItemLotUnposted)

	avgGroup := env.createGroup("AVG")
	pending := env.goods(avgGroup.ID, "Pending").ID
	in := env.stockLn(env.loc, 1, 100)
	in.ItemID = pending
	missing := env.general(fifoDay(3), in, ledger.BatchLineInput{AccountID: env.bank, Amount: -100})
	env.setCostMethod(avgGroup.ID, ledger.CostFIFO)
	check("FIFO receipt without a lot", missing, 0, ledger.KeyItemLotReceiptMissing)

	expense := env.expense(fifoDay(3), lot, 1, 100)
	env.setCostMethod(env.group, ledger.CostAverage)
	check("lot of an average item", expense, 0, ledger.KeyItemLotNotFIFO)
}

// Ручная операция, переоценка: пользователь задает партию строки (вверх и вниз); переоценка без партии, партии без
// остатка на складе и уход суммы партии ниже нуля - нарушения; отмена переоценки после расхода из партии - нарушение,
// после отмены расхода - успешно.
func TestFIFOGeneralRevaluation(t *testing.T) {
	env := newFIFOEnv(t)
	r1 := env.receipt(fifoDay(1), 1, 100)
	r2 := env.receipt(fifoDay(2), 1, 100)
	l1, l2 := env.lotOf(r1.ID), env.lotOf(r2.ID)
	up := env.post(env.reval(fifoDay(4), l2, 50))
	if got := env.stockLines(up); !reflect.DeepEqual(got, []string{"0/50@" + bref(r2.ID)}) {
		t.Errorf("revaluation lines = %v", got)
	}
	stocks := bref(r1.ID) + ":1/100;" + bref(r2.ID) + ":1/150"
	if got := env.lotStocks(env.item, env.loc); got != stocks {
		t.Errorf("lot stocks = %s, want %s", got, stocks)
	}
	down := env.post(env.reval(fifoDay(5), l1, -30))
	if vs := env.postViolations(env.reval(fifoDay(6), l1, -71)); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyItemLotInsufficient}) {
		t.Errorf("below zero: %v", vs)
	}
	if vs := env.postViolations(env.reval(fifoDay(6), 0, 10)); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyItemLotRequired}) {
		t.Errorf("no lot: %v", vs)
	}
	wh2 := env.newLocation("WH2", env.stock)
	away := env.stockLn(wh2, 0, 50)
	away.LotID = l1
	noStock := env.general(fifoDay(6), away, ledger.BatchLineInput{AccountID: env.exp, Amount: -50})
	if vs := env.postViolations(noStock); !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyItemLotAmountWithoutQty}) {
		t.Errorf("no lot stock in the location: %v", vs)
	}
	sale := env.post(env.expense(fifoDay(7), l1, 1, 70))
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

// Порядок FIFO документов - по дате партии: приход задним числом без выбытий разрешен, и продажа берет сначала его
// партию.
func TestFIFOLotDateOrder(t *testing.T) {
	env := newFIFOEnv(t)
	today := env.receipt(fifoDay(5), 10, 1500)
	yesterday := env.receipt(fifoDay(4), 10, 1000)
	s := env.postS(env.saleAt(fifoDay(6), env.loc, 4, 800).ID)
	if got := env.stockLines(env.batchOf(s.BatchID)); !reflect.DeepEqual(got, []string{"-4/-400@" + bref(yesterday.ID)}) {
		t.Errorf("sale lines = %v", got)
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
	first := env.receipt(fifoDay(3), 10, 1000)
	lot := env.lotOf(first.ID)
	env.receipt(fifoDay(5), 10, 1000)
	check("expense before the last receipt", env.expense(fifoDay(4), lot, 1, 100), 5)
	env.post(env.expense(fifoDay(6), lot, 1, 100))
	check("receipt before the last outflow", env.receiptAt(fifoDay(5), env.loc, 1, 100), 6)
	env.post(env.receiptAt(fifoDay(6), env.loc, 1, 100))
	env.post(env.reval(fifoDay(8), lot, 50))
	check("receipt before the last revaluation", env.receiptAt(fifoDay(7), env.loc, 1, 100), 8)
	check("revaluation before the last move", env.reval(fifoDay(7), lot, 10), 8)
	env.post(env.expense(fifoDay(8), lot, 1, 100))
}

// Отмена: закупку, из партии которой расходовали, отменить нельзя; нельзя и пока партию закупки выбрал черновик
// (операция закупки удаляется вместе с партией); отмена расхода, обнулившего партию, восстанавливает строку остатка и
// не меняет его строки; отмена закупки без движений удаляет партию и строку остатка. Партия закупки создается при
// создании строк разноски документа.
func TestFIFOUnpostReceipt(t *testing.T) {
	env := newFIFOEnv(t)
	p := env.postP(env.newP(env.in(env.goodsLine(10, 1000))).ID)
	lot := env.lotOf(p.BatchID)
	if got := env.stockLines(env.batchOf(p.BatchID)); !reflect.DeepEqual(got, []string{"10/1000@" + bref(p.BatchID)}) {
		t.Errorf("purchase lines = %v", got)
	}
	sale := env.post(env.expense(fifoDay(5), lot, 10, 1000))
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
	trans := env.transDump()
	env.unpost(sale.ID)
	if got := env.lotStocks(env.item, env.loc); got != bref(p.BatchID)+":10/1000" || env.transDump() != trans {
		t.Errorf("lot stocks after unposting the sale = %s", got)
	}
	before = env.docDump()
	if _, vs, err = env.svc.UnpostPurchTable(env.ctx, p.ID); err != nil || !reflect.DeepEqual(vkeys(vs), []string{ledger.KeyStockFIFOUnpostUsed}) ||
		env.docDump() != before {
		t.Errorf("unpost a purchase whose lot is chosen by a draft: %+v, %v", vs, err)
	}
	if vs, err = env.svc.DeleteBatch(env.ctx, sale.ID); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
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
		if id, vs, werr = writeBatch(e.ctx, tx, in, in.StoredLines(), true); werr != nil || len(vs) > 0 {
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
	x1, x2 := env.stockLn(wh2, -7, -700), env.stockLn(wh2, -1, -100)
	x1.LotID, x2.LotID = env.lotOf(r1.ID), env.lotOf(r2.ID)
	sale := env.post(env.general(fifoDay(5), x1, x2, ledger.BatchLineInput{AccountID: env.exp, Amount: 800}))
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
