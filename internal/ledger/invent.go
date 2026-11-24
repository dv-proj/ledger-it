package ledger

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// InventOperationID - идентификатор типа складской операции (invent_operation.id).
type InventOperationID string

// Типы складских операций.
const (
	// InventIncomeOperation - поступление номенклатуры.
	InventIncomeOperation InventOperationID = "income"
	// InventWriteoffOperation - списание номенклатуры.
	InventWriteoffOperation InventOperationID = "writeoff"
)

// inventOperationOrder - порядок показа типов складских операций (sort_order).
var inventOperationOrder = []InventOperationID{InventIncomeOperation, InventWriteoffOperation}

// inventOperationSort - sort_order типов складских операций (шаг 100; между ними остается место для перемещения и
// переоценки).
var inventOperationSort = map[InventOperationID]int{InventIncomeOperation: 100, InventWriteoffOperation: 500}

// SortOrder возвращает sort_order типа складской операции (0 у неизвестного типа).
func (o InventOperationID) SortOrder() int { return inventOperationSort[o] }

// LedgerOperation возвращает тип операции главной книги, которую создает разноска журнала этого типа; пусто у
// неизвестного типа.
func (o InventOperationID) LedgerOperation() OperationID {
	switch o {
	case InventIncomeOperation:
		return InventIncome
	case InventWriteoffOperation:
		return InventWriteoff
	}
	return ""
}

// isWriteoff сообщает, что тип - списание: проводки зеркальны поступлению (дебет шапки, кредит строк).
func (o InventOperationID) isWriteoff() bool { return o == InventWriteoffOperation }

// InventOperations возвращает все типы складских операций, известные приложению, в порядке показа.
func InventOperations() []InventOperationID {
	return append([]InventOperationID(nil), inventOperationOrder...)
}

// NameKey возвращает ключ перевода названия типа складской операции.
func (o InventOperationID) NameKey() string { return "invent_operation." + string(o) }

// AccountRef - краткие сведения о счете главной книги; нулевой ID - счет не задан.
type AccountRef struct {
	ID       AccountID
	FullCode string
	Name     string
}

// Пути полей и ключи переводов нарушений складского журнала. Пути строк - "lines[i].xxx" (LineItemField,
// LineQtyField, LineAmountField, LineAccountField), i - номер строки в отправленном списке.
const (
	FieldInventID            = "id"
	FieldInventDateTime      = "date_time"
	FieldInventOperation     = "operation_id"
	FieldInventCounterparty  = "counterparty_id"
	FieldInventLocation      = "location_id"
	FieldInventHeaderAccount = "header_account_id"
	FieldInventAmountSum     = "amount_sum"
	FieldInventLines         = "lines"

	KeyInventDateInvalid           = "error.invent_date_invalid"
	KeyInventOperationUnknown      = "error.invent_operation_unknown"
	KeyInventCounterpartyUnknown   = "error.invent_counterparty_unknown"
	KeyInventLocationRequired      = "error.invent_location_required"
	KeyInventLocationUnknown       = "error.invent_location_unknown"
	KeyInventAccountUnknown        = "error.invent_account_unknown"
	KeyInventAccountInvalid        = "error.invent_account_invalid"
	KeyInventItemUnknown           = "error.invent_item_unknown"
	KeyInventItemService           = "error.invent_item_service"
	KeyInventPosted                = "error.invent_posted"
	KeyInventAlreadyPosted         = "error.invent_already_posted"
	KeyInventNotPosted             = "error.invent_not_posted"
	KeyInventLinesRequired         = "error.invent_lines_required"
	KeyInventHeaderAccountRequired = "error.invent_header_account_required"
	KeyInventLineAccountRequired   = "error.invent_line_account_required"
	KeyInventQtyInvalid            = "error.invent_qty_invalid"
	KeyInventAmountInvalid         = "error.invent_amount_invalid"
	KeyInventLinesCurrencyMixed    = "error.invent_lines_currency_mixed"
	KeyInventAmountSumRequired     = "error.invent_amount_sum_required"
	KeyInventAccountsSame          = "error.invent_accounts_same"
	// KeyInventTradingAccountMissing - у валюты нет торгового счета, разноска невозможна; параметр {currency_id}.
	KeyInventTradingAccountMissing = "error.invent_trading_account_missing"

	// ParamInventField - параметр нарушения разноски: поле журнала, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamInventField = "invent_field"
)

