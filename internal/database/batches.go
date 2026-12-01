package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

var (
	// ErrBatchNotFound - операции с заданным id нет.
	ErrBatchNotFound = errors.New("batch not found")
)

// rowsQueryer - то, чем читают несколько строк: *sql.DB или *sql.Tx.
type rowsQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// ListOperations возвращает типы операций по sort_order, затем по id.
func (s *Service) ListOperations(ctx context.Context) ([]ledger.Operation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, `SELECT id, label, is_auto FROM ledger_operation ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list operations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Operation
	for rows.Next() {
		var o ledger.Operation
		if err = rows.Scan(&o.ID, &o.Label, &o.IsAuto); err != nil {
			return nil, fmt.Errorf("scan operation: %w", err)
		}
		res = append(res, o)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list operations: %w", err)
	}
	return res, nil
}

// ListBatches возвращает операции по фильтру вместе со всеми их проводками: по убыванию date_time,
// затем id; проводки по id. Операция с проводкой по счету фильтра или по любому его подчиненному счету
// (вложенные множества) возвращается целиком. Фильтр по набору аналитик так же возвращает операцию целиком, если
// набор хотя бы одной проводки подходит под него (analyticSetCoversCond: значения фильтра или их потомки, другие
// аналитики набора не мешают). Неизвестный счет или набор аналитик фильтра - пустой результат.
func (s *Service) ListBatches(ctx context.Context, f ledger.BatchFilter) ([]ledger.Batch, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	opsCond, opsArgs := batchOperationsCond(f.Operations)
	numCond, numArgs := docNumberCond("b.id", ledger.DocNumberFilter(f.Number))
	return loadBatches(ctx, db, `(? = 0 OR b.date_time >= ?) AND (? = 0 OR b.date_time <= ?)
	  AND (? = 0 OR EXISTS (SELECT 1 FROM ledger_trans x
	                        JOIN ledger_accounts xa ON xa.id = x.ledger_account_id
	                        JOIN ledger_accounts fa ON fa.id = ?
	                        WHERE x.ledger_batch_id = b.id AND xa.lft >= fa.lft AND xa.rgt <= fa.rgt))
	  AND (? = 0 OR EXISTS (SELECT 1 FROM ledger_trans y WHERE y.ledger_batch_id = b.id AND y.analytic_set_id IS NOT NULL
	                        AND `+analyticSetCoversCond("y.analytic_set_id")+`))
	  AND (? = 0 OR b.posted = (? = 1))`+opsCond+` AND `+numCond,
		append(append([]any{f.DateFrom, f.DateFrom, f.DateTo, f.DateTo, int64(f.Account), int64(f.Account),
			int64(f.AnalyticSet), int64(f.AnalyticSet), int64(f.AnalyticSet), int(f.Posted), int(f.Posted)}, opsArgs...), numArgs...)...)
}

// batchOperationsCond возвращает условие (с ведущим " AND ") и аргументы фильтра по типам операций; пусто - без
// ограничения.
func batchOperationsCond(ops []ledger.OperationID) (cond string, args []any) {
	if len(ops) == 0 {
		return "", nil
	}
	args = make([]any, len(ops))
	for i, o := range ops {
		args[i] = string(o)
	}
	return ` AND b.ledger_operation_id IN (` + placeholders(len(ops)) + `)`, args
}

// loadBatches читает операции, подходящие под условие where (над таблицей ledger_batch с псевдонимом b),
// и их проводки: два запроса, без запроса на каждую операцию. Первый запрос закрывается до начала
// второго (соединение с БД одно).
func loadBatches(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.Batch, error) {
	res, err := readBatchHeaders(ctx, q, where, args)
	if err != nil {
		return nil, err
	}
	index := make(map[ledger.BatchID]int, len(res))
	for i, b := range res {
		index[b.ID] = i
	}
	if len(res) == 0 {
		return res, nil
	}
	lines, err := q.QueryContext(ctx, `SELECT t.ledger_batch_id, t.id, t.ledger_account_id, a.full_code, a.name,
	        c.id, c.symbol, c.name, c.denom, t.amount, `+analyticSetRefCols("t.analytic_set_id")+`,
	        t.location_id, loc.code, loc.name, t.item_id, itm.sku, itm.name, ig.full_code, ity.id, ity.label,
	        un.id, un.code, un.name, un.denom, t.qty,
	        COALESCE(`+isTradingAccount+`, 0), t.note, ifnull(t.item_lot_id, 0)
	FROM ledger_trans t
	LEFT JOIN ledger_accounts a ON a.id = t.ledger_account_id
	LEFT JOIN currency c ON c.id = a.currency_id
	LEFT JOIN location loc ON loc.id = t.location_id
	LEFT JOIN item itm ON itm.id = t.item_id
	LEFT JOIN item_group ig ON ig.id = itm.item_group_id
	LEFT JOIN item_type ity ON ity.id = itm.item_type_id
	LEFT JOIN unit un ON un.id = itm.unit_id
	WHERE t.ledger_batch_id IN (SELECT b.id FROM ledger_batch b WHERE `+where+`)
	ORDER BY t.ledger_batch_id, t.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list batch lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	for lines.Next() {
		var (
			batchID                         ledger.BatchID
			l                               ledger.BatchLine
			account                         sql.NullInt64
			fullCode, accName, curID, curSy sql.NullString
			curName                         sql.NullString
			denom                           sql.NullInt64
			set                             nullAnalyticSetRef
			ref                             stockRefColumns
		)
		if err = lines.Scan(&batchID, &l.ID, &account, &fullCode, &accName, &curID, &curSy, &curName, &denom,
			&l.Amount, &set.id, &set.code, &set.name, &ref.location, &ref.locCode, &ref.locName, &ref.item, &ref.sku,
			&ref.itemName, &ref.group, &ref.typeID, &ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom,
			&l.Qty, &l.AccountIsTrading, &l.Note, &l.Lot); err != nil {
			return nil, fmt.Errorf("scan batch line: %w", err)
		}
		l.AccountID = ledger.AccountID(account.Int64)
		l.AccountFullCode, l.AccountName = fullCode.String, accName.String
		l.Currency = ledger.Currency{ID: ledger.CurrencyID(curID.String), Symbol: curSy.String, Name: curName.String,
			Denom: ledger.Denom(denom.Int64)}
		l.AnalyticSet = set.ref()
		l.Location, l.Item = ref.locationRef(), ref.lineItem()
		i, ok := index[batchID]
		if !ok {
			return nil, fmt.Errorf("batch line %d refers to unexpected batch %d", l.ID, batchID)
		}
		res[i].Lines = append(res[i].Lines, l)
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list batch lines: %w", err)
	}
	return res, nil
}

