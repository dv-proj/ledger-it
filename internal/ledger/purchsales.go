package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Общие правила закупки и продажи: документ в валюте счета шапки H со складом в валюте его счета W. Суммы строк - в H;
// location_amount - сумма документа в W. Проводки строк по счетам в W получают долю location_amount, остальные -
// сумму строки; небаланс по каждой валюте закрывается парой торговых проводок.

// FieldDocLocationAmount - поле суммы документа в валюте склада (закупка, продажа).
const FieldDocLocationAmount = "location_amount"

// ExpensePrefer возвращает порядок валют подбора счетов расходов и дохода группы: валюта шапки h, затем склада w.
func ExpensePrefer(h, w CurrencyID) []CurrencyID { return DocCurrencies(h, w) }

// CostPrefer возвращает порядок валют подбора счета себестоимости группы: валюта склада w, затем шапки h.
func CostPrefer(h, w CurrencyID) []CurrencyID { return DocCurrencies(w, h) }

// DocLocationAmount возвращает location_amount, которая сохраняется с документом: при одной валюте шапки h и склада w
// или без валюты склада - сумма строк amountSum (введенное значение не учитывается), иначе - введенное input.
func DocLocationAmount(h, w CurrencyID, amountSum, input Amount) Amount {
	if w == "" || w == h {
		return amountSum
	}
	return input
}

// SumAmounts возвращает сумму amounts; переполнение - ErrAmountOverflow.
func SumAmounts(amounts []Amount) (Amount, error) {
	var sum Amount
	for _, a := range amounts {
		var err error
		if sum, err = AddAmounts(sum, a); err != nil {
			return 0, err
		}
	}
	return sum, nil
}

// docSumsValid сообщает, что сумма документа и сумма в валюте склада обе нулевые или обе положительные.
func docSumsValid(amountSum, locationAmount Amount) bool {
	return (amountSum == 0 && locationAmount == 0) || (amountSum > 0 && locationAmount > 0)
}

// pickedAccount - счет строки, подобранный по валюте: Base - действующий счет группы (нулевой ID - не задан),
// Account - сам счет или его субсчет нужной валюты (нулевой ID - не найден).
type pickedAccount struct {
	Base, Account InventAccount
}

// violation возвращает нарушение подбора для строки i: нет счета группы (required) или нет субсчета в валютах prefer;
// ok = false - счет подобран (или подбирать не из чего: prefer пуст).
func (p pickedAccount) violation(i int, prefer []CurrencyID, required func() Violation) (Violation, bool) {
	switch {
	case p.Account.ID != 0 || len(prefer) == 0:
		return Violation{}, false
	case p.Base.ID == 0:
		return required(), true
	}
	return AccountCurrencySubaccountMissing(LineItemField(i), p.Base.FullCode, prefer), true
}

// docEntryKind - назначение проводки закупки или продажи.
type docEntryKind int

const (
	// docEntryHeader - проводка счета шапки на сумму документа с набором аналитик.
	docEntryHeader docEntryKind = iota
	// docEntryLine - проводка строки: у закупки дебет счета строки (склад или расходы), у продажи кредит дохода.
	docEntryLine
	// docEntryExpense - дебет счета расходов группы (товар закупки «сразу в расход»).
	docEntryExpense
	// docEntryCost - дебет счета себестоимости группы (товар продажи).
	docEntryCost
	// docEntryStockOut - кредит счета склада с номенклатурой, складом и -qty (списание товара).
	docEntryStockOut
	// docEntryTradingHeader и docEntryTradingLocation - торговые проводки валют шапки и склада.
	docEntryTradingHeader
	docEntryTradingLocation
)

// docEntry - проводка документа: строка операции, валюта ее счета, назначение и строка документа (-1 - шапка и
// торговые проводки).
type docEntry struct {
	BatchLineInput
	currency CurrencyID
	kind     docEntryKind
	line     int
	// service - проводка строки-услуги (счет строки - счет расходов или дохода группы, без склада).
	service bool
}

// DocPostAccounts - счета, нужные для проводок разноски закупки и продажи, которые знает только БД.
type DocPostAccounts struct {
	// HeaderTrading и LocationTrading - торговые счета валют шапки и склада (нужны только при торговых проводках).
	HeaderTrading, LocationTrading AccountID
}

// docTrading добавляет к проводкам пару торговых проводок, закрывающую небаланс валют шапки h и склада w: торговый
// счет каждой валюты получает сумму с обратным знаком. Одна валюта или нулевой небаланс - проводок нет.
func docTrading(entries []docEntry, h, w CurrencyID) ([]docEntry, error) {
	if w == "" || w == h {
		return entries, nil
	}
	var sh, sw Amount
	for _, e := range entries {
		var err error
		switch e.currency {
		case h:
			sh, err = AddAmounts(sh, e.Amount)
		case w:
			sw, err = AddAmounts(sw, e.Amount)
		}
		if err != nil {
			return nil, err
		}
	}
	if sh == 0 && sw == 0 {
		return entries, nil
	}
	nh, err := NegateAmount(sh)
	if err != nil {
		return nil, err
	}
	nw, err := NegateAmount(sw)
	if err != nil {
		return nil, err
	}
	return append(entries,
		docEntry{BatchLineInput: BatchLineInput{Amount: nh}, currency: h, kind: docEntryTradingHeader, line: -1},
		docEntry{BatchLineInput: BatchLineInput{Amount: nw}, currency: w, kind: docEntryTradingLocation, line: -1}), nil
}

