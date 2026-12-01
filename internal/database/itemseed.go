package database

import (
	"context"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// seedItemTypes добавляет недостающие типы номенклатуры с названиями на языке lang; существующие строки не
// меняются, поэтому вызов идемпотентен. Строки добавляются в порядке ledger.ItemTypes() (порядок показа - sortOrderValue).
func seedItemTypes(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, t := range ledger.ItemTypes() {
		if err := seedEnumRow(ctx, e, "item_type", string(t), i18n.T(lang, t.NameKey())); err != nil {
			return fmt.Errorf("seed item type %q: %w", t, err)
		}
	}
	return nil
}

// seedCostMethods добавляет недостающие способы оценки номенклатуры с названиями на языке lang; существующие строки
// не меняются, поэтому вызов идемпотентен. Строки добавляются в порядке ledger.CostMethods() (порядок показа -
// sortOrderValue).
func seedCostMethods(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, m := range ledger.CostMethods() {
		if err := seedEnumRow(ctx, e, "cost_method", string(m), i18n.T(lang, m.NameKey())); err != nil {
			return fmt.Errorf("seed cost method %q: %w", m, err)
		}
	}
	return nil
}

// seedLocations добавляет место хранения по умолчанию с названием на языке lang, если места с таким кодом или
// названием еще нет (идемпотентно).
func seedLocations(ctx context.Context, e execer, lang i18n.Lang) error {
	if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO location (code, name) VALUES (?, ?)`,
		ledger.DefaultLocationCode, i18n.T(lang, ledger.DefaultLocationNameKey)); err != nil {
		return fmt.Errorf("seed location %q: %w", ledger.DefaultLocationCode, err)
	}
	return nil
}

// seedUnits добавляет единицы измерения по умолчанию с названиями на языке lang; уже занятые код или
// название пропускаются (идемпотентно).
func seedUnits(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, u := range ledger.DefaultUnits() {
		if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO unit (code, name, denom) VALUES (?, ?, ?)`,
			u.Code, i18n.T(lang, u.NameKey), int64(u.Denom)); err != nil {
			return fmt.Errorf("seed unit %q: %w", u.Code, err)
		}
	}
	return nil
}

// seedItemCatalogs добавляет места хранения и единицы измерения по умолчанию. Это справочники пользователя
// (их строки можно менять и удалять), поэтому добавляются только при создании БД.
func seedItemCatalogs(ctx context.Context, e execer, lang i18n.Lang) error {
	if err := seedLocations(ctx, e, lang); err != nil {
		return err
	}
	return seedUnits(ctx, e, lang)
}
