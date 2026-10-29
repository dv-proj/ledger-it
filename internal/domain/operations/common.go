package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Header — общие поля бизнес-операции (OpBase без dry_run).
type Header struct {
	Date           shared.Date
	CounterpartyID shared.CounterpartyID
	Description    shared.Description
	IdempotencyKey shared.IdempotencyKey
	LineMemos      []shared.Memo          // примечания проводок по порядку (см. ledger.Draft.LineMemos)
	DraftID        shared.TransactionID   // >0: черновик, который заменяет операция
	Params         shared.OperationParams // исходные параметры документа
}

// Draft — черновик с шапкой операции вида kind и типа op.
func (h Header) Draft(kind shared.TransactionKind, op shared.OperationType) ledger.Draft {
	return ledger.Draft{Date: h.Date, Kind: kind, OperationType: op, CounterpartyID: h.CounterpartyID,
		Description: h.Description, IdempotencyKey: h.IdempotencyKey, LineMemos: h.LineMemos, DraftID: h.DraftID, Params: h.Params}
}

// Env — окружение построителей: базовая валюта и поиск системных счетов.
type Env struct {
	Base   shared.CommodityID
	System func(shared.SystemAccountCode) (shared.AccountID, error)
}

// Account — нужные построителям атрибуты счёта.
type Account struct {
	ID          shared.AccountID
	CommodityID shared.CommodityID
	Type        shared.AccountType
	Role        shared.AccountRole
	// CounterpartyID — контрагент долгового счёта (0 = не задан).
	CounterpartyID shared.CounterpartyID
}

// AccountOf берёт атрибуты из агрегата счёта.
func AccountOf(a *chart.Account) Account {
	return Account{ID: a.ID(), CommodityID: a.CommodityID(), Type: a.Type(), Role: a.Role(), CounterpartyID: a.Snapshot().CounterpartyID}
}

// IsBase — счёт в базовой валюте.
func (e Env) IsBase(a Account) bool { return a.CommodityID == e.Base }

// OpeningBalanceInput — начальный остаток счёта.
type OpeningBalanceInput struct {
	Header  Header
	Account Account
	Qty     shared.Quantity
	Value   *shared.Amount // nil: базовая валюта → qty, иначе рыночная оценка
}

// OpeningBalance — начальный остаток: счёт qty / value; opening_equity: −value (перенос).
func OpeningBalance(env Env, in OpeningBalanceInput) (ledger.Draft, error) {
	if in.Qty == 0 && (in.Value == nil || *in.Value == 0) {
		return ledger.Draft{}, shared.Validation("qty", "qty or value must be non-zero").Reason("QTY_OR_VALUE_REQUIRED")
	}
	eq, err := env.System(shared.SysOpeningEquity)
	if err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindOpening, shared.OperationOpeningBalance)
	d.Lines = []ledger.Line{{AccountID: in.Account.ID, Qty: in.Qty, Value: in.Value}, {AccountID: eq, CarryFromLine: 1}}
	return d, nil
}
