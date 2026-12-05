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

// contractSelect возвращает запрос договоров; порядок столбцов - как в loadContracts. Остаток договора - сумма
// слагаемых видов (contractKindStore.balanceSQL). Функция, а не переменная - см. contractKindStores.
func contractSelect() string {
	return `SELECT d.id, ` + analyticSetRefCols("d.analytic_set_id") + `, d.kind_id, ck.label, d.state_id, cs.label,
	        c.id, c.symbol, c.name, c.denom,
	        ifnull(d.date_start, 0), ifnull(d.date_end, 0), d.note,
	        EXISTS (SELECT 1 FROM contract_batch b WHERE b.contract_id = d.id),
	        EXISTS (SELECT 1 FROM contract_batch b WHERE b.contract_id = d.id AND b.posted = 1 AND b.ledger_batch_id IS NOT NULL),
	        ` + contractBalanceSQL() + `
	FROM contract_table d
	JOIN contract_kind ck ON ck.id = d.kind_id
	JOIN contract_state cs ON cs.id = d.state_id
	JOIN currency c ON c.id = d.currency_id`
}

// loadContracts читает договоры по условию where (над contractSelect, таблица d) по убыванию id.
func loadContracts(ctx context.Context, q dbReader, where string, args ...any) ([]ledger.Contract, error) {
	rows, err := q.QueryContext(ctx, contractSelect()+` WHERE `+where+` ORDER BY d.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list contracts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Contract
	index := map[ledger.ContractID]int{}
	for rows.Next() {
		var c ledger.Contract
		var kind, state string
		var set nullAnalyticSetRef
		dst := append([]any{&c.ID}, set.dest()...)
		if err = rows.Scan(append(dst, &kind, &c.Kind.Label, &state, &c.State.Label,
			&c.Currency.ID, &c.Currency.Symbol, &c.Currency.Name, &c.Currency.Denom, &c.DateStart, &c.DateEnd, &c.Note,
			&c.HasOperations, &c.HasPostedLedgerOperations, &c.Balance)...); err != nil {
			return nil, fmt.Errorf("scan contract: %w", err)
		}
		c.AnalyticSet = set.ref()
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
	for _, k := range contractKindStores() {
		if err = k.load(ctx, q, res, index, where, args); err != nil {
			return nil, err
		}
	}
	if err = loadContractRemindRules(ctx, q, res, index, where, args); err != nil {
		return nil, err
	}
	return res, nil
}

// loadContractRemindRules читает правила напоминаний договоров contracts (индекс по id - index), выбранных условием where,
// в их поля RemindRules по порядку id.
func loadContractRemindRules(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	rows, err := q.QueryContext(ctx, `SELECT r.contract_id, r.id, r.operation_id, r.period_kind, r.day_no, r.notify_days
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
			notify sql.NullInt64
		)
		if err = rows.Scan(&id, &r.ID, &op, &pk, &r.DayNo, &notify); err != nil {
			return fmt.Errorf("scan contract remind rule: %w", err)
		}
		r.Operation, r.Period = ledger.ContractOperationID(op), ledger.RemindPeriod(pk)
		if notify.Valid {
			n := int(notify.Int64)
			r.NotifyDays = &n
		}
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
	list, err := loadContracts(ctx, q, `d.id = +?`, int64(id))
	if err != nil {
		return ledger.Contract{}, err
	}
	if len(list) != 1 {
		return ledger.Contract{}, fmt.Errorf("%w: id %d", ErrContractNotFound, id)
	}
	return list[0], nil
}

// GetContract возвращает договор с датой уведомления (ledger.Contract.NotifyDate); неизвестный id - ErrContractNotFound.
func (s *Service) GetContract(ctx context.Context, id ledger.ContractID) (ledger.Contract, error) {
	db := s.DB()
	if db == nil {
		return ledger.Contract{}, ErrNoDatabase
	}
	c, err := getContract(ctx, db, id)
	if err != nil {
		return ledger.Contract{}, err
	}
	list := []ledger.Contract{c}
	if err = fillContractNotify(ctx, db, list, `d.id = +?`, int64(id)); err != nil {
		return ledger.Contract{}, err
	}
	return list[0], nil
}

