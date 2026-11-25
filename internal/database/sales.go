package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrSalesNotFound - продажи с заданным id нет.
var ErrSalesNotFound = errors.New("sale not found")

// salesHeaderSelect - запрос заголовков продаж; порядок столбцов - как в scanSalesHeader.
const salesHeaderSelect = `SELECT d.id, d.date_time, d.note, d.counterparty_id, cp.full_code, cp.name,
	        l.id, l.code, l.name, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, d.amount_sum, d.ledger_batch_id
	FROM sales_table d
	LEFT JOIN counterparty cp ON cp.id = d.counterparty_id
	LEFT JOIN location l ON l.id = d.location_id
	LEFT JOIN ledger_accounts a ON a.id = d.account_id
	LEFT JOIN currency c ON c.id = d.currency_id`

// scanSalesHeader читает столбцы salesHeaderSelect.
func scanSalesHeader(sc scanner, t *ledger.SalesTable) error {
	var counterparty, batch sql.NullInt64
	var cpFull, cpName sql.NullString
	var loc nullLocationRef
	var acc inventAccountColumns
	dst := []any{&t.ID, &t.DateTime, &t.Note, &counterparty, &cpFull, &cpName}
	dst = append(append(dst, loc.dest()...), acc.dest()...)
	if err := sc.Scan(append(dst, &t.AmountSum, &batch)...); err != nil {
		return err
	}
	t.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(counterparty.Int64), FullCode: cpFull.String,
		Name: cpName.String}
	t.Location, t.Account = loc.ref(), acc.value()
	t.BatchID = ledger.BatchID(batch.Int64)
	t.Posted = batch.Valid
	return nil
}

// salesLineSelect - запрос строк продаж вместе с действующим счетом себестоимости группы номенклатуры; после него
// добавляется условие WHERE. Порядок столбцов - как в loadSalesTables.
var salesLineSelect = `SELECT t.sales_table_id, t.id, t.qty, t.amount, t.cost,
	        itm.id, itm.sku, itm.name, g.full_code, ity.id, ity.label, un.id, un.code, un.name, un.denom,
	        a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom,
	        sa.id, sa.full_code, sa.name, sc.id, sc.symbol, sc.name, sc.denom,
	        xa.id, xa.full_code, xa.name, xc.id, xc.symbol, xc.name, xc.denom
	FROM sales_line t
	JOIN item itm ON itm.id = t.item_id
	JOIN item_group g ON g.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = t.currency_id
	LEFT JOIN ledger_accounts sa ON sa.id = t.stock_account_id
	LEFT JOIN currency sc ON sc.id = t.stock_currency_id
	LEFT JOIN ledger_accounts xa ON xa.id = ` + effectiveGroupCostAccountID + `
	LEFT JOIN currency xc ON xc.id = xa.currency_id`

