package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrCurrencyNotFound - валюты с заданным кодом нет.
var ErrCurrencyNotFound = errors.New("currency not found")

// currencyRef - столбцы одной таблицы, ссылающиеся на currency(id) внешним ключом.
type currencyRef struct {
	table   string
	columns []string
}

// rowQueryer - то, чем читают строки и одну строку: *sql.DB или *sql.Tx.
type rowQueryer interface {
	queryer
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// quoteIdent заключает имя таблицы или столбца в кавычки для подстановки в запрос.
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// currencyRefs находит все пользовательские таблицы со столбцами-внешними ключами на currency(id)
// (по PRAGMA foreign_key_list), поэтому новые таблицы учитываются автоматически. Порядок - по имени таблицы.
func currencyRefs(ctx context.Context, q rowQueryer) ([]currencyRef, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT m.name, f."from"
		   FROM sqlite_master m, pragma_foreign_key_list(m.name) f
		  WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite\_%' ESCAPE '\' AND lower(f."table") = 'currency'
		  ORDER BY m.name, f."from"`)
	if err != nil {
		return nil, fmt.Errorf("list currency references: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []currencyRef
	for rows.Next() {
		var table, column string
		if err = rows.Scan(&table, &column); err != nil {
			return nil, fmt.Errorf("scan currency reference: %w", err)
		}
		if n := len(res); n > 0 && res[n-1].table == table {
			res[n-1].columns = append(res[n-1].columns, column)
		} else {
			res = append(res, currencyRef{table: table, columns: []string{column}})
		}
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list currency references: %w", err)
	}
	return res, nil
}

// refExclusions - строки, которые ссылкой на валюту не считаются (ключ - "таблица.столбец"): собственный
// торговый счет валюты без субсчетов и проводок удаляется вместе с ней (каскадно) и создается вместе с ней.
var refExclusions = map[string]string{
	tableAccounts + ".currency_id": `account_kind_id = 'trading' AND is_virtual = 0 AND rgt = lft + 1
	  AND NOT EXISTS (SELECT 1 FROM ledger_trans t WHERE t.ledger_account_id = ledger_accounts.id)`,
}

// condition возвращает условие "в строке таблицы есть ссылка на валюту", где cur - выражение с кодом валюты.
func (r currencyRef) condition(cur string) string {
	parts := make([]string, len(r.columns))
	for i, c := range r.columns {
		parts[i] = quoteIdent(c) + " = " + cur
		if excl, ok := refExclusions[r.table+"."+c]; ok {
			parts[i] = "(" + parts[i] + " AND NOT (" + excl + "))"
		}
	}
	return strings.Join(parts, " OR ")
}

// usedTables возвращает таблицы, в которых есть строки со ссылкой на валюту id (кроме refExclusions).
func usedTables(ctx context.Context, q rowQueryer, id ledger.CurrencyID) ([]string, error) {
	refs, err := currencyRefs(ctx, q)
	if err != nil {
		return nil, err
	}
	var res []string
	for _, r := range refs {
		var used bool
		args := make([]any, len(r.columns))
		for i := range args {
			args[i] = string(id)
		}
		if err = q.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM `+quoteIdent(r.table)+` WHERE `+r.condition("?")+`)`, args...).
			Scan(&used); err != nil {
			return nil, fmt.Errorf("check currency usage in %s: %w", r.table, err)
		}
		if used {
			res = append(res, r.table)
		}
	}
	return res, nil
}

// symbolArg возвращает значение столбца symbol: пустое обозначение хранится как NULL.
func symbolArg(symbol string) any {
	if symbol == "" {
		return nil
	}
	return symbol
}

