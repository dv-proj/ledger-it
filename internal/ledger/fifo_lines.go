package ledger

import (
	"fmt"
	"strconv"
)

// Ключи переводов нарушений партий FIFO в строках операции. Партия строки задается до проведения: у ручной операции -
// пользователем (сохранение хранит ровно введенное), у документа - при создании его строк. Проведение строки не
// меняет, а только проверяет.
const (
	// KeyItemLotUnknown - партии строки нет в БД (сохранение).
	KeyItemLotUnknown = "error.item_lot_unknown"
	// KeyItemLotWrongItem - партия строки принадлежит другой номенклатуре (сохранение, проведение).
	KeyItemLotWrongItem = "error.item_lot_wrong_item"
	// KeyItemLotRequired - у строки расхода или переоценки FIFO-номенклатуры не задана партия (проведение).
	KeyItemLotRequired = "error.item_lot_required"
	// KeyItemLotReceiptMissing - у приходной строки FIFO-номенклатуры нет партии (проведение).
	KeyItemLotReceiptMissing = "error.item_lot_receipt_missing"
	// KeyItemLotNotFIFO - партия задана у строки, не меняющей остатки FIFO-номенклатуры (проведение).
	KeyItemLotNotFIFO = "error.item_lot_not_fifo"
	// KeyItemLotAfterBatch - дата партии позже даты операции (проведение).
	KeyItemLotAfterBatch = "error.item_lot_after_batch"
	// KeyItemLotUnposted - операция, создавшая партию, не проведена (проведение).
	KeyItemLotUnposted = "error.item_lot_unposted"
	// KeyItemLotInsufficient - остатка партии на складе не хватает (проведение).
	KeyItemLotInsufficient = "error.item_lot_insufficient"
	// KeyItemLotAmountWithoutQty - у партии на складе осталась бы сумма без количества (проведение).
	KeyItemLotAmountWithoutQty = "error.item_lot_amount_without_qty"
	// KeyItemLotUsed - партии операции использованы строками другой операции (удаление операции) или партию
	// использует строка (удаление партии).
	KeyItemLotUsed = "error.item_lot_used"
	// KeyItemLotBatchUnknown - операции нет в БД (создание партии).
	KeyItemLotBatchUnknown = "error.item_lot_batch_unknown"
	// KeyItemLotBatchPosted - операция проведена: партии проведенной операции не создаются и не удаляются.
	KeyItemLotBatchPosted = "error.item_lot_batch_posted"
	// KeyItemLotBatchNotGeneral - операция не ручная (не general): документы создают партии сами (создание партии).
	KeyItemLotBatchNotGeneral = "error.item_lot_batch_not_general"
	// KeyItemLotItemUnknown - номенклатуры нет в БД (создание партии).
	KeyItemLotItemUnknown = "error.item_lot_item_unknown"
	// KeyItemLotItemService - номенклатура - услуга: остатков и партий у нее нет (создание партии).
	KeyItemLotItemService = "error.item_lot_item_service"
	// KeyItemLotItemNotFIFO - действующий способ оценки номенклатуры не FIFO (создание партии).
	KeyItemLotItemNotFIFO = "error.item_lot_item_not_fifo"
	// KeyItemLotNotFound - партии нет в БД (удаление партии).
	KeyItemLotNotFound = "error.item_lot_not_found"

	// ParamLot - параметр нарушения: номер (id) партии.
	ParamLot = "lot"
	// ParamItem - параметр нарушения: название (или id) номенклатуры.
	ParamItem = "item"
)

// LineLotField возвращает путь поля партии проводки с номером i.
func LineLotField(i int) string { return "lines[" + strconv.Itoa(i) + "].item_lot_id" }

// LotInfo - сведения о партии, нужные при сохранении и проведении строк.
type LotInfo struct {
	Item ItemID
	// DateTime - дата партии (дата операции-источника, ledger_batch.date_time).
	DateTime int64
	// Batch - операция, создавшая партию; Posted - она проведена.
	Batch  BatchID
	Posted bool
}

// LotStockKey - ключ остатка партии: номенклатура, склад, партия.
type LotStockKey struct {
	StockKey
	Lot LotID
}

func lotParams(lot LotID) map[string]string {
	return map[string]string{ParamLot: strconv.FormatInt(int64(lot), 10)}
}

