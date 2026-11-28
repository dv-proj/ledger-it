package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrRateNotFound - курса с заданным id нет.
var ErrRateNotFound = errors.New("exchange rate not found")

// rateSelect - выборка курсов с полными данными обеих валют.
const rateSelect = `SELECT r.id, r.date_time,
        f.id, f.symbol, f.name, f.denom, t.id, t.symbol, t.name, t.denom, r.from_amount, r.to_amount
	FROM exchange_rates r
	JOIN currency f ON f.id = r.from_currency_id
	JOIN currency t ON t.id = r.to_currency_id`

// ListCurrencies возвращает справочник валют открытой БД, отсортированный по коду.
func (s *Service) ListCurrencies(ctx context.Context) ([]ledger.Currency, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT id, symbol, name, denom FROM currency ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list currencies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Currency
	for rows.Next() {
		var c ledger.Currency
		if err = scanCurrency(rows, &c); err != nil {
			return nil, fmt.Errorf("scan currency: %w", err)
		}
		res = append(res, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list currencies: %w", err)
	}
	return res, nil
}

// scanner - то, из чего читают столбцы строки: *sql.Row или *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

// scanCurrency читает четыре столбца валюты (id, symbol, name, denom).
func scanCurrency(sc scanner, c *ledger.Currency) error {
	var symbol sql.NullString
	if err := sc.Scan(&c.ID, &symbol, &c.Name, &c.Denom); err != nil {
		return err
	}
	c.Symbol = symbol.String
	return nil
}

// scanRate читает курс в порядке столбцов rateSelect.
func scanRate(sc scanner, r *ledger.ExchangeRate) error {
	var fromSymbol, toSymbol sql.NullString
	if err := sc.Scan(&r.ID, &r.DateTime, &r.From.ID, &fromSymbol, &r.From.Name, &r.From.Denom,
		&r.To.ID, &toSymbol, &r.To.Name, &r.To.Denom, &r.FromAmount, &r.ToAmount); err != nil {
		return err
	}
	r.From.Symbol, r.To.Symbol = fromSymbol.String, toSymbol.String
	return nil
}

// ListExchangeRates возвращает курсы по фильтру: по убыванию date_time, затем from_currency_id и to_currency_id.
func (s *Service) ListExchangeRates(ctx context.Context, f ledger.RateFilter) ([]ledger.ExchangeRate, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, rateSelect+`
	WHERE (? = 0 OR r.date_time >= ?) AND (? = 0 OR r.date_time <= ?)
	  AND (? = '' OR r.from_currency_id = ? OR r.to_currency_id = ?)
	ORDER BY r.date_time DESC, r.from_currency_id, r.to_currency_id`,
		f.DateFrom, f.DateFrom, f.DateTo, f.DateTo, string(f.Currency), string(f.Currency), string(f.Currency))
	if err != nil {
		return nil, fmt.Errorf("list exchange rates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ExchangeRate
	for rows.Next() {
		var r ledger.ExchangeRate
		if err = scanRate(rows, &r); err != nil {
			return nil, fmt.Errorf("scan exchange rate: %w", err)
		}
		res = append(res, r)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list exchange rates: %w", err)
	}
	return res, nil
}

// CreateExchangeRate добавляет курс в нормализованном виде. При нарушениях возвращает их, ничего не сохраняя.
func (s *Service) CreateExchangeRate(ctx context.Context,
	in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error) {
	return s.saveExchangeRate(ctx, 0, in)
}

// UpdateExchangeRate заменяет значения курса с заданным id; правила те же, что при создании.
// Неизвестный id - ErrRateNotFound. При нарушениях возвращает их, ничего не меняя.
func (s *Service) UpdateExchangeRate(ctx context.Context, id ledger.RateID,
	in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.ExchangeRate{}, nil, fmt.Errorf("%w: id %d", ErrRateNotFound, id)
	}
	return s.saveExchangeRate(ctx, id, in)
}

// DeleteExchangeRate удаляет курс с заданным id. Неизвестный id - ErrRateNotFound.
// Нарушений сейчас не бывает: на курсы нет ссылок; список оставлен для единообразия с другими справочниками.
func (s *Service) DeleteExchangeRate(ctx context.Context, id ledger.RateID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	res, err := db.ExecContext(ctx, `DELETE FROM exchange_rates WHERE id = ?`, int64(id))
	if err != nil {
		return nil, fmt.Errorf("delete exchange rate: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("delete exchange rate: %w", err)
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: id %d", ErrRateNotFound, id)
	}
	return nil, nil
}

// saveExchangeRate создает курс (id == 0) или изменяет существующий в одной транзакции вместе с проверкой.
func (s *Service) saveExchangeRate(ctx context.Context, id ledger.RateID,
	in ledger.ExchangeRateInput) (rate ledger.ExchangeRate, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.ExchangeRate{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ExchangeRate{}, nil, fmt.Errorf("begin exchange rate save: %w", err)
	}
	defer func() {
		if err != nil || len(vs) > 0 {
			_ = tx.Rollback()
		}
	}()
	if rate, vs, err = writeExchangeRate(ctx, tx, id, in); err != nil || len(vs) > 0 {
		return ledger.ExchangeRate{}, vs, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ExchangeRate{}, nil, fmt.Errorf("commit exchange rate save: %w", err)
	}
	return rate, nil, nil
}

// writeExchangeRate проверяет и записывает курс в транзакции tx: вставляет новый (id == 0) или изменяет
// существующий; неизвестный id - ErrRateNotFound. При нарушениях возвращает их, ничего не записывая.
func writeExchangeRate(ctx context.Context, tx *sql.Tx, id ledger.RateID,
	in ledger.ExchangeRateInput) (ledger.ExchangeRate, []ledger.Violation, error) {
	if id != 0 {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM exchange_rates WHERE id = ?)`, int64(id)).
			Scan(&exists); err != nil {
			return ledger.ExchangeRate{}, nil, fmt.Errorf("check exchange rate: %w", err)
		}
		if !exists {
			return ledger.ExchangeRate{}, nil, fmt.Errorf("%w: id %d", ErrRateNotFound, id)
		}
	}
	norm := in.Normalize()
	vs, err := rateViolations(ctx, tx, id, in, norm)
	if err != nil || len(vs) > 0 {
		return ledger.ExchangeRate{}, vs, err
	}
	if id == 0 {
		var res sql.Result
		res, err = tx.ExecContext(ctx,
			`INSERT INTO exchange_rates (date_time, from_currency_id, to_currency_id, from_amount, to_amount)
			 VALUES (?, ?, ?, ?, ?)`,
			norm.DateTime, string(norm.From), string(norm.To), int64(norm.FromAmount), int64(norm.ToAmount))
		if err != nil {
			return ledger.ExchangeRate{}, nil, fmt.Errorf("insert exchange rate: %w", err)
		}
		var newID int64
		if newID, err = res.LastInsertId(); err != nil {
			return ledger.ExchangeRate{}, nil, fmt.Errorf("get exchange rate id: %w", err)
		}
		id = ledger.RateID(newID)
	} else if _, err = tx.ExecContext(ctx,
		`UPDATE exchange_rates SET date_time = ?, from_currency_id = ?, to_currency_id = ?, from_amount = ?,
		        to_amount = ? WHERE id = ?`,
		norm.DateTime, string(norm.From), string(norm.To), int64(norm.FromAmount), int64(norm.ToAmount), int64(id)); err != nil {
		return ledger.ExchangeRate{}, nil, fmt.Errorf("update exchange rate: %w", err)
	}
	var rate ledger.ExchangeRate
	if err = scanRate(tx.QueryRowContext(ctx, rateSelect+` WHERE r.id = ?`, int64(id)), &rate); err != nil {
		return ledger.ExchangeRate{}, nil, fmt.Errorf("read exchange rate: %w", err)
	}
	return rate, nil, nil
}

// rateViolations собирает все нарушения курса: правила предметной области плюс проверки, которым нужна БД
// (существование валют и дубликат). Дубликат ищется среди остальных курсов (кроме курса excludeID) и
// проверяется только если остальные правила соблюдены. in - значения как введены, norm - нормализованные.
func rateViolations(ctx context.Context, q queryer, excludeID ledger.RateID,
	in, norm ledger.ExchangeRateInput) ([]ledger.Violation, error) {
	vs := in.RateViolations()
	for _, c := range []struct {
		field string
		id    ledger.CurrencyID
	}{{ledger.FieldRateFromCurrency, in.From}, {ledger.FieldRateToCurrency, in.To}} {
		var exists bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currency WHERE id = ?)`, string(c.id)).
			Scan(&exists); err != nil {
			return nil, fmt.Errorf("check exchange rate currency: %w", err)
		}
		if !exists {
			vs = append(vs, ledger.UnknownRateCurrency(c.field, c.id))
		}
	}
	if len(vs) > 0 {
		return vs, nil
	}
	var dup bool
	if err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM exchange_rates
		                WHERE date_time = ? AND from_currency_id = ? AND to_currency_id = ? AND id <> ?)`,
		norm.DateTime, string(norm.From), string(norm.To), int64(excludeID)).Scan(&dup); err != nil {
		return nil, fmt.Errorf("check exchange rate duplicate: %w", err)
	}
	if dup {
		vs = append(vs, ledger.DuplicateRate(norm))
	}
	return vs, nil
}

// ResolveRate ищет курс from -> to на момент at (YYYYMMDDhhmmss UTC, 0 - текущий момент): одинаковые валюты - 1:1,
// иначе последний прямой курс пары с датой не позже at, иначе кросс-курс через валюту БД по умолчанию. Неизвестная
// валюта или нет курса - found = false.
func (s *Service) ResolveRate(ctx context.Context, from, to ledger.CurrencyID, at int64) (fromAmount, toAmount ledger.Amount,
	found bool, err error) {
	db := s.DB()
	if db == nil {
		return 0, 0, false, ErrNoDatabase
	}
	if at == 0 {
		at = FormatDateTime(now())
	}
	var known int
	if err = db.QueryRowContext(ctx, `SELECT count(DISTINCT id) FROM currency WHERE id IN (?, ?)`,
		string(from), string(to)).Scan(&known); err != nil {
		return 0, 0, false, fmt.Errorf("check rate currencies: %w", err)
	}
	if (from == to && known != 1) || (from != to && known != 2) {
		return 0, 0, false, nil
	}
	book, err := currentRates(ctx, db, at)
	if err != nil {
		return 0, 0, false, err
	}
	fromAmount, toAmount, found = book.Rate(from, to)
	return fromAmount, toAmount, found, nil
}
