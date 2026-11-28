package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrSalesNotFound - продажи с заданным id нет.
var ErrSalesNotFound = errors.New("sale not found")

// salesHeaderSelect - запрос заголовков продаж; порядок столбцов - как в scanSalesHeader.
const salesHeaderSelect = `SELECT d.id, d.date_time, d.note, d.counterparty_id, cp.full_code, cp.name,
	        ` + docLocationColumns + `, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, d.amount_sum,
	        d.location_amount, d.ledger_batch_id
	FROM sales_table d
	LEFT JOIN counterparty cp ON cp.id = d.counterparty_id` + docLocationJoins + `
	LEFT JOIN ledger_accounts a ON a.id = d.account_id
	LEFT JOIN currency c ON c.id = d.currency_id`

// scanSalesHeader читает столбцы salesHeaderSelect.
func scanSalesHeader(sc scanner, t *ledger.SalesTable) error {
	var counterparty, batch sql.NullInt64
	var cpFull, cpName sql.NullString
	var loc docLocation
	var acc inventAccountColumns
	dst := []any{&t.ID, &t.DateTime, &t.Note, &counterparty, &cpFull, &cpName}
	dst = append(append(dst, loc.dest()...), acc.dest()...)
	if err := sc.Scan(append(dst, &t.AmountSum, &t.LocationAmount, &batch)...); err != nil {
		return err
	}
	t.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(counterparty.Int64), FullCode: cpFull.String,
		Name: cpName.String}
	t.Location, t.LocationAccount, t.Account = loc.loc.ref(), loc.acc.value(), acc.value()
	t.BatchID = ledger.BatchID(batch.Int64)
	t.Posted = batch.Valid
	return nil
}

// salesLineSelect - запрос строк продаж вместе с действующими счетами дохода и себестоимости группы номенклатуры;
// после него добавляется условие WHERE. Порядок столбцов - как в readSalesLines.
var salesLineSelect = `SELECT t.sales_table_id, t.id, t.qty, t.amount, t.cost,
	        itm.id, itm.sku, itm.name, g.full_code, ity.id, ity.label, un.id, un.code, un.name, un.denom,
	        ` + effectiveGroupIncomeAccountID + `, ` + effectiveGroupCostAccountID + `
	FROM sales_line t
	JOIN item itm ON itm.id = t.item_id
	JOIN item_group g ON g.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id`

// salesBases - действующие счета дохода и себестоимости группы строки продажи.
type salesBases struct {
	income, cost ledger.AccountID
}