// ItemLotUnknown создает нарушение "партии lot строки index нет".
func ItemLotUnknown(index int, lot LotID) Violation {
	return Violation{Field: LineLotField(index), Key: KeyItemLotUnknown, Params: lotParams(lot),
		Message: fmt.Sprintf("unknown item lot %d", lot)}
}

// ItemLotWrongItem создает нарушение "партия lot строки index - другой номенклатуры".
func ItemLotWrongItem(index int, lot LotID) Violation {
	return Violation{Field: LineLotField(index), Key: KeyItemLotWrongItem, Params: lotParams(lot),
		Message: fmt.Sprintf("item lot %d belongs to another item", lot)}
}

// ItemLotRequired создает нарушение "у строки index расхода или переоценки FIFO по ключу k нет партии".
func ItemLotRequired(index int, k StockKey, n StockNames) Violation {
	return Violation{Field: LineLotField(index), Key: KeyItemLotRequired, Params: k.params(n),
		Message: fmt.Sprintf("line %d of FIFO item %d in location %d has no lot", index, k.Item, k.Location)}
}

// ItemLotReceiptMissing создает нарушение "у приходной строки index FIFO по ключу k нет партии".
func ItemLotReceiptMissing(index int, k StockKey, n StockNames) Violation {
	return Violation{Field: LineLotField(index), Key: KeyItemLotReceiptMissing, Params: k.params(n),
		Message: fmt.Sprintf("receipt line %d of FIFO item %d in location %d has no lot", index, k.Item, k.Location)}
}

// ItemLotNotFIFO создает нарушение "партия lot у строки index, не меняющей остатки FIFO-номенклатуры".
func ItemLotNotFIFO(index int, lot LotID) Violation {
	return Violation{Field: LineLotField(index), Key: KeyItemLotNotFIFO, Params: lotParams(lot),
		Message: fmt.Sprintf("line %d has lot %d but does not move FIFO stock", index, lot)}
}

// ItemLotAfterBatch создает нарушение "дата партии lot (lotDate, YYYYMMDDhhmmss) позже даты операции"; dateFormat -
// формат даты БД для параметра {date}.
func ItemLotAfterBatch(index int, lot LotID, lotDate int64, dateFormat string) Violation {
	p := lotParams(lot)
	p[ParamDate] = FormatDate(lotDate/1_000_000, dateFormat)
	return Violation{Field: LineLotField(index), Key: KeyItemLotAfterBatch, Params: p,
		Message: fmt.Sprintf("item lot %d is dated %d, after the batch", lot, lotDate)}
}

// ItemLotUnposted создает нарушение "операция batch, создавшая партию lot, не проведена".
func ItemLotUnposted(index int, lot LotID, batch BatchID) Violation {
	p := lotParams(lot)
	p[ParamBatch] = strconv.FormatInt(int64(batch), 10)
	return Violation{Field: LineLotField(index), Key: KeyItemLotUnposted, Params: p,
		Message: fmt.Sprintf("batch %d that created item lot %d is not posted", batch, lot)}
}

// ItemLotInsufficient создает нарушение "остатка партии k.Lot по ключу k не хватает" у строки index.
func ItemLotInsufficient(index int, k LotStockKey, n StockNames) Violation {
	p := k.params(n)
	p[ParamLot] = strconv.FormatInt(int64(k.Lot), 10)
	return Violation{Field: LineLotField(index), Key: KeyItemLotInsufficient, Params: p,
		Message: fmt.Sprintf("not enough stock of lot %d of item %d in location %d", k.Lot, k.Item, k.Location)}
}

// ItemLotAmountWithoutQty создает нарушение "у партии k.Lot по ключу k осталась бы сумма без количества".
func ItemLotAmountWithoutQty(index int, k LotStockKey, n StockNames) Violation {
	p := k.params(n)
	p[ParamLot] = strconv.FormatInt(int64(k.Lot), 10)
	return Violation{Field: LineLotField(index), Key: KeyItemLotAmountWithoutQty, Params: p,
		Message: fmt.Sprintf("lot %d of item %d in location %d would keep an amount without quantity", k.Lot, k.Item, k.Location)}
}

