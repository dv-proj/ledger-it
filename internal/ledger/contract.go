package ledger

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Пути полей и ключи переводов нарушений договоров. Пути строк выплаты - "lines[i].xxx" (LineSalaryAccountField,
// LineAccountField, LineAmountField), i - номер строки в отправленном списке.
const (
	FieldContractID           = "id"
	FieldContractCounterparty = "counterparty_id"
	FieldContractKind         = "kind_id"
	FieldContractCurrency     = "currency_id"
	FieldContractDateStart    = "date_start"
	FieldContractDateEnd      = "date_end"
	FieldContractDateTime     = "date_time"
	FieldContractOperation    = FieldBatchOperationID
	FieldContractAccount      = "account_id"
	FieldContractLines        = "lines"

	KeyContractDateInvalid              = "error.contract_date_invalid"
	KeyContractDatesOrder               = "error.contract_dates_order"
	KeyContractCounterpartyRequired     = "error.contract_counterparty_required"
	KeyContractCounterpartyUnknown      = "error.contract_counterparty_unknown"
	KeyContractKindRequired             = "error.contract_kind_required"
	KeyContractKindUnknown              = "error.contract_kind_unknown"
	KeyContractCurrencyRequired         = "error.contract_currency_required"
	KeyContractCurrencyUnknown          = "error.contract_currency_unknown"
	KeyContractHasOperations            = "error.contract_has_operations"
	KeyContractNotDraft                 = "error.contract_not_draft"
	KeyContractNotOpen                  = "error.contract_not_open"
	KeyContractNotClosed                = "error.contract_not_closed"
	KeyContractClosed                   = "error.contract_closed"
	KeyContractHasPostedOperations      = "error.contract_has_posted_operations"
	KeyContractNotStateOperation        = "error.contract_not_state_operation"
	KeyContractOperationUnsupported     = "error.contract_operation_unsupported"
	KeyContractNotPayout                = "error.contract_not_payout"
	KeyContractAccountRequired          = "error.contract_account_required"
	KeyContractAccountUnknown           = "error.contract_account_unknown"
	KeyContractAccountInvalid           = "error.contract_account_invalid"
	KeyContractAccountCurrency          = "error.contract_account_currency_mismatch"
	KeyContractLineAccountRequired      = "error.contract_line_account_required"
	KeyContractLineSalaryRequired       = "error.contract_line_salary_account_required"
	KeyContractLineSalaryUnknown        = "error.contract_line_salary_account_unknown"
	KeyContractLineAmountInvalid        = "error.contract_line_amount_invalid"
	KeyContractLineCounterpartyUnknown  = "error.contract_line_counterparty_unknown"
	KeyContractLinesRequired            = "error.contract_lines_required"
	KeyContractAccrualRequired          = "error.contract_accrual_required"
	KeyContractNetNotPositive           = "error.contract_net_not_positive"
	KeyContractPosted                   = "error.contract_posted"
	KeyContractAlreadyPosted            = "error.contract_already_posted"
	KeyContractNotPosted                = "error.contract_not_posted"
	KeyContractNoLedgerOperation        = "error.contract_no_ledger_operation"
	KeySalaryAccountNameRequired        = "error.contract_salary_account_name_required"
	KeySalaryAccountNameDuplicate       = "error.contract_salary_account_name_duplicate"
	KeySalaryAccountAccountRequired     = "error.contract_salary_account_account_required"
	KeySalaryAccountAccountUnknown      = "error.contract_salary_account_account_unknown"
	KeySalaryAccountAccountInvalid      = "error.contract_salary_account_account_invalid"
	KeySalaryAccountDirectionInvalid    = "error.contract_salary_account_direction_invalid"
	KeySalaryAccountCounterpartyUnknown = "error.contract_salary_account_counterparty_unknown"
	KeySalaryAccountInUse               = "error.contract_salary_account_in_use"

	FieldSalaryAccountID           = "id"
	FieldSalaryAccountName         = "name"
	FieldSalaryAccountAccount      = "account_id"
	FieldSalaryAccountDirection    = "direction"
	FieldSalaryAccountCounterparty = "counterparty_id"

	// ParamContractField - параметр нарушения разноски: поле выплаты, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamContractField = "contract_field"

	paramAccountCurrency  = "account_currency"
	paramContractCurrency = "contract_currency"
)

// ContractKindID - вид договора (contract_kind.id).
type ContractKindID string

// Виды договоров.
const (
	// ContractKindWork - вид «Работа» (зарплата).
	ContractKindWork ContractKindID = "work"
	// ContractKindDeposit - вид «Вклад».
	ContractKindDeposit ContractKindID = "deposit"
	// ContractKindLoan - вид «Кредит».
	ContractKindLoan ContractKindID = "loan"
	// ContractKindVendor - вид «С поставщиком».
	ContractKindVendor ContractKindID = "vendor"
)

// ContractKinds возвращает виды договоров в порядке показа.
func ContractKinds() []ContractKindID {
	return []ContractKindID{ContractKindWork, ContractKindDeposit, ContractKindLoan, ContractKindVendor}
}

// NameKey возвращает ключ перевода названия вида договора.
func (k ContractKindID) NameKey() string { return "contract_kind." + string(k) }

// Operations возвращает операции, допустимые для вида договора, в порядке показа. Список отражает строки
// contract_kind_operation (их совпадение проверяет тест); тип операции главной книги берется только из таблицы.
func (k ContractKindID) Operations() []ContractOperationID {
	switch k {
	case ContractKindWork:
		return []ContractOperationID{ContractOpOpen, ContractOpClose, ContractOpAmend, ContractOpPayout}
	case ContractKindDeposit:
		return []ContractOperationID{ContractOpOpen, ContractOpClose, ContractOpAmend, ContractOpTopup, ContractOpWithdraw,
			ContractOpInterest, ContractOpOtherPayment}
	case ContractKindLoan:
		return []ContractOperationID{ContractOpOpen, ContractOpClose, ContractOpAmend, ContractOpDrawdown, ContractOpPayment,
			ContractOpOtherPayment}
	case ContractKindVendor:
		return []ContractOperationID{ContractOpOpen, ContractOpClose, ContractOpAmend, ContractOpDelivery, ContractOpPayment,
			ContractOpRefund, ContractOpOtherPayment}
	}
	return nil
}

// ContractLedgerLink - связь вида договора и его операции с типом операции главной книги, которым операция разносится.
// Строки contract_kind_operation.ledger_operation_id заполняются при создании БД (seedContractDictionaries); в коде
// разноски тип берется только из таблицы.
type ContractLedgerLink struct {
	Kind      ContractKindID
	Operation ContractOperationID
	Ledger    OperationID
}

// ContractLedgerLinks возвращает связи по умолчанию; у открытия, закрытия и изменения условий типа главной книги нет.
func ContractLedgerLinks() []ContractLedgerLink {
	return []ContractLedgerLink{
		{ContractKindWork, ContractOpPayout, ContractWorkPayout},
		{ContractKindDeposit, ContractOpTopup, ContractDepositTopup},
		{ContractKindDeposit, ContractOpWithdraw, ContractDepositWithdraw},
		{ContractKindDeposit, ContractOpInterest, ContractDepositInterest},
		{ContractKindDeposit, ContractOpOtherPayment, ContractOtherPayment},
		{ContractKindLoan, ContractOpDrawdown, ContractLoanDrawdown},
		{ContractKindLoan, ContractOpPayment, ContractLoanPayment},
		{ContractKindLoan, ContractOpOtherPayment, ContractOtherPayment},
		{ContractKindVendor, ContractOpDelivery, ContractVendorDelivery},
		{ContractKindVendor, ContractOpPayment, ContractVendorPayment},
		{ContractKindVendor, ContractOpRefund, ContractVendorRefund},
		{ContractKindVendor, ContractOpOtherPayment, ContractOtherPayment},
	}
}

// ContractStateID - состояние договора (contract_state.id).
type ContractStateID string

// Состояния договора.
const (
	// ContractDraft - черновик: договор еще не открыт, операций по нему нет.
	ContractDraft ContractStateID = "draft"
	// ContractOpen - договор открыт: по нему создаются и разносятся выплаты.
	ContractOpen ContractStateID = "open"
	// ContractClosed - договор закрыт.
	ContractClosed ContractStateID = "closed"
)

// ContractStates возвращает состояния договоров в порядке показа.
func ContractStates() []ContractStateID {
	return []ContractStateID{ContractDraft, ContractOpen, ContractClosed}
}

// NameKey возвращает ключ перевода названия состояния договора.
func (s ContractStateID) NameKey() string { return "contract_state." + string(s) }

// ContractOperationID - операция договора (contract_operation.id).
type ContractOperationID string

// Операции договора.
const (
	// ContractOpOpen - открыть договор (черновик -> открыт при проведении); шапка без строк и проводок.
	ContractOpOpen ContractOperationID = "open"
	// ContractOpClose - закрыть договор (открыт -> закрыт при проведении); шапка без строк и проводок.
	ContractOpClose ContractOperationID = "close"
	// ContractOpAmend - изменение условий договора (все виды): шапка без строк и проводок; проведение заменяет текущие
	// условия договора новыми значениями операции.
	ContractOpAmend ContractOperationID = "amend"
	// ContractOpPayout - выплата: шапка со строками, разносится в главную книгу.
	ContractOpPayout ContractOperationID = "payout"
	// ContractOpTopup - пополнение вклада: Дт счет вклада, Кт счет списания.
	ContractOpTopup ContractOperationID = "topup"
	// ContractOpWithdraw - частичное снятие с вклада: Дт счет зачисления, Кт счет вклада.
	ContractOpWithdraw ContractOperationID = "withdraw"
	// ContractOpInterest - начисление процентов по вкладу: Кт счет дохода по процентам.
	ContractOpInterest ContractOperationID = "interest"
	// ContractOpOtherPayment - прочий платеж по договору (комиссии, пени, штрафы): Дт счет расхода / Кт счет оплаты.
	ContractOpOtherPayment ContractOperationID = "other_payment"
	// ContractOpDrawdown - получение кредита: Дт счет оплаты / Кт счет кредита.
	ContractOpDrawdown ContractOperationID = "drawdown"
	// ContractOpPayment - платеж по кредиту: Дт счет кредита (тело) и Дт счет расходов на проценты (проценты) / Кт счет
	// оплаты (итог).
	ContractOpPayment ContractOperationID = "payment"
	// ContractOpDelivery - поставка по договору с поставщиком: оплата (Дт счет баланса / Кт счет оплаты) и строки ТМЦ
	// (приход на склад или в расход / Кт счет баланса).
	ContractOpDelivery ContractOperationID = "delivery"
	// ContractOpRefund - возврат средств от поставщика: Дт счет зачисления / Кт счет баланса.
	ContractOpRefund ContractOperationID = "refund"
)

// ContractOperations возвращает все операции договоров в порядке показа.
func ContractOperations() []ContractOperationID {
	return []ContractOperationID{ContractOpOpen, ContractOpClose, ContractOpAmend, ContractOpPayout, ContractOpTopup,
		ContractOpWithdraw, ContractOpInterest, ContractOpOtherPayment, ContractOpDrawdown, ContractOpPayment, ContractOpDelivery,
		ContractOpRefund}
}

// IsHeaderOnly сообщает, что операция - шапка без строк, счета и проводок главной книги (открытие, закрытие, изменение
// условий).
func (o ContractOperationID) IsHeaderOnly() bool {
	return o.IsStateOperation() || o == ContractOpAmend
}

// Plannable сообщает, что операцию можно планировать правилами напоминаний и создавать ее черновики (операции со
// строками).
func (o ContractOperationID) Plannable() bool { return o != "" && !o.IsHeaderOnly() }

// HasAmount сообщает, что строки операции строит код по ее сумме (операции вклада и кредита, прочий платеж, платеж,
// возврат и оплата поставки договора с поставщиком): ContractBatch.Amount - сумма дебетовых строк (у платежа по кредиту
// - итог: тело и проценты, у поставки - сумма оплаты).
func (o ContractOperationID) HasAmount() bool {
	return o.IsDepositOperation() || o.IsLoanOperation() || o == ContractOpOtherPayment || o == ContractOpRefund ||
		o == ContractOpDelivery
}

// IsLoanOperation сообщает, что операция - получение кредита или платеж по кредиту (операция вида «Кредит»
// со строками).
func (o ContractOperationID) IsLoanOperation() bool {
	return o == ContractOpDrawdown || o == ContractOpPayment
}

// IsDepositOperation сообщает, что операция - пополнение, снятие или начисление процентов вклада (операция вида
// «Вклад» со строками).
func (o ContractOperationID) IsDepositOperation() bool {
	return o == ContractOpTopup || o == ContractOpWithdraw || o == ContractOpInterest
}

// NameKey возвращает ключ перевода названия операции договора.
func (o ContractOperationID) NameKey() string { return "contract_operation." + string(o) }

// Transition возвращает состояния до и после проведения операции, переводящей договор из состояния в состояние
// (открытие и закрытие); при отмене проведения состояние возвращается из to в from. ok = false у остальных операций
// (выплата состояние не меняет).
func (o ContractOperationID) Transition() (from, to ContractStateID, ok bool) {
	switch o {
	case ContractOpOpen:
		return ContractDraft, ContractOpen, true
	case ContractOpClose:
		return ContractOpen, ContractClosed, true
	}
	return "", "", false
}

// SalaryDirection - направление вида начисления или удержания (contract_salary_account.direction).
type SalaryDirection string

// Направления начислений и удержаний.
const (
	// SalaryAccrual - начисление (кредит дохода): сумма строки выплаты отрицательна.
	SalaryAccrual SalaryDirection = "accrual"
	// SalaryDeduction - удержание (дебет расхода или налога): сумма строки выплаты положительна.
	SalaryDeduction SalaryDirection = "deduction"
)

// Valid сообщает, что значение - известное направление.
func (d SalaryDirection) Valid() bool { return d == SalaryAccrual || d == SalaryDeduction }

// SignedAmount переводит введенную положительную сумму в знаковую сумму строки: начисление - минус, удержание - плюс.
func (d SalaryDirection) SignedAmount(positive Amount) Amount {
	if d == SalaryAccrual {
		return -positive
	}
	return positive
}

// ContractID - идентификатор договора (contract_table.id).
type ContractID int64

// ContractBatchID - идентификатор операции договора (contract_batch.id); номер операции.
type ContractBatchID int64

// SalaryAccountID - идентификатор вида начисления или удержания (contract_salary_account.id).
type SalaryAccountID int64

// ContractKind, ContractState и ContractOperation - значения перечислений с названием на языке БД.
type (
	ContractKind struct {
		ID    ContractKindID
		Label string
	}
	ContractState struct {
		ID    ContractStateID
		Label string
	}
	ContractOperation struct {
		ID    ContractOperationID
		Label string
	}
)

// Contract - договор. Даты начала и окончания - YYYYMMDD, 0 - не заданы.
type Contract struct {
	ID           ContractID
	Counterparty CounterpartyRef
	Kind         ContractKind
	State        ContractState
	Currency     Currency
	DateStart    int64
	DateEnd      int64
	Note         string
	// HasOperations - у договора есть операции (история и выплаты): вид и валюту менять, а договор удалять нельзя.
	HasOperations bool
	// Deposit - параметры вклада; nil у договоров других видов.
	Deposit *ContractDeposit
	// Work - реквизиты трудового договора; nil у договоров других видов.
	Work *ContractWork
	// Loan - реквизиты кредита; nil у договоров других видов.
	Loan *ContractLoan
	// Vendor - реквизиты договора с поставщиком; nil у договоров других видов.
	Vendor *ContractVendor
	// Balance - остаток договора: у вклада - сумма проведенных строк по счету вклада, у кредита - остаток долга (сумма
	// проведенных строк по счету кредита с обратным знаком), у договора с поставщиком - остаток счета баланса по всем
	// проведенным проводкам (по контрагенту договора, если счет ведется по контрагентам) со знаком проводки: больше 0 -
	// аванс, меньше 0 - долг; 0 у договоров других видов.
	Balance Amount
	// RemindRules - правила периодичности напоминаний по операциям договора.
	RemindRules []ContractRemindRule
}

// ContractFilter - фильтр списка договоров; нулевые значения - без ограничения.
type ContractFilter struct {
	// Number - подстрока номера (id) договора (см. DocNumberFilter).
	Number string
	Kind   ContractKindID
	State  ContractStateID
	// Counterparty - контрагент договора (или любой его подчиненный).
	Counterparty CounterpartyID
}

// ContractInput - значения договора при создании и изменении. Состояние при создании - черновик, меняется только
// операциями открытия и закрытия. Даты - YYYYMMDD, 0 - не заданы. Deposit - параметры вклада: обязательны у вида
// «Вклад», у других видов игнорируются. Work - реквизиты трудового договора (необязательны: nil - пустые), у
// других видов игнорируются. Loan - реквизиты кредита: обязательны у вида «Кредит». Правила напоминаний
// сохраняются отдельно (ReplaceContractRemindRules). После проведения открытия меняется только примечание
// (LockedTermsViolations).
type ContractInput struct {
	CounterpartyID CounterpartyID
	Kind           ContractKindID
	Currency       CurrencyID
	DateStart      int64
	DateEnd        int64
	Note           string
	Deposit        *ContractDepositInput
	Work           *ContractWorkInput
	Loan           *ContractLoanInput
	// Vendor - реквизиты договора с поставщиком: обязательны у вида «С поставщиком».
	Vendor *ContractVendorInput
}

// ContractStateOperationInput - значения операции открытия или закрытия договора (операции, меняющей состояние
// договора при проведении) при создании и изменении. ContractID и Operation нужны только при создании. Нулевой
// DateTime заменяется текущим моментом.
type ContractStateOperationInput struct {
	ContractID ContractID
	Operation  ContractOperationID
	DateTime   int64
	Note       string
}

// SalaryAccountRef - краткие сведения о виде начисления или удержания в строке выплаты.
type SalaryAccountRef struct {
	ID        SalaryAccountID
	Name      string
	Direction SalaryDirection
}

// ContractLine - строка выплаты. Amount - знаковая, как сторона проводки: начисление отрицательно, удержание
// положительно; Account - счет строки (копия счета справочника или введенный вместо него); Counterparty - контрагент
// строки, выбранный при сохранении (заданный в строке, иначе контрагент вида, иначе контрагент договора; копия, а не
// ссылка на справочник). В проводку он попадает только по счету, который ведется по контрагентам.
type ContractLine struct {
	ID            int64
	SalaryAccount SalaryAccountRef
	Account       InventAccount
	Counterparty  CounterpartyRef
	Amount        Amount
}

// Positive возвращает сумму строки без знака (как ее вводит пользователь).
func (l ContractLine) Positive() Amount {
	if l.Amount < 0 {
		return -l.Amount
	}
	return l.Amount
}

// ContractBatch - операция договора (шапка) со строками (у выплаты) по порядку ввода.
type ContractBatch struct {
	ID         ContractBatchID
	ContractID ContractID
	Kind       ContractKindID
	Currency   Currency
	Operation  ContractOperation
	DateTime   int64
	Note       string
	// Account - счет выплаты вместе с валютой; нулевой ID - не выбран (черновик) и у операций без выплаты.
	Account InventAccount
	// Net - сумма к выплате «нетто» в минимальных единицах валюты: сумма строк с обратным знаком (у операций без
	// строк 0).
	Net Amount
	// BatchID - операция главной книги, созданная разноской выплаты; 0 - выплата не разнесена и у открытия и закрытия.
	BatchID BatchID
	// Posted - операция проведена (contract_batch.posted): у операций со строками BatchID != 0, у открытия и
	// закрытия BatchID == 0.
	Posted bool
	// Amount - сумма операции вклада (пополнения, снятия, процентов), получения кредита и прочего платежа в минимальных
	// единицах валюты договора, у платежа по кредиту - итог (тело и проценты); 0 у остальных операций.
	Amount Amount
	// Body и Interest - гашение тела и процентов платежа по кредиту (Body + Interest = Amount); 0 у остальных операций.
	Body, Interest Amount
	// ExpenseAccount - счет расхода прочего платежа (счет дебетовой строки); нулевой ID у остальных операций.
	ExpenseAccount InventAccount
	// Amend - значения изменения условий; nil у остальных операций.
	Amend *ContractAmend
	// VendorLines и Location - строки ТМЦ по порядку ввода и склад получения поставки; пусто у остальных операций.
	VendorLines []ContractVendorLine
	Location    LocationRef
	Lines       []ContractLine
}

// ContractBatchFilter - фильтр списка операций договоров; нулевые значения - без ограничения.
type ContractBatchFilter struct {
	// Contract - договор; 0 - все договоры.
	Contract ContractID
	// Number - подстрока номера (id) операции (см. DocNumberFilter).
	Number string
}

// ContractPayoutLineInput - значения строки выплаты при сохранении: вид начисления или удержания, необязательный
// счет вместо счета справочника (0 - счет справочника), необязательный контрагент (0 - не задан: берется контрагент
// вида, а если и он не задан - контрагент договора) и сумма (больше нуля, без знака).
type ContractPayoutLineInput struct {
	SalaryAccountID SalaryAccountID
	AccountID       AccountID
	CounterpartyID  CounterpartyID
	Amount          Amount
}

// ContractPayoutInput - значения выплаты при создании и изменении; строки заменяют прежние целиком. ContractID
// нужен только при создании. Нулевой DateTime заменяется текущим моментом; AccountID - счет выплаты (0 - не выбран).
type ContractPayoutInput struct {
	ContractID ContractID
	DateTime   int64
	Note       string
	AccountID  AccountID
	Lines      []ContractPayoutLineInput
}

// SalaryAccount - вид начисления или удержания по зарплате (справочник).
type SalaryAccount struct {
	ID        SalaryAccountID
	Name      string
	Account   InventAccount
	Direction SalaryDirection
	// Counterparty - контрагент по умолчанию для строк выплат; нулевой ID - не задан.
	Counterparty CounterpartyRef
	// InUse - на вид ссылаются строки выплат: удалить его нельзя.
	InUse bool
}

// SalaryAccountInput - значения вида начисления или удержания при создании и изменении.
type SalaryAccountInput struct {
	Name      string
	AccountID AccountID
	Direction SalaryDirection
	// CounterpartyID - контрагент по умолчанию (0 - не задан).
	CounterpartyID CounterpartyID
}

// ValidDate сообщает, что v - корректная дата в формате YYYYMMDD.
func ValidDate(v int64) bool {
	s := strconv.FormatInt(v, 10)
	if len(s) != len("20060102") {
		return false
	}
	_, err := time.Parse("20060102", s)
	return err == nil
}

// LineSalaryAccountField возвращает путь поля вида начисления или удержания строки i выплаты.
func LineSalaryAccountField(i int) string { return "lines[" + strconv.Itoa(i) + "].salary_account_id" }

// ContractInputViolations проверяет значения договора, не требующие БД: обязательные поля, даты и их порядок.
// Существование контрагента, вида и валюты проверяет слой БД.
func ContractInputViolations(in ContractInput) []Violation {
	var vs []Violation
	if in.CounterpartyID == 0 {
		vs = append(vs, ContractCounterpartyRequired())
	}
	if in.Kind == "" {
		vs = append(vs, ContractKindRequired())
	}
	if in.Currency == "" {
		vs = append(vs, ContractCurrencyRequired())
	}
	startOK, endOK := true, true
	if in.DateStart != 0 && !ValidDate(in.DateStart) {
		vs, startOK = append(vs, ContractDateInvalid(FieldContractDateStart, in.DateStart)), false
	}
	if in.DateEnd != 0 && !ValidDate(in.DateEnd) {
		vs, endOK = append(vs, ContractDateInvalid(FieldContractDateEnd, in.DateEnd)), false
	}
	if startOK && endOK && in.DateStart != 0 && in.DateEnd != 0 && in.DateEnd < in.DateStart {
		vs = append(vs, ContractDatesOrder())
	}
	return vs
}

// ContractStateOperationInputViolations проверяет значения операции открытия или закрытия, не требующие БД: момент
// операции. Допустимость операции для вида договора проверяет слой БД.
func ContractStateOperationInputViolations(in ContractStateOperationInput) []Violation {
	if !ValidDateTime(in.DateTime) {
		return []Violation{ContractDateInvalid(FieldContractDateTime, in.DateTime)}
	}
	return nil
}

// IsStateOperation сообщает, что операция меняет состояние договора при проведении (открытие и закрытие); у остальных
// (выплата) состояние не меняется.
func (o ContractOperationID) IsStateOperation() bool {
	_, _, ok := o.Transition()
	return ok
}

// ContractPayoutInputViolations проверяет значения выплаты, не требующие БД: дату и поля строк (вид выбран, сумма
// больше нуля). Существование справочников и пригодность счетов проверяет слой БД.
func ContractPayoutInputViolations(in ContractPayoutInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ContractDateInvalid(FieldContractDateTime, in.DateTime))
	}
	for i, l := range in.Lines {
		if l.SalaryAccountID == 0 {
			vs = append(vs, ContractLineSalaryRequired(i))
		}
		if l.Amount <= 0 {
			vs = append(vs, ContractLineAmountInvalid(i, l.Amount))
		}
	}
	return vs
}

