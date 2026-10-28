package app

import "github.com/dv-proj/ledger-it/internal/domain/shared"

// StockFilter — фильтр отчёта по запасам.
type StockFilter struct {
	AsOf          shared.Date // 0 = текущие остатки
	Warehouse     shared.WarehouseID
	CommodityKind shared.CommodityKind // "" = все
}

// StockRow — остаток товара на складе. AvgCost — стоимость единицы (10^scale минимальных единиц) в минимальных единицах базовой валюты.
type StockRow struct {
	Warehouse shared.WarehouseID
	Commodity shared.CommodityID
	AccountID shared.AccountID
	Qty       shared.Quantity
	Value     shared.Amount
	AvgCost   shared.Amount
}

// ConsumptionFilter — фильтр отчёта о потреблении.
type ConsumptionFilter struct {
	From, To  shared.Date
	Warehouse shared.WarehouseID
	Commodity shared.CommodityID
}

// ConsumptionRow — потреблённое количество и стоимость (положительные).
type ConsumptionRow struct {
	Commodity shared.CommodityID
	Warehouse shared.WarehouseID
	Qty       shared.Quantity
	Value     shared.Amount
}