// ListCurrencyRows возвращает все валюты БД по коду с признаком использования: есть ли хотя бы одна
// строка в любой таблице, ссылающейся на валюту внешним ключом (кроме refExclusions). Один запрос на все валюты.
func (s *Service) ListCurrencyRows(ctx context.Context) ([]ledger.CurrencyRow, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	refs, err := currencyRefs(ctx, db)
	if err != nil {
		return nil, err
	}
	used := "0"
	if len(refs) > 0 {
		exists := make([]string, len(refs))
		for i, r := range refs {
			exists[i] = `EXISTS (SELECT 1 FROM ` + quoteIdent(r.table) + ` WHERE ` + r.condition("c.id") + `)`
		}
		used = strings.Join(exists, " OR ")
	}
	rows, err := db.QueryContext(ctx, `SELECT c.id, c.symbol, c.name, c.denom, `+used+` FROM currency c ORDER BY c.id`)
	if err != nil {
		return nil, fmt.Errorf("list currency rows: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.CurrencyRow
	for rows.Next() {
		var row ledger.CurrencyRow
		var symbol sql.NullString
		if err = rows.Scan(&row.Currency.ID, &symbol, &row.Currency.Name, &row.Currency.Denom, &row.Used); err != nil {
			return nil, fmt.Errorf("scan currency row: %w", err)
		}
		row.Currency.Symbol = symbol.String
		res = append(res, row)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list currency rows: %w", err)
	}
	return res, nil
}

// ListStandardCurrencies возвращает стандартный список валют ISO 4217 с названиями на языке открытой БД.
func (s *Service) ListStandardCurrencies(ctx context.Context) ([]ledger.Currency, error) {
	st, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return ledger.ISOCurrencies(st.Language), nil
}

// CreateCurrency добавляет валюту вместе с ее торговым счетом (ensureTradingAccounts) в одной транзакции.
// При нарушениях (формат полей, занятые код и название) возвращает их, ничего не сохраняя.
func (s *Service) CreateCurrency(ctx context.Context, c ledger.Currency) (stored ledger.Currency, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.Currency{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Currency{}, nil, fmt.Errorf("begin currency create: %w", err)
	}
	defer func() {
		if err != nil || len(vs) > 0 {
			_ = tx.Rollback()
		}
	}()
	if vs, err = currencyRefChecks(ctx, tx, "", c); err != nil || len(vs) > 0 {
		return ledger.Currency{}, vs, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO currency (id, symbol, name, denom) VALUES (?, ?, ?, ?)`,
		string(c.ID), symbolArg(c.Symbol), c.Name, int64(c.Denom)); err != nil {
		return ledger.Currency{}, nil, fmt.Errorf("insert currency %s: %w", c.ID, err)
	}
	if err = ensureTradingAccounts(ctx, tx, []ledger.CurrencyID{c.ID}); err != nil {
		return ledger.Currency{}, nil, err
	}
	if stored, err = readCurrency(ctx, tx, c.ID); err != nil {
		return ledger.Currency{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Currency{}, nil, fmt.Errorf("commit currency create: %w", err)
	}
	return stored, nil, nil
}

// UpdateCurrency заменяет значения валюты с кодом id. Символ и название меняются всегда; код и точность -
// только если на валюту нет ссылок из других таблиц (иначе нарушение "error.currency_used"). При смене кода
// торговый счет валюты (без проводок) пересоздается под новым кодом. Неизвестный id - ErrCurrencyNotFound.
// При нарушениях возвращает их, ничего не меняя. Возвращает сохраненную валюту.
func (s *Service) UpdateCurrency(ctx context.Context, id ledger.CurrencyID,
	c ledger.Currency) (stored ledger.Currency, vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return ledger.Currency{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Currency{}, nil, fmt.Errorf("begin currency update: %w", err)
	}
	defer func() {
		if err != nil || len(vs) > 0 {
			_ = tx.Rollback()
		}
	}()
	old, err := readCurrency(ctx, tx, id)
	if err != nil {
		return ledger.Currency{}, nil, err
	}
	if vs, err = currencyRefChecks(ctx, tx, id, c); err != nil {
		return ledger.Currency{}, nil, err
	}
	var used []ledger.Violation
	if used, err = lockedFieldViolations(ctx, tx, old, c); err != nil {
		return ledger.Currency{}, nil, err
	}
	vs = append(vs, used...)
	if len(vs) > 0 {
		return ledger.Currency{}, vs, nil
	}
	if c.ID != id {
		// Код не используется (проверено выше), поэтому торговый счет - лист без проводок.
		if err = deleteTradingAccount(ctx, tx, id); err != nil {
			return ledger.Currency{}, nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE currency SET id = ?, symbol = ?, name = ?, denom = ? WHERE id = ?`,
		string(c.ID), symbolArg(c.Symbol), c.Name, int64(c.Denom), string(id)); err != nil {
		return ledger.Currency{}, nil, fmt.Errorf("update currency %s: %w", id, err)
	}
	if c.ID != id {
		if err = ensureTradingAccounts(ctx, tx, []ledger.CurrencyID{c.ID}); err != nil {
			return ledger.Currency{}, nil, err
		}
	}
	if stored, err = readCurrency(ctx, tx, c.ID); err != nil {
		return ledger.Currency{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Currency{}, nil, fmt.Errorf("commit currency update: %w", err)
	}
	return stored, nil, nil
}

// DeleteCurrency удаляет валюту вместе с ее торговым счетом в одной транзакции (deleteCurrencyTx). Если
// валюта используется, возвращает нарушение "error.currency_used" в поле "id" со списком таблиц-ссылок и
// ничего не меняет. Неизвестный id - ErrCurrencyNotFound.
func (s *Service) DeleteCurrency(ctx context.Context, id ledger.CurrencyID) (vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin currency delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if vs, err = deleteCurrencyTx(ctx, tx, id); err != nil || len(vs) > 0 {
		return vs, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit currency delete: %w", err)
	}
	return nil, nil
}

// deleteCurrencyTx удаляет неиспользуемую валюту (usedTables пуст) в транзакции tx: сначала ее торговый счет
// с закрытием дыры во вложенных множествах, затем саму валюту. Используемая валюта - нарушение
// "error.currency_used" в поле "id" (ничего не меняется); отказ БД (внешний ключ, триггер) - то же нарушение,
// изменения откатывает вызывающий. Неизвестный id - ErrCurrencyNotFound.
func deleteCurrencyTx(ctx context.Context, tx *sql.Tx, id ledger.CurrencyID) ([]ledger.Violation, error) {
	if _, err := readCurrency(ctx, tx, id); err != nil {
		return nil, err
	}
	tables, err := usedTables(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if len(tables) > 0 {
		return []ledger.Violation{ledger.CurrencyUsed(ledger.FieldRefCurrencyID, id, tables)}, nil
	}
	if err = deleteTradingAccount(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM currency WHERE id = ?`, string(id)); err != nil {
		if !isConstraintError(err) {
			return nil, fmt.Errorf("delete currency %s: %w", id, err)
		}
		return []ledger.Violation{ledger.CurrencyUsed(ledger.FieldRefCurrencyID, id, []string{tableAccounts})}, nil
	}
	return nil, nil
}

// isConstraintError сообщает, что ошибка - нарушение ограничения SQLite (внешний ключ, CHECK, RAISE в триггере).
func isConstraintError(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_CONSTRAINT
}

// readCurrency читает валюту по коду; неизвестный код - ErrCurrencyNotFound.
func readCurrency(ctx context.Context, q queryer, id ledger.CurrencyID) (ledger.Currency, error) {
	var c ledger.Currency
	err := scanCurrency(q.QueryRowContext(ctx, `SELECT id, symbol, name, denom FROM currency WHERE id = ?`, string(id)), &c)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Currency{}, fmt.Errorf("%w: id %q", ErrCurrencyNotFound, id)
	}
	if err != nil {
		return ledger.Currency{}, fmt.Errorf("read currency %s: %w", id, err)
	}
	return c, nil
}

// currencyRefChecks собирает нарушения значений валюты: правила предметной области плюс занятые код
// (если он отличается от old; пустой old - новая валюта) и название (другой валютой, кроме old).
func currencyRefChecks(ctx context.Context, q queryer, old ledger.CurrencyID, c ledger.Currency) ([]ledger.Violation, error) {
	vs := ledger.CurrencyRefViolations(c)
	if c.ID != old {
		var exists bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currency WHERE id = ?)`, string(c.ID)).
			Scan(&exists); err != nil {
			return nil, fmt.Errorf("check currency id: %w", err)
		}
		if exists {
			vs = append(vs, ledger.DuplicateCurrencyID(c.ID))
		}
	}
	var other ledger.CurrencyID
	err := q.QueryRowContext(ctx, `SELECT id FROM currency WHERE name = ? AND id <> ?`, c.Name, string(old)).Scan(&other)
	switch {
	case err == nil && other != c.ID: // совпадение с валютой того же кода уже отражено нарушением кода
		vs = append(vs, ledger.DuplicateCurrencyName(c.Name, other))
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check currency name: %w", err)
	}
	return vs, nil
}

// lockedFieldViolations возвращает нарушения "error.currency_used" для кода и точности, изменяемых у валюты
// old, на которую есть ссылки из других таблиц.
func lockedFieldViolations(ctx context.Context, q rowQueryer, old, c ledger.Currency) ([]ledger.Violation, error) {
	var locked []string
	if c.ID != old.ID {
		locked = append(locked, ledger.FieldRefCurrencyID)
	}
	if c.Denom != old.Denom {
		locked = append(locked, ledger.FieldRefCurrencyDenom)
	}
	if len(locked) == 0 {
		return nil, nil
	}
	tables, err := usedTables(ctx, q, old.ID)
	if err != nil || len(tables) == 0 {
		return nil, err
	}
	res := make([]ledger.Violation, len(locked))
	for i, f := range locked {
		res[i] = ledger.CurrencyUsed(f, old.ID, tables)
	}
	return res, nil
}
