package ledger

import (
	"fmt"
	"math/big"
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

// isWriteoff сообщает, что тип - списание: проводки зеркальны поступлению (дебет парного счета, кредит строк).
func (o InventOperationID) isWriteoff() bool { return o == InventWriteoffOperation }

// isTransfer сообщает, что тип - перемещение: два места хранения и два счета (источник и получатель), контрагента нет.
func (o InventOperationID) isTransfer() bool { return o == InventTransferOperation }

// isCorrection сообщает, что тип - корректировка: один склад, две пары счетов (парный счет излишков и парный счет
// недостач), собственный счет остатка у каждой строки, количества и суммы строк со знаком.
func (o InventOperationID) isCorrection() bool { return o == InventCorrectionOperation }

// IsCorrection сообщает, что тип - корректировка остатков.
func (o InventOperationID) IsCorrection() bool { return o.isCorrection() }

// stockInFrom сообщает, что место хранения операции лежит в from_location_id: у списания, перемещения (источник) и
// корректировки; у поступления - в to_location_id.
func (o InventOperationID) stockInFrom() bool { return o.pairInTo() || o.isCorrection() }

// HasPairDefault сообщает, что парный счет операции подставляется по умолчанию от контрагента (поступление и
// списание); у корректировки парные счета выбирает пользователь.
func (o InventOperationID) HasPairDefault() bool { return !o.isTransfer() && !o.isCorrection() }

// pairInTo сообщает, что парный счет операции лежит в to_account_id, а счет остатка "N/O" - в from_account_id
// (списание и перемещение: у перемещения "парный" счет - счет получателя, а "N/O" - счет источника, который
// действует для всех строк). У поступления наоборот.
func (o InventOperationID) pairInTo() bool { return o.isWriteoff() || o.isTransfer() }

// HasCounterparty сообщает, что операция допускает контрагента (у перемещения его нет).
func (o InventOperationID) HasCounterparty() bool { return !o.isTransfer() }

// StockLocationField возвращает поле шапки с местом хранения: у списания, перемещения (место источника) и
// корректировки - from_location_id, иначе (поступление) - to_location_id.
func (o InventOperationID) StockLocationField() string {
	if o.stockInFrom() {
		return FieldInventFromLocation
	}
	return FieldInventToLocation
}

// UnusedLocationField возвращает поле шапки с местом хранения, которое операцией не используется (должно быть
// пусто); пусто у перемещения - оба места используются, у корректировки to_location_id пуст либо равен
// from_location_id (проверяется отдельно, см. InventLocationMismatch).
func (o InventOperationID) UnusedLocationField() string {
	switch {
	case o.isTransfer(), o.isCorrection():
		return ""
	case o.isWriteoff():
		return FieldInventToLocation
	}
	return FieldInventFromLocation
}

// PairAccountField возвращает поле шапки с парным (балансирующим) счетом: у списания - to_account_id (дебет), у
// перемещения - to_account_id (счет получателя, дебет), иначе (поступление) - from_account_id (кредит).
func (o InventOperationID) PairAccountField() string {
	if o.pairInTo() {
		return FieldInventToAccount
	}
	return FieldInventFromAccount
}

// OverrideAccountField возвращает поле шапки со счетом остатка "N/O" (переопределяет счет строк): у списания -
// from_account_id, у перемещения - from_account_id (счет источника, обязателен), иначе (поступление) - to_account_id.
func (o InventOperationID) OverrideAccountField() string {
	if o.pairInTo() {
		return FieldInventFromAccount
	}
	return FieldInventToAccount
}

// PairOverride разделяет счета шапки from и to на парный счет и счет остатка "N/O" (см. PairAccountField). У
// корректировки "N/O" нет, а парный счет - любой из двух заданных (их валюты совпадают; первым берется from).
func (o InventOperationID) PairOverride(from, to InventAccount) (pair, override InventAccount) {
	if o.isCorrection() {
		if from.ID != 0 {
			return from, InventAccount{}
		}
		return to, InventAccount{}
	}
	if o.pairInTo() {
		return to, from
	}
	return from, to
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
// LineQtyField, LineAmountField, LineAccountField), i - номер строки в отправленном списке.
const (
	FieldInventID           = "id"
	FieldInventDateTime     = "date_time"
	FieldInventOperation    = "operation_id"
	FieldInventCounterparty = "counterparty_id"
	FieldInventFromLocation = "from_location_id"
	FieldInventToLocation   = "to_location_id"
	FieldInventFromAccount  = "from_account_id"
	FieldInventToAccount    = "to_account_id"
	FieldInventAmountSum    = "amount_sum"
	FieldInventLines        = "lines"

	KeyInventDateInvalid         = "error.invent_date_invalid"
	KeyInventOperationUnknown    = "error.invent_operation_unknown"
	KeyInventCounterpartyUnknown = "error.invent_counterparty_unknown"
	KeyInventLocationRequired    = "error.invent_location_required"
	KeyInventLocationUnknown     = "error.invent_location_unknown"
	KeyInventFieldUnused         = "error.invent_field_unused"
	KeyInventAccountUnknown      = "error.invent_account_unknown"
	KeyInventAccountInvalid      = "error.invent_account_invalid"
	KeyInventItemUnknown         = "error.invent_item_unknown"
	KeyInventItemService         = "error.invent_item_service"
	KeyInventPosted              = "error.invent_posted"
	KeyInventAlreadyPosted       = "error.invent_already_posted"
	KeyInventNotPosted           = "error.invent_not_posted"
	KeyInventLinesRequired       = "error.invent_lines_required"
	// KeyInventPairAccountRequired - парный счет не выбран (ключ сохранен от прежнего "счета шапки").
	KeyInventPairAccountRequired = "error.invent_header_account_required"
	KeyInventLineAccountRequired = "error.invent_line_account_required"
	KeyInventQtyInvalid          = "error.invent_qty_invalid"
	KeyInventAmountInvalid       = "error.invent_amount_invalid"
	KeyInventLinesCurrencyMixed  = "error.invent_lines_currency_mixed"
	KeyInventAmountSumRequired   = "error.invent_amount_sum_required"
	KeyInventAccountsSame        = "error.invent_accounts_same"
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
	suffixItem         = "item_id"
	suffixQty          = "qty"
	suffixLocation     = "location_id"
	suffixCounterparty = "counterparty_id"
	suffixAmount       = "amount"
	paramCurrencies    = "currencies"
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

// InventJournal - складской журнал со строками по порядку ввода (id). Поля From*/To* зависят от операции (см.
// InventOperationID.PairOverride и др.): поступление - ToLocation (склад), FromAccount (парный счет), ToAccount (N/O);
// списание - FromLocation (склад), FromAccount (N/O), ToAccount (парный счет); перемещение - FromLocation и
// FromAccount (источник), ToLocation и ToAccount (получатель), контрагента и счетов строк нет; неиспользуемые поля
// пусты.
// "N/O" - необязательный счет остатка: пусто - игнорируется, значение - действующий счет всех строк при разноске
// (счет самой строки не меняется).
type InventJournal struct {
	ID        InventJournalID
	DateTime  int64
	Note      string
	Operation InventOperation
	// Counterparty - контрагент журнала; нулевой ID - не задан.
	Counterparty CounterpartyRef
	// FromLocation и ToLocation - места хранения источника и получателя (у поступления и списания используется одно).
	FromLocation, ToLocation LocationRef
	// FromAccount и ToAccount - счета источника и получателя вместе с валютой.
	FromAccount, ToAccount InventAccount
	// AmountSum - сумма в минимальных единицах валюты парного счета (у перемещения - счета получателя).
	AmountSum Amount
	// BatchID - операция главной книги, созданная разноской; 0 - журнал не разнесен.
	BatchID BatchID
	// Posted - журнал разнесен (BatchID != 0).
	Posted bool
	Lines  []InventLine
}

// StockLocation возвращает место хранения журнала: у списания, перемещения (источник) и корректировки - FromLocation,
// у поступления - ToLocation.
func (j InventJournal) StockLocation() LocationRef {
	if j.Operation.ID.stockInFrom() {
		return j.FromLocation
	}
	return j.ToLocation
}

// PairAccount возвращает парный (балансирующий) счет журнала: у поступления - FromAccount, у списания - ToAccount.
func (j InventJournal) PairAccount() InventAccount {
	pair, _ := j.Operation.ID.PairOverride(j.FromAccount, j.ToAccount)
	return pair
}

// OverrideAccount возвращает счет остатка "N/O": у поступления - ToAccount, у списания - FromAccount; нулевой ID -
// не задан (действуют счета строк).
func (j InventJournal) OverrideAccount() InventAccount {
	_, override := j.Operation.ID.PairOverride(j.FromAccount, j.ToAccount)
	return override
}

// EffectiveLines возвращает копию строк с действующими счетами: счет "N/O" шапки, если он задан, иначе счет самой
// строки (у перемещения - всегда счет источника). Валюта действующего счета строки - валюта этого счета.
func (j InventJournal) EffectiveLines() []InventLine {
	lines := slices.Clone(j.Lines)
	if override := j.OverrideAccount(); override.ID != 0 {
		for i := range lines {
			lines[i].Account = override
		}
	}
	return lines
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

// InventLineInput - значения строки при сохранении; AccountID = 0 - подставить счет по умолчанию от группы.
type InventLineInput struct {
	ItemID    ItemID
	Qty       Quantity
	Amount    Amount
	AccountID AccountID
}

// InventInput - значения журнала при создании и изменении; строки заменяют прежние целиком. Нулевой DateTime
// заменяется текущим моментом, пустой OperationID - "income"; CounterpartyID = 0 - без контрагента. Значения From*/To*
// зависят от операции (см. InventJournal); неиспользуемое место хранения должно быть 0. Пустой парный счет (0)
// подставляется по умолчанию от контрагента (для поступления - счет источника поступлений, для списания - счет
// списания). У перемещения контрагента нет, оба места хранения и оба счета обязательны, счета строк
// (InventLineInput.AccountID) игнорируются (в БД - NULL), действующий счет всех строк - счет источника.
type InventInput struct {
	DateTime       int64
	Note           string
	OperationID    InventOperationID
	CounterpartyID CounterpartyID
	// FromLocationID и ToLocationID - места хранения источника и получателя.
	FromLocationID, ToLocationID LocationID
	// FromAccountID и ToAccountID - счета источника и получателя; валюты определяются счетами.
	FromAccountID, ToAccountID AccountID
	// AmountSum учитывается только при разных валютах парного счета и действующих счетов строк (иначе вычисляется);
	// у перемещения - в валюте счета получателя, учитывается при разных валютах источника и получателя.
	AmountSum Amount
	Lines     []InventLineInput
}

// StockLocationID возвращает место хранения журнала: у списания, перемещения (источник) и корректировки -
// FromLocationID, у поступления - ToLocationID.
func (in InventInput) StockLocationID() LocationID {
	if in.OperationID.stockInFrom() {
		return in.FromLocationID
	}
	return in.ToLocationID
}

// unusedLocationID возвращает место хранения, которое операция не использует (у перемещения и корректировки - 0:
// у перемещения используются оба, у корректировки второе проверяется отдельно).
func (in InventInput) unusedLocationID() LocationID {
	switch {
	case in.OperationID.isTransfer(), in.OperationID.isCorrection():
		return 0
	case in.OperationID.isWriteoff():
		return in.ToLocationID
	}
	return in.FromLocationID
}

// PairAccountID возвращает парный счет: у поступления - FromAccountID, у списания и перемещения (счет получателя) -
// ToAccountID.
func (in InventInput) PairAccountID() AccountID {
	if in.OperationID.pairInTo() {
		return in.ToAccountID
	}
	return in.FromAccountID
}

// OverrideAccountID возвращает счет остатка "N/O": у поступления - ToAccountID, у списания и перемещения (счет
// источника) - FromAccountID, у корректировки "N/O" нет (0).
func (in InventInput) OverrideAccountID() AccountID {
	if in.OperationID.isCorrection() {
		return 0
	}
	if in.OperationID.pairInTo() {
		return in.FromAccountID
	}
	return in.ToAccountID
}

// InventItemDefault - счет по умолчанию для номенклатуры; нулевой ID счета - не задан.
type InventItemDefault struct {
	Item    ItemID
	Account InventAccount
}

// InventDefaults - счета по умолчанию для ввода журнала.
type InventDefaults struct {
	// PairAccount - действующий счет источника поступлений (для списания - счета списания) контрагента; нулевой
	// ID - не задан.
	PairAccount InventAccount
	// Items - по одному элементу на каждую запрошенную номенклатуру, в порядке запроса.
	Items []InventItemDefault
}

// InventInputViolations проверяет значения журнала, не требующие БД: дату, место хранения (обязательно используемое
// операцией, неиспользуемое пусто), количества и суммы (то, что иначе отклонили бы ограничения БД). Существование
// справочников и пригодность счетов проверяет слой БД.
func InventInputViolations(in InventInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, InventDateInvalid(in.DateTime))
	}
	switch {
	case in.OperationID.isTransfer():
		vs = append(vs, inventTransferInputViolations(in)...)
	case in.OperationID.isCorrection():
		vs = append(vs, inventCorrectionInputViolations(in)...)
	default:
		if in.StockLocationID() == 0 {
			vs = append(vs, InventLocationRequired(in.OperationID.StockLocationField()))
		}
		if in.unusedLocationID() != 0 {
			vs = append(vs, InventFieldUnused(in.OperationID.UnusedLocationField()))
		}
	}
	if in.AmountSum < 0 && in.OperationID.SignMode() != InventSignSigned {
		vs = append(vs, InventAmountInvalid(FieldInventAmountSum, in.AmountSum))
	}
	for i, l := range in.Lines {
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

// inventTransferInputViolations проверяет шапку перемещения: оба места хранения и оба счета обязательны, контрагента
// нет.
func inventTransferInputViolations(in InventInput) []Violation {
	var vs []Violation
	if in.FromLocationID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventFromLocation))
	}
	if in.ToLocationID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventToLocation))
	}
	if in.FromAccountID == 0 {
		vs = append(vs, InventPairAccountRequired(FieldInventFromAccount))
	}
	if in.ToAccountID == 0 {
		vs = append(vs, InventPairAccountRequired(FieldInventToAccount))
	}
	if in.CounterpartyID != 0 {
		vs = append(vs, InventFieldUnused(FieldInventCounterparty))
	}
	return vs
}

