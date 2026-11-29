package database

import (
	"context"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// itemsSchemaVersion - номер миграции, добавившей справочники номенклатуры (00016_items.sql).
const itemsSchemaVersion = 16

// seedItemTypes добавляет недостающие типы номенклатуры с названиями на языке lang; существующие строки не
// меняются, поэтому вызов идемпотентен. Порядок показа - позиция типа в ledger.ItemTypes() с шагом sortOrderStep.
func seedItemTypes(ctx context.Context, e execer, lang i18n.Lang) error {
	for i, t := range ledger.ItemTypes() {
		if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO item_type (id, label, sort_order) VALUES (?, ?, `+sortOrderValue("item_type")+`)`,
			string(t), i18n.T(lang, t.NameKey()), (i+1)*sortOrderStep, (i+1)*sortOrderStep); err != nil {
			return fmt.Errorf("seed item type %q: %w", t, err)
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
// (их строки можно менять и удалять), поэтому в существующую БД они добавляются один раз - при переходе на
// схему номенклатуры, а в новую - при создании.
func seedItemCatalogs(ctx context.Context, e execer, lang i18n.Lang) error {
	if err := seedLocations(ctx, e, lang); err != nil {
		return err
	}
	return seedUnits(ctx, e, lang)
}