// SalaryAccountInputViolations проверяет значения вида начисления или удержания, не требующие БД.
func SalaryAccountInputViolations(in SalaryAccountInput) []Violation {
	var vs []Violation
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, SalaryAccountNameRequired())
	}
	if in.AccountID == 0 {
		vs = append(vs, SalaryAccountAccountRequired())
	}
	if !in.Direction.Valid() {
		vs = append(vs, SalaryAccountDirectionInvalid(in.Direction))
	}
	return vs
}

// ContractPayoutNet возвращает сумму к выплате «нетто»: сумму знаковых строк с обратным знаком; переполнение - ошибка.
func ContractPayoutNet(lines []ContractLine) (Amount, error) {
	var sum Amount
	for _, l := range lines {
		var err error
		if sum, err = AddAmounts(sum, l.Amount); err != nil {
			return 0, err
		}
	}
	return NegateAmount(sum)
}

// ContractPayoutPostViolations проверяет выплату b договора c перед разноской: договор открыт, есть строки и счет
// выплаты, у всех строк задан счет, счет выплаты в валюте договора, есть хотя бы одно начисление, нетто больше нуля.
// Возвращает сумму нетто и все найденные нарушения.
func ContractPayoutPostViolations(c Contract, b ContractBatch) (net Amount, vs []Violation) {
	if c.State.ID != ContractOpen {
		vs = append(vs, ContractNotOpen(c.ID))
	}
	if len(b.Lines) == 0 {
		vs = append(vs, ContractLinesRequired())
	}
	switch {
	case b.Account.ID == 0:
		vs = append(vs, ContractAccountRequired())
	case b.Account.Currency.ID != c.Currency.ID:
		vs = append(vs, ContractAccountCurrencyMismatch(FieldContractAccount, b.Account.Currency.ID, c.Currency.ID))
	}
	accrual := false
	for i, l := range b.Lines {
		if l.Account.ID == 0 {
			vs = append(vs, ContractLineAccountRequired(i))
		}
		accrual = accrual || l.Amount < 0
	}
	if len(b.Lines) > 0 && !accrual {
		vs = append(vs, ContractAccrualRequired())
	}
	net, err := ContractPayoutNet(b.Lines)
	switch {
	case err != nil:
		vs = append(vs, ContractLineAmountInvalid(0, net))
	case len(b.Lines) > 0 && net <= 0:
		vs = append(vs, ContractNetNotPositive(net))
	}
	return net, vs
}

