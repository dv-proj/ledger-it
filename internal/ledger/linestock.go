package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

// Ключи переводов нарушений номенклатуры, места хранения и количества в проводках.
const (
	// KeyLineItemUnknown - номенклатуры проводки нет в БД (при сохранении).
	KeyLineItemUnknown = "error.line_item_unknown"
	// KeyLineLocationUnknown - места хранения проводки нет в БД (при сохранении).
	KeyLineLocationUnknown = "error.line_location_unknown"
	// KeyLineStockIncomplete - у проводки по номенклатуре не выбрано место хранения либо место хранения выбрано
	// без номенклатуры (при проведении).
	KeyLineStockIncomplete = "error.line_stock_incomplete"
	// KeyLineQtyWithoutItem - у проводки без номенклатуры задано количество (при проведении).
	KeyLineQtyWithoutItem = "error.line_qty_without_item"
	// KeyLineQtySign - знак количества противоположен знаку суммы проводки (при проведении).
	KeyLineQtySign = "error.line_qty_sign"
	// KeyLineStockAccountMismatch - счет проводки по номенклатуре-ТМЦ не равен счету ее склада (или у склада нет
	// счета): остаток склада ведется только на его счете (при проведении).
	KeyLineStockAccountMismatch = "error.line_stock_account_mismatch"
	// KeyStockInsufficient - проведение сделало бы остаток номенклатуры в месте хранения недопустимым
	// (отрицательное количество или сумма, сумма без количества).
	KeyStockInsufficient = "error.stock_insufficient"
	// KeyStockUnpostInsufficient - снятие проведения сделало бы остаток недопустимым (товар уже списан).
	KeyStockUnpostInsufficient = "error.stock_unpost_insufficient"
	// KeyStockOverflow - проведение или снятие проведения переполнило бы количество или стоимость остатка.
	KeyStockOverflow = "error.stock_overflow"
)

// LineItem - номенклатура проводки: краткие сведения вместе с типом и единицей измерения (для показа
// количества в единицах измерения номенклатуры).
type LineItem struct {
	ID ItemID
	// SKU - артикул; пусто - не задан.
	SKU           string
	Name          string
	GroupFullCode string
	Type          ItemType
	Unit          UnitRef
}

// LineItemField возвращает путь поля номенклатуры проводки с номером i.
func LineItemField(i int) string { return "lines[" + strconv.Itoa(i) + "].item_id" }

// LineLocationField возвращает путь поля места хранения проводки с номером i.
func LineLocationField(i int) string { return "lines[" + strconv.Itoa(i) + "].location_id" }

// LineQtyField возвращает путь поля количества проводки с номером i.
func LineQtyField(i int) string { return "lines[" + strconv.Itoa(i) + "].qty" }

// UnknownLineItem создает нарушение "номенклатуры проводки с номером index нет в БД".
func UnknownLineItem(index int, id ItemID) Violation {
	return Violation{Field: LineItemField(index), Key: KeyLineItemUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("unknown item %d", id)}
}

// UnknownLineLocation создает нарушение "места хранения проводки с номером index нет в БД".
func UnknownLineLocation(index int, id LocationID) Violation {
	return Violation{Field: LineLocationField(index), Key: KeyLineLocationUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("unknown location %d", id)}
}

// LineStockIncomplete создает нарушение "проводка по номенклатуре требует и номенклатуру, и место хранения": field -
// путь поля, которого не хватает.
func LineStockIncomplete(index int, field string) Violation {
	return Violation{Field: field, Key: KeyLineStockIncomplete,
		Message: fmt.Sprintf("line %d must have both an item and a location", index)}
}

// LineQtyWithoutItem создает нарушение "количество задано без номенклатуры".
func LineQtyWithoutItem(index int) Violation {
	return Violation{Field: LineQtyField(index), Key: KeyLineQtyWithoutItem,
		Message: fmt.Sprintf("line %d has a quantity but no item", index)}
}

