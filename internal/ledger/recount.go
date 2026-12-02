package ledger

// RecountMode - режим пересчета остатков по проведенной истории.
type RecountMode int

const (
	// RecountCheck - только проверка: расхождения сообщаются, данные не меняются.
	RecountCheck RecountMode = iota
	// RecountFix - расхождения исправляются в той же транзакции.
	RecountFix
)

// BalanceDiff - расхождение остатка счета: Was - хранимый остаток, Became - остаток по проведенным проводкам.
type BalanceDiff struct {
	Account  AccountID
	FullCode string
	Was      Amount
	Became   Amount
}

// BalanceRecount - итог пересчета остатков счетов: Checked - число проверенных счетов, Diffs - счета с расхождением
// по возрастанию id (при RecountFix остаток уже исправлен).
type BalanceRecount struct {
	Checked int
	Diffs   []BalanceDiff
}

// StockDiff - расхождение остатка номенклатуры: ключ (Item, Location, Lot; Lot 0 - строка средней), хранимые
// количество и стоимость (Was*) и полученные по проведенным проводкам (Became*). Отсутствующая строка - 0/0.
type StockDiff struct {
	StockKey
	Lot          LotID
	WasQty       Quantity
	WasAmount    Amount
	BecameQty    Quantity
	BecameAmount Amount
}

// StockRecount - итог пересчета остатков номенклатуры: Checked - число проверенных ключей (строк остатка и ключей
// проведенных проводок), Diffs - расхождения по возрастанию ключа (при RecountFix остаток уже исправлен).
type StockRecount struct {
	Checked int
	Diffs   []StockDiff
}
