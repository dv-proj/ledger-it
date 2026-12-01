package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrItemNotFound - номенклатуры с заданным id нет.
var ErrItemNotFound = errors.New("item not found")

// itemSelect - запрос номенклатуры со справочниками, признаками "есть остатки" и "есть в проводках" и действующим
// способом оценки группы; порядок столбцов - как в scanItem.
var itemSelect = `SELECT i.id, ifnull(i.sku, ''), i.name, g.id, g.full_code, g.name, t.id, t.label,
	        u.id, u.code, u.name, u.denom, EXISTS (SELECT 1 FROM item_stocks s WHERE s.item_id = i.id),
	        (EXISTS (SELECT 1 FROM ledger_trans x WHERE x.item_id = i.id)
	         OR EXISTS (SELECT 1 FROM invent_trans y WHERE y.item_id = i.id)
	         OR EXISTS (SELECT 1 FROM purch_line pl WHERE pl.item_id = i.id)
	         OR EXISTS (SELECT 1 FROM sales_line sl WHERE sl.item_id = i.id)
	         OR EXISTS (SELECT 1 FROM contract_vendor_template vt WHERE vt.item_id = i.id)
	         OR EXISTS (SELECT 1 FROM contract_vendor_line vl WHERE vl.item_id = i.id)
	         OR EXISTS (SELECT 1 FROM contract_vendor_amend_line va WHERE va.item_id = i.id)),
	        ` + effectiveCostMethod + `
	FROM item i
	JOIN item_group g ON g.id = i.item_group_id
	JOIN item_type t ON t.id = i.item_type_id
	JOIN unit u ON u.id = i.unit_id`

// scanItem читает столбцы itemSelect.
func scanItem(sc scanner, it *ledger.Item) error {
	return sc.Scan(&it.ID, &it.SKU, &it.Name, &it.Group.ID, &it.Group.FullCode, &it.Group.Name, &it.Type.ID, &it.Type.Label,
		&it.Unit.ID, &it.Unit.Code, &it.Unit.Name, &it.Unit.Denom, &it.HasStocks, &it.HasOperations,
		&it.CostMethodEffective)
}

// matchesSearch сообщает, что хотя бы одно из полей содержит подстроку search без учета регистра (Unicode);
// пустая подстрока подходит всему.
func matchesSearch(search string, fields ...string) bool {
	search = strings.ToLower(strings.TrimSpace(search))
	if search == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), search) {
			return true
		}
	}
	return false
}

// subgroupCond - условие "группа g входит в поддерево группы с id ?": принимает три одинаковых параметра
// (признак фильтра - 0 значит без ограничения, и id дважды для границ).
const subgroupCond = `(? = 0 OR (g.lft >= (SELECT lft FROM item_group WHERE id = ?)
	  AND g.rgt <= (SELECT rgt FROM item_group WHERE id = ?)))`

