package ledger

import (
	"fmt"
	"slices"
	"strconv"
)

// InventOperationID - идентификатор типа складской операции (invent_operation.id).
type InventOperationID string

// Типы складских операций.
const (
	// InventIncomeOperation - поступление номенклатуры.
	InventIncomeOperation InventOperationID = "income"
	// InventWriteoffOperation - списание номенклатуры.
	InventWriteoffOperation InventOperationID = "writeoff"
	// InventTransferOperation - перемещение номенклатуры между «склад + счет» источника и получателя.
	InventTransferOperation InventOperationID = "transfer"
	// InventCorrectionOperation - корректировка остатков номенклатуры: объединение поступления (излишек) и списания
	// (недостача) в одном месте хранения.
	InventCorrectionOperation InventOperationID = "correction"
)

// InventSignMode - способ хранения знака количества и суммы складской операции (invent_operation.sign_mode).
type InventSignMode string

// Способы хранения знака.
const (
	// InventSignPositive - значения вводятся и хранятся неотрицательными как есть (поступление, перемещение).
	InventSignPositive InventSignMode = "positive"
	// InventSignNegative - домен и API работают с неотрицательными величинами, в БД они хранятся неположительными:
	// знак инвертируется при записи и чтении (списание).
	InventSignNegative InventSignMode = "negative"
	// InventSignSigned - значения вводятся и хранятся со своим знаком, без инверсии (корректировка).
	InventSignSigned InventSignMode = "signed"
)

// Factor возвращает множитель знака при записи в БД и чтении из нее: -1 при инверсии (negative), иначе 1.
func (m InventSignMode) Factor() int64 {
	if m == InventSignNegative {
		return -1
	}
	return 1
}

// inventOperationSignModes - способ хранения знака типов складских операций.
var inventOperationSignModes = map[InventOperationID]InventSignMode{
	InventIncomeOperation:     InventSignPositive,
	InventWriteoffOperation:   InventSignNegative,
	InventTransferOperation:   InventSignPositive,
	InventCorrectionOperation: InventSignSigned,
}

// SignMode возвращает способ хранения знака типа складской операции (positive у неизвестного типа).
func (o InventOperationID) SignMode() InventSignMode {
	if m, ok := inventOperationSignModes[o]; ok {
		return m
	}
	return InventSignPositive
}

// inventOperationOrder - порядок показа типов складских операций (sort_order).
var inventOperationOrder = []InventOperationID{InventIncomeOperation, InventTransferOperation, InventCorrectionOperation,
	InventWriteoffOperation}

// inventOperationSort - sort_order типов складских операций (шаг 100; между ними остается место для новых типов).
var inventOperationSort = map[InventOperationID]int{InventIncomeOperation: 100, InventTransferOperation: 300,
	InventCorrectionOperation: 400, InventWriteoffOperation: 500}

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
	case InventTransferOperation:
		return InventTransfer
	case InventCorrectionOperation:
		return InventCorrection
	}
	return ""
}

// isIncome сообщает, что тип - поступление: склад в to_location_id, парный счет (кредит) в from_account_id, валюта
// журнала выбирается пользователем.
func (o InventOperationID) isIncome() bool { return o == InventIncomeOperation }

// isWriteoff сообщает, что тип - списание: проводки зеркальны поступлению (дебет парного счета, кредит склада).
func (o InventOperationID) isWriteoff() bool { return o == InventWriteoffOperation }

// isTransfer сообщает, что тип - перемещение: два склада (источник и получатель) со своими счетами, набора аналитик и
// парных счетов нет.
func (o InventOperationID) isTransfer() bool { return o == InventTransferOperation }

// isCorrection сообщает, что тип - корректировка: один склад, два парных счета (излишков и недостач), количества и
// суммы строк со знаком.
func (o InventOperationID) isCorrection() bool { return o == InventCorrectionOperation }

// IsCorrection сообщает, что тип - корректировка остатков.
func (o InventOperationID) IsCorrection() bool { return o.isCorrection() }

// stockInFrom сообщает, что склад операции (счет остатка строк) лежит в from_location_id: у списания, перемещения
// (источник) и корректировки; у поступления - в to_location_id.
func (o InventOperationID) stockInFrom() bool {
	return o.isWriteoff() || o.isTransfer() || o.isCorrection()
}