// ItemLotUsed создает нарушение "партия lot операции используется строками операции batch".
func ItemLotUsed(lot LotID, batch BatchID) Violation {
	p := lotParams(lot)
	p[ParamBatch] = strconv.FormatInt(int64(batch), 10)
	return Violation{Field: FieldBatchLines, Key: KeyItemLotUsed, Params: p,
		Message: fmt.Sprintf("item lot %d is used by batch %d", lot, batch)}
}

// Пути полей нарушений явного создания и удаления партии.
const (
	// FieldItemLotBatch - операция-источник партии (запрос создания).
	FieldItemLotBatch = "batch_id"
	// FieldItemLotItem - номенклатура партии (запрос создания).
	FieldItemLotItem = "item_id"
	// FieldItemLotID - партия (запрос удаления).
	FieldItemLotID = "id"
)

// ItemLotBatchUnknown создает нарушение "операции batch нет" при создании партии.
func ItemLotBatchUnknown(batch BatchID) Violation {
	return Violation{Field: FieldItemLotBatch, Key: KeyItemLotBatchUnknown, Params: batchParams(batch),
		Message: fmt.Sprintf("unknown batch %d", batch)}
}

// ItemLotBatchPosted создает нарушение "операция batch проведена": партии проведенной операции не создаются и не
// удаляются.
func ItemLotBatchPosted(field string, batch BatchID) Violation {
	return Violation{Field: field, Key: KeyItemLotBatchPosted, Params: batchParams(batch),
		Message: fmt.Sprintf("batch %d is posted", batch)}
}

// ItemLotBatchNotGeneral создает нарушение "операция batch не ручная" по полю field: партии документа создает сам
// документ.
func ItemLotBatchNotGeneral(field string, batch BatchID) Violation {
	return Violation{Field: field, Key: KeyItemLotBatchNotGeneral, Params: batchParams(batch),
		Message: fmt.Sprintf("batch %d is not a manual general operation", batch)}
}

// ItemLotItemUnknown создает нарушение "номенклатуры item нет" при создании партии.
func ItemLotItemUnknown(item ItemID) Violation {
	return Violation{Field: FieldItemLotItem, Key: KeyItemLotItemUnknown,
		Params:  map[string]string{ParamItem: strconv.FormatInt(int64(item), 10)},
		Message: fmt.Sprintf("unknown item %d", item)}
}

// ItemLotItemService создает нарушение "номенклатура name - услуга".
func ItemLotItemService(name string) Violation {
	return Violation{Field: FieldItemLotItem, Key: KeyItemLotItemService, Params: map[string]string{ParamItem: name},
		Message: fmt.Sprintf("item %q is a service and has no lots", name)}
}

// ItemLotItemNotFIFO создает нарушение "у номенклатуры name не FIFO".
func ItemLotItemNotFIFO(name string) Violation {
	return Violation{Field: FieldItemLotItem, Key: KeyItemLotItemNotFIFO, Params: map[string]string{ParamItem: name},
		Message: fmt.Sprintf("cost method of item %q is not FIFO", name)}
}

// ItemLotNotFound создает нарушение "партии lot нет" при удалении партии.
func ItemLotNotFound(lot LotID) Violation {
	return Violation{Field: FieldItemLotID, Key: KeyItemLotNotFound, Params: lotParams(lot),
		Message: fmt.Sprintf("unknown item lot %d", lot)}
}

func batchParams(batch BatchID) map[string]string {
	return map[string]string{ParamBatch: strconv.FormatInt(int64(batch), 10)}
}

// FIFOPostInput - данные проверки строк FIFO при проведении операции Batch с датой DateTime.
type FIFOPostInput struct {
	Batch    BatchID
	DateTime int64
	// DateFormat - формат даты БД для параметров нарушений.
	DateFormat string
	Lines      []PostingLine
	// FIFO - номенклатура с действующим способом FIFO среди строк.
	FIFO map[ItemID]bool
	// Lots - партии строк; Stocks - текущие остатки партий строк по ключам (нет ключа - остатка нет).
	Lots   map[LotID]LotInfo
	Stocks map[LotStockKey]StockBalance
	// Names - названия номенклатуры и складов строк для текстов нарушений.
	Names map[StockKey]StockNames
}