// InventTransferAmountSumViolations проверяет сумму шапки перемещения при сохранении и разноске: при разных валютах
// источника from и получателя to сумма amount_sum (в валюте получателя) обязательна и положительна, если сумма строк
// linesSum (в валюте источника) положительна (при нулевой сумме строк допустим и нуль). Счета не заданы - без
// нарушений (их обязательность проверяется отдельно).
func InventTransferAmountSumViolations(from, to InventAccount, linesSum, amountSum Amount) []Violation {
	if from.ID == 0 || to.ID == 0 || from.Currency.ID == to.Currency.ID {
		return nil
	}
	if amountSum <= 0 && linesSum > 0 {
		return []Violation{InventAmountSumRequired()}
	}
	return nil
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

// InventAmountSum возвращает значение amount_sum, которое сохраняется вместе с журналом: при одной валюте парного
// счета и действующих счетов строк lines (см. InventJournal.EffectiveLines) - сумма amount строк (введенное значение
// не учитывается), иначе - введенное.
func InventAmountSum(pair InventAccount, lines []InventLine, input Amount) (Amount, error) {
	cur, ok := InventLinesCurrency(lines)
	if !ok || pair.ID == 0 || pair.Currency.ID != cur {
		return input, nil
	}
	return InventLinesSum(lines)
}

// InventPostPlan - итог проверки разноски: из чего строятся проводки операции главной книги.
type InventPostPlan struct {
	// SameCurrency - валюты парного счета и действующих счетов строк совпадают (торговых проводок нет).
	SameCurrency bool
	// PairCurrency и LinesCurrency - валюты парного счета и действующих счетов строк.
	PairCurrency, LinesCurrency CurrencyID
	// LinesSum - сумма amount строк (в валюте строк).
	LinesSum Amount
	// AmountSum - сумма шапки (в валюте парного счета): сумма строк при одной валюте, иначе сохраненное значение
	// журнала.
	AmountSum Amount
	// PairField и LinesField - поля журнала, по которым определены валюты парного счета и счетов строк (для
	// нарушений): парный счет; "lines" либо поле счета "N/O", если он задан.
	PairField, LinesField string
	// HasSurplus и HasShortage - у корректировки есть действующие строки излишка и недостачи (для каждого направления
	// создается своя парная проводка).
	HasSurplus, HasShortage bool
	// PairSurplus и PairShortage - суммы парных проводок корректировки (излишки: кредит from_account, недостачи:
	// дебет to_account) в валюте парных счетов, неотрицательные; PairSurplus - PairShortage = AmountSum.
	PairSurplus, PairShortage Amount
}

// InventPostViolations проверяет журнал перед разноской: строки есть, парный счет и действующие счета строк
// выбраны (счет строки нужен, только если счет "N/O" шапки не задан), количества положительны, суммы строк
// положительны (у списания - неотрицательны, но их сумма положительна: иначе проводку парного счета не создать),
// действующие счета строк в одной валюте, при разных валютах задан amount_sum, при одной валюте парный счет не равен
// действующему счету строки. Возвращает план проводок и все найденные нарушения.
func InventPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	switch {
	case j.Operation.ID.isTransfer():
		return inventTransferPostViolations(j)
	case j.Operation.ID.isCorrection():
		return inventCorrectionPostViolations(j)
	}
	return inventPairPostViolations(j)
}