// ContractPayoutLines строит проводки операции главной книги для разноски выплаты: проводка на каждую строку
// (счет строки, знаковая сумма) и в конце одна дебетовая проводка на счет выплаты на сумму нетто. Контрагент ставится
// только в проводку по счету, который ведется по контрагентам (required - действующий признак счетов): в проводку
// строки - контрагент строки (если он не сохранен, контрагент договора), в проводку счета выплаты - контрагент
// договора.
func ContractPayoutLines(c Contract, b ContractBatch, net Amount, required map[AccountID]bool) []BatchLineInput {
	lines := make([]BatchLineInput, 0, len(b.Lines)+1)
	add := func(acc AccountID, amount Amount, cp CounterpartyID) {
		in := BatchLineInput{AccountID: acc, Amount: amount}
		if required[acc] {
			in.CounterpartyID = cp
		}
		lines = append(lines, in)
	}
	for _, l := range b.Lines {
		cp := l.Counterparty.ID
		if cp == 0 {
			cp = c.Counterparty.ID
		}
		add(l.Account.ID, l.Amount, cp)
	}
	add(b.Account.ID, net, c.Counterparty.ID)
	return lines
}

// ContractFieldOf возвращает поле выплаты, которое нужно исправить при нарушении v проводки ее операции (по пути поля
// "lines[k].xxx", k - номер из ContractPayoutLines): у проводки строки - сумма или счет строки, у последней - счет
// выплаты. Пусто, если поле неизвестно.
func ContractFieldOf(v Violation, b ContractBatch) string {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return ""
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return ""
	}
	k, err := strconv.Atoi(num)
	switch {
	case err != nil || k < 0 || k > len(b.Lines):
		return ""
	case k == len(b.Lines):
		return FieldContractAccount
	case suffix == "amount":
		return LineAmountField(k)
	case suffix == suffixCounterparty:
		return LineCounterpartyField(k)
	}
	return LineAccountField(k)
}