// loadSalesTables читает продажи по условию where (над salesHeaderSelect, таблица d) по убыванию date_time, затем id,
// вместе со строками (по id).
func loadSalesTables(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.SalesTable, error) {
	rows, err := q.QueryContext(ctx, salesHeaderSelect+` WHERE `+where+` ORDER BY d.date_time DESC, d.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.SalesTable
	index := map[ledger.SalesID]int{}
	for rows.Next() {
		var t ledger.SalesTable
		if err = scanSalesHeader(rows, &t); err != nil {
			return nil, fmt.Errorf("scan sale: %w", err)
		}
		index[t.ID] = len(res)
		res = append(res, t)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	lines, err := q.QueryContext(ctx, salesLineSelect+`
	WHERE t.sales_table_id IN (SELECT d.id FROM sales_table d WHERE `+where+`)
	ORDER BY t.sales_table_id, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list sale lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	for lines.Next() {
		var (
			tableID ledger.SalesID
			l       ledger.SalesLine
			ref     stockRefColumns
			acc     inventAccountColumns
			stock   inventAccountColumns
			cost    inventAccountColumns
		)
		dst := []any{&tableID, &l.ID, &l.Qty, &l.Amount, &l.Cost, &ref.item, &ref.sku, &ref.itemName, &ref.group, &ref.typeID,
			&ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom}
		dst = append(append(dst, acc.dest()...), stock.dest()...)
		if err = lines.Scan(append(dst, cost.dest()...)...); err != nil {
			return nil, fmt.Errorf("scan sale line: %w", err)
		}
		l.Item, l.Account, l.StockAccount, l.CostAccount = ref.lineItem(), acc.value(), stock.value(), cost.value()
		i, ok := index[tableID]
		if !ok {
			return nil, fmt.Errorf("sale line %d refers to unexpected sale %d", l.ID, tableID)
		}
		res[i].Lines = append(res[i].Lines, l)
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list sale lines: %w", err)
	}
	return res, nil
}

// getSalesTable читает одну продажу со строками; неизвестный id - ErrSalesNotFound.
func getSalesTable(ctx context.Context, q rowsQueryer, id ledger.SalesID) (ledger.SalesTable, error) {
	list, err := loadSalesTables(ctx, q, `d.id = ?`, int64(id))
	if err != nil {
		return ledger.SalesTable{}, err
	}
	if len(list) != 1 {
		return ledger.SalesTable{}, fmt.Errorf("%w: id %d", ErrSalesNotFound, id)
	}
	return list[0], nil
}

// GetSalesTable возвращает продажу со строками; неизвестный id - ErrSalesNotFound.
func (s *Service) GetSalesTable(ctx context.Context, id ledger.SalesID) (ledger.SalesTable, error) {
	db := s.DB()
	if db == nil {
		return ledger.SalesTable{}, ErrNoDatabase
	}
	return getSalesTable(ctx, db, id)
}

// ListSalesTables возвращает продажи со строками по фильтру: по убыванию date_time, затем id.
func (s *Service) ListSalesTables(ctx context.Context, f ledger.SalesFilter) ([]ledger.SalesTable, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	where := `(? = 0 OR d.date_time >= ?) AND (? = 0 OR d.date_time <= ?)
	  AND (? = 0 OR d.counterparty_id IN (SELECT c.id FROM counterparty c JOIN counterparty p ON p.id = ?
	       WHERE c.lft >= p.lft AND c.rgt <= p.rgt))
	  AND (? = 0 OR d.location_id = ?)
	  AND (? = 0 OR (? = 1 AND d.ledger_batch_id IS NOT NULL) OR (? = 2 AND d.ledger_batch_id IS NULL))`
	args := []any{f.DateFrom, f.DateFrom, f.DateTo, f.DateTo, int64(f.Counterparty), int64(f.Counterparty),
		int64(f.Location), int64(f.Location), int(f.Posted), int(f.Posted), int(f.Posted)}
	numCond, numArgs := docNumberCond("d.id", ledger.DocNumberFilter(f.Number))
	return loadSalesTables(ctx, db, where+` AND `+numCond, append(args, numArgs...)...)
}

// salesStockAccount возвращает счет остатка строки продажи по умолчанию: единственный счет, на котором товар лежит
// на складе loc (0 - склад не выбран), иначе действующий счет учета по умолчанию группы; 0 - не задан.
func salesStockAccount(ctx context.Context, q queryer, loc ledger.LocationID, item ledger.ItemID,
	info purchItem) (ledger.AccountID, error) {
	if loc != 0 {
		if acc, err := stockAccountOf(ctx, q, loc, item); err != nil || acc != 0 {
			return acc, err
		}
	}
	return info.defaultAccount, nil
}

// proportionalAmount возвращает total * part / whole с округлением до ближайшего целого (whole > 0, 0 <= part <= whole).
func proportionalAmount(total, part, whole int64) int64 {
	num := new(big.Int).Mul(big.NewInt(total), big.NewInt(part))
	num.Mul(num, big.NewInt(2))
	num.Add(num, big.NewInt(whole))
	return num.Div(num, new(big.Int).Mul(big.NewInt(whole), big.NewInt(2))).Int64()
}

// suggestedSalesCost подсказывает себестоимость qty единиц товара: средняя себестоимость остатка на счете acc на
// складе loc, умноженная на qty (не больше всего остатка); 0, если остатка нет.
func suggestedSalesCost(ctx context.Context, q queryer, loc ledger.LocationID, item ledger.ItemID, acc ledger.AccountID,
	qty ledger.Quantity) (ledger.Amount, error) {
	if loc == 0 || acc == 0 || qty <= 0 {
		return 0, nil
	}
	var stockQty, stockAmount int64
	err := q.QueryRowContext(ctx, `SELECT qty, amount FROM item_stocks WHERE item_id = ? AND location_id = ? AND ledger_account_id = ?`,
		int64(item), int64(loc), int64(acc)).Scan(&stockQty, &stockAmount)
	switch {
	case errors.Is(err, sql.ErrNoRows) || (err == nil && (stockQty <= 0 || stockAmount <= 0)):
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("read stock of item %d in location %d: %w", item, loc, err)
	case int64(qty) >= stockQty:
		return ledger.Amount(stockAmount), nil
	}
	return ledger.Amount(proportionalAmount(stockAmount, int64(qty), stockQty)), nil
}

// ResolveSalesDefaults подбирает значения по умолчанию для ввода продажи без сохранения: счет шапки - действующий счет
// списания покупателя cp (0 - без покупателя); для товара - счет остатка (единственный счет, на котором товар лежит
// на складе loc, иначе действующий счет учета по умолчанию группы) и подсказка себестоимости (средняя себестоимость
// остатка на этом счете, умноженная на количество); у услуги счета остатка и себестоимости нет. Для любой известной
// номенклатуры подсказывается действующий счет дохода ее группы (если задан). Неизвестные покупатель
// и номенклатура дают пустой счет. По одному элементу на каждый запрошенный элемент, в порядке запроса.
func (s *Service) ResolveSalesDefaults(ctx context.Context, cp ledger.CounterpartyID, loc ledger.LocationID,
	items []ledger.SalesDefaultsItem) (ledger.SalesDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.SalesDefaults{}, ErrNoDatabase
	}
	var res ledger.SalesDefaults
	var err error
	if cp != 0 {
		if res.Account, err = defaultInventAccount(ctx, db, func() (ledger.AccountID, error) {
			return defaultWriteoffAccount(ctx, db, cp)
		}); err != nil {
			return ledger.SalesDefaults{}, err
		}
	}
	res.Items = make([]ledger.SalesItemDefault, len(items))
	for i, it := range items {
		if res.Items[i], err = resolveSalesItemDefault(ctx, db, loc, it); err != nil {
			return ledger.SalesDefaults{}, err
		}
	}
	return res, nil
}

