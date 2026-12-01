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

// enumTable - таблица-перечисление, доступная для правки: имя таблицы и столбец названия. Запросы к таблице
// строятся только из этих значений (белый список enumTables), значения пользователя передаются параметрами.
type enumTable struct {
	table string
	label string
}

// enumLabelCol - столбец названия у большинства таблиц-перечислений.
const enumLabelCol = "label"

// enumTables - белый список перечислений: код -> таблица. Код перечисления совпадает с именем таблицы.
var enumTables = func() map[ledger.EnumCode]enumTable {
	res := map[ledger.EnumCode]enumTable{}
	for _, t := range []enumTable{
		{table: "account_kind", label: "name"},
		{table: "ledger_operation", label: enumLabelCol},
		{table: "invent_operation", label: enumLabelCol},
		{table: "item_type", label: enumLabelCol},
		{table: "cost_method", label: enumLabelCol},
		{table: "contract_kind", label: enumLabelCol},
		{table: "contract_state", label: enumLabelCol},
		{table: "contract_operation", label: enumLabelCol},
		{table: "contract_repayment_kind", label: enumLabelCol},
	} {
		res[ledger.EnumCode(t.table)] = t
	}
	return res
}()

// lookupEnum возвращает таблицу перечисления; неизвестный код - ledger.ErrUnknownEnum.
func lookupEnum(code ledger.EnumCode) (enumTable, error) {
	t, ok := enumTables[code]
	if !ok {
		return enumTable{}, fmt.Errorf("%w: %q", ledger.ErrUnknownEnum, code)
	}
	return t, nil
}

// ListEnumItems возвращает строки перечисления code по sort_order, id. Неизвестный код - ledger.ErrUnknownEnum.
func (s *Service) ListEnumItems(ctx context.Context, code ledger.EnumCode) ([]ledger.EnumItem, error) {
	t, err := lookupEnum(code)
	if err != nil {
		return nil, err
	}
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	return t.list(ctx, db)
}

