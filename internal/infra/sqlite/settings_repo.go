package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/dict"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Настройки хранятся одной строкой таблицы settings (id = 1): колонка = ключ из dict.SettingKeys (тип, умолчание
// и признак readonly — там же). Имена колонок берутся только из этих констант, поэтому подставляются в SQL напрямую.
type settingsRepo struct{ q dbtx }

func (r settingsRepo) Load(ctx context.Context) (*settings.Settings, error) {
	cols := make([]string, len(dict.SettingKeys))
	vals := make([]sql.NullString, len(dict.SettingKeys))
	ptrs := make([]any, len(vals))
	for i, k := range dict.SettingKeys {
		cols[i] = "CAST(s." + string(k.Key) + " AS TEXT)"
		ptrs[i] = &vals[i]
	}
	// до System.Init строки settings нет: все значения не заданы, действуют умолчания
	err := r.q.QueryRowContext(ctx, "SELECT "+strings.Join(cols, ", ")+" FROM (SELECT 1) LEFT JOIN settings s ON s.id = 1").Scan(ptrs...)
	if err != nil {
		return nil, mapErr(err)
	}
	es := make([]settings.Entry, len(dict.SettingKeys))
	for i, k := range dict.SettingKeys {
		e := settings.Entry{Key: k.Key, ValueType: k.ValueType, Value: shared.SettingValue(vals[i].String), HasValue: vals[i].Valid,
			ReadOnly: k.ReadOnly}
		if k.Default != nil {
			e.Default, e.HasDefault = shared.SettingValue(*k.Default), true
		}
		es[i] = e
	}
	return settings.Restore(es), nil
}

func (r settingsRepo) Save(ctx context.Context, s *settings.Settings, now shared.DateTime) error {
	for _, e := range s.Changed() {
		// имя колонки — ключ из dict.SettingKeys (Settings знает только их)
		_, err := r.q.ExecContext(ctx, "UPDATE settings SET "+string(e.Key)+" = ?, updated_at = ? WHERE id = 1",
			string(e.Value), int64(now))
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}
