package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// PostContractBatch проводит операцию договора в одной транзакции; поведение зависит от операции. Для всех операций
// дата-время должна лежать в границах действия договора (error.contract_date_out_of_range; у закрытия - только нижняя).
//
// Операция вклада (пополнение, снятие, проценты) разносится: договор открыт, остаток вклада (сумма проведенных строк по
// счету вклада) после проведения не отрицателен (error.contract_deposit_balance_negative); операция главной книги типа из
// contract_kind_operation получает проводки по строкам операции (контрагент - в проводках по счетам, которые ведутся по
// контрагентам).
//
// Выплата разносится: проверяется ее полнота (ledger.ContractPayoutPostViolations: договор открыт, есть строки,
// начисление и счет выплаты, нетто больше нуля), создается операция главной книги типа contract (дата и примечание
// выплаты) с проводками ledger.ContractPayoutLines - по строке на каждую строку выплаты и одной дебетовой на счет
// выплаты на сумму нетто, с контрагентом (сохраненным в строке; у счета выплаты - договора) в проводках по счетам,
// которые ведутся по контрагентам, - она проводится штатным
// путем (postBatchTx), и проставляется contract_batch.ledger_batch_id вместе с posted. При любом нарушении
// возвращаются все найденные нарушения и ничего не создается; у нарушений проводок в Params["contract_field"]
// указано поле выплаты, которое нужно исправить.
//
// Прочий платеж разносится как операция вклада (Дт счет расхода / Кт счет оплаты), остаток вклада и долг не меняет.
//
// Получение кредита и платеж разносятся как операция вклада: у получения сумма проведенных получений вместе с ним не
// больше суммы кредита (error.contract_loan_amount_exceeded), у платежа тело не больше остатка долга
// (error.contract_loan_body_exceeds_debt).
//
// Поставка по договору с поставщиком разносится: договор открыт, есть строка с суммой больше нуля, при оплате выбран
// счет оплаты, при товаре - склад со счетом в валюте договора; проводки - оплата (Дт счет баланса / Кт счет оплаты),
// товар (Дт счет склада / Кт счет баланса с приходом на склад; «сразу в расход» - еще списание на счет издержек), услуга
// (Дт счет издержек / Кт счет баланса). Платеж поставщику и возврат средств разносятся как операция вклада. Закрытие
// договора с поставщиком требует нулевого баланса (error.contract_vendor_balance_not_zero).
//
// Изменение условий (без проводок): договор открыт, операция позже последнего проведенного изменения условий
// (error.contract_amend_before_last), хотя бы одно новое значение отличается от текущего (error.contract_amend_no_changes),
// новые значения проходят проверки диалога договора, а договор с новыми условиями - все правила сохранения договора
// (и предупреждения); условия договора заменяются новыми, прежние запоминаются в операции.
//
// Открытие переводит договор из состояния «Черновик» в «Открыт» (иначе нарушение error.contract_not_draft); договор
// проверяется всеми правилами сохранения, и предупреждения (несогласованный черновик) тоже запрещают открытие. Закрытие -
// из «Открыт» в «Закрыт» (иначе error.contract_not_open); у вклада закрытие требует нулевого остатка
// (error.contract_deposit_balance_not_zero), у кредита - нулевого долга (error.contract_loan_debt_not_zero), а открытие
// кредита - ровно одного правила периодичности платежа (error.contract_remind_terms_rule_count); проводок главной книги
// нет, проставляется только posted.
//
// Операция уже проведена - нарушение error.contract_already_posted; неизвестный id - ErrContractBatchNotFound.
func (s *Service) PostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.changeContractBatchPosting(ctx, id, true)
}

