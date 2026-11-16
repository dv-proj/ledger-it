package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// SettingsUpdate - новые значения изменяемых настроек (все, кроме id и created_at).
type SettingsUpdate struct {
	Title           string
	DefaultCurrency ledger.CurrencyID
	Language        i18n.Lang
	// CodeSeparator, DateFormat, TimeFormat и DecimalSeparator - форматы отображения (см. ledger.Formats).
	CodeSeparator    string
	DateFormat       string
	TimeFormat       string
	DecimalSeparator string
}

// Formats возвращает форматы отображения из настроек.
func (u SettingsUpdate) Formats() ledger.Formats {
	return ledger.Formats{CodeSeparator: u.CodeSeparator, DateFormat: u.DateFormat, TimeFormat: u.TimeFormat,
		DecimalSeparator: u.DecimalSeparator}
}

// ValidateSettings проверяет новые настройки открытой БД, ничего не меняя; возвращает все нарушения.
func (s *Service) ValidateSettings(ctx context.Context, u SettingsUpdate) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	return settingsViolations(ctx, db, u)
}

// UpdateSettings сохраняет настройки открытой БД в одной транзакции вместе с проверкой. При наличии
// нарушений возвращает их, ничего не меняя. Поля id и created_at не изменяются никогда.
// Полный код счетов (full_code) хранится через внутренний разделитель "~" и от разделителя кодов,
// используемого при отображении, не зависит, поэтому при смене разделителя не перестраивается.
func (s *Service) UpdateSettings(ctx context.Context, u SettingsUpdate) (vs []ledger.Violation, err error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin settings update: %w", err)
	}
	defer func() {
		if err != nil || len(vs) > 0 {
			_ = tx.Rollback()
		}
	}()
	if vs, err = settingsViolations(ctx, tx, u); err != nil || len(vs) > 0 {
		return vs, err
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE settings SET title = ?, default_currency_id = ?, language = ?, code_separator = ?,
		        date_format = ?, time_format = ?, decimal_separator = ? WHERE id = 1`,
		u.Title, string(u.DefaultCurrency), string(u.Language), u.CodeSeparator, u.DateFormat, u.TimeFormat,
		u.DecimalSeparator); err != nil {
		return nil, fmt.Errorf("update settings: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit settings update: %w", err)
	}
	return nil, nil
}

// settingsViolations собирает все нарушения новых настроек: правила предметной области плюс проверки,
// которым нужна БД (валюта по умолчанию, коды существующих счетов).
func settingsViolations(ctx context.Context, q queryer, u SettingsUpdate) ([]ledger.Violation, error) {
	vs := ledger.ValidateSettings(u.Title, u.Language, u.Formats())
	var exists bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM currency WHERE id = ?)`,
		string(u.DefaultCurrency)).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check default currency: %w", err)
	}
	if !exists {
		vs = append(vs, ledger.Violation{Field: ledger.FieldDefaultCurrency, Key: ledger.KeyDefaultCurrencyUnknown,
			Params:  map[string]string{"id": string(u.DefaultCurrency)},
			Message: fmt.Sprintf("unknown default currency %q", u.DefaultCurrency)})
	}
	if v, ok, err := codeSeparatorConflict(ctx, q, u.CodeSeparator, vs); err != nil {
		return nil, err
	} else if ok {
		vs = append(vs, v)
	}
	return vs, nil
}

// codeSeparatorConflict ищет счет, в сегменте кода которого встречается новый разделитель кодов
// (при отображении такой код нельзя разобрать обратно). Проверка выполняется, только если сам
// разделитель корректен и отличается от текущего.
func codeSeparatorConflict(ctx context.Context, q queryer, sep string, found []ledger.Violation) (ledger.Violation, bool, error) {
	for _, v := range found {
		if v.Field == ledger.FieldCodeSeparator {
			return ledger.Violation{}, false, nil
		}
	}
	cur, err := readSettings(ctx, q)
	if err != nil {
		return ledger.Violation{}, false, err
	}
	if cur.CodeSeparator == sep {
		return ledger.Violation{}, false, nil
	}
	var code string
	err = q.QueryRowContext(ctx,
		`SELECT code FROM ledger_table WHERE instr(code, ?) > 0 ORDER BY lft LIMIT 1`, sep).Scan(&code)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ledger.Violation{}, false, nil
	case err != nil:
		return ledger.Violation{}, false, fmt.Errorf("check code separator: %w", err)
	}
	return ledger.Violation{Field: ledger.FieldCodeSeparator, Key: ledger.KeyCodeSeparatorInUse,
		Params:  map[string]string{"code": code},
		Message: fmt.Sprintf("code separator %q occurs in the code %q of an existing account", sep, code)}, true, nil
}