// resolveSalesItemDefault подбирает значения строки по умолчанию для номенклатуры it (см. ResolveSalesDefaults).
func resolveSalesItemDefault(ctx context.Context, q queryer, loc ledger.LocationID,
	it ledger.SalesDefaultsItem) (ledger.SalesItemDefault, error) {
	res := ledger.SalesItemDefault{Item: it.Item}
	info, found, err := readPurchItem(ctx, q, it.Item)
	if err != nil || !found {
		return res, err
	}
	if info.incomeAccount != 0 {
		if res.IncomeAccount, _, _, err = inventAccount(ctx, q, info.incomeAccount); err != nil {
			return res, err
		}
	}
	if info.service() {
		return res, nil
	}
	accID, err := salesStockAccount(ctx, q, loc, it.Item, info)
	if err != nil || accID == 0 {
		return res, err
	}
	if res.StockAccount, _, _, err = inventAccount(ctx, q, accID); err != nil {
		return res, err
	}
	res.Cost, err = suggestedSalesCost(ctx, q, loc, it.Item, accID, it.Qty)
	return res, err
}

// CreateSalesTable добавляет неразнесенную продажу в одной транзакции. Пустые счет шапки и счета остатка товаров
// заполняются значениями по умолчанию (см. ResolveSalesDefaults), amount_sum при одной валюте счета шапки и счетов строк
// вычисляется. Проверяет только структуру (дата, неизвестные справочники, виртуальные и торговые счета, количество,
// сумма и себестоимость строк, себестоимость и счет остатка у услуги); полнота и баланс - при разноске. При нарушениях
// возвращает их и ничего не сохраняет.
func (s *Service) CreateSalesTable(ctx context.Context, in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error) {
	return s.saveSalesTable(ctx, 0, in)
}

// UpdateSalesTable изменяет неразнесенную продажу (правила - как при создании); строки заменяют прежние целиком.
// Разнесенную продажу менять нельзя - нарушение error.sales_posted; неизвестный id - ErrSalesNotFound.
func (s *Service) UpdateSalesTable(ctx context.Context, id ledger.SalesID,
	in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.SalesTable{}, nil, fmt.Errorf("%w: id %d", ErrSalesNotFound, id)
	}
	return s.saveSalesTable(ctx, id, in)
}

