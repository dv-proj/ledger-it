package pricing

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Source — источник цены (свободный текст).
type Source string

// Price — цена commodity на дату: qty мин. единиц commodity стоят value мин. единиц базовой валюты.
type Price struct {
	id          shared.PriceID
	commodityID shared.CommodityID
	date        shared.Date
	qty         shared.Quantity
	value       shared.Amount
	source      Source
	createdAt   shared.DateTime
}

// Snapshot — состояние цены как значения.
type Snapshot struct {
	ID          shared.PriceID
	CommodityID shared.CommodityID
	Date        shared.Date
	Qty         shared.Quantity
	Value       shared.Amount
	Source      Source
	CreatedAt   shared.DateTime
}

// NewPrice проверяет цену: commodity и дата заданы, qty > 0, value ≥ 0.
func NewPrice(c shared.CommodityID, d shared.Date, qty shared.Quantity, value shared.Amount, src Source,
	now shared.DateTime) (Price, error) {
	switch {
	case c <= 0:
		return Price{}, shared.Validation("commodity_id", "commodity is required").Reason("REQUIRED")
	case d.IsZero():
		return Price{}, shared.Validation("date", "date is required").Reason("REQUIRED")
	case qty <= 0:
		return Price{}, shared.Validation("qty", "price qty must be positive").Reason("MUST_BE_POSITIVE")
	case value < 0:
		return Price{}, shared.Validation("value", "price value must not be negative").Reason("NOT_NEGATIVE")
	}
	return Price{commodityID: c, date: d, qty: qty, value: value, source: src, createdAt: now}, nil
}

// Restore восстанавливает цену из хранилища.
func Restore(s Snapshot) Price {
	return Price{s.ID, s.CommodityID, s.Date, s.Qty, s.Value, s.Source, s.CreatedAt}
}

// Snapshot возвращает состояние.
func (p Price) Snapshot() Snapshot {
	return Snapshot{p.id, p.commodityID, p.date, p.qty, p.value, p.source, p.createdAt}
}

// Date — дата цены.
func (p Price) Date() shared.Date { return p.date }

// CommodityID — commodity цены.
func (p Price) CommodityID() shared.CommodityID { return p.commodityID }

// ValueOf — рыночная оценка количества: round(q × value / qty), half away from zero.
func (p Price) ValueOf(q shared.Quantity) (shared.Amount, error) {
	return shared.MulDiv(p.value, q, p.qty)
}

// PriceBook — получение цены на дату.
type PriceBook interface {
	// Latest возвращает последнюю цену с date ≤ d или NO_PRICE.
	Latest(ctx context.Context, c shared.CommodityID, d shared.Date) (Price, error)
}

// Filter — фильтр списка цен (нулевые значения = без ограничения).
type Filter struct {
	CommodityID shared.CommodityID
	From, To    shared.Date
}

// Repository — хранилище цен.
type Repository interface {
	PriceBook
	// Upsert записывает цену по (commodity, date) и возвращает сохранённую.
	Upsert(ctx context.Context, p Price) (Price, error)
	// Delete удаляет цену на дату или NOT_FOUND.
	Delete(ctx context.Context, c shared.CommodityID, d shared.Date) error
	// List возвращает цены по commodity и дате.
	List(ctx context.Context, f Filter) ([]Price, error)
}

// NoPrice — ошибка NO_PRICE для commodity на дату.
func NoPrice(c shared.CommodityID, d shared.Date) error {
	return shared.NewError(shared.NameNoPrice, "no price for commodity %d on or before %d", c, d).
		With("commodity_id", int64(c)).With("date", int32(d)).Reason("NO_PRICE_ON_DATE")
}
