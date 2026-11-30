package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrAnalyticNotFound - аналитики с заданным id нет.
var ErrAnalyticNotFound = errors.New("analytic not found")

// analyticSelect - запрос столбцов аналитики; порядок столбцов - как в scanAnalytic.
const analyticSelect = `SELECT id, code, name, sort_order, check_hierarchy FROM analytic_table`

// scanAnalytic читает столбцы analyticSelect.
func scanAnalytic(sc scanner, a *ledger.Analytic) error {
	return sc.Scan(&a.ID, &a.Code, &a.Name, &a.SortOrder, &a.CheckHierarchy)
}

// ListAnalytics возвращает аналитики в порядке приоритета (sort_order, id).
func (s *Service) ListAnalytics(ctx context.Context) ([]ledger.Analytic, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	return listAnalytics(ctx, db)
}

// listAnalytics читает аналитики в порядке приоритета.
func listAnalytics(ctx context.Context, q rowsQueryer) ([]ledger.Analytic, error) {
	list := []ledger.Analytic{}
	err := scanRows(ctx, q, analyticSelect+` ORDER BY sort_order, id`, nil, func(scan func(...any) error) error {
		var a ledger.Analytic
		if err := scan(&a.ID, &a.Code, &a.Name, &a.SortOrder, &a.CheckHierarchy); err != nil {
			return err
		}
		list = append(list, a)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list analytics: %w", err)
	}
	return list, nil
}

// readAnalytic читает аналитику; found = false, если ее нет.
func readAnalytic(ctx context.Context, q queryer, id ledger.AnalyticID) (a ledger.Analytic, found bool, err error) {
	err = scanAnalytic(q.QueryRowContext(ctx, analyticSelect+` WHERE id = ?`, int64(id)), &a)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Analytic{}, false, nil
	}
	if err != nil {
		return ledger.Analytic{}, false, fmt.Errorf("read analytic %d: %w", id, err)
	}
	return a, true, nil
}

// CreateAnalytic добавляет аналитику последней по приоритету. При нарушениях возвращает их и ничего не сохраняет.
func (s *Service) CreateAnalytic(ctx context.Context, in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error) {
	return s.saveAnalytic(ctx, 0, in)
}

// UpdateAnalytic изменяет код и название аналитики; смена кода переписывает префикс полных кодов всех ее значений
// в той же транзакции. Неизвестный id - нарушение (поле "id").
func (s *Service) UpdateAnalytic(ctx context.Context, id ledger.AnalyticID,
	in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Analytic{}, []ledger.Violation{ledger.AnalyticUnknown(ledger.FieldAnalyticID, id)}, nil
	}
	return s.saveAnalytic(ctx, id, in)
}

// saveAnalytic создает (id == 0) или изменяет аналитику в одной транзакции и читает результат.
func (s *Service) saveAnalytic(ctx context.Context, id ledger.AnalyticID,
	in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error) {
	return inTx(ctx, s, "analytic save", func(tx *sql.Tx) (ledger.Analytic, []ledger.Violation, error) {
		saved, vs, err := writeAnalytic(ctx, tx, id, in)
		if err != nil || len(vs) > 0 {
			return ledger.Analytic{}, vs, err
		}
		a, _, err := readAnalytic(ctx, tx, saved)
		return a, nil, err
	})
}

