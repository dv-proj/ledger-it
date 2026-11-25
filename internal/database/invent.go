package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrInventJournalNotFound - складского журнала с заданным id нет.
var ErrInventJournalNotFound = errors.New("inventory journal not found")

// nullCurrency - столбцы валюты (id, символ, название, точность), полученные LEFT JOIN: у пустой ссылки все NULL.
type nullCurrency struct {
	id, symbol, name sql.NullString
	denom            sql.NullInt64
}

// dest возвращает адреса для Scan в порядке id, символ, название, точность.
func (n *nullCurrency) dest() []any { return []any{&n.id, &n.symbol, &n.name, &n.denom} }

// currency переводит прочитанные столбцы в валюту; пустая ссылка - нулевое значение.
func (n nullCurrency) currency() ledger.Currency {
	return ledger.Currency{ID: ledger.CurrencyID(n.id.String), Symbol: n.symbol.String, Name: n.name.String,
		Denom: ledger.Denom(n.denom.Int64)}
}

// inventAccountColumns - столбцы счета журнала (id, полный код, название и валюта), полученные LEFT JOIN.
type inventAccountColumns struct {
	account nullAccountRef
	cur     nullCurrency
}

// dest возвращает адреса для Scan: счет, затем валюта.
func (c *inventAccountColumns) dest() []any { return append(c.account.dest(), c.cur.dest()...) }

// value строит счет журнала; пустой - нулевое значение.
func (c inventAccountColumns) value() ledger.InventAccount {
	return ledger.InventAccount{AccountRef: c.account.ref(), Currency: c.cur.currency()}
}

// nullLocationRef - столбцы места хранения (id, код, название), полученные LEFT JOIN: у пустой ссылки все NULL.
type nullLocationRef struct {
	id         sql.NullInt64
	code, name sql.NullString
}

// dest возвращает адреса для Scan в порядке id, код, название.
func (n *nullLocationRef) dest() []any { return []any{&n.id, &n.code, &n.name} }

// ref переводит прочитанные столбцы в краткое описание места хранения; пустое - нулевой ID.
func (n nullLocationRef) ref() ledger.LocationRef {
	return ledger.LocationRef{ID: ledger.LocationID(n.id.Int64), Code: n.code.String, Name: n.name.String}
}

// ListInventOperations возвращает типы складских операций по sort_order, затем по id.
func (s *Service) ListInventOperations(ctx context.Context) ([]ledger.InventOperation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT id, label FROM invent_operation ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list invent operations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.InventOperation
	for rows.Next() {
		var o ledger.InventOperation
		if err = rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, fmt.Errorf("scan invent operation: %w", err)
		}
		res = append(res, o)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list invent operations: %w", err)
	}
	return res, nil
}

// inventHeaderSelect - запрос заголовков журналов; порядок столбцов - как в scanInventHeader.
const inventHeaderSelect = `SELECT j.id, j.date_time, j.note, o.id, o.label, j.counterparty_id, cp.full_code, cp.name,
	        fl.id, fl.code, fl.name, tl.id, tl.code, tl.name,
	        fa.id, fa.full_code, fa.name, fc.id, fc.symbol, fc.name, fc.denom,
	        ta.id, ta.full_code, ta.name, tc.id, tc.symbol, tc.name, tc.denom, j.amount_sum, j.ledger_batch_id
	FROM invent_journal j
	JOIN invent_operation o ON o.id = j.invent_operation_id
	LEFT JOIN counterparty cp ON cp.id = j.counterparty_id
	LEFT JOIN location fl ON fl.id = j.from_location_id
	LEFT JOIN location tl ON tl.id = j.to_location_id
	LEFT JOIN ledger_accounts fa ON fa.id = j.from_account_id
	LEFT JOIN currency fc ON fc.id = j.from_currency_id
	LEFT JOIN ledger_accounts ta ON ta.id = j.to_account_id
	LEFT JOIN currency tc ON tc.id = j.to_currency_id`

