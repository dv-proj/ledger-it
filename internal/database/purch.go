package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrPurchNotFound - закупки с заданным id нет.
var ErrPurchNotFound = errors.New("purchase not found")

// purchHeaderSelect - запрос заголовков закупок; порядок столбцов - как в scanPurchHeader.
const purchHeaderSelect = `SELECT d.id, d.date_time, d.note, d.counterparty_id, cp.full_code, cp.name,
	        l.id, l.code, l.name, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, d.amount_sum, d.ledger_batch_id
	FROM purch_table d
	LEFT JOIN counterparty cp ON cp.id = d.counterparty_id
	LEFT JOIN location l ON l.id = d.location_id
	LEFT JOIN ledger_accounts a ON a.id = d.account_id
	LEFT JOIN currency c ON c.id = d.currency_id`

// scanPurchHeader читает столбцы purchHeaderSelect.
func scanPurchHeader(sc scanner, t *ledger.PurchTable) error {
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

// purchLineSelect - запрос строк закупок вместе с действующим счетом расходов группы номенклатуры; после него
// добавляется условие WHERE. Порядок столбцов - как в loadPurchTables.
var purchLineSelect = `SELECT t.purch_table_id, t.id, t.qty, t.amount,
	        itm.id, itm.sku, itm.name, g.full_code, ity.id, ity.label, un.id, un.code, un.name, un.denom,
	        a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom,
	        t.expensed,
	        xa.id, xa.full_code, xa.name, xc.id, xc.symbol, xc.name, xc.denom
	FROM purch_line t
	JOIN item itm ON itm.id = t.item_id
	JOIN item_group g ON g.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = t.currency_id
	LEFT JOIN ledger_accounts xa ON xa.id = ` + effectiveExpenseAccountID + `
	LEFT JOIN currency xc ON xc.id = xa.currency_id`

// loadPurchTables читает закупки по условию where (над purchHeaderSelect, таблица d) по убыванию date_time, затем id,
// вместе со строками (по id).
func loadPurchTables(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.PurchTable, error) {
	rows, err := q.QueryContext(ctx, purchHeaderSelect+` WHERE `+where+` ORDER BY d.date_time DESC, d.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list purchases: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.PurchTable
	index := map[ledger.PurchID]int{}
	for rows.Next() {
		var t ledger.PurchTable
		if err = scanPurchHeader(rows, &t); err != nil {
			return nil, fmt.Errorf("scan purchase: %w", err)
		}
		index[t.ID] = len(res)
		res = append(res, t)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list purchases: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	lines, err := q.QueryContext(ctx, purchLineSelect+`
	WHERE t.purch_table_id IN (SELECT d.id FROM purch_table d WHERE `+where+`)
	ORDER BY t.purch_table_id, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list purchase lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	for lines.Next() {
		var (
			tableID ledger.PurchID
			l       ledger.PurchLine
			ref     stockRefColumns
			acc     inventAccountColumns
			exp     inventAccountColumns
		)
		dst := []any{&tableID, &l.ID, &l.Qty, &l.Amount, &ref.item, &ref.sku, &ref.itemName, &ref.group, &ref.typeID,
			&ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom}
		dst = append(dst, acc.dest()...)
		dst = append(dst, &l.Expensed)
		if err = lines.Scan(append(dst, exp.dest()...)...); err != nil {
			return nil, fmt.Errorf("scan purchase line: %w", err)
		}
		l.Item, l.Account, l.ExpenseAccount = ref.lineItem(), acc.value(), exp.value()
		i, ok := index[tableID]
		if !ok {
			return nil, fmt.Errorf("purchase line %d refers to unexpected purchase %d", l.ID, tableID)
		}
		res[i].Lines = append(res[i].Lines, l)
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list purchase lines: %w", err)
	}
	return res, nil
}

// getPurchTable читает одну закупку со строками; неизвестный id - ErrPurchNotFound.
func getPurchTable(ctx context.Context, q rowsQueryer, id ledger.PurchID) (ledger.PurchTable, error) {
	list, err := loadPurchTables(ctx, q, `d.id = ?`, int64(id))
	if err != nil {
		return ledger.PurchTable{}, err
	}
	if len(list) != 1 {
		return ledger.PurchTable{}, fmt.Errorf("%w: id %d", ErrPurchNotFound, id)
	}
	return list[0], nil
}

// GetPurchTable возвращает закупку со строками; неизвестный id - ErrPurchNotFound.
func (s *Service) GetPurchTable(ctx context.Context, id ledger.PurchID) (ledger.PurchTable, error) {
	db := s.DB()
	if db == nil {
		return ledger.PurchTable{}, ErrNoDatabase
	}
	return getPurchTable(ctx, db, id)
}

// ListPurchTables возвращает закупки со строками по фильтру: по убыванию date_time, затем id.
func (s *Service) ListPurchTables(ctx context.Context, f ledger.PurchFilter) ([]ledger.PurchTable, error) {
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
	return loadPurchTables(ctx, db, where+` AND `+numCond, append(args, numArgs...)...)
}

// purchItem - сведения о номенклатуре строки закупки, нужные для подстановки значений по умолчанию.
type purchItem struct {
	typeID ledger.ItemTypeID
	// expenseOn - действующий признак группы «сразу в расход».
	expenseOn bool
	// expenseAccount, defaultAccount, incomeAccount и costAccount - действующие счет расходов, счет учета по
	// умолчанию, счет дохода и счет себестоимости продаж группы (0 - не заданы).
	expenseAccount, defaultAccount, incomeAccount, costAccount ledger.AccountID
}

// service сообщает, что номенклатура - услуга.
func (i purchItem) service() bool { return i.typeID == ledger.ItemTypeService }

// lineAccount возвращает счет строки закупки по умолчанию: у товара - счет учета группы, у услуги - счет расходов группы.
func (i purchItem) lineAccount() ledger.AccountID {
	if i.service() {
		return i.expenseAccount
	}
	return i.defaultAccount
}

// readPurchItem читает номенклатуру; found = false, если ее нет.
func readPurchItem(ctx context.Context, q queryer, id ledger.ItemID) (it purchItem, found bool, err error) {
	var expense, def, income, cost sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT i.item_type_id, ifnull(`+effectiveExpenseOnPurchase+`, 0),
	  `+effectiveExpenseAccountID+`, `+effectiveDefaultAccountID+`, `+effectiveGroupIncomeAccountID+`,
	  `+effectiveGroupCostAccountID+`
	  FROM item i JOIN item_group g ON g.id = i.item_group_id WHERE i.id = ?`, int64(id)).
		Scan(&it.typeID, &it.expenseOn, &expense, &def, &income, &cost)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return purchItem{}, false, nil
	case err != nil:
		return purchItem{}, false, fmt.Errorf("read item %d: %w", id, err)
	}
	it.expenseAccount, it.defaultAccount = ledger.AccountID(expense.Int64), ledger.AccountID(def.Int64)
	it.incomeAccount, it.costAccount = ledger.AccountID(income.Int64), ledger.AccountID(cost.Int64)
	return it, true, nil
}

// ResolvePurchDefaults подбирает значения по умолчанию для ввода закупки без сохранения: счет шапки - действующий
// счет источника поступлений поставщика cp (0 - без поставщика), счет строки - у товара действующий счет учета по
// умолчанию его группы, у услуги - действующий счет расходов группы; ExpenseOnPurchase - действующий признак группы
// «сразу в расход» у товара (начальное значение признака строки; у услуги и неизвестной номенклатуры - false).
// Неизвестные поставщик и номенклатура дают пустой счет. По одному элементу на каждую номенклатуру, в порядке запроса.
func (s *Service) ResolvePurchDefaults(ctx context.Context, cp ledger.CounterpartyID,
	items []ledger.ItemID) (ledger.PurchDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.PurchDefaults{}, ErrNoDatabase
	}
	var res ledger.PurchDefaults
	var err error
	if cp != 0 {
		if res.Account, err = defaultInventAccount(ctx, db, func() (ledger.AccountID, error) {
			return defaultIncomeAccount(ctx, db, cp)
		}); err != nil {
			return ledger.PurchDefaults{}, err
		}
	}
	res.Items = make([]ledger.PurchItemDefault, len(items))
	for i, it := range items {
		res.Items[i].Item = it
		if res.Items[i].Account, err = defaultInventAccount(ctx, db, func() (ledger.AccountID, error) {
			info, found, ierr := readPurchItem(ctx, db, it)
			if ierr != nil || !found {
				return 0, ierr
			}
			res.Items[i].ExpenseOnPurchase = info.expenseOn && !info.service()
			return info.lineAccount(), nil
		}); err != nil {
			return ledger.PurchDefaults{}, err
		}
	}
	return res, nil
}

// CreatePurchTable добавляет неразнесенную закупку в одной транзакции. Пустые счет шапки и счета строк заполняются
// значениями по умолчанию (см. ResolvePurchDefaults), amount_sum при одной валюте счета шапки и счетов строк
// вычисляется. Проверяет только структуру (дата, неизвестные справочники, виртуальные и торговые счета, количество
// и сумма строк); полнота и баланс - при разноске. При нарушениях возвращает их и ничего не сохраняет.
func (s *Service) CreatePurchTable(ctx context.Context, in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error) {
	return s.savePurchTable(ctx, 0, in)
}

// UpdatePurchTable изменяет неразнесенную закупку (правила - как при создании); строки заменяют прежние целиком.
// Разнесенную закупку менять нельзя - нарушение error.purch_posted; неизвестный id - ErrPurchNotFound.
func (s *Service) UpdatePurchTable(ctx context.Context, id ledger.PurchID,
	in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.PurchTable{}, nil, fmt.Errorf("%w: id %d", ErrPurchNotFound, id)
	}
	return s.savePurchTable(ctx, id, in)
}

// savePurchTable создает (id == 0) или изменяет закупку в одной транзакции и читает результат.
func (s *Service) savePurchTable(ctx context.Context, id ledger.PurchID,
	in ledger.PurchInput) (ledger.PurchTable, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.PurchTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.PurchTable{}, nil, fmt.Errorf("begin purchase save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if id != 0 {
		var cur ledger.PurchTable
		if cur, err = getPurchTable(ctx, tx, id); err != nil {
			return ledger.PurchTable{}, nil, err
		}
		if cur.Posted {
			return ledger.PurchTable{}, []ledger.Violation{ledger.PurchPosted(id)}, nil
		}
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs := ledger.PurchInputViolations(in)
	header, lines, dbVs, err := resolvePurchInput(ctx, tx, in)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if vs = append(vs, dbVs...); len(vs) > 0 {
		return ledger.PurchTable{}, vs, nil
	}
	amountSum, err := ledger.PurchAmountSum(header, lines, in.AmountSum)
	if err != nil {
		return ledger.PurchTable{}, []ledger.Violation{ledger.PurchAmountInvalid(ledger.FieldPurchLines, in.AmountSum)}, nil
	}
	if id == 0 {
		id, err = insertPurchTable(ctx, tx, in, header, amountSum)
	} else {
		err = updatePurchTable(ctx, tx, id, in, header, amountSum)
	}
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if err = insertPurchLines(ctx, tx, id, in, lines); err != nil {
		return ledger.PurchTable{}, nil, err
	}
	saved, err := getPurchTable(ctx, tx, id)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.PurchTable{}, nil, fmt.Errorf("commit purchase save: %w", err)
	}
	return saved, nil, nil
}

// resolvePurchInput проверяет по БД справочники и счета значений закупки и подставляет счета по умолчанию: счет
// шапки - от поставщика, счет строки - от группы номенклатуры (см. purchItem.lineAccount). Возвращает счет шапки,
// строки с определенными счетами (остальные поля - по входным данным) и все найденные нарушения.
func resolvePurchInput(ctx context.Context, q queryer, in ledger.PurchInput) (header ledger.InventAccount,
	lines []ledger.PurchLine, vs []ledger.Violation, err error) {
	cpKnown := true
	if in.CounterpartyID != 0 {
		if cpKnown, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.CounterpartyID)); err != nil {
			return header, nil, nil, err
		}
		if !cpKnown {
			vs = append(vs, ledger.PurchCounterpartyUnknown(in.CounterpartyID))
		}
	}
	if in.LocationID != 0 {
		var ok bool
		if ok, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM location WHERE id = ?)`, int64(in.LocationID)); err != nil {
			return header, nil, nil, err
		}
		if !ok {
			vs = append(vs, ledger.PurchLocationUnknown(in.LocationID))
		}
	}
	headerID := in.AccountID
	if headerID == 0 && in.CounterpartyID != 0 && cpKnown {
		if headerID, err = defaultIncomeAccount(ctx, q, in.CounterpartyID); err != nil {
			return header, nil, nil, err
		}
	}
	header, accVs, err := checkedPurchAccount(ctx, q, ledger.FieldPurchAccount, headerID)
	if err != nil {
		return header, nil, nil, err
	}
	vs = append(vs, accVs...)
	lines = make([]ledger.PurchLine, len(in.Lines))
	for i, l := range in.Lines {
		lineVs, lerr := resolvePurchLine(ctx, q, i, l, &lines[i])
		if lerr != nil {
			return header, nil, nil, lerr
		}
		vs = append(vs, lineVs...)
	}
	return header, lines, vs, nil
}

