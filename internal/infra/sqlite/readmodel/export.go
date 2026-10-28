package readmodel

import (
	"context"
	"database/sql"
	"errors"
	"iter"

	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// exportBatch — сколько операций читается за один запрос (проводки — одним запросом на пакет).
const exportBatch = 200

// KindsReader читает строки справочной таблицы перечислений (реализует infra/sqlite поверх lookupRepo).
type KindsReader func(ctx context.Context, table shared.LookupTable) ([]export.Kind, error)

// ExportSource — export.Source поверх соединения одной read-транзакции.
type ExportSource struct {
	db       DB
	kinds    KindsReader
	from, to shared.Date
	batchLen int
}

var _ export.Source = (*ExportSource)(nil)

// NewExportSource создаёт источник выгрузки операций с датой в [from, to].
func NewExportSource(db DB, kinds KindsReader, from, to shared.Date) *ExportSource {
	return &ExportSource{db: db, kinds: kinds, from: from, to: to, batchLen: exportBatch}
}

// WithBatch задаёт размер пакета операций (по умолчанию 200; для тестов постраничного чтения).
func (s *ExportSource) WithBatch(n int) *ExportSource {
	s.batchLen = n
	return s
}

// Info возвращает часть сведений, известную БД: версия схемы, язык, базовая валюта, диапазон.
// Версию приложения, формат и момент выгрузки добавляет приложение.
func (s *ExportSource) Info(ctx context.Context) (export.Info, error) {
	info := export.Info{FormatVersion: export.FormatVersion, DateFrom: s.from, DateTo: s.to}
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&info.SchemaVersion); err != nil {
		return info, err
	}
	var base int64
	var lang string
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(base_commodity_id, 0), data_language FROM settings WHERE id = 1").Scan(&base, &lang)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return info, err
	}
	info.Language, info.BaseCommodityID = shared.DataLanguage(lang), shared.CommodityID(base)
	if base != 0 {
		var code string
		if err = s.db.QueryRowContext(ctx, "SELECT code FROM commodities WHERE id = ?", base).Scan(&code); err != nil {
			return info, err
		}
		info.BaseCommodityCode = shared.Code(code)
	}
	return info, nil
}

// Dictionaries загружает справочники целиком.
func (s *ExportSource) Dictionaries(ctx context.Context) (export.Dictionaries, error) {
	var d export.Dictionaries
	steps := []func(context.Context, *export.Dictionaries) error{
		s.accounts, s.commodities, s.warehouses, s.counterparties, s.counterpartyKinds, s.periods, s.kindTables,
	}
	for _, step := range steps {
		if err := step(ctx, &d); err != nil {
			return export.Dictionaries{}, err
		}
	}
	return d, nil
}

// queryAll выполняет запрос и читает все строки через scan (курсор закрывается до следующего запроса).
func queryAll(ctx context.Context, db DB, q string, scan func(Scanner) error, args ...any) error {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *ExportSource) accounts(ctx context.Context, d *export.Dictionaries) error {
	sep := shared.Separator(":")
	var sepText string
	if err := s.db.QueryRowContext(ctx, "SELECT account_separator FROM settings WHERE id = 1").Scan(&sepText); err == nil {
		sep = shared.Separator(sepText)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return queryAll(ctx, s.db, `SELECT id, COALESCE(parent_id,0), lft, rgt, depth, code, full_code, name, type, role, is_group,
		COALESCE(commodity_id,0), COALESCE(counterparty_id,0), COALESCE(warehouse_id,0), COALESCE(purpose_kind,''),
		COALESCE(purpose_id,0), is_auto, COALESCE(auto_code,''), COALESCE(auto_name,''), COALESCE(opened_on,0),
		COALESCE(closed_on,0), COALESCE(note,''), created_at, updated_at FROM accounts ORDER BY lft`, func(sc Scanner) error {
		var a export.Account
		var id, parent, lft, rgt, com, cp, wh, pid, open, closed, created, updated int64
		var depth int32
		var code, full, name, typ, role, pk, ac, an, note string
		var group, auto bool
		if err := sc.Scan(&id, &parent, &lft, &rgt, &depth, &code, &full, &name, &typ, &role, &group, &com, &cp, &wh, &pk, &pid,
			&auto, &ac, &an, &open, &closed, &note, &created, &updated); err != nil {
			return err
		}
		a = export.Account{ID: shared.AccountID(id), ParentID: shared.AccountID(parent), Left: lft, Right: rgt, Depth: depth,
			//nolint:gosec // значение ограничено схемой БД
			Code: shared.Code(code), FullCode: shared.FullCode(full), DisplayCode: shared.FullCode(full).Display(sep),
			Name: shared.Name(name), Type: shared.AccountType(typ), Role: shared.AccountRole(role), IsGroup: group,
			CommodityID: shared.CommodityID(com), CounterpartyID: shared.CounterpartyID(cp), WarehouseID: shared.WarehouseID(wh),
			PurposeKind: shared.PurposeKind(pk), PurposeID: shared.PurposeID(pid), IsAuto: auto, AutoCode: shared.Code(ac),
			//nolint:gosec // значение ограничено схемой БД
			AutoName: shared.Name(an), OpenedOn: shared.Date(open), ClosedOn: shared.Date(closed), Note: shared.Note(note),
			CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated)}
		d.Accounts = append(d.Accounts, a)
		return nil
	})
}