// scanInventHeader читает столбцы inventHeaderSelect как хранятся (без перевода знака, см. invent_sign.go).
func scanInventHeader(sc scanner, j *ledger.InventJournal) error {
	var counterparty, batch sql.NullInt64
	var cpFull, cpName sql.NullString
	var fromLoc, toLoc nullLocationRef
	var fromAcc, toAcc inventAccountColumns
	dst := []any{&j.ID, &j.DateTime, &j.Note, &j.Operation.ID, &j.Operation.Label, &counterparty, &cpFull, &cpName}
	dst = append(append(dst, fromLoc.dest()...), toLoc.dest()...)
	dst = append(append(dst, fromAcc.dest()...), toAcc.dest()...)
	if err := sc.Scan(append(dst, &j.AmountSum, &batch)...); err != nil {
		return err
	}
	j.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(counterparty.Int64), FullCode: cpFull.String,
		Name: cpName.String}
	j.FromLocation, j.ToLocation = fromLoc.ref(), toLoc.ref()
	j.FromAccount, j.ToAccount = fromAcc.value(), toAcc.value()
	j.BatchID = ledger.BatchID(batch.Int64)
	j.Posted = batch.Valid
	return nil
}

// loadInventJournals читает журналы по условию where (над inventHeaderSelect, таблица j) по убыванию date_time,
// затем id, вместе со строками (по id); значения - как хранятся в БД (без перевода знака, см. invent_sign.go).
func loadInventJournals(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.InventJournal, error) {
	rows, err := q.QueryContext(ctx, inventHeaderSelect+` WHERE `+where+` ORDER BY j.date_time DESC, j.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list invent journals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.InventJournal
	index := map[ledger.InventJournalID]int{}
	for rows.Next() {
		var j ledger.InventJournal
		if err = scanInventHeader(rows, &j); err != nil {
			return nil, fmt.Errorf("scan invent journal: %w", err)
		}
		index[j.ID] = len(res)
		res = append(res, j)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list invent journals: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	lines, err := q.QueryContext(ctx, `SELECT t.invent_journal_id, t.id, t.qty, t.amount,
	        itm.id, itm.sku, itm.name, ig.full_code, ity.id, ity.label, un.id, un.code, un.name, un.denom,
	        a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom
	FROM invent_trans t
	JOIN item itm ON itm.id = t.item_id
	JOIN item_group ig ON ig.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = t.currency_id
	WHERE t.invent_journal_id IN (SELECT j.id FROM invent_journal j WHERE `+where+`)
	ORDER BY t.invent_journal_id, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list invent lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	for lines.Next() {
		var (
			journalID ledger.InventJournalID
			l         ledger.InventLine
			ref       stockRefColumns
			acc       inventAccountColumns
		)
		dst := []any{&journalID, &l.ID, &l.Qty, &l.Amount, &ref.item, &ref.sku, &ref.itemName, &ref.group, &ref.typeID,
			&ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom}
		if err = lines.Scan(append(dst, acc.dest()...)...); err != nil {
			return nil, fmt.Errorf("scan invent line: %w", err)
		}
		l.Item, l.Account = ref.lineItem(), acc.value()
		i, ok := index[journalID]
		if !ok {
			return nil, fmt.Errorf("invent line %d refers to unexpected journal %d", l.ID, journalID)
		}
		res[i].Lines = append(res[i].Lines, l)
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list invent lines: %w", err)
	}
	return res, nil
}

// readInventJournal читает один журнал со строками как хранится в БД (без перевода знака,
// см. getInventJournal); неизвестный id - ErrInventJournalNotFound.
func readInventJournal(ctx context.Context, q rowsQueryer, id ledger.InventJournalID) (ledger.InventJournal, error) {
	list, err := loadInventJournals(ctx, q, `j.id = ?`, int64(id))
	if err != nil {
		return ledger.InventJournal{}, err
	}
	if len(list) != 1 {
		return ledger.InventJournal{}, fmt.Errorf("%w: id %d", ErrInventJournalNotFound, id)
	}
	return list[0], nil
}

// ListInventJournals возвращает журналы со строками по фильтру: по убыванию date_time, затем id.
func (s *Service) ListInventJournals(ctx context.Context, f ledger.InventFilter) ([]ledger.InventJournal, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	ops := inventFilterOperations(f)
	where := `(? = 0 OR j.date_time >= ?) AND (? = 0 OR j.date_time <= ?)
	  AND (? = 0 OR (? = 1 AND j.ledger_batch_id IS NOT NULL) OR (? = 2 AND j.ledger_batch_id IS NULL))`
	args := []any{f.DateFrom, f.DateFrom, f.DateTo, f.DateTo, int(f.Posted), int(f.Posted), int(f.Posted)}
	numCond, numArgs := docNumberCond("j.id", ledger.DocNumberFilter(f.Number))
	where += ` AND ` + numCond
	args = append(args, numArgs...)
	if len(ops) > 0 {
		where += ` AND j.invent_operation_id IN (?` + strings.Repeat(`, ?`, len(ops)-1) + `)`
		for _, o := range ops {
			args = append(args, string(o))
		}
	}
	return listInventJournals(ctx, db, where, args...)
}

// inventFilterOperations возвращает типы операций фильтра без повторов: объединение Operation и Operations; пусто -
// без ограничения по типу.
func inventFilterOperations(f ledger.InventFilter) []ledger.InventOperationID {
	var ops []ledger.InventOperationID
	for _, o := range append([]ledger.InventOperationID{f.Operation}, f.Operations...) {
		if o != "" && !slices.Contains(ops, o) {
			ops = append(ops, o)
		}
	}
	return ops
}

// inventAccount читает счет вместе с валютой: найден ли он и пригоден ли для журнала (не виртуальный и не торговый).
func inventAccount(ctx context.Context, q queryer, id ledger.AccountID) (acc ledger.InventAccount, found, invalid bool, err error) {
	var cols inventAccountColumns
	dst := append(cols.dest(), &invalid)
	err = q.QueryRowContext(ctx, `SELECT a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom,
	  (a.is_virtual = 1 OR a.account_kind_id = 'trading')
	  FROM ledger_accounts a JOIN currency c ON c.id = a.currency_id WHERE a.id = ?`, int64(id)).Scan(dst...)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ledger.InventAccount{}, false, false, nil
	case err != nil:
		return ledger.InventAccount{}, false, false, fmt.Errorf("read invent account %d: %w", id, err)
	}
	return cols.value(), true, invalid, nil
}