// UnpostContractBatch отменяет проведение операции договора в одной транзакции; поведение зависит от операции.
//
// У операции вклада и кредита и у прочего платежа отмена запрещена, пока договор «Закрыт» (error.contract_closed), и не
// должна делать остаток вклада или долг отрицательным (error.contract_deposit_balance_negative,
// error.contract_loan_debt_negative - отмена получения после платежей).
//
// У выплаты снимается проведение операции главной книги штатным путем (unpostBatchTx), сбрасываются
// contract_batch.ledger_batch_id и posted (до удаления: проведенную выплату удалять и менять нельзя) и удаляется
// операция главной книги вместе с проводками. Состояние договора не меняется, отмена разрешена всегда.
//
// У изменения условий отменить можно только последнее проведенное (error.contract_amend_not_last) и не у закрытого
// договора (error.contract_closed); условия договора возвращаются из прежних значений операции.
//
// Отмена закрытия возвращает договор из «Закрыт» в «Открыт» (иначе нарушение error.contract_not_closed). Отмена открытия
// возвращает его из «Открыт» в «Черновик», если нет других проведенных операций (иначе error.contract_has_posted_operations); у
// закрытого договора она запрещена - error.contract_closed (сначала отменить закрытие).
//
// Операция не проведена - нарушение error.contract_not_posted; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UnpostContractBatch(ctx context.Context, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.changeContractBatchPosting(ctx, id, false)
}

// changeContractBatchPosting проводит (post) или отменяет проведение операции id в одной транзакции.
func (s *Service) changeContractBatchPosting(ctx context.Context, id ledger.ContractBatchID,
	post bool) (ledger.ContractBatch, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.ContractBatch{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("begin contract operation posting: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	vs, err := changeContractBatchPostingTx(ctx, tx, id, post)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	return commitContractBatch(ctx, tx, id)
}

// changeContractBatchPostingTx проводит (post) или отменяет проведение операции id в транзакции tx (см.
// PostContractBatch и UnpostContractBatch); транзакцию фиксирует вызывающий. Возвращает нарушения.
func changeContractBatchPostingTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, post bool) ([]ledger.Violation, error) {
	cur, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case post && cur.Posted:
		return []ledger.Violation{ledger.ContractAlreadyPosted(id)}, nil
	case !post && !cur.Posted:
		return []ledger.Violation{ledger.ContractNotPosted(id)}, nil
	}
	// Запрет изменений закрытого периода - для всех операций, в том числе без проводок (открытие, закрытие, изменение
	// условий); у операций с проводками его повторяет postBatchTx / unpostBatchTx.
	if vs, lerr := periodLockViolations(ctx, tx, cur.DateTime); lerr != nil || len(vs) > 0 {
		return vs, lerr
	}
	contract, err := getContract(ctx, tx, cur.ContractID)
	if err != nil {
		return nil, err
	}
	if post {
		if vs := ledger.ContractDateRangeViolations(contract, cur.Operation.ID, cur.DateTime, userLocation); len(vs) > 0 {
			return vs, nil
		}
	}
	var vs []ledger.Violation
	switch {
	case cur.Operation.ID.IsStateOperation():
		vs, err = changeStateOperationPosting(ctx, tx, cur, contract, post)
	case cur.Operation.ID == ledger.ContractOpAmend:
		vs, err = changeAmendPosting(ctx, tx, cur, contract, post)
	case post && cur.Operation.ID == ledger.ContractOpDelivery:
		vs, err = postVendorDelivery(ctx, tx, cur, contract)
	case post && cur.Operation.ID.HasAmount():
		vs, err = postAmountOperation(ctx, tx, cur, contract)
	case post:
		vs, err = postPayout(ctx, tx, cur, contract)
	case cur.Operation.ID.HasAmount():
		if vs = amountUnpostViolations(cur, contract); len(vs) == 0 {
			vs, err = unpostContractLedger(ctx, tx, cur)
		}
	default:
		vs, err = unpostContractLedger(ctx, tx, cur)
	}
	return vs, err
}

// postPayout разносит выплату cur договора contract в транзакции tx (см. PostContractBatch); возвращает нарушения.
func postPayout(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract) ([]ledger.Violation, error) {
	net, vs := ledger.ContractPayoutPostViolations(contract, cur)
	if len(vs) > 0 {
		return vs, nil
	}
	vs, err := postContractLedger(ctx, tx, cur, contract, func(required map[ledger.AccountID]bool) []ledger.BatchLineInput {
		return ledger.ContractPayoutLines(contract, cur, net, required)
	})
	return markContractFields(vs, cur), err
}

