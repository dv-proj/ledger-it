package catalog

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Warehouse — склад: место хранения товаров и имущества.
type Warehouse struct {
	id                   shared.WarehouseID
	code                 shared.Code
	name                 shared.Name
	active               bool
	note                 shared.Note
	createdAt, updatedAt shared.DateTime
}

// WarehouseSnapshot — состояние склада как значения.
type WarehouseSnapshot struct {
	ID                   shared.WarehouseID
	Code                 shared.Code
	Name                 shared.Name
	Active               bool
	Note                 shared.Note
	CreatedAt, UpdatedAt shared.DateTime
}

// RestoreWarehouse восстанавливает агрегат из хранилища.
func RestoreWarehouse(s WarehouseSnapshot) *Warehouse {
	return &Warehouse{s.ID, s.Code, s.Name, s.Active, s.Note, s.CreatedAt, s.UpdatedAt}
}

// Snapshot возвращает состояние.
func (w *Warehouse) Snapshot() WarehouseSnapshot {
	return WarehouseSnapshot{w.id, w.code, w.name, w.active, w.note, w.createdAt, w.updatedAt}
}

// SetID присваивает id после вставки.
func (w *Warehouse) SetID(id shared.WarehouseID) { w.id = id }

// NewWarehouse создаёт активный склад.
func NewWarehouse(code shared.Code, name shared.Name, note shared.Note, now shared.DateTime) (*Warehouse, error) {
	if _, err := shared.NewCode(string(code)); err != nil {
		return nil, err
	}
	if err := requireText("name", string(name)); err != nil {
		return nil, err
	}
	return &Warehouse{code: code, name: name, active: true, note: note, createdAt: now, updatedAt: now}, nil
}

// WarehousePatch — изменение полей (nil = не менять).
type WarehousePatch struct {
	Code   *shared.Code
	Name   *shared.Name
	Active *bool
	Note   *shared.Note
}

// Update применяет патч; true — изменились код или наименование (нужен пересчёт автосчетов).
func (w *Warehouse) Update(p WarehousePatch, now shared.DateTime) (bool, error) {
	next := *w
	if p.Code != nil {
		if _, err := shared.NewCode(string(*p.Code)); err != nil {
			return false, err
		}
		next.code = *p.Code
	}
	if p.Name != nil {
		next.name = *p.Name
	}
	if p.Active != nil {
		next.active = *p.Active
	}
	if p.Note != nil {
		next.note = *p.Note
	}
	if err := requireText("name", string(next.name)); err != nil {
		return false, err
	}
	renamed := next.code != w.code || next.name != w.name
	next.updatedAt = now
	*w = next
	return renamed, nil
}

// WarehouseFilter — фильтр списка складов.
type WarehouseFilter struct {
	Query      string
	ActiveOnly bool
}

// WarehouseRepository — репозиторий складов.
type WarehouseRepository interface {
	Insert(ctx context.Context, w *Warehouse) (shared.WarehouseID, error)
	Save(ctx context.Context, w *Warehouse) error
	Get(ctx context.Context, id shared.WarehouseID) (*Warehouse, error)
	GetByCode(ctx context.Context, code shared.Code) (*Warehouse, error)
	List(ctx context.Context, f WarehouseFilter) ([]*Warehouse, error)
}

// Counterparty — контрагент.
type Counterparty struct {
	id                   shared.CounterpartyID
	code                 shared.Code
	name                 shared.Name
	kind                 shared.CounterpartyKind
	active               bool
	note                 shared.Note
	createdAt, updatedAt shared.DateTime
}

// CounterpartySnapshot — состояние контрагента как значения.
type CounterpartySnapshot struct {
	ID                   shared.CounterpartyID
	Code                 shared.Code
	Name                 shared.Name
	Kind                 shared.CounterpartyKind
	Active               bool
	Note                 shared.Note
	CreatedAt, UpdatedAt shared.DateTime
}

// RestoreCounterparty восстанавливает агрегат из хранилища.
func RestoreCounterparty(s CounterpartySnapshot) *Counterparty {
	return &Counterparty{s.ID, s.Code, s.Name, s.Kind, s.Active, s.Note, s.CreatedAt, s.UpdatedAt}
}

// Snapshot возвращает состояние.
func (c *Counterparty) Snapshot() CounterpartySnapshot {
	return CounterpartySnapshot{c.id, c.code, c.name, c.kind, c.active, c.note, c.createdAt, c.updatedAt}
}