// HasAnalyticSet сообщает, что операция допускает набора аналитик (у перемещения его нет).
func (o InventOperationID) HasAnalyticSet() bool { return !o.isTransfer() }

// HasLineAnalyticSet сообщает, что операция допускает аналитику строк: поступление, списание и корректировка (у
// перемещения ее нет).
func (o InventOperationID) HasLineAnalyticSet() bool {
	return o.isIncome() || o.isWriteoff() || o.isCorrection()
}

// StockLocationField возвращает поле шапки со складом, счет которого - счет остатка строк: у списания, перемещения
// (склад-источник) и корректировки - from_location_id, у поступления - to_location_id.
func (o InventOperationID) StockLocationField() string {
	if o.stockInFrom() {
		return FieldInventFromLocation
	}
	return FieldInventToLocation
}

// PairAccountField возвращает поле шапки с парным (балансирующим) счетом: у списания - to_account_id (дебет), у
// поступления - from_account_id (кредит), у корректировки - from_account_id (счет излишков; счет недостач -
// to_account_id); у перемещения парного счета нет (пусто).
func (o InventOperationID) PairAccountField() string {
	switch {
	case o.isTransfer():
		return ""
	case o.isWriteoff():
		return FieldInventToAccount
	}
	return FieldInventFromAccount
}