// InventJournalID - идентификатор складского журнала (invent_journal.id).
type InventJournalID int64

// InventOperation - тип складской операции с названием на языке БД.
type InventOperation struct {
	ID    InventOperationID
	Label string
}

// InventAccount - счет журнала с валютой; нулевой ID - счет не задан (валюта пуста).
type InventAccount struct {
	AccountRef
	Currency Currency
}

// InventLine - строка журнала. Qty - в минимальных единицах единицы измерения номенклатуры, Amount - в валюте
// счета строки.
type InventLine struct {
	ID      int64
	Item    LineItem
	Qty     Quantity
	Amount  Amount
	Account InventAccount
}

// InventJournal - складской журнал со строками по порядку ввода (id).
type InventJournal struct {
	ID        InventJournalID
	DateTime  int64
	Note      string
	Operation InventOperation
	// Counterparty - контрагент журнала; нулевой ID - не задан.
	Counterparty  CounterpartyRef
	Location      LocationRef
	HeaderAccount InventAccount
	// AmountSum - сумма в минимальных единицах валюты счета шапки.
	AmountSum Amount
	// BatchID - операция главной книги, созданная разноской; 0 - журнал не разнесен.
	BatchID BatchID
	// Posted - журнал разнесен (BatchID != 0).
	Posted bool
	Lines  []InventLine
}

// InventFilter - фильтр списка журналов; нулевые значения - без ограничения.
type InventFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss).
	DateFrom, DateTo int64
	// Operation - один тип операции; пусто - без ограничения. Operations - несколько типов; если заданы оба
	// поля, действует объединение (тип входит в Operation или в Operations).
	Operation  InventOperationID
	Operations []InventOperationID
	Posted     PostedFilter
}

// InventLineInput - значения строки при сохранении; AccountID = 0 - подставить счет по умолчанию от группы.
type InventLineInput struct {
	ItemID    ItemID
	Qty       Quantity
	Amount    Amount
	AccountID AccountID
}

// InventInput - значения журнала при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом, пустой OperationID - "income"; CounterpartyID = 0 - без контрагента;
// HeaderAccountID = 0 - подставить счет по умолчанию от контрагента (для поступления - счет источника поступлений,
// для списания - счет списания).
type InventInput struct {
	DateTime        int64
	Note            string
	OperationID     InventOperationID
	CounterpartyID  CounterpartyID
	LocationID      LocationID
	HeaderAccountID AccountID
	// AmountSum учитывается только при разных валютах счета шапки и счетов строк (иначе вычисляется).
	AmountSum Amount
	Lines     []InventLineInput
}

// InventItemDefault - счет по умолчанию для номенклатуры; нулевой ID счета - не задан.
type InventItemDefault struct {
	Item    ItemID
	Account InventAccount
}

// InventDefaults - счета по умолчанию для ввода журнала.
type InventDefaults struct {
	// HeaderAccount - действующий счет источника поступлений (для списания - счета списания) контрагента; нулевой
	// ID - не задан.
	HeaderAccount InventAccount
	// Items - по одному элементу на каждую запрошенную номенклатуру, в порядке запроса.
	Items []InventItemDefault
}

