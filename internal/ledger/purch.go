package ledger

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений закупки. Пути строк - "lines[i].xxx" (LineItemField, LineQtyField,
// LineAmountField, LineAccountField), i - номер строки в отправленном списке.
const (
	FieldPurchID           = "id"
	FieldPurchDateTime     = "date_time"
	FieldPurchCounterparty = "counterparty_id"
	FieldPurchLocation     = "location_id"
	FieldPurchAccount      = "account_id"
	FieldPurchAmountSum    = "amount_sum"
	FieldPurchLines        = "lines"

	KeyPurchDateInvalid            = "error.purch_date_invalid"
	KeyPurchCounterpartyUnknown    = "error.purch_counterparty_unknown"
	KeyPurchCounterpartyRequired   = "error.purch_counterparty_required"
	KeyPurchLocationUnknown        = "error.purch_location_unknown"
	KeyPurchLocationRequired       = "error.purch_location_required"
	KeyPurchAccountUnknown         = "error.purch_account_unknown"
	KeyPurchAccountInvalid         = "error.purch_account_invalid"
	KeyPurchAccountRequired        = "error.purch_account_required"
	KeyPurchLineAccountRequired    = "error.purch_line_account_required"
	KeyPurchItemUnknown            = "error.purch_item_unknown"
	KeyPurchPosted                 = "error.purch_posted"
	KeyPurchAlreadyPosted          = "error.purch_already_posted"
	KeyPurchNotPosted              = "error.purch_not_posted"
	KeyPurchLinesRequired          = "error.purch_lines_required"
	KeyPurchQtyInvalid             = "error.purch_qty_invalid"
	KeyPurchQtyRequired            = "error.purch_qty_required"
	KeyPurchAmountInvalid          = "error.purch_amount_invalid"
	KeyPurchLinesCurrencyMixed     = "error.purch_lines_currency_mixed"
	KeyPurchAmountSumRequired      = "error.purch_amount_sum_required"
	KeyPurchAccountsSame           = "error.purch_accounts_same"
	KeyPurchExpenseAccountRequired = "error.purch_expense_account_required"

	// ParamPurchField - параметр нарушения разноски: поле закупки, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamPurchField = "purch_field"
)

// PurchID - идентификатор закупки (purch_table.id).
type PurchID int64

// PurchLine - строка закупки. Qty - в минимальных единицах единицы измерения номенклатуры, Amount - в валюте
// счета строки. Для товара счет строки - счет остатка, для услуги - счет расходов.
type PurchLine struct {
	ID      int64
	Item    LineItem
	Qty     Quantity
	Amount  Amount
	Account InventAccount
	// Expensed - признак строки "сразу в расход": при разноске товар строки сразу списывается на счет расходов
	// группы (хранится в строке; у услуги всегда false).
	Expensed bool
	// ExpenseAccount - действующий счет расходов группы номенклатуры (читается из БД, не вводится); нулевой ID - не
	// задан.
	ExpenseAccount InventAccount
}

// IsService сообщает, что строка - услуга: остатка у нее нет.
func (l PurchLine) IsService() bool { return l.Item.Type.ID == ItemTypeService }

// writesOff сообщает, что поступивший товар строки сразу списывается в расход.
func (l PurchLine) writesOff() bool { return !l.IsService() && l.Expensed }

// PurchTable - закупка (документ) со строками по порядку ввода (id). Счет шапки Account - кредит (чем платим,
// кому должны); Location - склад поступления.
type PurchTable struct {
	ID       PurchID
	DateTime int64
	Note     string
	// Counterparty - поставщик; нулевой ID - не задан.
	Counterparty CounterpartyRef
	// Location - склад; нулевой ID - не выбран.
	Location LocationRef
	// Account - счет расчетов шапки вместе с валютой; нулевой ID - не выбран.
	Account InventAccount
	// AmountSum - сумма документа в минимальных единицах валюты счета шапки.
	AmountSum Amount
	// BatchID - операция главной книги, созданная разноской; 0 - закупка не разнесена.
	BatchID BatchID
	// Posted - закупка разнесена (BatchID != 0).
	Posted bool
	Lines  []PurchLine
}

// hasGoods сообщает, что в закупке есть строка-товар (не услуга).
func (t PurchTable) hasGoods() bool {
	return slices.ContainsFunc(t.Lines, func(l PurchLine) bool { return !l.IsService() })
}

// PurchFilter - фильтр списка закупок; нулевые значения - без ограничения.
type PurchFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss).
	DateFrom, DateTo int64
	// Counterparty - поставщик (или любой его подчиненный).
	Counterparty CounterpartyID
	// Location - склад.
	Location LocationID
	Posted   PostedFilter
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// PurchLineInput - значения строки при сохранении; AccountID = 0 - подставить счет по умолчанию от группы.
type PurchLineInput struct {
	ItemID    ItemID
	Qty       Quantity
	Amount    Amount
	AccountID AccountID
	// Expensed - товар строки сразу списывается в расход при разноске; у услуги значение игнорируется (false).
	// Интерфейс подставляет начальное значение из PurchItemDefault.ExpenseOnPurchase.
	Expensed bool
}

