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

// inventHeaderSelect - запрос заголовков журналов; порядок столбцов - как в scanInventHeader. Счета складов
// (fla, tla) - текущие счета мест хранения журнала.
const inventHeaderSelect = `SELECT j.id, j.date_time, j.note, o.id, o.label, j.counterparty_id, cp.full_code, cp.name,
	        fl.id, fl.code, fl.name, tl.id, tl.code, tl.name,
	        fa.id, fa.full_code, fa.name, fc.id, fc.symbol, fc.name, fc.denom,
	        ta.id, ta.full_code, ta.name, tc.id, tc.symbol, tc.name, tc.denom,
	        fla.id, fla.full_code, fla.name, flc.id, flc.symbol, flc.name, flc.denom,
	        tla.id, tla.full_code, tla.name, tlc.id, tlc.symbol, tlc.name, tlc.denom,
	        hc.id, hc.symbol, hc.name, hc.denom, j.amount_sum, j.ledger_batch_id
	FROM invent_journal j
	JOIN invent_operation o ON o.id = j.invent_operation_id
	LEFT JOIN counterparty cp ON cp.id = j.counterparty_id
	LEFT JOIN location fl ON fl.id = j.from_location_id
	LEFT JOIN location tl ON tl.id = j.to_location_id
	LEFT JOIN ledger_accounts fa ON fa.id = j.from_account_id
	LEFT JOIN currency fc ON fc.id = j.from_currency_id
	LEFT JOIN ledger_accounts ta ON ta.id = j.to_account_id
	LEFT JOIN currency tc ON tc.id = j.to_currency_id
	LEFT JOIN ledger_accounts fla ON fla.id = fl.account_id
	LEFT JOIN currency flc ON flc.id = fla.currency_id
	LEFT JOIN ledger_accounts tla ON tla.id = tl.account_id
	LEFT JOIN currency tlc ON tlc.id = tla.currency_id
	LEFT JOIN currency hc ON hc.id = j.currency_id`

// scanInventHeader читает столбцы inventHeaderSelect как хранятся (без перевода знака, см. invent_sign.go).
func scanInventHeader(sc scanner, j *ledger.InventJournal) error {
	var counterparty, batch sql.NullInt64
	var cpFull, cpName sql.NullString
	var fromLoc, toLoc nullLocationRef
	var fromAcc, toAcc, fromStock, toStock inventAccountColumns
	var cur nullCurrency
	dst := []any{&j.ID, &j.DateTime, &j.Note, &j.Operation.ID, &j.Operation.Label, &counterparty, &cpFull, &cpName}
	dst = append(append(dst, fromLoc.dest()...), toLoc.dest()...)
	dst = append(append(dst, fromAcc.dest()...), toAcc.dest()...)
	dst = append(append(dst, fromStock.dest()...), toStock.dest()...)
	dst = append(dst, cur.dest()...)
	if err := sc.Scan(append(dst, &j.AmountSum, &batch)...); err != nil {
		return err
	}
	j.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(counterparty.Int64), FullCode: cpFull.String,
		Name: cpName.String}
	j.FromLocation, j.ToLocation = fromLoc.ref(), toLoc.ref()
	j.FromAccount, j.ToAccount = fromAcc.value(), toAcc.value()
	j.FromStock, j.ToStock = fromStock.value(), toStock.value()
	j.Currency = cur.currency()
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
	        itm.id, itm.sku, itm.name, ig.full_code, ity.id, ity.label, un.id, un.code, un.name, un.denom
	FROM invent_trans t
	JOIN item itm ON itm.id = t.item_id
	JOIN item_group ig ON ig.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id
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
		)
		dst := []any{&journalID, &l.ID, &l.Qty, &l.Amount, &ref.item, &ref.sku, &ref.itemName, &ref.group, &ref.typeID,
			&ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom}
		if err = lines.Scan(dst...); err != nil {
			return nil, fmt.Errorf("scan invent line: %w", err)
		}
		l.Item = ref.lineItem()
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

// defaultPairAccount подбирает парный счет журнала типа op по умолчанию: действующий счет поступлений (у списания -
// счет списания) контрагента cp, а среди него и его прямых субсчетов - счет в валюте журнала h, затем в валюте склада
// w (ledger.PickCurrencyAccount). Если подходящего по валюте счета нет, берется сам счет контрагента (нарушения при
// подборе по умолчанию нет). Нулевой счет - у операции нет парного счета по умолчанию, контрагент не задан или у него
// нет счета.
func defaultPairAccount(ctx context.Context, q readQueryer, op ledger.InventOperationID, cp ledger.CounterpartyID,
	h, w ledger.CurrencyID) (ledger.AccountID, error) {
	if cp == 0 || !op.HasPairDefault() {
		return 0, nil
	}
	find := defaultIncomeAccount
	if op == ledger.InventWriteoffOperation {
		find = defaultWriteoffAccount
	}
	base, err := find(ctx, q, cp)
	if err != nil || base == 0 {
		return 0, err
	}
	acc, _, ok, err := pickCurrencyAccount(ctx, q, base, ledger.DocCurrencies(h, w))
	if err != nil || !ok {
		return base, err
	}
	return acc.ID, nil
}

