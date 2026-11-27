package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrAccountMovementNotFound - документа «Движение по счету» с заданным id нет.
var ErrAccountMovementNotFound = errors.New("account movement not found")

// accountMovementHeaderSelect - запрос заголовков документов; порядок столбцов - как в scanAccountMovementHeader.
const accountMovementHeaderSelect = `SELECT d.id, d.date_time, d.note, a.id, a.full_code, a.name,
	        c.id, c.symbol, c.name, c.denom, d.ledger_batch_id
	FROM account_movement_table d
	LEFT JOIN ledger_accounts a ON a.id = d.account_id
	LEFT JOIN currency c ON c.id = d.currency_id`

// scanAccountMovementHeader читает столбцы accountMovementHeaderSelect.
func scanAccountMovementHeader(sc scanner, t *ledger.AccountMovementTable) error {
	var batch sql.NullInt64
	var acc inventAccountColumns
	dst := append([]any{&t.ID, &t.DateTime, &t.Note}, acc.dest()...)
	if err := sc.Scan(append(dst, &batch)...); err != nil {
		return err
	}
	t.Account = acc.value()
	t.BatchID, t.Posted = ledger.BatchID(batch.Int64), batch.Valid
	return nil
}

// accountMovementLineSelect - запрос строк документов; после него добавляется условие WHERE. Валюта строки - валюта
// документа (у строки без счета тоже). Порядок столбцов - как в loadAccountMovements.
const accountMovementLineSelect = `SELECT t.batch_id, t.id, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom,
	        t.amount, t.counterparty_id, cp.full_code, cp.name, t.note
	FROM account_movement_trans t
	LEFT JOIN ledger_accounts a ON a.id = t.account_id
	LEFT JOIN currency c ON c.id = a.currency_id
	LEFT JOIN counterparty cp ON cp.id = t.counterparty_id`