// inventPairPostViolations проверяет перед разноской журнал с парным счетом (поступление и списание).
func inventPairPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	op := j.Operation.ID
	pair, override := j.PairAccount(), j.OverrideAccount()
	lines := j.EffectiveLines()
	if len(lines) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	if pair.ID == 0 {
		vs = append(vs, InventPairAccountRequired(op.PairAccountField()))
	}
	sum, lineVs := inventLineViolations(lines, true)
	vs = append(vs, lineVs...)
	plan := InventPostPlan{PairCurrency: pair.Currency.ID, LinesSum: sum, AmountSum: j.AmountSum,
		PairField: op.PairAccountField(), LinesField: FieldInventLines}
	if override.ID != 0 {
		plan.LinesField = op.OverrideAccountField()
	}
	var currencies []CurrencyID
	for _, l := range lines {
		if l.Account.ID != 0 && !slices.Contains(currencies, l.Account.Currency.ID) {
			currencies = append(currencies, l.Account.Currency.ID)
		}
	}
	slices.Sort(currencies)
	switch {
	case len(currencies) > 1:
		return plan, append(vs, InventLinesCurrencyMixed(currencies))
	case len(currencies) == 0 || pair.ID == 0:
		return plan, vs
	}
	plan.LinesCurrency = currencies[0]
	if plan.PairCurrency != plan.LinesCurrency {
		if j.AmountSum <= 0 {
			vs = append(vs, InventAmountSumRequired())
		}
		return plan, vs
	}
	plan.SameCurrency, plan.AmountSum = true, sum
	switch {
	case override.ID != 0:
		if override.ID == pair.ID {
			vs = append(vs, InventAccountsSameField(op.OverrideAccountField(), pair.ID))
		}
	default:
		for i, l := range lines {
			if l.Account.ID == pair.ID {
				vs = append(vs, InventAccountsSame(i, l.Account.ID))
			}
		}
	}
	return plan, vs
}