// resolvePurchLine проверяет номенклатуру и счет строки i, подставляя счет по умолчанию; результат пишется в dst.
func resolvePurchLine(ctx context.Context, q queryer, i int, l ledger.PurchLineInput, dst *ledger.PurchLine) ([]ledger.Violation, error) {
	item, found, err := readPurchItem(ctx, q, l.ItemID)
	if err != nil {
		return nil, err
	}
	var vs []ledger.Violation
	accID := l.AccountID
	if !found {
		vs = append(vs, ledger.PurchItemUnknown(i, l.ItemID))
	} else {
		if err = fillPurchItem(ctx, q, item, l.ItemID, dst); err != nil {
			return nil, err
		}
		if accID == 0 {
			accID = item.lineAccount()
		}
	}
	acc, accVs, err := checkedPurchAccount(ctx, q, ledger.LineAccountField(i), accID)
	if err != nil {
		return nil, err
	}
	dst.Account, dst.Qty, dst.Amount = acc, l.Qty, l.Amount
	// Признак строки хранится как введен; у услуги он всегда сброшен (триггер БД запрещает 1).
	dst.Expensed = l.Expensed && found && !item.service()
	return append(vs, accVs...), nil
}

// fillPurchItem записывает в строку dst номенклатуру id и действующий счет расходов группы.
func fillPurchItem(ctx context.Context, q queryer, item purchItem, id ledger.ItemID, dst *ledger.PurchLine) error {
	dst.Item = ledger.LineItem{ID: id, Type: ledger.ItemType{ID: item.typeID}}
	if item.expenseAccount == 0 {
		return nil
	}
	var err error
	dst.ExpenseAccount, _, _, err = inventAccount(ctx, q, item.expenseAccount)
	return err
}

