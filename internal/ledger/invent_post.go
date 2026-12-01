package ledger

import (
	"strconv"
	"strings"
)

// Разноска складского журнала: проверка полноты (InventPostViolations), план и проводки операции главной книги
// (InventEntries). Суммы строк - в валюте журнала H; сумма amount_sum - во второй валюте X (если она есть). Проводка
// по счету в валюте X получает долю amount_sum (AllocateAmount по суммам строк), по счету в валюте H - сумму строки.
// Небаланс валют закрывается парой торговых проводок.

// InventPostPlan - итог проверки разноски: из чего строятся проводки операции главной книги.
type InventPostPlan struct {
	// Currency - валюта журнала H; Second - вторая валюта X (пусто - ее нет).
	Currency, Second CurrencyID
	// CurrencyField и SecondField - поля журнала, по которым определены валюты H и X (для нарушений торговых
	// проводок).
	CurrencyField, SecondField string
	// LinesSum - сумма amount строк в валюте журнала (у корректировки - нетто со знаком по действующим строкам).
	LinesSum Amount
	// AmountSum - сумма в валюте X; без второй валюты - сумма строк.
	AmountSum Amount
	// Shares - доли AmountSum по строкам (для проводок строк по счету в валюте X); nil - не нужны.
	Shares []Amount
	// Trading - проводки идут по счетам двух валют: нужна пара торговых проводок.
	Trading bool
	// HasSurplus и HasShortage - у корректировки есть действующие строки излишка и недостачи (парные счета излишков и
	// недостач обязательны только при строках своего направления).
	HasSurplus, HasShortage bool
	// PairSurplus и PairShortage - итоги парных проводок корректировки (излишки: кредит from_account, недостачи:
	// дебет to_account) в валюте парных счетов, неотрицательные.
	PairSurplus, PairShortage Amount
	// PairShares - суммы парных проводок корректировки по строкам (номер как в Lines; у недействующих строк 0):
	// PairSurplus, распределенный по строкам-излишкам, и PairShortage - по строкам-недостачам (неотрицательные).
	PairShares []Amount
}

// amountIn возвращает сумму проводки по счету в валюте cur: в валюте журнала - h, иначе (вторая валюта) - x.
func (p InventPostPlan) amountIn(cur CurrencyID, h, x Amount) Amount {
	if cur == p.Currency {
		return h
	}
	return x
}

// InventPostViolations проверяет журнал перед разноской и строит план проводок. Валюта журнала - PostCurrency
// (вызывающий приводит к ней сохраненное значение). Возвращает план и все найденные нарушения.
func InventPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	j.Currency = j.PostCurrency()
	switch {
	case j.Operation.ID.isTransfer():
		return inventTransferPostViolations(j)
	case j.Operation.ID.isCorrection():
		return inventCorrectionPostViolations(j)
	}
	return inventPairPostViolations(j)
}

// stockAccountViolations проверяет склад журнала в поле field: он выбран и у него есть счет.
func stockAccountViolations(field string, loc LocationRef, stock InventAccount) []Violation {
	switch {
	case loc.ID == 0:
		return []Violation{InventLocationRequired(field)}
	case stock.ID == 0:
		return []Violation{LocationAccountRequired(field, loc.Code)}
	}
	return nil
}

// newInventPlan начинает план журнала j: валюты H и X с полями и сумма строк.
func newInventPlan(j InventJournal, linesSum Amount) InventPostPlan {
	second, secondField := j.SecondCurrency()
	return InventPostPlan{Currency: j.Currency.ID, Second: second.ID, CurrencyField: j.Operation.ID.CurrencyField(),
		SecondField: secondField, LinesSum: linesSum, AmountSum: linesSum}
}

// withAmountSum дополняет план суммой во второй валюте (если она есть): amount_sum журнала обязательна (> 0) при
// положительной сумме строк; доли строк - пропорционально их суммам.
func (p InventPostPlan) withAmountSum(j InventJournal) (InventPostPlan, []Violation) {
	if p.Second == "" {
		return p, nil
	}
	p.AmountSum = j.AmountSum
	if p.AmountSum <= 0 && p.LinesSum > 0 {
		return p, []Violation{InventAmountSumRequired()}
	}
	weights := make([]Amount, len(j.Lines))
	for i, l := range j.Lines {
		weights[i] = l.Amount
	}
	shares, err := AllocateAmount(p.AmountSum, weights)
	if err != nil {
		return p, []Violation{InventAmountInvalid(FieldInventAmountSum, p.AmountSum)}
	}
	p.Shares = shares
	return p, nil
}

