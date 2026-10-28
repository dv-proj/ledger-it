package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite/readmodel"
)

type txnRepo struct{ q dbtx }

var _ ledger.Repository = txnRepo{}

func (r txnRepo) Insert(ctx context.Context, t *ledger.Transaction) error {
	h := t.Header()
	if err := guardClosing(ctx, r.q, h); err != nil {
		return err
	}
	res, err := r.q.ExecContext(ctx, `INSERT INTO transactions (date, kind, operation_type, counterparty_id, description,
		reverses_txn_id, period_id, idempotency_key, created_at, updated_at, is_draft, params)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		int64(h.Date), string(h.Kind), string(h.OperationType), nz(h.CounterpartyID), nzs(h.Description),
		nz(h.ReversesID), nz(h.PeriodID), nzs(h.IdempotencyKey), int64(h.CreatedAt), int64(h.UpdatedAt), h.Draft, nzs(h.Params))
	if err != nil {
		return mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	return r.insertPostings(ctx, shared.TransactionID(id), t)
}

func (r txnRepo) Update(ctx context.Context, t *ledger.Transaction) error {
	h := t.Header()
	if err := guardClosing(ctx, r.q, h); err != nil {
		return err
	}
	// сначала снимаются старые проводки (триггер trg_postings_ad откатывает остатки): у черновика их быть не должно
	if _, err := r.q.ExecContext(ctx, "DELETE FROM postings WHERE txn_id = ?", int64(t.ID())); err != nil {
		return mapErr(err)
	}
	res, err := r.q.ExecContext(ctx, `UPDATE transactions SET date = ?, kind = ?, operation_type = ?, counterparty_id = ?,
		description = ?, idempotency_key = ?, created_at = ?, updated_at = ?, is_draft = ?, params = ? WHERE id = ?`,
		int64(h.Date), string(h.Kind), string(h.OperationType), nz(h.CounterpartyID), nzs(h.Description), nzs(h.IdempotencyKey),
		int64(h.CreatedAt), int64(h.UpdatedAt), h.Draft, nzs(h.Params), int64(t.ID()))
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return shared.NotFound("transaction", int64(t.ID()))
	}
	return r.insertPostings(ctx, t.ID(), t)
}

// insertPostings записывает проводки операции id и присваивает id (Transaction.Stored).
func (r txnRepo) insertPostings(ctx context.Context, id shared.TransactionID, t *ledger.Transaction) error {
	ps := t.Postings()
	ids := make([]shared.PostingID, len(ps))
	for i, p := range ps {
		res, err := r.q.ExecContext(ctx, `INSERT INTO postings (txn_id, line_no, date, account_id, commodity_id, qty, value,
			counterparty_id, memo) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			int64(id), int64(p.LineNo), int64(t.Date()), int64(p.AccountID), int64(p.CommodityID), int64(p.Qty), int64(p.Value),
			nz(p.CounterpartyID), nzs(p.Memo))
		if err != nil {
			return mapErr(err)
		}
		pid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		ids[i] = shared.PostingID(pid)
	}
	t.Stored(id, ids)
	return nil
}

func (r txnRepo) DraftUpTo(ctx context.Context, d shared.Date) (shared.TransactionID, error) {
	var id int64
	err := r.q.QueryRowContext(ctx, "SELECT COALESCE(MIN(id), 0) FROM transactions WHERE is_draft = 1 AND date <= ?", int64(d)).Scan(&id)
	return shared.TransactionID(id), mapErr(err)
}

func (r txnRepo) one(ctx context.Context, where string, key any, arg any) (*ledger.Transaction, error) {
	ts, err := readmodel.Journal{DB: r.q}.Load(ctx, "WHERE "+where, arg)
	if err != nil {
		return nil, mapErr(err)
	}
	if len(ts) == 0 {
		return nil, shared.NotFound("transaction", key)
	}
	return ts[0], nil
}

func (r txnRepo) Get(ctx context.Context, id shared.TransactionID) (*ledger.Transaction, error) {
	return r.one(ctx, "t.id = ?", int64(id), int64(id))
}

func (r txnRepo) FindByIdempotencyKey(ctx context.Context, key shared.IdempotencyKey) (*ledger.Transaction, error) {
	return r.one(ctx, "t.idempotency_key = ?", string(key), string(key))
}

func (r txnRepo) SaveHeader(ctx context.Context, t *ledger.Transaction) error {
	h := t.Header()
	_, err := r.q.ExecContext(ctx, "UPDATE transactions SET description = ?, counterparty_id = ?, updated_at = ? WHERE id = ?",
		nzs(h.Description), nz(h.CounterpartyID), int64(h.UpdatedAt), int64(t.ID()))
	return mapErr(err)
}

func (r txnRepo) Delete(ctx context.Context, id shared.TransactionID) error {
	// проводки удаляются явно (триггер trg_postings_ad откатывает остатки), затем шапка
	if _, err := r.q.ExecContext(ctx, "DELETE FROM postings WHERE txn_id = ?", int64(id)); err != nil {
		return mapErr(err)
	}
	_, err := r.q.ExecContext(ctx, "DELETE FROM transactions WHERE id = ?", int64(id))
	return mapErr(err)
}

