package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// remindNoteKey - ключ перевода примечания черновиков, созданных по правилам напоминаний.
const remindNoteKey = "contract.remind_note"

// ListContractRemindRules возвращает правила напоминаний договора по порядку id; неизвестный договор -
// ErrContractNotFound.
func (s *Service) ListContractRemindRules(ctx context.Context, id ledger.ContractID) ([]ledger.ContractRemindRule, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	c, err := getContract(ctx, db, id)
	if err != nil {
		return nil, err
	}
	return c.RemindRules, nil
}

// ReplaceContractRemindRules заменяет правила напоминаний договора переданными целиком в одной транзакции и возвращает
// сохраненные правила. Проверяет их (ledger.RemindRulesViolations): операция допустима для вида договора, но не
// открытие, не закрытие и не изменение условий, вид периода и число в диапазоне, нет повторов; после открытия правила
// операций-условий не меняются (ledger.LockedRemindRulesViolations, error.contract_terms_locked по полю "rules"); при
// нарушениях ничего не меняется. Неизвестный договор - ErrContractNotFound.
func (s *Service) ReplaceContractRemindRules(ctx context.Context, id ledger.ContractID,
	rules []ledger.ContractRemindRuleInput) ([]ledger.ContractRemindRule, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin contract remind rules save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	c, err := getContract(ctx, tx, id)
	if err != nil {
		return nil, nil, err
	}
	if vs := append(ledger.RemindRulesViolations(c.Kind.ID, rules), ledger.LockedRemindRulesViolations(c, rules)...); len(vs) > 0 {
		return nil, vs, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM contract_remind_rule WHERE contract_id = ?`, int64(id)); err != nil {
		return nil, nil, fmt.Errorf("delete remind rules of contract %d: %w", id, err)
	}
	for _, r := range rules {
		if _, err = tx.ExecContext(ctx, `INSERT INTO contract_remind_rule (contract_id, kind_id, operation_id, period_kind, day_no)
		  VALUES (?, ?, ?, ?, ?)`, int64(id), string(c.Kind.ID), string(r.Operation), string(r.Period), r.DayNo); err != nil {
			return nil, nil, fmt.Errorf("insert remind rule of contract %d: %w", id, err)
		}
	}
	saved, err := getContract(ctx, tx, id)
	if err != nil {
		return nil, nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit contract remind rules save: %w", err)
	}
	return saved.RemindRules, nil, nil
}

// CreateRemindDrafts создает черновики (непроведенные операции) договора по правилам напоминаний одной операции в одной
// транзакции: все или ничего. Даты берутся из всех правил операции (RemindDatesBetween или RemindDatesFrom); больше
// ledger.MaxRemindDrafts дат - нарушение error.contract_draft_limit. Даты вне границ действия договора и даты, на
// которые у договора уже есть операция того же вида, пропускаются и возвращаются с причиной. Содержимое черновика
// копируется с образца in.SampleID (операция того же договора и той же операции; для выплаты - счет и строки, для
// операций вклада, получения кредита и прочего платежа - счет и сумма, для платежа по кредиту - счет, тело и проценты;
// платежи по кредиту обычно создает расчет CreateLoanPayments), момент - дата и время суток in.TimeOfDay, примечание - перевод ключа
// contract.remind_note. Создание подчиняется правилам обычного сохранения (договор должен быть открыт и т. п.): первое
// нарушение отменяет все. Операция открытия и закрытия недоступна. Неизвестный договор или образец -
// ErrContractNotFound / ErrContractBatchNotFound.
func (s *Service) CreateRemindDrafts(ctx context.Context,
	in ledger.RemindDraftsInput) (ledger.RemindDraftsResult, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.RemindDraftsResult{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.RemindDraftsResult{}, nil, fmt.Errorf("begin remind drafts creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	contract, err := getContract(ctx, tx, in.ContractID)
	if err != nil {
		return ledger.RemindDraftsResult{}, nil, err
	}
	vs := ledger.RemindDraftsInputViolations(in)
	if len(vs) == 0 && !contract.Kind.ID.Remindable(in.Operation) {
		vs = append(vs, ledger.ContractOperationUnsupported(contract.Kind.ID, in.Operation))
	}
	if len(vs) > 0 {
		return ledger.RemindDraftsResult{}, vs, nil
	}
	sample, err := getContractBatch(ctx, tx, in.SampleID)
	if err != nil {
		return ledger.RemindDraftsResult{}, nil, err
	}
	if sample.ContractID != contract.ID || sample.Operation.ID != in.Operation {
		return ledger.RemindDraftsResult{}, []ledger.Violation{ledger.RemindSampleInvalid(in.SampleID)}, nil
	}
	dates, vs := remindDates(contract, in)
	if len(vs) > 0 {
		return ledger.RemindDraftsResult{}, vs, nil
	}
	lang, err := dbLanguage(ctx, tx)
	if err != nil {
		return ledger.RemindDraftsResult{}, nil, err
	}
	res := ledger.RemindDraftsResult{}
	for _, date := range dates {
		reason, rerr := remindSkipReason(ctx, tx, contract, in.Operation, date)
		if rerr != nil {
			return ledger.RemindDraftsResult{}, nil, rerr
		}
		if reason != "" {
			res.Skipped = append(res.Skipped, ledger.RemindDraftSkip{Date: date, Reason: reason})
			continue
		}
		draft, dvs, derr := createRemindDraft(ctx, tx, contract, sample, ledger.LocalDateTimeUTC(date, in.TimeOfDay, userLocation),
			i18n.T(lang, remindNoteKey))
		if derr != nil || len(dvs) > 0 {
			return ledger.RemindDraftsResult{}, dvs, derr
		}
		res.Created = append(res.Created, draft)
	}
	if err = tx.Commit(); err != nil {
		return ledger.RemindDraftsResult{}, nil, fmt.Errorf("commit remind drafts creation: %w", err)
	}
	return res, nil, nil
}

// remindDates возвращает даты по правилам операции in.Operation договора contract для запроса in; нет правил,
// а также правило days без даты начала договора - нарушение.
func remindDates(contract ledger.Contract, in ledger.RemindDraftsInput) ([]int64, []ledger.Violation) {
	var rules []ledger.RemindRule
	for _, r := range contract.RemindRules {
		if r.Operation == in.Operation {
			rules = append(rules, ledger.RemindRule{Period: r.Period, DayNo: r.DayNo})
		}
	}
	if len(rules) == 0 {
		return nil, []ledger.Violation{ledger.RemindRulesMissing(in.Operation)}
	}
	if in.Mode == ledger.RemindModeCount {
		return ledger.RemindDatesFrom(rules, contract.DateStart, in.From, in.Count)
	}
	return ledger.RemindDatesBetween(rules, contract.DateStart, in.From, in.To, ledger.MaxRemindDrafts)
}

// remindSkipReason возвращает причину, по которой местную дату date (YYYYMMDD) пропускают при создании черновиков операции op
// договора contract; пусто - дату можно использовать.
func remindSkipReason(ctx context.Context, q queryer, contract ledger.Contract, op ledger.ContractOperationID,
	date int64) (ledger.RemindDraftSkipReason, error) {
	if !ledger.ContractDateInRange(contract, op, date) {
		return ledger.RemindSkipOutOfRange, nil
	}
	// Операции хранятся с моментом UTC: день date - местный, его границы переводятся в UTC.
	from, to := ledger.LocalDayBounds(date, userLocation)
	has, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM contract_batch WHERE contract_id = ? AND operation_id = ?
	  AND date_time >= ? AND date_time < ?)`, int64(contract.ID), string(op), from, to)
	if err != nil {
		return "", err
	}
	if has {
		return ledger.RemindSkipExists, nil
	}
	return "", nil
}