// PurchInput - значения закупки при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом. Пустой счет шапки (0) при заданном поставщике подставляется по умолчанию (действующий
// счет источника поступлений поставщика).
type PurchInput struct {
	DateTime       int64
	Note           string
	CounterpartyID CounterpartyID
	LocationID     LocationID
	AccountID      AccountID
	// AmountSum учитывается только при разных валютах счета шапки и счетов строк (иначе вычисляется как сумма строк).
	AmountSum Amount
	Lines     []PurchLineInput
}

// PurchItemDefault - счет строки по умолчанию для номенклатуры; нулевой ID счета - не задан.
type PurchItemDefault struct {
	Item    ItemID
	Account InventAccount
	// ExpenseOnPurchase - действующий признак группы номенклатуры "сразу в расход": начальное значение
	// PurchLineInput.Expensed; у услуги и неизвестной номенклатуры - false.
	ExpenseOnPurchase bool
}

// PurchDefaults - значения по умолчанию для ввода закупки.
type PurchDefaults struct {
	// Account - действующий счет источника поступлений поставщика (счет шапки); нулевой ID - не задан.
	Account InventAccount
	// Items - по одному элементу на каждую запрошенную номенклатуру, в порядке запроса.
	Items []PurchItemDefault
}

// PurchInputViolations проверяет значения закупки, не требующие БД: дату, суммы и количества (то, что иначе
// отклонили бы ограничения БД). Существование справочников и пригодность счетов проверяет слой БД.
func PurchInputViolations(in PurchInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, PurchDateInvalid(in.DateTime))
	}
	if in.AmountSum < 0 {
		vs = append(vs, PurchAmountInvalid(FieldPurchAmountSum, in.AmountSum))
	}
	for i, l := range in.Lines {
		if l.Qty < 0 {
			vs = append(vs, PurchQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, PurchAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	return vs
}

// purchLineCurrencies возвращает валюты счетов строк по возрастанию кода: счет самой строки и (у товара «сразу в
// расход») счет расходов группы; ok = false, если у какой-то строки счет не задан.
func purchLineCurrencies(lines []PurchLine) (currencies []CurrencyID, ok bool) {
	ok = true
	for _, l := range lines {
		accounts := []InventAccount{l.Account}
		if l.writesOff() {
			accounts = append(accounts, l.ExpenseAccount)
		}
		for _, a := range accounts {
			switch {
			case a.ID == 0:
				ok = false
			case !slices.Contains(currencies, a.Currency.ID):
				currencies = append(currencies, a.Currency.ID)
			}
		}
	}
	slices.Sort(currencies)
	return currencies, ok
}

// PurchLinesSum возвращает сумму amount строк; переполнение - ошибка.
func PurchLinesSum(lines []PurchLine) (Amount, error) {
	var sum Amount
	for _, l := range lines {
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			return 0, err
		}
	}
	return sum, nil
}

// PurchAmountSum возвращает значение amount_sum, которое сохраняется вместе с закупкой: при одной валюте счета
// шапки и счетов строк (все счета заданы) - сумма amount строк (введенное значение не учитывается), иначе -
// введенное.
func PurchAmountSum(header InventAccount, lines []PurchLine, input Amount) (Amount, error) {
	currencies, ok := purchLineCurrencies(lines)
	if !ok || header.ID == 0 || len(currencies) != 1 || currencies[0] != header.Currency.ID {
		return input, nil
	}
	return PurchLinesSum(lines)
}

// PurchPostPlan - итог проверки разноски: из чего строятся проводки операции главной книги.
type PurchPostPlan struct {
	// SameCurrency - валюта счета шапки и счетов строк совпадает (торговых проводок нет).
	SameCurrency bool
	// HeaderCurrency и LinesCurrency - валюты счета шапки и счетов строк.
	HeaderCurrency, LinesCurrency CurrencyID
	// LinesSum - сумма amount строк (в валюте строк).
	LinesSum Amount
	// AmountSum - сумма шапки (в валюте счета шапки): сумма строк при одной валюте, иначе сохраненное значение.
	AmountSum Amount
}

// PurchPostViolations проверяет закупку перед разноской: есть строки, выбраны поставщик, склад (если есть товар), счет шапки и счета
// строк, у товара с суммой есть количество, у товара группы «сразу в расход» задан счет расходов группы, счета строк
// (и счета расходов) в одной валюте, при разных валютах с счетом шапки задан amount_sum (положительный, если сумма
// строк положительна), при одной валюте счет шапки не равен счету строки. Нулевые количества и суммы допустимы.
// Возвращает план проводок и все найденные нарушения.
func PurchPostViolations(t PurchTable) (PurchPostPlan, []Violation) {
	var vs []Violation
	if len(t.Lines) == 0 {
		vs = append(vs, PurchLinesRequired())
	}
	if t.Counterparty.ID == 0 {
		vs = append(vs, PurchCounterpartyRequired())
	}
	if t.Location.ID == 0 && t.hasGoods() {
		// Склад нужен, только если есть строка-товар: у услуги остатка нет.
		vs = append(vs, PurchLocationRequired())
	}
	if t.Account.ID == 0 {
		vs = append(vs, PurchAccountRequired())
	}
	var sum Amount
	for i, l := range t.Lines {
		vs = append(vs, purchLineViolations(i, l)...)
		if l.Amount < 0 {
			continue
		}
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			vs = append(vs, PurchAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	plan := PurchPostPlan{HeaderCurrency: t.Account.Currency.ID, LinesSum: sum, AmountSum: t.AmountSum}
	currencies, _ := purchLineCurrencies(t.Lines)
	switch {
	case len(currencies) > 1:
		return plan, append(vs, PurchLinesCurrencyMixed(currencies))
	case len(currencies) == 0 || t.Account.ID == 0:
		return plan, vs
	}
	plan.LinesCurrency = currencies[0]
	if plan.HeaderCurrency != plan.LinesCurrency {
		if t.AmountSum <= 0 && sum > 0 {
			vs = append(vs, PurchAmountSumRequired())
		}
		return plan, vs
	}
	plan.SameCurrency, plan.AmountSum = true, sum
	for i, l := range t.Lines {
		if l.Account.ID == t.Account.ID {
			vs = append(vs, PurchAccountsSame(i, l.Account.ID))
		}
	}
	return plan, vs
}

// purchLineViolations проверяет строку i перед разноской.
func purchLineViolations(i int, l PurchLine) []Violation {
	var vs []Violation
	if l.Account.ID == 0 {
		vs = append(vs, PurchLineAccountRequired(i))
	}
	if l.Qty < 0 {
		vs = append(vs, PurchQtyInvalid(i, l.Qty))
	}
	if l.Amount < 0 {
		vs = append(vs, PurchAmountInvalid(LineAmountField(i), l.Amount))
	}
	if l.IsService() {
		return vs
	}
	if l.Qty == 0 && l.Amount > 0 {
		// Сумма остатка без количества недопустима.
		vs = append(vs, PurchQtyRequired(i))
	}
	if l.writesOff() && l.ExpenseAccount.ID == 0 {
		vs = append(vs, PurchExpenseAccountRequired(i, l.Item.ID))
	}
	return vs
}

// purchEntryKind - назначение проводки закупки (см. purchEntries).
type purchEntryKind int

const (
	// entryHeader - кредит счета шапки на сумму документа с поставщиком.
	entryHeader purchEntryKind = iota
	// entryLine - дебет счета строки: остаток (товар) или расходы (услуга).
	entryLine
	// entryExpense - дебет счета расходов группы (товар «сразу в расход»).
	entryExpense
	// entryStockOut - кредит счета остатка, списывающий поступивший товар (товар «сразу в расход»).
	entryStockOut
	// entryTradingHeader и entryTradingLines - торговые проводки валют счета шапки и счетов строк.
	entryTradingHeader
	entryTradingLines
)

// purchEntry - проводка закупки с указанием строки закупки, из которой она получена (-1 - у шапки и торговых).
type purchEntry struct {
	BatchLineInput
	kind purchEntryKind
	line int
}

// PurchPostAccounts - счета, нужные для построения проводок разноски закупки (см. PurchLines).
type PurchPostAccounts struct {
	// HeaderTrading и LinesTrading - торговые счета валют счета шапки и счетов строк (нужны только при разных валютах).
	HeaderTrading, LinesTrading AccountID
	// CounterpartyRequired - счета, которые ведутся по контрагентам (действующий признак счета): в проводку услуги по
	// такому счету ставится контрагент закупки.
	CounterpartyRequired map[AccountID]bool
}

// purchEntries строит проводки закупки в порядке: 0 - шапка; 1..n - проводка строки i (1+i); затем для каждой строки
// «сразу в расход» (в порядке строк) две проводки - дебет счета расходов группы и кредит счета остатка; затем при
// разных валютах пара торговых проводок.
func purchEntries(t PurchTable, p PurchPostPlan, acc PurchPostAccounts) []purchEntry {
	loc := t.Location.ID
	entries := make([]purchEntry, 0, len(t.Lines)+3)
	entries = append(entries, purchEntry{kind: entryHeader, line: -1, BatchLineInput: BatchLineInput{
		AccountID: t.Account.ID, Amount: -p.AmountSum, CounterpartyID: t.Counterparty.ID}})
	for i, l := range t.Lines {
		in := BatchLineInput{AccountID: l.Account.ID, Amount: l.Amount, ItemID: l.Item.ID, Qty: l.Qty}
		if l.IsService() {
			// У услуги остатка нет: номенклатура и количество из строки, места хранения нет; контрагент - в проводке
			// счета, который ведется по контрагентам. У товара контрагент в проводку остатка не ставится.
			if acc.CounterpartyRequired[l.Account.ID] {
				in.CounterpartyID = t.Counterparty.ID
			}
		} else {
			in.LocationID = loc
		}
		entries = append(entries, purchEntry{BatchLineInput: in, kind: entryLine, line: i})
	}
	for i, l := range t.Lines {
		if !l.writesOff() {
			continue
		}
		entries = append(entries,
			purchEntry{BatchLineInput: BatchLineInput{AccountID: l.ExpenseAccount.ID, Amount: l.Amount}, kind: entryExpense, line: i},
			purchEntry{BatchLineInput: BatchLineInput{AccountID: l.Account.ID, Amount: -l.Amount, ItemID: l.Item.ID, LocationID: loc,
				Qty: -l.Qty}, kind: entryStockOut, line: i})
	}
	if !p.SameCurrency {
		entries = append(entries,
			purchEntry{BatchLineInput: BatchLineInput{AccountID: acc.HeaderTrading, Amount: p.AmountSum}, kind: entryTradingHeader, line: -1},
			purchEntry{BatchLineInput: BatchLineInput{AccountID: acc.LinesTrading, Amount: -p.LinesSum}, kind: entryTradingLines, line: -1})
	}
	return entries
}

// PurchLines строит проводки операции главной книги для разноски закупки. Кредит счета шапки на AmountSum с
// поставщиком; на каждую строку дебет ее счета на amount - у товара с номенклатурой, складом и количеством, у
// услуги с номенклатурой и количеством, но без склада (остатки не меняются; поставщик - в проводке счета, который
// ведется по контрагентам); у товара группы «сразу в расход» еще дебет счета расходов группы на amount и кредит того же
// счета остатка на -amount с номенклатурой, складом и количеством -qty; при разных валютах - дебет торгового счета
// валюты шапки на AmountSum и кредит торгового счета валюты строк на сумму строк.
func PurchLines(t PurchTable, p PurchPostPlan, acc PurchPostAccounts) []BatchLineInput {
	entries := purchEntries(t, p, acc)
	lines := make([]BatchLineInput, len(entries))
	for i, e := range entries {
		lines[i] = e.BatchLineInput
	}
	return lines
}

// PurchFieldOf возвращает поле закупки, которое нужно исправить при нарушении проведения v ее операции (по пути
// поля проводки "lines[k].xxx", k - номер из PurchLines). Контрагент проводки шапки - поставщик, остальное в ней -
// счет шапки; номенклатура, количество и место хранения проводок строки - поля самой строки и склад, счет - счет
// строки, а у проводки счета расходов группы - номенклатура строки (счет расходов задается в группе); торговые
// проводки - счет шапки и строки. Пусто, если поле неизвестно.
func PurchFieldOf(v Violation, t PurchTable) string {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return ""
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return ""
	}
	k, err := strconv.Atoi(num)
	// Раскладка с торговыми проводками (SameCurrency = false): их номера нарушение может содержать.
	entries := purchEntries(t, PurchPostPlan{}, PurchPostAccounts{})
	if err != nil || k < 0 {
		return ""
	}
	if k >= len(entries) {
		return ""
	}
	e := entries[k]
	switch e.kind {
	case entryHeader:
		if suffix == suffixCounterparty {
			return FieldPurchCounterparty
		}
		return FieldPurchAccount
	case entryExpense:
		return LineItemField(e.line)
	case entryTradingHeader:
		return FieldPurchAccount
	case entryTradingLines:
		return FieldPurchLines
	}
	switch suffix {
	case suffixItem:
		return LineItemField(e.line)
	case suffixQty:
		return LineQtyField(e.line)
	case suffixLocation:
		return FieldPurchLocation
	}
	return LineAccountField(e.line)
}

// PurchDateInvalid создает нарушение "некорректные дата и время закупки".
func PurchDateInvalid(v int64) Violation {
	return Violation{Field: FieldPurchDateTime, Key: KeyPurchDateInvalid,
		Message: fmt.Sprintf("invalid purchase date-time %d, want YYYYMMDDhhmmss", v)}
}

// PurchCounterpartyUnknown создает нарушение "поставщика закупки нет в БД".
func PurchCounterpartyUnknown(id CounterpartyID) Violation {
	return Violation{Field: FieldPurchCounterparty, Key: KeyPurchCounterpartyUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown counterparty %d", id)}
}

// PurchCounterpartyRequired создает нарушение "поставщик закупки не выбран".
func PurchCounterpartyRequired() Violation {
	return Violation{Field: FieldPurchCounterparty, Key: KeyPurchCounterpartyRequired, Message: "purchase counterparty is required"}
}

// PurchLocationUnknown создает нарушение "склада закупки нет в БД".
func PurchLocationUnknown(id LocationID) Violation {
	return Violation{Field: FieldPurchLocation, Key: KeyPurchLocationUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown location %d", id)}
}

// PurchLocationRequired создает нарушение "склад закупки не выбран".
func PurchLocationRequired() Violation {
	return Violation{Field: FieldPurchLocation, Key: KeyPurchLocationRequired, Message: "purchase location is required"}
}

// PurchAccountUnknown создает нарушение "счета закупки нет в БД" (field - путь поля счета).
func PurchAccountUnknown(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyPurchAccountUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown account %d", id)}
}

// PurchAccountInvalid создает нарушение "виртуальный или торговый счет в закупке не используется".
func PurchAccountInvalid(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyPurchAccountInvalid, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("account %d is virtual or trading", id)}
}

// PurchAccountRequired создает нарушение "счет шапки закупки не выбран".
func PurchAccountRequired() Violation {
	return Violation{Field: FieldPurchAccount, Key: KeyPurchAccountRequired, Message: "purchase account is required"}
}

// PurchLineAccountRequired создает нарушение "счет строки закупки не выбран" (i - номер строки).
func PurchLineAccountRequired(i int) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyPurchLineAccountRequired, Message: fmt.Sprintf("line %d account is required", i)}
}

// PurchItemUnknown создает нарушение "номенклатуры строки закупки нет в БД" (i - номер строки).
func PurchItemUnknown(i int, id ItemID) Violation {
	return Violation{Field: LineItemField(i), Key: KeyPurchItemUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown item %d", id)}
}

// PurchPosted создает нарушение "закупка разнесена, менять и удалять нельзя".
func PurchPosted(id PurchID) Violation {
	return Violation{Field: FieldPurchID, Key: KeyPurchPosted,
		Message: fmt.Sprintf("purchase %d is posted: cancel the posting first", id)}
}

// PurchAlreadyPosted создает нарушение "закупка уже разнесена".
func PurchAlreadyPosted(id PurchID) Violation {
	return Violation{Field: FieldPurchID, Key: KeyPurchAlreadyPosted, Message: fmt.Sprintf("purchase %d is already posted", id)}
}

// PurchNotPosted создает нарушение "закупка не разнесена".
func PurchNotPosted(id PurchID) Violation {
	return Violation{Field: FieldPurchID, Key: KeyPurchNotPosted, Message: fmt.Sprintf("purchase %d is not posted", id)}
}

// PurchLinesRequired создает нарушение "в закупке нет строк".
func PurchLinesRequired() Violation {
	return Violation{Field: FieldPurchLines, Key: KeyPurchLinesRequired, Message: "purchase has no lines"}
}

// PurchQtyInvalid создает нарушение "количество строки отрицательно" (i - номер строки).
func PurchQtyInvalid(i int, v Quantity) Violation {
	return Violation{Field: LineQtyField(i), Key: KeyPurchQtyInvalid, Message: fmt.Sprintf("line %d quantity %d must not be negative", i, v)}
}

// PurchQtyRequired создает нарушение "у товара с ненулевой суммой нет количества" (i - номер строки).
func PurchQtyRequired(i int) Violation {
	return Violation{Field: LineQtyField(i), Key: KeyPurchQtyRequired,
		Message: fmt.Sprintf("line %d has an amount but no quantity", i)}
}

// PurchAmountInvalid создает нарушение "сумма отрицательна" (field - путь поля суммы строки или amount_sum).
func PurchAmountInvalid(field string, v Amount) Violation {
	return Violation{Field: field, Key: KeyPurchAmountInvalid, Message: fmt.Sprintf("amount %d of %s is invalid", v, field)}
}

// PurchLinesCurrencyMixed создает нарушение "счета строк в разных валютах".
func PurchLinesCurrencyMixed(currencies []CurrencyID) Violation {
	return Violation{Field: FieldPurchLines, Key: KeyPurchLinesCurrencyMixed,
		Params:  map[string]string{paramCurrencies: currencyList(currencies)},
		Message: fmt.Sprintf("line accounts have different currencies %s", currencyList(currencies))}
}

// PurchAmountSumRequired создает нарушение "при разных валютах нужна сумма шапки".
func PurchAmountSumRequired() Violation {
	return Violation{Field: FieldPurchAmountSum, Key: KeyPurchAmountSumRequired,
		Message: "amount_sum must be positive when header and line account currencies differ"}
}

// PurchAccountsSame создает нарушение "счет шапки равен счету строки при одной валюте" (i - номер строки).
func PurchAccountsSame(i int, id AccountID) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyPurchAccountsSame, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("header account %d equals the account of line %d", id, i)}
}

// PurchExpenseAccountRequired создает нарушение "у группы товара «сразу в расход» не задан счет расходов" (i - номер
// строки).
func PurchExpenseAccountRequired(i int, item ItemID) Violation {
	return Violation{Field: LineItemField(i), Key: KeyPurchExpenseAccountRequired, Params: inventIDParams(int64(item)),
		Message: fmt.Sprintf("the item group of item %d is expensed on purchase but has no expense account", item)}
}