// ListContracts возвращает договоры по фильтру по убыванию id с датами уведомления (ledger.Contract.NotifyDate).
func (s *Service) ListContracts(ctx context.Context, f ledger.ContractFilter) ([]ledger.Contract, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	where := `(+? = '' OR d.kind_id = +?) AND (+? = '' OR d.state_id = +?)
	  AND (+? = 0 OR d.analytic_set_id IS NOT NULL AND ` + analyticSetCoversCond("d.analytic_set_id") + `)`
	args := []any{string(f.Kind), string(f.Kind), string(f.State), string(f.State), int64(f.AnalyticSet), int64(f.AnalyticSet),
		int64(f.AnalyticSet)}
	numCond, numArgs := docNumberCond("d.id", ledger.DocNumberFilter(f.Number))
	where, args = where+` AND `+numCond, append(args, numArgs...)
	list, err := loadContracts(ctx, db, where, args...)
	if err != nil {
		return nil, err
	}
	if err = fillContractNotify(ctx, db, list, where, args...); err != nil {
		return nil, err
	}
	return list, nil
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
	// Предупреждения не мешают фиксации: они возвращаются вместе с сохраненным договором.
	var warnings []ledger.Violation
	saved, vs, err := inTx(ctx, s, "contract save", func(tx *sql.Tx) (ledger.Contract, []ledger.Violation, error) {
		c, w, txVs, txErr := saveContractTx(ctx, tx, id, in, start, confirmWarnings)
		warnings = w
		return c, txVs, txErr
	})
	if err != nil || len(vs) > 0 {
		return ledger.Contract{}, vs, err
	}
	list := []ledger.Contract{saved}
	if err = fillContractNotify(ctx, s.DB(), list, `d.id = +?`, int64(saved.ID)); err != nil {
		return ledger.Contract{}, nil, err
	}
	return list[0], warnings, nil
}

// saveContractTx - saveContract в транзакции tx: возвращает сохраненный договор и подтвержденные предупреждения либо
// нарушения (тогда ничего не записано); транзакцию фиксирует вызывающий.
func saveContractTx(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput,
	start *ledger.ContractDepositStartInput, confirmWarnings bool) (ledger.Contract, []ledger.Violation, []ledger.Violation, error) {
	var err error
	var cur ledger.Contract
	if id != 0 {
		if cur, err = getContract(ctx, tx, id); err != nil {
			return ledger.Contract{}, nil, nil, err
		}
		if cur.State.ID != ledger.ContractDraft {
			return saveLockedContract(ctx, tx, cur, in, confirmWarnings)
		}
	}
	checkVs, err := contractCheckViolations(ctx, tx, id, in)
	if err != nil {
		return ledger.Contract{}, nil, nil, err
	}
	vs := append(ledger.ContractLockedFieldViolations(cur, in), checkVs...)
	startVs, err := depositStartViolations(ctx, tx, in, start)
	if err != nil {
		return ledger.Contract{}, nil, nil, err
	}
	vs = append(vs, startVs...)
	blocking, warnings := ledger.SplitContractViolations(vs)
	// Открытие вклада проверяет договор и предупреждениями: со взносом они не подтверждаются.
	if len(blocking) > 0 || (len(warnings) > 0 && (!confirmWarnings || start != nil)) {
		return ledger.Contract{}, nil, vs, nil
	}
	if draftVs, derr := moveDraftsToVendorBalance(ctx, tx, cur, in); derr != nil || len(draftVs) > 0 {
		return ledger.Contract{}, nil, draftVs, derr
	}
	if id, err = writeContract(ctx, tx, id, cur, in); err != nil {
		return ledger.Contract{}, nil, nil, err
	}
	if start != nil {
		if startVs, err = createDepositStart(ctx, tx, id, *start); err != nil || len(startVs) > 0 {
			return ledger.Contract{}, nil, startVs, err
		}
	}
	saved, err := getContract(ctx, tx, id)
	return saved, warnings, nil, err
}