// ListItems возвращает номенклатуру по фильтру в порядке групп (обход дерева), затем по названию. Группа
// фильтра без Subgroups - только ее собственная номенклатура; неизвестная группа - пустой результат.
func (s *Service) ListItems(ctx context.Context, f ledger.ItemFilter) ([]ledger.Item, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	query, args := itemSelect+` WHERE (? = 0 OR g.id = ?) ORDER BY g.lft, i.name, i.id`, []any{int64(f.Group), int64(f.Group)}
	if f.Subgroups {
		query = itemSelect + ` WHERE ` + subgroupCond + ` ORDER BY g.lft, i.name, i.id`
		args = []any{int64(f.Group), int64(f.Group), int64(f.Group)}
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Item
	for rows.Next() {
		var it ledger.Item
		if err = scanItem(rows, &it); err != nil {
			return nil, fmt.Errorf("scan item: %w", err)
		}
		if matchesSearch(f.Search, it.Name, it.SKU) {
			res = append(res, it)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	return res, nil
}

// ListItemTypes возвращает типы номенклатуры по sort_order, затем по id; названия на языке БД.
func (s *Service) ListItemTypes(ctx context.Context) ([]ledger.ItemType, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT id, label FROM item_type ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list item types: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ItemType
	for rows.Next() {
		var t ledger.ItemType
		if err = rows.Scan(&t.ID, &t.Label); err != nil {
			return nil, fmt.Errorf("scan item type: %w", err)
		}
		res = append(res, t)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list item types: %w", err)
	}
	return res, nil
}

// readItem читает номенклатуру; неизвестный id - ErrItemNotFound.
func readItem(ctx context.Context, q queryer, id ledger.ItemID) (ledger.Item, error) {
	var it ledger.Item
	err := scanItem(q.QueryRowContext(ctx, itemSelect+` WHERE i.id = ?`, int64(id)), &it)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Item{}, fmt.Errorf("%w: id %d", ErrItemNotFound, id)
	}
	if err != nil {
		return ledger.Item{}, fmt.Errorf("read item %d: %w", id, err)
	}
	return it, nil
}

// CreateItem добавляет номенклатуру. При любом нарушении возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateItem(ctx context.Context, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error) {
	return s.saveItem(ctx, 0, in)
}

// UpdateItem изменяет номенклатуру (в том числе переносит в другую группу). Номенклатуру с остатками или с
// проведенными проводками нельзя сделать услугой; номенклатуре с остатками или любыми проводками нельзя сменить
// единицу измерения. Неизвестный id - ErrItemNotFound.
func (s *Service) UpdateItem(ctx context.Context, id ledger.ItemID, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Item{}, nil, fmt.Errorf("%w: id %d", ErrItemNotFound, id)
	}
	return s.saveItem(ctx, id, in)
}

// saveItem создает (id == 0) или изменяет номенклатуру в одной транзакции и читает результат.
func (s *Service) saveItem(ctx context.Context, id ledger.ItemID, in ledger.ItemInput) (ledger.Item, []ledger.Violation, error) {
	return inTx(ctx, s, "item save", func(tx *sql.Tx) (ledger.Item, []ledger.Violation, error) {
		var err error
		var cur ledger.Item
		if id != 0 {
			if cur, err = readItem(ctx, tx, id); err != nil {
				return ledger.Item{}, nil, err
			}
		}
		in.Name, in.SKU = strings.TrimSpace(in.Name), strings.TrimSpace(in.SKU)
		vs, err := itemViolations(ctx, tx, cur, in)
		if err != nil || len(vs) > 0 {
			return ledger.Item{}, vs, err
		}
		if id == 0 {
			var res sql.Result
			if res, err = tx.ExecContext(ctx, `INSERT INTO item (item_group_id, sku, name, item_type_id, unit_id)
			  VALUES (?, ?, ?, ?, ?)`, int64(in.Group), nullIfEmpty(in.SKU), in.Name, string(in.Type), int64(in.Unit)); err != nil {
				return ledger.Item{}, nil, fmt.Errorf("insert item %q: %w", in.Name, err)
			}
			var newID int64
			if newID, err = res.LastInsertId(); err != nil {
				return ledger.Item{}, nil, fmt.Errorf("get item id: %w", err)
			}
			id = ledger.ItemID(newID)
		} else if vs, err = updateItem(ctx, tx, cur, in); err != nil || len(vs) > 0 {
			return ledger.Item{}, vs, err
		}
		it, err := readItem(ctx, tx, id)
		if err != nil {
			return ledger.Item{}, nil, err
		}
		return it, nil, nil
	})
}

