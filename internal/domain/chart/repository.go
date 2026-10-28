package chart

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/domain/shared/tree"
)

// Filter — фильтр выборки счетов (нулевые значения = без фильтра).
type Filter struct {
	Type           shared.AccountType
	Role           shared.AccountRole
	CommodityID    shared.CommodityID
	CounterpartyID shared.CounterpartyID
	WarehouseID    shared.WarehouseID
	PurposeKind    shared.PurposeKind
	PurposeID      shared.PurposeID
	IsAuto         *bool
	SubtreeOf      shared.AccountID
	IncludeClosed  bool
	IncludeGroups  bool
}

// AttachSpec — параметры возврата вынесенного поддерева на место (см. tree.MovePlan).
type AttachSpec struct {
	Root       shared.AccountID
	Parent     shared.AccountID // 0 = корень
	Code       shared.Code
	Offset     int64
	DepthDelta int32
}

// Row — узел дерева вместе с хранимым полным кодом.
type Row struct {
	tree.Node[shared.AccountID]
	FullCode shared.FullCode
}

// Repository — репозиторий агрегата Account (реализация в infra) и примитивы nested sets.
type Repository interface {
	// Get возвращает счёт или NOT_FOUND.
	Get(ctx context.Context, id shared.AccountID) (*Account, error)
	// GetByFullCode ищет по хранимому полному коду или NOT_FOUND.
	GetByFullCode(ctx context.Context, code shared.FullCode) (*Account, error)
	// List возвращает счета по фильтру в порядке lft.
	List(ctx context.Context, f Filter) ([]*Account, error)
	// Insert вставляет счёт и возвращает его id.
	Insert(ctx context.Context, a *Account) (shared.AccountID, error)
	// Save сохраняет не-деревянные поля (имя, тип, роль, атрибуты, назначение, auto, даты, примечание).
	Save(ctx context.Context, a *Account) error
	// Delete удаляет строку счёта.
	Delete(ctx context.Context, id shared.AccountID) error

	// Поиск по атрибутам и назначению (NOT_FOUND, если нет).
	FindInventory(ctx context.Context, w shared.WarehouseID, c shared.CommodityID) (*Account, error)
	FindDebt(ctx context.Context, role shared.AccountRole, cp shared.CounterpartyID, c shared.CommodityID) (*Account, error)
	FindByPurpose(ctx context.Context, k shared.PurposeKind, id shared.PurposeID) (*Account, error)
	// AutoGroups — автосозданные группы с назначением (k, id); AutoLeaves — автосозданные листья, ссылающиеся на объект.
	AutoGroups(ctx context.Context, k shared.PurposeKind, id shared.PurposeID) ([]shared.AccountID, error)
	AutoLeaves(ctx context.Context, ref shared.RefTable, id shared.PurposeID) ([]shared.AccountID, error)

	// HasPostings — есть ли проводки по счёту; IsReferenced — ссылаются ли на счёт системные коды или commodities.
	HasPostings(ctx context.Context, id shared.AccountID) (bool, error)
	IsReferenced(ctx context.Context, id shared.AccountID) (bool, error)

	// Siblings — прямые дети parent (0 = корни) по lft. Rows — все узлы по lft.
	Siblings(ctx context.Context, parent shared.AccountID) ([]tree.Node[shared.AccountID], error)
	Rows(ctx context.Context) ([]Row, error)
	// Shift сдвигает lft/rgt (см. tree.Shift); Detach выносит поддерево в отрицательную область;
	// Attach возвращает его на место и задаёт родителя/код корня; RewriteFullCodes подменяет префикс full_code в поддереве.
	Shift(ctx context.Context, s tree.Shift) error
	Detach(ctx context.Context, subtree shared.NestedSet) error
	Attach(ctx context.Context, a AttachSpec) error
	RewriteFullCodes(ctx context.Context, subtree shared.NestedSet, oldPrefix, newPrefix shared.FullCode) error
	// ApplyLayout записывает пересчитанное положение узлов (RebuildTree).
	ApplyLayout(ctx context.Context, rows []Row) error
}

// SystemBinding — системный код и привязанный к нему счёт (0 = не привязан).
type SystemBinding struct {
	Code      shared.SystemAccountCode
	Name      shared.Name
	Role      shared.AccountRole
	Type      shared.AccountType
	IsGroup   bool
	AccountID shared.AccountID
}

// SystemAccountRepository — привязка системных кодов к счетам.
type SystemAccountRepository interface {
	List(ctx context.Context) ([]SystemBinding, error)
	// Get возвращает привязку или NOT_FOUND для неизвестного кода.
	Get(ctx context.Context, code shared.SystemAccountCode) (SystemBinding, error)
	Bind(ctx context.Context, code shared.SystemAccountCode, id shared.AccountID) error
}

// PurposeRepository — виды назначения и их шаблоны.
type PurposeRepository interface {
	List(ctx context.Context) ([]*Purpose, error)
	Get(ctx context.Context, k shared.PurposeKind) (*Purpose, error)
	Save(ctx context.Context, p *Purpose, now shared.DateTime) error
}

// Subject — объект, на который указывает назначение (склад, контрагент) или commodity: данные для шаблонов.
type Subject struct {
	ID   shared.PurposeID
	Code shared.Code
	Name shared.Name
}

// SubjectSource читает объекты справочников для рендера шаблонов.
type SubjectSource interface {
	// Subject возвращает объект или NOT_FOUND.
	Subject(ctx context.Context, ref shared.RefTable, id shared.PurposeID) (Subject, error)
}

// Deps — зависимости доменных сервисов плана счетов (репозитории одной транзакции).
type Deps struct {
	Accounts Repository
	Purposes PurposeRepository
	System   SystemAccountRepository
	Subjects SubjectSource
}
