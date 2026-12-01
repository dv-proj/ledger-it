package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов структурных нарушений операции.
const (
	FieldBatchDateTime    = "date_time"
	FieldBatchOperationID = "operation_id"

	KeyBatchDateInvalid      = "error.batch_date_invalid"
	KeyBatchOperationUnknown = "error.batch_operation_unknown"
	KeyBatchAccountUnknown   = "error.batch_account_unknown"
	KeyBatchVirtualAccount   = "error.batch_virtual_account"
	// KeyBatchAutoReadonly - операция автоматического типа (ledger_operation.is_auto) не меняется, не теряет
	// проведения и не удаляется обычным API: ею управляет бизнес-операция (например, обмен валюты).
	KeyBatchAutoReadonly = "error.batch_auto_readonly"
	// KeyBatchOperationAuto - тип операции автоматический: обычным сохранением операцию такого типа не создать.
	KeyBatchOperationAuto = "error.batch_operation_auto"
	// KeyBatchPosted - операция проведена: изменять и удалять ее нельзя, сначала снимается проведение.
	KeyBatchPosted = "error.batch_posted"

	// FieldBatchID - поле нарушений операции в целом (изменение, снятие проведения, удаление).
	FieldBatchID = "id"
)

// OperationID - идентификатор типа операции главной книги (ledger_operation.id).
type OperationID string

// Типы операций.
const (
	// General - общая операция: проводки не более чем в двух валютах, нулевая сумма в каждой валюте; для двух
	// валют курс пары выводится из проводок по обычным счетам. По умолчанию.
	General OperationID = "general"
	// CurrencyExchange - автоматическая операция, создаваемая разноской обмена валюты (exchange_table): правила
	// проведения те же, что у общей операции; проводки создает код разноски, пользователь их не вводит и не меняет.
	CurrencyExchange OperationID = "currency_exchange"
	// InventIncome - автоматическая операция, создаваемая разноской поступления складского журнала
	// (invent_journal): правила проведения те же, что у общей операции; проводки создает код разноски.
	InventIncome OperationID = "invent_income"
	// InventWriteoff - автоматическая операция, создаваемая разноской списания складского журнала
	// (invent_journal): правила проведения те же, что у общей операции; проводки создает код разноски.
	InventWriteoff OperationID = "invent_writeoff"
	// InventTransfer - автоматическая операция, создаваемая разноской перемещения складского журнала
	// (invent_journal): правила проведения те же, что у общей операции; проводки создает код разноски.
	InventTransfer OperationID = "invent_transfer"
	// InventCorrection - автоматическая операция, создаваемая разноской корректировки остатков складского журнала
	// (invent_journal): правила проведения те же, что у общей операции; проводки создает код разноски.
	InventCorrection OperationID = "invent_correction"
	// Purch - автоматическая операция, создаваемая разноской закупки (purch_table): правила проведения те же, что у
	// общей операции; проводки создает код разноски.
	Purch OperationID = "purch"
	// Sales - автоматическая операция, создаваемая разноской продажи (sales_table): правила проведения те же, что у
	// общей операции; проводки создает код разноски.
	Sales OperationID = "sales"
	// ContractWorkPayout - автоматическая операция, создаваемая разноской выплаты по договору вида «Работа» (contract_batch):
	// правила проведения те же, что у общей операции; проводки создает код разноски. Связь вида договора и операции
	// выплаты с этим типом хранит contract_kind_operation.ledger_operation_id.
	ContractWorkPayout OperationID = "contract_work_payout"
	// ContractDepositTopup - автоматическая операция, создаваемая разноской пополнения вклада (contract_batch вида
	// «Вклад»): правила проведения те же, что у общей операции; проводки берутся из строк операции договора.
	ContractDepositTopup OperationID = "contract_deposit_topup"
	// ContractDepositWithdraw - автоматическая операция, создаваемая разноской частичного снятия с вклада.
	ContractDepositWithdraw OperationID = "contract_deposit_withdraw"
	// ContractDepositInterest - автоматическая операция, создаваемая разноской начисления процентов по вкладу.
	ContractDepositInterest OperationID = "contract_deposit_interest"
	// ContractOtherPayment - автоматическая операция, создаваемая разноской прочего платежа по договору (комиссии, пени,
	// штрафы): Дт счет расхода / Кт счет оплаты.
	ContractOtherPayment OperationID = "contract_other_payment"
	// ContractLoanDrawdown - автоматическая операция, создаваемая разноской получения кредита: Дт счет оплаты / Кт счет
	// кредита.
	ContractLoanDrawdown OperationID = "contract_loan_drawdown"
	// ContractLoanPayment - автоматическая операция, создаваемая разноской платежа по кредиту: Дт счет кредита (тело) и
	// счет расходов на проценты / Кт счет оплаты.
	ContractLoanPayment OperationID = "contract_loan_payment"
	// ContractVendorDelivery - автоматическая операция, создаваемая разноской поставки по договору с поставщиком: оплата
	// и строки ТМЦ (приход на склад, списание в расход).
	ContractVendorDelivery OperationID = "contract_vendor_delivery"
	// ContractVendorPayment - автоматическая операция, создаваемая разноской платежа поставщику: Дт счет баланса / Кт
	// счет-источник.
	ContractVendorPayment OperationID = "contract_vendor_payment"
	// ContractVendorRefund - автоматическая операция, создаваемая разноской возврата средств от поставщика: Дт счет
	// зачисления / Кт счет баланса.
	ContractVendorRefund OperationID = "contract_vendor_refund"
	// AccountMovement - автоматическая операция, создаваемая разноской документа «Движение по счету»
	// (account_movement_table): по паре проводок на строку документа - корр. счет строки и счет шапки.
	AccountMovement OperationID = "account_movement"
	// PeriodClosing - автоматическая операция закрытия периода (period_close): обнуляет остатки счетов доходов и
	// расходов на конец дня закрытия на счета капитала. Строк может не быть (закрытие только переносит запрет
	// изменений), валют - сколько угодно, сумма проводок каждой валюты нулевая; набор аналитик строк не проверяется:
	// проводки повторяют остатки в разрезе наборов аналитик.
	PeriodClosing OperationID = "period_close"
)