// stockRefColumns - столбцы места хранения и номенклатуры проводки (LEFT JOIN: у строки без них все NULL).
type stockRefColumns struct {
	location, item, unit, unitDenom        sql.NullInt64
	locCode, locName, sku, itemName, group sql.NullString
	typeID, typeLabel, unitCode, unitName  sql.NullString
}

// locationRef строит краткие сведения о месте хранения; пусто, если места нет.
func (r stockRefColumns) locationRef() ledger.LocationRef {
	return ledger.LocationRef{ID: ledger.LocationID(r.location.Int64), Code: r.locCode.String, Name: r.locName.String}
}

// lineItem строит номенклатуру проводки; пусто, если номенклатуры нет.
func (r stockRefColumns) lineItem() ledger.LineItem {
	return ledger.LineItem{ID: ledger.ItemID(r.item.Int64), SKU: r.sku.String, Name: r.itemName.String,
		GroupFullCode: r.group.String, Type: ledger.ItemType{ID: ledger.ItemTypeID(r.typeID.String), Label: r.typeLabel.String},
		Unit: ledger.UnitRef{ID: ledger.UnitID(r.unit.Int64), Code: r.unitCode.String, Name: r.unitName.String,
			Denom: ledger.Denom(r.unitDenom.Int64)}}
}

