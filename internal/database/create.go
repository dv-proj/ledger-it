package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// seedRows - строки, добавляемые при создании БД: план счетов и значения аналитики COUNTERPARTY тестовых данных.
type seedRows struct {
	accounts       []accountRow
	analyticValues []ledger.ChartAnalyticValue
}

// now возвращает текущее время; переопределяется в тестах.
var now = time.Now

// Create создает БД по пути path и открывает ее. Сначала параметры проверяются, затем БД целиком
// строится во временном файле рядом с целевым (миграции и начальные данные), и только потом
// переименовывается в целевой: при любой ошибке целевой файл остается нетронутым, а временный
// удаляется. Существующий целевой файл заменяется (подтверждение запрашивает диалог сохранения).
// Нарушения проверки параметров возвращаются значением, и тогда ничего не создается; ошибка - пустой
// путь или сбой.
func (s *Service) Create(ctx context.Context, path Path, params CreateParams, opts Options) ([]ledger.Violation, error) {
	if path == "" {
		return nil, ErrEmptyPath
	}
	if vs := params.Validate(); len(vs) > 0 {
		return vs, nil
	}
	currencies := buildCurrencies(params.Language, params.Currency, params.TestData)
	rows := seedRows{accounts: buildAccounts(ledger.DefaultChart(), params.Language)}
	if params.TestData {
		rows = seedRows{accounts: buildAccounts(ledger.TestChart(params.Currency.ID), params.Language),
			analyticValues: ledger.TestCounterpartyValues()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	tmp, err := buildTemp(ctx, string(path), params, currencies, rows)
	if err != nil {
		return nil, err
	}
	if s.path == path {
		// Заменяемый файл открыт этим сервисом: соединение закрывается до замены.
		_ = s.closeLocked()
	}
	if err = replaceFile(tmp, string(path)); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return nil, s.openLocked(ctx, path, opts)
}

// buildTemp строит БД во временном файле в каталоге целевого файла и возвращает его имя.
// При ошибке временный файл удаляется.
func buildTemp(ctx context.Context, target string, params CreateParams, currencies []ledger.Currency,
	rows seedRows) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".new-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temporary database file: %w", err)
	}
	name := f.Name()
	if err = f.Close(); err == nil {
		err = fillTemp(ctx, name, params, currencies, rows)
	}
	if err != nil {
		_ = os.Remove(name)
		_ = removeSideFiles(name)
		return "", err
	}
	return name, nil
}

// fillTemp открывает пустой временный файл, строит в нем БД и закрывает соединение.
func fillTemp(ctx context.Context, name string, params CreateParams, currencies []ledger.Currency,
	rows seedRows) error {
	db, err := openSQL(ctx, name)
	if err != nil {
		return err
	}
	// Временная БД создается в режиме журнала по умолчанию (DELETE): побочных файлов после закрытия нет.
	err = fillDatabase(ctx, db, params, currencies, rows)
	if cerr := db.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("close new database: %w", cerr)
	}
	return err
}

// fillDatabase применяет миграции и добавляет начальные данные.
func fillDatabase(ctx context.Context, db *sql.DB, params CreateParams, currencies []ledger.Currency,
	rows seedRows) error {
	p, err := newProvider(db)
	if err != nil {
		return err
	}
	if err = migrate(ctx, db, p); err != nil {
		return err
	}
	if err = seed(ctx, db, params, currencies, rows); err != nil {
		return err
	}
	if params.TestData {
		// Операции создаются штатной логикой сохранения и проведения; ошибка прерывает создание целиком
		// (временный файл удаляется, целевой не затрагивается).
		return seedTestOperations(ctx, db, params)
	}
	return nil
}

// replaceFile заменяет целевой файл готовой БД, удалив устаревшие побочные файлы целевой БД.
func replaceFile(tmp, target string) error {
	if err := removeSideFiles(target); err != nil {
		return fmt.Errorf("remove stale files of %q: %w", target, err)
	}
	if err := os.Rename(tmp, target); err != nil {
		return fmt.Errorf("replace database file %q: %w", target, err)
	}
	return nil
}