// defaultCurrency читает валюту БД по умолчанию.
func defaultCurrency(ctx context.Context, q queryer) (ledger.Currency, error) {
	var id string
	if err := q.QueryRowContext(ctx, `SELECT default_currency_id FROM settings`).Scan(&id); err != nil {
		return ledger.Currency{}, fmt.Errorf("read default currency: %w", err)
	}
	return readCurrency(ctx, q, ledger.CurrencyID(id))
}

// inventJournalCurrency определяет валюту журнала типа op: у поступления - введенная input (неизвестная - unknown),
// пустая - валюта счета склада stock, без счета склада - валюта БД по умолчанию; у остальных типов - валюта счета
// склада (input не учитывается; склад без счета - пустая валюта).
func inventJournalCurrency(ctx context.Context, q queryer, op ledger.InventOperationID, input ledger.CurrencyID,
	stock ledger.InventAccount) (cur ledger.Currency, unknown bool, err error) {
	switch {
	case op != ledger.InventIncomeOperation:
		return stock.Currency, false, nil
	case input != "":
		cur, err = readCurrency(ctx, q, input)
		if errors.Is(err, ErrCurrencyNotFound) {
			return ledger.Currency{}, true, nil
		}
		return cur, false, err
	case stock.ID != 0:
		return stock.Currency, false, nil
	}
	cur, err = defaultCurrency(ctx, q)
	return cur, false, err
}

// ResolveInventDefaults подбирает парный счет по умолчанию для ввода журнала типа op (пусто - "income") без
// сохранения: у поступления - счет поступлений контрагента cp, у списания - счет списания, с подбором по валюте
// [валюта журнала, валюта склада loc] (см. defaultPairAccount). Валюта журнала - как при сохранении (у поступления
// currency, пустая - валюта склада, без него - валюта БД по умолчанию; у списания - валюта склада). Неизвестные
// контрагент и склад дают пустой счет и пустую валюту склада соответственно. У перемещения и корректировки парного
// счета по умолчанию нет.
func (s *Service) ResolveInventDefaults(ctx context.Context, op ledger.InventOperationID, cp ledger.CounterpartyID,
	loc ledger.LocationID, currency ledger.CurrencyID) (ledger.InventDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.InventDefaults{}, ErrNoDatabase
	}
	if op == "" {
		op = ledger.InventIncomeOperation
	}
	if cp == 0 || !op.HasPairDefault() {
		return ledger.InventDefaults{}, nil
	}
	var stock ledger.InventAccount
	if loc != 0 {
		var err error
		if stock, _, err = locationAccount(ctx, db, loc); err != nil && !errors.Is(err, ErrLocationNotFound) {
			return ledger.InventDefaults{}, err
		}
	}
	h, unknown, err := inventJournalCurrency(ctx, db, op, currency, stock)
	if err != nil {
		return ledger.InventDefaults{}, err
	}
	if unknown {
		h.ID = currency // неизвестная валюта ни с одним счетом не совпадет
	}
	id, err := defaultPairAccount(ctx, db, op, cp, h.ID, stock.Currency.ID)
	if err != nil || id == 0 {
		return ledger.InventDefaults{}, err
	}
	acc, _, _, err := inventAccount(ctx, db, id)
	if err != nil {
		return ledger.InventDefaults{}, err
	}
	return ledger.InventDefaults{PairAccount: acc}, nil
}

