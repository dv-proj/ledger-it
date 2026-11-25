package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

var (
	// ErrContractNotFound - договора с заданным id нет.
	ErrContractNotFound = errors.New("contract not found")
	// ErrContractBatchNotFound - операции договора с заданным id нет.
	ErrContractBatchNotFound = errors.New("contract operation not found")
	// ErrSalaryAccountNotFound - вида начисления или удержания с заданным id нет.
	ErrSalaryAccountNotFound = errors.New("salary account not found")
)

// dbReader - то, чем читают одну и несколько строк: *sql.DB или *sql.Tx.
type dbReader interface {
	queryer
	rowsQueryer
}

// dbLanguage возвращает язык БД (settings.language), на котором показываются названия перечислений.
func dbLanguage(ctx context.Context, q queryer) (i18n.Lang, error) {
	var lang string
	if err := q.QueryRowContext(ctx, `SELECT language FROM settings WHERE id = 1`).Scan(&lang); err != nil {
		return "", fmt.Errorf("read database language: %w", err)
	}
	return i18n.Lang(lang), nil
}

// nullCounterpartyRef - столбцы краткого описания контрагента (id, полный код, название), полученные LEFT JOIN: у
// незаданного контрагента все три NULL.
type nullCounterpartyRef struct {
	id         sql.NullInt64
	code, name sql.NullString
}

// dest возвращает адреса для Scan в порядке id, полный код, название.
func (n *nullCounterpartyRef) dest() []any { return []any{&n.id, &n.code, &n.name} }

// ref переводит прочитанные столбцы в краткое описание контрагента; пустое - нулевой ID.
func (n nullCounterpartyRef) ref() ledger.CounterpartyRef {
	return ledger.CounterpartyRef{ID: ledger.CounterpartyID(n.id.Int64), FullCode: n.code.String, Name: n.name.String}
}

// ListContractKinds возвращает виды договоров в порядке показа с названиями на языке БД.
func (s *Service) ListContractKinds(ctx context.Context) ([]ledger.ContractKind, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	lang, err := dbLanguage(ctx, db)
	if err != nil {
		return nil, err
	}
	res := make([]ledger.ContractKind, 0, len(ledger.ContractKinds()))
	for _, k := range ledger.ContractKinds() {
		res = append(res, contractKind(lang, k))
	}
	return res, nil
}

// ListContractStates возвращает состояния договоров в порядке показа с названиями на языке БД.
func (s *Service) ListContractStates(ctx context.Context) ([]ledger.ContractState, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	lang, err := dbLanguage(ctx, db)
	if err != nil {
		return nil, err
	}
	res := make([]ledger.ContractState, 0, len(ledger.ContractStates()))
	for _, st := range ledger.ContractStates() {
		res = append(res, contractState(lang, st))
	}
	return res, nil
}

// ListContractOperations возвращает операции договоров вида kind в порядке показа с названиями на языке БД; пустой
// вид - операции всех видов.
func (s *Service) ListContractOperations(ctx context.Context, kind ledger.ContractKindID) ([]ledger.ContractOperation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	lang, err := dbLanguage(ctx, db)
	if err != nil {
		return nil, err
	}
	var res []ledger.ContractOperation
	for _, o := range ledger.ContractOperations() {
		if kind == "" || kind.AllowsOperation(o) {
			res = append(res, contractOperation(lang, o))
		}
	}
	return res, nil
}

// contractKind, contractState и contractOperation возвращают значения перечислений с названиями на языке lang.
func contractKind(lang i18n.Lang, id ledger.ContractKindID) ledger.ContractKind {
	return ledger.ContractKind{ID: id, Label: i18n.T(lang, id.NameKey())}
}

func contractState(lang i18n.Lang, id ledger.ContractStateID) ledger.ContractState {
	return ledger.ContractState{ID: id, Label: i18n.T(lang, id.NameKey())}
}

func contractOperation(lang i18n.Lang, id ledger.ContractOperationID) ledger.ContractOperation {
	return ledger.ContractOperation{ID: id, Label: i18n.T(lang, id.NameKey())}
}