// docEntryCurrencies возвращает различные валюты проводок в порядке появления.
func docEntryCurrencies(entries []docEntry) []CurrencyID {
	cur := make([]CurrencyID, len(entries))
	for i, e := range entries {
		cur[i] = e.currency
	}
	return DocCurrencies(cur...)
}

// docBatchLines переводит проводки документа в строки операции: торговые проводки получают торговые счета; проводки
// строк документа - набор lineSets[номер строки] (если lineSets задан), остальные - набор аналитик документа set.
func docBatchLines(entries []docEntry, acc DocPostAccounts, set AnalyticSetID, lineSets []AnalyticSetID) []BatchLineInput {
	lines := make([]BatchLineInput, len(entries))
	for i, e := range entries {
		l := e.BatchLineInput
		switch e.kind {
		case docEntryTradingHeader:
			l.AccountID = acc.HeaderTrading
		case docEntryTradingLocation:
			l.AccountID = acc.LocationTrading
		}
		l.AnalyticSetID = set
		if e.line >= 0 && e.line < len(lineSets) {
			l.AnalyticSetID = lineSets[e.line]
		}
		lines[i] = l
	}
	return lines
}

// docFields - поля документа, на которые указывают нарушения проводок; lineSets - собственные наборы аналитик строк
// документа (nil - у строк их нет).
type docFields struct {
	analyticSet, account, location string
	lineSets                       []AnalyticSetID
}

// docFieldOf возвращает поле документа, которое нужно исправить при нарушении проведения v (путь поля проводки
// "lines[k].xxx", k - номер проводки в entries). Набор аналитик проводки строки с собственным набором - поле набора
// аналитик этой строки, любой другой проводки - поле набора аналитик документа; проводка шапки - счет шапки.
// Номенклатура и количество проводок строк - поля строки; место хранения - склад; счет проводки строки-товара и
// списания - склад (счет склада), а счет услуги, расходов, дохода и себестоимости - номенклатура строки (счет задается в
// группе). Торговые проводки - счет шапки и склад. Пусто, если поле неизвестно.
func docFieldOf(v Violation, entries []docEntry, f docFields) string {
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
	if suffix == suffixAnalyticSet {
		if e.line >= 0 && e.line < len(f.lineSets) && f.lineSets[e.line] != 0 {
			return LineAnalyticSetField(e.line)
		}
		return f.analyticSet
	}
	switch e.kind {
	case docEntryHeader, docEntryTradingHeader:
		return f.account
	case docEntryTradingLocation:
		return f.location
	}
	switch suffix {
	case suffixItem:
		return LineItemField(e.line)
	case suffixQty:
		return LineQtyField(e.line)
	case suffixLocation:
		return f.location
	}
	if e.kind == docEntryStockOut || (e.kind == docEntryLine && e.LocationID != 0) {
		return f.location
	}
	return LineItemField(e.line)
}

// docShares распределяет location_amount по строкам пропорционально суммам строк (AllocateAmount); без второй валюты
// (w пусто или равна h) долей нет.
func docShares(h, w CurrencyID, locationAmount Amount, amounts []Amount) ([]Amount, error) {
	if w == "" || w == h {
		return nil, nil
	}
	return AllocateAmount(locationAmount, amounts)
}

// docLineAmount возвращает сумму проводки строки i по счету в валюте cur: долю location_amount, если cur - вторая
// валюта склада, иначе сумму строки amount.
func docLineAmount(shares []Amount, i int, cur CurrencyID, w CurrencyID, amount Amount) Amount {
	if shares != nil && cur == w {
		return shares[i]
	}
	return amount
}

// DocCurrenciesTooMany создает нарушение "в операции документа больше двух валют" с ключом key.
func DocCurrenciesTooMany(key string, currencies []CurrencyID) Violation {
	list := JoinCurrencies(currencies)
	return Violation{Field: FieldBatchLines, Key: key, Params: map[string]string{paramCurrencies: list},
		Message: fmt.Sprintf("the document has more than two currencies: %s", list)}
}

// DocLocationAmountInvalid создает нарушение "сумма документа и сумма в валюте склада не обе нулевые и не обе
// положительные" с ключом key.
func DocLocationAmountInvalid(key string, amountSum, locationAmount Amount) Violation {
	return Violation{Field: FieldDocLocationAmount, Key: key,
		Message: fmt.Sprintf("amount %d and location amount %d must be both zero or both positive", amountSum, locationAmount)}
}
