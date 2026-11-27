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
	// KeyLineStockAccountInvalid - счет проводки по номенклатуре-ТМЦ виртуальный или торговый: остаток на нем
	// не ведется (при проведении).
	KeyLineStockAccountInvalid = "error.line_stock_account_invalid"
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

// LineStockAccountInvalid создает нарушение "на счете проводки с номером index остаток не ведется" (счет
// виртуальный или торговый).
func LineStockAccountInvalid(index int, id AccountID) Violation {
	return Violation{Field: LineAccountField(index), Key: KeyLineStockAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("line %d: stock cannot be held on a virtual or trading account", index)}
}

// StockKey - ключ остатка: номенклатура, место хранения и счет. Валюта остатка - валюта счета, в ключ не
// входит и хранится для удобства (она определяется счетом).
type StockKey struct {
	Item     ItemID
	Location LocationID
	Account  AccountID
	Currency CurrencyID
}

// StockNames - названия для текста нарушений остатка: номенклатура, код места хранения и полный код счета.
type StockNames struct {
	Item, Location, Account string
}

// params строит параметры нарушений остатка: числовые идентификаторы и код валюты; названия
// номенклатуры, места хранения и счета добавляет вызывающий, который их знает.
func (k StockKey) params(n StockNames) map[string]string {
	return map[string]string{"item": n.Item, "location": n.Location, "account": n.Account, "currency": string(k.Currency),
		"item_id": strconv.FormatInt(int64(k.Item), 10), "location_id": strconv.FormatInt(int64(k.Location), 10),
		"account_id": strconv.FormatInt(int64(k.Account), 10)}
}

// StockInsufficient создает нарушение проведения "остаток недопустим"; n - названия для показа.
func StockInsufficient(k StockKey, n StockNames) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockInsufficient, Params: k.params(n),
		Message: fmt.Sprintf("not enough stock of item %d in location %d on account %d (%s)", k.Item, k.Location,
			k.Account, k.Currency)}
}

// StockUnpostInsufficient создает нарушение снятия проведения "остаток стал бы недопустимым".
func StockUnpostInsufficient(k StockKey, n StockNames) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockUnpostInsufficient, Params: k.params(n),
		Message: fmt.Sprintf("cannot unpost: stock of item %d in location %d on account %d (%s) has already been used",
			k.Item, k.Location, k.Account, k.Currency)}
}

// StockOverflow создает нарушение проведения или снятия проведения "количество или стоимость остатка превысит
// допустимое значение".
func StockOverflow(k StockKey, n StockNames) Violation {
	return Violation{Field: FieldBatchLines, Key: KeyStockOverflow, Params: k.params(n),
		Message: fmt.Sprintf("stock of item %d in location %d on account %d (%s) would overflow", k.Item, k.Location,
			k.Account, k.Currency)}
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
//   - у номенклатуры-ТМЦ обязательно место хранения (услуге место необязательно, остатки услуги не ведутся);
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
	if l.stockOnInvalidAccount() {
		vs = append(vs, LineStockAccountInvalid(l.Index, l.Account))
	}
	if l.Item != 0 && l.Qty != 0 && l.Amount != 0 && (l.Qty > 0) != (l.Amount > 0) {
		vs = append(vs, LineQtySign(l.Index))
	}
	return vs
}

// stockOnInvalidAccount сообщает, что проводка по номенклатуре-ТМЦ сделана на виртуальном или торговом счете.
func (l PostingLine) stockOnInvalidAccount() bool {
	return l.Item != 0 && l.ItemType == ItemTypeItem && l.Account != 0 && (l.Virtual || l.Trading)
}

// affectsStock сообщает, что проводка меняет остатки: выбраны номенклатура-ТМЦ, место хранения и счет.
func (l PostingLine) affectsStock() bool {
	return l.Item != 0 && l.ItemType == ItemTypeItem && l.Location != 0 && l.Account != 0
}

// StockDeltas суммирует количества и суммы проводок-ТМЦ по ключам (номенклатура, место, счет); при revert знаки
// меняются (снятие проведения). Ключи с нулевыми итогами количества и суммы пропускаются; порядок - по
// возрастанию ключа. Переполнение - ErrAmountOverflow.
func StockDeltas(lines []PostingLine, revert bool) ([]StockDelta, error) {
	sums := map[StockKey]StockDelta{}
	for _, l := range lines {
		if !l.affectsStock() {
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
		k := StockKey{Item: l.Item, Location: l.Location, Account: l.Account, Currency: l.Currency.ID}
		d := sums[k]
		var err error
		if d.Amount, err = AddAmounts(d.Amount, amount); err != nil {
			return nil, err
		}
		sumQty, err := AddAmounts(Amount(d.Qty), Amount(qty))
		if err != nil {
			return nil, err
		}
		d.StockKey, d.Qty = k, Quantity(sumQty)
		sums[k] = d
	}
	res := make([]StockDelta, 0, len(sums))
	for _, d := range sums {
		if d.Qty != 0 || d.Amount != 0 {
			res = append(res, d)
		}
	}
	slices.SortFunc(res, func(x, y StockDelta) int {
		return cmp.Or(cmp.Compare(x.Item, y.Item), cmp.Compare(x.Location, y.Location), cmp.Compare(x.Account, y.Account))
	})
	return res, nil
}

// negateInt64 меняет знак количества с проверкой переполнения.
func negateInt64(v int64) (int64, error) {
	a, err := NegateAmount(Amount(v))
	return int64(a), err
}