// writeAnalytic проверяет и записывает аналитику в транзакции tx: код, название, уникальность кода. При смене кода
// переписывает префикс полных кодов значений аналитики. При нарушениях ничего не записывает.
func writeAnalytic(ctx context.Context, tx *sql.Tx, id ledger.AnalyticID,
	in ledger.AnalyticInput) (ledger.AnalyticID, []ledger.Violation, error) {
	var cur ledger.Analytic
	if id != 0 {
		a, found, err := readAnalytic(ctx, tx, id)
		if err != nil {
			return 0, nil, err
		}
		if !found {
			return 0, []ledger.Violation{ledger.AnalyticUnknown(ledger.FieldAnalyticID, id)}, nil
		}
		cur = a
	}
	vs := ledger.AnalyticInputViolations(in)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code.Validate() == nil {
		taken, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM analytic_table WHERE code = ? AND id <> ?)`,
			string(in.Code), int64(id))
		if err != nil {
			return 0, nil, err
		}
		if taken {
			vs = append(vs, ledger.AnalyticCodeDuplicate(in.Code))
		}
	}
	if len(vs) > 0 {
		return 0, vs, nil
	}
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO analytic_table (code, name, check_hierarchy, sort_order)
		  VALUES (?, ?, ?, (SELECT ifnull(max(sort_order), 0) + ? FROM analytic_table))`,
			string(in.Code), in.Name, in.CheckHierarchy, ledger.AnalyticSortStep)
		if err != nil {
			return 0, nil, fmt.Errorf("insert analytic %q: %w", in.Code, err)
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return 0, nil, fmt.Errorf("get analytic id: %w", err)
		}
		return ledger.AnalyticID(newID), nil, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE analytic_table SET code = ?, name = ?, check_hierarchy = ? WHERE id = ?`,
		string(in.Code), in.Name, in.CheckHierarchy, int64(id)); err != nil {
		return 0, nil, fmt.Errorf("update analytic %d: %w", id, err)
	}
	if in.Code != cur.Code {
		// Префикс "<старый код>~" заменяется на "<новый код>~": коды аналитик без '~', поэтому новые полные коды
		// не совпадут ни с кодами других аналитик, ни со старыми кодами этой.
		if _, err := tx.ExecContext(ctx, `UPDATE analytic_value SET full_code = ? || substr(full_code, length(?) + 1)
		  WHERE analytic_id = ?`, string(in.Code), string(cur.Code), int64(id)); err != nil {
			return 0, nil, fmt.Errorf("rewrite full codes of analytic %d: %w", id, err)
		}
	}
	return id, nil, nil
}

// DeleteAnalytic удаляет аналитику вместе со значениями и наборами, в которые они входят (каскад БД), и закрывает
// дыры в нумерации вложенных множеств значений в одной транзакции. Неизвестный id и аналитика, наборы со значениями
// которой используются в документах, проводках или настройках счетов, - нарушения (поле "id").
func (s *Service) DeleteAnalytic(ctx context.Context, id ledger.AnalyticID) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, "analytic delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		if vs, err := analyticDeleteViolations(ctx, tx, id); err != nil || len(vs) > 0 {
			return vs, err
		}
		// Значения аналитики - целые деревья с корнями уровня 0; их границы читаются до каскадного удаления.
		var roots []treeBounds
		err := scanRows(ctx, tx, `SELECT id, lft, rgt FROM analytic_value WHERE analytic_id = ? AND level = 0
		  ORDER BY lft DESC`, []any{int64(id)}, func(scan func(...any) error) error {
			var b treeBounds
			if err := scan(&b.ID, &b.Lft, &b.Rgt); err != nil {
				return err
			}
			roots = append(roots, b)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("read value roots of analytic %d: %w", id, err)
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM analytic_table WHERE id = ?`, int64(id)); err != nil {
			return nil, fmt.Errorf("delete analytic %d: %w", id, err)
		}
		// Дыры закрываются справа налево: сдвиг правой дыры не меняет границ левых.
		for _, b := range roots {
			if err = closeGap(ctx, tx, tableAnalyticValues, b.Rgt, b.Rgt-b.Lft+1); err != nil {
				return nil, fmt.Errorf("delete analytic %d: %w", id, err)
			}
		}
		return nil, nil
	})
}

// analyticDeleteViolations проверяет, что аналитику id можно удалить: она есть и наборы с ее значениями не
// используются.
func analyticDeleteViolations(ctx context.Context, tx *sql.Tx, id ledger.AnalyticID) ([]ledger.Violation, error) {
	_, found, err := readAnalytic(ctx, tx, id)
	if err != nil || !found {
		if err != nil {
			return nil, err
		}
		return []ledger.Violation{ledger.AnalyticUnknown(ledger.FieldAnalyticID, id)}, nil
	}
	used, err := analyticInUse(ctx, tx, id)
	if err != nil || !used {
		return nil, err
	}
	return []ledger.Violation{ledger.AnalyticInUse(id)}, nil
}

// MoveAnalytic меняет sort_order аналитики с соседней выше (up) или ниже по приоритету и возвращает аналитики в
// новом порядке; на краю списка ничего не меняет. Неизвестный id - ErrAnalyticNotFound.
func (s *Service) MoveAnalytic(ctx context.Context, id ledger.AnalyticID, up bool) ([]ledger.Analytic, error) {
	list, _, err := inTx(ctx, s, "analytic move", func(tx *sql.Tx) ([]ledger.Analytic, []ledger.Violation, error) {
		cur, found, err := readAnalytic(ctx, tx, id)
		if err != nil {
			return nil, nil, err
		}
		if !found {
			return nil, nil, fmt.Errorf("%w: id %d", ErrAnalyticNotFound, id)
		}
		query := analyticSelect + ` WHERE (sort_order, id) > (?, ?) ORDER BY sort_order, id LIMIT 1`
		if up {
			query = analyticSelect + ` WHERE (sort_order, id) < (?, ?) ORDER BY sort_order DESC, id DESC LIMIT 1`
		}
		var next ledger.Analytic
		switch err = scanAnalytic(tx.QueryRowContext(ctx, query, cur.SortOrder, int64(cur.ID)), &next); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, nil, fmt.Errorf("read neighbour of analytic %d: %w", id, err)
		default:
			if err = swapAnalyticOrder(ctx, tx, cur, next); err != nil {
				return nil, nil, err
			}
		}
		list, err := listAnalytics(ctx, tx)
		return list, nil, err
	})
	return list, err
}

