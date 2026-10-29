package chart

import (
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Account — агрегат «счёт плана счетов». Положение в дереве (lft/rgt/depth/full_code/parent) меняет только AccountTree.
type Account struct {
	id             shared.AccountID
	parentID       shared.AccountID // 0 = корень
	set            shared.NestedSet
	code           shared.Code
	fullCode       shared.FullCode
	name           shared.Name
	typ            shared.AccountType
	role           shared.AccountRole
	isGroup        bool
	commodityID    shared.CommodityID
	counterpartyID shared.CounterpartyID
	warehouseID    shared.WarehouseID
	purposeKind    shared.PurposeKind // "" = нет назначения
	purposeID      shared.PurposeID
	isAuto         bool
	autoCode       shared.Code
	autoName       shared.Name
	openedOn       shared.Date
	closedOn       shared.Date
	balanceQty     shared.Quantity
	balanceValue   shared.Amount
	note           shared.Note
	createdAt      shared.DateTime
	updatedAt      shared.DateTime
}

// Snapshot — все поля счёта как значения (для сохранения и преобразования в DTO).
type Snapshot struct {
	ID             shared.AccountID
	ParentID       shared.AccountID
	Set            shared.NestedSet
	Code           shared.Code
	FullCode       shared.FullCode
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
	BalanceQty     shared.Quantity
	BalanceValue   shared.Amount
	Note           shared.Note
	CreatedAt      shared.DateTime
	UpdatedAt      shared.DateTime
}

// Restore восстанавливает агрегат из сохранённого состояния без проверок (используется репозиторием).
func Restore(s Snapshot) *Account {
	return &Account{s.ID, s.ParentID, s.Set, s.Code, s.FullCode, s.Name, s.Type, s.Role, s.IsGroup, s.CommodityID,
		s.CounterpartyID, s.WarehouseID, s.PurposeKind, s.PurposeID, s.IsAuto, s.AutoCode, s.AutoName, s.OpenedOn,
		s.ClosedOn, s.BalanceQty, s.BalanceValue, s.Note, s.CreatedAt, s.UpdatedAt}
}

// NewAccountParams — данные для создания счёта.
type NewAccountParams struct {
	ParentID       shared.AccountID
	Code           shared.Code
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
	Note           shared.Note
	Separator      shared.Separator
	Now            shared.DateTime
}

// NewAccount создаёт счёт, проверяя инварианты, не зависящие от остальных данных.
func NewAccount(p NewAccountParams) (*Account, error) {
	if err := p.Code.ValidateFor(p.Separator); err != nil {
		return nil, err
	}
	a := &Account{
		parentID: p.ParentID, code: p.Code, name: p.Name, typ: p.Type, role: p.Role, isGroup: p.IsGroup,
		commodityID: p.CommodityID, counterpartyID: p.CounterpartyID, warehouseID: p.WarehouseID,
		purposeKind: p.PurposeKind, purposeID: p.PurposeID, isAuto: p.IsAuto, autoCode: p.AutoCode, autoName: p.AutoName,
		openedOn: p.OpenedOn, note: p.Note, createdAt: p.Now, updatedAt: p.Now,
	}
	if err := a.validateShape(); err != nil {
		return nil, err
	}
	return a, nil
}

// Snapshot возвращает состояние счёта.
func (a *Account) Snapshot() Snapshot {
	return Snapshot{a.id, a.parentID, a.set, a.code, a.fullCode, a.name, a.typ, a.role, a.isGroup, a.commodityID,
		a.counterpartyID, a.warehouseID, a.purposeKind, a.purposeID, a.isAuto, a.autoCode, a.autoName, a.openedOn,
		a.closedOn, a.balanceQty, a.balanceValue, a.note, a.createdAt, a.updatedAt}
}

// ID и далее — геттеры, нужные доменным сервисам и сценариям.
func (a *Account) ID() shared.AccountID            { return a.id }
func (a *Account) ParentID() shared.AccountID      { return a.parentID }
func (a *Account) Set() shared.NestedSet           { return a.set }
func (a *Account) Code() shared.Code               { return a.code }
func (a *Account) FullCode() shared.FullCode       { return a.fullCode }
func (a *Account) Name() shared.Name               { return a.name }
func (a *Account) Type() shared.AccountType        { return a.typ }
func (a *Account) Role() shared.AccountRole        { return a.role }
func (a *Account) IsGroup() bool                   { return a.isGroup }
func (a *Account) CommodityID() shared.CommodityID { return a.commodityID }
func (a *Account) IsAuto() bool                    { return a.isAuto }
func (a *Account) PurposeKind() shared.PurposeKind { return a.purposeKind }
func (a *Account) PurposeID() shared.PurposeID     { return a.purposeID }
func (a *Account) ClosedOn() shared.Date           { return a.closedOn }

// validateShape проверяет согласованность типа, роли, группы и атрибутов (domain/chart/README.md).
func (a *Account) validateShape() error {
	switch {
	case strings.TrimSpace(string(a.name)) == "":
		return shared.Validation("name", "name is required").Reason("REQUIRED")
	case a.typ == "":
		return shared.Validation("type", "type is required").Reason("REQUIRED")
	case a.role == "":
		return shared.Validation("role", "role is required").Reason("REQUIRED")
	case a.isGroup != (a.role == shared.RoleGroup):
		return shared.Validation("role", "role 'group' is for groups only (and groups must have it)").Reason("ROLE_GROUP_MISMATCH")
	case (a.purposeKind == "") != (a.purposeID == 0):
		return shared.Validation("purpose_id", "purpose_kind and purpose_id must be set together").Reason("PURPOSE_PAIR_REQUIRED")
	}
	if a.isGroup {
		if a.commodityID != 0 || a.counterpartyID != 0 || a.warehouseID != 0 {
			return shared.Validation("commodity_id", "a group must not have commodity, counterparty or warehouse").Reason("GROUP_HAS_LEAF_FIELDS")
		}
		return nil
	}
	switch {
	case a.purposeKind != "":
		return shared.Validation("purpose_kind", "purpose can be assigned to groups only").Reason("PURPOSE_GROUPS_ONLY")
	case a.commodityID == 0:
		return shared.Validation("commodity_id", "commodity is required for a non-group account").Reason("REQUIRED")
	case a.role == shared.RoleInventory && a.warehouseID == 0:
		return shared.Validation("warehouse_id", "warehouse is required for an inventory account").Reason("REQUIRED")
	case (a.role == shared.RoleReceivable || a.role == shared.RolePayable) && a.counterpartyID == 0:
		return shared.Validation("counterparty_id", "counterparty is required for a receivable/payable account").Reason("REQUIRED")
	}
	return nil
}

// Rename меняет наименование.
func (a *Account) Rename(n shared.Name, now shared.DateTime) error {
	if strings.TrimSpace(string(n)) == "" {
		return shared.Validation("name", "name is required").Reason("REQUIRED")
	}
	a.name, a.updatedAt = n, now
	return nil
}

// SetNote меняет примечание.
func (a *Account) SetNote(n shared.Note, now shared.DateTime) { a.note, a.updatedAt = n, now }

// SetPurpose задаёт, меняет или снимает (пустые значения) назначение; только для групп.
// Для автосчёта назначение неизменяемо: смена значения → IMMUTABLE (повтор того же значения допустим).
func (a *Account) SetPurpose(k shared.PurposeKind, id shared.PurposeID, now shared.DateTime) error {
	prevK, prevID := a.purposeKind, a.purposeID
	if a.isAuto && (k != prevK || id != prevID) {
		return shared.NewError(shared.NameImmutable, "назначение автосчёта нельзя менять").With("field", "purpose_kind").Reason("AUTO_PURPOSE_IMMUTABLE")
	}
	a.purposeKind, a.purposeID = k, id
	if err := a.validateShape(); err != nil {
		a.purposeKind, a.purposeID = prevK, prevID
		return err
	}
	a.updatedAt = now
	return nil
}

// Reclassify меняет тип, роль и атрибуты (вызывающий проверил, что проводок нет).
func (a *Account) Reclassify(t shared.AccountType, r shared.AccountRole, c shared.CommodityID, now shared.DateTime) error {
	prev := *a
	a.typ, a.role, a.commodityID = t, r, c
	if err := a.validateShape(); err != nil {
		*a = prev
		return err
	}
	a.updatedAt = now
	return nil
}

// Close закрывает счёт на дату; остаток должен быть нулевым.
func (a *Account) Close(on shared.Date, now shared.DateTime) error {
	switch {
	case a.isGroup:
		return shared.Validation("id", "a group cannot be closed").Reason("GROUP_CANNOT_CLOSE")
	case a.balanceQty != 0 || a.balanceValue != 0:
		return shared.Conflict("account balance is not zero").
			With("balance_qty", int64(a.balanceQty)).With("balance_value", int64(a.balanceValue)).Reason("BALANCE_NOT_ZERO")
	}
	a.closedOn, a.updatedAt = on, now
	return nil
}

// Reopen снимает закрытие.
func (a *Account) Reopen(now shared.DateTime) { a.closedOn, a.updatedAt = 0, now }

// MatchesSystem проверяет, что счёт подходит для системного кода.
func (a *Account) MatchesSystem(b SystemBinding) error {
	if a.role != b.Role || a.typ != b.Type || a.isGroup != b.IsGroup {
		return shared.Validation("account_id", "account role/type/group does not match the system code "+string(b.Code)).Reason("SYSTEM_CODE_MISMATCH").With("code", string(b.Code))
	}
	return nil
}

// setAuto запоминает последние сгенерированные код и имя.
func (a *Account) setAuto(c shared.Code, n shared.Name, now shared.DateTime) {
	a.autoCode, a.autoName, a.updatedAt = c, n, now
}

// place записывает положение в дереве (вызывает AccountTree).
func (a *Account) place(parent shared.AccountID, set shared.NestedSet, full shared.FullCode) {
	a.parentID, a.set, a.fullCode = parent, set, full
}