// AllowsOperation сообщает, что вид договора допускает операцию.
func (k ContractKindID) AllowsOperation(o ContractOperationID) bool {
	return slices.Contains(k.Operations(), o)
}

// contractViolation создает нарушение с полем, ключом, сообщением и параметрами.
func contractViolation(field, key, message string, params map[string]string) Violation {
	return Violation{Field: field, Key: key, Params: params, Message: message}
}

// ContractDateInvalid создает нарушение "некорректная дата или момент" (field - путь поля).
func ContractDateInvalid(field string, v int64) Violation {
	return contractViolation(field, KeyContractDateInvalid, fmt.Sprintf("invalid contract date %d in %s", v, field), nil)
}

// ContractDatesOrder создает нарушение "окончание договора раньше начала".
func ContractDatesOrder() Violation {
	return contractViolation(FieldContractDateEnd, KeyContractDatesOrder, "contract end date is before the start date", nil)
}

// ContractCounterpartyRequired создает нарушение "контрагент договора не выбран".
func ContractCounterpartyRequired() Violation {
	return contractViolation(FieldContractCounterparty, KeyContractCounterpartyRequired, "contract counterparty is required", nil)
}

// ContractCounterpartyUnknown создает нарушение "контрагента договора нет в БД".
func ContractCounterpartyUnknown(id CounterpartyID) Violation {
	return contractViolation(FieldContractCounterparty, KeyContractCounterpartyUnknown, fmt.Sprintf("unknown counterparty %d", id),
		idParams(int64(id)))
}