// contractSelect - запрос договоров; порядок столбцов - как в loadContracts.
const contractSelect = `SELECT d.id, cp.id, cp.full_code, cp.name, d.kind_id, d.state_id, c.id, c.symbol, c.name, c.denom,
	        ifnull(d.date_start, 0), ifnull(d.date_end, 0), d.note,
	        EXISTS (SELECT 1 FROM contract_batch b WHERE b.contract_id = d.id)
	FROM contract_table d
	JOIN counterparty cp ON cp.id = d.counterparty_id
	JOIN currency c ON c.id = d.currency_id`

// loadContracts читает договоры по условию where (над contractSelect, таблица d) по убыванию id.
func loadContracts(ctx context.Context, q dbReader, where string, args ...any) ([]ledger.Contract, error) {
	lang, err := dbLanguage(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, contractSelect+` WHERE `+where+` ORDER BY d.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list contracts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Contract
	for rows.Next() {
		var c ledger.Contract
		var kind, state string
		if err = rows.Scan(&c.ID, &c.Counterparty.ID, &c.Counterparty.FullCode, &c.Counterparty.Name, &kind, &state,
			&c.Currency.ID, &c.Currency.Symbol, &c.Currency.Name, &c.Currency.Denom, &c.DateStart, &c.DateEnd, &c.Note,
			&c.HasOperations); err != nil {
			return nil, fmt.Errorf("scan contract: %w", err)
		}
		c.Kind, c.State = contractKind(lang, ledger.ContractKindID(kind)), contractState(lang, ledger.ContractStateID(state))
		res = append(res, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list contracts: %w", err)
	}
	return res, nil
}

// getContract читает договор; неизвестный id - ErrContractNotFound.
func getContract(ctx context.Context, q dbReader, id ledger.ContractID) (ledger.Contract, error) {
	list, err := loadContracts(ctx, q, `d.id = ?`, int64(id))
	if err != nil {
		return ledger.Contract{}, err
	}
	if len(list) != 1 {
		return ledger.Contract{}, fmt.Errorf("%w: id %d", ErrContractNotFound, id)
	}
	return list[0], nil
}

// GetContract возвращает договор; неизвестный id - ErrContractNotFound.
func (s *Service) GetContract(ctx context.Context, id ledger.ContractID) (ledger.Contract, error) {
	db := s.DB()
	if db == nil {
		return ledger.Contract{}, ErrNoDatabase
	}
	return getContract(ctx, db, id)
}

// ListContracts возвращает договоры по фильтру по убыванию id.
func (s *Service) ListContracts(ctx context.Context, f ledger.ContractFilter) ([]ledger.Contract, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	where := `(? = '' OR d.kind_id = ?) AND (? = '' OR d.state_id = ?)
	  AND (? = 0 OR d.counterparty_id IN (SELECT c.id FROM counterparty c JOIN counterparty p ON p.id = ?
	       WHERE c.lft >= p.lft AND c.rgt <= p.rgt))`
	args := []any{string(f.Kind), string(f.Kind), string(f.State), string(f.State), int64(f.Counterparty), int64(f.Counterparty)}
	numCond, numArgs := docNumberCond("d.id", ledger.DocNumberFilter(f.Number))
	return loadContracts(ctx, db, where+` AND `+numCond, append(args, numArgs...)...)
}

// CreateContract добавляет договор в состоянии «Черновик» в одной транзакции. Проверяет обязательные поля, даты и
// существование контрагента, вида и валюты; при нарушениях возвращает их и ничего не сохраняет.
func (s *Service) CreateContract(ctx context.Context, in ledger.ContractInput) (ledger.Contract, []ledger.Violation, error) {
	return s.saveContract(ctx, 0, in)
}

// UpdateContract изменяет договор (правила - как при создании). Состояние меняется только проведением операций
// открытия и закрытия. Если у договора есть операции, вид и валюту менять нельзя -
// нарушение error.contract_has_operations. Неизвестный id - ErrContractNotFound.
func (s *Service) UpdateContract(ctx context.Context, id ledger.ContractID,
	in ledger.ContractInput) (ledger.Contract, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Contract{}, nil, fmt.Errorf("%w: id %d", ErrContractNotFound, id)
	}
	return s.saveContract(ctx, id, in)
}

// saveContract создает (id == 0) или изменяет договор в одной транзакции и читает результат.
func (s *Service) saveContract(ctx context.Context, id ledger.ContractID,
	in ledger.ContractInput) (ledger.Contract, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Contract{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Contract{}, nil, fmt.Errorf("begin contract save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	vs := ledger.ContractInputViolations(in)
	if id != 0 {
		var cur ledger.Contract
		if cur, err = getContract(ctx, tx, id); err != nil {
			return ledger.Contract{}, nil, err
		}
		vs = append(vs, lockedContractViolations(cur, in)...)
	}
	refVs, err := contractRefViolations(ctx, tx, in)
	if err != nil {
		return ledger.Contract{}, nil, err
	}
	if vs = append(vs, refVs...); len(vs) > 0 {
		return ledger.Contract{}, vs, nil
	}
	if id, err = writeContract(ctx, tx, id, in); err != nil {
		return ledger.Contract{}, nil, err
	}
	saved, err := getContract(ctx, tx, id)
	if err != nil {
		return ledger.Contract{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Contract{}, nil, fmt.Errorf("commit contract save: %w", err)
	}
	return saved, nil, nil
}

// lockedContractViolations возвращает нарушения изменения вида и валюты договора cur, у которого есть операции.
func lockedContractViolations(cur ledger.Contract, in ledger.ContractInput) []ledger.Violation {
	if !cur.HasOperations {
		return nil
	}
	var vs []ledger.Violation
	if in.Kind != "" && in.Kind != cur.Kind.ID {
		vs = append(vs, ledger.ContractHasOperations(ledger.FieldContractKind, cur.ID))
	}
	if in.Currency != "" && in.Currency != cur.Currency.ID {
		vs = append(vs, ledger.ContractHasOperations(ledger.FieldContractCurrency, cur.ID))
	}
	return vs
}

// writeContract вставляет договор в состоянии «Черновик» (id == 0) или обновляет его значения; возвращает id договора.
func writeContract(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) (ledger.ContractID, error) {
	if id != 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE contract_table SET counterparty_id = ?, kind_id = ?, currency_id = ?,
		  date_start = ?, date_end = ?, note = ? WHERE id = ?`, int64(in.CounterpartyID), string(in.Kind), string(in.Currency),
			nullableID(in.DateStart), nullableID(in.DateEnd), in.Note, int64(id)); err != nil {
			return 0, fmt.Errorf("update contract %d: %w", id, err)
		}
		return id, nil
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO contract_table (counterparty_id, kind_id, state_id, currency_id,
	  date_start, date_end, note) VALUES (?, ?, 'draft', ?, ?, ?, ?)`, int64(in.CounterpartyID), string(in.Kind),
		string(in.Currency), nullableID(in.DateStart), nullableID(in.DateEnd), in.Note)
	if err != nil {
		return 0, fmt.Errorf("insert contract: %w", err)
	}
	n, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get contract id: %w", err)
	}
	return ledger.ContractID(n), nil
}

// contractRefViolations проверяет по БД существование контрагента, вида и валюты договора (заданных, то есть
// не нулевых).
func contractRefViolations(ctx context.Context, q queryer, in ledger.ContractInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	checks := []struct {
		set       bool
		query     string
		arg       any
		violation ledger.Violation
	}{
		{in.CounterpartyID != 0, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.CounterpartyID),
			ledger.ContractCounterpartyUnknown(in.CounterpartyID)},
		{in.Kind != "", `SELECT EXISTS (SELECT 1 FROM contract_kind WHERE id = ?)`, string(in.Kind),
			ledger.ContractKindUnknown(in.Kind)},
		{in.Currency != "", `SELECT EXISTS (SELECT 1 FROM currency WHERE id = ?)`, string(in.Currency),
			ledger.ContractCurrencyUnknown(in.Currency)},
	}
	for _, c := range checks {
		if !c.set {
			continue
		}
		ok, err := exists(ctx, q, c.query, c.arg)
		if err != nil {
			return nil, err
		}
		if !ok {
			vs = append(vs, c.violation)
		}
	}
	return vs, nil
}

// DeleteContract удаляет договор, по которому нет операций. Если операции есть (открытие, закрытие или выплаты, в том
// числе непроведенные) - нарушение error.contract_has_operations, ничего не меняется; неизвестный id - ErrContractNotFound.
func (s *Service) DeleteContract(ctx context.Context, id ledger.ContractID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin contract delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getContract(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.HasOperations {
		return []ledger.Violation{ledger.ContractHasOperations(ledger.FieldContractID, id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM contract_table WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete contract %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit contract delete: %w", err)
	}
	return nil, nil
}