// checkedPurchAccount читает счет закупки (id = 0 - счет не задан) и возвращает нарушение, если счета нет или он
// виртуальный либо торговый (тогда счет пуст).
func checkedPurchAccount(ctx context.Context, q queryer, field string, id ledger.AccountID) (ledger.InventAccount,
	[]ledger.Violation, error) {
	return checkedDocAccount(ctx, q, field, id, ledger.PurchAccountUnknown, ledger.PurchAccountInvalid)
}

// checkedDocAccount читает счет документа (id = 0 - счет не задан) и возвращает нарушение, созданное unknown или
// invalid, если счета нет или он виртуальный либо торговый (тогда счет пуст).
func checkedDocAccount(ctx context.Context, q queryer, field string, id ledger.AccountID,
	unknown, invalid func(field string, id ledger.AccountID) ledger.Violation) (ledger.InventAccount, []ledger.Violation, error) {
	if id == 0 {
		return ledger.InventAccount{}, nil, nil
	}
	acc, found, bad, err := inventAccount(ctx, q, id)
	switch {
	case err != nil:
		return ledger.InventAccount{}, nil, err
	case !found:
		return ledger.InventAccount{}, []ledger.Violation{unknown(field, id)}, nil
	case bad:
		return ledger.InventAccount{}, []ledger.Violation{invalid(field, id)}, nil
	}
	return acc, nil, nil
}