// FIFOLineViolations проверяет партии строк при проведении (строки не меняются):
//   - строка, меняющая остатки FIFO-номенклатуры (кроме строки без количества и суммы), должна иметь партию: у прихода
//     ее нет - KeyItemLotReceiptMissing, у расхода и переоценки - KeyItemLotRequired;
//   - партия у других строк - KeyItemLotNotFIFO, партия другой номенклатуры - KeyItemLotWrongItem;
//   - чужая партия (созданная другой операцией) должна быть создана проведенной операцией (KeyItemLotUnposted), дата
//     любой партии - не позже даты операции (KeyItemLotAfterBatch); строки с этими нарушениями в остатки не
//     складываются;
//   - итоги строк по (номенклатура, склад, партия) вместе с текущим остатком партии не дают отрицательных количества
//     или суммы (KeyItemLotInsufficient) и суммы без количества (KeyItemLotAmountWithoutQty); нарушение - на первой
//     расходной строке ключа (без расхода - на первой строке ключа). Переполнение - StockOverflow.
//
// Возвращает все найденные нарушения.
func FIFOLineViolations(in FIFOPostInput) ([]Violation, error) {
	var (
		vs    []Violation
		order []LotStockKey
	)
	sums := map[LotStockKey]*lotTotal{}
	for _, l := range in.Lines {
		v, counted := lineLotViolation(in, l)
		if v != nil {
			vs = append(vs, *v)
		}
		if !counted {
			continue
		}
		k := LotStockKey{StockKey: StockKey{Item: l.Item, Location: l.Location}, Lot: l.Lot}
		t := sums[k]
		if t == nil {
			t = &lotTotal{first: l.Index, out: -1}
			sums[k] = t
			order = append(order, k)
		}
		if !t.add(l) {
			return append(vs, StockOverflow(k.StockKey, in.Names[k.StockKey])), nil
		}
	}
	for _, k := range order {
		if v := sums[k].violation(k, in.Stocks[k], in.Names[k.StockKey]); v != nil {
			vs = append(vs, *v)
		}
	}
	return vs, nil
}

// lineLotViolation проверяет партию одной строки (см. FIFOLineViolations); counted - строка складывается в итоги
// остатка партии.
func lineLotViolation(in FIFOPostInput, l PostingLine) (v *Violation, counted bool) {
	fifo := l.AffectsStock() && in.FIFO[l.Item]
	k := StockKey{Item: l.Item, Location: l.Location}
	var res Violation
	switch info, known := in.Lots[l.Lot]; {
	case l.Lot == 0 && (!fifo || (l.Qty == 0 && l.Amount == 0)):
		return nil, false
	case l.Lot == 0 && l.Qty > 0:
		res = ItemLotReceiptMissing(l.Index, k, in.Names[k])
	case l.Lot == 0:
		res = ItemLotRequired(l.Index, k, in.Names[k])
	case !fifo:
		res = ItemLotNotFIFO(l.Index, l.Lot)
	case !known || info.Item != l.Item:
		res = ItemLotWrongItem(l.Index, l.Lot)
	case info.Batch != in.Batch && !info.Posted:
		res = ItemLotUnposted(l.Index, l.Lot, info.Batch)
	case info.DateTime > in.DateTime:
		res = ItemLotAfterBatch(l.Index, l.Lot, info.DateTime, in.DateFormat)
	default:
		return nil, true
	}
	return &res, false
}

// lotTotal - итог строк одной партии на складе: first - первая строка, out - первая расходная (-1 - нет).
type lotTotal struct {
	first, out int
	qty        Quantity
	amount     Amount
}

// add прибавляет строку к итогу; false - переполнение.
func (t *lotTotal) add(l PostingLine) bool {
	if l.Qty < 0 && t.out < 0 {
		t.out = l.Index
	}
	qty, qerr := AddQuantities(t.qty, l.Qty)
	amount, aerr := AddAmounts(t.amount, l.Amount)
	t.qty, t.amount = qty, amount
	return qerr == nil && aerr == nil
}

// violation проверяет остаток партии k после итога t при текущем остатке s.
func (t *lotTotal) violation(k LotStockKey, s StockBalance, n StockNames) *Violation {
	qty, qerr := AddQuantities(s.Qty, t.qty)
	amount, aerr := AddAmounts(s.Amount, t.amount)
	field := t.first
	if t.out >= 0 {
		field = t.out
	}
	var v Violation
	switch {
	case qerr != nil || aerr != nil:
		v = StockOverflow(k.StockKey, n)
	case qty < 0 || amount < 0:
		v = ItemLotInsufficient(field, k, n)
	case qty == 0 && amount != 0:
		v = ItemLotAmountWithoutQty(field, k, n)
	default:
		return nil
	}
	return &v
}