// defaultIncomeAccount возвращает действующий счет источника поступлений контрагента; 0 - не задан или контрагента нет.
func defaultIncomeAccount(ctx context.Context, q queryer, id ledger.CounterpartyID) (ledger.AccountID, error) {
	return defaultAccountOf(ctx, q, `SELECT `+effectiveIncomeAccountID+` FROM counterparty c WHERE c.id = ?`, int64(id))
}

// defaultWriteoffAccount возвращает действующий счет списания контрагента; 0 - не задан или контрагента нет.
func defaultWriteoffAccount(ctx context.Context, q queryer, id ledger.CounterpartyID) (ledger.AccountID, error) {
	return defaultAccountOf(ctx, q, `SELECT `+effectiveWriteoffAccountID+` FROM counterparty c WHERE c.id = ?`, int64(id))
}

// defaultPairAccount возвращает парный счет журнала типа op по умолчанию: у поступления - действующий счет
// источника поступлений контрагента, у списания - действующий счет списания; 0 - не задан или контрагента нет.
func defaultPairAccount(ctx context.Context, q queryer, op ledger.InventOperationID,
	id ledger.CounterpartyID) (ledger.AccountID, error) {
	if op == ledger.InventWriteoffOperation {
		return defaultWriteoffAccount(ctx, q, id)
	}
	return defaultIncomeAccount(ctx, q, id)
}