// CurrencyField возвращает поле шапки, которым задана валюта журнала: у поступления - currency_id, иначе - склад
// from_location_id (валюта его счета).
func (o InventOperationID) CurrencyField() string {
	if o.isIncome() {
		return FieldInventCurrency
	}
	return FieldInventFromLocation
}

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
// LineQtyField, LineAmountField), i - номер строки в отправленном списке.
const (
	FieldInventID           = "id"
	FieldInventDateTime     = "date_time"
	FieldInventOperation    = "operation_id"
	FieldInventAnalyticSet  = "analytic_set_id"
	FieldInventCurrency     = "currency_id"
	FieldInventFromLocation = "from_location_id"
	FieldInventToLocation   = "to_location_id"
	FieldInventFromAccount  = "from_account_id"
	FieldInventToAccount    = "to_account_id"
	FieldInventAmountSum    = "amount_sum"
	FieldInventLines        = "lines"

	KeyInventDateInvalid        = "error.invent_date_invalid"
	KeyInventOperationUnknown   = "error.invent_operation_unknown"
	KeyInventAnalyticSetUnknown = "error.invent_analytic_set_unknown"
	// KeyInventLineAnalyticSetUnknown - набора аналитик строки нет в БД.
	KeyInventLineAnalyticSetUnknown = "error.invent_line_analytic_set_unknown"
	// KeyInventCurrencyUnknown - валюты журнала нет в справочнике.
	KeyInventCurrencyUnknown  = "error.invent_currency_unknown"
	KeyInventLocationRequired = "error.invent_location_required"
	KeyInventLocationUnknown  = "error.invent_location_unknown"
	KeyInventFieldUnused      = "error.invent_field_unused"
	KeyInventAccountUnknown   = "error.invent_account_unknown"
	KeyInventAccountInvalid   = "error.invent_account_invalid"
	KeyInventItemUnknown      = "error.invent_item_unknown"
	KeyInventItemService      = "error.invent_item_service"
	KeyInventPosted           = "error.invent_posted"
	KeyInventAlreadyPosted    = "error.invent_already_posted"
	KeyInventNotPosted        = "error.invent_not_posted"
	KeyInventLinesRequired    = "error.invent_lines_required"
	// KeyInventPairAccountRequired - парный счет не выбран (ключ сохранен от прежнего "счета шапки").
	KeyInventPairAccountRequired = "error.invent_header_account_required"
	KeyInventQtyInvalid          = "error.invent_qty_invalid"
	KeyInventAmountInvalid       = "error.invent_amount_invalid"
	KeyInventAmountSumRequired   = "error.invent_amount_sum_required"
	// KeyInventAccountsSame - парный счет равен счету склада.
	KeyInventAccountsSame = "error.invent_accounts_same"
	// KeyInventCurrenciesTooMany - в журнале больше двух валют (валюта журнала, склада и парного счета различны).
	KeyInventCurrenciesTooMany = "error.invent_currencies_too_many"
	// KeyInventLocationMismatch - у корректировки второе место хранения задано и не равно первому.
	KeyInventLocationMismatch = "error.invent_location_mismatch"
	// KeyInventLineSignMismatch - количество и сумма строки корректировки имеют противоположные знаки.
	KeyInventLineSignMismatch = "error.invent_line_sign_mismatch"
	// KeyInventPairCurrencyMismatch - у корректировки парные счета излишков и недостач в разных валютах.
	KeyInventPairCurrencyMismatch = "error.invent_pair_currency_mismatch"
	// KeyInventAmountSumSign - знак amount_sum корректировки не равен знаку нетто-суммы строк.
	KeyInventAmountSumSign = "error.invent_amount_sum_sign"
	// KeyInventTradingAccountMissing - у валюты нет торгового счета, разноска невозможна; параметр {currency_id}.
	KeyInventTradingAccountMissing = "error.invent_trading_account_missing"

	// ParamInventField - параметр нарушения разноски: поле журнала, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamInventField = "invent_field"

	// Суффиксы путей полей проводок ("lines[k].xxx") и имена параметров нарушений.
	suffixItem        = "item_id"
	suffixQty         = "qty"
	suffixLocation    = "location_id"
	suffixAnalyticSet = "analytic_set_id"
	suffixAmount      = "amount"
	paramCurrencies   = "currencies"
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
// журнала. Account - счет остатка строки (счет склада, у перемещения - склада-источника): не хранится, заполняется
// при чтении (см. CompleteInventJournal). AnalyticSet - аналитика строки (у поступления, списания и корректировки;
// нулевой ID - не задана): в проводках строки она перекрывает набор журнала (InventEntryAnalytics).
type InventLine struct {
	ID          int64
	Item        LineItem
	Qty         Quantity
	Amount      Amount
	Account     InventAccount
	AnalyticSet AnalyticSetRef
	// Lots - части строки по партиям FIFO (строит разноска, SetInventLineLots; не хранится): у расхода и перемещения -
	// снимаемые модули, у переоценки - доли суммы со знаком; пусто - строка без партий.
	Lots []LotPart
}

// InventJournal - складской журнал со строками по порядку ввода (id). Поля From*/To* зависят от операции:
// поступление - ToLocation (склад), FromAccount (парный счет); списание - FromLocation (склад), ToAccount (парный
// счет); перемещение - FromLocation (источник) и ToLocation (получатель), набора аналитик и парных счетов нет;
// корректировка - FromLocation, FromAccount (парный счет излишков) и ToAccount (недостач). Неиспользуемые поля пусты.
type InventJournal struct {
	ID        InventJournalID
	DateTime  int64
	Note      string
	Operation InventOperation
	// AnalyticSet - набор аналитик журнала; нулевой ID - не задан.
	AnalyticSet AnalyticSetRef
	// FromLocation и ToLocation - места хранения источника и получателя (у поступления и списания используется одно).
	FromLocation, ToLocation LocationRef
	// FromStock и ToStock - счета складов FromLocation и ToLocation с валютой; нулевой ID - склада нет или у него нет
	// счета.
	FromStock, ToStock InventAccount
	// FromAccount и ToAccount - парные счета вместе с валютой.
	FromAccount, ToAccount InventAccount
	// Currency - валюта журнала H (валюта сумм строк); пустая - не определена (склад без счета).
	Currency Currency
	// AmountSum - сумма во второй валюте документа (AmountCurrency); без второй валюты - сумма строк.
	AmountSum Amount
	// LinesSum - сумма строк в валюте журнала (вычисляется при чтении, см. CompleteInventJournal).
	LinesSum Amount
	// AmountCurrency - вторая валюта документа X (вычисляется при чтении); пустая - второй валюты нет.
	AmountCurrency Currency
	// BatchID - операция главной книги, созданная разноской; 0 - журнал не разнесен.
	BatchID BatchID
	// Posted - журнал разнесен (BatchID != 0).
	Posted bool
	Lines  []InventLine
}

// StockLocation возвращает склад журнала (счет остатка строк): у списания, перемещения (источник) и корректировки -
// FromLocation, у поступления - ToLocation.
func (j InventJournal) StockLocation() LocationRef {
	if j.Operation.ID.stockInFrom() {
		return j.FromLocation
	}
	return j.ToLocation
}

// StockAccount возвращает счет склада журнала (см. StockLocation); нулевой ID - склад без счета.
func (j InventJournal) StockAccount() InventAccount {
	if j.Operation.ID.stockInFrom() {
		return j.FromStock
	}
	return j.ToStock
}

// PairAccount возвращает парный (балансирующий) счет журнала: у поступления - FromAccount, у списания - ToAccount, у
// корректировки - любой заданный (их валюты совпадают; первым берется FromAccount), у перемещения - пустой.
func (j InventJournal) PairAccount() InventAccount {
	switch op := j.Operation.ID; {
	case op.isTransfer():
		return InventAccount{}
	case op.isWriteoff():
		return j.ToAccount
	case op.isCorrection() && j.FromAccount.ID == 0:
		return j.ToAccount
	}
	return j.FromAccount
}

// secondCandidates возвращает счета, валюта которых может быть второй валютой журнала, вместе с полями журнала, по
// которым она определена (по убыванию предпочтения): поступление - склад и парный счет; списание и корректировка -
// парный счет; перемещение - склад-получатель.
func (j InventJournal) secondCandidates() ([]InventAccount, []string) {
	op := j.Operation.ID
	switch {
	case op.isIncome():
		return []InventAccount{j.ToStock, j.FromAccount}, []string{FieldInventToLocation, FieldInventFromAccount}
	case op.isTransfer():
		return []InventAccount{j.ToStock}, []string{FieldInventToLocation}
	case op.isCorrection():
		if j.FromAccount.ID == 0 {
			return []InventAccount{j.ToAccount}, []string{FieldInventToAccount}
		}
		return []InventAccount{j.FromAccount}, []string{FieldInventFromAccount}
	}
	return []InventAccount{j.ToAccount}, []string{FieldInventToAccount}
}

// SecondCurrency возвращает вторую валюту журнала X и поле журнала, которым она определена: первую валюту счетов
// secondCandidates, отличную от валюты журнала; пустая валюта - второй валюты нет. У поступления с тремя различными
// валютами (журнала, склада и парного счета) возвращается валюта склада (см. InventPostViolations).
func (j InventJournal) SecondCurrency() (Currency, string) {
	accounts, fields := j.secondCandidates()
	for i, a := range accounts {
		if a.ID != 0 && a.Currency.ID != "" && a.Currency.ID != j.Currency.ID {
			return a.Currency, fields[i]
		}
	}
	return Currency{}, ""
}

// PostCurrency возвращает валюту журнала, с которой он разносится: у списания, перемещения и корректировки - валюта
// счета склада (если он задан; сохраненная валюта могла устареть при смене счета склада), у поступления - сохраненная
// валюта, а если она пуста - валюта счета склада.
func (j InventJournal) PostCurrency() Currency {
	stock := j.StockAccount()
	if stock.ID != 0 && (j.Operation.ID.stockInFrom() || j.Currency.ID == "") {
		return stock.Currency
	}
	return j.Currency
}

// CompleteInventJournal заполняет вычисляемые поля прочитанного журнала: счет остатка строк (счет склада), сумму
// строк (при переполнении - 0) и вторую валюту.
func CompleteInventJournal(j InventJournal) InventJournal {
	stock := j.StockAccount()
	lines := slices.Clone(j.Lines)
	for i := range lines {
		lines[i].Account = stock
	}
	j.Lines = lines
	j.LinesSum, _ = InventLinesSum(lines)
	j.AmountCurrency, _ = j.SecondCurrency()
	return j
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
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// InventLineInput - значения строки при сохранении (счет строки не вводится: это счет склада). AnalyticSetID -
// аналитика строки (0 - не задана); допустима у поступления, списания и корректировки.
type InventLineInput struct {
	ItemID        ItemID
	Qty           Quantity
	Amount        Amount
	AnalyticSetID AnalyticSetID
}

// InventInput - значения журнала при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом, пустой OperationID - "income"; AnalyticSetID = 0 - без набора аналитик. Значения From*/To*
// зависят от операции (см. InventJournal); неиспользуемые должны быть 0. Пустой парный счет (0) подставляется по
// умолчанию от набора аналитик (у поступления - счет поступлений, у списания - счет списания, с подбором по валюте).
type InventInput struct {
	DateTime      int64
	Note          string
	OperationID   InventOperationID
	AnalyticSetID AnalyticSetID
	// FromLocationID и ToLocationID - места хранения источника и получателя.
	FromLocationID, ToLocationID LocationID
	// FromAccountID и ToAccountID - парные счета; валюты определяются счетами.
	FromAccountID, ToAccountID AccountID
	// CurrencyID - валюта журнала; учитывается только у поступления (пусто - валюта склада, без счета склада -
	// валюта БД по умолчанию).
	CurrencyID CurrencyID
	// AmountSum - сумма во второй валюте; учитывается только при второй валюте, отличной от валюты журнала (иначе
	// вычисляется).
	AmountSum Amount
	Lines     []InventLineInput
}

// StockLocationID возвращает склад журнала: у списания, перемещения (источник) и корректировки - FromLocationID, у
// поступления - ToLocationID.
func (in InventInput) StockLocationID() LocationID {
	if in.OperationID.stockInFrom() {
		return in.FromLocationID
	}
	return in.ToLocationID
}

// PairAccountID возвращает парный счет: у поступления - FromAccountID, у списания - ToAccountID, у перемещения и
// корректировки - 0 (у корректировки два парных счета, см. InventJournal).
func (in InventInput) PairAccountID() AccountID {
	switch {
	case in.OperationID.isIncome():
		return in.FromAccountID
	case in.OperationID.isWriteoff():
		return in.ToAccountID
	}
	return 0
}

// InventInputViolations проверяет значения журнала, не требующие БД: дату, места хранения (используемые операцией
// обязательны), неиспользуемые поля (пусты), количества и суммы (то, что иначе отклонили бы ограничения БД).
// Существование справочников и пригодность счетов проверяет слой БД.
func InventInputViolations(in InventInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, InventDateInvalid(in.DateTime))
	}
	switch op := in.OperationID; {
	case op.isTransfer():
		vs = append(vs, inventTransferInputViolations(in)...)
	case op.isCorrection():
		vs = append(vs, inventCorrectionInputViolations(in)...)
	default:
		vs = append(vs, inventStockInputViolations(in)...)
	}
	if in.AmountSum < 0 && in.OperationID.SignMode() != InventSignSigned {
		vs = append(vs, InventAmountInvalid(FieldInventAmountSum, in.AmountSum))
	}
	return append(vs, inventLineInputViolations(in)...)
}