// inventTransferPostViolations проверяет перемещение перед разноской: строки есть, оба места хранения и оба счета
// выбраны, количества положительны, суммы строк неотрицательны (нули допустимы), при разных валютах источника и
// получателя задан amount_sum. План: PairCurrency - валюта получателя, LinesCurrency - валюта источника (в ней
// суммы строк), PairField - to_account_id, LinesField - from_account_id; при одной валюте AmountSum - сумма строк.
func inventTransferPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	from, to := j.FromAccount, j.ToAccount
	if len(j.Lines) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	if j.FromLocation.ID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventFromLocation))
	}
	if j.ToLocation.ID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventToLocation))
	}
	if from.ID == 0 {
		vs = append(vs, InventPairAccountRequired(FieldInventFromAccount))
	}
	if to.ID == 0 {
		vs = append(vs, InventPairAccountRequired(FieldInventToAccount))
	}
	sum, lineVs := inventLineViolations(j.Lines, false)
	vs = append(vs, lineVs...)
	plan := InventPostPlan{PairCurrency: to.Currency.ID, LinesCurrency: from.Currency.ID, LinesSum: sum, AmountSum: j.AmountSum,
		PairField: FieldInventToAccount, LinesField: FieldInventFromAccount}
	if from.ID == 0 || to.ID == 0 {
		return plan, vs
	}
	if plan.PairCurrency != plan.LinesCurrency {
		return plan, append(vs, InventTransferAmountSumViolations(from, to, sum, j.AmountSum)...)
	}
	plan.SameCurrency, plan.AmountSum = true, sum
	return plan, vs
}