// stockAccountOf возвращает счет, на котором лежит остаток номенклатуры в месте хранения (qty > 0), если такой счет
// ровно один; иначе 0.
func stockAccountOf(ctx context.Context, q queryer, loc ledger.LocationID, item ledger.ItemID) (ledger.AccountID, error) {
	var acc sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT CASE WHEN count(*) = 1 THEN min(ledger_account_id) END FROM item_stocks
	  WHERE item_id = ? AND location_id = ? AND qty > 0`, int64(item), int64(loc)).Scan(&acc); err != nil {
		return 0, fmt.Errorf("read stock account of item %d in location %d: %w", item, loc, err)
	}
	return ledger.AccountID(acc.Int64), nil
}

// defaultLineAccount возвращает счет строки журнала типа op по умолчанию: у списания и корректировки - единственный
// счет, на котором номенклатура лежит в месте хранения loc, иначе (и у поступления) - действующий счет учета по
// умолчанию группы номенклатуры; 0 - не задан или номенклатуры нет.
func defaultLineAccount(ctx context.Context, q queryer, op ledger.InventOperationID, loc ledger.LocationID,
	item ledger.ItemID) (ledger.AccountID, error) {
	if (op == ledger.InventWriteoffOperation || op == ledger.InventCorrectionOperation) && loc != 0 {
		if acc, err := stockAccountOf(ctx, q, loc, item); err != nil || acc != 0 {
			return acc, err
		}
	}
	return defaultItemAccount(ctx, q, item)
}

// defaultItemAccount возвращает действующий счет учета по умолчанию группы номенклатуры; 0 - не задан или
// номенклатуры нет.
func defaultItemAccount(ctx context.Context, q queryer, id ledger.ItemID) (ledger.AccountID, error) {
	return defaultAccountOf(ctx, q, `SELECT `+effectiveDefaultAccountID+` FROM item i JOIN item_group g ON g.id = i.item_group_id
	  WHERE i.id = ?`, int64(id))
}

// defaultAccountOf выполняет запрос с одним столбцом - id счета по умолчанию (возможно NULL или нет строки).
func defaultAccountOf(ctx context.Context, q queryer, query string, id int64) (ledger.AccountID, error) {
	var acc sql.NullInt64
	switch err := q.QueryRowContext(ctx, query, id).Scan(&acc); {
	case errors.Is(err, sql.ErrNoRows):
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("read default account: %w", err)
	}
	return ledger.AccountID(acc.Int64), nil
}

// ResolveInventDefaults подбирает счета по умолчанию для ввода журнала типа op (пусто - "income") без сохранения:
// парный счет - действующий счет источника поступлений (у списания - счета списания) контрагента cp, счет строки у
// поступления - действующий счет учета по умолчанию группы номенклатуры, у списания - единственный счет, на котором
// номенклатура лежит в месте хранения loc (если он один), иначе счет группы. Неизвестные контрагент и номенклатура
// дают пустой счет. У перемещения ("transfer") счета не подбираются (все пусто). У корректировки ("correction")
// парного счета по умолчанию нет, счет строки подбирается как у списания. По одному элементу на каждую номенклатуру,
// в порядке запроса.
func (s *Service) ResolveInventDefaults(ctx context.Context, op ledger.InventOperationID, cp ledger.CounterpartyID,
	loc ledger.LocationID, items []ledger.ItemID) (ledger.InventDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.InventDefaults{}, ErrNoDatabase
	}
	if op == "" {
		op = ledger.InventIncomeOperation
	}
	var res ledger.InventDefaults
	var err error
	if op == ledger.InventTransferOperation {
		// У перемещения нет ни контрагента, ни счетов строк: счета не подбираются.
		res.Items = make([]ledger.InventItemDefault, len(items))
		for i, it := range items {
			res.Items[i].Item = it
		}
		return res, nil
	}
	if cp != 0 && op.HasPairDefault() {
		if res.PairAccount, err = defaultInventAccount(ctx, db, func() (ledger.AccountID, error) {
			return defaultPairAccount(ctx, db, op, cp)
		}); err != nil {
			return ledger.InventDefaults{}, err
		}
	}
	res.Items = make([]ledger.InventItemDefault, len(items))
	for i, it := range items {
		res.Items[i].Item = it
		if res.Items[i].Account, err = defaultInventAccount(ctx, db, func() (ledger.AccountID, error) {
			return defaultLineAccount(ctx, db, op, loc, it)
		}); err != nil {
			return ledger.InventDefaults{}, err
		}
	}
	return res, nil
}

// defaultInventAccount получает id счета по умолчанию функцией find и читает счет; 0 - пустой счет.
func defaultInventAccount(ctx context.Context, q queryer, find func() (ledger.AccountID, error)) (ledger.InventAccount, error) {
	id, err := find()
	if err != nil || id == 0 {
		return ledger.InventAccount{}, err
	}
	acc, _, _, err := inventAccount(ctx, q, id)
	return acc, err
}

// CreateInventJournal добавляет неразнесенный журнал в одной транзакции. Пустые парный счет и счета строк
// заполняются значениями по умолчанию, amount_sum при одной валюте парного счета и действующих счетов строк (счет
// "N/O" шапки, если он задан, иначе счет строки) вычисляется. Проверяет только структуру (дата, неизвестные
// справочники, место хранения и неиспользуемые поля, номенклатура-услуга, виртуальные и торговые счета, количество
// и сумма строк); полнота и баланс - при разноске. При нарушениях возвращает их и ничего не сохраняет.
func (s *Service) CreateInventJournal(ctx context.Context, in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error) {
	return s.saveInventJournal(ctx, 0, in)
}

// UpdateInventJournal изменяет неразнесенный журнал (правила - как при создании); строки заменяют прежние
// целиком. Разнесенный журнал менять нельзя - нарушение error.invent_posted; неизвестный id - ErrInventJournalNotFound.
func (s *Service) UpdateInventJournal(ctx context.Context, id ledger.InventJournalID,
	in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.InventJournal{}, nil, fmt.Errorf("%w: id %d", ErrInventJournalNotFound, id)
	}
	return s.saveInventJournal(ctx, id, in)
}

// saveInventJournal создает (id == 0) или изменяет журнал в одной транзакции и читает результат.
func (s *Service) saveInventJournal(ctx context.Context, id ledger.InventJournalID,
	in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.InventJournal{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.InventJournal{}, nil, fmt.Errorf("begin invent journal save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if id != 0 {
		var cur ledger.InventJournal
		if cur, err = getInventJournal(ctx, tx, id); err != nil {
			return ledger.InventJournal{}, nil, err
		}
		if cur.Posted {
			return ledger.InventJournal{}, []ledger.Violation{ledger.InventPosted(id)}, nil
		}
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	if in.OperationID == "" {
		in.OperationID = ledger.InventIncomeOperation
	}
	vs := ledger.InventInputViolations(in)
	resolved, dbVs, err := resolveInventInput(ctx, tx, in)
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	vs = append(append(vs, dbVs...), inventSaveViolations(in, resolved)...)
	if len(vs) > 0 {
		return ledger.InventJournal{}, vs, nil
	}
	if resolved.amountSum, err = ledger.InventAmountSum(resolved.pair(in.OperationID), resolved.effectiveLines(in.OperationID),
		in.AmountSum); err != nil {
		return ledger.InventJournal{}, []ledger.Violation{ledger.InventAmountInvalid(ledger.FieldInventLines, in.AmountSum)}, nil
	}
	// В БД пишутся хранимые значения: знак инвертируется здесь, на границе сервиса.
	stored := toStoredInput(in)
	resolved.amountSum = toStoredAmount(in.OperationID, resolved.amountSum)
	if id == 0 {
		id, err = insertInventJournal(ctx, tx, stored, resolved)
	} else {
		err = updateInventJournal(ctx, tx, id, stored, resolved)
	}
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	saved, err := getInventJournal(ctx, tx, id)
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.InventJournal{}, nil, fmt.Errorf("commit invent journal save: %w", err)
	}
	return saved, nil, nil
}

// inventSaveViolations проверяет при сохранении значения, зависящие от счетов, определенных по БД: у перемещения -
// сумму получателя (сумма строк в валюте источника; при разных валютах обязательна amount_sum), у корректировки -
// единую валюту парных счетов излишков и недостач.
func inventSaveViolations(in ledger.InventInput, r inventResolved) []ledger.Violation {
	switch {
	case in.OperationID == ledger.InventTransferOperation:
		if linesSum, err := ledger.InventLinesSum(r.lines); err == nil {
			return ledger.InventTransferAmountSumViolations(r.from, r.to, linesSum, in.AmountSum)
		}
	case in.OperationID.IsCorrection():
		return ledger.InventCorrectionAccountViolations(r.from, r.to)
	}
	return nil
}

// inventResolved - значения журнала после подстановки счетов по умолчанию.
type inventResolved struct {
	// from и to - счета шапки (парный и "N/O" - в зависимости от операции, см. ledger.InventOperationID.PairOverride).
	from, to ledger.InventAccount
	// lines - собственные счета строк (остальные поля строк берутся из входных данных по номеру).
	lines     []ledger.InventLine
	amountSum ledger.Amount
}

// pair возвращает парный счет журнала типа op.
func (r inventResolved) pair(op ledger.InventOperationID) ledger.InventAccount {
	pair, _ := op.PairOverride(r.from, r.to)
	return pair
}

// effectiveLines возвращает строки с действующими счетами (счет "N/O" шапки, если задан) журнала типа op.
func (r inventResolved) effectiveLines(op ledger.InventOperationID) []ledger.InventLine {
	return ledger.InventJournal{Operation: ledger.InventOperation{ID: op}, FromAccount: r.from, ToAccount: r.to,
		Lines: r.lines}.EffectiveLines()
}

// resolveInventInput проверяет по БД справочники и счета значений журнала и подставляет счета по умолчанию:
// парный счет - от контрагента, счет строки - от остатка или группы ее номенклатуры (см. defaultLineAccount). Возвращает
// все найденные нарушения.
func resolveInventInput(ctx context.Context, q queryer, in ledger.InventInput) (inventResolved, []ledger.Violation, error) {
	res := inventResolved{lines: make([]ledger.InventLine, len(in.Lines))}
	vs, cpKnown, err := inventReferenceViolations(ctx, q, in)
	if err != nil {
		return res, nil, err
	}
	op := in.OperationID
	if op.IsCorrection() {
		// Парные счета корректировки выбирает пользователь (по умолчанию их нет), "N/O" нет: счета строк - собственные.
		if res.from, res.to, vs, err = checkedCorrectionAccounts(ctx, q, in, vs); err != nil {
			return res, nil, err
		}
		return resolveInventLines(ctx, q, in, res, vs)
	}
	pairID := in.PairAccountID()
	if pairID == 0 && in.CounterpartyID != 0 && cpKnown && op.HasPairDefault() {
		if pairID, err = defaultPairAccount(ctx, q, op, in.CounterpartyID); err != nil {
			return res, nil, err
		}
	}
	pair, accVs, err := checkedInventAccount(ctx, q, op.PairAccountField(), pairID)
	if err != nil {
		return res, nil, err
	}
	vs = append(vs, accVs...)
	override, accVs, err := checkedInventAccount(ctx, q, op.OverrideAccountField(), in.OverrideAccountID())
	if err != nil {
		return res, nil, err
	}
	vs = append(vs, accVs...)
	res.from, res.to = op.PairOverride(pair, override) // разделение обратимо: (парный, N/O) -> (from, to)
	return resolveInventLines(ctx, q, in, res, vs)
}

// checkedCorrectionAccounts проверяет парные счета корректировки (from - излишков, to - недостач) и дописывает
// нарушения к vs.
func checkedCorrectionAccounts(ctx context.Context, q queryer, in ledger.InventInput,
	vs []ledger.Violation) (from, to ledger.InventAccount, _ []ledger.Violation, err error) {
	from, fromVs, err := checkedInventAccount(ctx, q, ledger.FieldInventFromAccount, in.FromAccountID)
	if err != nil {
		return from, to, nil, err
	}
	to, toVs, err := checkedInventAccount(ctx, q, ledger.FieldInventToAccount, in.ToAccountID)
	if err != nil {
		return from, to, nil, err
	}
	return from, to, append(append(vs, fromVs...), toVs...), nil
}

// resolveInventLines проверяет строки журнала и подставляет счета строк по умолчанию; нарушения дописываются к vs.
func resolveInventLines(ctx context.Context, q queryer, in ledger.InventInput, res inventResolved,
	vs []ledger.Violation) (inventResolved, []ledger.Violation, error) {
	for i, l := range in.Lines {
		accVs, err := resolveInventLine(ctx, q, in, i, l, &res.lines[i])
		if err != nil {
			return res, nil, err
		}
		vs = append(vs, accVs...)
	}
	return res, vs, nil
}

// inventReferenceViolations проверяет тип операции, контрагента и места хранения журнала; cpKnown - контрагент
// не задан или найден (для него можно искать счет по умолчанию).
func inventReferenceViolations(ctx context.Context, q queryer, in ledger.InventInput) (vs []ledger.Violation, cpKnown bool, err error) {
	known, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM invent_operation WHERE id = ?)`, string(in.OperationID))
	if err != nil {
		return nil, false, err
	}
	if !known {
		vs = append(vs, ledger.InventOperationUnknown(in.OperationID))
	}
	cpKnown = true
	if in.CounterpartyID != 0 {
		if cpKnown, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.CounterpartyID)); err != nil {
			return nil, false, err
		}
		if !cpKnown {
			vs = append(vs, ledger.InventCounterpartyUnknown(in.CounterpartyID))
		}
	}
	for _, loc := range []struct {
		field string
		id    ledger.LocationID
	}{{ledger.FieldInventFromLocation, in.FromLocationID}, {ledger.FieldInventToLocation, in.ToLocationID}} {
		if loc.id == 0 {
			continue
		}
		var ok bool
		if ok, err = exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM location WHERE id = ?)`, int64(loc.id)); err != nil {
			return nil, false, err
		}
		if !ok {
			vs = append(vs, ledger.InventLocationUnknown(loc.field, loc.id))
		}
	}
	return vs, cpKnown, nil
}

// resolveInventLine проверяет номенклатуру и счет строки i, подставляя счет по умолчанию (см. defaultLineAccount);
// счет и сумма строки записываются в dst.
func resolveInventLine(ctx context.Context, q queryer, in ledger.InventInput, i int, l ledger.InventLineInput,
	dst *ledger.InventLine) ([]ledger.Violation, error) {
	vs, itemOK, err := checkedInventItem(ctx, q, i, l.ItemID)
	if err != nil {
		return nil, err
	}
	accID := l.AccountID
	if in.OperationID == ledger.InventTransferOperation {
		// Счета строк у перемещения нет: действует счет источника шапки; переданное значение игнорируется.
		dst.Amount = l.Amount
		return vs, nil
	}
	if accID == 0 && itemOK {
		if accID, err = defaultLineAccount(ctx, q, in.OperationID, in.StockLocationID(), l.ItemID); err != nil {
			return nil, err
		}
	}
	acc, accVs, err := checkedInventAccount(ctx, q, ledger.LineAccountField(i), accID)
	if err != nil {
		return nil, err
	}
	dst.Account, dst.Amount = acc, l.Amount
	return append(vs, accVs...), nil
}

// checkedInventAccount читает счет журнала (id = 0 - счет не задан) и возвращает нарушение, если счета нет или он
// виртуальный либо торговый (тогда счет пуст).
func checkedInventAccount(ctx context.Context, q queryer, field string, id ledger.AccountID) (ledger.InventAccount,
	[]ledger.Violation, error) {
	if id == 0 {
		return ledger.InventAccount{}, nil, nil
	}
	acc, found, invalid, err := inventAccount(ctx, q, id)
	switch {
	case err != nil:
		return ledger.InventAccount{}, nil, err
	case !found:
		return ledger.InventAccount{}, []ledger.Violation{ledger.InventAccountUnknown(field, id)}, nil
	case invalid:
		return ledger.InventAccount{}, []ledger.Violation{ledger.InventAccountInvalid(field, id)}, nil
	}
	return acc, nil, nil
}

// checkedInventItem проверяет номенклатуру строки i: она есть и это не услуга. ok - можно подставлять счет по умолчанию.
func checkedInventItem(ctx context.Context, q queryer, i int, id ledger.ItemID) ([]ledger.Violation, bool, error) {
	var typeID string
	switch err := q.QueryRowContext(ctx, `SELECT item_type_id FROM item WHERE id = ?`, int64(id)).Scan(&typeID); {
	case errors.Is(err, sql.ErrNoRows):
		return []ledger.Violation{ledger.InventItemUnknown(i, id)}, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("read item %d: %w", id, err)
	}
	if ledger.ItemTypeID(typeID) == ledger.ItemTypeService {
		return []ledger.Violation{ledger.InventItemService(i, id)}, false, nil
	}
	return nil, true, nil
}

// accountColumns возвращает значения счета и валюты для вставки: NULL, если счет не задан.
func accountColumns(a ledger.InventAccount) (account, currency any) {
	if a.ID == 0 {
		return nil, nil
	}
	return int64(a.ID), string(a.Currency.ID)
}

// insertInventJournal вставляет неразнесенный журнал со строками и возвращает его id; in.Lines и r.amountSum
// записываются как есть (хранимые значения).
func insertInventJournal(ctx context.Context, tx *sql.Tx, in ledger.InventInput, r inventResolved) (ledger.InventJournalID, error) {
	fromAccount, fromCurrency := accountColumns(r.from)
	toAccount, toCurrency := accountColumns(r.to)
	res, err := tx.ExecContext(ctx, `INSERT INTO invent_journal (date_time, note, invent_operation_id, counterparty_id,
	  from_location_id, to_location_id, from_account_id, from_currency_id, to_account_id, to_currency_id, amount_sum)
	  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.DateTime, in.Note, string(in.OperationID),
		nullableID(int64(in.CounterpartyID)), nullableID(int64(in.FromLocationID)), nullableID(int64(in.ToLocationID)),
		fromAccount, fromCurrency, toAccount, toCurrency, int64(r.amountSum))
	if err != nil {
		return 0, fmt.Errorf("insert invent journal: %w", err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get invent journal id: %w", err)
	}
	id := ledger.InventJournalID(n)
	return id, insertInventLines(ctx, tx, id, in, r)
}