// createRemindDraft создает неразнесенную копию операции-образца sample с моментом dateTime и примечанием note в
// транзакции tx по правилам обычного сохранения операции.
func createRemindDraft(ctx context.Context, tx *sql.Tx, contract ledger.Contract, sample ledger.ContractBatch, dateTime int64,
	note string) (ledger.ContractBatchID, []ledger.Violation, error) {
	var (
		b   ledger.ContractBatch
		vs  []ledger.Violation
		err error
	)
	switch {
	case sample.Operation.ID == ledger.ContractOpDelivery:
		in := ledger.ContractVendorDeliveryInput{ContractID: contract.ID, DateTime: dateTime, Note: note, LocationID: sample.Location.ID,
			AccountID: sample.Account.ID, Amount: sample.Amount}
		for _, l := range sample.VendorLines {
			in.Lines = append(in.Lines, l.Input())
		}
		b, vs, err = saveVendorDeliveryTx(ctx, tx, 0, in)
	case contract.Vendor != nil && sample.Operation.ID.IsVendorPayment():
		b, vs, err = saveVendorPaymentTx(ctx, tx, 0, ledger.ContractVendorPaymentInput{ContractID: contract.ID,
			Operation: sample.Operation.ID, DateTime: dateTime, Note: note, AccountID: sample.Account.ID, Amount: sample.Amount})
	case sample.Operation.ID == ledger.ContractOpOtherPayment:
		b, vs, err = saveOtherPaymentTx(ctx, tx, 0, ledger.ContractOtherPaymentInput{ContractID: contract.ID, DateTime: dateTime,
			Note: note, ExpenseAccountID: sample.ExpenseAccount.ID, AccountID: sample.Account.ID, Amount: sample.Amount})
	case sample.Operation.ID.IsLoanOperation():
		b, vs, err = saveLoanOperationTx(ctx, tx, 0, loanOperationInput{op: sample.Operation.ID, contractID: contract.ID,
			dateTime: dateTime, note: note, accountID: sample.Account.ID, amount: sample.Amount - sample.Interest,
			interest: sample.Interest})
	case sample.Operation.ID.IsDepositOperation():
		b, vs, err = saveDepositOperationTx(ctx, tx, 0, ledger.ContractDepositOperationInput{ContractID: contract.ID,
			Operation: sample.Operation.ID, DateTime: dateTime, Note: note, AccountID: sample.Account.ID, Amount: sample.Amount})
	default:
		in := ledger.ContractPayoutInput{ContractID: contract.ID, DateTime: dateTime, Note: note, AccountID: sample.Account.ID}
		for _, l := range sample.Lines {
			in.Lines = append(in.Lines, ledger.ContractPayoutLineInput{SalaryAccountID: l.SalaryAccount.ID, AccountID: l.Account.ID,
				CounterpartyID: l.Counterparty.ID, Amount: l.Positive()})
		}
		b, vs, err = savePayoutTx(ctx, tx, 0, in)
	}
	return b.ID, vs, err
}