// saveSalesTable создает (id == 0) или изменяет продажу в одной транзакции и читает результат.
func (s *Service) saveSalesTable(ctx context.Context, id ledger.SalesID,
	in ledger.SalesInput) (ledger.SalesTable, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.SalesTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.SalesTable{}, nil, fmt.Errorf("begin sale save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if id != 0 {
		var cur ledger.SalesTable
		if cur, err = getSalesTable(ctx, tx, id); err != nil {
			return ledger.SalesTable{}, nil, err
		}
		if cur.Posted {
			return ledger.SalesTable{}, []ledger.Violation{ledger.SalesPosted(id)}, nil
		}
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs := ledger.SalesInputViolations(in)
	header, lines, dbVs, err := resolveSalesInput(ctx, tx, in)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if vs = append(vs, dbVs...); len(vs) > 0 {
		return ledger.SalesTable{}, vs, nil
	}
	amountSum, err := ledger.SalesAmountSum(header, lines, in.AmountSum)
	if err != nil {
		return ledger.SalesTable{}, []ledger.Violation{ledger.SalesAmountInvalid(ledger.FieldSalesLines, in.AmountSum)}, nil
	}
	if id == 0 {
		id, err = insertSalesTable(ctx, tx, in, header, amountSum)
	} else {
		err = updateSalesTable(ctx, tx, id, in, header, amountSum)
	}
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if err = insertSalesLines(ctx, tx, id, in, lines); err != nil {
		return ledger.SalesTable{}, nil, err
	}
	saved, err := getSalesTable(ctx, tx, id)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.SalesTable{}, nil, fmt.Errorf("commit sale save: %w", err)
	}
	return saved, nil, nil
}