func (r txnRepo) ReversedBy(ctx context.Context, id shared.TransactionID) (shared.TransactionID, error) {
	var rid int64
	err := r.q.QueryRowContext(ctx, "SELECT id FROM transactions WHERE reverses_txn_id = ?", int64(id)).Scan(&rid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return shared.TransactionID(rid), mapErr(err)
}

// ---- остатки на дату ----

type balanceRepo struct{ q dbtx }

var _ ledger.BalanceReader = balanceRepo{}

func (r balanceRepo) BalanceAt(ctx context.Context, acc shared.AccountID, d shared.Date) (ledger.Balance, error) {
	// снимок последнего закрытого периода с date_to ≤ d плюс проводки после него
	q, v, err := readmodel.BalanceAt(ctx, r.q, int64(acc), int64(d))
	return ledger.Balance{Qty: shared.Quantity(q), Value: shared.Amount(v)}, mapErr(err)
}

func (r balanceRepo) HasLaterDecrease(ctx context.Context, acc shared.AccountID, after shared.Date, debitNormal bool) (bool, error) {
	cond := "qty > 0"
	if debitNormal {
		cond = "qty < 0"
	}
	var has bool
	err := r.q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM postings WHERE account_id = ? AND date > ? AND "+cond+")",
		int64(acc), int64(after)).Scan(&has)
	return has, mapErr(err)
}

// ---- цены ----

type priceRepo struct{ q dbtx }

var _ pricing.Repository = priceRepo{}

const priceCols = "id, commodity_id, date, qty, value, COALESCE(source,''), created_at"

func scanPrice(sc readmodel.Scanner) (pricing.Price, error) {
	var id, c, d, q, v, created int64
	var src string
	if err := sc.Scan(&id, &c, &d, &q, &v, &src, &created); err != nil {
		return pricing.Price{}, err
	}
	//nolint:gosec // значение ограничено схемой БД
	return pricing.Restore(pricing.Snapshot{ID: shared.PriceID(id), CommodityID: shared.CommodityID(c), Date: shared.Date(d),
		Qty: shared.Quantity(q), Value: shared.Amount(v), Source: pricing.Source(src), CreatedAt: shared.DateTime(created)}), nil
}

func (r priceRepo) Latest(ctx context.Context, c shared.CommodityID, d shared.Date) (pricing.Price, error) {
	p, err := scanPrice(r.q.QueryRowContext(ctx, "SELECT "+priceCols+
		" FROM prices WHERE commodity_id = ? AND date <= ? ORDER BY date DESC LIMIT 1",
		int64(c), int64(d)))
	if errors.Is(err, sql.ErrNoRows) {
		return pricing.Price{}, pricing.NoPrice(c, d)
	}
	return p, mapErr(err)
}

func (r priceRepo) Upsert(ctx context.Context, p pricing.Price) (pricing.Price, error) {
	s := p.Snapshot()
	_, err := r.q.ExecContext(ctx, `INSERT INTO prices (commodity_id, date, qty, value, source, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (commodity_id, date) DO UPDATE SET qty = excluded.qty, value = excluded.value, source = excluded.source`,
		int64(s.CommodityID), int64(s.Date), int64(s.Qty), int64(s.Value), nzs(s.Source), int64(s.CreatedAt))
	if err != nil {
		return pricing.Price{}, mapErr(err)
	}
	res, err := scanPrice(r.q.QueryRowContext(ctx, "SELECT "+priceCols+" FROM prices WHERE commodity_id = ? AND date = ?",
		int64(s.CommodityID), int64(s.Date)))
	return res, mapErr(err)
}

func (r priceRepo) Delete(ctx context.Context, c shared.CommodityID, d shared.Date) error {
	res, err := r.q.ExecContext(ctx, "DELETE FROM prices WHERE commodity_id = ? AND date = ?", int64(c), int64(d))
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return shared.NotFound("price", [2]int64{int64(c), int64(d)})
	}
	return nil
}

func (r priceRepo) List(ctx context.Context, f pricing.Filter) ([]pricing.Price, error) {
	var conds []string
	var args []any
	if f.CommodityID != 0 {
		conds, args = append(conds, "commodity_id = ?"), append(args, int64(f.CommodityID))
	}
	if f.From != 0 {
		conds, args = append(conds, "date >= ?"), append(args, int64(f.From))
	}
	if f.To != 0 {
		conds, args = append(conds, "date <= ?"), append(args, int64(f.To))
	}
	rows, err := r.q.QueryContext(ctx, "SELECT "+priceCols+" FROM prices"+filterSQL(conds)+" ORDER BY commodity_id, date", args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []pricing.Price
	for rows.Next() {
		p, serr := scanPrice(rows)
		if serr != nil {
			return nil, serr
		}
		res = append(res, p)
	}
	return res, rows.Err()
}