// inventPairPostViolations проверяет перед разноской поступление и списание: строки есть, склад со счетом и парный
// счет выбраны, количества положительны, суммы строк неотрицательны, валют не больше двух (журнала, склада и парного
// счета), парный счет не равен счету склада, при второй валюте задан amount_sum.
func inventPairPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	op := j.Operation.ID
	pair, stock := j.PairAccount(), j.StockAccount()
	if len(j.Lines) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	vs = append(vs, stockAccountViolations(op.StockLocationField(), j.StockLocation(), stock)...)
	if pair.ID == 0 {
		vs = append(vs, InventPairAccountRequired(op.PairAccountField()))
	}
	sum, lineVs := inventLineViolations(j.Lines)
	vs = append(vs, lineVs...)
	plan := newInventPlan(j, sum)
	if stock.ID == 0 || pair.ID == 0 {
		return plan, vs
	}
	if cur := DocCurrencies(j.Currency.ID, stock.Currency.ID, pair.Currency.ID); len(cur) > 2 {
		return plan, append(vs, InventCurrenciesTooMany(op.PairAccountField(), cur))
	}
	if pair.ID == stock.ID {
		vs = append(vs, InventAccountsSame(op.PairAccountField(), pair.ID))
	}
	plan.Trading = pair.Currency.ID != stock.Currency.ID
	plan, sumVs := plan.withAmountSum(j)
	return plan, append(vs, sumVs...)
}

// inventTransferPostViolations проверяет перемещение перед разноской: строки есть, оба склада выбраны и у них есть
// счета, количества положительны, суммы строк неотрицательны (нули допустимы), при разных валютах складов задан
// amount_sum (в валюте получателя).
func inventTransferPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	if len(j.Lines) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	vs = append(vs, stockAccountViolations(FieldInventFromLocation, j.FromLocation, j.FromStock)...)
	vs = append(vs, stockAccountViolations(FieldInventToLocation, j.ToLocation, j.ToStock)...)
	sum, lineVs := inventLineViolations(j.Lines)
	vs = append(vs, lineVs...)
	plan := newInventPlan(j, sum)
	if j.FromStock.ID == 0 || j.ToStock.ID == 0 {
		return plan, vs
	}
	plan.Trading = plan.Second != ""
	plan, sumVs := plan.withAmountSum(j)
	return plan, append(vs, sumVs...)
}