// ContractKindRequired создает нарушение "вид договора не выбран".
func ContractKindRequired() Violation {
	return contractViolation(FieldContractKind, KeyContractKindRequired, "contract kind is required", nil)
}

// ContractKindUnknown создает нарушение "вида договора нет в БД".
func ContractKindUnknown(id ContractKindID) Violation {
	return contractViolation(FieldContractKind, KeyContractKindUnknown, fmt.Sprintf("unknown contract kind %q", id),
		map[string]string{"id": string(id)})
}

// ContractCurrencyRequired создает нарушение "валюта договора не выбрана".
func ContractCurrencyRequired() Violation {
	return contractViolation(FieldContractCurrency, KeyContractCurrencyRequired, "contract currency is required", nil)
}

// ContractCurrencyUnknown создает нарушение "валюты договора нет в БД".
func ContractCurrencyUnknown(id CurrencyID) Violation {
	return contractViolation(FieldContractCurrency, KeyContractCurrencyUnknown, fmt.Sprintf("unknown currency %q", id),
		map[string]string{"id": string(id)})
}

// ContractHasOperations создает нарушение "у договора есть операции" (field - поле, которое менять нельзя, или
// FieldContractID при удалении).
func ContractHasOperations(field string, id ContractID) Violation {
	return idViolation(field, KeyContractHasOperations, int64(id), fmt.Sprintf("contract %d has operations", id))
}