// seed наполняет БД начальными данными в одной транзакции.
func seed(ctx context.Context, db *sql.DB, params CreateParams, currencies []ledger.Currency,
	rows seedRows) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seeding: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = seedCurrencies(ctx, tx, currencies); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx,
		`INSERT INTO settings (id, created_at, title, default_currency_id, language,
		 code_separator, date_format, time_format, decimal_separator)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)`,
		FormatDateTime(now()), params.Title, string(params.Currency.ID), string(params.Language),
		params.CodeSeparator, params.DateFormat, params.TimeFormat, params.DecimalSeparator); err != nil {
		return fmt.Errorf("seed settings: %w", err)
	}
	if err = seedKinds(ctx, tx, params.Language); err != nil {
		return err
	}
	if err = seedOperations(ctx, tx, params.Language); err != nil {
		return err
	}
	if err = seedContractDictionaries(ctx, tx, params.Language); err != nil {
		return err
	}
	if err = seedInventOperations(ctx, tx, params.Language); err != nil {
		return err
	}
	if err = seedItemTypes(ctx, tx, params.Language); err != nil {
		return err
	}
	if err = seedItemCatalogs(ctx, tx, params.Language); err != nil {
		return err
	}
	if err = seedAnalytics(ctx, tx, params.Language); err != nil {
		return err
	}
	// Значения аналитик и их наборы - раньше счетов: счета ссылаются на набор по умолчанию.
	sets, err := seedCounterpartyValues(ctx, tx, params.Language, rows.analyticValues)
	if err != nil {
		return err
	}
	if err = seedAccounts(ctx, tx, rows.accounts, params.Currency.ID, sets); err != nil {
		return err
	}
	if err = seedPeriodCloseSetting(ctx, tx, rows.accounts); err != nil {
		return err
	}
	// Торговые счета всех валют БД - группой после последнего корня плана счетов.
	ids := make([]ledger.CurrencyID, len(currencies))
	for i, c := range currencies {
		ids[i] = c.ID
	}
	if err = ensureTradingAccounts(ctx, tx, ids); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit seeding: %w", err)
	}
	return nil
}

func seedCurrencies(ctx context.Context, tx *sql.Tx, currencies []ledger.Currency) error {
	for _, c := range currencies {
		if _, err := tx.ExecContext(ctx, `INSERT INTO currency (id, symbol, name, denom) VALUES (?, ?, ?, ?)`,
			string(c.ID), symbolArg(c.Symbol), c.Name, int64(c.Denom)); err != nil {
			return fmt.Errorf("seed currency %s: %w", c.ID, err)
		}
	}
	return nil
}

// seedAccounts добавляет счета плана; набор по умолчанию счета ищется в sets по полному коду значения
// (accountRow.DefaultAnalyticValue).
func seedAccounts(ctx context.Context, tx *sql.Tx, accounts []accountRow, defaultCurrency ledger.CurrencyID,
	sets map[string]ledger.AnalyticSetID) error {
	for _, a := range accounts {
		currency := defaultCurrency
		if a.Currency != "" {
			currency = a.Currency
		}
		var set ledger.AnalyticSetID
		if a.DefaultAnalyticValue != "" {
			var ok bool
			if set, ok = sets[a.DefaultAnalyticValue]; !ok {
				return fmt.Errorf("seed account %q: analytic value %q not found", a.FullCode, a.DefaultAnalyticValue)
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO ledger_accounts (lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id,
			 money_account, default_analytic_set_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
			a.Lft, a.Rgt, a.Level, string(a.Code), a.FullCode, a.Name, string(currency), string(a.Kind),
			a.MoneyAccount.DBValue(), nullableID(int64(set))); err != nil {
			return fmt.Errorf("seed account %q: %w", a.FullCode, err)
		}
	}
	return nil
}

// seedPeriodCloseSetting сохраняет счета итога закрытия периода плана счетов (accountRow.PeriodClose) в
// period_close_setting; субсчета валют под ними создает закрытие.
func seedPeriodCloseSetting(ctx context.Context, tx *sql.Tx, accounts []accountRow) error {
	roles := map[ledger.PeriodCloseRole]string{}
	for _, a := range accounts {
		if a.PeriodClose != "" {
			roles[a.PeriodClose] = a.FullCode
		}
	}
	if len(roles) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO period_close_setting (id, income_account_id, expense_account_id)
		VALUES (1, (SELECT id FROM ledger_accounts WHERE full_code = ?), (SELECT id FROM ledger_accounts WHERE full_code = ?))`,
		nullIfEmpty(roles[ledger.PeriodCloseIncome]), nullIfEmpty(roles[ledger.PeriodCloseExpense])); err != nil {
		return fmt.Errorf("seed period close setting: %w", err)
	}
	return nil
}

// nullIfEmpty переводит пустую строку в NULL.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