// operationDescriptor описывает тип операции: что в нем автоматическое и по каким правилам он проводится.
// Смысл типа хранит ledger_operation (is_auto), дескриптор - его отражение в коде; нового типа без дескриптора
// нет, а неизвестный БД тип проверяется только структурно (см. PlanPosting).
type operationDescriptor struct {
	// auto - автоматическая операция (ledger_operation.is_auto = 1).
	auto bool
	// plan - правила проведения типа; nil - только структурные проверки.
	plan func(dateTime int64, lines []PostingLine) (PostingPlan, []Violation, error)
	// closing - операция закрытия периода: число строк и набор аналитик строки не проверяются (см. PeriodClosing).
	closing bool
}

// operationDescriptors - дескрипторы типов операций в порядке показа (sort_order) - см. Operations.
var operationDescriptors = map[OperationID]operationDescriptor{
	General:            {plan: planGeneral},
	CurrencyExchange:   {auto: true, plan: planGeneral},
	InventIncome:       {auto: true, plan: planGeneral},
	InventWriteoff:     {auto: true, plan: planGeneral},
	InventTransfer:     {auto: true, plan: planGeneral},
	InventCorrection:   {auto: true, plan: planGeneral},
	Purch:              {auto: true, plan: planGeneral},
	Sales:              {auto: true, plan: planGeneral},
	ContractWorkPayout: {auto: true, plan: planGeneral},

	ContractDepositTopup:    {auto: true, plan: planGeneral},
	ContractDepositWithdraw: {auto: true, plan: planGeneral},
	ContractDepositInterest: {auto: true, plan: planGeneral},
	ContractOtherPayment:    {auto: true, plan: planGeneral},
	ContractLoanDrawdown:    {auto: true, plan: planGeneral},
	ContractLoanPayment:     {auto: true, plan: planGeneral},
	AccountMovement:         {auto: true, plan: planGeneral},
	PeriodClosing:           {auto: true, plan: planPeriodClosing, closing: true},
	ContractVendorDelivery:  {auto: true, plan: planGeneral},
	ContractVendorPayment:   {auto: true, plan: planGeneral},
	ContractVendorRefund:    {auto: true, plan: planGeneral},
}

// operationOrder - порядок показа типов операций.
var operationOrder = []OperationID{General, CurrencyExchange, InventIncome, InventTransfer, InventCorrection,
	InventWriteoff, Purch, Sales, ContractWorkPayout, ContractDepositTopup, ContractDepositWithdraw, ContractDepositInterest,
	ContractOtherPayment, ContractLoanDrawdown, ContractLoanPayment, AccountMovement, PeriodClosing, ContractVendorDelivery,
	ContractVendorPayment, ContractVendorRefund}

// Operations возвращает все типы операций, известные приложению, в порядке показа (sort_order).
func Operations() []OperationID {
	return append([]OperationID(nil), operationOrder...)
}

