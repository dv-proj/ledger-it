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
	var res []ledger.ContractKind
	err := listContractEnum(ctx, db, `SELECT id, label FROM contract_kind ORDER BY sort_order, id`, nil,
		func(id, label string) {
			res = append(res, ledger.ContractKind{ID: ledger.ContractKindID(id), Label: label})
		})
	return res, err
}

// ListContractStates возвращает состояния договоров в порядке показа с названиями на языке БД.
func (s *Service) ListContractStates(ctx context.Context) ([]ledger.ContractState, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	var res []ledger.ContractState
	err := listContractEnum(ctx, db, `SELECT id, label FROM contract_state ORDER BY sort_order, id`, nil,
		func(id, label string) {
			res = append(res, ledger.ContractState{ID: ledger.ContractStateID(id), Label: label})
		})
	return res, err
}

// ListContractRepaymentKinds возвращает виды погашения кредита в порядке показа с названиями на языке БД.
func (s *Service) ListContractRepaymentKinds(ctx context.Context) ([]ledger.ContractRepaymentKind, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	var res []ledger.ContractRepaymentKind
	err := listContractEnum(ctx, db, `SELECT id, label FROM contract_repayment_kind ORDER BY sort_order, id`, nil,
		func(id, label string) {
			res = append(res, ledger.ContractRepaymentKind{ID: ledger.ContractRepaymentKindID(id), Label: label})
		})
	return res, err
}

// ListContractOperations возвращает операции договоров вида kind в порядке показа с названиями на языке БД (по
// contract_kind_operation); пустой вид - операции всех видов.
func (s *Service) ListContractOperations(ctx context.Context, kind ledger.ContractKindID) ([]ledger.ContractOperation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	query := `SELECT id, label FROM contract_operation ORDER BY sort_order, id`
	var args []any
	if kind != "" {
		query = `SELECT o.id, o.label FROM contract_kind_operation ko
			JOIN contract_operation o ON o.id = ko.operation_id
			WHERE ko.kind_id = ? ORDER BY o.sort_order, o.id`
		args = append(args, string(kind))
	}
	var res []ledger.ContractOperation
	err := listContractEnum(ctx, db, query, args,
		func(id, label string) {
			res = append(res, ledger.ContractOperation{ID: ledger.ContractOperationID(id), Label: label})
		})
	return res, err
}

// listContractEnum читает строки перечисления договоров (id, label) запросом query и передает каждую в add.
func listContractEnum(ctx context.Context, q rowsQueryer, query string, args []any, add func(id, label string)) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("list contract enum: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, label string
		if err = rows.Scan(&id, &label); err != nil {
			return fmt.Errorf("scan contract enum: %w", err)
		}
		add(id, label)
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("list contract enum: %w", err)
	}
	return nil
}

// contractSelect - запрос договоров; порядок столбцов - как в loadContracts. Остаток кредита - сумма проведенных строк
// договора по счету кредита с обратным знаком, у возобновляемой линии - остаток счета кредита по всем проведенным
// проводкам главной книги (покупки по карте и т. п.) с обратным знаком. Баланс договора с поставщиком - остаток счета
// баланса по всем проведенным проводкам главной книги (по контрагенту договора, если счет ведется по контрагентам) со
// знаком проводки.
var contractSelect = `SELECT d.id, cp.id, cp.full_code, cp.name, d.kind_id, ck.label, d.state_id, cs.label,
	        c.id, c.symbol, c.name, c.denom,
	        ifnull(d.date_start, 0), ifnull(d.date_end, 0), d.note,
	        EXISTS (SELECT 1 FROM contract_batch b WHERE b.contract_id = d.id),
	        ifnull((SELECT sum(t.amount) FROM contract_deposit dd
	                JOIN contract_batch b ON b.contract_id = dd.contract_id AND b.posted = 1
	                JOIN contract_trans t ON t.batch_id = b.id AND t.account_id = dd.deposit_account_id
	                WHERE dd.contract_id = d.id), 0)
	        - ifnull((SELECT CASE WHEN l.revolving = 1
	                    THEN (SELECT sum(lt.amount) FROM ledger_trans lt
	                          JOIN ledger_batch lb ON lb.id = lt.ledger_batch_id AND lb.posted = 1
	                          WHERE lt.ledger_account_id = l.loan_account_id)
	                    ELSE (SELECT sum(t.amount) FROM contract_batch b
	                          JOIN contract_trans t ON t.batch_id = b.id AND t.account_id = l.loan_account_id
	                          WHERE b.contract_id = l.contract_id AND b.posted = 1) END
	                FROM contract_loan l WHERE l.contract_id = d.id), 0)
	        + ifnull((SELECT (SELECT sum(lt.amount) FROM ledger_trans lt
	                          JOIN ledger_batch lb ON lb.id = lt.ledger_batch_id AND lb.posted = 1
	                          WHERE lt.ledger_account_id = v.balance_account_id
	                            AND (` + effectiveCounterpartyRequired + ` = 0 OR lt.counterparty_id = d.counterparty_id))
	                FROM contract_vendor v JOIN ledger_accounts a ON a.id = v.balance_account_id
	                WHERE v.contract_id = d.id), 0)
	FROM contract_table d
	JOIN counterparty cp ON cp.id = d.counterparty_id
	JOIN contract_kind ck ON ck.id = d.kind_id
	JOIN contract_state cs ON cs.id = d.state_id
	JOIN currency c ON c.id = d.currency_id`