// loadSalesTables читает продажи по условию where (над salesHeaderSelect, таблица d) по убыванию date_time, затем id,
// вместе со строками (по id); счета строк вычисляются (см. fillSalesAccounts).
func loadSalesTables(ctx context.Context, q readQueryer, where string, args ...any) ([]ledger.SalesTable, error) {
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
	if err = rows.Close(); err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	bases, err := readSalesLines(ctx, q, res, index, where, args)
	if err != nil {
		return nil, err
	}
	picker := newAccountPicker(q)
	for i := range res {
		if err = fillSalesAccounts(ctx, picker, &res[i], bases[res[i].ID]); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// readSalesLines читает строки продаж по условию where в res (index - номер продажи в res) и возвращает действующие
// счета групп строк по продажам (в порядке строк).
func readSalesLines(ctx context.Context, q rowsQueryer, res []ledger.SalesTable, index map[ledger.SalesID]int,
	where string, args []any) (map[ledger.SalesID][]salesBases, error) {
	lines, err := q.QueryContext(ctx, salesLineSelect+`
	WHERE t.sales_table_id IN (SELECT d.id FROM sales_table d WHERE `+where+`)
	ORDER BY t.sales_table_id, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list sale lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	bases := map[ledger.SalesID][]salesBases{}
	for lines.Next() {
		var (
			tableID      ledger.SalesID
			l            ledger.SalesLine
			ref          stockRefColumns
			income, cost sql.NullInt64
		)
		if err = lines.Scan(&tableID, &l.ID, &l.Qty, &l.Amount, &l.Cost, &ref.item, &ref.sku, &ref.itemName, &ref.group,
			&ref.typeID, &ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom, &income, &cost); err != nil {
			return nil, fmt.Errorf("scan sale line: %w", err)
		}
		l.Item = ref.lineItem()
		i, ok := index[tableID]
		if !ok {
			return nil, fmt.Errorf("sale line %d refers to unexpected sale %d", l.ID, tableID)
		}
		res[i].Lines = append(res[i].Lines, l)
		bases[tableID] = append(bases[tableID], salesBases{income: ledger.AccountID(income.Int64), cost: ledger.AccountID(cost.Int64)})
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list sale lines: %w", err)
	}
	return bases, nil
}

// fillSalesAccounts вычисляет счета строк продажи t: счет дохода, подобранный по валюте из действующего счета группы
// (ledger.SalesTable.IncomePrefer); у товара еще счет склада и счет себестоимости, подобранный по CostPrefer.
func fillSalesAccounts(ctx context.Context, picker *accountPicker, t *ledger.SalesTable, bases []salesBases) error {
	income, cost := t.IncomePrefer(), t.CostPrefer()
	for i := range t.Lines {
		l := &t.Lines[i]
		r, err := picker.pick(ctx, bases[i].income, income)
		if err != nil {
			return err
		}
		l.Account, l.IncomeBase = r.acc, r.base
		if l.IsService() {
			continue
		}
		if r, err = picker.pick(ctx, bases[i].cost, cost); err != nil {
			return err
		}
		l.CostAccount, l.CostBase, l.StockAccount = r.acc, r.base, t.LocationAccount
	}
	return nil
}

// getSalesTable читает одну продажу со строками; неизвестный id - ErrSalesNotFound.
func getSalesTable(ctx context.Context, q readQueryer, id ledger.SalesID) (ledger.SalesTable, error) {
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

// ResolveSalesDefaults подбирает значения по умолчанию для ввода продажи без сохранения: счет шапки - действующий счет
// списания покупателя cp (0 - без покупателя; неизвестный покупатель дает пустой счет).
func (s *Service) ResolveSalesDefaults(ctx context.Context, cp ledger.CounterpartyID) (ledger.SalesDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.SalesDefaults{}, ErrNoDatabase
	}
	if cp == 0 {
		return ledger.SalesDefaults{}, nil
	}
	acc, err := defaultDocAccount(ctx, db, func() (ledger.AccountID, error) {
		return defaultWriteoffAccount(ctx, db, cp)
	})
	return ledger.SalesDefaults{Account: acc}, err
}

// CreateSalesTable добавляет неразнесенную продажу в одной транзакции. Пустой счет шапки заполняется по умолчанию (см.
// ResolveSalesDefaults); amount_sum вычисляется (сумма выручки), location_amount при одной валюте счета шапки и счета
// склада (или без счета склада) равна amount_sum. Проверяет только структуру (дата, неизвестные справочники,
// виртуальные и торговые счета, количество и выручка строк); полнота и баланс - при разноске. При нарушениях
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
	header, dbVs, err := resolveSalesInput(ctx, tx, in)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if vs = append(vs, dbVs...); len(vs) > 0 {
		return ledger.SalesTable{}, vs, nil
	}
	sums, err := docInputSums(ctx, tx, header, in.LocationID, in.LineAmounts(), in.LocationAmount)
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if id == 0 {
		id, err = insertSalesTable(ctx, tx, in, header, sums)
	} else {
		err = updateSalesTable(ctx, tx, id, in, header, sums)
	}
	if err != nil {
		return ledger.SalesTable{}, nil, err
	}
	if err = insertSalesLines(ctx, tx, id, in); err != nil {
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

// resolveSalesInput проверяет по БД справочники и счет шапки продажи и подставляет счет шапки по умолчанию (от
// покупателя). Возвращает счет шапки и все найденные нарушения.
func resolveSalesInput(ctx context.Context, q queryer, in ledger.SalesInput) (header ledger.InventAccount,
	vs []ledger.Violation, err error) {
	vs, cpKnown, err := docReferenceViolations(ctx, q, in.CounterpartyID, in.LocationID, ledger.SalesCounterpartyUnknown,
		ledger.SalesLocationUnknown)
	if err != nil {
		return header, nil, err
	}
	headerID := in.AccountID
	if headerID == 0 && in.CounterpartyID != 0 && cpKnown {
		if headerID, err = defaultWriteoffAccount(ctx, q, in.CounterpartyID); err != nil {
			return header, nil, err
		}
	}
	header, accVs, err := checkedSalesAccount(ctx, q, ledger.FieldSalesAccount, headerID)
	if err != nil {
		return header, nil, err
	}
	vs = append(vs, accVs...)
	for i, l := range in.Lines {
		_, found, ierr := readPurchItem(ctx, q, l.ItemID)
		if ierr != nil {
			return header, nil, ierr
		}
		if !found {
			vs = append(vs, ledger.SalesItemUnknown(i, l.ItemID))
		}
	}
	return header, vs, nil
}

// checkedSalesAccount читает счет продажи (id = 0 - счет не задан) и возвращает нарушение, если счета нет или он
// виртуальный либо торговый (тогда счет пуст).
func checkedSalesAccount(ctx context.Context, q queryer, field string, id ledger.AccountID) (ledger.InventAccount,
	[]ledger.Violation, error) {
	return checkedDocAccount(ctx, q, field, id, ledger.SalesAccountUnknown, ledger.SalesAccountInvalid)
}

// insertSalesTable вставляет заголовок неразнесенной продажи и возвращает ее id.
func insertSalesTable(ctx context.Context, tx *sql.Tx, in ledger.SalesInput, header ledger.InventAccount,
	sums docSums) (ledger.SalesID, error) {
	account, currency := accountColumns(header)
	res, err := tx.ExecContext(ctx, `INSERT INTO sales_table (date_time, note, counterparty_id, location_id, account_id,
	  currency_id, amount_sum, location_amount) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, in.DateTime, in.Note,
		nullableID(int64(in.CounterpartyID)), nullableID(int64(in.LocationID)), account, currency, int64(sums.amountSum),
		int64(sums.locationAmount))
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
	sums docSums) error {
	account, currency := accountColumns(header)
	if _, err := tx.ExecContext(ctx, `UPDATE sales_table SET date_time = ?, note = ?, counterparty_id = ?, location_id = ?,
	  account_id = ?, currency_id = ?, amount_sum = ?, location_amount = ? WHERE id = ?`, in.DateTime, in.Note,
		nullableID(int64(in.CounterpartyID)), nullableID(int64(in.LocationID)), account, currency, int64(sums.amountSum),
		int64(sums.locationAmount), int64(id)); err != nil {
		return fmt.Errorf("update sale %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sales_line WHERE sales_table_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of sale %d: %w", id, err)
	}
	return nil
}

// insertSalesLines вставляет строки продажи в порядке ввода (себестоимость 0: ее вычисляет разноска).
func insertSalesLines(ctx context.Context, tx *sql.Tx, id ledger.SalesID, in ledger.SalesInput) error {
	for i, l := range in.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sales_line (sales_table_id, item_id, qty, amount) VALUES (?, ?, ?, ?)`,
			int64(id), int64(l.ItemID), int64(l.Qty), int64(l.Amount)); err != nil {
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