// swapAnalyticOrder меняет местами sort_order аналитик a и b. sort_order уникален, поэтому a сначала получает
// временное отрицательное значение (у аналитик sort_order всегда положителен).
func swapAnalyticOrder(ctx context.Context, tx *sql.Tx, a, b ledger.Analytic) error {
	for _, st := range []struct {
		id    ledger.AnalyticID
		order int64
	}{{a.ID, -a.SortOrder}, {b.ID, a.SortOrder}, {a.ID, b.SortOrder}} {
		if _, err := tx.ExecContext(ctx, `UPDATE analytic_table SET sort_order = ? WHERE id = ?`, st.order, int64(st.id)); err != nil {
			return fmt.Errorf("update sort order of analytic %d: %w", st.id, err)
		}
	}
	return nil
}

// seedAnalytics создает в новой БД аналитики ledger.DefaultAnalytics (в порядке приоритета) с названиями на языке
// lang, у каждой - одно значение верхнего уровня. В существующие БД аналитики не добавляются.
func seedAnalytics(ctx context.Context, tx *sql.Tx, lang i18n.Lang) error {
	for _, d := range ledger.DefaultAnalytics() {
		id, vs, err := writeAnalytic(ctx, tx, 0, ledger.AnalyticInput{Code: d.Code, Name: i18n.T(lang, d.NameKey)})
		if err == nil && len(vs) == 0 {
			_, vs, err = writeAnalyticValue(ctx, tx, 0, ledger.AnalyticValueInput{Analytic: id, Code: d.ValueCode,
				Name: i18n.T(lang, d.ValueNameKey)})
		}
		if err != nil {
			return fmt.Errorf("seed analytic %q: %w", d.Code, err)
		}
		if len(vs) > 0 {
			return fmt.Errorf("seed analytic %q: %s", d.Code, vs[0].Message)
		}
	}
	return nil
}

// seedCounterpartyValues добавляет в новую БД значения аналитики COUNTERPARTY по дереву tree (названия на языке lang)
// и для каждого значения - набор аналитик из одного этого значения. Возвращает id наборов по полному коду значения.
// Пустое дерево ничего не меняет.
func seedCounterpartyValues(ctx context.Context, tx *sql.Tx, lang i18n.Lang,
	tree []ledger.ChartAnalyticValue) (map[string]ledger.AnalyticSetID, error) {
	sets := map[string]ledger.AnalyticSetID{}
	if len(tree) == 0 {
		return sets, nil
	}
	var analytic int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM analytic_table WHERE code = ?`,
		string(ledger.CounterpartyAnalyticCode)).Scan(&analytic); err != nil {
		return nil, fmt.Errorf("find analytic %s: %w", ledger.CounterpartyAnalyticCode, err)
	}
	var walk func(nodes []ledger.ChartAnalyticValue, parent ledger.AnalyticValueID, path []ledger.AnalyticValueCode) error
	walk = func(nodes []ledger.ChartAnalyticValue, parent ledger.AnalyticValueID, path []ledger.AnalyticValueCode) error {
		for _, n := range nodes {
			id, vs, err := writeAnalyticValue(ctx, tx, 0, ledger.AnalyticValueInput{Analytic: ledger.AnalyticID(analytic),
				Parent: parent, Code: n.Code, Name: i18n.T(lang, n.NameKey)})
			if err != nil {
				return err
			}
			p := append(append([]ledger.AnalyticValueCode(nil), path...), n.Code)
			fullCode := ledger.AnalyticValueFullCode(ledger.CounterpartyAnalyticCode, p...)
			if len(vs) > 0 {
				return fmt.Errorf("seed analytic value %q: %s", fullCode, vs[0].Message)
			}
			pairs := []ledger.AnalyticPair{{Analytic: ledger.AnalyticID(analytic), Value: id}}
			set, err := insertAnalyticSet(ctx, tx, ledger.AnalyticSignature(pairs), pairs)
			if err != nil {
				return err
			}
			sets[fullCode] = ledger.AnalyticSetID(set)
			if err = walk(n.Children, id, p); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(tree, 0, nil); err != nil {
		return nil, err
	}
	return sets, nil
}