// inventLineViolations проверяет каждую строку журнала (счет выбран - если needAccount, количество положительно, сумма
// неотрицательна; ноль допустим) и возвращает сумму amount строк, которые можно сложить.
func inventLineViolations(lines []InventLine, needAccount bool) (sum Amount, vs []Violation) {
	for i, l := range lines {
		if needAccount && l.Account.ID == 0 {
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

// Номера проводок разнесенного журнала (см. InventLines): 0 - проводка парного счета, 1..n - проводки строк журнала
// (проводка 1+i - строка i), затем при разных валютах пара торговых проводок.
const inventLineHeader = 0

// InventLines строит проводки операции главной книги для разноски журнала. Поступление: кредит парного счета на
// AmountSum с контрагентом журнала, на каждую строку дебет ее действующего счета (счет "N/O" шапки, если задан, иначе
// счет строки) на amount с номенклатурой, местом хранения и количеством, а при разных валютах - еще дебет торгового
// счета валюты парного счета на AmountSum и кредит торгового счета валюты строк на сумму строк. Списание зеркально:
// дебет парного счета на AmountSum с контрагентом, на каждую строку кредит ее действующего счета на amount с
// номенклатурой, местом хранения и отрицательным количеством, а при разных валютах - кредит торгового счета валюты
// парного счета и дебет торгового счета валюты строк. pairTrading и linesTrading - торговые счета этих валют (нужны
// только при разных валютах). Проводки перемещения - см. inventTransferLines.
func InventLines(j InventJournal, p InventPostPlan, pairTrading, linesTrading AccountID) []BatchLineInput {
	switch {
	case j.Operation.ID.isTransfer():
		return inventTransferLines(j, p, pairTrading, linesTrading)
	case j.Operation.ID.isCorrection():
		return inventCorrectionLines(j, p, pairTrading, linesTrading)
	}
	sign := Amount(1) // знак проводок строк: поступление - дебет (+), списание - кредит (-)
	if j.Operation.ID.isWriteoff() {
		sign = -1
	}
	lines := make([]BatchLineInput, 0, len(j.Lines)+3)
	lines = append(lines, BatchLineInput{AccountID: j.PairAccount().ID, Amount: -sign * p.AmountSum, CounterpartyID: j.Counterparty.ID})
	loc := j.StockLocation().ID
	for _, l := range j.EffectiveLines() {
		lines = append(lines, BatchLineInput{AccountID: l.Account.ID, Amount: sign * l.Amount, ItemID: l.Item.ID,
			LocationID: loc, Qty: Quantity(sign) * l.Qty})
	}
	if !p.SameCurrency {
		lines = append(lines, BatchLineInput{AccountID: pairTrading, Amount: sign * p.AmountSum},
			BatchLineInput{AccountID: linesTrading, Amount: -sign * p.LinesSum})
	}
	return lines
}

// InventTransferDestAmounts распределяет сумму получателя destSum (в валюте получателя) по строкам перемещения
// пропорционально их суммам в валюте источника: строка i, кроме последней, получает floor(destSum * amount_i / srcSum),
// остаток округления (в том числе при нулевой srcSum - вся сумма) достается последней строке. Сумма результата равна
// destSum; srcSum - сумма amount строк.
func InventTransferDestAmounts(lines []InventLine, srcSum, destSum Amount) []Amount {
	res := make([]Amount, len(lines))
	if len(lines) == 0 {
		return res
	}
	last := len(lines) - 1
	rest := destSum
	if srcSum > 0 {
		for i := range last {
			part := new(big.Int).Mul(big.NewInt(int64(destSum)), big.NewInt(int64(lines[i].Amount)))
			part.Quo(part, big.NewInt(int64(srcSum)))
			res[i] = Amount(part.Int64()) // не больше destSum: помещается в int64
			rest -= res[i]
		}
	}
	res[last] = rest
	return res
}

// inventTransferLines строит проводки перемещения: по каждой строке кредит счета источника на -amount с номенклатурой,
// местом хранения источника и количеством -qty, затем по каждой строке дебет счета получателя на долю суммы получателя
// (см. InventTransferDestAmounts) с номенклатурой, местом хранения получателя и количеством +qty; при разных валютах -
// дебет торгового счета валюты источника на сумму строк и кредит торгового счета валюты получателя на amount_sum.
// Номера проводок: 0..n-1 - источник (строка i), n..2n-1 - получатель (строка i), 2n и 2n+1 - торговые проводки.
// pairTrading - торговый счет валюты получателя, linesTrading - валюты источника (см. InventPostPlan).
func inventTransferLines(j InventJournal, p InventPostPlan, pairTrading, linesTrading AccountID) []BatchLineInput {
	lines := make([]BatchLineInput, 0, 2*len(j.Lines)+2)
	for _, l := range j.Lines {
		lines = append(lines, BatchLineInput{AccountID: j.FromAccount.ID, Amount: -l.Amount, ItemID: l.Item.ID,
			LocationID: j.FromLocation.ID, Qty: -l.Qty})
	}
	dest := InventTransferDestAmounts(j.Lines, p.LinesSum, p.AmountSum)
	for i, l := range j.Lines {
		lines = append(lines, BatchLineInput{AccountID: j.ToAccount.ID, Amount: dest[i], ItemID: l.Item.ID,
			LocationID: j.ToLocation.ID, Qty: l.Qty})
	}
	if !p.SameCurrency {
		lines = append(lines, BatchLineInput{AccountID: linesTrading, Amount: p.LinesSum},
			BatchLineInput{AccountID: pairTrading, Amount: -p.AmountSum})
	}
	return lines
}

// inventTransferFieldOf возвращает поле перемещения для нарушения проводки с номером k и путем-суффиксом suffix (см.
// inventTransferLines): проводки источника и получателя - поле счета или места хранения источника либо получателя,
// номенклатура и количество - поля самой строки журнала; торговые проводки - счет источника и получателя.
func inventTransferFieldOf(k, n int, suffix string) string {
	switch {
	case n == 0:
		return ""
	case k == 2*n:
		return FieldInventFromAccount
	case k == 2*n+1:
		return FieldInventToAccount
	case k < 0 || k > 2*n+1:
		return ""
	}
	i := k % n
	account, location := FieldInventFromAccount, FieldInventFromLocation
	if k >= n {
		account, location = FieldInventToAccount, FieldInventToLocation
	}
	switch suffix {
	case suffixItem:
		return LineItemField(i)
	case suffixQty:
		return LineQtyField(i)
	case suffixLocation:
		return location
	}
	return account
}

// InventFieldOf возвращает поле журнала, которое нужно исправить при нарушении проведения v его операции (по
// пути поля проводки "lines[k].xxx", k - номер из InventLines). Нарушение контрагента проводки парного счета
// относится к контрагенту журнала, остальные - к парному счету; проводка строки i - к счету строки i (при заданном
// счете "N/O" шапки - к нему); торговые проводки - к парному счету и к строкам (или счету "N/O"). Пусто, если поле
// неизвестно.
func InventFieldOf(v Violation, j InventJournal) string {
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
	n, op := len(j.Lines), j.Operation.ID
	switch {
	case op.isTransfer():
		return inventTransferFieldOf(k, n, suffix)
	case op.isCorrection():
		return inventCorrectionFieldOf(k, suffix, j)
	}
	linesField := func(i int) string {
		if j.OverrideAccount().ID != 0 {
			return op.OverrideAccountField()
		}
		if i < 0 {
			return FieldInventLines
		}
		return LineAccountField(i)
	}
	switch {
	case k == inventLineHeader && suffix == suffixCounterparty:
		return FieldInventCounterparty
	case k == inventLineHeader, k == n+1:
		return op.PairAccountField()
	case k >= 1 && k <= n:
		return linesField(k - 1)
	case k == n+2:
		return linesField(-1)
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
	return Violation{Field: field, Key: KeyInventLocationUnknown, Params: inventIDParams(int64(id)),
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

// InventPairAccountRequired создает нарушение "парный счет не выбран" (field - поле парного счета).
func InventPairAccountRequired(field string) Violation {
	return Violation{Field: field, Key: KeyInventPairAccountRequired, Message: "inventory journal paired account is required"}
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
		Params:  map[string]string{paramCurrencies: currencyList(currencies)},
		Message: fmt.Sprintf("line accounts have different currencies %s", currencyList(currencies))}
}

// InventAmountSumRequired создает нарушение "при разных валютах нужна сумма шапки".
func InventAmountSumRequired() Violation {
	return Violation{Field: FieldInventAmountSum, Key: KeyInventAmountSumRequired,
		Message: "amount_sum must be positive when paired account and line currencies differ"}
}

// InventAccountsSame создает нарушение "парный счет равен счету строки при одной валюте" (i - номер строки).
func InventAccountsSame(i int, id AccountID) Violation {
	return Violation{Field: LineAccountField(i), Key: KeyInventAccountsSame, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("paired account %d equals the account of line %d", id, i)}
}

// InventAccountsSameField создает нарушение "парный счет равен счету "N/O" шапки при одной валюте" (field - поле
// счета "N/O").
func InventAccountsSameField(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyInventAccountsSame, Params: inventIDParams(int64(id)),
		Message: fmt.Sprintf("paired account %d equals the line account override in %s", id, field)}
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
