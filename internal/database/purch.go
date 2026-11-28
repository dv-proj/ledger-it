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
	        ` + docLocationColumns + `, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, d.amount_sum,
	        d.location_amount, d.ledger_batch_id
	FROM purch_table d
	LEFT JOIN counterparty cp ON cp.id = d.counterparty_id` + docLocationJoins + `
	LEFT JOIN ledger_accounts a ON a.id = d.account_id
	LEFT JOIN currency c ON c.id = d.currency_id`

// scanPurchHeader читает столбцы purchHeaderSelect.
func scanPurchHeader(sc scanner, t *ledger.PurchTable) error {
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

// purchLineSelect - запрос строк закупок вместе с действующим счетом расходов группы номенклатуры; после него
// добавляется условие WHERE. Порядок столбцов - как в readPurchLines.
var purchLineSelect = `SELECT t.purch_table_id, t.id, t.qty, t.amount,
	        itm.id, itm.sku, itm.name, g.full_code, ity.id, ity.label, un.id, un.code, un.name, un.denom,
	        t.expensed, ` + effectiveExpenseAccountID + `
	FROM purch_line t
	JOIN item itm ON itm.id = t.item_id
	JOIN item_group g ON g.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id`

// loadPurchTables читает закупки по условию where (над purchHeaderSelect, таблица d) по убыванию date_time, затем id,
// вместе со строками (по id); счета строк вычисляются (см. fillPurchAccounts).
func loadPurchTables(ctx context.Context, q readQueryer, where string, args ...any) ([]ledger.PurchTable, error) {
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
	if err = rows.Close(); err != nil {
		return nil, fmt.Errorf("list purchases: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	bases, err := readPurchLines(ctx, q, res, index, where, args)
	if err != nil {
		return nil, err
	}
	picker := newAccountPicker(q)
	for i := range res {
		if err = fillPurchAccounts(ctx, picker, &res[i], bases[res[i].ID]); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// readPurchLines читает строки закупок по условию where в res (index - номер закупки в res) и возвращает действующие
// счета расходов групп строк по закупкам (в порядке строк).
func readPurchLines(ctx context.Context, q rowsQueryer, res []ledger.PurchTable, index map[ledger.PurchID]int,
	where string, args []any) (map[ledger.PurchID][]ledger.AccountID, error) {
	lines, err := q.QueryContext(ctx, purchLineSelect+`
	WHERE t.purch_table_id IN (SELECT d.id FROM purch_table d WHERE `+where+`)
	ORDER BY t.purch_table_id, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list purchase lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	bases := map[ledger.PurchID][]ledger.AccountID{}
	for lines.Next() {
		var (
			tableID ledger.PurchID
			l       ledger.PurchLine
			ref     stockRefColumns
			expense sql.NullInt64
		)
		if err = lines.Scan(&tableID, &l.ID, &l.Qty, &l.Amount, &ref.item, &ref.sku, &ref.itemName, &ref.group, &ref.typeID,
			&ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom, &l.Expensed, &expense); err != nil {
			return nil, fmt.Errorf("scan purchase line: %w", err)
		}
		l.Item = ref.lineItem()
		i, ok := index[tableID]
		if !ok {
			return nil, fmt.Errorf("purchase line %d refers to unexpected purchase %d", l.ID, tableID)
		}
		res[i].Lines = append(res[i].Lines, l)
		bases[tableID] = append(bases[tableID], ledger.AccountID(expense.Int64))
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list purchase lines: %w", err)
	}
	return bases, nil
}

// fillPurchAccounts вычисляет счета строк закупки t: у услуги и товара «сразу в расход» - счет расходов, подобранный по
// валюте из действующего счета группы bases[i] (ledger.PurchTable.ExpensePrefer); счет строки - у товара счет склада,
// у услуги подобранный счет расходов.
func fillPurchAccounts(ctx context.Context, picker *accountPicker, t *ledger.PurchTable, bases []ledger.AccountID) error {
	prefer := t.ExpensePrefer()
	for i := range t.Lines {
		l := &t.Lines[i]
		if l.NeedsExpense() {
			r, err := picker.pick(ctx, bases[i], prefer)
			if err != nil {
				return err
			}
			l.ExpenseAccount, l.ExpenseBase = r.acc, r.base
		}
		if l.IsService() {
			l.Account = l.ExpenseAccount
		} else {
			l.Account = t.LocationAccount
		}
	}
	return nil
}