func (s *ExportSource) commodities(ctx context.Context, d *export.Dictionaries) error {
	return queryAll(ctx, s.db, `SELECT id, code, name, kind, unit, scale, COALESCE(default_expense_account_id,0), is_active,
		COALESCE(note,''), created_at, updated_at FROM commodities ORDER BY id`, func(sc Scanner) error {
		var id, acc, created, updated int64
		var scale uint8
		var code, name, kind, unit, note string
		var active bool
		if err := sc.Scan(&id, &code, &name, &kind, &unit, &scale, &acc, &active, &note, &created, &updated); err != nil {
			return err
		}
		d.Commodities = append(d.Commodities, export.Commodity{ID: shared.CommodityID(id), Code: shared.Code(code),
			Name: shared.Name(name), Kind: shared.CommodityKind(kind), Unit: shared.Unit(unit), Scale: shared.Scale(scale),
			DefaultExpenseAccountID: shared.AccountID(acc), IsActive: active, Note: shared.Note(note),
			CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated)})
		return nil
	})
}

func (s *ExportSource) warehouses(ctx context.Context, d *export.Dictionaries) error {
	return queryAll(ctx, s.db, `SELECT id, code, name, is_active, COALESCE(note,''), created_at, updated_at
		FROM warehouses ORDER BY id`, func(sc Scanner) error {
		var id, created, updated int64
		var code, name, note string
		var active bool
		if err := sc.Scan(&id, &code, &name, &active, &note, &created, &updated); err != nil {
			return err
		}
		d.Warehouses = append(d.Warehouses, export.Warehouse{ID: shared.WarehouseID(id), Code: shared.Code(code),
			Name: shared.Name(name), IsActive: active, Note: shared.Note(note), CreatedAt: shared.DateTime(created),
			UpdatedAt: shared.DateTime(updated)})
		return nil
	})
}

func (s *ExportSource) counterparties(ctx context.Context, d *export.Dictionaries) error {
	return queryAll(ctx, s.db, `SELECT id, code, name, kind_id, is_active, COALESCE(note,''), created_at, updated_at
		FROM counterparties ORDER BY id`, func(sc Scanner) error {
		var id, kind, created, updated int64
		var code, name, note string
		var active bool
		if err := sc.Scan(&id, &code, &name, &kind, &active, &note, &created, &updated); err != nil {
			return err
		}
		d.Counterparties = append(d.Counterparties, export.Counterparty{ID: shared.CounterpartyID(id), Code: shared.Code(code),
			Name: shared.Name(name), KindID: shared.CounterpartyKindID(kind), IsActive: active, Note: shared.Note(note),
			CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated)})
		return nil
	})
}

func (s *ExportSource) counterpartyKinds(ctx context.Context, d *export.Dictionaries) error {
	return queryAll(ctx, s.db, "SELECT id, name FROM counterparty_kinds ORDER BY id", func(sc Scanner) error {
		var id int64
		var name string
		if err := sc.Scan(&id, &name); err != nil {
			return err
		}
		d.CounterpartyKinds = append(d.CounterpartyKinds, export.CounterpartyKind{ID: shared.CounterpartyKindID(id), Name: shared.Name(name)})
		return nil
	})
}

func (s *ExportSource) periods(ctx context.Context, d *export.Dictionaries) error {
	return queryAll(ctx, s.db, `SELECT p.id, p.date_from, p.date_to, p.status, COALESCE(p.closed_at,0), COALESCE(p.note,''),
		COALESCE((SELECT MIN(t.id) FROM transactions t WHERE t.kind = 'closing' AND t.period_id = p.id), 0)
		FROM periods p ORDER BY p.date_from`, func(sc Scanner) error {
		var id, from, to, closed, closing int64
		var status, note string
		if err := sc.Scan(&id, &from, &to, &status, &closed, &note, &closing); err != nil {
			return err
		}
		//nolint:gosec // значение ограничено схемой БД
		d.Periods = append(d.Periods, export.Period{ID: shared.PeriodID(id), DateFrom: shared.Date(from), DateTo: shared.Date(to),
			Status: shared.PeriodStatus(status), ClosedAt: shared.DateTime(closed), Note: shared.Note(note),
			ClosingTxnID: shared.TransactionID(closing)})
		return nil
	})
}

