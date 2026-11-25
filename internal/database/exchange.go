package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrExchangeNotFound - обмена валюты с заданным id нет.
var ErrExchangeNotFound = errors.New("exchange not found")

// exchangeSelect - запрос обменов вместе со счетами, валютами и контрагентом; порядок столбцов - как в scanExchange.
const exchangeSelect = `SELECT e.id, e.date_time, e.counterparty_id, cp.full_code, cp.name, e.note, e.ledger_batch_id,
	        fa.id, fa.full_code, fa.name, fc.id, fc.symbol, fc.name, fc.denom, e.from_amount,
	        ta.id, ta.full_code, ta.name, tc.id, tc.symbol, tc.name, tc.denom, e.to_amount
	FROM exchange_table e
	JOIN ledger_accounts fa ON fa.id = e.from_account_id
	JOIN currency fc ON fc.id = fa.currency_id
	JOIN ledger_accounts ta ON ta.id = e.to_account_id
	JOIN currency tc ON tc.id = ta.currency_id
	LEFT JOIN counterparty cp ON cp.id = e.counterparty_id`

// scanExchange читает столбцы exchangeSelect.
func scanExchange(sc scanner, x *ledger.Exchange) error {
	var counterparty, batch sql.NullInt64
	var cpFull, cpName, fromSymbol, toSymbol sql.NullString
	if err := sc.Scan(&x.ID, &x.DateTime, &counterparty, &cpFull, &cpName, &x.Note, &batch,
		&x.FromAccount.ID, &x.FromAccount.FullCode, &x.FromAccount.Name, &x.FromAccount.Currency.ID, &fromSymbol,
		&x.FromAccount.Currency.Name, &x.FromAccount.Currency.Denom, &x.FromAmount,
		&x.ToAccount.ID, &x.ToAccount.FullCode, &x.ToAccount.Name, &x.ToAccount.Currency.ID, &toSymbol,
		&x.ToAccount.Currency.Name, &x.ToAccount.Currency.Denom, &x.ToAmount); err != nil {
		return err
	}
	x.FromAccount.Currency.Symbol, x.ToAccount.Currency.Symbol = fromSymbol.String, toSymbol.String
	x.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(counterparty.Int64), FullCode: cpFull.String,
		Name: cpName.String}
	x.BatchID = ledger.BatchID(batch.Int64)
	x.Posted = batch.Valid
	return nil
}

// queryExchanges читает обмены по условию where (над exchangeSelect, таблица e) по убыванию date_time, затем id.
func queryExchanges(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.Exchange, error) {
	rows, err := q.QueryContext(ctx, exchangeSelect+` WHERE `+where+` ORDER BY e.date_time DESC, e.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list exchanges: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Exchange
	for rows.Next() {
		var x ledger.Exchange
		if err = scanExchange(rows, &x); err != nil {
			return nil, fmt.Errorf("scan exchange: %w", err)
		}
		res = append(res, x)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list exchanges: %w", err)
	}
	return res, nil
}

// readExchange читает один обмен; неизвестный id - ErrExchangeNotFound.
func readExchange(ctx context.Context, q rowsQueryer, id ledger.ExchangeID) (ledger.Exchange, error) {
	list, err := queryExchanges(ctx, q, `e.id = ?`, int64(id))
	if err != nil {
		return ledger.Exchange{}, err
	}
	if len(list) != 1 {
		return ledger.Exchange{}, fmt.Errorf("%w: id %d", ErrExchangeNotFound, id)
	}
	return list[0], nil
}

// ListExchanges возвращает обмены валюты по фильтру по дате: по убыванию date_time, затем id.
func (s *Service) ListExchanges(ctx context.Context, f ledger.ExchangeFilter) ([]ledger.Exchange, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	numCond, numArgs := docNumberCond("e.id", ledger.DocNumberFilter(f.Number))
	return queryExchanges(ctx, db, `(? = 0 OR e.date_time >= ?) AND (? = 0 OR e.date_time <= ?) AND `+numCond,
		append([]any{f.DateFrom, f.DateFrom, f.DateTo, f.DateTo}, numArgs...)...)
}

// CreateExchange добавляет неразнесенный обмен валюты в одной транзакции. При любом нарушении (дата, счета
// не выбраны, неизвестны, совпадают, виртуальные или торговые, в одной валюте, суммы не положительны,
// неизвестный контрагент) возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateExchange(ctx context.Context, in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error) {
	return s.saveExchange(ctx, 0, in)
}

// UpdateExchange изменяет неразнесенный обмен (правила - как при создании). Разнесенный обмен менять нельзя -
// нарушение error.exchange_posted; неизвестный id - ErrExchangeNotFound.
func (s *Service) UpdateExchange(ctx context.Context, id ledger.ExchangeID,
	in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Exchange{}, nil, fmt.Errorf("%w: id %d", ErrExchangeNotFound, id)
	}
	return s.saveExchange(ctx, id, in)
}

// saveExchange создает (id == 0) или изменяет обмен в одной транзакции и читает результат.
func (s *Service) saveExchange(ctx context.Context, id ledger.ExchangeID,
	in ledger.ExchangeInput) (ledger.Exchange, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Exchange{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Exchange{}, nil, fmt.Errorf("begin exchange save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if id != 0 {
		var cur ledger.Exchange
		if cur, err = readExchange(ctx, tx, id); err != nil {
			return ledger.Exchange{}, nil, err
		}
		if cur.Posted {
			return ledger.Exchange{}, []ledger.Violation{ledger.ExchangePosted(id)}, nil
		}
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs, err := exchangeViolations(ctx, tx, in)
	if err != nil || len(vs) > 0 {
		return ledger.Exchange{}, vs, err
	}
	if id == 0 {
		id, err = insertExchange(ctx, tx, in)
	} else {
		err = updateExchange(ctx, tx, id, in)
	}
	if err != nil {
		return ledger.Exchange{}, nil, err
	}
	saved, err := readExchange(ctx, tx, id)
	if err != nil {
		return ledger.Exchange{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Exchange{}, nil, fmt.Errorf("commit exchange save: %w", err)
	}
	return saved, nil, nil
}

// insertExchange вставляет неразнесенный обмен и возвращает его id.
func insertExchange(ctx context.Context, tx *sql.Tx, in ledger.ExchangeInput) (ledger.ExchangeID, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO exchange_table (date_time, counterparty_id, note, from_account_id,
	  from_amount, to_account_id, to_amount) VALUES (?, ?, ?, ?, ?, ?, ?)`, in.DateTime,
		nullableID(int64(in.CounterpartyID)), in.Note, int64(in.FromAccountID), int64(in.FromAmount),
		int64(in.ToAccountID), int64(in.ToAmount))
	if err != nil {
		return 0, fmt.Errorf("insert exchange: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get exchange id: %w", err)
	}
	return ledger.ExchangeID(id), nil
}

