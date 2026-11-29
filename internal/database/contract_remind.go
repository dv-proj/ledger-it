package database

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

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
// операций-условий не меняются (ledger.LockedRemindRulesViolations, error.contract_terms_locked по полю "rules"; диапазон
// уведомления notify_days - не условие и меняется); при нарушениях ничего не меняется. Неизвестный договор - ErrContractNotFound.
func (s *Service) ReplaceContractRemindRules(ctx context.Context, id ledger.ContractID,
	rules []ledger.ContractRemindRuleInput) ([]ledger.ContractRemindRule, []ledger.Violation, error) {
	return inTx(ctx, s, "contract remind rules save", func(tx *sql.Tx) ([]ledger.ContractRemindRule, []ledger.Violation, error) {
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
			var notify sql.NullInt64
			if r.NotifyDays != nil {
				notify = sql.NullInt64{Int64: int64(*r.NotifyDays), Valid: true}
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO contract_remind_rule (contract_id, kind_id, operation_id, period_kind, day_no,
			  notify_days) VALUES (?, ?, ?, ?, ?, ?)`, int64(id), string(c.Kind.ID), string(r.Operation), string(r.Period), r.DayNo,
				notify); err != nil {
				return nil, nil, fmt.Errorf("insert remind rule of contract %d: %w", id, err)
			}
		}
		saved, err := getContract(ctx, tx, id)
		if err != nil {
			return nil, nil, err
		}
		return saved.RemindRules, nil, nil
	})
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
	return inTx(ctx, s, "remind drafts creation", func(tx *sql.Tx) (ledger.RemindDraftsResult, []ledger.Violation, error) {
		return createRemindDraftsTx(ctx, tx, in)
	})
}

// createRemindDraftsTx - CreateRemindDrafts в транзакции tx; транзакцию фиксирует вызывающий.
func createRemindDraftsTx(ctx context.Context, tx *sql.Tx,
	in ledger.RemindDraftsInput) (ledger.RemindDraftsResult, []ledger.Violation, error) {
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
	dates, vs := ledger.ContractRemindDates(contract, in)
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
	return res, nil, nil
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
// транзакции tx по правилам обычного сохранения операции: прочий платеж - общим кодом, остальные операции - кодом вида
// договора (contractKindStore.remindDraft).
func createRemindDraft(ctx context.Context, tx *sql.Tx, contract ledger.Contract, sample ledger.ContractBatch, dateTime int64,
	note string) (ledger.ContractBatchID, []ledger.Violation, error) {
	var (
		b   ledger.ContractBatch
		vs  []ledger.Violation
		err error
	)
	switch k, ok := contractKindStoreOf(contract.Kind.ID); {
	case sample.Operation.ID == ledger.ContractOpOtherPayment:
		b, vs, err = saveOtherPaymentTx(ctx, tx, 0, ledger.ContractOtherPaymentInput{ContractID: contract.ID, DateTime: dateTime,
			Note: note, ExpenseAccountID: sample.ExpenseAccount.ID, AccountID: sample.Account.ID, Amount: sample.Amount})
	case !ok || k.remindDraft == nil:
		err = fmt.Errorf("contract kind %q has no operations to copy", contract.Kind.ID)
	default:
		b, vs, err = k.remindDraft(ctx, tx, contract, sample, dateTime, note)
	}
	return b.ID, vs, err
}

// openContractsWithRules - условие над contract_table d: открытые договоры с правилами напоминаний.
const openContractsWithRules = `d.state_id = 'open' AND EXISTS (SELECT 1 FROM contract_remind_rule r WHERE r.contract_id = d.id)`

// todayLocal возвращает сегодняшнюю местную дату YYYYMMDD.
func todayLocal() int64 { return ledger.LocalDate(FormatDateTime(now()), userLocation) }

// loadContractPostedDates читает местные даты проведенных операций открытых договоров, выбранных условием where (над
// contract_table d), одним запросом по всем договорам.
func loadContractPostedDates(ctx context.Context, q rowsQueryer, where string,
	args []any) (map[ledger.ContractID]ledger.ContractPostedDates, error) {
	res := map[ledger.ContractID]ledger.ContractPostedDates{}
	err := scanRows(ctx, q, `SELECT b.contract_id, b.operation_id, b.date_time FROM contract_batch b
		WHERE b.posted = 1 AND b.contract_id IN (SELECT d.id FROM contract_table d WHERE d.state_id = 'open' AND (`+where+`))`, args,
		func(scan func(...any) error) error {
			var (
				id       ledger.ContractID
				op       string
				dateTime int64
			)
			if err := scan(&id, &op, &dateTime); err != nil {
				return err
			}
			p := res[id]
			date := ledger.LocalDate(dateTime, userLocation)
			if op := ledger.ContractOperationID(op); op == ledger.ContractOpOpen {
				p.Open = date
			} else {
				if p.Ops == nil {
					p.Ops = map[ledger.ContractOperationID][]int64{}
				}
				p.Ops[op] = append(p.Ops[op], date)
			}
			res[id] = p
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("list posted contract operations: %w", err)
	}
	return res, nil
}

// fillContractNotify заполняет дату уведомления (ledger.Contract.NotifyDate, NotifyOverdue) открытых договоров с
// правилами напоминаний из contracts, выбранных условием where (над contract_table d) с аргументами args.
func fillContractNotify(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, where string, args ...any) error {
	if !slices.ContainsFunc(contracts, func(c ledger.Contract) bool {
		return c.State.ID == ledger.ContractOpen && len(c.RemindRules) > 0
	}) {
		return nil
	}
	posted, err := loadContractPostedDates(ctx, q, where, args)
	if err != nil {
		return err
	}
	today := todayLocal()
	for i, c := range contracts {
		if _, n := ledger.ContractRemindDue(c, posted[c.ID], today); n != nil {
			contracts[i].NotifyDate, contracts[i].NotifyOverdue, contracts[i].NotifyOperation = n.Date, n.Overdue, n.Operation
		}
	}
	return nil
}

// ListNearestContractOperations возвращает отчет ближайших операций: открытые договоры с правилами напоминаний и их
// ближайшей невыполненной датой (ledger.ContractRemindDue) по возрастанию даты, затем id договора. notifyOnly - только
// договоры с датой в диапазоне уведомления ее правила (строка - эта дата, как ledger.Contract.NotifyDate).
func (s *Service) ListNearestContractOperations(ctx context.Context, notifyOnly bool) ([]ledger.NearestContractOperation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	contracts, err := loadContracts(ctx, db, openContractsWithRules)
	if err != nil {
		return nil, err
	}
	posted, err := loadContractPostedDates(ctx, db, openContractsWithRules, nil)
	if err != nil {
		return nil, err
	}
	today := todayLocal()
	res := []ledger.NearestContractOperation{}
	for _, c := range contracts {
		due, n := ledger.ContractRemindDue(c, posted[c.ID], today)
		if notifyOnly {
			due = n
		}
		if due == nil {
			continue
		}
		res = append(res, ledger.NearestContractOperation{ContractID: c.ID, Kind: c.Kind, Counterparty: c.Counterparty, Note: c.Note,
			Operation: due.Operation, Date: due.Date, Overdue: due.Overdue})
	}
	ledger.SortNearestContractOperations(res)
	return res, nil
}