// IsAuto сообщает, что тип операции автоматический (ledger_operation.is_auto = 1). Неизвестный тип - нет.
func (o OperationID) IsAuto() bool { return operationDescriptors[o].auto }

// NameKey возвращает ключ перевода названия типа операции.
func (o OperationID) NameKey() string { return "operation." + string(o) }

// Operation - тип операции с названием на языке БД.
type Operation struct {
	ID    OperationID
	Label string
	// IsAuto - автоматическая операция: ее операции создает и снимает код (разноска бизнес-операции), обычным API
	// они не меняются, не теряют проведения и не удаляются.
	IsAuto bool
}

// BatchID - идентификатор операции главной книги (ledger_batch.id).
type BatchID int64

// BatchLine - проводка операции. Amount со знаком: дебет (приход) положителен, кредит (расход)
// отрицателен; в минимальных единицах валюты счета. Если счет не выбран (черновик), AccountID = 0,
// а полный код, название и валюта пусты.
type BatchLine struct {
	ID              int64
	AccountID       AccountID
	AccountFullCode string
	AccountName     string
	Currency        Currency
	Amount          Amount
	// AnalyticSet - набор аналитик проводки; нулевой ID - не выбран.
	AnalyticSet AnalyticSetRef
	// Location - место хранения проводки; нулевой ID - не выбрано.
	Location LocationRef
	// Item - номенклатура проводки; нулевой ID - не выбрана.
	Item LineItem
	// Qty - количество номенклатуры в минимальных единицах ее единицы измерения (Item.Unit.Denom) со знаком
	// суммы: приход положителен, расход отрицателен; 0 - количество не меняется (переоценка).
	Qty Quantity
	// AccountIsTrading - счет проводки торговый (вид trading, не виртуальный); false, если счет не выбран.
	AccountIsTrading bool
	// Note - примечание проводки (ledger_trans.note); пусто - нет.
	Note string
	// Lot - партия FIFO проводки (ledger_trans.item_lot_id); 0 - нет (средняя, строка без номенклатуры или партия еще
	// не выбрана).
	Lot LotID
}

// Batch - операция главной книги с проводками в порядке ввода (id).
type Batch struct {
	ID        BatchID
	DateTime  int64
	Notes     string
	Operation Operation
	Posted    bool
	Lines     []BatchLine
}