// resolveSalesInput проверяет по БД справочники и счета значений продажи и подставляет значения по умолчанию: счет
// шапки - от покупателя, счет остатка товара - см. salesStockAccount. Возвращает счет шапки, строки с определенными
// счетами (остальные поля - по входным данным) и все найденные нарушения.
func resolveSalesInput(ctx context.Context, q queryer, in ledger.SalesInput) (header ledger.InventAccount,
	lines []ledger.SalesLine, vs []ledger.Violation, err error) {
	cpKnown := true
	if in.CounterpartyID != 0 {
		if cpKnown, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.CounterpartyID)); err != nil {
			return header, nil, nil, err
		}
		if !cpKnown {
			vs = append(vs, ledger.SalesCounterpartyUnknown(in.CounterpartyID))
		}
	}
	if in.LocationID != 0 {
		var ok bool
		if ok, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM location WHERE id = ?)`, int64(in.LocationID)); err != nil {
			return header, nil, nil, err
		}
		if !ok {
			vs = append(vs, ledger.SalesLocationUnknown(in.LocationID))
		}
	}
	headerID := in.AccountID
	if headerID == 0 && in.CounterpartyID != 0 && cpKnown {
		if headerID, err = defaultWriteoffAccount(ctx, q, in.CounterpartyID); err != nil {
			return header, nil, nil, err
		}
	}
	header, accVs, err := checkedSalesAccount(ctx, q, ledger.FieldSalesAccount, headerID)
	if err != nil {
		return header, nil, nil, err
	}
	vs = append(vs, accVs...)
	lines = make([]ledger.SalesLine, len(in.Lines))
	for i, l := range in.Lines {
		lineVs, lerr := resolveSalesLine(ctx, q, in.LocationID, i, l, &lines[i])
		if lerr != nil {
			return header, nil, nil, lerr
		}
		vs = append(vs, lineVs...)
	}
	return header, lines, vs, nil
}

// checkedSalesAccount читает счет продажи (id = 0 - счет не задан) и возвращает нарушение, если счета нет или он
// виртуальный либо торговый (тогда счет пуст).
func checkedSalesAccount(ctx context.Context, q queryer, field string, id ledger.AccountID) (ledger.InventAccount,
	[]ledger.Violation, error) {
	return checkedDocAccount(ctx, q, field, id, ledger.SalesAccountUnknown, ledger.SalesAccountInvalid)
}

// resolveSalesLine проверяет номенклатуру и счета строки i (дохода, остатка), подставляя счет остатка товара по
// умолчанию; результат пишется в dst.
func resolveSalesLine(ctx context.Context, q queryer, loc ledger.LocationID, i int, l ledger.SalesLineInput,
	dst *ledger.SalesLine) ([]ledger.Violation, error) {
	item, found, err := readPurchItem(ctx, q, l.ItemID)
	if err != nil {
		return nil, err
	}
	var vs []ledger.Violation
	stockID := l.StockAccountID
	if !found {
		vs = append(vs, ledger.SalesItemUnknown(i, l.ItemID))
	} else if stockID, err = fillSalesItem(ctx, q, loc, item, l, dst); err != nil {
		return nil, err
	}
	// Пустой счет дохода заменяется действующим счетом дохода группы номенклатуры (если он задан).
	incomeID := l.AccountID
	if incomeID == 0 && found {
		incomeID = item.incomeAccount
	}
	income, incomeVs, err := checkedSalesAccount(ctx, q, ledger.LineAccountField(i), incomeID)
	if err != nil {
		return nil, err
	}
	stock, stockVs, err := checkedSalesAccount(ctx, q, ledger.LineStockAccountField(i), stockID)
	if err != nil {
		return nil, err
	}
	dst.Account, dst.StockAccount, dst.Qty, dst.Amount, dst.Cost = income, stock, l.Qty, l.Amount, l.Cost
	vs = append(append(vs, incomeVs...), stockVs...)
	// У услуги нельзя задавать счет остатка и себестоимость (проверяется введенное значение: при неизвестном или
	// недопустимом счете остатка dst.StockAccount пуст).
	given := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: l.StockAccountID}}
	check := ledger.SalesLine{Item: dst.Item, Cost: l.Cost, StockAccount: given}
	if v, bad := ledger.SalesServiceStockViolation(i, check); bad {
		vs = append(vs, v)
	}
	return vs, nil
}

// fillSalesItem записывает в строку dst номенклатуру и действующий счет себестоимости группы и возвращает id счета остатка:
// введенный, а у товара без него - по умолчанию (см. salesStockAccount).
func fillSalesItem(ctx context.Context, q queryer, loc ledger.LocationID, item purchItem, l ledger.SalesLineInput,
	dst *ledger.SalesLine) (ledger.AccountID, error) {
	dst.Item = ledger.LineItem{ID: l.ItemID, Type: ledger.ItemType{ID: item.typeID}}
	if item.costAccount != 0 {
		var err error
		if dst.CostAccount, _, _, err = inventAccount(ctx, q, item.costAccount); err != nil {
			return 0, err
		}
	}
	if l.StockAccountID != 0 || item.service() {
		return l.StockAccountID, nil
	}
	return salesStockAccount(ctx, q, loc, l.ItemID, item)
}

// insertSalesTable вставляет заголовок неразнесенной продажи и возвращает ее id.
func insertSalesTable(ctx context.Context, tx *sql.Tx, in ledger.SalesInput, header ledger.InventAccount,
	amountSum ledger.Amount) (ledger.SalesID, error) {
	account, currency := accountColumns(header)
	res, err := tx.ExecContext(ctx, `INSERT INTO sales_table (date_time, note, counterparty_id, location_id, account_id,
	  currency_id, amount_sum) VALUES (?, ?, ?, ?, ?, ?, ?)`, in.DateTime, in.Note, nullableID(int64(in.CounterpartyID)),
		nullableID(int64(in.LocationID)), account, currency, int64(amountSum))
	if err != nil {
		return 0, fmt.Errorf("insert sale: %w", err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get sale id: %w", err)
	}
	return ledger.SalesID(n), nil
}

// updateSalesTable записывает значения заголовка неразнесенной продажи и удаляет ее строки (их вставит
// insertSalesLines).
func updateSalesTable(ctx context.Context, tx *sql.Tx, id ledger.SalesID, in ledger.SalesInput, header ledger.InventAccount,
	amountSum ledger.Amount) error {
	account, currency := accountColumns(header)
	if _, err := tx.ExecContext(ctx, `UPDATE sales_table SET date_time = ?, note = ?, counterparty_id = ?, location_id = ?,
	  account_id = ?, currency_id = ?, amount_sum = ? WHERE id = ?`, in.DateTime, in.Note, nullableID(int64(in.CounterpartyID)),
		nullableID(int64(in.LocationID)), account, currency, int64(amountSum), int64(id)); err != nil {
		return fmt.Errorf("update sale %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sales_line WHERE sales_table_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of sale %d: %w", id, err)
	}
	return nil
}

// insertSalesLines вставляет строки продажи в порядке ввода.
func insertSalesLines(ctx context.Context, tx *sql.Tx, id ledger.SalesID, in ledger.SalesInput, lines []ledger.SalesLine) error {
	for i, l := range in.Lines {
		account, currency := accountColumns(lines[i].Account)
		stock, stockCurrency := accountColumns(lines[i].StockAccount)
		if _, err := tx.ExecContext(ctx, `INSERT INTO sales_line (sales_table_id, item_id, qty, amount, cost, ledger_account_id,
		  currency_id, stock_account_id, stock_currency_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, int64(id), int64(l.ItemID),
			int64(l.Qty), int64(l.Amount), int64(l.Cost), account, currency, stock, stockCurrency); err != nil {
			return fmt.Errorf("insert line %d of sale %d: %w", i, id, err)
		}
	}
	return nil
}

// DeleteSalesTable удаляет неразнесенную продажу вместе со строками. Разнесенную удалить нельзя - нарушение
// error.sales_posted (ничего не меняется); неизвестный id - ErrSalesNotFound.
func (s *Service) DeleteSalesTable(ctx context.Context, id ledger.SalesID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin sale delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getSalesTable(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.SalesPosted(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM sales_table WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete sale %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit sale delete: %w", err)
	}
	return nil, nil
}