// getPurchTable читает одну закупку со строками; неизвестный id - ErrPurchNotFound.
func getPurchTable(ctx context.Context, q readQueryer, id ledger.PurchID) (ledger.PurchTable, error) {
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

// purchItem - сведения о номенклатуре строки документа: тип и действующий признак группы «сразу в расход».
type purchItem struct {
	typeID    ledger.ItemTypeID
	expenseOn bool
}

// service сообщает, что номенклатура - услуга.
func (i purchItem) service() bool { return i.typeID == ledger.ItemTypeService }

// readPurchItem читает номенклатуру; found = false, если ее нет.
func readPurchItem(ctx context.Context, q queryer, id ledger.ItemID) (it purchItem, found bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT i.item_type_id, ifnull(`+effectiveExpenseOnPurchase+`, 0)
	  FROM item i JOIN item_group g ON g.id = i.item_group_id WHERE i.id = ?`, int64(id)).Scan(&it.typeID, &it.expenseOn)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return purchItem{}, false, nil
	case err != nil:
		return purchItem{}, false, fmt.Errorf("read item %d: %w", id, err)
	}
	return it, true, nil
}

// defaultDocAccount читает счет по умолчанию, id которого возвращает find (0 - не задан): пустой счет, если его нет.
func defaultDocAccount(ctx context.Context, q queryer, find func() (ledger.AccountID, error)) (ledger.InventAccount, error) {
	id, err := find()
	if err != nil || id == 0 {
		return ledger.InventAccount{}, err
	}
	acc, _, _, err := inventAccount(ctx, q, id)
	return acc, err
}

// ResolvePurchDefaults подбирает значения по умолчанию для ввода закупки без сохранения: счет шапки - действующий
// счет источника поступлений поставщика cp (0 - без поставщика); ExpenseOnPurchase - действующий признак группы
// «сразу в расход» у товара (начальное значение признака строки; у услуги и неизвестной номенклатуры - false).
// Неизвестный поставщик дает пустой счет. По одному элементу на каждую номенклатуру, в порядке запроса.
func (s *Service) ResolvePurchDefaults(ctx context.Context, cp ledger.CounterpartyID,
	items []ledger.ItemID) (ledger.PurchDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.PurchDefaults{}, ErrNoDatabase
	}
	var res ledger.PurchDefaults
	var err error
	if cp != 0 {
		if res.Account, err = defaultDocAccount(ctx, db, func() (ledger.AccountID, error) {
			return defaultIncomeAccount(ctx, db, cp)
		}); err != nil {
			return ledger.PurchDefaults{}, err
		}
	}
	res.Items = make([]ledger.PurchItemDefault, len(items))
	for i, it := range items {
		info, found, ierr := readPurchItem(ctx, db, it)
		if ierr != nil {
			return ledger.PurchDefaults{}, ierr
		}
		res.Items[i] = ledger.PurchItemDefault{Item: it, ExpenseOnPurchase: found && info.expenseOn && !info.service()}
	}
	return res, nil
}

// CreatePurchTable добавляет неразнесенную закупку в одной транзакции. Пустой счет шапки заполняется по умолчанию (см.
// ResolvePurchDefaults); amount_sum вычисляется (сумма строк), location_amount при одной валюте счета шапки и счета
// склада (или без счета склада) равна amount_sum. Проверяет только структуру (дата, неизвестные справочники,
// виртуальные и торговые счета, количество и сумма строк); полнота и баланс - при разноске. При нарушениях возвращает
// их и ничего не сохраняет.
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

// docSums - вычисленные суммы шапки документа: сумма строк и сумма в валюте склада.
type docSums struct {
	amountSum, locationAmount ledger.Amount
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
	header, expensed, dbVs, err := resolvePurchInput(ctx, tx, in)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if vs = append(vs, dbVs...); len(vs) > 0 {
		return ledger.PurchTable{}, vs, nil
	}
	sums, err := docInputSums(ctx, tx, header, in.LocationID, in.LineAmounts(), in.LocationAmount)
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if id == 0 {
		id, err = insertPurchTable(ctx, tx, in, header, sums)
	} else {
		err = updatePurchTable(ctx, tx, id, in, header, sums)
	}
	if err != nil {
		return ledger.PurchTable{}, nil, err
	}
	if err = insertPurchLines(ctx, tx, id, in, expensed); err != nil {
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

// docInputSums вычисляет суммы шапки документа при сохранении: сумма строк amounts и сумма в валюте счета склада loc
// (ledger.DocLocationAmount; input - введенная).
func docInputSums(ctx context.Context, q queryer, header ledger.InventAccount, loc ledger.LocationID, amounts []ledger.Amount,
	input ledger.Amount) (docSums, error) {
	sum, err := ledger.SumAmounts(amounts)
	if err != nil {
		return docSums{}, err
	}
	w, err := docLocationAccount(ctx, q, loc)
	if err != nil {
		return docSums{}, err
	}
	return docSums{amountSum: sum, locationAmount: ledger.DocLocationAmount(header.Currency.ID, w.Currency.ID, sum, input)}, nil
}

// docReferenceViolations проверяет по БД контрагента и склад документа; cpKnown - контрагент задан и есть в БД (или не
// задан). unknownCp и unknownLoc создают нарушения.
func docReferenceViolations(ctx context.Context, q queryer, cp ledger.CounterpartyID, loc ledger.LocationID,
	unknownCp func(ledger.CounterpartyID) ledger.Violation, unknownLoc func(ledger.LocationID) ledger.Violation) (vs []ledger.Violation,
	cpKnown bool, err error) {
	cpKnown = true
	if cp != 0 {
		if cpKnown, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(cp)); err != nil {
			return nil, false, err
		}
		if !cpKnown {
			vs = append(vs, unknownCp(cp))
		}
	}
	if loc != 0 {
		var ok bool
		if ok, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM location WHERE id = ?)`, int64(loc)); err != nil {
			return nil, false, err
		}
		if !ok {
			vs = append(vs, unknownLoc(loc))
		}
	}
	return vs, cpKnown, nil
}