// inventStockInputViolations проверяет шапку поступления и списания: склад обязателен, неиспользуемые склад и счет пусты.
func inventStockInputViolations(in InventInput) []Violation {
	var vs []Violation
	op := in.OperationID
	if in.StockLocationID() == 0 {
		vs = append(vs, InventLocationRequired(op.StockLocationField()))
	}
	// Поступление: склад-получатель и парный счет-источник; списание - наоборот.
	unusedLocation, unusedAccount := in.FromLocationID, in.ToAccountID
	locField, accField := FieldInventFromLocation, FieldInventToAccount
	if op.isWriteoff() {
		unusedLocation, unusedAccount = in.ToLocationID, in.FromAccountID
		locField, accField = FieldInventToLocation, FieldInventFromAccount
	}
	if unusedLocation != 0 {
		vs = append(vs, InventFieldUnused(locField))
	}
	if unusedAccount != 0 {
		vs = append(vs, InventFieldUnused(accField))
	}
	return vs
}

// inventLineInputViolations проверяет количества и суммы строк по способу хранения знака операции и аналитику строк
// (задается у поступления, списания и корректировки; у перемещения - неиспользуемое поле).
func inventLineInputViolations(in InventInput) []Violation {
	var vs []Violation
	for i, l := range in.Lines {
		if l.AnalyticSetID != 0 && !in.OperationID.HasLineAnalyticSet() {
			vs = append(vs, InventFieldUnused(LineAnalyticSetField(i)))
		}
		// У типов с положительным и отрицательным способом хранения знака вводятся только положительные количества и
		// неотрицательные суммы (знак в БД ставит код); со знаком (signed) - любые значения, в том числе нули, но не
		// противоположных знаков.
		if in.OperationID.SignMode() == InventSignSigned {
			if oppositeSigns(l.Qty, l.Amount) {
				vs = append(vs, InventLineSignMismatch(i))
			}
			continue
		}
		if l.Qty <= 0 {
			vs = append(vs, InventQtyInvalid(i, l.Qty))
		}
		if l.Amount < 0 {
			vs = append(vs, InventAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	return vs
}

// inventTransferInputViolations проверяет шапку перемещения: оба места хранения обязательны, набора аналитик и парных
// счетов нет.
func inventTransferInputViolations(in InventInput) []Violation {
	var vs []Violation
	if in.FromLocationID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventFromLocation))
	}
	if in.ToLocationID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventToLocation))
	}
	if in.AnalyticSetID != 0 {
		vs = append(vs, InventFieldUnused(FieldInventAnalyticSet))
	}
	if in.FromAccountID != 0 {
		vs = append(vs, InventFieldUnused(FieldInventFromAccount))
	}
	if in.ToAccountID != 0 {
		vs = append(vs, InventFieldUnused(FieldInventToAccount))
	}
	return vs
}