// insertPurchTable вставляет заголовок неразнесенной закупки и возвращает ее id.
func insertPurchTable(ctx context.Context, tx *sql.Tx, in ledger.PurchInput, header ledger.InventAccount,
	amountSum ledger.Amount) (ledger.PurchID, error) {
	account, currency := accountColumns(header)
	res, err := tx.ExecContext(ctx, `INSERT INTO purch_table (date_time, note, counterparty_id, location_id, account_id,
	  currency_id, amount_sum) VALUES (?, ?, ?, ?, ?, ?, ?)`, in.DateTime, in.Note, nullableID(int64(in.CounterpartyID)),
		nullableID(int64(in.LocationID)), account, currency, int64(amountSum))
	if err != nil {
		return 0, fmt.Errorf("insert purchase: %w", err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get purchase id: %w", err)
	}
	return ledger.PurchID(n), nil
}

// updatePurchTable записывает значения заголовка неразнесенной закупки и удаляет ее строки (их вставит
// insertPurchLines).
func updatePurchTable(ctx context.Context, tx *sql.Tx, id ledger.PurchID, in ledger.PurchInput, header ledger.InventAccount,
	amountSum ledger.Amount) error {
	account, currency := accountColumns(header)
	if _, err := tx.ExecContext(ctx, `UPDATE purch_table SET date_time = ?, note = ?, counterparty_id = ?, location_id = ?,
	  account_id = ?, currency_id = ?, amount_sum = ? WHERE id = ?`, in.DateTime, in.Note, nullableID(int64(in.CounterpartyID)),
		nullableID(int64(in.LocationID)), account, currency, int64(amountSum), int64(id)); err != nil {
		return fmt.Errorf("update purchase %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM purch_line WHERE purch_table_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of purchase %d: %w", id, err)
	}
	return nil
}

// insertPurchLines вставляет строки закупки в порядке ввода.
func insertPurchLines(ctx context.Context, tx *sql.Tx, id ledger.PurchID, in ledger.PurchInput, lines []ledger.PurchLine) error {
	for i, l := range in.Lines {
		account, currency := accountColumns(lines[i].Account)
		if _, err := tx.ExecContext(ctx, `INSERT INTO purch_line (purch_table_id, item_id, qty, amount, ledger_account_id,
		  currency_id, expensed) VALUES (?, ?, ?, ?, ?, ?, ?)`, int64(id), int64(l.ItemID), int64(l.Qty), int64(l.Amount),
			account, currency, lines[i].Expensed); err != nil {
			return fmt.Errorf("insert line %d of purchase %d: %w", i, id, err)
		}
	}
	return nil
}

// DeletePurchTable удаляет неразнесенную закупку вместе со строками. Разнесенную удалить нельзя - нарушение
// error.purch_posted (ничего не меняется); неизвестный id - ErrPurchNotFound.
func (s *Service) DeletePurchTable(ctx context.Context, id ledger.PurchID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin purchase delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getPurchTable(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.PurchPosted(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM purch_table WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete purchase %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit purchase delete: %w", err)
	}
	return nil, nil
}
