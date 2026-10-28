package ledger

import (
	"context"
	"slices"

	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Line — строка черновика операции.
type Line struct {
	AccountID      shared.AccountID
	Qty            shared.Quantity
	Value          *shared.Amount // nil = вычислить по правилам п. 1.4
	CarryFromLine  shared.LineNo  // >0: взять -value строки с этим номером (перенос стоимости)
	CounterpartyID shared.CounterpartyID
	Memo           shared.Memo
}

// Draft — черновик операции: шапка, строки и правило балансировки разницы оценки.
type Draft struct {
	Date           shared.Date
	Kind           shared.TransactionKind
	OperationType  shared.OperationType
	CounterpartyID shared.CounterpartyID
	Description    shared.Description
	IdempotencyKey shared.IdempotencyKey
	DraftID        shared.TransactionID   // >0: черновик, который заменяет операция (проведение/запись черновика)
	Params         shared.OperationParams // исходные параметры документа
	Lines          []Line
	LineMemos      []shared.Memo            // примечания проводок по порядку; последнее повторяется на остальные пустые
	BalanceTo      shared.SystemAccountCode // счёт для разницы оценки; "" = разница запрещена
	BalanceToLoss  shared.SystemAccountCode // счёт для отрицательной разницы (если отличается)
}

// Предупреждения проведения.
const (
	WarnBackdated     shared.Warning = "BACKDATED_BEFORE_WRITE_OFFS"
	WarnNegativeMoney shared.Warning = "NEGATIVE_MONEY_BALANCE"
)

// Result — итог проведения.
type Result struct {
	Transaction *Transaction
	Warnings    []shared.Warning
	Replayed    bool // возвращена ранее созданная операция по idempotency_key
}

// PostingService — движок проведения: оценка, балансировка, проверки, запись (domain/ledger/README.md).
type PostingService struct {
	base shared.CommodityID
	now  shared.DateTime
}

// NewPostingService создаёт движок; base — базовая валюта, now — момент создания операций.
func NewPostingService(base shared.CommodityID, now shared.DateTime) *PostingService {
	return &PostingService{base: base, now: now}
}

// Post вычисляет value, балансирует, валидирует и сохраняет через репозитории.
// dryRun=true — всё то же, но без записи (возвращает рассчитанную операцию с id = 0).
// DraftID > 0 — проводится этот черновик (id сохраняется).
func (s *PostingService) Post(ctx context.Context, r Repositories, d Draft, dryRun bool) (Result, error) {
	if res, ok, err := s.replay(ctx, r, d); ok || err != nil {
		return res, err
	}
	if _, err := shared.ParseDate(int32(d.Date)); err != nil {
		return Result{}, err
	}
	if len(d.Lines) == 0 {
		return Result{}, shared.Validation("postings", "no lines")
	}
	old, err := s.draft(ctx, r, d)
	if err != nil {
		return Result{}, err
	}
	v := &valuation{s: s, r: r, d: d, accs: map[shared.AccountID]*chart.Account{}, start: map[shared.AccountID]Balance{}}
	ps, err := v.run(ctx)
	if err != nil {
		return Result{}, err
	}
	t, err := NewTransaction(s.header(d), ps, s.base)
	if err != nil {
		return Result{}, err
	}
	warns, err := v.warnings(ctx, ps)
	if err != nil {
		return Result{}, err
	}
	if err := s.store(ctx, r, t, old, dryRun); err != nil {
		return Result{}, err
	}
	return Result{Transaction: t, Warnings: warns}, nil
}

// SaveDraft записывает черновик без проведения: только шапка и параметры документа, строки не оцениваются.
// DraftID > 0 — перезаписывается этот черновик.
func (s *PostingService) SaveDraft(ctx context.Context, r Repositories, d Draft, dryRun bool) (Result, error) {
	if res, ok, err := s.replay(ctx, r, d); ok || err != nil {
		return res, err
	}
	old, err := s.draft(ctx, r, d)
	if err != nil {
		return Result{}, err
	}
	t, err := NewDraft(s.header(d))
	if err != nil {
		return Result{}, err
	}
	if err := s.store(ctx, r, t, old, dryRun); err != nil {
		return Result{}, err
	}
	return Result{Transaction: t}, nil
}

// replay возвращает ранее созданную операцию по ключу идемпотентности.
func (s *PostingService) replay(ctx context.Context, r Repositories, d Draft) (Result, bool, error) {
	if d.IdempotencyKey == "" {
		return Result{}, false, nil
	}
	t, err := r.Transactions.FindByIdempotencyKey(ctx, d.IdempotencyKey)
	if err == nil {
		return Result{Transaction: t, Replayed: true}, true, nil
	} else if !shared.IsNotFound(err) {
		return Result{}, false, err
	}
	return Result{}, false, nil
}

func (s *PostingService) header(d Draft) Header {
	return Header{Date: d.Date, Kind: d.Kind, OperationType: d.OperationType, CounterpartyID: d.CounterpartyID,
		Description: d.Description, IdempotencyKey: d.IdempotencyKey, CreatedAt: s.now, Params: d.Params}
}

// draft загружает заменяемый черновик (nil — новая операция).
func (s *PostingService) draft(ctx context.Context, r Repositories, d Draft) (*Transaction, error) {
	if d.DraftID == 0 {
		return nil, nil
	}
	old, err := r.Transactions.Get(ctx, d.DraftID)
	if err != nil {
		return nil, err
	}
	return old, old.CheckDraft()
}

// store записывает новую операцию или новую версию черновика old.
func (s *PostingService) store(ctx context.Context, r Repositories, t, old *Transaction, dryRun bool) error {
	if old != nil {
		t.Replace(old)
	}
	switch {
	case dryRun:
		return nil
	case old != nil:
		return r.Transactions.Update(ctx, t)
	}
	return r.Transactions.Insert(ctx, t)
}

// valuation — состояние расчёта одной операции.
type valuation struct {
	s     *PostingService
	r     Repositories
	d     Draft
	accs  map[shared.AccountID]*chart.Account
	start map[shared.AccountID]Balance // остатки на дату операции (date ≤ d.Date)
}

// account загружает счёт и проверяет: существует, не группа, открыт на дату, доходы/расходы/капитал — в базовой валюте.
func (v *valuation) account(ctx context.Context, id shared.AccountID, line int) (*chart.Account, error) {
	if a, ok := v.accs[id]; ok {
		return a, nil
	}
	a, err := v.r.Accounts.Get(ctx, id)
	if shared.IsNotFound(err) {
		return nil, shared.Validation("account_id", "account not found").With("line_no", line).With("account_id", int64(id))
	} else if err != nil {
		return nil, err
	}
	switch {
	case a.IsGroup():
		return nil, shared.Validation("account_id", "postings to a group are not allowed").With("reason", "ACCOUNT_IS_GROUP").
			With("line_no", line).With("account_id", int64(id))
	case a.ClosedOn() != 0 && a.ClosedOn() < v.d.Date:
		return nil, shared.NewError(shared.NameAccountClosed, "account %d is closed on %d", id, a.ClosedOn()).
			With("line_no", line).With("account_id", int64(id))
	case a.CommodityID() != v.s.base && (a.Type() == shared.TypeIncome || a.Type() == shared.TypeExpense || a.Type() == shared.TypeEquity):
		return nil, shared.NewError(shared.NameCommodityMismatch, "income, expense and equity accounts must be in the base currency").
			With("line_no", line).With("account_id", int64(id))
	}
	v.accs[id] = a
	return a, nil
}

func (v *valuation) balance(ctx context.Context, id shared.AccountID) (Balance, error) {
	if b, ok := v.start[id]; ok {
		return b, nil
	}
	b, err := v.r.Balances.BalanceAt(ctx, id, v.d.Date)
	if err != nil {
		return Balance{}, err
	}
	v.start[id] = b
	return b, nil
}

// run вычисляет value всех строк и добавляет балансирующую строку.
func (v *valuation) run(ctx context.Context) ([]Posting, error) {
	ps, err := v.postings(ctx)
	if err != nil {
		return nil, err
	}
	if m := v.d.LineMemos; len(m) > 0 { // примечания шапки заполняют только пустые примечания проводок
		for i := range ps {
			if ps[i].Memo == "" {
				ps[i].Memo = m[min(i, len(m)-1)]
			}
		}
	}
	return ps, nil
}

// postings строит проводки по строкам черновика.
func (v *valuation) postings(ctx context.Context) ([]Posting, error) {
	n := len(v.d.Lines)
	lines := slices.Clone(v.d.Lines)
	vals := make([]*shared.Amount, n)
	decrease := make([]bool, n)
	running := map[shared.AccountID]shared.Quantity{} // остаток до текущей строки (по qty)
	for i, l := range lines {
		a, err := v.account(ctx, l.AccountID, i+1)
		if err != nil {
			return nil, err
		}
		if l.CarryFromLine < 0 || int(l.CarryFromLine) > n || int(l.CarryFromLine) == i+1 {
			return nil, shared.Validation("carry_from_line", "carry refers to a missing line").With("line_no", i+1)
		}
		if a.CommodityID() == v.s.base {
			continue
		}
		b, err := v.balance(ctx, a.ID())
		if err != nil {
			return nil, err
		}
		q, ok := running[a.ID()]
		if !ok {
			q = b.Qty
		}
		// уменьшение: знак против остатка; при нулевом остатке — против нормальной стороны счёта (актив в минус,
		// обязательство в плюс), что даст INSUFFICIENT_QTY
		against := (a.Type() == shared.TypeAsset && l.Qty < 0) || (a.Type() == shared.TypeLiability && l.Qty > 0)
		decrease[i] = l.Qty != 0 && ((q != 0 && (l.Qty < 0) != (q < 0)) || (q == 0 && against))
		if decrease[i] && (l.Value != nil || l.CarryFromLine > 0) {
			return nil, shared.Validation("value", "a decreasing line is valued at average cost: value and carry are not allowed").With("line_no", i+1)
		}
		if running[a.ID()], err = q.Add(l.Qty); err != nil {
			return nil, err
		}
	}
	// разрешение строк: уменьшения ждут все предыдущие строки своего счёта, переносы — строку-источник
	for left := n; left > 0; {
		progress := false
		for i := range lines {
			if vals[i] != nil {
				continue
			}
			val, ok, err := v.value(ctx, i, lines, vals, decrease[i])
			if err != nil {
				return nil, err
			}
			if ok {
				vals[i], left, progress = &val, left-1, true
			}
		}
		if !progress && left > 0 {
			return nil, shared.Validation("carry_from_line", "carry chain cannot be resolved")
		}
	}
	ps := make([]Posting, n)
	var sum shared.Amount
	for i, l := range lines {
		a := v.accs[l.AccountID]
		qty := l.Qty
		if a.CommodityID() == v.s.base && qty == 0 {
			qty = shared.Quantity(*vals[i]) // базовая валюта: qty = value (перенос или явная оценка)
		}
		ps[i] = Posting{AccountID: l.AccountID, CommodityID: a.CommodityID(), Qty: qty, Value: *vals[i],
			CounterpartyID: l.CounterpartyID, Memo: l.Memo}
		var err error
		if sum, err = sum.Add(*vals[i]); err != nil {
			return nil, err
		}
	}
	if sum == 0 {
		return ps, nil
	}
	bl, err := v.balancing(ctx, sum, n+1)
	if err != nil {
		return nil, err
	}
	return append(ps, bl), nil
}

// value вычисляет оценку строки i; ok = false — зависимость ещё не вычислена.
func (v *valuation) value(ctx context.Context, i int, lines []Line, vals []*shared.Amount, decrease bool) (shared.Amount, bool, error) {
	l := lines[i]
	a := v.accs[l.AccountID]
	carry := func() (shared.Amount, bool, error) {
		src := vals[l.CarryFromLine-1]
		if src == nil {
			return 0, false, nil
		}
		n, err := src.Neg()
		return n, err == nil, err
	}
	if a.CommodityID() == v.s.base {
		switch {
		case l.Qty != 0:
			if l.Value != nil && *l.Value != shared.AmountOfBase(l.Qty) {
				return 0, false, shared.Validation("value", "qty must equal value in the base currency").With("line_no", i+1)
			}
			return shared.AmountOfBase(l.Qty), true, nil
		case l.Value != nil:
			return *l.Value, true, nil
		case l.CarryFromLine > 0:
			return carry()
		}
		return 0, true, nil
	}
	if decrease {
		// средняя себестоимость по остатку на дату с учётом предыдущих строк этого счёта
		b := v.start[a.ID()]
		for j := 0; j < i; j++ {
			if lines[j].AccountID != a.ID() {
				continue
			}
			if vals[j] == nil {
				return 0, false, nil
			}
			var err error
			if b.Qty, err = b.Qty.Add(lines[j].Qty); err != nil {
				return 0, false, err
			}
			if b.Value, err = b.Value.Add(*vals[j]); err != nil {
				return 0, false, err
			}
		}
		return averageCost(b, l.Qty, i+1)
	}
	switch {
	case l.Value != nil:
		return *l.Value, true, nil
	case l.CarryFromLine > 0:
		return carry()
	}
	p, err := v.r.Prices.Latest(ctx, a.CommodityID(), v.d.Date)
	if err != nil {
		return 0, false, err
	}
	val, err := p.ValueOf(l.Qty)
	return val, err == nil, err
}

// averageCost — оценка уменьшения позиции: |qty| > |Q| → INSUFFICIENT_QTY, |qty| = |Q| → −V, иначе round(V × qty / Q).
func averageCost(b Balance, qty shared.Quantity, line int) (shared.Amount, bool, error) {
	nq, err := qty.Neg()
	if err != nil {
		return 0, false, err
	}
	switch {
	case b.Qty == 0 || (b.Qty > 0 && nq > b.Qty) || (b.Qty < 0 && nq < b.Qty):
		return 0, false, shared.NewError(shared.NameInsufficientQty, "write-off %d exceeds the balance %d", -qty, b.Qty).
			With("line_no", line).With("balance_qty", int64(b.Qty))
	case nq == b.Qty:
		v, err := b.Value.Neg()
		return v, err == nil, err
	}
	v, err := shared.MulDiv(b.Value, qty, b.Qty)
	return v, err == nil, err
}

// balancing строит строку разницы оценки: value = −sum на BalanceTo (доход, value < 0) или BalanceToLoss (value > 0).
func (v *valuation) balancing(ctx context.Context, sum shared.Amount, line int) (Posting, error) {
	val, err := sum.Neg()
	if err != nil {
		return Posting{}, err
	}
	gain, loss := v.d.BalanceTo, v.d.BalanceToLoss
	if loss == "" {
		loss = gain
	}
	if gain == "" {
		gain = loss
	}
	code := gain
	if val > 0 {
		code = loss
	}
	if code == "" {
		return Posting{}, shared.NewError(shared.NameUnbalanced, "SUM(value) = %d, want 0", sum).With("sum", int64(sum))
	}
	id, err := ResolveSystem(ctx, v.r.System, code)
	if err != nil {
		return Posting{}, err
	}
	a, err := v.account(ctx, id, line)
	if err != nil {
		return Posting{}, err
	}
	if a.CommodityID() != v.s.base {
		return Posting{}, shared.NewError(shared.NameCommodityMismatch, "balancing account %s must be in the base currency", code)
	}
	return Posting{AccountID: id, CommodityID: v.s.base, Qty: shared.Quantity(val), Value: val}, nil
}

// warnings: BACKDATED_BEFORE_WRITE_OFFS — у затронутого счёта не в базовой валюте есть более поздние уменьшения;
// NEGATIVE_MONEY_BALANCE — остаток счёта cash/bank на дату операции после неё отрицателен.
func (v *valuation) warnings(ctx context.Context, ps []Posting) ([]shared.Warning, error) {
	var res []shared.Warning
	add := func(w shared.Warning) {
		if !slices.Contains(res, w) {
			res = append(res, w)
		}
	}
	delta := map[shared.AccountID]shared.Quantity{}
	outflow := map[shared.AccountID]bool{}
	var order []shared.AccountID
	for _, p := range ps {
		if _, ok := delta[p.AccountID]; !ok {
			order = append(order, p.AccountID)
		}
		delta[p.AccountID] += p.Qty
		outflow[p.AccountID] = outflow[p.AccountID] || p.Qty < 0
	}
	for _, id := range order {
		a := v.accs[id]
		if a.CommodityID() != v.s.base {
			debit := a.Type() == shared.TypeAsset || a.Type() == shared.TypeExpense
			later, err := v.r.Balances.HasLaterDecrease(ctx, id, v.d.Date, debit)
			if err != nil {
				return nil, err
			}
			if later {
				add(WarnBackdated)
			}
		}
		if (a.Role() == shared.RoleCash || a.Role() == shared.RoleBank) && outflow[id] {
			b, err := v.balance(ctx, id)
			if err != nil {
				return nil, err
			}
			if after, err := b.Qty.Add(delta[id]); err == nil && after < 0 {
				add(WarnNegativeMoney)
			}
		}
	}
	return res, nil
}