// resolvePurchInput проверяет по БД справочники и счет шапки закупки и подставляет счет шапки по умолчанию (от
// поставщика). Возвращает счет шапки, признаки «сразу в расход» строк (у услуги сброшен) и все найденные нарушения.
func resolvePurchInput(ctx context.Context, q queryer, in ledger.PurchInput) (header ledger.InventAccount,
	expensed []bool, vs []ledger.Violation, err error) {
	vs, cpKnown, err := docReferenceViolations(ctx, q, in.CounterpartyID, in.LocationID, ledger.PurchCounterpartyUnknown,
		ledger.PurchLocationUnknown)
	if err != nil {
		return header, nil, nil, err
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
	expensed = make([]bool, len(in.Lines))
	for i, l := range in.Lines {
		item, found, ierr := readPurchItem(ctx, q, l.ItemID)
		if ierr != nil {
			return header, nil, nil, ierr
		}
		if !found {
			vs = append(vs, ledger.PurchItemUnknown(i, l.ItemID))
		}
		// Признак строки хранится как введен; у услуги он всегда сброшен (триггер БД запрещает 1).
		expensed[i] = l.Expensed && found && !item.service()
	}
	return header, expensed, vs, nil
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
	sums docSums) (ledger.PurchID, error) {
	account, currency := accountColumns(header)
	res, err := tx.ExecContext(ctx, `INSERT INTO purch_table (date_time, note, counterparty_id, location_id, account_id,
	  currency_id, amount_sum, location_amount) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, in.DateTime, in.Note,
		nullableID(int64(in.CounterpartyID)), nullableID(int64(in.LocationID)), account, currency, int64(sums.amountSum),
		int64(sums.locationAmount))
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
	sums docSums) error {
	account, currency := accountColumns(header)
	if _, err := tx.ExecContext(ctx, `UPDATE purch_table SET date_time = ?, note = ?, counterparty_id = ?, location_id = ?,
	  account_id = ?, currency_id = ?, amount_sum = ?, location_amount = ? WHERE id = ?`, in.DateTime, in.Note,
		nullableID(int64(in.CounterpartyID)), nullableID(int64(in.LocationID)), account, currency, int64(sums.amountSum),
		int64(sums.locationAmount), int64(id)); err != nil {
		return fmt.Errorf("update purchase %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM purch_line WHERE purch_table_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of purchase %d: %w", id, err)
	}
	return nil
}

// insertPurchLines вставляет строки закупки в порядке ввода; expensed - признаки «сразу в расход» строк.
func insertPurchLines(ctx context.Context, tx *sql.Tx, id ledger.PurchID, in ledger.PurchInput, expensed []bool) error {
	for i, l := range in.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO purch_line (purch_table_id, item_id, qty, amount, expensed)
		  VALUES (?, ?, ?, ?, ?)`, int64(id), int64(l.ItemID), int64(l.Qty), int64(l.Amount), expensed[i]); err != nil {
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