// inventLineViolations проверяет каждую строку журнала (количество положительно, сумма неотрицательна; ноль
// допустим) и возвращает сумму amount строк, которые можно сложить.
func inventLineViolations(lines []InventLine) (sum Amount, vs []Violation) {
	for i, l := range lines {
		if l.Qty <= 0 {
			vs = append(vs, InventQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, InventAmountInvalid(LineAmountField(i), l.Amount))
			continue
		}
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			vs = append(vs, InventAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	return sum, vs
}

// InventEntry - проводка операции главной книги, созданной разноской журнала, с полями журнала, к которым относятся
// ее нарушения.
type InventEntry struct {
	BatchLineInput
	// Currency - валюта счета проводки.
	Currency CurrencyID
	// Field - поле журнала, к которому относятся нарушения счета и суммы проводки (склад, парный счет или поле
	// валюты у торговой проводки).
	Field string
	// Line - номер строки журнала, из которой построена проводка (у парной проводки - строка, которую она
	// балансирует); -1 - торговая проводка.
	Line int
	// Pair - парная проводка (по парному счету журнала).
	Pair bool
	// trading - торговая проводка: основы аналитики (набора по умолчанию счета) у нее нет.
	trading bool
	// setField - поле журнала, к которому относятся нарушения набора аналитик проводки: набор строки, если он у строки
	// Line задан, иначе набор журнала; у перемещения (аналитики документа нет) - поле склада проводки.
	setField string
}

// TradingAccounts - торговые счета валюты журнала (H) и второй валюты (X) для пары торговых проводок.
type TradingAccounts struct {
	H, X AccountID
}

// InventEntries строит проводки операции главной книги для разноски журнала j по плану p (без нарушений):
//   - поступление: сначала на каждую строку парная проводка - кредит парного счета (сумма строки или ее доля
//     amount_sum - по валюте счета; у строки с нулевой суммой - нулевая проводка), затем на каждую строку дебет счета
//     склада (amount строки или ее доля amount_sum) с номенклатурой, складом и количеством;
//   - списание зеркально: дебет парного счета на каждую строку, затем кредит счета склада с отрицательным количеством;
//   - перемещение: на каждую строку кредит счета склада-источника на -amount с номенклатурой, складом и -qty, затем
//     на каждую строку дебет счета склада-получателя (amount или доля amount_sum) с +qty;
//   - корректировка: см. inventCorrectionEntries.
//
// Проводки строк с частями по партиям FIFO (InventLine.Lots) дробятся по частям (splitInventLots).
// При счетах двух валют в конце - пара торговых проводок (валюта X, затем H), закрывающих небаланс каждой валюты.
// Все проводки получают набор аналитик журнала; итоговую аналитику каждой проводки (InventEntryAnalytics) ставит слой
// БД.
func InventEntries(j InventJournal, p InventPostPlan, trading TradingAccounts) []InventEntry {
	j.Currency = j.PostCurrency()
	var entries []InventEntry
	op := j.Operation.ID
	switch {
	case op.isTransfer():
		entries = inventTransferEntries(j, p)
	case op.isCorrection():
		entries = inventCorrectionEntries(j, p)
	default:
		entries = inventPairEntries(j, p)
	}
	entries = splitInventLots(entries, j.Lines)
	if p.Trading {
		entries = appendInventTrading(entries, p, trading)
	}
	for i := range entries {
		e := &entries[i]
		e.setField = e.Field
		if op.HasAnalyticSet() {
			e.AnalyticSetID, e.setField = j.AnalyticSet.ID, FieldInventAnalyticSet
		}
		if op.HasLineAnalyticSet() && e.Line >= 0 && e.Line < len(j.Lines) && j.Lines[e.Line].AnalyticSet.ID != 0 {
			e.setField = LineAnalyticSetField(e.Line)
		}
	}
	return entries
}

// InventLineAnalyticSets возвращает собственные наборы аналитик строк журнала j по порядку (0 - не задан); nil - у
// операции журнала аналитики строк нет (перемещение).
func InventLineAnalyticSets(j InventJournal) []AnalyticSetID {
	if !j.Operation.ID.HasLineAnalyticSet() {
		return nil
	}
	res := make([]AnalyticSetID, len(j.Lines))
	for i, l := range j.Lines {
		res[i] = l.AnalyticSet.ID
	}
	return res
}

// InventEntryAccounts возвращает счета проводок разноски entries (без торговых), чьи наборы по умолчанию нужны для
// InventEntryAnalytics.
func InventEntryAccounts(entries []InventEntry) []AccountID {
	var res []AccountID
	for _, e := range entries {
		if !e.trading && e.AccountID != 0 {
			res = append(res, e.AccountID)
		}
	}
	return res
}

// InventEntryAnalytics возвращает итоговую аналитику каждой проводки разноски журнала j (номер как в entries) и
// нарушения совместимости с наборами счетов (EntryAnalytic). Основа - набор по умолчанию счета проводки (у торговых
// проводок основы нет); источники - набор журнала, затем у проводок строки (по счету склада и парных) - собственный
// набор строки. У перемещения аналитики документа нет: проводки получают только наборы своих счетов. Нарушение
// указывает на поле набора (журнала или строки), из которого взято значение.
func InventEntryAnalytics(j InventJournal, entries []InventEntry, a DocAnalytics) ([][]AnalyticPair, []Violation) {
	op := j.Operation.ID
	if !op.HasAnalyticSet() {
		a.Header = AnalyticSet{}
	}
	if !op.HasLineAnalyticSet() {
		a.Lines = nil
	}
	refs := make([]entryRef, len(entries))
	for k, e := range entries {
		refs[k] = entryRef{account: e.AccountID, line: e.Line}
		if e.trading {
			refs[k].account = 0
		}
	}
	return entryAnalytics(refs, a, FieldInventAnalyticSet)
}

// appendInventTrading добавляет к проводкам журнала пару торговых проводок, закрывающую небаланс валют.
func appendInventTrading(entries []InventEntry, p InventPostPlan, trading TradingAccounts) []InventEntry {
	var sumH, sumX Amount // суммы проводок в каждой валюте не переполняются: они равны суммам документа
	for _, e := range entries {
		if e.Currency == p.Currency {
			sumH += e.Amount
		} else {
			sumX += e.Amount
		}
	}
	return append(entries,
		InventEntry{BatchLineInput: BatchLineInput{AccountID: trading.X, Amount: -sumX}, Currency: p.Second,
			Field: p.SecondField, Line: -1, trading: true},
		InventEntry{BatchLineInput: BatchLineInput{AccountID: trading.H, Amount: -sumH}, Currency: p.Currency,
			Field: p.CurrencyField, Line: -1, trading: true})
}

// share возвращает долю amount_sum строки i (0, если долей нет).
func (p InventPostPlan) share(i int) Amount {
	if i < len(p.Shares) {
		return p.Shares[i]
	}
	return 0
}

// inventPairEntries строит проводки поступления и списания (см. InventEntries): сначала парные проводки строк, затем
// проводки строк по счету склада.
func inventPairEntries(j InventJournal, p InventPostPlan) []InventEntry {
	op := j.Operation.ID
	sign := Amount(1) // знак проводок строк по счету склада: поступление - дебет (+), списание - кредит (-)
	if op.isWriteoff() {
		sign = -1
	}
	pair, stock, loc := j.PairAccount(), j.StockAccount(), j.StockLocation().ID
	entries := make([]InventEntry, 0, 2*len(j.Lines)+2)
	for i, l := range j.Lines {
		entries = append(entries, InventEntry{BatchLineInput: BatchLineInput{AccountID: pair.ID,
			Amount: -sign * p.amountIn(pair.Currency.ID, l.Amount, p.share(i))},
			Currency: pair.Currency.ID, Field: op.PairAccountField(), Line: i, Pair: true})
	}
	for i, l := range j.Lines {
		entries = append(entries, InventEntry{BatchLineInput: BatchLineInput{AccountID: stock.ID,
			Amount: sign * p.amountIn(stock.Currency.ID, l.Amount, p.share(i)), ItemID: l.Item.ID, LocationID: loc,
			Qty: Quantity(sign) * l.Qty}, Currency: stock.Currency.ID, Field: op.StockLocationField(), Line: i})
	}
	return entries
}

// inventTransferEntries строит проводки перемещения (см. InventEntries): сначала строки источника, затем получателя.
func inventTransferEntries(j InventJournal, p InventPostPlan) []InventEntry {
	entries := make([]InventEntry, 0, 2*len(j.Lines)+2)
	for i, l := range j.Lines {
		entries = append(entries, InventEntry{BatchLineInput: BatchLineInput{AccountID: j.FromStock.ID, Amount: -l.Amount,
			ItemID: l.Item.ID, LocationID: j.FromLocation.ID, Qty: -l.Qty}, Currency: j.FromStock.Currency.ID,
			Field: FieldInventFromLocation, Line: i})
	}
	for i, l := range j.Lines {
		entries = append(entries, InventEntry{BatchLineInput: BatchLineInput{AccountID: j.ToStock.ID,
			Amount: p.amountIn(j.ToStock.Currency.ID, l.Amount, p.share(i)), ItemID: l.Item.ID, LocationID: j.ToLocation.ID,
			Qty: l.Qty}, Currency: j.ToStock.Currency.ID, Field: FieldInventToLocation, Line: i})
	}
	return entries
}

// InventBatchLines возвращает проводки операции главной книги из проводок разноски.
func InventBatchLines(entries []InventEntry) []BatchLineInput {
	res := make([]BatchLineInput, len(entries))
	for i, e := range entries {
		res[i] = e.BatchLineInput
	}
	return res
}

// InventFieldOf возвращает поле журнала, которое нужно исправить при нарушении проведения v его операции (по пути
// поля проводки "lines[k].xxx", k - номер в entries): набор аналитик проводки - набор строки, если он у строки проводки
// задан, иначе набор журнала (у перемещения - склад проводки); номенклатура, количество и сумма проводки строки по
// счету склада - поля строки журнала; остальное у парных и торговых проводок и счет и склад проводок строк - поле
// проводки (склад, парный счет, поле валюты). Пусто, если поле неизвестно.
func InventFieldOf(v Violation, entries []InventEntry) string {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return ""
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return ""
	}
	k, err := strconv.Atoi(num)
	if err != nil || k < 0 || k >= len(entries) {
		return ""
	}
	e := entries[k]
	switch {
	case suffix == suffixAnalyticSet:
		return e.setField
	case e.Line < 0 || e.Pair:
		return e.Field
	case suffix == suffixItem:
		return LineItemField(e.Line)
	case suffix == suffixQty:
		return LineQtyField(e.Line)
	case suffix == suffixAmount:
		return LineAmountField(e.Line)
	}
	return e.Field
}
