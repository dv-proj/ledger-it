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

// StockAccount - счет остатка: счет склада.
type StockAccount struct {
	ID AccountID
	// FullCode - полный код счета (коды предков через '~').
	FullCode string
	Name     string
}

// ItemStock - остаток номенклатуры в месте хранения (в валюте счета склада; у склада без счета счет и валюта пусты).
// Qty - в минимальных единицах единицы измерения (Unit.Denom), Amount - в минимальных единицах валюты (Currency.Denom).
type ItemStock struct {
	Item     StockItem
	Type     ItemType
	Location LocationRef
	Account  StockAccount
	Currency StockCurrency
	Unit     UnitRef
	Qty      Quantity
	Amount   Amount
	// Lot - партия FIFO (только в списке по партиям); нулевой ID - строка средней или итог по партиям.
	Lot StockLot
}

// StockLot - партия FIFO строки остатка и ее источник.
type StockLot struct {
	ID LotID
	// DateTime - дата партии (дата операции-источника, ledger_batch.date_time), YYYYMMDDhhmmss UTC.
	DateTime int64
	// Batch - операция главной книги, создавшая партию, Operation - ее тип.
	Batch     BatchID
	Operation Operation
	// DocID - документ, разноской которого создана операция (вид документа - по Operation.ID); 0 - документа нет.
	DocID int64
}

// ItemStockFilter - фильтр списка остатков; нулевые значения - без ограничения.
type ItemStockFilter struct {
	Location LocationID
	// Group - группа номенклатуры вместе с подгруппами.
	Group    ItemGroupID
	Item     ItemID
	Currency CurrencyID
	// Account - счет склада (точно, без подчиненных счетов).
	Account AccountID
	// Search - подстрока названия или артикула номенклатуры без учета регистра.
	Search string
	// HideZero - не возвращать строки с нулевым количеством.
	HideZero bool
	// ByLots - строка на каждую партию FIFO (строка средней - одна, без партии); иначе партии складываются.
	ByLots bool
}