// loadContracts читает договоры по условию where (над contractSelect, таблица d) по убыванию id.
func loadContracts(ctx context.Context, q dbReader, where string, args ...any) ([]ledger.Contract, error) {
	rows, err := q.QueryContext(ctx, contractSelect+` WHERE `+where+` ORDER BY d.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list contracts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Contract
	index := map[ledger.ContractID]int{}
	for rows.Next() {
		var c ledger.Contract
		var kind, state string
		if err = rows.Scan(&c.ID, &c.Counterparty.ID, &c.Counterparty.FullCode, &c.Counterparty.Name, &kind, &c.Kind.Label,
			&state, &c.State.Label,
			&c.Currency.ID, &c.Currency.Symbol, &c.Currency.Name, &c.Currency.Denom, &c.DateStart, &c.DateEnd, &c.Note,
			&c.HasOperations, &c.Balance); err != nil {
			return nil, fmt.Errorf("scan contract: %w", err)
		}
		c.Kind.ID, c.State.ID = ledger.ContractKindID(kind), ledger.ContractStateID(state)
		index[c.ID] = len(res)
		res = append(res, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list contracts: %w", err)
	}
	if len(res) == 0 {
		return res, nil
	}
	if err = loadContractDeposits(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	if err = loadContractWorks(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	if err = loadContractLoans(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	if err = loadContractVendors(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	if err = loadContractRemindRules(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	return res, nil
}

// loadContractDeposits читает параметры вклада договоров contracts (индекс по id - index), выбранных условием where, в
// их поля Deposit.
func loadContractDeposits(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	rows, err := q.QueryContext(ctx, `SELECT dd.contract_id, dd.rate, dd.capitalization,
		a1.id, a1.full_code, a1.name, c1.id, c1.symbol, c1.name, c1.denom,
		a2.id, a2.full_code, a2.name, c2.id, c2.symbol, c2.name, c2.denom,
		a3.id, a3.full_code, a3.name, c3.id, c3.symbol, c3.name, c3.denom
		FROM contract_deposit dd
		JOIN ledger_accounts a1 ON a1.id = dd.deposit_account_id JOIN currency c1 ON c1.id = a1.currency_id
		JOIN ledger_accounts a2 ON a2.id = dd.interest_account_id JOIN currency c2 ON c2.id = a2.currency_id
		JOIN ledger_accounts a3 ON a3.id = dd.payout_account_id JOIN currency c3 ON c3.id = a3.currency_id
		WHERE dd.contract_id IN (SELECT d.id FROM contract_table d WHERE `+where+`)`, args...)
	if err != nil {
		return fmt.Errorf("list contract deposits: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id ledger.ContractID
			d  ledger.ContractDeposit
		)
		dst := []any{&id, &d.Rate, &d.Capitalization}
		for _, a := range []*ledger.InventAccount{&d.DepositAccount, &d.InterestAccount, &d.PayoutAccount} {
			dst = append(dst, &a.ID, &a.FullCode, &a.Name, &a.Currency.ID, &a.Currency.Symbol, &a.Currency.Name, &a.Currency.Denom)
		}
		if err = rows.Scan(dst...); err != nil {
			return fmt.Errorf("scan contract deposit: %w", err)
		}
		i, ok := index[id]
		if !ok {
			return fmt.Errorf("contract deposit refers to unexpected contract %d", id)
		}
		contracts[i].Deposit = &d
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("list contract deposits: %w", err)
	}
	return nil
}

// loadContractWorks читает реквизиты трудовых договоров contracts (индекс по id - index), выбранных условием where, в
// их поля Work.
func loadContractWorks(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	rows, err := q.QueryContext(ctx, `SELECT w.contract_id, ifnull(w.salary, 0),
		a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom
		FROM contract_work w
		LEFT JOIN ledger_accounts a ON a.id = w.income_account_id LEFT JOIN currency c ON c.id = a.currency_id
		WHERE w.contract_id IN (SELECT d.id FROM contract_table d WHERE `+where+`)`, args...)
	if err != nil {
		return fmt.Errorf("list contract works: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id  ledger.ContractID
			w   ledger.ContractWork
			acc inventAccountColumns
		)
		if err = rows.Scan(append([]any{&id, &w.Salary}, acc.dest()...)...); err != nil {
			return fmt.Errorf("scan contract work: %w", err)
		}
		w.IncomeAccount = acc.value()
		i, ok := index[id]
		if !ok {
			return fmt.Errorf("contract work refers to unexpected contract %d", id)
		}
		contracts[i].Work = &w
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("list contract works: %w", err)
	}
	return nil
}

// loadContractLoans читает реквизиты кредитов contracts (индекс по id - index), выбранных условием where, в их поля Loan.
func loadContractLoans(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	err := scanRows(ctx, q, `SELECT l.contract_id, l.rate, l.amount, l.payments_count, l.repayment_kind_id, l.revolving, `+
		accountColsOf("la")+`, `+accountColsOf("ia")+`, `+accountColsOf("pa")+` FROM contract_loan l`+accountJoinOf("la", "l.loan_account_id")+
		accountJoinOf("ia", "l.interest_account_id")+accountJoinOf("pa", "l.payment_account_id")+`
		WHERE l.contract_id IN (SELECT d.id FROM contract_table d WHERE `+where+`)`, args,
		func(scan func(...any) error) error {
			var (
				id         ledger.ContractID
				l          ledger.ContractLoan
				kind       string
				la, ia, pa inventAccountColumns
			)
			dst := []any{&id, &l.Rate, &l.Amount, &l.PaymentsCount, &kind, &l.Revolving}
			for _, c := range []*inventAccountColumns{&la, &ia, &pa} {
				dst = append(dst, c.dest()...)
			}
			if err := scan(dst...); err != nil {
				return err
			}
			l.RepaymentKind = ledger.ContractRepaymentKindID(kind)
			l.LoanAccount, l.InterestAccount, l.PaymentAccount = la.value(), ia.value(), pa.value()
			i, ok := index[id]
			if !ok {
				return fmt.Errorf("contract loan refers to unexpected contract %d", id)
			}
			contracts[i].Loan = &l
			return nil
		})
	if err != nil {
		return fmt.Errorf("list contract loans: %w", err)
	}
	return nil
}

// loadContractRemindRules читает правила напоминаний договоров contracts (индекс по id - index), выбранных условием where,
// в их поля RemindRules по порядку id.
func loadContractRemindRules(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	rows, err := q.QueryContext(ctx, `SELECT r.contract_id, r.id, r.operation_id, r.period_kind, r.day_no
		FROM contract_remind_rule r
		WHERE r.contract_id IN (SELECT d.id FROM contract_table d WHERE `+where+`)
		ORDER BY r.contract_id, r.id`, args...)
	if err != nil {
		return fmt.Errorf("list contract remind rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id     ledger.ContractID
			r      ledger.ContractRemindRule
			op, pk string
		)
		if err = rows.Scan(&id, &r.ID, &op, &pk, &r.DayNo); err != nil {
			return fmt.Errorf("scan contract remind rule: %w", err)
		}
		r.Operation, r.Period = ledger.ContractOperationID(op), ledger.RemindPeriod(pk)
		i, ok := index[id]
		if !ok {
			return fmt.Errorf("contract remind rule %d refers to unexpected contract %d", r.ID, id)
		}
		contracts[i].RemindRules = append(contracts[i].RemindRules, r)
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("list contract remind rules: %w", err)
	}
	return nil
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

// CreateContract добавляет договор в состоянии «Черновик» в одной транзакции. Проверяет договор всеми правилами
// (contractCheckViolations) и делит нарушения на запрещающие и предупреждения (ledger.SplitContractViolations): при
// запрещающих, а также при предупреждениях без подтверждения (confirmWarnings = false) ничего не сохраняет и возвращает
// все нарушения с пустым договором; иначе сохраняет договор и возвращает его вместе с подтвержденными предупреждениями.
// Сохранен ли договор, вызывающий узнает по ненулевому ID.
func (s *Service) CreateContract(ctx context.Context, in ledger.ContractInput,
	confirmWarnings bool) (ledger.Contract, []ledger.Violation, error) {
	return s.saveContract(ctx, 0, in, nil, confirmWarnings)
}

// CreateContractWithDepositStart добавляет договор, как CreateContract; если задан начальный взнос start, в той же
// транзакции создаются и проводятся открытие и пополнение вклада (createDepositStart). Взнос проверяется вместе с
// договором (ledger.ContractDepositStartViolations, счет списания - по БД); открытие запрещают и предупреждения, поэтому
// при них договор со взносом не сохраняется даже с подтверждением. Любое нарушение, в том числе при проведении, откатывает
// все: возвращаются нарушения и пустой договор. Без взноса - то же, что CreateContract.
func (s *Service) CreateContractWithDepositStart(ctx context.Context, in ledger.ContractInput,
	start *ledger.ContractDepositStartInput, confirmWarnings bool) (ledger.Contract, []ledger.Violation, error) {
	return s.saveContract(ctx, 0, in, start, confirmWarnings)
}

// UpdateContract изменяет договор (правила и предупреждения - как при создании). Состояние меняется только проведением
// операций открытия и закрытия. Если у договора есть операции, вид и валюту менять нельзя -
// нарушение error.contract_has_operations. После проведения открытия (договор не в черновике) меняется только
// примечание: изменение остальных полей - нарушение error.contract_terms_locked по полю (условия меняет операция
// «Изменение условий»). Неизвестный id - ErrContractNotFound.
func (s *Service) UpdateContract(ctx context.Context, id ledger.ContractID, in ledger.ContractInput,
	confirmWarnings bool) (ledger.Contract, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Contract{}, nil, fmt.Errorf("%w: id %d", ErrContractNotFound, id)
	}
	return s.saveContract(ctx, id, in, nil, confirmWarnings)
}

// saveContract создает (id == 0) или изменяет договор в одной транзакции и читает результат (см. CreateContract);
// start - начальный взнос нового вклада (nil - нет, см. CreateContractWithDepositStart).
func (s *Service) saveContract(ctx context.Context, id ledger.ContractID, in ledger.ContractInput,
	start *ledger.ContractDepositStartInput, confirmWarnings bool) (ledger.Contract, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Contract{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Contract{}, nil, fmt.Errorf("begin contract save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	var cur ledger.Contract
	if id != 0 {
		if cur, err = getContract(ctx, tx, id); err != nil {
			return ledger.Contract{}, nil, err
		}
		if cur.State.ID != ledger.ContractDraft {
			return commitLockedContract(ctx, tx, cur, in)
		}
	}
	checkVs, err := contractCheckViolations(ctx, tx, id, in)
	if err != nil {
		return ledger.Contract{}, nil, err
	}
	vs := append(lockedContractViolations(cur, in), checkVs...)
	startVs, err := depositStartViolations(ctx, tx, in, start)
	if err != nil {
		return ledger.Contract{}, nil, err
	}
	vs = append(vs, startVs...)
	blocking, warnings := ledger.SplitContractViolations(vs)
	// Открытие вклада проверяет договор и предупреждениями: со взносом они не подтверждаются.
	if len(blocking) > 0 || (len(warnings) > 0 && (!confirmWarnings || start != nil)) {
		return ledger.Contract{}, vs, nil
	}
	if id, err = writeContract(ctx, tx, id, cur, in); err != nil {
		return ledger.Contract{}, nil, err
	}
	if start != nil {
		if startVs, err = createDepositStart(ctx, tx, id, *start); err != nil || len(startVs) > 0 {
			return ledger.Contract{}, startVs, err
		}
	}
	saved, err := getContract(ctx, tx, id)
	if err != nil {
		return ledger.Contract{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Contract{}, nil, fmt.Errorf("commit contract save: %w", err)
	}
	return saved, warnings, nil
}

// contractCheckViolations проверяет значения договора in (self - его id, 0 - новый) всеми правилами сохранения:
// без БД (обязательные поля, даты, реквизиты вида), по БД (контрагент, вид и валюта существуют) и счета реквизитов
// (contractInputAccountViolations). Возвращает и запрещающие нарушения, и предупреждения (ledger.SplitContractViolations);
// проведение открытия и изменения условий не выполняется ни при тех, ни при других.
func contractCheckViolations(ctx context.Context, q queryer, self ledger.ContractID,
	in ledger.ContractInput) ([]ledger.Violation, error) {
	vs := append(append(append(ledger.ContractInputViolations(in), ledger.ContractDepositInputViolations(in)...),
		ledger.ContractWorkInputViolations(in)...), ledger.ContractLoanInputViolations(in)...)
	vs = append(vs, ledger.ContractVendorInputViolations(in)...)
	refVs, err := contractRefViolations(ctx, q, in)
	if err != nil {
		return nil, err
	}
	accVs, err := contractInputAccountViolations(ctx, q, self, in)
	if err != nil {
		return nil, err
	}
	return append(append(vs, refVs...), accVs...), nil
}

// commitLockedContract изменяет договор cur после проведения открытия в транзакции tx: меняется только примечание, иначе
// возвращаются нарушения ledger.LockedTermsViolations (запрещающие). Читает результат и фиксирует транзакцию.
func commitLockedContract(ctx context.Context, tx *sql.Tx, cur ledger.Contract,
	in ledger.ContractInput) (ledger.Contract, []ledger.Violation, error) {
	if vs := ledger.LockedTermsViolations(cur, in); len(vs) > 0 {
		return ledger.Contract{}, vs, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_table SET note = ? WHERE id = ?`, in.Note, int64(cur.ID)); err != nil {
		return ledger.Contract{}, nil, fmt.Errorf("update note of contract %d: %w", cur.ID, err)
	}
	saved, err := getContract(ctx, tx, cur.ID)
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
	// Остаток вклада считается по счету вклада: с операциями его менять нельзя.
	if in.Kind == ledger.ContractKindDeposit && cur.Deposit != nil && in.Deposit != nil &&
		in.Deposit.DepositAccountID != 0 && in.Deposit.DepositAccountID != cur.Deposit.DepositAccount.ID {
		vs = append(vs, ledger.ContractHasOperations(ledger.FieldContractDepositAccount, cur.ID))
	}
	// Остаток долга считается по счету кредита: с операциями его менять нельзя.
	if in.Kind == ledger.ContractKindLoan && cur.Loan != nil && in.Loan != nil &&
		in.Loan.LoanAccountID != 0 && in.Loan.LoanAccountID != cur.Loan.LoanAccount.ID {
		vs = append(vs, ledger.ContractHasOperations(ledger.FieldContractLoanAccount, cur.ID))
	}
	// Баланс договора с поставщиком считается по счету баланса: с операциями его менять нельзя.
	if in.Kind == ledger.ContractKindVendor && cur.Vendor != nil && in.Vendor != nil &&
		in.Vendor.BalanceAccountID != 0 && in.Vendor.BalanceAccountID != cur.Vendor.BalanceAccount.ID {
		vs = append(vs, ledger.ContractHasOperations(ledger.FieldContractVendorBalanceAccount, cur.ID))
	}
	return vs
}