// CreateInventJournal добавляет неразнесенный журнал в одной транзакции. Валюта журнала определяется по типу операции
// (см. inventJournalCurrency), пустой парный счет заполняется по умолчанию (defaultPairAccount), amount_sum без второй
// валюты вычисляется (сумма строк). Проверяет только структуру (дата, неизвестные справочники и валюта, места
// хранения и неиспользуемые поля, номенклатура-услуга, виртуальные и торговые счета, количество и сумма строк, у
// перемещения - сумма во второй валюте, у корректировки - валюты парных счетов); полнота, счета складов и валюты
// документа - при разноске. При нарушениях возвращает их и ничего не сохраняет.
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
	draft, dbVs, err := resolveInventInput(ctx, tx, in)
	if err != nil {
		return ledger.InventJournal{}, nil, err
	}
	vs = append(append(vs, dbVs...), inventSaveViolations(in, draft)...)
	if len(vs) > 0 {
		return ledger.InventJournal{}, vs, nil
	}
	if draft.AmountSum, err = ledger.InventAmountSum(draft, in.AmountSum); err != nil {
		return ledger.InventJournal{}, []ledger.Violation{ledger.InventAmountInvalid(ledger.FieldInventLines, in.AmountSum)}, nil
	}
	// В БД пишутся хранимые значения: знак инвертируется здесь, на границе сервиса.
	stored := toStoredInput(in)
	draft.AmountSum = toStoredAmount(in.OperationID, draft.AmountSum)
	if id == 0 {
		id, err = insertInventJournal(ctx, tx, stored, draft)
	} else {
		err = updateInventJournal(ctx, tx, id, stored, draft)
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

// inventSaveViolations проверяет при сохранении значения, зависящие от счетов, определенных по БД (draft - журнал из
// resolveInventInput): у перемещения - сумму во второй валюте (валюта склада-получателя), у корректировки - единую
// валюту парных счетов излишков и недостач.
func inventSaveViolations(in ledger.InventInput, draft ledger.InventJournal) []ledger.Violation {
	switch {
	case in.OperationID == ledger.InventTransferOperation:
		if linesSum, err := ledger.InventLinesSum(draft.Lines); err == nil {
			return ledger.InventTransferAmountSumViolations(draft, linesSum, in.AmountSum)
		}
	case in.OperationID.IsCorrection():
		return ledger.InventCorrectionAccountViolations(draft.FromAccount, draft.ToAccount)
	}
	return nil
}

// resolveInventInput проверяет по БД справочники и счета значений журнала, определяет валюту журнала и подставляет
// парный счет по умолчанию. Возвращает журнал-черновик (тип, склады с их счетами, парные счета, валюта, строки с
// суммами; без id и amount_sum) и все найденные нарушения.
func resolveInventInput(ctx context.Context, q readQueryer, in ledger.InventInput) (ledger.InventJournal, []ledger.Violation, error) {
	op := in.OperationID
	draft := ledger.InventJournal{Operation: ledger.InventOperation{ID: op}, Lines: make([]ledger.InventLine, len(in.Lines))}
	vs, cpKnown, err := inventReferenceViolations(ctx, q, in, &draft)
	if err != nil {
		return draft, nil, err
	}
	cur, unknown, err := inventJournalCurrency(ctx, q, op, in.CurrencyID, draft.StockAccount())
	if err != nil {
		return draft, nil, err
	}
	if unknown {
		vs = append(vs, ledger.InventCurrencyUnknown(in.CurrencyID))
	}
	draft.Currency = cur
	fromID, toID := in.FromAccountID, in.ToAccountID
	if pairID := in.PairAccountID(); pairID == 0 && cpKnown {
		// Парный счет по умолчанию - от контрагента с подбором по валюте [журнал, склад].
		if pairID, err = defaultPairAccount(ctx, q, op, in.CounterpartyID, cur.ID, draft.StockAccount().Currency.ID); err != nil {
			return draft, nil, err
		}
		switch op {
		case ledger.InventWriteoffOperation:
			toID = pairID
		case ledger.InventIncomeOperation:
			fromID = pairID
		}
	}
	for _, a := range []struct {
		field string
		id    ledger.AccountID
		dst   *ledger.InventAccount
	}{{ledger.FieldInventFromAccount, fromID, &draft.FromAccount}, {ledger.FieldInventToAccount, toID, &draft.ToAccount}} {
		acc, accVs, aerr := checkedInventAccount(ctx, q, a.field, a.id)
		if aerr != nil {
			return draft, nil, aerr
		}
		*a.dst, vs = acc, append(vs, accVs...)
	}
	for i, l := range in.Lines {
		itemVs, ierr := checkedInventItem(ctx, q, i, l.ItemID)
		if ierr != nil {
			return draft, nil, ierr
		}
		vs = append(vs, itemVs...)
		draft.Lines[i] = ledger.InventLine{Item: ledger.LineItem{ID: l.ItemID}, Qty: l.Qty, Amount: l.Amount}
	}
	return draft, vs, nil
}

// inventReferenceViolations проверяет тип операции, контрагента и места хранения журнала и записывает места
// хранения с их счетами в draft; cpKnown - контрагент не задан или найден (для него можно искать счет по умолчанию).
func inventReferenceViolations(ctx context.Context, q queryer, in ledger.InventInput,
	draft *ledger.InventJournal) (vs []ledger.Violation, cpKnown bool, err error) {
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
		ref   *ledger.LocationRef
		stock *ledger.InventAccount
	}{{ledger.FieldInventFromLocation, in.FromLocationID, &draft.FromLocation, &draft.FromStock},
		{ledger.FieldInventToLocation, in.ToLocationID, &draft.ToLocation, &draft.ToStock}} {
		if loc.id == 0 {
			continue
		}
		acc, code, lerr := locationAccount(ctx, q, loc.id)
		switch {
		case errors.Is(lerr, ErrLocationNotFound):
			vs = append(vs, ledger.InventLocationUnknown(loc.field, loc.id))
			continue
		case lerr != nil:
			return nil, false, lerr
		}
		*loc.ref, *loc.stock = ledger.LocationRef{ID: loc.id, Code: code}, acc
	}
	return vs, cpKnown, nil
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

// checkedInventItem проверяет номенклатуру строки i: она есть и это не услуга.
func checkedInventItem(ctx context.Context, q queryer, i int, id ledger.ItemID) ([]ledger.Violation, error) {
	var typeID string
	switch err := q.QueryRowContext(ctx, `SELECT item_type_id FROM item WHERE id = ?`, int64(id)).Scan(&typeID); {
	case errors.Is(err, sql.ErrNoRows):
		return []ledger.Violation{ledger.InventItemUnknown(i, id)}, nil
	case err != nil:
		return nil, fmt.Errorf("read item %d: %w", id, err)
	}
	if ledger.ItemTypeID(typeID) == ledger.ItemTypeService {
		return []ledger.Violation{ledger.InventItemService(i, id)}, nil
	}
	return nil, nil
}

// accountColumns возвращает значения счета и валюты для вставки: NULL, если счет не задан.
func accountColumns(a ledger.InventAccount) (account, currency any) {
	if a.ID == 0 {
		return nil, nil
	}
	return int64(a.ID), string(a.Currency.ID)
}

// nullableCurrency возвращает код валюты для вставки: NULL, если валюта пуста.
func nullableCurrency(c ledger.Currency) any {
	if c.ID == "" {
		return nil
	}
	return string(c.ID)
}

// insertInventJournal вставляет неразнесенный журнал со строками и возвращает его id; in.Lines и d.AmountSum
// записываются как есть (хранимые значения).
func insertInventJournal(ctx context.Context, tx *sql.Tx, in ledger.InventInput, d ledger.InventJournal) (ledger.InventJournalID, error) {
	fromAccount, fromCurrency := accountColumns(d.FromAccount)
	toAccount, toCurrency := accountColumns(d.ToAccount)
	res, err := tx.ExecContext(ctx, `INSERT INTO invent_journal (date_time, note, invent_operation_id, counterparty_id,
	  from_location_id, to_location_id, from_account_id, from_currency_id, to_account_id, to_currency_id, currency_id,
	  amount_sum) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.DateTime, in.Note, string(in.OperationID),
		nullableID(int64(in.CounterpartyID)), nullableID(int64(in.FromLocationID)), nullableID(int64(in.ToLocationID)),
		fromAccount, fromCurrency, toAccount, toCurrency, nullableCurrency(d.Currency), int64(d.AmountSum))
	if err != nil {
		return 0, fmt.Errorf("insert invent journal: %w", err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get invent journal id: %w", err)
	}
	id := ledger.InventJournalID(n)
	return id, insertInventLines(ctx, tx, id, in)
}

// updateInventJournal записывает значения неразнесенного журнала и заменяет его строки; in.Lines и d.AmountSum
// записываются как есть (хранимые значения).
func updateInventJournal(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID, in ledger.InventInput, d ledger.InventJournal) error {
	fromAccount, fromCurrency := accountColumns(d.FromAccount)
	toAccount, toCurrency := accountColumns(d.ToAccount)
	if _, err := tx.ExecContext(ctx, `UPDATE invent_journal SET date_time = ?, note = ?, invent_operation_id = ?,
	  counterparty_id = ?, from_location_id = ?, to_location_id = ?, from_account_id = ?, from_currency_id = ?,
	  to_account_id = ?, to_currency_id = ?, currency_id = ?, amount_sum = ? WHERE id = ?`,
		in.DateTime, in.Note, string(in.OperationID), nullableID(int64(in.CounterpartyID)), nullableID(int64(in.FromLocationID)),
		nullableID(int64(in.ToLocationID)), fromAccount, fromCurrency, toAccount, toCurrency, nullableCurrency(d.Currency),
		int64(d.AmountSum), int64(id)); err != nil {
		return fmt.Errorf("update invent journal %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM invent_trans WHERE invent_journal_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of invent journal %d: %w", id, err)
	}
	return insertInventLines(ctx, tx, id, in)
}

// insertInventLines вставляет строки журнала в порядке ввода; количество и сумма записываются как есть.
func insertInventLines(ctx context.Context, tx *sql.Tx, id ledger.InventJournalID, in ledger.InventInput) error {
	for i, l := range in.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount) VALUES (?, ?, ?, ?)`,
			int64(id), int64(l.ItemID), int64(l.Qty), int64(l.Amount)); err != nil {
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