// postContractLedger разносит операцию cur договора contract со строками в главную книгу: создает и проводит операцию
// главной книги с проводками lines(required) и проставляет ledger_batch_id вместе с posted. Тип операции главной книги
// берется из связи вида договора и операции (contract_kind_operation); required - действующий признак "вести по
// контрагентам" счетов операции (и счетов extra, которых нет в строках операции). Возвращает нарушения проведения.
func postContractLedger(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract,
	lines func(required map[ledger.AccountID]bool) []ledger.BatchLineInput, extra ...ledger.AccountID) (vs []ledger.Violation, err error) {
	// Операция главной книги берется из связи вида договора и операции (contract_kind_operation).
	var ledgerOp sql.NullString
	if err = tx.QueryRowContext(ctx, `SELECT ledger_operation_id FROM contract_kind_operation
		WHERE kind_id = ? AND operation_id = ?`, string(contract.Kind.ID), string(cur.Operation.ID)).Scan(&ledgerOp); err != nil {
		return nil, fmt.Errorf("read ledger operation of contract operation %d: %w", cur.ID, err)
	}
	if !ledgerOp.Valid || ledgerOp.String == "" {
		return []ledger.Violation{ledger.ContractNoLedgerOperation(cur.ID)}, nil
	}
	required, err := contractCounterpartyRequired(ctx, tx, cur, extra...)
	if err != nil {
		return nil, err
	}
	err = withAutoBypass(ctx, tx, func() error {
		in := ledger.BatchInput{DateTime: cur.DateTime, Notes: ledger.AutoBatchNotes(int64(cur.ID), cur.Note),
			OperationID: ledger.OperationID(ledgerOp.String), Lines: lines(required)}
		batch, werr := writeBatch(ctx, tx, in, in.StoredLines())
		if werr != nil {
			return werr
		}
		if vs, werr = postBatchTx(ctx, tx, batch); werr != nil || len(vs) > 0 {
			return werr
		}
		if _, werr = tx.ExecContext(ctx, `UPDATE contract_batch SET ledger_batch_id = ?, posted = 1 WHERE id = ?`,
			int64(batch), int64(cur.ID)); werr != nil {
			return fmt.Errorf("link contract payout %d to batch %d: %w", cur.ID, batch, werr)
		}
		return nil
	})
	return vs, err
}

// contractCounterpartyRequired возвращает действующий признак "вести по контрагентам" счетов выплаты b: счетов ее строк,
// счета выплаты и счетов extra (нулевые пропускаются). Только по таким счетам в проводку ставится контрагент
// (ledger.ContractPayoutLines).
func contractCounterpartyRequired(ctx context.Context, q queryer, b ledger.ContractBatch,
	extra ...ledger.AccountID) (map[ledger.AccountID]bool, error) {
	ids := make([]ledger.AccountID, 0, len(b.Lines)+1+len(extra))
	for _, l := range b.Lines {
		ids = append(ids, l.Account.ID)
	}
	ids = append(append(ids, b.Account.ID), extra...)
	required := make(map[ledger.AccountID]bool, len(ids))
	for _, id := range ids {
		if _, known := required[id]; known || id == 0 {
			continue
		}
		var req bool
		if err := q.QueryRowContext(ctx, `SELECT `+effectiveCounterpartyRequired+` FROM ledger_accounts a WHERE a.id = ?`,
			int64(id)).Scan(&req); err != nil {
			return nil, fmt.Errorf("read counterparty requirement of account %d: %w", id, err)
		}
		required[id] = req
	}
	return required, nil
}

// unpostContractLedger отменяет разноску операции cur со строками (выплаты или вклада) в транзакции tx (см.
// UnpostContractBatch); возвращает нарушения отмены проведения операции главной книги.
func unpostContractLedger(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch) (vs []ledger.Violation, err error) {
	err = withAutoBypass(ctx, tx, func() error {
		var uerr error
		if vs, uerr = unpostBatchTx(ctx, tx, cur.BatchID); uerr != nil || len(vs) > 0 {
			return uerr
		}
		if _, uerr = tx.ExecContext(ctx, `UPDATE contract_batch SET ledger_batch_id = NULL, posted = 0 WHERE id = ?`,
			int64(cur.ID)); uerr != nil {
			return fmt.Errorf("unlink contract payout %d: %w", cur.ID, uerr)
		}
		if _, uerr = tx.ExecContext(ctx, `DELETE FROM ledger_batch WHERE id = ?`, int64(cur.BatchID)); uerr != nil {
			return fmt.Errorf("delete batch %d of contract payout %d: %w", cur.BatchID, cur.ID, uerr)
		}
		return nil
	})
	return vs, err
}

