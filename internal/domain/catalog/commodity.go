package catalog

import (
	"context"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func requireText(field, v string) error {
	if strings.TrimSpace(v) == "" {
		return shared.Validation(field, field+" is required").Reason("REQUIRED")
	}
	return nil
}

// Commodity — единица учёта: валюта, товар, имущество, ценная бумага.
type Commodity struct {
	id                      shared.CommodityID
	code                    shared.Code
	name                    shared.Name
	kind                    shared.CommodityKind
	unit                    shared.Unit
	scale                   shared.Scale
	defaultExpenseAccountID shared.AccountID
	active                  bool
	note                    shared.Note
	createdAt, updatedAt    shared.DateTime
}

// CommoditySnapshot — состояние commodity как значения.
type CommoditySnapshot struct {
	ID                      shared.CommodityID
	Code                    shared.Code
	Name                    shared.Name
	Kind                    shared.CommodityKind
	Unit                    shared.Unit
	Scale                   shared.Scale
	DefaultExpenseAccountID shared.AccountID
	Active                  bool
	Note                    shared.Note
	CreatedAt, UpdatedAt    shared.DateTime
}

// RestoreCommodity восстанавливает агрегат из хранилища.
func RestoreCommodity(s CommoditySnapshot) *Commodity {
	return &Commodity{s.ID, s.Code, s.Name, s.Kind, s.Unit, s.Scale, s.DefaultExpenseAccountID, s.Active, s.Note, s.CreatedAt, s.UpdatedAt}
}

// NewCommodityParams — данные для создания.
type NewCommodityParams struct {
	Code                    shared.Code
	Name                    shared.Name
	Kind                    shared.CommodityKind
	Unit                    shared.Unit
	Scale                   shared.Scale
	DefaultExpenseAccountID shared.AccountID
	Note                    shared.Note
	Now                     shared.DateTime
}

// NewCommodity создаёт активную commodity.
func NewCommodity(p NewCommodityParams) (*Commodity, error) {
	if _, err := shared.NewCode(string(p.Code)); err != nil {
		return nil, err
	}
	for field, v := range map[string]string{"name": string(p.Name), "kind": string(p.Kind), "unit": string(p.Unit)} {
		if err := requireText(field, v); err != nil {
			return nil, err
		}
	}
	return &Commodity{code: p.Code, name: p.Name, kind: p.Kind, unit: p.Unit, scale: p.Scale,
		defaultExpenseAccountID: p.DefaultExpenseAccountID, active: true, note: p.Note, createdAt: p.Now, updatedAt: p.Now}, nil
}

// Snapshot возвращает состояние.
func (c *Commodity) Snapshot() CommoditySnapshot {
	return CommoditySnapshot{
		c.id, c.code, c.name, c.kind, c.unit, c.scale, c.defaultExpenseAccountID, c.active, c.note, c.createdAt, c.updatedAt,
	}
}

// CommodityPatch — изменение полей (nil = не менять).
type CommodityPatch struct {
	Code                    *shared.Code
	Name                    *shared.Name
	Kind                    *shared.CommodityKind
	Unit                    *shared.Unit
	Scale                   *shared.Scale
	DefaultExpenseAccountID *shared.AccountID
	Active                  *bool
	Note                    *shared.Note
}

// Update применяет патч. inUse — есть проводки или цены (тогда scale менять нельзя).
// Возвращает true, если изменились код или наименование (нужен пересчёт автосчетов).
func (c *Commodity) Update(p CommodityPatch, inUse bool, now shared.DateTime) (bool, error) {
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
	if p.Unit != nil {
		next.unit = *p.Unit
	}
	if p.Scale != nil {
		next.scale = *p.Scale
	}
	if p.DefaultExpenseAccountID != nil {
		next.defaultExpenseAccountID = *p.DefaultExpenseAccountID
	}
	if p.Active != nil {
		next.active = *p.Active
	}
	if p.Note != nil {
		next.note = *p.Note
	}
	for field, v := range map[string]string{"name": string(next.name), "kind": string(next.kind), "unit": string(next.unit)} {
		if err := requireText(field, v); err != nil {
			return false, err
		}
	}
	if next.scale != c.scale && inUse {
		return false, shared.Conflict("scale cannot be changed: the commodity has postings or prices").With("field", "scale").Reason("SCALE_FROZEN")
	}
	renamed := next.code != c.code || next.name != c.name
	next.updatedAt = now
	*c = next
	return renamed, nil
}

// CommodityFilter — фильтр списка.
type CommodityFilter struct {
	Kind       shared.CommodityKind
	Query      string // подстрока кода или имени
	ActiveOnly bool
}

// CommodityRepository — репозиторий commodity.
type CommodityRepository interface {
	Insert(ctx context.Context, c *Commodity) (shared.CommodityID, error)
	Save(ctx context.Context, c *Commodity) error
	Get(ctx context.Context, id shared.CommodityID) (*Commodity, error)
	GetByCode(ctx context.Context, code shared.Code) (*Commodity, error)
	List(ctx context.Context, f CommodityFilter) ([]*Commodity, error)
	// InUse — есть ли проводки или цены в этой commodity.
	InUse(ctx context.Context, id shared.CommodityID) (bool, error)
}

// SetID присваивает id после вставки (вызывает сценарий).
func (c *Commodity) SetID(id shared.CommodityID) { c.id = id }
