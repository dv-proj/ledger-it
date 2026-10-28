package chart

import (
	"context"
	"slices"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// AutoAccounts — доменный сервис «найти или создать» автосчетов и пересчёта их кодов (domain/chart/README.md).
type AutoAccounts struct {
	d    Deps
	tree *AccountTree
	sep  shared.Separator
	now  shared.DateTime
	note func(kind shared.PurposeKind, group bool) shared.Note // примечание создаваемого автосчёта (nil = пусто)
}

// NewAutoAccounts создаёт сервис; sep — текущий разделитель, now — момент создания счетов.
func NewAutoAccounts(d Deps, sep shared.Separator, now shared.DateTime) *AutoAccounts {
	return &AutoAccounts{d: d, tree: NewAccountTree(d.Accounts), sep: sep, now: now}
}

// WithNotes задаёт примечания создаваемых автосчетов (group — счёт-группа объекта).
func (s *AutoAccounts) WithNotes(f func(kind shared.PurposeKind, group bool) shared.Note) *AutoAccounts {
	s.note = f
	return s
}

func (s *AutoAccounts) noteOf(kind shared.PurposeKind, group bool) shared.Note {
	if s.note == nil {
		return ""
	}
	return s.note(kind, group)
}

// InventoryAccount находит или создаёт счёт запасов (склад, commodity).
func (s *AutoAccounts) InventoryAccount(ctx context.Context, w shared.WarehouseID, c shared.CommodityID) (*Account, error) {
	a, err := s.d.Accounts.FindInventory(ctx, w, c)
	if !shared.IsNotFound(err) {
		return a, err
	}
	return s.create(ctx, shared.PurposeWarehouse, shared.PurposeID(w), c)
}

// DebtAccount находит или создаёт долговой счёт (роль receivable/payable, контрагент, commodity).
func (s *AutoAccounts) DebtAccount(ctx context.Context, role shared.AccountRole, cp shared.CounterpartyID, c shared.CommodityID) (*Account, error) {
	var kind shared.PurposeKind
	switch role {
	case shared.RoleReceivable:
		kind = shared.PurposeDebtor
	case shared.RolePayable:
		kind = shared.PurposeCreditor
	default:
		return nil, shared.Validation("role", "debt account role must be receivable or payable")
	}
	a, err := s.d.Accounts.FindDebt(ctx, role, cp, c)
	if !shared.IsNotFound(err) {
		return a, err
	}
	return s.create(ctx, kind, shared.PurposeID(cp), c)
}

// codeSet возвращает функцию «код занят среди детей parent» (кроме except).
func (s *AutoAccounts) taken(ctx context.Context, parent shared.AccountID, except shared.AccountID) (func(shared.Code) bool, error) {
	sibs, err := s.d.Accounts.Siblings(ctx, parent)
	if err != nil {
		return nil, err
	}
	return func(c shared.Code) bool { return hasCode(sibs, c, except) }, nil
}

func (s *AutoAccounts) create(ctx context.Context, kind shared.PurposeKind, id shared.PurposeID, c shared.CommodityID) (*Account, error) {
	p, err := s.d.Purposes.Get(ctx, kind)
	if err != nil {
		return nil, err
	}
	obj, err := s.d.Subjects.Subject(ctx, p.refTable, id)
	if err != nil {
		return nil, err
	}
	cm, err := s.d.Subjects.Subject(ctx, shared.RefCommodities, shared.PurposeID(c))
	if err != nil {
		return nil, err
	}
	pv, err := p.render(dataOf(obj, nil), dataOf(obj, &cm), s.sep)
	if err != nil {
		return nil, err
	}
	// родитель листа: группа объекта (существующая или новая) либо системная группа
	var parent shared.AccountID
	group, err := s.d.Accounts.FindByPurpose(ctx, kind, id)
	switch {
	case err == nil:
		parent = group.id
	case !shared.IsNotFound(err):
		return nil, err
	default:
		sys, err := NewSystemAccounts(s.d.Accounts, s.d.System).Resolve(ctx, p.parentCode)
		if err != nil {
			return nil, err
		}
		parent = sys
		if p.HasGroup() {
			g, err := s.insert(ctx, sys, NewAccountParams{
				Type: p.itemType, Role: shared.RoleGroup, IsGroup: true, PurposeKind: kind, PurposeID: id, Note: s.noteOf(kind, true),
			}, pv.GroupCode, pv.GroupName)
			if err != nil {
				return nil, err
			}
			parent = g.id
		}
	}
	return s.insert(ctx, parent, NewAccountParams{
		Type: p.itemType, Role: p.itemRole, CommodityID: c,
		WarehouseID:    shared.WarehouseID(idIf(p.refTable == shared.RefWarehouses, id)),
		CounterpartyID: shared.CounterpartyID(idIf(p.refTable == shared.RefCounterparties, id)), Note: s.noteOf(kind, false),
	}, pv.ItemCode, pv.ItemName)
}

func idIf(cond bool, id shared.PurposeID) shared.PurposeID {
	if cond {
		return id
	}
	return 0
}

// insert создаёт автосчёт в группе parent с уникальным кодом.
func (s *AutoAccounts) insert(ctx context.Context, parent shared.AccountID, p NewAccountParams, code shared.Code, name shared.Name) (*Account, error) {
	taken, err := s.taken(ctx, parent, 0)
	if err != nil {
		return nil, err
	}
	code = UniqueCode(code, taken)
	p.ParentID, p.Code, p.Name, p.IsAuto, p.AutoCode, p.AutoName = parent, code, name, true, code, name
	p.Separator, p.Now = s.sep, s.now
	a, err := NewAccount(p)
	if err != nil {
		return nil, err
	}
	if err := s.tree.Insert(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// Regenerated — автосчёт, у которого пересчитаны код и/или наименование.
type Regenerated struct {
	AccountID   shared.AccountID
	OldFullCode shared.FullCode
	NewFullCode shared.FullCode
}

// Regenerate пересчитывает автосчета, зависящие от объекта (ref, id) после смены его кода или имени.
// Значения, правленные вручную (code != auto_code, name != auto_name), не трогаются.
func (s *AutoAccounts) Regenerate(ctx context.Context, ref shared.RefTable, id shared.PurposeID) ([]Regenerated, error) {
	purposes, err := s.d.Purposes.List(ctx)
	if err != nil {
		return nil, err
	}
	var ids []shared.AccountID
	for _, p := range purposes {
		if p.refTable != ref {
			continue
		}
		gs, err := s.d.Accounts.AutoGroups(ctx, p.kind, id)
		if err != nil {
			return nil, err
		}
		ids = append(ids, gs...)
	}
	ls, err := s.d.Accounts.AutoLeaves(ctx, ref, id)
	if err != nil {
		return nil, err
	}
	ids = append(ids, ls...)
	slices.Sort(ids)
	ids = slices.Compact(ids)

	type before struct {
		full shared.FullCode
		done bool
	}
	old := make(map[shared.AccountID]*before, len(ids))
	for _, aid := range ids {
		a, err := s.d.Accounts.Get(ctx, aid)
		if err != nil {
			return nil, err
		}
		old[aid] = &before{full: a.fullCode}
	}
	for _, aid := range ids {
		a, err := s.d.Accounts.Get(ctx, aid) // заново: родитель мог переименоваться
		if err != nil {
			return nil, err
		}
		changed, err := s.regenerateOne(ctx, a, purposes)
		if err != nil {
			return nil, err
		}
		old[aid].done = changed
	}
	var res []Regenerated
	for _, aid := range ids {
		a, err := s.d.Accounts.Get(ctx, aid)
		if err != nil {
			return nil, err
		}
		if old[aid].done || old[aid].full != a.fullCode {
			res = append(res, Regenerated{aid, old[aid].full, a.fullCode})
		}
	}
	return res, nil
}

// regenerateOne пересчитывает один автосчёт; возвращает, изменились ли код или имя.
func (s *AutoAccounts) regenerateOne(ctx context.Context, a *Account, purposes []*Purpose) (bool, error) {
	var p *Purpose
	for _, c := range purposes {
		if (a.isGroup && c.kind == a.purposeKind) || (!a.isGroup && c.itemRole == a.role) {
			p = c
		}
	}
	if p == nil || (a.isGroup && !p.HasGroup()) {
		return false, nil
	}
	obj, err := s.d.Subjects.Subject(ctx, p.refTable, a.objectID(p))
	if err != nil {
		return false, err
	}
	data := dataOf(obj, nil)
	var codeTpl, nameTpl CodeTemplate
	if a.isGroup {
		codeTpl, nameTpl = *p.groupCode, *p.groupName
	} else {
		cm, err := s.d.Subjects.Subject(ctx, shared.RefCommodities, shared.PurposeID(a.commodityID))
		if err != nil {
			return false, err
		}
		data = dataOf(obj, &cm)
		codeTpl, nameTpl = p.itemCode, p.itemName
	}
	changed := false
	newCode, newName := a.autoCode, a.autoName
	if a.autoCode != "" && a.code == a.autoCode { // код не правили вручную
		base, err := NormalizeCode(codeTpl.Render(data), s.sep)
		if err != nil {
			return false, err
		}
		taken, err := s.taken(ctx, a.parentID, a.id)
		if err != nil {
			return false, err
		}
		if newCode = UniqueCode(base, taken); newCode != a.code {
			if err := s.tree.ChangeCode(ctx, a, newCode); err != nil {
				return false, err
			}
			changed = true
		}
	}
	nameChanged := false
	if a.name == a.autoName { // имя не правили вручную
		if n := NormalizeName(nameTpl.Render(data)); n != a.name && n != "" {
			a.name, newName, nameChanged = n, n, true
		}
	}
	if changed || nameChanged || newCode != a.autoCode {
		a.setAuto(newCode, newName, s.now)
		if err := s.d.Accounts.Save(ctx, a); err != nil {
			return false, err
		}
	}
	return changed || nameChanged, nil
}

// objectID возвращает id объекта назначения: у группы purpose_id, у листа — склад или контрагент.
func (a *Account) objectID(p *Purpose) shared.PurposeID {
	switch {
	case a.isGroup:
		return a.purposeID
	case p.refTable == shared.RefWarehouses:
		return shared.PurposeID(a.warehouseID)
	}
	return shared.PurposeID(a.counterpartyID)
}
