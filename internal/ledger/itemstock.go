package ledger

import (
	"errors"
	"fmt"
)

// Quantity - количество номенклатуры в минимальных единицах ее единицы измерения (unit.denom).
type Quantity int64

// ErrQuantityOverflow - количество вышло за пределы int64.
var ErrQuantityOverflow = errors.New("quantity overflow")

// AddQuantities складывает количества с проверкой переполнения.
func AddQuantities(a, b Quantity) (Quantity, error) {
	s := a + b
	if (b > 0 && s < a) || (b < 0 && s > a) {
		return 0, fmt.Errorf("%w: %d + %d", ErrQuantityOverflow, a, b)
	}
	return s, nil
}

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

// StockAccount - счет остатка: счет главной книги, на котором учтен остаток.
type StockAccount struct {
	ID AccountID
	// FullCode - полный код счета (коды предков через '~').
	FullCode string
	Name     string
}

// ItemStock - остаток номенклатуры в месте хранения на одном счете (в валюте счета). Qty - в минимальных единицах единицы
// измерения (Unit.Denom), Amount - в минимальных единицах валюты (Currency.Denom).
type ItemStock struct {
	Item     StockItem
	Type     ItemType
	Location LocationRef
	Account  StockAccount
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
	// Account - счет остатка (точно, без подчиненных счетов).
	Account AccountID
	// Search - подстрока названия или артикула номенклатуры без учета регистра.
	Search string
	// HideZero - не возвращать строки с нулевым количеством.
	HideZero bool
}
