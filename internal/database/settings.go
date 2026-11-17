package database

import (
	"context"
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
// используемого при отображении, не зависит, поэтому при смене разделителя не перестраивается. При смене
// валюты по умолчанию группа торговых счетов переводится в новую валюту.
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
	// Группа торговых счетов (виртуальная, без проводок) ведется в валюте БД по умолчанию.
	if err = moveTradingGroups(ctx, tx, u.DefaultCurrency); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit settings update: %w", err)
	}
	return nil, nil
}

// settingsViolations собирает все нарушения новых настроек: правила предметной области плюс проверки,
// которым нужна БД (валюта по умолчанию).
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
	return vs, nil
}
