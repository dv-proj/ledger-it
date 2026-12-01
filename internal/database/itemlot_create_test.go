package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// createLotVs создает партию и возвращает ее и нарушения (ошибка БД - сбой теста).
func (e *fifoEnv) createLotVs(batch ledger.BatchID, item ledger.ItemID) (ledger.ItemLot, []ledger.Violation) {
	e.t.Helper()
	lot, vs, err := e.svc.CreateItemLot(e.ctx, batch, item)
	if err != nil {
		e.t.Fatalf("create item lot: %v", err)
	}
	return lot, vs
}

// lotViolationKeys возвращает ключи нарушений создания или удаления партии вместе с полями.
func lotViolationKeys(vs []ledger.Violation) [][2]string { return violationPairs(vs) }

// Явное создание партии: только для непроведенной ручной операции и FIFO-номенклатуры; создает только строку item_lot,
// проводок не касается; дата партии - дата операции.
func TestCreateItemLot(t *testing.T) {
	env := newFIFOEnv(t)
	draft := env.general(fifoDay(2), env.stockLn(env.loc, 3, 300), ledger.BatchLineInput{AccountID: env.bank, Amount: -300})
	dump := env.transDump()
	lot, vs := env.createLotVs(draft, ledger.ItemID(env.item))
	if len(vs) > 0 || lot.ID == 0 || lot.Batch != draft || lot.Item.ID != env.item || lot.DateTime != fifoDay(2) ||
		lot.BatchDateTime != fifoDay(2) || lot.Posted || lot.Qty != 0 || lot.Operation.ID != ledger.General {
		t.Fatalf("created lot = %+v, vs = %v", lot, vs)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_lot WHERE ledger_batch_id = ?`, int64(draft)); got != 1 {
		t.Errorf("lots of the batch = %d, want 1", got)
	}
	// Партия создается отдельным действием и ничего в строках не меняет (дамп состоит из строк и партий).
	if after := env.transDump(); strings.SplitN(after, "#", 2)[0] != strings.SplitN(dump, "#", 2)[0] {
		t.Errorf("lines changed by lot creation:\nbefore %s\nafter  %s", dump, after)
	}
	// Вторая партия той же номенклатуры той же операции допустима.
	if second, vs := env.createLotVs(draft, ledger.ItemID(env.item)); len(vs) > 0 || second.ID == lot.ID {
		t.Errorf("second lot = %+v, %v", second, vs)
	}

	posted := env.receipt(fifoDay(1), 1, 100)
	purch := env.purchAt(fifoDay(1), 1, 100)
	avgGroup := env.createGroup("AVG")
	avg := env.goods(avgGroup.ID, "Avg").ID
	service := env.createItem(ledger.ItemInput{Group: env.group, Name: "Work", Type: ledger.ItemTypeService, Unit: env.unitByCode("pcs")})
	for _, tc := range []struct {
		name  string
		batch ledger.BatchID
		item  ledger.ItemID
		want  [][2]string
	}{
		{"unknown batch", 9999, env.item, [][2]string{{ledger.FieldItemLotBatch, ledger.KeyItemLotBatchUnknown}}},
		{"posted batch", posted.ID, env.item, [][2]string{{ledger.FieldItemLotBatch, ledger.KeyItemLotBatchPosted}}},
		{"document batch", purch.BatchID, env.item, [][2]string{{ledger.FieldItemLotBatch, ledger.KeyItemLotBatchPosted}}},
		{"unknown item", draft, 9999, [][2]string{{ledger.FieldItemLotItem, ledger.KeyItemLotItemUnknown}}},
		{"service", draft, service.ID, [][2]string{{ledger.FieldItemLotItem, ledger.KeyItemLotItemService}}},
		{"average item", draft, avg, [][2]string{{ledger.FieldItemLotItem, ledger.KeyItemLotItemNotFIFO}}},
	} {
		before := env.queryInt(`SELECT count(*) FROM item_lot`)
		if _, vs := env.createLotVs(tc.batch, tc.item); !reflect.DeepEqual(lotViolationKeys(vs), tc.want) {
			t.Errorf("%s: violations = %+v, want %v", tc.name, vs, tc.want)
		}
		if env.queryInt(`SELECT count(*) FROM item_lot`) != before {
			t.Errorf("%s: a lot was created", tc.name)
		}
	}
	// Непроведенный документ тоже не принимает партии вручную: его партии создает он сам.
	docDraft := env.newP(env.in(env.goodsLine(1, 100)))
	if _, vs := env.createLotVs(docDraft.BatchID, env.item); len(vs) == 0 {
		t.Errorf("document batch %d accepted a manual lot", docDraft.BatchID)
	}
}

// Удаление партии: только пока операция-источник не проведена и на партию не ссылается ни одна строка.
func TestDeleteItemLot(t *testing.T) {
	env := newFIFOEnv(t)
	id := env.receiptAt(fifoDay(2), env.loc, 5, 500)
	used := env.lotOf(id)
	spare, vs := env.createLotVs(id, ledger.ItemID(env.item))
	if len(vs) > 0 {
		t.Fatal(vs)
	}
	del := func(lot ledger.LotID) []ledger.Violation {
		t.Helper()
		vs, err := env.svc.DeleteItemLot(env.ctx, lot)
		if err != nil {
			t.Fatalf("delete lot %d: %v", lot, err)
		}
		return vs
	}
	if vs := del(used); !reflect.DeepEqual(lotViolationKeys(vs), [][2]string{{ledger.FieldBatchLines, ledger.KeyItemLotUsed}}) ||
		vs[0].Params[ledger.ParamBatch] != itoa(int64(id)) {
		t.Errorf("used lot: %+v", vs)
	}
	if vs := del(9999); !reflect.DeepEqual(lotViolationKeys(vs), [][2]string{{ledger.FieldItemLotID, ledger.KeyItemLotNotFound}}) {
		t.Errorf("unknown lot: %+v", vs)
	}
	if vs := del(spare.ID); len(vs) > 0 || env.queryInt(`SELECT count(*) FROM item_lot WHERE id = ?`, int64(spare.ID)) != 0 {
		t.Errorf("delete of an unused lot: %+v", vs)
	}
	if env.queryInt(`SELECT count(*) FROM item_lot WHERE id = ?`, int64(used)) != 1 {
		t.Error("used lot was deleted")
	}
	env.post(id)
	if vs := del(used); !reflect.DeepEqual(lotViolationKeys(vs), [][2]string{{ledger.FieldItemLotID, ledger.KeyItemLotBatchPosted}}) {
		t.Errorf("lot of a posted batch: %+v", vs)
	}
	// Партия, на которую ссылается строка другой операции, не удаляется (даже если ее операция еще не проведена).
	other := env.createLot(env.general(fifoDay(3)))
	user := env.expense(fifoDay(4), other, 1, 100)
	if vs := del(other); !reflect.DeepEqual(lotViolationKeys(vs), [][2]string{{ledger.FieldBatchLines, ledger.KeyItemLotUsed}}) ||
		vs[0].Params[ledger.ParamBatch] != itoa(int64(user)) {
		t.Errorf("lot used by another batch: %+v", vs)
	}
}

// createLot создает партию товара для непроведенной операции batch.
func (e *fifoEnv) createLot(batch ledger.BatchID) ledger.LotID {
	e.t.Helper()
	lot, vs := e.createLotVs(batch, ledger.ItemID(e.item))
	if len(vs) > 0 {
		e.t.Fatalf("create lot for batch %d: %v", batch, vs)
	}
	return lot.ID
}

// Дата партии - дата операции-источника: смена даты черновика сдвигает партию и меняет ее место в очереди FIFO.
func TestItemLotDateFollowsBatch(t *testing.T) {
	env := newFIFOEnv(t)
	a := env.general(fifoDay(2))
	b := env.general(fifoDay(4))
	lotA, lotB := env.createLot(a), env.createLot(b)
	order := func() []ledger.LotID {
		t.Helper()
		list, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{})
		if err != nil {
			t.Fatal(err)
		}
		var res []ledger.LotID
		for _, l := range list {
			res = append(res, l.ID)
			if l.DateTime != l.BatchDateTime {
				t.Errorf("lot %d date %d differs from batch date %d", l.ID, l.DateTime, l.BatchDateTime)
			}
		}
		return res
	}
	if got := order(); !reflect.DeepEqual(got, []ledger.LotID{lotA, lotB}) {
		t.Fatalf("order = %v", got)
	}
	env.saveBatch(ledger.BatchInput{ID: a, DateTime: fifoDay(6)})
	if got := order(); !reflect.DeepEqual(got, []ledger.LotID{lotB, lotA}) || env.lotDate(lotA) != fifoDay(6) {
		t.Errorf("order after the date change = %v, lot date %d", got, env.lotDate(lotA))
	}
	list, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{NewestFirst: true})
	if err != nil || len(list) != 2 || list[0].ID != lotA {
		t.Errorf("newest first = %+v, err = %v", list, err)
	}
	// Очередь FIFO документов берет партии по дате операции-источника: партия, ставшая старее, списывается первой.
	env.saveBatch(ledger.BatchInput{ID: a, DateTime: fifoDay(1), Lines: []ledger.BatchLineInput{
		withLot(env.stockLn(env.loc, 5, 500), lotA), {AccountID: env.bank, Amount: -500}}})
	env.saveBatch(ledger.BatchInput{ID: b, DateTime: fifoDay(2), Lines: []ledger.BatchLineInput{
		withLot(env.stockLn(env.loc, 5, 800), lotB), {AccountID: env.bank, Amount: -800}}})
	env.post(a)
	env.post(b)
	s := env.postS(env.saleAt(fifoDay(5), env.loc, 3, 600).ID)
	if got := env.stockLines(env.batchOf(s.BatchID)); !reflect.DeepEqual(got, []string{"-3/-300@" + bref(a)}) {
		t.Errorf("sale lines = %v", got)
	}
}

// withLot возвращает строку l с партией lot.
func withLot(l ledger.BatchLineInput, lot ledger.LotID) ledger.BatchLineInput {
	l.LotID = lot
	return l
}

// Остаток партии в списке: по всем складам или только по складу из фильтра.
func TestListItemLotsLocation(t *testing.T) {
	env := newFIFOEnv(t)
	r := env.receipt(fifoDay(1), 10, 1000)
	wh2 := env.newLocation("WH2", env.stock)
	tr, vs := env.postTransfer(fifoDay(2), env.loc, wh2, 4)
	if len(vs) > 0 || tr == 0 {
		t.Fatalf("transfer: %v", vs)
	}
	lot := env.lotOf(r.ID)
	want := map[ledger.LocationID]ledger.Quantity{0: 10, env.loc: 6, wh2: 4}
	for loc, qty := range want {
		list, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{Lot: lot, Location: loc})
		if err != nil || len(list) != 1 || list[0].Qty != qty || (qty > 0 && list[0].Currency.ID != "USD") {
			t.Errorf("location %d: lots = %+v, err = %v, want qty %d", loc, list, err, qty)
		}
	}
	other := env.newLocation("WH3", env.stock)
	if list, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{Lot: lot, Location: other}); err != nil || len(list) != 1 ||
		list[0].Qty != 0 || list[0].Amount != 0 {
		t.Errorf("empty location: %+v, err = %v", list, err)
	}
}

// Сохранение с create_lots: перед записью строк приходам FIFO со складом и счетом без партии создается по новой партии;
// строки с партией, расходы, строки среднего учета и строки без склада не меняются; без флага строки не меняются вовсе.
func TestSaveBatchCreateLots(t *testing.T) {
	env := newFIFOEnv(t)
	avgGroup := env.createGroup("AVG")
	avg := env.goods(avgGroup.ID, "Avg").ID
	bank := ledger.BatchLineInput{AccountID: env.bank, Amount: -1500}
	own := env.general(fifoDay(1))
	existing := env.createLot(own)
	lines := func() []ledger.BatchLineInput {
		noLocation := env.stockLn(0, 1, 100)
		averageLine := env.stockLn(env.loc, 1, 100)
		averageLine.ItemID = avg
		return []ledger.BatchLineInput{
			env.stockLn(env.loc, 5, 500), env.stockLn(env.loc, 3, 300), withLot(env.stockLn(env.loc, 2, 200), existing),
			env.stockLn(env.loc, -1, -100), averageLine, noLocation, bank}
	}
	in := ledger.BatchInput{ID: own, DateTime: fifoDay(1), Lines: lines()}
	before := env.queryInt(`SELECT count(*) FROM item_lot`)
	b := env.saveBatch(in)
	if got := env.queryInt(`SELECT count(*) FROM item_lot`); got != before {
		t.Errorf("save without the flag created %d lots", got-before)
	}
	for i, l := range b.Lines {
		if want := ledger.LotID(0); i != 2 && l.Lot != want || i == 2 && l.Lot != existing {
			t.Errorf("without the flag: line %d lot = %d", i, l.Lot)
		}
	}

	in.CreateLots = true
	b = env.saveBatch(in)
	if got := env.queryInt(`SELECT count(*) FROM item_lot`) - before; got != 2 {
		t.Fatalf("save with the flag created %d lots, want 2", got)
	}
	lots := make([]ledger.LotID, len(b.Lines))
	for i, l := range b.Lines {
		lots[i] = l.Lot
	}
	if lots[0] == 0 || lots[1] == 0 || lots[0] == lots[1] || lots[2] != existing || lots[3] != 0 || lots[4] != 0 || lots[5] != 0 ||
		lots[6] != 0 {
		t.Errorf("lots of lines = %v (existing %d)", lots, existing)
	}
	for _, l := range lots[:2] {
		if env.queryInt(`SELECT ledger_batch_id FROM item_lot WHERE id = ?`, int64(l)) != int64(own) || env.lotDate(l) != fifoDay(1) {
			t.Errorf("lot %d does not belong to the batch or has a wrong date", l)
		}
	}
	// Повторное сохранение с флагом новых партий не создает: у приходов партии уже есть.
	in.Lines = nil
	for _, l := range b.Lines {
		in.Lines = append(in.Lines, ledger.BatchLineInput{AccountID: l.AccountID, Amount: l.Amount, LocationID: l.Location.ID,
			ItemID: l.Item.ID, Qty: l.Qty, LotID: l.Lot})
	}
	env.saveBatch(in)
	if got := env.queryInt(`SELECT count(*) FROM item_lot`) - before; got != 2 {
		t.Errorf("repeated save with the flag: lots = %d, want 2", got)
	}

	// Флаг не работает для операций не общего типа.
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{DateTime: fifoDay(1), OperationID: ledger.Purch, CreateLots: true,
		Lines: lines()})
	if err != nil || len(vs) == 0 || vs[0].Key != ledger.KeyItemLotBatchNotGeneral {
		t.Errorf("flag for a non-general operation: %+v, err = %v", vs, err)
	}
	// Нарушение строки откатывает и созданные партии.
	bad := ledger.BatchInput{DateTime: fifoDay(1), CreateLots: true, Lines: []ledger.BatchLineInput{env.stockLn(env.loc, 1, 100),
		withLot(env.stockLn(env.loc, 1, 100), 9999)}}
	count := env.queryInt(`SELECT count(*) FROM item_lot`)
	if _, vs, err = env.svc.SaveBatch(env.ctx, bad); err != nil || len(vs) == 0 || env.queryInt(`SELECT count(*) FROM item_lot`) != count {
		t.Errorf("bad save: %+v, err = %v, lots %d -> %d", vs, err, count, env.queryInt(`SELECT count(*) FROM item_lot`))
	}
}

// Приход в партию при проведении: в партию своей операции можно всегда, в партию другой операции - только проведенной и
// не позже даты прихода; остальное - нарушения партии.
func TestFIFOReceiptIntoLotRules(t *testing.T) {
	env := newFIFOEnv(t)
	early := env.receipt(fifoDay(2), 5, 500)
	late := env.receipt(fifoDay(6), 5, 500)
	draft := env.createLot(env.general(fifoDay(3)))
	bank := ledger.BatchLineInput{AccountID: env.bank, Amount: -100}
	into := func(dt int64, lot ledger.LotID) ledger.BatchID {
		return env.general(dt, withLot(env.stockLn(env.loc, 1, 100), lot), bank)
	}
	check := func(name string, id ledger.BatchID, key string) {
		t.Helper()
		if vs := env.postViolations(id); !reflect.DeepEqual(violationPairs(vs), [][2]string{{ledger.LineLotField(0), key}}) {
			t.Errorf("%s: %+v", name, vs)
		}
	}
	check("receipt into a later posted lot", into(fifoDay(4), env.lotOf(late.ID)), ledger.KeyItemLotAfterBatch)
	check("receipt into a lot of a draft", into(fifoDay(4), draft), ledger.KeyItemLotUnposted)
	// Своя партия (в том числе созданная явно) и более ранняя проведенная принимают приход.
	own := env.general(fifoDay(4), bank)
	ownLot := env.createLot(own)
	env.saveBatch(ledger.BatchInput{ID: own, DateTime: fifoDay(4), Lines: []ledger.BatchLineInput{
		withLot(env.stockLn(env.loc, 2, 200), ownLot), {AccountID: env.bank, Amount: -200}}})
	if b := env.post(own); b.Lines[0].Lot != ownLot {
		t.Errorf("own lot receipt: %+v", b.Lines[0])
	}
	if b := env.post(into(fifoDay(4), env.lotOf(early.ID))); b.Lines[0].Lot != env.lotOf(early.ID) {
		t.Errorf("receipt into an earlier posted lot: %+v", b.Lines[0])
	}
	// Партия без прихода (никто не использовал) нарушением не считается: проведение другой операции проходит.
	empty := env.createLot(env.general(fifoDay(5)))
	if env.queryInt(`SELECT count(*) FROM ledger_trans WHERE item_lot_id = ?`, int64(empty)) != 0 {
		t.Fatal("empty lot is used")
	}
	env.post(into(fifoDay(7), env.lotOf(early.ID)))
	// Расход и переоценка: своя или проведенная не позднее партия.
	check("expense of a lot of a draft", env.expense(fifoDay(7), draft, 1, 100), ledger.KeyItemLotUnposted)
	check("expense of a later lot", env.expense(fifoDay(5), env.lotOf(late.ID), 1, 100), ledger.KeyItemLotAfterBatch)
	check("revaluation of a lot of a draft", env.reval(fifoDay(7), draft, 10), ledger.KeyItemLotUnposted)
}