// LineQtySign создает нарушение "знак количества противоположен знаку суммы".
func LineQtySign(index int) Violation {
	return Violation{Field: LineQtyField(index), Key: KeyLineQtySign,
		Message: fmt.Sprintf("line %d: quantity and amount have opposite signs", index)}
}

// LineStockAccountMismatch создает нарушение "счет проводки с номером index не равен счету ее склада"; account -
// полный код счета склада (пусто - у склада нет счета).
func LineStockAccountMismatch(index int, account string) Violation {
	return Violation{Field: LineAccountField(index), Key: KeyLineStockAccountMismatch,
		Params:  map[string]string{ParamAccount: account},
		Message: fmt.Sprintf("line %d: stock must be posted to the location account %q", index, account)}
}

// StockKey - ключ остатка: номенклатура и место хранения. Счет и валюта остатка - счет склада и его валюта.
type StockKey struct {
	Item     ItemID
	Location LocationID
}

// StockNames - названия для текста нарушений остатка: номенклатура и код места хранения.
type StockNames struct {
	Item, Location string
}

// params строит параметры нарушений остатка: числовые идентификаторы и названия (их добавляет вызывающий, который
// их знает).
func (k StockKey) params(n StockNames) map[string]string {
	return map[string]string{"item": n.Item, "location": n.Location,
		"item_id": strconv.FormatInt(int64(k.Item), 10), "location_id": strconv.FormatInt(int64(k.Location), 10)}
}

// StockInsufficient создает нарушение проведения "остаток недопустим"; n - названия для показа.
func StockInsufficient(k StockKey, n StockNames) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockInsufficient, Params: k.params(n),
		Message: fmt.Sprintf("not enough stock of item %d in location %d", k.Item, k.Location)}
}

// StockUnpostInsufficient создает нарушение снятия проведения "остаток стал бы недопустимым".
func StockUnpostInsufficient(k StockKey, n StockNames) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockUnpostInsufficient, Params: k.params(n),
		Message: fmt.Sprintf("cannot unpost: stock of item %d in location %d has already been used", k.Item, k.Location)}
}

// StockOverflow создает нарушение проведения или снятия проведения "количество или стоимость остатка превысит
// допустимое значение".
func StockOverflow(k StockKey, n StockNames) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockOverflow, Params: k.params(n),
		Message: fmt.Sprintf("stock of item %d in location %d would overflow", k.Item, k.Location)}
}

// StockDelta - изменение остатка номенклатуры: количество в минимальных единицах единицы измерения
// номенклатуры, сумма - в минимальных единицах валюты.
type StockDelta struct {
	StockKey
	Qty    Quantity
	Amount Amount
}

// StockLineViolations проверяет номенклатуру, место хранения и количество проводки при проведении. Правила:
//   - без номенклатуры количество должно быть нулевым, а место хранения не выбирается (место без номенклатуры -
//     неполная проводка);
//   - у номенклатуры-ТМЦ обязательно место хранения (услуге место необязательно, остатки услуги не ведутся), а
//     выбранный счет проводки должен быть счетом этого склада (остаток склада ведется только на его счете);
//   - количество нулевое (переоценка) либо одного знака с суммой: приход - положительное при положительной
//     сумме, расход - отрицательное при отрицательной (нулевая сумма знаку не противоречит).
func StockLineViolations(l PostingLine) []Violation {
	var vs []Violation
	switch {
	case l.Item == 0:
		if l.Qty != 0 {
			vs = append(vs, LineQtyWithoutItem(l.Index))
		}
		if l.Location != 0 {
			vs = append(vs, LineStockIncomplete(l.Index, LineItemField(l.Index)))
		}
	case l.ItemType == ItemTypeItem && l.Location == 0:
		vs = append(vs, LineStockIncomplete(l.Index, LineLocationField(l.Index)))
	}
	if l.stockOnForeignAccount() {
		vs = append(vs, LineStockAccountMismatch(l.Index, l.LocationAccountCode))
	}
	if l.Item != 0 && l.Qty != 0 && l.Amount != 0 && (l.Qty > 0) != (l.Amount > 0) {
		vs = append(vs, LineQtySign(l.Index))
	}
	return vs
}

