package ledger

// ItemLot - партия FIFO (item_lot) с операцией-источником и текущим остатком по всем складам. Qty - в минимальных
// единицах Unit.Denom, Amount - в минимальных единицах Currency.Denom.
type ItemLot struct {
	ID   LotID
	Item StockItem
	Unit UnitRef
	// DateTime - дата партии (дата операции-источника, ledger_batch.date_time), YYYYMMDDhhmmss UTC.
	DateTime int64
	// Batch - операция главной книги, создавшая партию; BatchDateTime, Operation, BatchNotes и Posted - ее дата, тип,
	// примечание и признак проведения.
	Batch         BatchID
	BatchDateTime int64
	Operation     Operation
	BatchNotes    string
	Posted        bool
	// Qty и Amount - остаток партии (сумма строк item_stocks партии). Amount и Currency пусты, если остатка нет, у
	// складов нет счета или счета складов в разных валютах.
	Qty      Quantity
	Amount   Amount
	Currency StockCurrency
}

// ItemLotFilter - фильтр списка партий; пустые списки - без ограничения.
type ItemLotFilter struct {
	Items      []ItemID
	Operations []OperationID
	// Lot - только эта партия (0 - любые).
	Lot LotID
	// Location - остаток партий считается только по этому складу (0 - по всем складам).
	Location LocationID
	// NewestFirst - порядок по убыванию даты партии и id (иначе - очередь FIFO).
	NewestFirst bool
}

// ItemLotEntry - проводка партии (ledger_trans с item_lot_id партии) с ее операцией. Qty и Amount со знаком: приход
// положителен, расход отрицателен.
type ItemLotEntry struct {
	ID            int64
	Batch         BatchID
	BatchDateTime int64
	Operation     Operation
	// Account - счет проводки, Currency - его валюта; пусто - счет не выбран.
	Account  StockAccount
	Currency StockCurrency
	// Location - место хранения; нулевой ID - не выбрано.
	Location LocationRef
	Qty      Quantity
	Amount   Amount
	Note     string
}