// updateExchange записывает значения неразнесенного обмена.
func updateExchange(ctx context.Context, tx *sql.Tx, id ledger.ExchangeID, in ledger.ExchangeInput) error {
	if _, err := tx.ExecContext(ctx, `UPDATE exchange_table SET date_time = ?, counterparty_id = ?, note = ?,
	  from_account_id = ?, from_amount = ?, to_account_id = ?, to_amount = ? WHERE id = ?`, in.DateTime,
		nullableID(int64(in.CounterpartyID)), in.Note, int64(in.FromAccountID), int64(in.FromAmount),
		int64(in.ToAccountID), int64(in.ToAmount), int64(id)); err != nil {
		return fmt.Errorf("update exchange %d: %w", id, err)
	}
	return nil
}

// exchangeAccount - сведения о счете обмена, нужные для проверок.
type exchangeAccount struct {
	exists bool
	// invalid - виртуальный или торговый счет: в обмене не используется.
	invalid  bool
	currency ledger.CurrencyID
}

// lookupExchangeAccount читает, есть ли счет, пригоден ли он для обмена и в какой он валюте.
func lookupExchangeAccount(ctx context.Context, q queryer, id ledger.AccountID) (exchangeAccount, error) {
	var res exchangeAccount
	err := q.QueryRowContext(ctx, `SELECT currency_id, (is_virtual = 1 OR account_kind_id = 'trading')
	  FROM ledger_accounts WHERE id = ?`, int64(id)).Scan(&res.currency, &res.invalid)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return exchangeAccount{}, nil
	case err != nil:
		return exchangeAccount{}, fmt.Errorf("read exchange account %d: %w", id, err)
	}
	res.exists = true
	return res, nil
}

// exchangeViolations собирает все нарушения значений обмена: не требующие БД (ledger.ExchangeInputViolations),
// затем существование и пригодность счетов, различие их валют и существование контрагента.
func exchangeViolations(ctx context.Context, q queryer, in ledger.ExchangeInput) ([]ledger.Violation, error) {
	vs := ledger.ExchangeInputViolations(in)
	var from, to exchangeAccount
	for _, side := range []struct {
		id    ledger.AccountID
		field string
		dst   *exchangeAccount
	}{{in.FromAccountID, ledger.FieldExchangeFromAccount, &from}, {in.ToAccountID, ledger.FieldExchangeToAccount, &to}} {
		if side.id == 0 {
			continue
		}
		acc, err := lookupExchangeAccount(ctx, q, side.id)
		if err != nil {
			return nil, err
		}
		*side.dst = acc
		switch {
		case !acc.exists:
			vs = append(vs, ledger.ExchangeAccountUnknown(side.field, side.id))
		case acc.invalid:
			vs = append(vs, ledger.ExchangeAccountInvalid(side.field, side.id))
		}
	}
	if from.exists && to.exists && in.FromAccountID != in.ToAccountID && from.currency == to.currency {
		vs = append(vs, ledger.ExchangeSameCurrency(from.currency))
	}
	if in.CounterpartyID != 0 {
		ok, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.CounterpartyID))
		if err != nil {
			return nil, err
		}
		if !ok {
			vs = append(vs, ledger.ExchangeCounterpartyUnknown(in.CounterpartyID))
		}
	}
	return vs, nil
}

// DeleteExchange удаляет неразнесенный обмен. Разнесенный удалить нельзя - нарушение error.exchange_posted
// (ничего не меняется); неизвестный id - ErrExchangeNotFound.
func (s *Service) DeleteExchange(ctx context.Context, id ledger.ExchangeID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin exchange delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := readExchange(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.ExchangePosted(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM exchange_table WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete exchange %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit exchange delete: %w", err)
	}
	return nil, nil
}
