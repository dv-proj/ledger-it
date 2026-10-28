package export

import "github.com/dv-proj/ledger-it/internal/domain/shared"

// FormatVersion — версия формата выгрузки; растёт при несовместимых изменениях колонок и структуры.
const FormatVersion = 1

// Info — сведения о БД и выгрузке, одинаковые во всех форматах.
type Info struct {
	AppVersion        string
	SchemaVersion     int
	FormatVersion     int
	ExportedAt        shared.DateTime
	DateFrom, DateTo  shared.Date
	Language          shared.DataLanguage
	BaseCommodityID   shared.CommodityID
	BaseCommodityCode shared.Code
}

// Account — счёт плана счетов (без остатков: они не относятся к периоду).
type Account struct {
	ID             shared.AccountID
	ParentID       shared.AccountID // 0 = корень
	Left, Right    int64
	Depth          int32
	Code           shared.Code
	FullCode       shared.FullCode
	DisplayCode    shared.DisplayCode // полный код с текущим разделителем отображения
	Name           shared.Name
	Type           shared.AccountType
	Role           shared.AccountRole
	IsGroup        bool
	CommodityID    shared.CommodityID
	CounterpartyID shared.CounterpartyID
	WarehouseID    shared.WarehouseID
	PurposeKind    shared.PurposeKind
	PurposeID      shared.PurposeID
	IsAuto         bool
	AutoCode       shared.Code
	AutoName       shared.Name
	OpenedOn       shared.Date
	ClosedOn       shared.Date
	Note           shared.Note
	CreatedAt      shared.DateTime
	UpdatedAt      shared.DateTime
}

// Commodity — единица учёта.
type Commodity struct {
	ID                      shared.CommodityID
	Code                    shared.Code
	Name                    shared.Name
	Kind                    shared.CommodityKind
	Unit                    shared.Unit
	Scale                   shared.Scale
	DefaultExpenseAccountID shared.AccountID
	IsActive                bool
	Note                    shared.Note
	CreatedAt               shared.DateTime
	UpdatedAt               shared.DateTime
}

// Warehouse — склад.
type Warehouse struct {
	ID        shared.WarehouseID
	Code      shared.Code
	Name      shared.Name
	IsActive  bool
	Note      shared.Note
	CreatedAt shared.DateTime
	UpdatedAt shared.DateTime
}

// Counterparty — контрагент.
type Counterparty struct {
	ID        shared.CounterpartyID
	Code      shared.Code
	Name      shared.Name
	KindID    shared.CounterpartyKindID
	IsActive  bool
	Note      shared.Note
	CreatedAt shared.DateTime
	UpdatedAt shared.DateTime
}

// CounterpartyKind — вид контрагента.
type CounterpartyKind struct {
	ID   shared.CounterpartyKindID
	Name shared.Name
}

// Period — период учёта.
type Period struct {
	ID           shared.PeriodID
	DateFrom     shared.Date
	DateTo       shared.Date
	Status       shared.PeriodStatus
	ClosedAt     shared.DateTime // 0 = не закрыт
	Note         shared.Note
	ClosingTxnID shared.TransactionID // 0 = нет
}

// KindCode — ключ строки справочной таблицы перечислений.
type KindCode string

// Kind — строка справочной таблицы перечислений (как Dictionary.ListKinds).
type Kind struct {
	Code      KindCode
	Name      shared.Name
	SortOrder int32
	Extra     map[string]string // остальные колонки таблицы в текстовом виде
}

// KindTable — справочная таблица перечислений с её строками в порядке показа.
type KindTable struct {
	Table shared.LookupTable
	Items []Kind
}

// KindTables — таблицы, которые входят в выгрузку, в порядке вывода.
var KindTables = []shared.LookupTable{
	shared.TableTransactionKinds, shared.TableOperationTypes, shared.TableAccountTypes, shared.TableAccountRoles,
	shared.TableAccountPurposeKinds, shared.TableCommodityKinds, shared.TablePeriodStatuses,
}

// Dictionaries — справочники выгрузки целиком (не только использованные); объём мал, держатся в памяти.
type Dictionaries struct {
	Accounts          []Account // по lft
	Commodities       []Commodity
	Warehouses        []Warehouse
	Counterparties    []Counterparty
	CounterpartyKinds []CounterpartyKind
	Periods           []Period // по date_from, все периоды БД
	Kinds             []KindTable
}

// Posting — проводка операции.
type Posting struct {
	ID             shared.PostingID
	LineNo         shared.LineNo
	Date           shared.Date
	AccountID      shared.AccountID
	CommodityID    shared.CommodityID
	Qty            shared.Quantity       // в мин. единицах commodity проводки
	Value          shared.Amount         // в мин. единицах базовой валюты
	CounterpartyID shared.CounterpartyID // 0 = не задан
	Memo           shared.Memo
}

// Transaction — операция с проводками (у черновика проводок нет).
type Transaction struct {
	ID             shared.TransactionID
	Date           shared.Date
	Kind           shared.TransactionKind
	OperationType  shared.OperationType
	CounterpartyID shared.CounterpartyID // 0 = не задан
	Description    shared.Description
	ReversesID     shared.TransactionID // 0 = нет
	PeriodID       shared.PeriodID      // период, содержащий дату операции (0 = вне периодов)
	IdempotencyKey shared.IdempotencyKey
	CreatedAt      shared.DateTime
	UpdatedAt      shared.DateTime
	IsDraft        bool
	Params         shared.OperationParams
	Postings       []Posting // по line_no
}
