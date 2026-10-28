// Package period — агрегат Period (периоды учёта подряд, без разрывов) и построение операции закрытия.
package period

import (
	"context"
	"time"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Unit — единица длины периода в Generate.
type Unit string

// Единицы длины периода.
const (
	UnitDay   Unit = "day"
	UnitWeek  Unit = "week"
	UnitMonth Unit = "month"
)

// MaxSeries — максимум периодов в одном Generate.
const MaxSeries = 1000

// Snapshot — значение периода для чтения.
type Snapshot struct {
	ID       shared.PeriodID
	DateFrom shared.Date
	DateTo   shared.Date
	Status   shared.PeriodStatus
	ClosedAt shared.DateTime
	Note     shared.Note
}

// Period — агрегат «период учёта».
type Period struct{ s Snapshot }

// New создаёт открытый период; даты — реальные, date_from ≤ date_to.
func New(from, to shared.Date, note shared.Note) (*Period, error) {
	for f, d := range map[string]shared.Date{"date_from": from, "date_to": to} {
		if _, err := shared.ParseDate(int32(d)); err != nil {
			if e, ok := shared.AsError(err); ok {
				return nil, e.With("field", f)
			}
			return nil, err
		}
	}
	if from > to {
		return nil, shared.Validation("date_to", "date_to must not be before date_from").Reason("DATE_RANGE_INVERTED")
	}
	return &Period{Snapshot{DateFrom: from, DateTo: to, Status: shared.PeriodOpen, Note: note}}, nil
}

// Restore воссоздаёт период из хранилища.
func Restore(s Snapshot) *Period { return &Period{s} }

// Snapshot возвращает значение периода.
func (p *Period) Snapshot() Snapshot { return p.s }

// ID возвращает идентификатор.
func (p *Period) ID() shared.PeriodID { return p.s.ID }

// Stored присваивает идентификатор после записи.
func (p *Period) Stored(id shared.PeriodID) { p.s.ID = id }

// CheckFollows проверяет стыковку: первый период — любой, следующий — date_from = last.date_to + 1 день.
func (p *Period) CheckFollows(last *Period) error {
	if last == nil {
		return nil
	}
	if want := last.s.DateTo.AddDays(1); p.s.DateFrom != want {
		return shared.Conflict("period must start on %d (the day after the last period ends), got %d", want, p.s.DateFrom).
			With("expected_date_from", int32(want)).Reason("PERIOD_START_GAP")
	}
	return nil
}

// BeginClosing переводит открытый период в closing.
func (p *Period) BeginClosing() error {
	if p.s.Status != shared.PeriodOpen {
		return shared.Conflict("period %d is %s, not open", p.s.ID, p.s.Status).With("status", string(p.s.Status)).Reason("PERIOD_NOT_OPEN")
	}
	p.s.Status = shared.PeriodClosing
	return nil
}

// MarkClosed завершает закрытие.
func (p *Period) MarkClosed(now shared.DateTime) {
	p.s.Status, p.s.ClosedAt = shared.PeriodClosed, now
}

// Reopen возвращает закрытый период в open.
func (p *Period) Reopen() error {
	if p.s.Status != shared.PeriodClosed {
		return shared.Conflict("period %d is %s, not closed", p.s.ID, p.s.Status).With("status", string(p.s.Status)).Reason("PERIOD_NOT_CLOSED")
	}
	p.s.Status, p.s.ClosedAt = shared.PeriodOpen, 0
	return nil
}

// Balance — ненулевой остаток счёта дохода или расхода на дату закрытия.
type Balance struct {
	AccountID   shared.AccountID
	CommodityID shared.CommodityID // commodity счёта (доходы и расходы могут быть не в базовой валюте)
	Qty         shared.Quantity
	Value       shared.Amount
}

// Repository — хранилище периодов, снимков остатков и данных закрытия (реализация в infra).
type Repository interface {
	// Insert записывает период и присваивает id.
	Insert(ctx context.Context, p *Period) error
	// Get возвращает период или NOT_FOUND.
	Get(ctx context.Context, id shared.PeriodID) (*Period, error)
	// List возвращает все периоды по возрастанию даты.
	List(ctx context.Context) ([]*Period, error)
	// Save сохраняет статус и момент закрытия.
	Save(ctx context.Context, p *Period) error
	// Delete удаляет период (снимки удаляются каскадом).
	Delete(ctx context.Context, id shared.PeriodID) error
	// ClosingTxn возвращает операцию closing периода (0 = нет).
	ClosingTxn(ctx context.Context, id shared.PeriodID) (shared.TransactionID, error)
	// ResultBalances возвращает ненулевые остатки (проводки с date ≤ d) листовых счетов income/expense по lft.
	ResultBalances(ctx context.Context, d shared.Date) ([]Balance, error)
	// WriteSnapshots записывает снимок остатков на дату d для всех негрупповых счетов.
	WriteSnapshots(ctx context.Context, id shared.PeriodID, d shared.Date) error
	// DeleteSnapshots удаляет снимки периода.
	DeleteSnapshots(ctx context.Context, id shared.PeriodID) error
}

// ClosingTexts — тексты операции закрытия (язык данных БД выбирает вызывающий).
type ClosingTexts struct {
	Description shared.Description
	ZeroMemo    shared.Memo // примечание проводок обнуления
	ResultMemo  shared.Memo // примечание проводки итога на retained
}

// ClosingTransaction строит операцию закрытия: обнуляет остатки доходов и расходов, итог — на retained.
// nil — нечего закрывать (все остатки нулевые).
func ClosingTransaction(p *Period, base shared.CommodityID, retained shared.AccountID, bals []Balance, now shared.DateTime,
	tx ClosingTexts) (*ledger.Transaction, error) {
	var ps []ledger.Posting
	var sum shared.Amount
	for _, b := range bals {
		if b.Qty == 0 && b.Value == 0 {
			continue
		}
		ps = append(ps, ledger.Posting{AccountID: b.AccountID, CommodityID: b.CommodityID, Qty: -b.Qty, Value: -b.Value, Memo: tx.ZeroMemo})
		var err error
		if sum, err = sum.Add(b.Value); err != nil {
			return nil, err
		}
	}
	if len(ps) == 0 {
		return nil, nil //nolint:nilnil // nil без ошибки — нечего закрывать
	}
	if sum != 0 {
		ps = append(ps, ledger.Posting{AccountID: retained, CommodityID: base, Qty: shared.Quantity(sum), Value: sum, Memo: tx.ResultMemo})
	}
	h := ledger.Header{Date: p.s.DateTo, Kind: shared.KindClosing, OperationType: shared.OperationPeriodClosing,
		PeriodID: p.s.ID, Description: tx.Description, CreatedAt: now}
	return ledger.NewTransaction(h, ps, base)
}

// Series разбивает серию на count подряд идущих интервалов длиной step×unit, начиная с start.
func Series(start shared.Date, unit Unit, step, count int32) ([][2]shared.Date, error) {
	if _, err := shared.ParseDate(int32(start)); err != nil {
		return nil, shared.Validation("start", "invalid date, want YYYYMMDD").Reason("INVALID_DATE")
	}
	if step == 0 {
		step = 1
	}
	switch {
	case step < 0:
		return nil, shared.Validation("step", "step must be positive").Reason("MUST_BE_POSITIVE")
	case count < 1 || count > MaxSeries:
		return nil, shared.Validation("count", "count must be between 1 and 1000").Reason("COUNT_OUT_OF_RANGE")
	}
	next := func(i int32) (shared.Date, error) { // начало i-го периода
		n := int(i) * int(step)
		switch unit {
		case UnitDay:
			return start.AddDays(n), nil
		case UnitWeek:
			return start.AddDays(7 * n), nil
		case UnitMonth:
			return addMonths(start, n), nil
		}
		return 0, shared.Validation("unit", "unit must be day, week or month").Reason("UNIT_INVALID")
	}
	res := make([][2]shared.Date, 0, count)
	from, err := next(0)
	if err != nil {
		return nil, err
	}
	for i := int32(1); i <= count; i++ {
		nx, _ := next(i)
		res = append(res, [2]shared.Date{from, nx.AddDays(-1)})
		from = nx
	}
	return res, nil
}

// addMonths сдвигает дату на n месяцев; день месяца усекается до длины месяца (31 января + 1 месяц = 28/29 февраля).
func addMonths(d shared.Date, n int) shared.Date {
	y, m, day := int(d/10000), int(d/100%100), int(d%100)
	total := y*12 + (m - 1) + n
	y, m = total/12, total%12+1
	last := time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		day = last
	}
	return shared.Date(y*10000 + m*100 + day) //nolint:gosec // год ограничен ParseDate
}