// writeContract вставляет договор в состоянии «Черновик» (id == 0) или обновляет его значения (cur - договор до
// изменения); возвращает id договора. Параметры вклада записываются заново: старая строка удаляется до изменения
// договора (ее составные ключи ссылаются на его вид и валюту). При смене вида правила напоминаний удаляются: они
// относятся к операциям прежнего вида.
func writeContract(ctx context.Context, tx *sql.Tx, id ledger.ContractID, cur ledger.Contract,
	in ledger.ContractInput) (ledger.ContractID, error) {
	if id != 0 {
		return id, rewriteContract(ctx, tx, id, cur, in)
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
	return ledger.ContractID(n), writeContractDetails(ctx, tx, ledger.ContractID(n), in)
}

// rewriteContract обновляет значения договора id (cur - до изменения) и заново записывает параметры вклада, реквизиты
// трудового договора и кредита (см. writeContract).
func rewriteContract(ctx context.Context, tx *sql.Tx, id ledger.ContractID, cur ledger.Contract, in ledger.ContractInput) error {
	for _, q := range []string{`DELETE FROM contract_deposit WHERE contract_id = ?`, `DELETE FROM contract_work WHERE contract_id = ?`,
		`DELETE FROM contract_loan WHERE contract_id = ?`, `DELETE FROM contract_vendor WHERE contract_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, int64(id)); err != nil {
			return fmt.Errorf("delete terms of contract %d: %w", id, err)
		}
	}
	if cur.Kind.ID != in.Kind {
		if _, err := tx.ExecContext(ctx, `DELETE FROM contract_remind_rule WHERE contract_id = ?`, int64(id)); err != nil {
			return fmt.Errorf("delete remind rules of contract %d: %w", id, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_table SET counterparty_id = ?, kind_id = ?, currency_id = ?,
	  date_start = ?, date_end = ?, note = ? WHERE id = ?`, int64(in.CounterpartyID), string(in.Kind), string(in.Currency),
		nullableID(in.DateStart), nullableID(in.DateEnd), in.Note, int64(id)); err != nil {
		return fmt.Errorf("update contract %d: %w", id, err)
	}
	return writeContractDetails(ctx, tx, id, in)
}

// writeContractDetails вставляет строку своего вида договора id: параметры вклада (contract_deposit), реквизиты
// трудового договора (contract_work; строка есть всегда, не заданные реквизиты - пустые), кредита (contract_loan) или
// договора с поставщиком (contract_vendor и шаблон поставки).
func writeContractDetails(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) error {
	if v := in.Vendor; in.Kind == ledger.ContractKindVendor && v != nil {
		return writeContractVendor(ctx, tx, id, in.Currency, *v)
	}
	if l := in.Loan; in.Kind == ledger.ContractKindLoan && l != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contract_loan (contract_id, kind_id, currency_id, rate, amount, payments_count,
		  repayment_kind_id, loan_account_id, interest_account_id, payment_account_id, revolving)
		  VALUES (?, 'loan', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			int64(id), string(in.Currency), l.Rate, int64(l.Amount), l.PaymentsCount, string(l.RepaymentKind), int64(l.LoanAccountID),
			int64(l.InterestAccountID), int64(l.PaymentAccountID), l.Revolving); err != nil {
			return fmt.Errorf("insert loan of contract %d: %w", id, err)
		}
		return nil
	}
	if in.Kind == ledger.ContractKindWork {
		var w ledger.ContractWorkInput
		if in.Work != nil {
			w = *in.Work
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO contract_work (contract_id, kind_id, currency_id, salary, income_account_id)
		  VALUES (?, 'work', ?, ?, ?)`, int64(id), string(in.Currency), nullableID(int64(w.Salary)),
			nullableID(int64(w.IncomeAccountID))); err != nil {
			return fmt.Errorf("insert work terms of contract %d: %w", id, err)
		}
		return nil
	}
	if in.Kind != ledger.ContractKindDeposit || in.Deposit == nil {
		return nil
	}
	d := in.Deposit
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_deposit (contract_id, kind_id, currency_id, rate, capitalization,
	  deposit_account_id, interest_account_id, payout_account_id) VALUES (?, 'deposit', ?, ?, ?, ?, ?, ?)`, int64(id),
		string(in.Currency), d.Rate, d.Capitalization, int64(d.DepositAccountID), int64(d.InterestAccountID),
		int64(d.PayoutAccountID)); err != nil {
		return fmt.Errorf("insert deposit of contract %d: %w", id, err)
	}
	return nil
}

// contractInputAccountViolations проверяет по БД счета параметров вклада, счет доходов трудового договора и счета
// кредита (заданные) договора self (0 - новый): счет существует, не виртуальный и не торговый и в валюте договора (если
// она задана); счет кредита - из раздела «Обязательства» и не совпадает с двумя другими счетами кредита; счет кредита
// возобновляемой линии выделенный, а счет вклада не счет кредита возобновляемой линии.
func contractInputAccountViolations(ctx context.Context, q queryer, self ledger.ContractID,
	in ledger.ContractInput) ([]ledger.Violation, error) {
	if in.Kind == ledger.ContractKindLoan && in.Loan != nil {
		return loanInputAccountViolations(ctx, q, self, in.Currency, *in.Loan)
	}
	if in.Kind == ledger.ContractKindVendor && in.Vendor != nil {
		return vendorInputViolations(ctx, q, in.Currency, *in.Vendor)
	}
	var accounts []termsAccount
	switch {
	case in.Kind == ledger.ContractKindDeposit && in.Deposit != nil:
		accounts = []termsAccount{{in.Deposit.DepositAccountID, ledger.FieldContractDepositAccount, ledger.ContractDepositAccountUnknown},
			{in.Deposit.InterestAccountID, ledger.FieldContractInterestAccount, ledger.ContractDepositAccountUnknown},
			{in.Deposit.PayoutAccountID, ledger.FieldContractPayoutAccount, ledger.ContractDepositAccountUnknown}}
	case in.Kind == ledger.ContractKindWork && in.Work != nil:
		accounts = []termsAccount{{in.Work.IncomeAccountID, ledger.FieldContractWorkIncomeAccount, ledger.ContractAccountUnknown}}
	}
	_, vs, err := checkedTermsAccounts(ctx, q, in.Currency, accounts)
	if err != nil || in.Kind != ledger.ContractKindDeposit || in.Deposit == nil {
		return vs, err
	}
	dedVs, err := dedicatedAccountViolations(ctx, q, self, ledger.FieldContractDepositAccount, in.Deposit.DepositAccountID, false)
	return append(vs, dedVs...), err
}

// termsAccount - заданный счет условий договора: id (0 - не задан), путь поля и нарушение "счета нет в БД".
type termsAccount struct {
	id      ledger.AccountID
	field   string
	unknown func(field string, id ledger.AccountID) ledger.Violation
}

// checkedTermsAccounts читает заданные счета условий договора в валюте currency (пусто - валюта не проверяется) в
// порядке accounts и возвращает их вместе с нарушениями: счета нет, он виртуальный или торговый либо в другой валюте.
// У не заданного, неизвестного, виртуального или торгового счета значение пустое; счет в другой валюте возвращается.
func checkedTermsAccounts(ctx context.Context, q queryer, currency ledger.CurrencyID,
	accounts []termsAccount) ([]ledger.InventAccount, []ledger.Violation, error) {
	res := make([]ledger.InventAccount, len(accounts))
	var vs []ledger.Violation
	for i, a := range accounts {
		acc, accVs, err := checkedDocAccount(ctx, q, a.field, a.id, a.unknown, ledger.ContractAccountInvalid)
		if err != nil {
			return nil, nil, err
		}
		vs = append(vs, accVs...)
		if acc.ID != 0 && currency != "" && acc.Currency.ID != currency {
			vs = append(vs, ledger.ContractAccountCurrencyMismatch(a.field, acc.Currency.ID, currency))
		}
		res[i] = acc
	}
	return res, vs, nil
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
