package ledger

import (
	"fmt"
	"strconv"
)

// Пути полей и ключи переводов структурных нарушений операции.
const (
	FieldBatchDateTime    = "date_time"
	FieldBatchOperationID = "operation_id"

	KeyBatchDateInvalid      = "error.batch_date_invalid"
	KeyBatchOperationUnknown = "error.batch_operation_unknown"
	KeyBatchAccountUnknown   = "error.batch_account_unknown"
	KeyBatchVirtualAccount   = "error.batch_virtual_account"
)

// OperationID - идентификатор типа операции главной книги (ledger_operation.id).
type OperationID string

// Типы операций.
const (
	// General - общая операция: проводки не более чем в двух валютах, нулевая сумма в каждой валюте; для двух
	// валют курс пары выводится из проводок по обычным счетам. Единственный тип; по умолчанию.
	General OperationID = "general"
)

// Operations возвращает все типы операций, известные приложению, в порядке показа (sort_order).
func Operations() []OperationID {
	return []OperationID{General}
}

// NameKey возвращает ключ перевода названия типа операции.
func (o OperationID) NameKey() string { return "operation." + string(o) }

// Operation - тип операции с названием на языке БД.
type Operation struct {
	ID    OperationID
	Label string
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
	// Counterparty - контрагент проводки; нулевой ID - не выбран.
	Counterparty CounterpartyRef
	// Location - место хранения проводки; нулевой ID - не выбрано.
	Location LocationRef
	// Item - номенклатура проводки; нулевой ID - не выбрана.
	Item LineItem
	// Qty - количество номенклатуры в минимальных единицах ее единицы измерения (Item.Unit.Denom) со знаком
	// суммы: приход положителен, расход отрицателен; 0 - количество не меняется (переоценка).
	Qty Quantity
	// AccountIsTrading - счет проводки торговый (вид trading, не виртуальный); false, если счет не выбран.
	AccountIsTrading bool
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
	// Counterparty - контрагент (или любой его подчиненный), участвующий в проводках операции; 0 - любой.
	Counterparty CounterpartyID
	// Posted - фильтр по признаку проведения; по умолчанию - любые.
	Posted PostedFilter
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

// BatchLineInput - проводка при сохранении операции; AccountID = 0 - счет не выбран, CounterpartyID = 0 -
// контрагент не выбран.
type BatchLineInput struct {
	AccountID AccountID
	Amount    Amount
	// CounterpartyID - контрагент проводки; 0 - не выбран.
	CounterpartyID CounterpartyID
	// LocationID и ItemID - место хранения и номенклатура проводки; 0 - не выбраны.
	LocationID LocationID
	ItemID     ItemID
	// Qty - количество в минимальных единицах единицы измерения номенклатуры; 0 - нет количества.
	Qty Quantity
}

// BatchInput - значения операции при сохранении. ID = 0 - новая операция. Нулевые DateTime и
// OperationID заменяются значениями по умолчанию (текущий момент и General).
type BatchInput struct {
	ID          BatchID
	DateTime    int64
	Notes       string
	OperationID OperationID
	Lines       []BatchLineInput
}

// IndexedLine - проводка со своим номером в списке, присланном клиентом.
type IndexedLine struct {
	// Index - номер проводки во входном списке (с 0); по нему строится путь поля нарушения.
	Index int
	BatchLineInput
}

// StoredLines возвращает проводки, которые сохраняются: пустые строки (без счета, суммы, номенклатуры,
// места хранения и количества) отбрасываются.
func (in BatchInput) StoredLines() []IndexedLine {
	res := make([]IndexedLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		if l.AccountID == 0 && l.Amount == 0 && l.ItemID == 0 && l.LocationID == 0 && l.Qty == 0 {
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