// stockOnForeignAccount сообщает, что проводка по номенклатуре-ТМЦ со складом сделана не на счете склада.
func (l PostingLine) stockOnForeignAccount() bool {
	return l.Item != 0 && l.ItemType == ItemTypeItem && l.Location != 0 && l.Account != 0 && l.Account != l.LocationAccount
}

// AffectsStock сообщает, что проводка меняет остатки: выбраны номенклатура-ТМЦ, место хранения и счет.
func (l PostingLine) AffectsStock() bool {
	return l.Item != 0 && l.ItemType == ItemTypeItem && l.Location != 0 && l.Account != 0
}

// LotStockDelta - изменение остатка партии FIFO на складе (строка item_stocks с item_lot_id = Lot).
type LotStockDelta struct {
	StockKey
	Lot    LotID
	Qty    Quantity
	Amount Amount
}

// StockDeltas суммирует количества и суммы проводок-ТМЦ средней (без партии) по ключам (номенклатура, место); при
// revert знаки меняются (снятие проведения). Ключи с нулевыми итогами количества и суммы пропускаются; порядок - по
// возрастанию ключа. Переполнение - ErrAmountOverflow.
func StockDeltas(lines []PostingLine, revert bool) ([]StockDelta, error) {
	sums, err := sumStockDeltas(lines, revert, false)
	if err != nil {
		return nil, err
	}
	res := make([]StockDelta, len(sums))
	for i, d := range sums {
		res[i] = StockDelta{StockKey: d.StockKey, Qty: d.Qty, Amount: d.Amount}
	}
	return res, nil
}

// LotStockDeltas - StockDeltas для проводок-ТМЦ с партией FIFO: итоги по (номенклатура, место, партия); порядок - по
// возрастанию ключа.
func LotStockDeltas(lines []PostingLine, revert bool) ([]LotStockDelta, error) {
	return sumStockDeltas(lines, revert, true)
}

// sumStockDeltas суммирует проводки-ТМЦ с партией (lots) или без нее по ключам (номенклатура, место, партия); нулевые
// итоги пропускаются.
func sumStockDeltas(lines []PostingLine, revert, lots bool) ([]LotStockDelta, error) {
	type key struct {
		StockKey
		lot LotID
	}
	sums := map[key]LotStockDelta{}
	for _, l := range lines {
		if !l.AffectsStock() || (l.Lot != 0) != lots {
			continue
		}
		qty, amount := int64(l.Qty), l.Amount
		if revert {
			var err error
			if amount, err = NegateAmount(amount); err != nil {
				return nil, err
			}
			if qty, err = negateInt64(qty); err != nil {
				return nil, err
			}
		}
		k := key{StockKey: StockKey{Item: l.Item, Location: l.Location}, lot: l.Lot}
		d := sums[k]
		var err error
		if d.Amount, err = AddAmounts(d.Amount, amount); err != nil {
			return nil, err
		}
		sumQty, err := AddAmounts(Amount(d.Qty), Amount(qty))
		if err != nil {
			return nil, err
		}
		d.StockKey, d.Lot, d.Qty = k.StockKey, k.lot, Quantity(sumQty)
		sums[k] = d
	}
	res := make([]LotStockDelta, 0, len(sums))
	for _, d := range sums {
		if d.Qty != 0 || d.Amount != 0 {
			res = append(res, d)
		}
	}
	slices.SortFunc(res, func(x, y LotStockDelta) int {
		return cmp.Or(cmp.Compare(x.Item, y.Item), cmp.Compare(x.Location, y.Location), cmp.Compare(x.Lot, y.Lot))
	})
	return res, nil
}

// negateInt64 меняет знак количества с проверкой переполнения.
func negateInt64(v int64) (int64, error) {
	a, err := NegateAmount(Amount(v))
	return int64(a), err
}
