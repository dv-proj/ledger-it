package ledger

// Quantity - количество номенклатуры в минимальных единицах ее единицы измерения (unit.denom).
type Quantity int64

// LocationRef - краткие сведения о месте хранения.
type LocationRef struct {
	ID   LocationID
	Code string
	Name string
}

// StockCurrency - валюта строки остатка: код, точность и символ (пусто - символа нет).
type StockCurrency struct {
	ID     CurrencyID
	Denom  Denom
	Symbol string
}

// StockItem - номенклатура строки остатка.
type StockItem struct {
	ID ItemID
	// SKU - артикул; пусто - не задан.
	SKU           string
	Name          string
	GroupFullCode string
}

// ItemStock - остаток номенклатуры в месте хранения в одной валюте. Qty - в минимальных единицах единицы
// измерения (Unit.Denom), Amount - в минимальных единицах валюты (Currency.Denom).
type ItemStock struct {
	Item     StockItem
	Type     ItemType
	Location LocationRef
	Currency StockCurrency
	Unit     UnitRef
	Qty      Quantity
	Amount   Amount
}

// ItemStockFilter - фильтр списка остатков; нулевые значения - без ограничения.
type ItemStockFilter struct {
	Location LocationID
	// Group - группа номенклатуры вместе с подгруппами.
	Group    ItemGroupID
	Item     ItemID
	Currency CurrencyID
	// Search - подстрока названия или артикула номенклатуры без учета регистра.
	Search string
	// HideZero - не возвращать строки с нулевым количеством.
	HideZero bool
}