// InventTransferAmountSumViolations проверяет сумму перемещения при сохранении: при второй валюте (склад-получатель в
// другой валюте) amount_sum обязательна и положительна, если сумма строк linesSum положительна.
func InventTransferAmountSumViolations(j InventJournal, linesSum, amountSum Amount) []Violation {
	if second, _ := j.SecondCurrency(); second.ID == "" || j.FromStock.ID == 0 {
		return nil
	}
	if amountSum <= 0 && linesSum > 0 {
		return []Violation{InventAmountSumRequired()}
	}
	return nil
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

// InventAmountSum возвращает значение amount_sum, которое сохраняется вместе с журналом j (валюта, склады, парные
// счета и строки уже определены): без второй валюты - сумма строк (введенное значение не учитывается), иначе -
// введенное.
func InventAmountSum(j InventJournal, input Amount) (Amount, error) {
	if second, _ := j.SecondCurrency(); second.ID != "" {
		return input, nil
	}
	return InventLinesSum(j.Lines)
}

// idParams - параметры перевода нарушения с одним параметром {id}.
func idParams(id int64) map[string]string {
	return map[string]string{"id": strconv.FormatInt(id, 10)}
}

// idViolation создает нарушение поля field с ключом перевода key, параметром {id} и сообщением message.
func idViolation(field, key string, id int64, message string) Violation {
	return Violation{Field: field, Key: key, Params: idParams(id), Message: message}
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

// InventAnalyticSetUnknown создает нарушение "набора аналитик журнала нет в БД".
func InventAnalyticSetUnknown(id AnalyticSetID) Violation {
	return idViolation(FieldInventAnalyticSet, KeyInventAnalyticSetUnknown, int64(id), fmt.Sprintf("unknown analytic set %d", id))
}

// InventLineAnalyticSetUnknown создает нарушение "набора аналитик строки журнала нет в БД" (i - номер строки).
func InventLineAnalyticSetUnknown(i int, id AnalyticSetID) Violation {
	return idViolation(LineAnalyticSetField(i), KeyInventLineAnalyticSetUnknown, int64(id),
		fmt.Sprintf("line %d: unknown analytic set %d", i, id))
}

// InventCurrencyUnknown создает нарушение "валюты журнала нет в справочнике".
func InventCurrencyUnknown(id CurrencyID) Violation {
	return Violation{Field: FieldInventCurrency, Key: KeyInventCurrencyUnknown, Params: map[string]string{"id": string(id)},
		Message: fmt.Sprintf("unknown inventory journal currency %q", id)}
}

// InventLocationRequired создает нарушение "место хранения журнала не выбрано" (field - поле места хранения).
func InventLocationRequired(field string) Violation {
	return Violation{Field: field, Key: KeyInventLocationRequired, Message: "inventory journal location is required"}
}

// InventFieldUnused создает нарушение "поле не используется операцией и должно быть пустым".
func InventFieldUnused(field string) Violation {
	return Violation{Field: field, Key: KeyInventFieldUnused,
		Message: fmt.Sprintf("field %s is not used by the inventory operation and must be empty", field)}
}

// InventLocationUnknown создает нарушение "места хранения журнала нет в БД" (field - поле места хранения).
func InventLocationUnknown(field string, id LocationID) Violation {
	return idViolation(field, KeyInventLocationUnknown, int64(id), fmt.Sprintf("unknown location %d", id))
}

// InventAccountUnknown создает нарушение "счета журнала нет в БД" (field - путь поля счета).
func InventAccountUnknown(field string, id AccountID) Violation {
	return idViolation(field, KeyInventAccountUnknown, int64(id), fmt.Sprintf("unknown account %d", id))
}

// InventAccountInvalid создает нарушение "виртуальный или торговый счет в журнале не используется".
func InventAccountInvalid(field string, id AccountID) Violation {
	return idViolation(field, KeyInventAccountInvalid, int64(id), fmt.Sprintf("account %d is virtual or trading", id))
}

// InventItemUnknown создает нарушение "номенклатуры строки журнала нет в БД" (i - номер строки).
func InventItemUnknown(i int, id ItemID) Violation {
	return idViolation(LineItemField(i), KeyInventItemUnknown, int64(id), fmt.Sprintf("unknown item %d", id))
}

// InventItemService создает нарушение "услуга в строке журнала".
func InventItemService(i int, id ItemID) Violation {
	return idViolation(LineItemField(i), KeyInventItemService, int64(id),
		fmt.Sprintf("item %d is a service and cannot be used in an inventory journal", id))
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

// InventPairAccountRequired создает нарушение "парный счет не выбран" (field - поле парного счета).
func InventPairAccountRequired(field string) Violation {
	return Violation{Field: field, Key: KeyInventPairAccountRequired, Message: "inventory journal paired account is required"}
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

// InventAmountSumRequired создает нарушение "при второй валюте нужна сумма шапки".
func InventAmountSumRequired() Violation {
	return Violation{Field: FieldInventAmountSum, Key: KeyInventAmountSumRequired,
		Message: "amount_sum must be positive when the journal has a second currency"}
}

// InventAccountsSame создает нарушение "парный счет равен счету склада" (field - поле парного счета).
func InventAccountsSame(field string, id AccountID) Violation {
	return idViolation(field, KeyInventAccountsSame, int64(id), fmt.Sprintf("paired account %d in %s equals the location account", id, field))
}

// InventCurrenciesTooMany создает нарушение "в журнале больше двух валют" (field - поле парного счета).
func InventCurrenciesTooMany(field string, currencies []CurrencyID) Violation {
	list := JoinCurrencies(currencies)
	return Violation{Field: field, Key: KeyInventCurrenciesTooMany, Params: map[string]string{paramCurrencies: list},
		Message: fmt.Sprintf("inventory journal has more than two currencies %s", list)}
}

// InventLocationMismatch создает нарушение "второе место хранения корректировки не равно первому" (field - поле
// второго места хранения).
func InventLocationMismatch(field string) Violation {
	return Violation{Field: field, Key: KeyInventLocationMismatch,
		Message: fmt.Sprintf("field %s must be empty or equal to from_location_id", field)}
}

// InventLineSignMismatch создает нарушение "количество и сумма строки имеют противоположные знаки" (i - номер строки).
func InventLineSignMismatch(i int) Violation {
	return Violation{Field: LineAmountField(i), Key: KeyInventLineSignMismatch,
		Message: fmt.Sprintf("line %d quantity and amount must not have opposite signs", i)}
}

// InventPairCurrencyMismatch создает нарушение "парные счета корректировки в разных валютах" (field - поле одного из
// парных счетов).
func InventPairCurrencyMismatch(field string, currencies []CurrencyID) Violation {
	return Violation{Field: field, Key: KeyInventPairCurrencyMismatch, Params: map[string]string{paramCurrencies: currencyList(currencies)},
		Message: fmt.Sprintf("paired accounts have different currencies %s", currencyList(currencies))}
}

// InventAmountSumSign создает нарушение "знак amount_sum не равен знаку нетто-суммы строк корректировки".
func InventAmountSumSign() Violation {
	return Violation{Field: FieldInventAmountSum, Key: KeyInventAmountSumSign,
		Message: "amount_sum must have the same sign as the net amount of the lines"}
}

// InventTradingAccountMissing создает нарушение "у валюты нет торгового счета" (field - поле журнала, по
// счету которого определена валюта).
func InventTradingAccountMissing(field string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyInventTradingAccountMissing, Params: map[string]string{paramExchangeCurrency: string(currency)},
		Message: fmt.Sprintf("currency %s has no trading account", currency)}
}