// updateInventJournal записывает значения неразнесенного журнала и заменяет его строки; in.Lines и r.amountSum
// записываются как есть (хранимые значения).
func updateInventJournal(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID, in ledger.InventInput, r inventResolved) error {
	fromAccount, fromCurrency := accountColumns(r.from)
	toAccount, toCurrency := accountColumns(r.to)
	if _, err := tx.ExecContext(ctx, `UPDATE invent_journal SET date_time = ?, note = ?, invent_operation_id = ?,
	  counterparty_id = ?, from_location_id = ?, to_location_id = ?, from_account_id = ?, from_currency_id = ?,
	  to_account_id = ?, to_currency_id = ?, amount_sum = ? WHERE id = ?`,
		in.DateTime, in.Note, string(in.OperationID), nullableID(int64(in.CounterpartyID)), nullableID(int64(in.FromLocationID)),
		nullableID(int64(in.ToLocationID)), fromAccount, fromCurrency, toAccount, toCurrency,
		int64(r.amountSum), int64(id)); err != nil {
		return fmt.Errorf("update invent journal %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invent_trans WHERE invent_journal_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of invent journal %d: %w", id, err)
	}
	return insertInventLines(ctx, tx, id, in, r)
}

// insertInventLines вставляет строки журнала в порядке ввода; количество и сумма записываются как есть.
func insertInventLines(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID, in ledger.InventInput, r inventResolved) error {
	for i, l := range in.Lines {
		account, currency := accountColumns(r.lines[i].Account)
		if _, err := tx.ExecContext(ctx, `INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount, ledger_account_id,
		  currency_id) VALUES (?, ?, ?, ?, ?, ?)`, int64(id), int64(l.ItemID), int64(l.Qty), int64(l.Amount),
			account, currency); err != nil {
			return fmt.Errorf("insert line %d of invent journal %d: %w", i, id, err)
		}
	}
	return nil
}

// DeleteInventJournal удаляет неразнесенный журнал вместе со строками. Разнесенный удалить нельзя - нарушение
// error.invent_posted (ничего не меняется); неизвестный id - ErrInventJournalNotFound.
func (s *Service) DeleteInventJournal(ctx context.Context, id ledger.InventJournalID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin invent journal delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getInventJournal(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.InventPosted(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM invent_journal WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete invent journal %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit invent journal delete: %w", err)
	}
	return nil, nil
}