// stateOperationPostingViolations проверяет, что состояние договора c допускает проведение (post) или отмену
// проведения операции op (открытие или закрытие); posted - есть ли у договора проведенные выплаты (нужно только для
// отмены открытия).
func stateOperationPostingViolations(c ledger.Contract, op ledger.ContractOperationID, post, hasPostedPayouts bool) []ledger.Violation {
	from, to, _ := op.Transition()
	switch {
	case post && c.State.ID != from:
		if op == ledger.ContractOpOpen {
			return []ledger.Violation{ledger.ContractNotDraft(c.ID)}
		}
		return []ledger.Violation{ledger.ContractNotOpen(c.ID)}
	case post:
		return nil
	case op == ledger.ContractOpClose && c.State.ID != to:
		return []ledger.Violation{ledger.ContractNotClosed(c.ID)}
	case op == ledger.ContractOpOpen && c.State.ID == ledger.ContractClosed:
		return []ledger.Violation{ledger.ContractIsClosed(c.ID)}
	case op == ledger.ContractOpOpen && c.State.ID != to:
		return []ledger.Violation{ledger.ContractNotOpen(c.ID)}
	case op == ledger.ContractOpOpen && hasPostedPayouts:
		return []ledger.Violation{ledger.ContractHasPostedOperations(c.ID)}
	}
	return nil
}

// changeStateOperationPosting проводит или отменяет проведение операции открытия или закрытия cur договора contract в
// транзакции tx: проверяет состояние договора (у вклада и кредита закрытие - еще нулевой остаток или долг; открытие -
// все правила сохранения договора, включая предупреждения, а у кредита еще ровно одно правило периодичности платежа),
// ставит или снимает posted и переводит договор в новое состояние. Проводок главной книги нет.
func changeStateOperationPosting(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract,
	post bool) ([]ledger.Violation, error) {
	hasPosted := false
	if !post && cur.Operation.ID == ledger.ContractOpOpen {
		var err error
		if hasPosted, err = exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM contract_batch
		  WHERE contract_id = ? AND operation_id NOT IN ('open', 'close') AND posted = 1)`, int64(contract.ID)); err != nil {
			return nil, err
		}
	}
	vs := stateOperationPostingViolations(contract, cur.Operation.ID, post, hasPosted)
	if len(vs) > 0 {
		return vs, nil
	}
	switch {
	case post && cur.Operation.ID == ledger.ContractOpClose:
		vs = ledger.ContractCloseViolations(contract)
	case post && cur.Operation.ID == ledger.ContractOpOpen:
		// Черновик мог быть сохранен с предупреждениями: открытие проверяет договор всеми правилами сохранения.
		var err error
		if vs, err = contractCheckViolations(ctx, tx, contract.ID, contract.Input()); err != nil {
			return nil, err
		}
		vs = append(vs, ledger.ContractOpenViolations(contract)...)
	}
	if len(vs) > 0 {
		return vs, nil
	}
	from, to, _ := cur.Operation.ID.Transition()
	state, flag := to, 1
	if !post {
		state, flag = from, 0
	}
	err := withAutoBypass(ctx, tx, func() error {
		if _, werr := tx.ExecContext(ctx, `UPDATE contract_batch SET posted = ? WHERE id = ?`, flag, int64(cur.ID)); werr != nil {
			return fmt.Errorf("set posted of contract operation %d: %w", cur.ID, werr)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE contract_table SET state_id = ? WHERE id = ?`, string(state), int64(contract.ID)); err != nil {
		return nil, fmt.Errorf("set state of contract %d: %w", contract.ID, err)
	}
	return nil, nil
}

// markContractFields добавляет нарушениям проводок в Params["contract_field"] поле выплаты b, которое нужно исправить.
func markContractFields(vs []ledger.Violation, b ledger.ContractBatch) []ledger.Violation {
	for i, v := range vs {
		field := ledger.ContractFieldOf(v, b)
		if field == "" {
			continue
		}
		params := make(map[string]string, len(v.Params)+1)
		for k, val := range v.Params {
			params[k] = val
		}
		params[ledger.ParamContractField] = field
		vs[i].Params = params
	}
	return vs
}

// commitContractBatch читает операцию договора и фиксирует транзакцию.
func commitContractBatch(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID) (ledger.ContractBatch, []ledger.Violation, error) {
	b, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.ContractBatch{}, nil, fmt.Errorf("commit contract operation posting: %w", err)
	}
	return b, nil, nil
}