func (s *ExportSource) kindTables(ctx context.Context, d *export.Dictionaries) error {
	for _, t := range export.KindTables {
		items, err := s.kinds(ctx, t)
		if err != nil {
			return err
		}
		d.Kinds = append(d.Kinds, export.KindTable{Table: t, Items: items})
	}
	return nil
}

// Transactions читает операции диапазона пакетами по ключу (date, id): курсор закрывается до чтения проводок
// (одно соединение), в памяти — не больше одного пакета.
func (s *ExportSource) Transactions(ctx context.Context) iter.Seq2[export.Transaction, error] {
	return func(yield func(export.Transaction, error) bool) {
		// первый пакет начинается с ключа (from, 0)
		lastDate, lastID := int64(s.from), int64(0)
		for {
			if err := ctx.Err(); err != nil {
				yield(export.Transaction{}, err)
				return
			}
			batch, err := s.batch(ctx, lastDate, lastID)
			if err != nil {
				yield(export.Transaction{}, err)
				return
			}
			if !yieldBatch(ctx, batch, yield) {
				return
			}
			if len(batch) < s.batchLen {
				return
			}
			last := batch[len(batch)-1]
			lastDate, lastID = int64(last.Date), int64(last.ID)
		}
	}
}

// yieldBatch отдаёт операции пакета; false — потребитель остановил обход или контекст отменён.
func yieldBatch(ctx context.Context, batch []export.Transaction, yield func(export.Transaction, error) bool) bool {
	for _, t := range batch {
		if err := ctx.Err(); err != nil {
			yield(export.Transaction{}, err)
			return false
		}
		if !yield(t, nil) {
			return false
		}
	}
	return true
}

// batch читает до exportBatch операций строго после ключа (date, id) вместе с проводками.
func (s *ExportSource) batch(ctx context.Context, date, id int64) ([]export.Transaction, error) {
	var res []export.Transaction
	err := queryAll(ctx, s.db, `SELECT t.id, t.date, t.kind, t.operation_type, COALESCE(t.counterparty_id,0),
		COALESCE(t.description,''), COALESCE(t.reverses_txn_id,0),
		COALESCE(t.period_id, (SELECT p.id FROM periods p WHERE p.date_from <= t.date AND p.date_to >= t.date), 0),
		COALESCE(t.idempotency_key,''), t.created_at, t.updated_at, t.is_draft, COALESCE(t.params,'')
		FROM transactions t WHERE t.date <= ? AND (t.date > ? OR (t.date = ? AND t.id > ?))
		ORDER BY t.date, t.id LIMIT ?`, func(sc Scanner) error {
		var t export.Transaction
		var tid, d, cp, rev, per, created, updated int64
		var kind, op, desc, key, params string
		var draft bool
		if err := sc.Scan(&tid, &d, &kind, &op, &cp, &desc, &rev, &per, &key, &created, &updated, &draft, &params); err != nil {
			return err
		}
		//nolint:gosec // значение ограничено схемой БД
		t = export.Transaction{ID: shared.TransactionID(tid), Date: shared.Date(d), Kind: shared.TransactionKind(kind),
			OperationType: shared.OperationType(op), CounterpartyID: shared.CounterpartyID(cp), Description: shared.Description(desc),
			ReversesID: shared.TransactionID(rev), PeriodID: shared.PeriodID(per), IdempotencyKey: shared.IdempotencyKey(key),
			CreatedAt: shared.DateTime(created), UpdatedAt: shared.DateTime(updated), IsDraft: draft, Params: shared.OperationParams(params)}
		res = append(res, t)
		return nil
	}, int64(s.to), date, date, id, int64(s.batchLen))
	if err != nil || len(res) == 0 {
		return nil, err
	}
	index := make(map[int64]int, len(res))
	ids := make([]any, len(res))
	for i, t := range res {
		index[int64(t.ID)], ids[i] = i, int64(t.ID)
	}
	err = queryAll(ctx, s.db, `SELECT id, txn_id, line_no, date, account_id, commodity_id, qty, value, COALESCE(counterparty_id,0),
		COALESCE(memo,'') FROM postings WHERE txn_id IN (`+placeholders(len(ids))+`) ORDER BY txn_id, line_no`, func(sc Scanner) error {
		var pid, txn, line, d, acc, com, qty, val, cp int64
		var memo string
		if err = sc.Scan(&pid, &txn, &line, &d, &acc, &com, &qty, &val, &cp, &memo); err != nil {
			return err
		}
		i := index[txn]
		//nolint:gosec // значение ограничено схемой БД
		res[i].Postings = append(res[i].Postings, export.Posting{ID: shared.PostingID(pid), LineNo: shared.LineNo(line),
			Date: shared.Date(d), AccountID: shared.AccountID(acc), CommodityID: shared.CommodityID(com), Qty: shared.Quantity(qty),
			Value: shared.Amount(val), CounterpartyID: shared.CounterpartyID(cp), Memo: shared.Memo(memo)})
		return nil
	}, ids...)
	return res, err
}
