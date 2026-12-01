package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// effectiveCostMethod - выражение действующего способа оценки группы номенклатуры с псевдонимом g: собственный либо
// ближайшего предка с заданным, иначе 'average'.
var effectiveCostMethod = `ifnull(` + groupAncestorValue("cost_method_id") + `, '` + string(ledger.CostAverage) + `')`

// itemCostMethods возвращает действующий способ оценки каждой номенклатуры items: способ ее группы, иначе ближайшего
// предка группы с заданным, иначе средняя. В результате есть каждый запрошенный id; неизвестный id - ErrItemNotFound.
func itemCostMethods(ctx context.Context, q queryer, items []ledger.ItemID) (map[ledger.ItemID]ledger.CostMethod, error) {
	res := make(map[ledger.ItemID]ledger.CostMethod, len(items))
	for _, id := range items {
		if _, done := res[id]; done {
			continue
		}
		var m ledger.CostMethod
		err := q.QueryRowContext(ctx, `SELECT `+effectiveCostMethod+` FROM item i
		  JOIN item_group g ON g.id = i.item_group_id WHERE i.id = +?`, int64(id)).Scan(&m)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", ErrItemNotFound, id)
		}
		if err != nil {
			return nil, fmt.Errorf("read cost method of item %d: %w", id, err)
		}
		res[id] = m
	}
	return res, nil
}

// usedItemCost - номенклатура, у которой способ оценки менять нельзя, с ее действующим способом.
type usedItemCost struct {
	id     ledger.ItemID
	name   string
	method ledger.CostMethod
}

// usedItemCosts возвращает номенклатуру, отобранную условием scope (псевдонимы i - item, g - ее группа; args -
// параметры условия), у которой есть ненулевой остаток на каком-либо складе или проведенные строки со складом, с
// действующими способами оценки; порядок - по названию.
func usedItemCosts(ctx context.Context, q rowsQueryer, scope string, args ...any) ([]usedItemCost, error) {
	var res []usedItemCost
	err := scanRows(ctx, q, `SELECT i.id, i.name, `+effectiveCostMethod+` FROM item i
	  JOIN item_group g ON g.id = i.item_group_id
	  WHERE `+scope+` AND (EXISTS (SELECT 1 FROM item_stocks s WHERE s.item_id = i.id AND (s.qty <> 0 OR s.amount <> 0))
	    OR EXISTS (SELECT 1 FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
	      WHERE t.item_id = i.id AND t.location_id IS NOT NULL AND b.posted = 1))
	  ORDER BY i.name, i.id`, args, func(scan func(...any) error) error {
		var u usedItemCost
		if err := scan(&u.id, &u.name, &u.method); err != nil {
			return err
		}
		res = append(res, u)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read used items for cost method check: %w", err)
	}
	return res, nil
}

// costMethodChangeViolations сравнивает способы оценки номенклатуры before (прочитанные usedItemCosts до изменения)
// с действующими сейчас - после изменения в той же транзакции. Если способ сменился хотя бы у одной, возвращает
// нарушение ledger.KeyItemCostMethodLocked с полем field (транзакцию нужно откатить).
func costMethodChangeViolations(ctx context.Context, q queryer, field string,
	before []usedItemCost) ([]ledger.Violation, error) {
	if len(before) == 0 {
		return nil, nil
	}
	ids := make([]ledger.ItemID, len(before))
	for i, u := range before {
		ids[i] = u.id
	}
	after, err := itemCostMethods(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, u := range before {
		if after[u.id] != u.method {
			names = append(names, u.name)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	return []ledger.Violation{ledger.ItemCostMethodLocked(field, names)}, nil
}