// ContractNotDraft создает нарушение "договор не в черновике: открыть нельзя".
func ContractNotDraft(id ContractID) Violation {
	return idViolation(FieldContractID, KeyContractNotDraft, int64(id), fmt.Sprintf("contract %d is not a draft", id))
}

// ContractNotOpen создает нарушение "договор не открыт".
func ContractNotOpen(id ContractID) Violation {
	return idViolation(FieldContractID, KeyContractNotOpen, int64(id), fmt.Sprintf("contract %d is not open", id))
}

// ContractOperationUnsupported создает нарушение "вид договора не допускает операцию".
func ContractOperationUnsupported(kind ContractKindID, op ContractOperationID) Violation {
	return contractViolation(FieldContractKind, KeyContractOperationUnsupported,
		fmt.Sprintf("contract kind %q does not allow operation %q", kind, op),
		map[string]string{"kind_id": string(kind), FieldBatchOperationID: string(op)})
}

// ContractNotClosed создает нарушение "договор не закрыт: отменить закрытие нельзя".
func ContractNotClosed(id ContractID) Violation {
	return idViolation(FieldContractID, KeyContractNotClosed, int64(id), fmt.Sprintf("contract %d is not closed", id))
}

// ContractIsClosed создает нарушение "договор закрыт: сначала отменить закрытие" (отмена открытия закрытого договора).
func ContractIsClosed(id ContractID) Violation {
	return idViolation(FieldContractID, KeyContractClosed, int64(id), fmt.Sprintf("contract %d is closed: cancel the closing first", id))
}