// loadAccountMovements читает документы по условию where (над accountMovementHeaderSelect, таблица d) по убыванию
// date_time, затем id, вместе со строками (по line_no).
func loadAccountMovements(ctx context.Context, q rowsQueryer, where string, args ...any) ([]ledger.AccountMovementTable, error) {
	rows, err := q.QueryContext(ctx, accountMovementHeaderSelect+` WHERE `+where+` ORDER BY d.date_time DESC, d.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list account movements: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.AccountMovementTable
	index := map[ledger.AccountMovementID]int{}
	for rows.Next() {
		var t ledger.AccountMovementTable
		if err = scanAccountMovementHeader(rows, &t); err != nil {
			return nil, fmt.Errorf("scan account movement: %w", err)
		}
		index[t.ID] = len(res)
		res = append(res, t)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list account movements: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	lines, err := q.QueryContext(ctx, accountMovementLineSelect+`
	WHERE t.batch_id IN (SELECT d.id FROM account_movement_table d WHERE `+where+`)
	ORDER BY t.batch_id, t.line_no`, args...)
	if err != nil {
		return nil, fmt.Errorf("list account movement lines: %w", err)
	}
	defer func() { _ = lines.Close() }()
	for lines.Next() {
		var (
			docID         ledger.AccountMovementID
			l             ledger.AccountMovementLine
			acc           inventAccountColumns
			cp            sql.NullInt64
			cpFull, cpNam sql.NullString
		)
		dst := append([]any{&docID, &l.ID}, acc.dest()...)
		if err = lines.Scan(append(dst, &l.Amount, &cp, &cpFull, &cpNam, &l.Note)...); err != nil {
			return nil, fmt.Errorf("scan account movement line: %w", err)
		}
		l.Account = acc.value()
		l.Counterparty = ledger.CounterpartyRef{ID: ledger.CounterpartyID(cp.Int64), FullCode: cpFull.String, Name: cpNam.String}
		i, ok := index[docID]
		if !ok {
			return nil, fmt.Errorf("account movement line %d refers to unexpected document %d", l.ID, docID)
		}
		res[i].Lines = append(res[i].Lines, l)
	}
	if err = lines.Err(); err != nil {
		return nil, fmt.Errorf("list account movement lines: %w", err)
	}
	return res, nil
}

// getAccountMovement читает один документ со строками; неизвестный id - ErrAccountMovementNotFound.
func getAccountMovement(ctx context.Context, q rowsQueryer, id ledger.AccountMovementID) (ledger.AccountMovementTable, error) {
	list, err := loadAccountMovements(ctx, q, `d.id = ?`, int64(id))
	if err != nil {
		return ledger.AccountMovementTable{}, err
	}
	if len(list) != 1 {
		return ledger.AccountMovementTable{}, fmt.Errorf("%w: id %d", ErrAccountMovementNotFound, id)
	}
	return list[0], nil
}

// GetAccountMovement возвращает документ со строками; неизвестный id - ErrAccountMovementNotFound.
func (s *Service) GetAccountMovement(ctx context.Context, id ledger.AccountMovementID) (ledger.AccountMovementTable, error) {
	db := s.DB()
	if db == nil {
		return ledger.AccountMovementTable{}, ErrNoDatabase
	}
	return getAccountMovement(ctx, db, id)
}

// ListAccountMovements возвращает документы со строками по фильтру: по убыванию date_time, затем id.
func (s *Service) ListAccountMovements(ctx context.Context, f ledger.AccountMovementFilter) ([]ledger.AccountMovementTable, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	where := `(? = 0 OR d.date_time >= ?) AND (? = 0 OR d.date_time <= ?)
	  AND (? = 0 OR d.account_id = ?)
	  AND (? = 0 OR (? = 1 AND d.ledger_batch_id IS NOT NULL) OR (? = 2 AND d.ledger_batch_id IS NULL))`
	args := []any{f.DateFrom, f.DateFrom, f.DateTo, f.DateTo, int64(f.Account), int64(f.Account),
		int(f.Posted), int(f.Posted), int(f.Posted)}
	numCond, numArgs := docNumberCond("d.id", ledger.DocNumberFilter(f.Number))
	return loadAccountMovements(ctx, db, where+` AND `+numCond, append(args, numArgs...)...)
}

// CreateAccountMovement добавляет неразнесенный документ в одной транзакции. Проверяет дату, счет шапки
// (обязателен, известен, не виртуальный и не торговый) и строки (сумма не 0, известные счет и контрагент, счет в валюте
// шапки, не виртуальный, не торговый и не равен счету шапки); полнота - при разноске. При нарушениях возвращает их и
// ничего не сохраняет.
func (s *Service) CreateAccountMovement(ctx context.Context,
	in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error) {
	return s.saveAccountMovement(ctx, 0, in)
}

// UpdateAccountMovement изменяет неразнесенный документ (правила - как при создании); строки заменяют прежние
// целиком. Разнесенный - нарушение error.account_movement_posted; неизвестный id - ErrAccountMovementNotFound.
func (s *Service) UpdateAccountMovement(ctx context.Context, id ledger.AccountMovementID,
	in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.AccountMovementTable{}, nil, fmt.Errorf("%w: id %d", ErrAccountMovementNotFound, id)
	}
	return s.saveAccountMovement(ctx, id, in)
}

// saveAccountMovement создает (id == 0) или изменяет документ в одной транзакции и читает результат.
func (s *Service) saveAccountMovement(ctx context.Context, id ledger.AccountMovementID,
	in ledger.AccountMovementInput) (ledger.AccountMovementTable, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.AccountMovementTable{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, fmt.Errorf("begin account movement save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if id != 0 {
		var cur ledger.AccountMovementTable
		if cur, err = getAccountMovement(ctx, tx, id); err != nil {
			return ledger.AccountMovementTable{}, nil, err
		}
		if cur.Posted {
			return ledger.AccountMovementTable{}, []ledger.Violation{ledger.AccountMovementPosted(id)}, nil
		}
	}
	if in.DateTime == 0 {
		in.DateTime = FormatDateTime(now())
	}
	vs := ledger.AccountMovementInputViolations(in)
	header, lines, dbVs, err := resolveAccountMovementInput(ctx, tx, in)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	if vs = append(vs, dbVs...); len(vs) > 0 {
		return ledger.AccountMovementTable{}, vs, nil
	}
	if id == 0 {
		id, err = insertAccountMovement(ctx, tx, in, header)
	} else {
		err = updateAccountMovement(ctx, tx, id, in, header)
	}
	if err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	if err = insertAccountMovementLines(ctx, tx, id, header, in, lines); err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	return commitAccountMovement(ctx, tx, id, "save")
}

// resolveAccountMovementInput проверяет по БД счета и контрагентов значений документа: счет шапки и счета строк
// известны, не виртуальные и не торговые, счет строки не равен счету шапки и в его валюте, приход строки - не с
// денежного счета (ledger.AccountMovementMoneyIncomeViolations); контрагенты строк известны. Возвращает счет шапки,
// счета строк (пустой - не задан или с нарушением) и все найденные нарушения.
func resolveAccountMovementInput(ctx context.Context, q queryer, in ledger.AccountMovementInput) (header ledger.InventAccount,
	lines []ledger.InventAccount, vs []ledger.Violation, err error) {
	header, vs, err = checkedDocAccount(ctx, q, ledger.FieldAccountMovementAccount, in.AccountID,
		ledger.AccountMovementAccountUnknown, ledger.AccountMovementAccountInvalid)
	if err != nil {
		return header, nil, nil, err
	}
	known := map[ledger.CounterpartyID]bool{}
	lines = make([]ledger.InventAccount, len(in.Lines))
	for i, l := range in.Lines {
		acc, accVs, aerr := checkedDocAccount(ctx, q, ledger.LineAccountField(i), l.AccountID,
			ledger.AccountMovementAccountUnknown, ledger.AccountMovementAccountInvalid)
		if aerr != nil {
			return header, nil, nil, aerr
		}
		vs = append(vs, accVs...)
		vs = append(vs, ledger.AccountMovementLineAccountViolations(i, header, acc)...)
		if acc.ID != 0 && l.Amount > 0 {
			var money bool
			if err = q.QueryRowContext(ctx, `SELECT `+effectiveMoneyAccount+` FROM ledger_accounts a WHERE a.id = ?`,
				int64(acc.ID)).Scan(&money); err != nil {
				return header, nil, nil, fmt.Errorf("read money flag of account %d: %w", acc.ID, err)
			}
			vs = append(vs, ledger.AccountMovementMoneyIncomeViolations(i, acc.ID, l.Amount, money)...)
		}
		lines[i] = acc
		if l.CounterpartyID == 0 {
			continue
		}
		ok, kerr := knownID(ctx, q, known, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, l.CounterpartyID)
		if kerr != nil {
			return header, nil, nil, kerr
		}
		if !ok {
			vs = append(vs, ledger.AccountMovementCounterpartyUnknown(i, l.CounterpartyID))
		}
	}
	return header, lines, vs, nil
}

// insertAccountMovement вставляет заголовок неразнесенного документа и возвращает его id.
func insertAccountMovement(ctx context.Context, tx *sql.Tx, in ledger.AccountMovementInput,
	header ledger.InventAccount) (ledger.AccountMovementID, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO account_movement_table (date_time, note, account_id, currency_id)
	  VALUES (?, ?, ?, ?)`, in.DateTime, in.Note, int64(header.ID), string(header.Currency.ID))
	if err != nil {
		return 0, fmt.Errorf("insert account movement: %w", err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get account movement id: %w", err)
	}
	return ledger.AccountMovementID(n), nil
}

// updateAccountMovement удаляет строки неразнесенного документа (их вставит insertAccountMovementLines) и записывает
// значения заголовка. Строки удаляются раньше: они ссылаются на валюту заголовка, а она может смениться.
func updateAccountMovement(ctx context.Context, tx *sql.Tx, id ledger.AccountMovementID, in ledger.AccountMovementInput,
	header ledger.InventAccount) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM account_movement_trans WHERE batch_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete lines of account movement %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE account_movement_table SET date_time = ?, note = ?, account_id = ?, currency_id = ?
	  WHERE id = ?`, in.DateTime, in.Note, int64(header.ID), string(header.Currency.ID), int64(id)); err != nil {
		return fmt.Errorf("update account movement %d: %w", id, err)
	}
	return nil
}

// insertAccountMovementLines вставляет строки документа в порядке ввода (line_no с 1) в валюте документа.
func insertAccountMovementLines(ctx context.Context, tx *sql.Tx, id ledger.AccountMovementID, header ledger.InventAccount,
	in ledger.AccountMovementInput, lines []ledger.InventAccount) error {
	for i, l := range in.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO account_movement_trans (batch_id, line_no, account_id, currency_id, amount,
		  counterparty_id, note) VALUES (?, ?, ?, ?, ?, ?, ?)`, int64(id), i+1, nullableID(int64(lines[i].ID)),
			string(header.Currency.ID), int64(l.Amount), nullableID(int64(l.CounterpartyID)), l.Note); err != nil {
			return fmt.Errorf("insert line %d of account movement %d: %w", i, id, err)
		}
	}
	return nil
}

// commitAccountMovement читает документ и фиксирует транзакцию (what - действие для текста ошибки).
func commitAccountMovement(ctx context.Context, tx *sql.Tx, id ledger.AccountMovementID,
	what string) (ledger.AccountMovementTable, []ledger.Violation, error) {
	t, err := getAccountMovement(ctx, tx, id)
	if err != nil {
		return ledger.AccountMovementTable{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.AccountMovementTable{}, nil, fmt.Errorf("commit account movement %s: %w", what, err)
	}
	return t, nil, nil
}

// DeleteAccountMovement удаляет неразнесенный документ вместе со строками. Разнесенный удалить нельзя - нарушение
// error.account_movement_posted (ничего не меняется); неизвестный id - ErrAccountMovementNotFound.
func (s *Service) DeleteAccountMovement(ctx context.Context, id ledger.AccountMovementID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin account movement delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getAccountMovement(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Posted {
		return []ledger.Violation{ledger.AccountMovementPosted(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM account_movement_table WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete account movement %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit account movement delete: %w", err)
	}
	return nil, nil
}