// BatchFilter - фильтр списка операций.
type BatchFilter struct {
	// DateFrom и DateTo - границы date_time включительно; 0 - без ограничения.
	DateFrom, DateTo int64
	// Account - счет, участвующий в проводках операции; 0 - любой.
	Account AccountID
	// AnalyticSet - фильтр по наборам аналитик проводок операции: хотя бы у одной проводки набор со значениями фильтра
	// или их потомками (другие аналитики набора не мешают); 0 - любой.
	AnalyticSet AnalyticSetID
	// Posted - фильтр по признаку проведения; по умолчанию - любые.
	Posted PostedFilter
	// Operations - типы операций (ledger_operation.id); пусто - любые.
	Operations []OperationID
	// Number - подстрока номера (id) операции; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// DocNumberFilter приводит введенный номер документа к виду для фильтра списка: пробелы по краям отбрасываются.
// Номер - id документа; фильтр ищет его как подстроку десятичной записи id, поэтому значение с нецифровыми
// символами ничего не находит.
func DocNumberFilter(number string) string { return strings.TrimSpace(number) }

// AutoBatchNotes возвращает примечание операции главной книги, создаваемой разноской документа с номером docID
// (его id): "№<id>" и через пробел примечание документа, если оно не пусто. Префикс не зависит от языка.
func AutoBatchNotes(docID int64, note string) string {
	prefix := "№" + strconv.FormatInt(docID, 10)
	if note == "" {
		return prefix
	}
	return prefix + " " + note
}

// PostedFilter - фильтр списка операций по признаку проведения.
type PostedFilter int

const (
	// PostedAny - любые операции.
	PostedAny PostedFilter = iota
	// PostedYes - только проведенные.
	PostedYes
	// PostedNo - только непроведенные.
	PostedNo
)

// BatchLineInput - проводка при сохранении операции; AccountID = 0 - счет не выбран, AnalyticSetID = 0 -
// набор аналитик не выбран.
type BatchLineInput struct {
	AccountID AccountID
	Amount    Amount
	// AnalyticSetID - набор аналитик проводки; 0 - не выбран.
	AnalyticSetID AnalyticSetID
	// LocationID и ItemID - место хранения и номенклатура проводки; 0 - не выбраны.
	LocationID LocationID
	ItemID     ItemID
	// Qty - количество в минимальных единицах единицы измерения номенклатуры; 0 - нет количества.
	Qty Quantity
	// Note - примечание проводки; пусто - нет.
	Note string
	// LotID - партия FIFO строки (ledger_trans.item_lot_id); 0 - нет. У ручной операции ее выбирает пользователь
	// (сохранение хранит ровно введенное), у документа - строки создаются уже с партиями (части расхода, переоценки и
	// перемещения: LotLines; приходы - новые партии, PlanLineLots). Проведение партии не меняет.
	LotID LotID
}

// BatchInput - значения операции при сохранении. ID = 0 - новая операция. Нулевые DateTime и
// OperationID заменяются значениями по умолчанию (текущий момент и General).
type BatchInput struct {
	ID          BatchID
	DateTime    int64
	Notes       string
	OperationID OperationID
	Lines       []BatchLineInput
	// CreateLots - перед записью строк создать новую партию (по одной на строку) каждой приходной строке FIFO-
	// номенклатуры без партии (запрос пользователя при сохранении ручной операции; в БД не хранится).
	CreateLots bool
}

// IndexedLine - проводка со своим номером в списке, присланном клиентом.
type IndexedLine struct {
	// Index - номер проводки во входном списке (с 0); по нему строится путь поля нарушения.
	Index int
	BatchLineInput
}

// StoredLines возвращает проводки, которые сохраняются: пустые строки (без счета, суммы, номенклатуры,
// места хранения, количества и примечания) отбрасываются.
func (in BatchInput) StoredLines() []IndexedLine {
	res := make([]IndexedLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		if l.AccountID == 0 && l.Amount == 0 && l.ItemID == 0 && l.LocationID == 0 && l.Qty == 0 && l.Note == "" {
			continue
		}
		res = append(res, IndexedLine{Index: i, BatchLineInput: l})
	}
	return res
}

// LineAccountField возвращает путь поля счета проводки с номером i во входном списке.
func LineAccountField(i int) string { return "lines[" + strconv.Itoa(i) + "].account_id" }

// InvalidBatchDate создает нарушение "некорректные дата и время операции".
func InvalidBatchDate(v int64) Violation {
	return Violation{Field: FieldBatchDateTime, Key: KeyBatchDateInvalid,
		Message: fmt.Sprintf("invalid batch date-time %d, want YYYYMMDDhhmmss", v)}
}

// UnknownBatchOperation создает нарушение "типа операции нет в справочнике БД".
func UnknownBatchOperation(id OperationID) Violation {
	return Violation{Field: FieldBatchOperationID, Key: KeyBatchOperationUnknown,
		Params: map[string]string{"id": string(id)}, Message: fmt.Sprintf("unknown operation %q", id)}
}

// UnknownBatchAccount создает нарушение "счета проводки с номером index нет в БД".
func UnknownBatchAccount(index int, id AccountID) Violation {
	return Violation{Field: LineAccountField(index), Key: KeyBatchAccountUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("unknown account %d", id)}
}

// BatchVirtualAccount создает нарушение "виртуальный счет в проводке не используется".
func BatchVirtualAccount(index int) Violation {
	return Violation{Field: LineAccountField(index), Key: KeyBatchVirtualAccount,
		Message: fmt.Sprintf("line %d uses a virtual account", index)}
}

// BatchAutoReadonly создает нарушение "операция автоматического типа обычным способом не меняется".
func BatchAutoReadonly(id BatchID, op OperationID) Violation {
	return Violation{Field: FieldBatchID, Key: KeyBatchAutoReadonly,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10), "operation_id": string(op)},
		Message: fmt.Sprintf("batch %d of automatic operation %q cannot be changed, unposted or deleted directly", id, op)}
}

// BatchPosted создает нарушение "операция проведена, менять и удалять нельзя".
func BatchPosted(id BatchID) Violation {
	return Violation{Field: FieldBatchID, Key: KeyBatchPosted, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("batch %d is posted: cancel the posting first", id)}
}

// BatchOperationAuto создает нарушение "операцию автоматического типа обычным сохранением не создать".
func BatchOperationAuto(op OperationID) Violation {
	return Violation{Field: FieldBatchOperationID, Key: KeyBatchOperationAuto, Params: map[string]string{"id": string(op)},
		Message: fmt.Sprintf("operation %q is automatic and cannot be set on a batch directly", op)}
}