// updateItem записывает проверенные значения in номенклатуры cur. Смена группы не должна менять действующий способ
// оценки номенклатуры с остатками или проведенными строками по складам: иначе возвращается нарушение (запись
// остается в транзакции, ее нужно откатить, как делает inTx).
func updateItem(ctx context.Context, tx *sql.Tx, cur ledger.Item, in ledger.ItemInput) ([]ledger.Violation, error) {
	var used []usedItemCost
	if in.Group != cur.Group.ID {
		var err error
		if used, err = usedItemCosts(ctx, tx, `i.id = +?`, int64(cur.ID)); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE item SET item_group_id = ?, sku = ?, name = ?, item_type_id = ?, unit_id = ?
	  WHERE id = ?`, int64(in.Group), nullIfEmpty(in.SKU), in.Name, string(in.Type), int64(in.Unit), int64(cur.ID)); err != nil {
		return nil, fmt.Errorf("update item %d: %w", cur.ID, err)
	}
	return costMethodChangeViolations(ctx, tx, ledger.FieldItemGroup, used)
}

// itemViolations возвращает все нарушения значений in номенклатуры cur (нулевой cur.ID - создаваемая): правила
// предметной области, существование группы и единицы, уникальность названия в группе и артикула, запреты
// для номенклатуры с остатками и проводками.
func itemViolations(ctx context.Context, q queryer, cur ledger.Item, in ledger.ItemInput) ([]ledger.Violation, error) {
	vs := ledger.ItemInputViolations(in)
	groupOK, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM item_group WHERE id = ?)`, int64(in.Group))
	if err != nil {
		return nil, err
	}
	if !groupOK {
		vs = append(vs, ledger.ItemGroupUnknown(in.Group))
	}
	unitOK, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM unit WHERE id = ?)`, int64(in.Unit))
	if err != nil {
		return nil, err
	}
	if !unitOK {
		vs = append(vs, ledger.ItemUnitUnknown(in.Unit))
	}
	if groupOK && in.Name != "" {
		var taken bool
		if taken, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM item WHERE item_group_id = ? AND name = ? AND id <> ?)`,
			int64(in.Group), in.Name, int64(cur.ID)); err != nil {
			return nil, err
		}
		if taken {
			vs = append(vs, ledger.ItemNameDuplicate(in.Name))
		}
	}
	if in.SKU != "" {
		var taken bool
		if taken, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM item WHERE sku = ? AND id <> ?)`, in.SKU,
			int64(cur.ID)); err != nil {
			return nil, err
		}
		if taken {
			vs = append(vs, ledger.ItemSKUDuplicate(in.SKU))
		}
	}
	lockVs, err := itemUsageViolations(ctx, q, cur, in)
	if err != nil {
		return nil, err
	}
	return append(vs, lockVs...), nil
}

// itemUsageViolations возвращает запреты изменения номенклатуры cur, которая уже учитывается: услугой нельзя сделать
// номенклатуру с остатками, с проведенными проводками (их остатки уже учтены) и со строками складских журналов,
// единицу измерения нельзя сменить при остатках и любых проводках (количества записаны в единицах номенклатуры).
func itemUsageViolations(ctx context.Context, q queryer, cur ledger.Item, in ledger.ItemInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	if in.Type == ledger.ItemTypeService && cur.ID != 0 && cur.Type.ID != ledger.ItemTypeService {
		posted, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
		  WHERE t.item_id = ? AND b.posted = 1)`, int64(cur.ID))
		if err != nil {
			return nil, err
		}
		if cur.HasStocks || posted {
			vs = append(vs, ledger.ItemHasStocks(ledger.FieldItemType, cur.ID))
		}
		inInvent, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM invent_trans WHERE item_id = ?)`, int64(cur.ID))
		if err != nil {
			return nil, err
		}
		if inInvent {
			vs = append(vs, ledger.ItemInInventJournal(cur.ID))
		}
	}
	if (cur.HasStocks || cur.HasOperations) && in.Unit != cur.Unit.ID {
		vs = append(vs, ledger.ItemUnitLocked(cur.ID))
	}
	return vs, nil
}

// DeleteItem удаляет номенклатуру без остатков (ни одной строки item_stocks) и без проводок; иначе возвращает
// нарушение (поле "id": проводки важнее остатков) и ничего не меняет. Неизвестный id - ErrItemNotFound.
func (s *Service) DeleteItem(ctx context.Context, id ledger.ItemID) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, "item delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		it, err := readItem(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if it.HasOperations {
			return []ledger.Violation{ledger.ItemHasOperations(id)}, nil
		}
		if it.HasStocks {
			return []ledger.Violation{ledger.ItemHasStocks(ledger.FieldItemID, id)}, nil
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM item WHERE id = ?`, int64(id)); err != nil {
			return nil, fmt.Errorf("delete item %d: %w", id, err)
		}
		return nil, nil
	})
}