// contractCheckViolations проверяет значения договора in (self - его id, 0 - новый) всеми правилами сохранения:
// без БД (обязательные поля, даты, реквизиты вида), по БД (набор аналитик, вид и валюта существуют) и счета реквизитов
// (contractInputAccountViolations). Возвращает и запрещающие нарушения, и предупреждения (ledger.SplitContractViolations);
// проведение открытия и изменения условий не выполняется ни при тех, ни при других.
func contractCheckViolations(ctx context.Context, q queryer, self ledger.ContractID,
	in ledger.ContractInput) ([]ledger.Violation, error) {
	vs := append(ledger.ContractInputViolations(in), ledger.ContractKindInputViolations(in)...)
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

// saveLockedContract изменяет договор cur после проведения открытия в транзакции tx: меняются только примечание и,
// пока он не заблокирован (ledger.Contract.VendorBalanceAccountLocked), счет баланса договора с поставщиком, иначе
// возвращаются нарушения ledger.LockedTermsViolations (запрещающие). Читает результат и подтвержденные предупреждения;
// транзакцию фиксирует вызывающий.
func saveLockedContract(ctx context.Context, tx *sql.Tx, cur ledger.Contract, in ledger.ContractInput,
	confirmWarnings bool) (ledger.Contract, []ledger.Violation, []ledger.Violation, error) {
	if vs := ledger.LockedTermsViolations(cur, in); len(vs) > 0 {
		return ledger.Contract{}, nil, vs, nil
	}
	var warnings []ledger.Violation
	if vendorBalanceChanged(cur, in) {
		vs, err := changeVendorBalanceAccount(ctx, tx, cur, in.Vendor.BalanceAccountID)
		if err != nil {
			return ledger.Contract{}, nil, nil, err
		}
		blocking, warns := ledger.SplitContractViolations(vs)
		if len(blocking) > 0 || (len(warns) > 0 && !confirmWarnings) {
			// Транзакция с нарушениями откатывается вызывающим.
			return ledger.Contract{}, nil, vs, nil
		}
		warnings = warns
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_table SET note = ? WHERE id = ?`, in.Note, int64(cur.ID)); err != nil {
		return ledger.Contract{}, nil, nil, fmt.Errorf("update note of contract %d: %w", cur.ID, err)
	}
	saved, err := getContract(ctx, tx, cur.ID)
	return saved, warnings, nil, err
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
	res, err := tx.ExecContext(ctx, `INSERT INTO contract_table (analytic_set_id, kind_id, state_id, currency_id,
	  date_start, date_end, note) VALUES (?, ?, 'draft', ?, ?, ?, ?)`, int64(in.AnalyticSetID), string(in.Kind),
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
	for _, k := range contractKindStores() {
		if _, err := tx.ExecContext(ctx, k.deleteSQL, int64(id)); err != nil {
			return fmt.Errorf("delete terms of contract %d: %w", id, err)
		}
	}
	if cur.Kind.ID != in.Kind {
		if _, err := tx.ExecContext(ctx, `DELETE FROM contract_remind_rule WHERE contract_id = ?`, int64(id)); err != nil {
			return fmt.Errorf("delete remind rules of contract %d: %w", id, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_table SET analytic_set_id = ?, kind_id = ?, currency_id = ?,
	  date_start = ?, date_end = ?, note = ? WHERE id = ?`, int64(in.AnalyticSetID), string(in.Kind), string(in.Currency),
		nullableID(in.DateStart), nullableID(in.DateEnd), in.Note, int64(id)); err != nil {
		return fmt.Errorf("update contract %d: %w", id, err)
	}
	return writeContractDetails(ctx, tx, id, in)
}

// writeContractDetails вставляет строку своего вида договора id (contractKindStore.write): параметры вклада
// (contract_deposit), реквизиты трудового договора (contract_work; строка есть всегда, не заданные реквизиты - пустые),
// кредита (contract_loan) или договора с поставщиком (contract_vendor и шаблон поставки).
func writeContractDetails(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) error {
	if k, ok := contractKindStoreOf(in.Kind); ok {
		return k.write(ctx, tx, id, in)
	}
	return nil
}

// contractInputAccountViolations проверяет по БД реквизиты вида договора self (0 - новый; contractKindStore.inputViolations):
// заданные счета параметров вклада, счет доходов трудового договора и счета кредита существуют, не виртуальные и не
// торговые и в валюте договора (если она задана); счет кредита - из раздела «Обязательства» и не совпадает с двумя
// другими счетами кредита; счет кредита возобновляемой линии выделенный, а счет вклада не счет кредита возобновляемой
// линии; у договора с поставщиком - счета, склад и шаблон.
func contractInputAccountViolations(ctx context.Context, q queryer, self ledger.ContractID,
	in ledger.ContractInput) ([]ledger.Violation, error) {
	if k, ok := contractKindStoreOf(in.Kind); ok {
		return k.inputViolations(ctx, q, self, in)
	}
	return nil, nil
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

// contractRefViolations проверяет по БД существование набора аналитик, вида и валюты договора (заданных, то есть
// не нулевых).
func contractRefViolations(ctx context.Context, q queryer, in ledger.ContractInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	checks := []struct {
		set       bool
		query     string
		arg       any
		violation ledger.Violation
	}{
		{in.AnalyticSetID != 0, `SELECT EXISTS (SELECT 1 FROM analytic_set WHERE id = ?)`, int64(in.AnalyticSetID),
			ledger.ContractAnalyticSetUnknown(in.AnalyticSetID)},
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
	return inTxVs(ctx, s, "contract delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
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
		return nil, nil
	})
}