// readBatchHeaders читает операции без проводок, подходящие под условие where.
func readBatchHeaders(ctx context.Context, q rowsQueryer, where string, args []any) ([]ledger.Batch, error) {
	rows, err := q.QueryContext(ctx, `SELECT b.id, b.date_time, b.notes, b.posted, o.id, o.label, o.is_auto
	FROM ledger_batch b
	JOIN ledger_operation o ON o.id = b.ledger_operation_id
	WHERE `+where+`
	ORDER BY b.date_time DESC, b.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list batches: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Batch
	for rows.Next() {
		var b ledger.Batch
		var posted int64
		if err = rows.Scan(&b.ID, &b.DateTime, &b.Notes, &posted, &b.Operation.ID, &b.Operation.Label, &b.Operation.IsAuto); err != nil {
			return nil, fmt.Errorf("scan batch: %w", err)
		}
		b.Posted = posted == 1
		res = append(res, b)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list batches: %w", err)
	}
	return res, nil
}

// loadBatch читает одну операцию с проводками.
func loadBatch(ctx context.Context, q rowsQueryer, id ledger.BatchID) (ledger.Batch, error) {
	list, err := loadBatches(ctx, q, `b.id = +?`, int64(id))
	if err != nil {
		return ledger.Batch{}, err
	}
	if len(list) != 1 {
		return ledger.Batch{}, fmt.Errorf("%w: id %d", ErrBatchNotFound, id)
	}
	return list[0], nil
}

// SaveBatch создает (id = 0) или изменяет непроведенную операцию в одной транзакции. Полнота и баланс
// не проверяются: проводки сохраняются как есть (без счета и с нулевой суммой отбрасываются, без счета
// с ненулевой суммой - черновые строки с NULL вместо счета) и заменяют прежние целиком. Партии FIFO строк хранятся
// ровно так, как их ввел пользователь: выбранная партия должна существовать и принадлежать номенклатуре строки
// (нарушения на поле lines[i].item_lot_id); партии сохранение не подставляет и не меняет строки, кроме запроса
// in.CreateLots: тогда перед записью строк каждой приходной строке FIFO без партии создается новая партия (по
// одной на строку; только у ручной операции general). Возвращает
// только структурные нарушения (дата, неизвестные тип операции, счета, набор аналитикы, номенклатура и места
// хранения, виртуальный счет в проводке, автоматический тип операции), ничего не сохраняя. Операция
// автоматического типа (разноска обмена валюты) обычным сохранением не создается и не меняется - нарушение.
// Проведенная операция - нарушение BatchPosted, неизвестный id - ErrBatchNotFound.
func (s *Service) SaveBatch(ctx context.Context, in ledger.BatchInput) (ledger.Batch, []ledger.Violation, error) {
	return inTx(ctx, s, "batch save", func(tx *sql.Tx) (ledger.Batch, []ledger.Violation, error) {
		if in.ID < 0 {
			return ledger.Batch{}, nil, fmt.Errorf("%w: id %d", ErrBatchNotFound, in.ID)
		}
		return saveBatchTx(ctx, tx, in)
	})
}

// saveBatchTx - SaveBatch в транзакции tx; транзакцию фиксирует вызывающий.
func saveBatchTx(ctx context.Context, tx *sql.Tx, in ledger.BatchInput) (ledger.Batch, []ledger.Violation, error) {
	if in.ID != 0 {
		h, err := readBatchHeader(ctx, tx, in.ID)
		if err != nil {
			return ledger.Batch{}, nil, err
		}
		if h.Auto {
			return ledger.Batch{}, []ledger.Violation{ledger.BatchAutoReadonly(in.ID, h.Operation)}, nil
		}
		if h.Posted {
			return ledger.Batch{}, []ledger.Violation{ledger.BatchPosted(in.ID)}, nil
		}
	}
	in.DateTime = orNow(in.DateTime)
	if in.OperationID == "" {
		in.OperationID = ledger.General
	}
	lines := in.StoredLines()
	if in.CreateLots && in.OperationID != ledger.General {
		return ledger.Batch{}, []ledger.Violation{ledger.ItemLotBatchNotGeneral(ledger.FieldBatchOperationID, in.ID)}, nil
	}
	if vs, err := batchViolations(ctx, tx, in, lines); err != nil || len(vs) > 0 {
		return ledger.Batch{}, vs, err
	}
	id, vs, err := writeBatch(ctx, tx, in, lines, false)
	if err != nil || len(vs) > 0 {
		return ledger.Batch{}, vs, err
	}
	batch, err := loadBatch(ctx, tx, id)
	return batch, nil, err
}

// writeBatch записывает заголовок операции (новый при in.ID == 0, иначе обновляет) и заменяет проводки на lines.
// Партии FIFO строк проверяются (planBatchLots: партия существует и принадлежит номенклатуре строки) и пишутся как
// заданы; при in.CreateLots приходам FIFO без партии создаются новые партии этой операции, а при create (строки
// документа) - и зеркальный «сразу в расход» берет партию своего прихода. Возвращает id операции или нарушения партий строк
// (тогда изменения откатывает вызывающий).
func writeBatch(ctx context.Context, tx *sql.Tx, in ledger.BatchInput, lines []ledger.IndexedLine,
	create bool) (ledger.BatchID, []ledger.Violation, error) {
	mode := ledger.LotsAsEntered
	switch {
	case create:
		mode = ledger.LotsForDocument
	case in.CreateLots:
		mode = ledger.LotsForReceipts
	}
	plan, vs, err := planBatchLots(ctx, tx, lines, mode)
	if err != nil || len(vs) > 0 {
		return 0, vs, err
	}
	id, err := writeBatchHeader(ctx, tx, in)
	if err != nil {
		return 0, nil, err
	}
	if lines, err = applyLotPlan(ctx, tx, id, plan); err != nil {
		return 0, nil, err
	}
	for _, l := range lines {
		var account, analyticSet, location, item, lot any // NULL для строки без счета, набора аналитик, места, номенклатуры и партии
		if l.AccountID != 0 {
			account = int64(l.AccountID)
		}
		if l.AnalyticSetID != 0 {
			analyticSet = int64(l.AnalyticSetID)
		}
		if l.LocationID != 0 {
			location = int64(l.LocationID)
		}
		if l.ItemID != 0 {
			item = int64(l.ItemID)
		}
		if l.LotID != 0 {
			lot = int64(l.LotID)
		}
		if _, err = tx.ExecContext(ctx,
			// Валюта строки - валюта счета (NULL у строки без счета): ее сверяет составной внешний ключ.
			`INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, analytic_set_id, currency_id,
			   location_id, item_id, qty, note, item_lot_id)
			 VALUES (?, ?, ?, ?, (SELECT currency_id FROM ledger_accounts WHERE id = ?), ?, ?, ?, ?, ?)`,
			int64(id), account, int64(l.Amount), analyticSet, account, location, item, int64(l.Qty), l.Note, lot); err != nil {
			return 0, nil, fmt.Errorf("insert batch line: %w", err)
		}
	}
	return id, nil, nil
}

// writeBatchHeader вставляет заголовок новой операции (in.ID == 0) либо обновляет заголовок существующей
// и удаляет ее прежние проводки; возвращает id операции.
func writeBatchHeader(ctx context.Context, tx *sql.Tx, in ledger.BatchInput) (ledger.BatchID, error) {
	if in.ID != 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE ledger_batch SET date_time = ?, notes = ?, ledger_operation_id = ? WHERE id = ?`,
			in.DateTime, in.Notes, string(in.OperationID), int64(in.ID)); err != nil {
			return 0, fmt.Errorf("update batch: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ledger_trans WHERE ledger_batch_id = ?`, int64(in.ID)); err != nil {
			return 0, fmt.Errorf("delete batch lines: %w", err)
		}
		return in.ID, nil
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO ledger_batch (date_time, notes, ledger_operation_id) VALUES (?, ?, ?)`,
		in.DateTime, in.Notes, string(in.OperationID))
	if err != nil {
		return 0, fmt.Errorf("insert batch: %w", err)
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get batch id: %w", err)
	}
	return ledger.BatchID(newID), nil
}

// batchViolations собирает структурные нарушения операции: дату, тип операции и существование счетов,
// наборов аналитик, номенклатуры и мест хранения сохраняемых проводок, а также виртуальные счета в проводках.
// Номера в путях полей - номера проводок во входном списке.
func batchViolations(ctx context.Context, q queryer, in ledger.BatchInput,
	lines []ledger.IndexedLine) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	if !ledger.ValidDateTime(in.DateTime) {
		vs = append(vs, ledger.InvalidBatchDate(in.DateTime))
	}
	var auto int64
	switch err := q.QueryRowContext(ctx, `SELECT is_auto FROM ledger_operation WHERE id = ?`,
		string(in.OperationID)).Scan(&auto); {
	case errors.Is(err, sql.ErrNoRows):
		vs = append(vs, ledger.UnknownBatchOperation(in.OperationID))
	case err != nil:
		return nil, fmt.Errorf("check batch operation: %w", err)
	case auto == 1:
		vs = append(vs, ledger.BatchOperationAuto(in.OperationID))
	}
	refs := lineRefChecker{q: q, accounts: map[ledger.AccountID]accountState{}, analyticSets: map[ledger.AnalyticSetID]bool{},
		items: map[ledger.ItemID]bool{}, locations: map[ledger.LocationID]bool{}}
	for _, l := range lines {
		lineVs, err := refs.check(ctx, l)
		if err != nil {
			return nil, err
		}
		vs = append(vs, lineVs...)
	}
	return vs, nil
}

// lineRefChecker проверяет ссылки проводок на справочники; результаты запросов запоминаются по id.
type lineRefChecker struct {
	q            queryer
	accounts     map[ledger.AccountID]accountState
	analyticSets map[ledger.AnalyticSetID]bool
	items        map[ledger.ItemID]bool
	locations    map[ledger.LocationID]bool
}

// check возвращает нарушения ссылок одной проводки: неизвестные или виртуальный счет, набор аналитик, номенклатура,
// место хранения.
func (c lineRefChecker) check(ctx context.Context, l ledger.IndexedLine) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	if l.AccountID != 0 {
		st, err := lookupAccountState(ctx, c.q, c.accounts, l.AccountID)
		if err != nil {
			return nil, fmt.Errorf("check batch account: %w", err)
		}
		switch {
		case !st.exists:
			vs = append(vs, ledger.UnknownBatchAccount(l.Index, l.AccountID))
		case st.virtual:
			vs = append(vs, ledger.BatchVirtualAccount(l.Index))
		}
	}
	if l.AnalyticSetID != 0 {
		ok, err := knownID(ctx, c.q, c.analyticSets, `SELECT EXISTS (SELECT 1 FROM analytic_set WHERE id = ?)`, l.AnalyticSetID)
		if err != nil {
			return nil, fmt.Errorf("check batch analytic set: %w", err)
		}
		if !ok {
			vs = append(vs, ledger.UnknownBatchAnalyticSet(l.Index, l.AnalyticSetID))
		}
	}
	if l.ItemID != 0 {
		ok, err := knownID(ctx, c.q, c.items, `SELECT EXISTS (SELECT 1 FROM item WHERE id = ?)`, l.ItemID)
		if err != nil {
			return nil, fmt.Errorf("check batch item: %w", err)
		}
		if !ok {
			vs = append(vs, ledger.UnknownLineItem(l.Index, l.ItemID))
		}
	}
	if l.LocationID != 0 {
		ok, err := knownID(ctx, c.q, c.locations, `SELECT EXISTS (SELECT 1 FROM location WHERE id = ?)`, l.LocationID)
		if err != nil {
			return nil, fmt.Errorf("check batch location: %w", err)
		}
		if !ok {
			vs = append(vs, ledger.UnknownLineLocation(l.Index, l.LocationID))
		}
	}
	return vs, nil
}

// accountState - сведения о счете проводки, нужные при сохранении операции.
type accountState struct {
	exists, virtual bool
}

// lookupAccountState читает, есть ли счет и виртуальный ли он, и запоминает результат в known.
func lookupAccountState(ctx context.Context, q queryer, known map[ledger.AccountID]accountState,
	id ledger.AccountID) (accountState, error) {
	if st, cached := known[id]; cached {
		return st, nil
	}
	var virtual int64
	err := q.QueryRowContext(ctx, `SELECT is_virtual FROM ledger_accounts WHERE id = ?`, int64(id)).Scan(&virtual)
	st := accountState{exists: err == nil, virtual: virtual == 1}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return accountState{}, err
	}
	known[id] = st
	return st, nil
}

// knownID выполняет запрос существования query для id и запоминает результат в known.
func knownID[K ~int64](ctx context.Context, q queryer, known map[K]bool, query string, id K) (bool, error) {
	if ok, cached := known[id]; cached {
		return ok, nil
	}
	var ok bool
	if err := q.QueryRowContext(ctx, query, int64(id)).Scan(&ok); err != nil {
		return false, err
	}
	known[id] = ok
	return ok, nil
}

// DeleteBatch удаляет непроведенную операцию вместе с проводками и созданными ею партиями FIFO; если на ее партию
// ссылается строка другой операции - нарушение error.item_lot_used. Операция автоматического типа удалению
// этим методом не подлежит - нарушение. Проведенная операция - нарушение BatchPosted, неизвестный id - ErrBatchNotFound.
func (s *Service) DeleteBatch(ctx context.Context, id ledger.BatchID) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, "batch delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		h, err := readBatchHeader(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if h.Auto {
			return []ledger.Violation{ledger.BatchAutoReadonly(id, h.Operation)}, nil
		}
		if h.Posted {
			return []ledger.Violation{ledger.BatchPosted(id)}, nil
		}
		if vs, uerr := lotsUsedByOthers(ctx, tx, id); uerr != nil || len(vs) > 0 {
			return vs, uerr
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(id)); err != nil {
			return nil, fmt.Errorf("delete batch: %w", err)
		}
		return nil, nil
	})
}