// InventInputViolations проверяет значения журнала, не требующие БД: дату, место хранения, количества и суммы
// (то, что иначе отклонили бы ограничения БД). Существование справочников и пригодность счетов проверяет слой БД.
func InventInputViolations(in InventInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, InventDateInvalid(in.DateTime))
	}
	if in.LocationID == 0 {
		vs = append(vs, InventLocationRequired())
	}
	if in.AmountSum < 0 {
		vs = append(vs, InventAmountInvalid(FieldInventAmountSum, in.AmountSum))
	}
	for i, l := range in.Lines {
		if l.Qty == 0 {
			vs = append(vs, InventQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, InventAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	return vs
}

// InventLinesCurrency возвращает единую валюту счетов строк; ok = false, если счет задан не у всех строк, строк нет
// или валюты счетов разные.
func InventLinesCurrency(lines []InventLine) (c CurrencyID, ok bool) {
	for _, l := range lines {
		if l.Account.ID == 0 {
			return "", false
		}
		switch {
		case c == "":
			c = l.Account.Currency.ID
		case c != l.Account.Currency.ID:
			return "", false
		}
	}
	return c, c != ""
}

// InventLinesSum возвращает сумму amount строк; переполнение - ошибка.
func InventLinesSum(lines []InventLine) (Amount, error) {
	var sum Amount
	for _, l := range lines {
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			return 0, err
		}
	}
	return sum, nil
}

// InventAmountSum возвращает значение amount_sum, которое сохраняется вместе с журналом: при одной валюте счета
// шапки и счетов строк - сумма amount строк (введенное значение не учитывается), иначе - введенное.
func InventAmountSum(header InventAccount, lines []InventLine, input Amount) (Amount, error) {
	cur, ok := InventLinesCurrency(lines)
	if !ok || header.ID == 0 || header.Currency.ID != cur {
		return input, nil
	}
	return InventLinesSum(lines)
}

// InventPostPlan - итог проверки разноски: из чего строятся проводки операции главной книги.
type InventPostPlan struct {
	// SameCurrency - валюты счета шапки и счетов строк совпадают (торговых проводок нет).
	SameCurrency bool
	// HeaderCurrency и LinesCurrency - валюты счета шапки и счетов строк.
	HeaderCurrency, LinesCurrency CurrencyID
	// LinesSum - сумма amount строк (в валюте строк).
	LinesSum Amount
	// AmountSum - сумма шапки: сумма строк при одной валюте, иначе сохраненное значение журнала.
	AmountSum Amount
}

// InventPostViolations проверяет журнал перед разноской: строки есть, счет шапки и счета строк выбраны,
// количества положительны, суммы строк положительны (у списания - неотрицательны, но их сумма положительна: иначе
// проводку шапки не создать), счета строк в одной валюте, при разных валютах задан amount_sum, при одной валюте
// счет шапки не равен счету строки. Возвращает план проводок и все найденные нарушения.
func InventPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	if len(j.Lines) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	if j.HeaderAccount.ID == 0 {
		vs = append(vs, InventHeaderAccountRequired())
	}
	sum, lineVs := inventLineViolations(j.Lines)
	vs = append(vs, lineVs...)
	plan := InventPostPlan{HeaderCurrency: j.HeaderAccount.Currency.ID, LinesSum: sum, AmountSum: j.AmountSum}
	var currencies []CurrencyID
	for _, l := range j.Lines {
		if l.Account.ID != 0 && !slices.Contains(currencies, l.Account.Currency.ID) {
			currencies = append(currencies, l.Account.Currency.ID)
		}
	}
	slices.Sort(currencies)
	switch {
	case len(currencies) > 1:
		return plan, append(vs, InventLinesCurrencyMixed(currencies))
	case len(currencies) == 0 || j.HeaderAccount.ID == 0:
		return plan, vs
	}
	plan.LinesCurrency = currencies[0]
	if plan.HeaderCurrency != plan.LinesCurrency {
		if j.AmountSum <= 0 {
			vs = append(vs, InventAmountSumRequired())
		}
		return plan, vs
	}
	plan.SameCurrency, plan.AmountSum = true, sum
	for i, l := range j.Lines {
		if l.Account.ID == j.HeaderAccount.ID {
			vs = append(vs, InventAccountsSame(i, l.Account.ID))
		}
	}
	return plan, vs
}