// SetID присваивает id после вставки.
func (c *Counterparty) SetID(id shared.CounterpartyID) { c.id = id }

// NewCounterparty создаёт активного контрагента.
func NewCounterparty(code shared.Code, name shared.Name, kind shared.CounterpartyKind, note shared.Note, now shared.DateTime) (*Counterparty, error) {
	if _, err := shared.NewCode(string(code)); err != nil {
		return nil, err
	}
	if err := requireText("name", string(name)); err != nil {
		return nil, err
	}
	if err := requireText("kind", string(kind)); err != nil {
		return nil, err
	}
	return &Counterparty{code: code, name: name, kind: kind, active: true, note: note, createdAt: now, updatedAt: now}, nil
}

// CounterpartyPatch — изменение полей (nil = не менять).
type CounterpartyPatch struct {
	Code   *shared.Code
	Name   *shared.Name
	Kind   *shared.CounterpartyKind
	Active *bool
	Note   *shared.Note
}

// Update применяет патч; true — изменились код или наименование (нужен пересчёт автосчетов).
func (c *Counterparty) Update(p CounterpartyPatch, now shared.DateTime) (bool, error) {
	next := *c
	if p.Code != nil {
		if _, err := shared.NewCode(string(*p.Code)); err != nil {
			return false, err
		}
		next.code = *p.Code
	}
	if p.Name != nil {
		next.name = *p.Name
	}
	if p.Kind != nil {
		next.kind = *p.Kind
	}
	if p.Active != nil {
		next.active = *p.Active
	}
	if p.Note != nil {
		next.note = *p.Note
	}
	if err := requireText("name", string(next.name)); err != nil {
		return false, err
	}
	if err := requireText("kind", string(next.kind)); err != nil {
		return false, err
	}
	renamed := next.code != c.code || next.name != c.name
	next.updatedAt = now
	*c = next
	return renamed, nil
}

// CounterpartyFilter — фильтр списка контрагентов.
type CounterpartyFilter struct {
	Kind       shared.CounterpartyKind
	Query      string
	ActiveOnly bool
}

// CounterpartyRepository — репозиторий контрагентов.
type CounterpartyRepository interface {
	Insert(ctx context.Context, c *Counterparty) (shared.CounterpartyID, error)
	Save(ctx context.Context, c *Counterparty) error
	Get(ctx context.Context, id shared.CounterpartyID) (*Counterparty, error)
	GetByCode(ctx context.Context, code shared.Code) (*Counterparty, error)
	List(ctx context.Context, f CounterpartyFilter) ([]*Counterparty, error)
}

// CounterpartyKind — вид контрагента (редактируемый справочник: код и наименование).
type CounterpartyKind struct {
	code shared.CounterpartyKind
	name shared.Name
}

// CounterpartyKindSnapshot — состояние вида контрагента как значения.
type CounterpartyKindSnapshot struct {
	Code shared.CounterpartyKind
	Name shared.Name
}

// RestoreCounterpartyKind восстанавливает агрегат из хранилища.
func RestoreCounterpartyKind(s CounterpartyKindSnapshot) *CounterpartyKind {
	return &CounterpartyKind{s.Code, s.Name}
}

// Snapshot возвращает состояние.
func (k *CounterpartyKind) Snapshot() CounterpartyKindSnapshot {
	return CounterpartyKindSnapshot{k.code, k.name}
}

// NewCounterpartyKind создаёт вид контрагента.
func NewCounterpartyKind(code shared.Code, name shared.Name) (*CounterpartyKind, error) {
	if _, err := shared.NewCode(string(code)); err != nil {
		return nil, err
	}
	if err := requireText("name", string(name)); err != nil {
		return nil, err
	}
	return &CounterpartyKind{shared.CounterpartyKind(code), name}, nil
}

// Rename меняет наименование (код неизменяем: на него ссылаются контрагенты).
func (k *CounterpartyKind) Rename(name shared.Name) error {
	if err := requireText("name", string(name)); err != nil {
		return err
	}
	k.name = name
	return nil
}

// CounterpartyKindRepository — репозиторий видов контрагентов.
type CounterpartyKindRepository interface {
	Insert(ctx context.Context, k *CounterpartyKind) error
	Save(ctx context.Context, k *CounterpartyKind) error
	Delete(ctx context.Context, code shared.CounterpartyKind) error
	Get(ctx context.Context, code shared.CounterpartyKind) (*CounterpartyKind, error)
	// List возвращает виды по алфавиту наименования.
	List(ctx context.Context) ([]*CounterpartyKind, error)
}
