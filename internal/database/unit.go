package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrUnitNotFound - единицы измерения с заданным id нет.
var ErrUnitNotFound = errors.New("unit not found")

// unitSelect - запрос столбцов единицы измерения; порядок столбцов - как в scanUnit. Последний столбец -
// число номенклатуры с этой единицей.
const unitSelect = `SELECT u.id, u.code, u.name, u.denom, (SELECT count(*) FROM item i WHERE i.unit_id = u.id)
	FROM unit u`

// scanUnit читает столбцы unitSelect.
func scanUnit(sc scanner, u *ledger.Unit, items *int64) error {
	if err := sc.Scan(&u.ID, &u.Code, &u.Name, &u.Denom, items); err != nil {
		return err
	}
	u.Used = *items > 0
	return nil
}

// ListUnits возвращает единицы измерения по коду с признаком "используется номенклатурой".
func (s *Service) ListUnits(ctx context.Context) ([]ledger.Unit, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, unitSelect+` ORDER BY u.code`)
	if err != nil {
		return nil, fmt.Errorf("list units: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Unit
	for rows.Next() {
		var u ledger.Unit
		var items int64
		if err = scanUnit(rows, &u, &items); err != nil {
			return nil, fmt.Errorf("scan unit: %w", err)
		}
		res = append(res, u)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list units: %w", err)
	}
	return res, nil
}

// readUnit читает единицу измерения и число ссылающейся на нее номенклатуры; неизвестный id - ErrUnitNotFound.
func readUnit(ctx context.Context, q queryer, id ledger.UnitID) (ledger.Unit, int64, error) {
	var u ledger.Unit
	var items int64
	err := scanUnit(q.QueryRowContext(ctx, unitSelect+` WHERE u.id = ?`, int64(id)), &u, &items)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Unit{}, 0, fmt.Errorf("%w: id %d", ErrUnitNotFound, id)
	}
	if err != nil {
		return ledger.Unit{}, 0, fmt.Errorf("read unit %d: %w", id, err)
	}
	return u, items, nil
}

// CreateUnit добавляет единицу измерения. При нарушениях возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateUnit(ctx context.Context, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error) {
	return s.saveUnit(ctx, 0, in)
}

// UpdateUnit изменяет единицу измерения. Название меняется всегда; код и точность - только пока на единицу
// не ссылается номенклатура (иначе нарушение "error.unit_used" в поле "code" или "denom"). Неизвестный id -
// ErrUnitNotFound.
func (s *Service) UpdateUnit(ctx context.Context, id ledger.UnitID, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Unit{}, nil, fmt.Errorf("%w: id %d", ErrUnitNotFound, id)
	}
	return s.saveUnit(ctx, id, in)
}

// saveUnit создает (id == 0) или изменяет единицу измерения в одной транзакции и читает результат.
func (s *Service) saveUnit(ctx context.Context, id ledger.UnitID, in ledger.UnitInput) (ledger.Unit, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Unit{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Unit{}, nil, fmt.Errorf("begin unit save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	var old ledger.Unit
	var items int64
	if id != 0 {
		if old, items, err = readUnit(ctx, tx, id); err != nil {
			return ledger.Unit{}, nil, err
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	vs := ledger.UnitInputViolations(in)
	dups, err := unitDuplicates(ctx, tx, id, in)
	if err != nil {
		return ledger.Unit{}, nil, err
	}
	vs = append(vs, dups...)
	if items > 0 {
		if in.Code != old.Code {
			vs = append(vs, ledger.UnitUsed(ledger.FieldUnitCode, id, items))
		}
		if in.Denom != old.Denom {
			vs = append(vs, ledger.UnitUsed(ledger.FieldUnitDenom, id, items))
		}
	}
	if len(vs) > 0 {
		return ledger.Unit{}, vs, nil
	}
	if id == 0 {
		var res sql.Result
		if res, err = tx.ExecContext(ctx, `INSERT INTO unit (code, name, denom) VALUES (?, ?, ?)`, in.Code, in.Name,
			int64(in.Denom)); err != nil {
			return ledger.Unit{}, nil, fmt.Errorf("insert unit %q: %w", in.Code, err)
		}
		var newID int64
		if newID, err = res.LastInsertId(); err != nil {
			return ledger.Unit{}, nil, fmt.Errorf("get unit id: %w", err)
		}
		id = ledger.UnitID(newID)
	} else if _, err = tx.ExecContext(ctx, `UPDATE unit SET code = ?, name = ?, denom = ? WHERE id = ?`, in.Code, in.Name,
		int64(in.Denom), int64(id)); err != nil {
		return ledger.Unit{}, nil, fmt.Errorf("update unit %d: %w", id, err)
	}
	u, _, err := readUnit(ctx, tx, id)
	if err != nil {
		return ledger.Unit{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Unit{}, nil, fmt.Errorf("commit unit save: %w", err)
	}
	return u, nil, nil
}

// unitDuplicates возвращает нарушения "код занят" и "название занято" другой единицей (не id). Пустые код и
// название не проверяются: их отклоняют правила предметной области.
func unitDuplicates(ctx context.Context, q queryer, id ledger.UnitID, in ledger.UnitInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	if in.Code != "" {
		taken, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM unit WHERE code = ? AND id <> ?)`, in.Code, int64(id))
		if err != nil {
			return nil, err
		}
		if taken {
			vs = append(vs, ledger.UnitCodeDuplicate(in.Code))
		}
	}
	if in.Name != "" {
		taken, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM unit WHERE name = ? AND id <> ?)`, in.Name, int64(id))
		if err != nil {
			return nil, err
		}
		if taken {
			vs = append(vs, ledger.UnitNameDuplicate(in.Name))
		}
	}
	return vs, nil
}

// DeleteUnit удаляет единицу измерения, на которую не ссылается номенклатура; иначе возвращает нарушение
// "error.unit_used" (поле "id") и ничего не меняет. Неизвестный id - ErrUnitNotFound.
func (s *Service) DeleteUnit(ctx context.Context, id ledger.UnitID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin unit delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	_, items, err := readUnit(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if items > 0 {
		return []ledger.Violation{ledger.UnitUsed(ledger.FieldUnitID, id, items)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM unit WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete unit %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit unit delete: %w", err)
	}
	return nil, nil
}