// inventLineViolations проверяет каждую строку журнала (счет выбран, количество положительно, сумма
// неотрицательна; ноль допустим) и возвращает сумму amount строк, которые можно сложить.
func inventLineViolations(lines []InventLine) (sum Amount, vs []Violation) {
	for i, l := range lines {
		if l.Account.ID == 0 {
			vs = append(vs, InventLineAccountRequired(i))
		}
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

// Номера проводок разнесенного журнала (см. InventLines): 0 - проводка счета шапки, 1..n - проводки строк журнала
// (проводка 1+i - строка i), затем при разных валютах пара торговых проводок.
const inventLineHeader = 0

// InventLines строит проводки операции главной книги для разноски журнала. Поступление: кредит счета шапки на
// AmountSum с контрагентом журнала, на каждую строку дебет ее счета на amount с номенклатурой, местом хранения и
// количеством, а при разных валютах - еще дебет торгового счета валюты шапки на AmountSum и кредит торгового счета
// валюты строк на сумму строк. Списание зеркально: дебет счета шапки на AmountSum с контрагентом, на каждую строку
// кредит ее счета на amount с номенклатурой, местом хранения и отрицательным количеством, а при разных валютах -
// кредит торгового счета валюты шапки и дебет торгового счета валюты строк. headerTrading и linesTrading - торговые
// счета этих валют (нужны только при разных валютах).
func InventLines(j InventJournal, p InventPostPlan, headerTrading, linesTrading AccountID) []BatchLineInput {
	sign := Amount(1) // знак проводок строк: поступление - дебет (+), списание - кредит (-)
	if j.Operation.ID.isWriteoff() {
		sign = -1
	}
	lines := make([]BatchLineInput, 0, len(j.Lines)+3)
	lines = append(lines, BatchLineInput{AccountID: j.HeaderAccount.ID, Amount: -sign * p.AmountSum, CounterpartyID: j.Counterparty.ID})
	loc := j.Location.ID
	for _, l := range j.Lines {
		lines = append(lines, BatchLineInput{AccountID: l.Account.ID, Amount: sign * l.Amount, ItemID: l.Item.ID,
			LocationID: loc, Qty: Quantity(sign) * l.Qty})
	}
	if !p.SameCurrency {
		lines = append(lines, BatchLineInput{AccountID: headerTrading, Amount: sign * p.AmountSum},
			BatchLineInput{AccountID: linesTrading, Amount: -sign * p.LinesSum})
	}
	return lines
}

// InventFieldOf возвращает поле журнала, которое нужно исправить при нарушении проведения v его операции (по
// пути поля проводки "lines[k].xxx", k - номер из InventLines; n - число строк журнала). Нарушение контрагента
// кредитовой проводки шапки относится к контрагенту журнала, остальные - к счету шапки; проводка строки i - к
// счету строки i; торговые проводки - к счету шапки и к строкам. Пусто, если поле неизвестно.
func InventFieldOf(v Violation, n int) string {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return ""
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return ""
	}
	k, err := strconv.Atoi(num)
	if err != nil {
		return ""
	}
	switch {
	case k == inventLineHeader && suffix == "counterparty_id":
		return FieldInventCounterparty
	case k == inventLineHeader, k == n+1:
		return FieldInventHeaderAccount
	case k >= 1 && k <= n:
		return LineAccountField(k - 1)
	case k == n+2:
		return FieldInventLines
	}
	return ""
}

func inventIDParams(id int64) map[string]string {
	return map[string]string{"id": strconv.FormatInt(id, 10)}
}

// InventDateInvalid создает нарушение "некорректные дата и время журнала".
func InventDateInvalid(v int64) Violation {
	return Violation{Field: FieldInventDateTime, Key: KeyInventDateInvalid,
		Message: fmt.Sprintf("invalid inventory journal date-time %d, want YYYYMMDDhhmmss", v)}
}

// InventOperationUnknown создает нарушение "типа складской операции нет в БД".
func InventOperationUnknown(id InventOperationID) Violation {
	return Violation{Field: FieldInventOperation, Key: KeyInventOperationUnknown, Params: map[string]string{"id": string(id)},
		Message: fmt.Sprintf("unknown inventory operation %q", id)}
}

// InventCounterpartyUnknown создает нарушение "контрагента журнала нет в БД".
func InventCounterpartyUnknown(id CounterpartyID) Violation {
	return Violation{Field: FieldInventCounterparty, Key: KeyInventCounterpartyUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown counterparty %d", id)}
}

// InventLocationRequired создает нарушение "место хранения журнала не выбрано".
func InventLocationRequired() Violation {
	return Violation{Field: FieldInventLocation, Key: KeyInventLocationRequired, Message: "inventory journal location is required"}
}

// InventLocationUnknown создает нарушение "места хранения журнала нет в БД".
func InventLocationUnknown(id LocationID) Violation {
	return Violation{Field: FieldInventLocation, Key: KeyInventLocationUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown location %d", id)}
}

// InventAccountUnknown создает нарушение "счета журнала нет в БД" (field - путь поля счета).
func InventAccountUnknown(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyInventAccountUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown account %d", id)}
}

// InventAccountInvalid создает нарушение "виртуальный или торговый счет в журнале не используется".
func InventAccountInvalid(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyInventAccountInvalid, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("account %d is virtual or trading", id)}
}

// InventItemUnknown создает нарушение "номенклатуры строки журнала нет в БД" (i - номер строки).
func InventItemUnknown(i int, id ItemID) Violation {
	return Violation{Field: LineItemField(i), Key: KeyInventItemUnknown, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("unknown item %d", id)}
}

// InventItemService создает нарушение "услуга в строке журнала".
func InventItemService(i int, id ItemID) Violation {
	return Violation{Field: LineItemField(i), Key: KeyInventItemService, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("item %d is a service and cannot be used in an inventory journal", id)}
}

// InventPosted создает нарушение "журнал разнесен, менять и удалять нельзя".
func InventPosted(id InventJournalID) Violation {
	return Violation{Field: FieldInventID, Key: KeyInventPosted,
		Message: fmt.Sprintf("inventory journal %d is posted: cancel the posting first", id)}
}

// InventAlreadyPosted создает нарушение "журнал уже разнесен".
func InventAlreadyPosted(id InventJournalID) Violation {
	return Violation{Field: FieldInventID, Key: KeyInventAlreadyPosted, Message: fmt.Sprintf("inventory journal %d is already posted", id)}
}

// InventNotPosted создает нарушение "журнал не разнесен".
func InventNotPosted(id InventJournalID) Violation {
	return Violation{Field: FieldInventID, Key: KeyInventNotPosted, Message: fmt.Sprintf("inventory journal %d is not posted", id)}
}

// InventLinesRequired создает нарушение "в журнале нет строк".
func InventLinesRequired() Violation {
	return Violation{Field: FieldInventLines, Key: KeyInventLinesRequired, Message: "inventory journal has no lines"}
}

// InventHeaderAccountRequired создает нарушение "счет шапки не выбран".
func InventHeaderAccountRequired() Violation {
	return Violation{Field: FieldInventHeaderAccount, Key: KeyInventHeaderAccountRequired,
		Message: "inventory journal header account is required"}
}

// InventLineAccountRequired создает нарушение "счет строки не выбран" (i - номер строки).
func InventLineAccountRequired(i int) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyInventLineAccountRequired, Message: fmt.Sprintf("line %d account is required", i)}
}