// ContractHasPostedOperations создает нарушение "у договора есть проведенные операции (кроме открытия): отменить открытие
// нельзя".
func ContractHasPostedOperations(id ContractID) Violation {
	return idViolation(FieldContractID, KeyContractHasPostedOperations, int64(id), fmt.Sprintf("contract %d has posted operations", id))
}

// ContractNotStateOperation создает нарушение "операция не открытие и не закрытие" (field - поле операции или
// FieldContractID у существующей операции id).
func ContractNotStateOperation(field string, op ContractOperationID) Violation {
	return contractViolation(field, KeyContractNotStateOperation,
		fmt.Sprintf("operation %q is not an opening or a closing", op), map[string]string{FieldBatchOperationID: string(op)})
}

// ContractNotPayout создает нарушение "операция не выплата: менять и удалять нельзя".
func ContractNotPayout(id ContractBatchID) Violation {
	return contractViolation(FieldContractID, KeyContractNotPayout, fmt.Sprintf("contract operation %d is not a payout", id),
		idParams(int64(id)))
}

// ContractAccountRequired создает нарушение "счет выплаты не выбран".
func ContractAccountRequired() Violation {
	return contractViolation(FieldContractAccount, KeyContractAccountRequired, "payout account is required", nil)
}

// ContractAccountUnknown создает нарушение "счета нет в БД" (field - путь поля счета).
func ContractAccountUnknown(field string, id AccountID) Violation {
	return idViolation(field, KeyContractAccountUnknown, int64(id), fmt.Sprintf("unknown account %d", id))
}

// ContractAccountInvalid создает нарушение "виртуальный или торговый счет в договоре не используется".
func ContractAccountInvalid(field string, id AccountID) Violation {
	return idViolation(field, KeyContractAccountInvalid, int64(id), fmt.Sprintf("account %d is virtual or trading", id))
}

// ContractAccountCurrencyMismatch создает нарушение "валюта счета не равна валюте договора" (field - путь поля счета).
func ContractAccountCurrencyMismatch(field string, account, contract CurrencyID) Violation {
	return contractViolation(field, KeyContractAccountCurrency,
		fmt.Sprintf("account currency %s differs from the contract currency %s", account, contract),
		map[string]string{paramAccountCurrency: string(account), paramContractCurrency: string(contract)})
}

// ContractLineAccountRequired создает нарушение "счет строки выплаты не задан" (i - номер строки).
func ContractLineAccountRequired(i int) Violation {
	return contractViolation(LineAccountField(i), KeyContractLineAccountRequired, fmt.Sprintf("line %d account is required", i), nil)
}

// ContractLineSalaryRequired создает нарушение "вид начисления или удержания строки не выбран" (i - номер строки).
func ContractLineSalaryRequired(i int) Violation {
	return contractViolation(LineSalaryAccountField(i), KeyContractLineSalaryRequired,
		fmt.Sprintf("line %d salary account is required", i), nil)
}

// ContractLineSalaryUnknown создает нарушение "вида начисления или удержания строки нет в БД" (i - номер строки).
func ContractLineSalaryUnknown(i int, id SalaryAccountID) Violation {
	return idViolation(LineSalaryAccountField(i), KeyContractLineSalaryUnknown, int64(id), fmt.Sprintf("unknown salary account %d", id))
}

// ContractLineAmountInvalid создает нарушение "сумма строки выплаты должна быть больше нуля" (i - номер строки).
func ContractLineAmountInvalid(i int, v Amount) Violation {
	return contractViolation(LineAmountField(i), KeyContractLineAmountInvalid,
		fmt.Sprintf("line %d amount %d must be positive and fit the amount range", i, v), nil)
}

// ContractLineCounterpartyUnknown создает нарушение "контрагента строки выплаты нет в БД" (i - номер строки).
func ContractLineCounterpartyUnknown(i int, id CounterpartyID) Violation {
	return idViolation(LineCounterpartyField(i), KeyContractLineCounterpartyUnknown, int64(id),
		fmt.Sprintf("line %d: unknown counterparty %d", i, id))
}