// list читает строки перечисления по sort_order, id.
func (t enumTable) list(ctx context.Context, q rowsQueryer) ([]ledger.EnumItem, error) {
	res := []ledger.EnumItem{}
	//nolint:gosec // таблица и столбец - из белого списка enumTables
	err := scanRows(ctx, q, `SELECT id, `+t.label+`, sort_order FROM `+t.table+` ORDER BY sort_order, id`, nil,
		func(scan func(...any) error) error {
			var it ledger.EnumItem
			if err := scan(&it.ID, &it.Label, &it.SortOrder); err != nil {
				return err
			}
			res = append(res, it)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", t.table, err)
	}
	return res, nil
}

// UpdateEnumItems изменяет название и порядок показа строк перечисления code в одной транзакции и возвращает все
// строки перечисления. Корректность значений проверяет БД (NOT NULL, CHECK, UNIQUE): нарушения ограничений
// собираются по всем строкам и возвращаются, и тогда ничего не сохраняется. Обмен значениями между строками
// допустим. Неизвестный код - ledger.ErrUnknownEnum, неизвестный или повторный id строки - ошибка.
func (s *Service) UpdateEnumItems(ctx context.Context, code ledger.EnumCode,
	items []ledger.EnumItem) ([]ledger.EnumItem, []ledger.Violation, error) {
	t, err := lookupEnum(code)
	if err != nil {
		return nil, nil, err
	}
	return inTx(ctx, s, t.table+" update", readAfter(func(tx *sql.Tx) ([]ledger.Violation, error) {
		return t.update(ctx, tx, items)
	}, func(tx *sql.Tx) ([]ledger.EnumItem, error) {
		return t.list(ctx, tx)
	}))
}

// update записывает значения строк в транзакции tx. Сначала строки переносятся на временные значения, которые не
// совпадают с настоящими (название - управляющий символ плюс id, порядок - ниже наименьшего в таблице), затем
// получают окончательные значения по одной: так обмен значениями между строками не нарушает UNIQUE. Ошибка
// ограничения откатывает только свой оператор, поэтому проверка продолжается по остальным строкам.
func (t enumTable) update(ctx context.Context, tx *sql.Tx, items []ledger.EnumItem) ([]ledger.Violation, error) {
	seen := make(map[ledger.EnumItemID]bool, len(items))
	for _, it := range items {
		if seen[it.ID] {
			return nil, fmt.Errorf("duplicate %s item %q in request", t.table, it.ID)
		}
		seen[it.ID] = true
		//nolint:gosec // таблица и столбец - из белого списка enumTables
		res, err := tx.ExecContext(ctx, `UPDATE `+t.table+` SET `+t.label+` = char(1) || id,
			sort_order = (SELECT min(sort_order) FROM `+t.table+`) - 1 WHERE id = ?`, string(it.ID))
		if err != nil {
			return nil, fmt.Errorf("move %s item %q: %w", t.table, it.ID, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("move %s item %q: %w", t.table, it.ID, err)
		}
		if n == 0 {
			return nil, fmt.Errorf("%w: %s %q", ledger.ErrEnumItemNotFound, t.table, it.ID)
		}
	}
	var vs []ledger.Violation
	for i, it := range items {
		//nolint:gosec // таблица и столбец - из белого списка enumTables
		_, err := tx.ExecContext(ctx, `UPDATE `+t.table+` SET `+t.label+` = ? WHERE id = ?`, it.Label, string(it.ID))
		v, err := t.labelViolation(err, i, it)
		if err != nil {
			return nil, fmt.Errorf("update %s item %q label: %w", t.table, it.ID, err)
		}
		vs = append(vs, v...)
		//nolint:gosec // таблица - из белого списка enumTables
		_, err = tx.ExecContext(ctx, `UPDATE `+t.table+` SET sort_order = ? WHERE id = ?`, it.SortOrder, string(it.ID))
		if v, err = t.sortOrderViolation(err, i, it); err != nil {
			return nil, fmt.Errorf("update %s item %q sort order: %w", t.table, it.ID, err)
		}
		vs = append(vs, v...)
	}
	return vs, nil
}

// labelViolation переводит ошибку изменения названия строки i запроса в нарушения: пустое название (CHECK, NOT NULL)
// или занятое (UNIQUE). Прочие ошибки, в том числе нарушения других ограничений, возвращаются как есть.
func (t enumTable) labelViolation(err error, i int, it ledger.EnumItem) ([]ledger.Violation, error) {
	switch code, msg, ok := constraintFailure(err); {
	case err == nil:
		return nil, nil
	case !ok:
		return nil, err
	case t.labelTaken(err):
		return []ledger.Violation{ledger.EnumLabelDuplicate(i, it.Label)}, nil
	case code == sqlite3.SQLITE_CONSTRAINT_NOTNULL && strings.Contains(msg, t.table+"."+t.label),
		code == sqlite3.SQLITE_CONSTRAINT_CHECK && strings.Contains(msg, t.label):
		return []ledger.Violation{ledger.EnumLabelRequired(i, it.ID)}, nil
	default:
		return nil, err
	}
}

// labelTaken сообщает, что err - нарушение уникальности названия строки перечисления.
func (t enumTable) labelTaken(err error) bool {
	code, msg, ok := constraintFailure(err)
	return ok && code == sqlite3.SQLITE_CONSTRAINT_UNIQUE && strings.Contains(msg, t.table+"."+t.label)
}

// sortOrderViolation переводит ошибку изменения порядка показа строки i запроса в нарушение "порядок занят"
// (UNIQUE). Прочие ошибки возвращаются как есть.
func (t enumTable) sortOrderViolation(err error, i int, it ledger.EnumItem) ([]ledger.Violation, error) {
	if err == nil {
		return nil, nil
	}
	if code, msg, ok := constraintFailure(err); ok && code == sqlite3.SQLITE_CONSTRAINT_UNIQUE &&
		strings.Contains(msg, t.table+".sort_order") {
		return []ledger.Violation{ledger.EnumSortOrderDuplicate(i, it.SortOrder)}, nil
	}
	return nil, err
}

// constraintFailure сообщает, что err - нарушение ограничения SQLite, и возвращает расширенный код и текст ошибки.
func constraintFailure(err error) (code int, msg string, ok bool) {
	var se *sqlite.Error
	if !errors.As(err, &se) || se.Code()&0xff != sqlite3.SQLITE_CONSTRAINT {
		return 0, "", false
	}
	return se.Code(), se.Error(), true
}
