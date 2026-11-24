package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ListItemStocks возвращает остатки номенклатуры по фильтру: по группам (обход дерева), названию номенклатуры,
// коду места хранения, счету остатка и коду валюты. Фильтр по группе включает подгруппы.
func (s *Service) ListItemStocks(ctx context.Context, f ledger.ItemStockFilter) ([]ledger.ItemStock, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT i.id, ifnull(i.sku, ''), i.name, g.full_code, t.id, t.label,
	        l.id, l.code, l.name, a.id, a.full_code, a.name, c.id, c.denom, c.symbol, u.id, u.code, u.name, u.denom, s.qty, s.amount
	  FROM item_stocks s
	  JOIN item i ON i.id = s.item_id
	  JOIN item_group g ON g.id = i.item_group_id
	  JOIN item_type t ON t.id = i.item_type_id
	  JOIN unit u ON u.id = i.unit_id
	  JOIN location l ON l.id = s.location_id
	  JOIN ledger_accounts a ON a.id = s.ledger_account_id
	  JOIN currency c ON c.id = s.currency_id
	 WHERE (? = 0 OR s.location_id = ?) AND (? = '' OR s.currency_id = ?) AND (? = 0 OR s.item_id = ?)
	   AND (? = 0 OR s.ledger_account_id = ?)
	   AND `+subgroupCond+` AND (? = 0 OR s.qty > 0)
	 ORDER BY g.lft, i.name, i.id, l.code, a.full_code`,
		int64(f.Location), int64(f.Location), string(f.Currency), string(f.Currency), int64(f.Item), int64(f.Item),
		int64(f.Account), int64(f.Account),
		int64(f.Group), int64(f.Group), int64(f.Group), f.HideZero)
	if err != nil {
		return nil, fmt.Errorf("list item stocks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.ItemStock
	for rows.Next() {
		var st ledger.ItemStock
		var symbol sql.NullString
		if err = rows.Scan(&st.Item.ID, &st.Item.SKU, &st.Item.Name, &st.Item.GroupFullCode, &st.Type.ID, &st.Type.Label,
			&st.Location.ID, &st.Location.Code, &st.Location.Name, &st.Account.ID, &st.Account.FullCode,
			&st.Account.Name, &st.Currency.ID, &st.Currency.Denom, &symbol,
			&st.Unit.ID, &st.Unit.Code, &st.Unit.Name, &st.Unit.Denom, &st.Qty, &st.Amount); err != nil {
			return nil, fmt.Errorf("scan item stock: %w", err)
		}
		st.Currency.Symbol = symbol.String
		if matchesSearch(f.Search, st.Item.Name, st.Item.SKU) {
			res = append(res, st)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list item stocks: %w", err)
	}
	return res, nil
}
