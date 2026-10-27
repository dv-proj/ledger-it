package sqlite

import (
	"context"
	"database/sql"

	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

type settingsRepo struct{ q dbtx }

func (r settingsRepo) Load(ctx context.Context) (*settings.Settings, error) {
	rows, err := r.q.QueryContext(ctx, `SELECT k.key, k.name, k.value_type, s.value, k.default_value, k.is_readonly
		FROM setting_keys k LEFT JOIN settings s ON s.key = k.key ORDER BY k.sort_order, k.key`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var es []settings.Entry
	for rows.Next() {
		var key, name, vt string
		var val, def sql.NullString
		var ro int
		if err := rows.Scan(&key, &name, &vt, &val, &def, &ro); err != nil {
			return nil, err
		}
		es = append(es, settings.Entry{
			Key: shared.SettingKey(key), Name: shared.Name(name), ValueType: shared.SettingValueType(vt),
			Value: shared.SettingValue(val.String), HasValue: val.Valid,
			Default: shared.SettingValue(def.String), HasDefault: def.Valid, ReadOnly: ro == 1,
		})
	}
	return settings.Restore(es), rows.Err()
}

func (r settingsRepo) Save(ctx context.Context, s *settings.Settings, now shared.DateTime) error {
	for _, e := range s.Changed() {
		_, err := r.q.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			string(e.Key), string(e.Value), int64(now))
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}