// LotCreation - что делает запись строк операции с партиями строк без партии.
type LotCreation int

const (
	// LotsAsEntered - ничего: строки сохраняются ровно так, как их ввел пользователь (ручная операция).
	LotsAsEntered LotCreation = iota
	// LotsForReceipts - каждой приходной строке FIFO без партии создается новая партия (ручная операция, запрошено
	// пользователем флагом create_lots); остальные строки не меняются.
	LotsForReceipts
	// LotsForDocument - строки документа: приходам создаются новые партии, зеркальный «сразу в расход» берет партию
	// прихода.
	LotsForDocument
)

// LotPlan - партии строк операции при сохранении (PlanLineLots).
type LotPlan struct {
	// Lines - строки с партиями как есть; у строк New партия 0 до создания.
	Lines []IndexedLine
	// New - номера в Lines приходных строк FIFO без партии, которым при записи строк создается новая партия (по одной
	// на строку).
	New []int
	// Mirror - зеркальный расход «сразу в расход» (номер в Lines) -> приход той же операции, чью новую партию он берет.
	Mirror map[int]int
}

// PlanLineLots проверяет и дополняет партии строк lines при их записи. fifoStock[i] - строка i меняет остатки
// FIFO-номенклатуры (ТМЦ, склад, счет), lots - сведения о партиях строк. Заданная партия должна существовать
// (KeyItemLotUnknown) и принадлежать номенклатуре строки (KeyItemLotWrongItem); заданные партии не меняются.
//
// Ручная операция (LotsAsEntered) сохраняется ровно так, как ее ввел пользователь: план только проверяет. Явное
// создание партий пользователем - отдельное действие (ItemLotService.CreateItemLot) либо флаг create_lots сохранения
// (LotsForReceipts): приходной строке FIFO без партии создается новая партия (New, одна на строку). Строки документа
// (LotsForDocument) создаются уже с партиями: как LotsForReceipts, и расход FIFO без партии, зеркальный такому приходу
// (тот же ключ, количество и сумма с обратным знаком), берет его новую партию (Mirror; каждый приход - один раз).
func PlanLineLots(lines []IndexedLine, fifoStock []bool, lots map[LotID]LotInfo, mode LotCreation) (LotPlan, []Violation) {
	plan := LotPlan{Lines: append([]IndexedLine(nil), lines...), Mirror: map[int]int{}}
	var vs []Violation
	for _, l := range plan.Lines {
		if l.LotID == 0 {
			continue
		}
		info, ok := lots[l.LotID]
		switch {
		case !ok:
			vs = append(vs, ItemLotUnknown(l.Index, l.LotID))
		case info.Item != l.ItemID:
			vs = append(vs, ItemLotWrongItem(l.Index, l.LotID))
		}
	}
	if len(vs) > 0 {
		return LotPlan{}, vs
	}
	if mode == LotsAsEntered {
		return plan, nil
	}
	isFIFO := func(i int) bool { return i < len(fifoStock) && fifoStock[i] }
	for i, l := range plan.Lines {
		if l.LotID == 0 && isFIFO(i) && l.Qty > 0 {
			plan.New = append(plan.New, i)
		}
	}
	if mode != LotsForDocument {
		return plan, nil
	}
	used := map[int]bool{}
	for i, out := range plan.Lines {
		if !isFIFO(i) || out.LotID != 0 || out.Qty >= 0 {
			continue
		}
		if j, ok := mirrorReceipt(plan, out, used); ok {
			plan.Mirror[i], used[j] = j, true
		}
	}
	return plan, nil
}

// mirrorReceipt находит среди новых приходов плана, еще не использованных (used), зеркальный расходу out: тот же ключ,
// количество и сумма с обратным знаком.
func mirrorReceipt(plan LotPlan, out IndexedLine, used map[int]bool) (int, bool) {
	for _, j := range plan.New {
		in := plan.Lines[j]
		if !used[j] && in.ItemID == out.ItemID && in.LocationID == out.LocationID && in.Qty == -out.Qty && in.Amount == -out.Amount {
			return j, true
		}
	}
	return 0, false
}