// SalaryAccountCounterpartyUnknown создает нарушение "контрагента вида начисления или удержания нет в БД".
func SalaryAccountCounterpartyUnknown(id CounterpartyID) Violation {
	return idViolation(FieldSalaryAccountCounterparty, KeySalaryAccountCounterpartyUnknown, int64(id),
		fmt.Sprintf("unknown counterparty %d", id))
}

// ContractLinesRequired создает нарушение "в выплате нет строк".
func ContractLinesRequired() Violation {
	return contractViolation(FieldContractLines, KeyContractLinesRequired, "payout has no lines", nil)
}

// ContractAccrualRequired создает нарушение "в выплате нет строки-начисления".
func ContractAccrualRequired() Violation {
	return contractViolation(FieldContractLines, KeyContractAccrualRequired, "payout has no accrual line", nil)
}

// ContractNetNotPositive создает нарушение "сумма к выплате (нетто) не больше нуля".
func ContractNetNotPositive(net Amount) Violation {
	return contractViolation(FieldContractLines, KeyContractNetNotPositive,
		fmt.Sprintf("net payout amount %d must be positive", net), nil)
}

// ContractPosted создает нарушение "операция проведена, менять и удалять нельзя".
func ContractPosted(id ContractBatchID) Violation {
	return idViolation(FieldContractID, KeyContractPosted, int64(id),
		fmt.Sprintf("contract operation %d is posted: cancel the posting first", id))
}

// ContractAlreadyPosted создает нарушение "операция уже проведена".
func ContractAlreadyPosted(id ContractBatchID) Violation {
	return contractViolation(FieldContractID, KeyContractAlreadyPosted, fmt.Sprintf("contract operation %d is already posted", id),
		idParams(int64(id)))
}

// ContractNotPosted создает нарушение "операция не проведена".
func ContractNotPosted(id ContractBatchID) Violation {
	return contractViolation(FieldContractID, KeyContractNotPosted, fmt.Sprintf("contract operation %d is not posted", id),
		idParams(int64(id)))
}

// ContractNoLedgerOperation создает нарушение "для операции вида договора не задана операция главной книги".
func ContractNoLedgerOperation(id ContractBatchID) Violation {
	return idViolation(FieldContractID, KeyContractNoLedgerOperation, int64(id),
		fmt.Sprintf("contract operation %d has no ledger operation in its contract kind", id))
}

// SalaryAccountNameRequired создает нарушение "название вида начисления или удержания пусто".
func SalaryAccountNameRequired() Violation {
	return contractViolation(FieldSalaryAccountName, KeySalaryAccountNameRequired, "salary account name is required", nil)
}

// SalaryAccountNameDuplicate создает нарушение "вид с таким названием уже есть".
func SalaryAccountNameDuplicate(name string) Violation {
	return contractViolation(FieldSalaryAccountName, KeySalaryAccountNameDuplicate,
		fmt.Sprintf("salary account %q already exists", name), map[string]string{"name": name})
}

// SalaryAccountAccountRequired создает нарушение "счет вида начисления или удержания не выбран".
func SalaryAccountAccountRequired() Violation {
	return contractViolation(FieldSalaryAccountAccount, KeySalaryAccountAccountRequired, "salary account ledger account is required", nil)
}

// SalaryAccountAccountUnknown создает нарушение "счета вида начисления или удержания нет в БД".
func SalaryAccountAccountUnknown(id AccountID) Violation {
	return contractViolation(FieldSalaryAccountAccount, KeySalaryAccountAccountUnknown, fmt.Sprintf("unknown account %d", id),
		idParams(int64(id)))
}

// SalaryAccountAccountInvalid создает нарушение "виртуальный или торговый счет в виде начисления не используется".
func SalaryAccountAccountInvalid(id AccountID) Violation {
	return idViolation(FieldSalaryAccountAccount, KeySalaryAccountAccountInvalid, int64(id),
		fmt.Sprintf("account %d is virtual or trading", id))
}

// SalaryAccountDirectionInvalid создает нарушение "неизвестное направление вида начисления или удержания".
func SalaryAccountDirectionInvalid(d SalaryDirection) Violation {
	return contractViolation(FieldSalaryAccountDirection, KeySalaryAccountDirectionInvalid,
		fmt.Sprintf("invalid salary direction %q, want accrual or deduction", d), nil)
}

// SalaryAccountInUse создает нарушение "на вид начисления или удержания ссылаются строки выплат".
func SalaryAccountInUse(id SalaryAccountID) Violation {
	return contractViolation(FieldSalaryAccountID, KeySalaryAccountInUse, fmt.Sprintf("salary account %d is used in payouts", id),
		idParams(int64(id)))
}

// FillContractBatchAmounts вычисляет суммы операции b по ее строкам: у выплаты - нетто, у операций с суммой - сумму
// дебетовых строк, у прочего платежа - еще счет расхода, у платежа по кредиту (loanAccount - счет кредита) - тело и
// проценты.
func FillContractBatchAmounts(b *ContractBatch, loanAccount AccountID) {
	// Переполнение суммы строк проверяется при сохранении, поэтому ошибка здесь невозможна.
	b.Net, _ = ContractPayoutNet(b.Lines)
	if !b.Operation.ID.HasAmount() {
		return
	}
	b.Net = 0
	for _, l := range b.Lines {
		if l.Amount <= 0 {
			continue
		}
		b.Amount += l.Amount
		switch {
		case b.Operation.ID == ContractOpOtherPayment:
			b.ExpenseAccount = l.Account
		case b.Operation.ID != ContractOpPayment || b.Kind != ContractKindLoan:
		case l.Account.ID == loanAccount:
			b.Body += l.Amount
		default:
			b.Interest += l.Amount
		}
	}
}
