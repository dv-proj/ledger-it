package readmodel

import (
	"context"
	"strings"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Journal — read-модель журнала операций; Load используется и репозиторием операций.
type Journal struct{ DB DB }

var _ app.JournalReader = Journal{}

const txnCols = `t.id, t.date, t.kind, t.operation_type, COALESCE(t.counterparty_id,0), COALESCE(t.description,''),
	COALESCE(t.reverses_txn_id,0), COALESCE(t.period_id,0), COALESCE(t.idempotency_key,''), t.created_at, t.updated_at,
	t.is_draft, COALESCE(t.params,'')`

// Load читает операции с проводками; tail — WHERE/ORDER/LIMIT для transactions t.
func (j Journal) Load(ctx context.Context, tail string, args ...any) ([]*ledger.Transaction, error) {
	return j.load(ctx, true, tail, args...)
}

func (j Journal) load(ctx context.Context, withPostings bool, tail string, args ...any) ([]*ledger.Transaction, error) {
	rows, err := j.DB.QueryContext(ctx, "SELECT "+txnCols+" FROM transactions t "+tail, args...)
	if err != nil {
		return nil, err
	}
	type head struct {
		id int64
		h  ledger.Header
	}
	var heads []head
	for rows.Next() {
		var id, d, cp, rev, per, created, updated int64
		var kind, op, desc, key, params string
		var draft bool
		if err = rows.Scan(&id, &d, &kind, &op, &cp, &desc, &rev, &per, &key, &created, &updated, &draft, &params); err != nil {
			_ = rows.Close() //nolint:sqlclosecheck // курсор закрывается до следующего запроса
			return nil, err
		}
		//nolint:gosec // значение ограничено схемой БД
		heads = append(heads, head{id, ledger.Header{Date: shared.Date(d), Kind: shared.TransactionKind(kind),
			OperationType: shared.OperationType(op), CounterpartyID: shared.CounterpartyID(cp), Description: shared.Description(desc),
			ReversesID: shared.TransactionID(rev), PeriodID: shared.PeriodID(per), IdempotencyKey: shared.IdempotencyKey(key),
			CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated), Draft: draft, Params: shared.OperationParams(params)}})
	}
	_ = rows.Close() // одно соединение: курсор закрывается до следующего запроса
	if err = rows.Err(); err != nil {
		return nil, err
	}
	postings := map[int64][]ledger.Posting{}
	if withPostings && len(heads) > 0 {
		ids := make([]any, len(heads))
		for i, h := range heads {
			ids[i] = h.id
		}
		prow, qerr := j.DB.QueryContext(ctx, `SELECT id, txn_id, line_no, account_id, commodity_id, qty, value,
			COALESCE(counterparty_id,0), COALESCE(memo,'') FROM postings
			WHERE txn_id IN (`+placeholders(len(ids))+`) ORDER BY txn_id, line_no`, ids...)
		if qerr != nil {
			return nil, qerr
		}
		defer prow.Close()
		for prow.Next() {
			var id, txn, line, acc, c, q, v, cp int64
			var memo string
			if err = prow.Scan(&id, &txn, &line, &acc, &c, &q, &v, &cp, &memo); err != nil {
				return nil, err
			}
			//nolint:gosec // значение ограничено схемой БД
			postings[txn] = append(postings[txn], ledger.Posting{ID: shared.PostingID(id), LineNo: shared.LineNo(line),
				AccountID: shared.AccountID(acc), CommodityID: shared.CommodityID(c), Qty: shared.Quantity(q), Value: shared.Amount(v),
				CounterpartyID: shared.CounterpartyID(cp), Memo: shared.Memo(memo)})
		}
		if err = prow.Err(); err != nil {
			return nil, err
		}
	}
	res := make([]*ledger.Transaction, len(heads))
	for i, h := range heads {
		res[i] = ledger.Restore(shared.TransactionID(h.id), h.h, postings[h.id])
	}
	return res, nil
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

// List — страница журнала по фильтру, date DESC, id DESC.
func (j Journal) List(ctx context.Context, f app.TxnFilter) ([]*ledger.Transaction, int64, error) {
	var conds []string
	var args []any
	add := func(c string, a ...any) { conds, args = append(conds, c), append(args, a...) }
	if f.From != 0 {
		add("t.date >= ?", int64(f.From))
	}
	if f.To != 0 {
		add("t.date <= ?", int64(f.To))
	}
	if f.AccountID != 0 {
		add("EXISTS (SELECT 1 FROM postings p WHERE p.txn_id = t.id AND p.account_id = ?)", int64(f.AccountID))
	}
	if f.CounterpartyID != 0 {
		add("(t.counterparty_id = ? OR EXISTS (SELECT 1 FROM postings p WHERE p.txn_id = t.id AND p.counterparty_id = ?))",
			int64(f.CounterpartyID), int64(f.CounterpartyID))
	}
	if f.OperationType != "" {
		add("t.operation_type = ?", string(f.OperationType))
	}
	if f.Kind != "" {
		add("t.kind = ?", string(f.Kind))
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	var total int64
	if err := j.DB.QueryRowContext(ctx, "SELECT count(*) FROM transactions t "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	p := f.Page.Normalize()
	ts, err := j.load(ctx, f.IncludePostings, where+" ORDER BY t.date DESC, t.id DESC LIMIT ? OFFSET ?",
		append(args, int64(p.Limit), int64(p.Offset))...)
	return ts, total, err
}