// InventQtyInvalid создает нарушение "количество строки недопустимо" (при сохранении - ноль, при разноске - не
// больше нуля).
func InventQtyInvalid(i int, v Quantity) Violation {
	return Violation{Field: LineQtyField(i), Key: KeyInventQtyInvalid, Message: fmt.Sprintf("line %d quantity %d must be positive", i, v)}
}

// InventAmountInvalid создает нарушение "сумма недопустима" (field - путь поля суммы строки или amount_sum).
func InventAmountInvalid(field string, v Amount) Violation {
	return Violation{Field: field, Key: KeyInventAmountInvalid, Message: fmt.Sprintf("amount %d of %s is invalid", v, field)}
}

// InventLinesCurrencyMixed создает нарушение "счета строк в разных валютах".
func InventLinesCurrencyMixed(currencies []CurrencyID) Violation {
	return Violation{Field: FieldInventLines, Key: KeyInventLinesCurrencyMixed,
		Params:  map[string]string{"currencies": currencyList(currencies)},
		Message: fmt.Sprintf("line accounts have different currencies %s", currencyList(currencies))}
}

// InventAmountSumRequired создает нарушение "при разных валютах нужна сумма шапки".
func InventAmountSumRequired() Violation {
	return Violation{Field: FieldInventAmountSum, Key: KeyInventAmountSumRequired,
		Message: "amount_sum must be positive when header and line currencies differ"}
}

// InventAccountsSame создает нарушение "счет шапки равен счету строки при одной валюте" (i - номер строки).
func InventAccountsSame(i int, id AccountID) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyInventAccountsSame, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("header account %d equals the account of line %d", id, i)}
}

// InventTradingAccountMissing создает нарушение "у валюты нет торгового счета" (field - поле журнала, по
// счету которого определена валюта).
func InventTradingAccountMissing(field string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyInventTradingAccountMissing, Params: map[string]string{paramExchangeCurrency: string(currency)},
		Message: fmt.Sprintf("currency %s has no trading account", currency)}
}
