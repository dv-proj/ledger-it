package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountRef - внешний ключ на ledger_accounts: столбец column таблицы table. usage - ключ подписи сводки
// использования (пусто - считается отдельно, как проводки), doc - выражение документа строки (псевдоним таблицы r)
// для подсчета документов без повторов. Каждый внешний ключ на ledger_accounts обязан быть в accountRefs (проверяет
// тест): удаление с переносом переписывает их все.
type accountRef struct {
	table, column string
	usage, doc    string
}

// contractOfBatch - выражение договора строки r по ее операции договора (столбец batch_id).
const contractOfBatch = `(SELECT b.contract_id FROM contract_batch b WHERE b.id = r.batch_id)`

// Столбцы счета и выражения документа, общие для нескольких таблиц.
const (
	// colLedgerAccount - счет строк проводок, документов и остатков.
	colLedgerAccount = "ledger_account_id"
	// colAccount - счет шапки документа, строки движения по счету и операции договора.
	colAccount = "account_id"
	// docContract - договор строки условий договора.
	docContract = "r.contract_id"
	// docSelf - документ - сама строка (шапка документа, строка справочника).
	docSelf = "r.id"
)

// accountRefs - все ссылки на счет. Складские остатки (item_stocks) не переписываются, а складываются по паре
// (ТМЦ, место), см. mergeItemStocks.
var accountRefs = expandAccountRefs([]struct{ table, columns, usage, doc string }{
	{"ledger_trans", colLedgerAccount, "", ""},
	{"account_movement_table", colAccount, ledger.UsageAccountMovements, docSelf},
	{"account_movement_trans", colAccount, ledger.UsageAccountMovements, "r.batch_id"},
	{"purch_table", colAccount, ledger.UsagePurchases, docSelf},
	{"purch_line", colLedgerAccount, ledger.UsagePurchases, "r.purch_table_id"},
	{"sales_table", colAccount, ledger.UsageSales, docSelf},
	{"sales_line", colLedgerAccount + " stock_account_id", ledger.UsageSales, "r.sales_table_id"},
	{"invent_journal", "from_account_id to_account_id", ledger.UsageInventJournals, docSelf},
	{"invent_trans", colLedgerAccount, ledger.UsageInventJournals, "r.invent_journal_id"},
	{"exchange_table", "from_account_id to_account_id", ledger.UsageExchanges, docSelf},
	{"contract_deposit", "deposit_account_id interest_account_id payout_account_id", ledger.UsageContracts, docContract},
	{"contract_loan", "loan_account_id interest_account_id payment_account_id", ledger.UsageContracts, docContract},
	{"contract_work", "income_account_id", ledger.UsageContracts, docContract},
	{"contract_batch", colAccount, ledger.UsageContracts, docContract},
	{"contract_trans", colAccount, ledger.UsageContracts, contractOfBatch},
	{"contract_deposit_amend", "new_interest_account_id old_interest_account_id new_payout_account_id old_payout_account_id",
		ledger.UsageContracts, contractOfBatch},
	{"contract_loan_amend", "new_interest_account_id old_interest_account_id new_payment_account_id old_payment_account_id",
		ledger.UsageContracts, contractOfBatch},
	{"contract_work_amend", "new_income_account_id old_income_account_id", ledger.UsageContracts, contractOfBatch},
	{"contract_salary_account", colAccount, ledger.UsageSalaryAccounts, docSelf},
	{tableCounterparties, "income_account_id writeoff_account_id", ledger.UsageCounterparties, docSelf},
	{tableItemGroups, "default_ledger_account_id expense_account_id income_account_id cost_account_id", ledger.UsageItemGroups, docSelf},
	{"period_close_setting", "income_account_id expense_account_id", ledger.UsagePeriodClose, docSelf},
	{tableItemStocks, colLedgerAccount, ledger.UsageItemStocks, "r.item_id || '/' || r.location_id"},
})

// expandAccountRefs разворачивает ссылки по таблицам (столбцы через пробел) в список по столбцам.
func expandAccountRefs(tables []struct{ table, columns, usage, doc string }) []accountRef {
	var res []accountRef
	for _, t := range tables {
		for _, col := range strings.Fields(t.columns) {
			res = append(res, accountRef{table: t.table, column: col, usage: t.usage, doc: t.doc})
		}
	}
	return res
}

// tableItemStocks - таблица складских остатков: ее строки при переносе складываются, а не переписываются.
const tableItemStocks = "item_stocks"

// GetAccountUsage возвращает использование счета id: проводки (проведенные и черновики), документы по видам, ссылки
// настроек, субсчета (все потомки), складские остатки и предупреждение о проводках самого счета в закрытом
// периоде. Неизвестный id - ErrAccountNotFound.
func (s *Service) GetAccountUsage(ctx context.Context, id ledger.AccountID) (ledger.AccountUsage, error) {
	db := s.DB()
	if db == nil {
		return ledger.AccountUsage{}, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ledger.AccountUsage{}, fmt.Errorf("begin account usage: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	cur, err := readAccountNode(ctx, tx, id)
	if err != nil {
		return ledger.AccountUsage{}, err
	}
	counts, err := readUsageCounts(ctx, tx, cur)
	if err != nil {
		return ledger.AccountUsage{}, err
	}
	warnings, err := closedPeriodWarnings(ctx, tx, cur)
	if err != nil {
		return ledger.AccountUsage{}, err
	}
	return ledger.NewAccountUsage(counts, warnings), nil
}

// readUsageCounts считает ссылки на счет cur по ключам подписей сводки (ledger.UsageOrder).
func readUsageCounts(ctx context.Context, q rowQueryer, cur accountNode) (map[string]int64, error) {
	counts := map[string]int64{ledger.UsageSubaccounts: (cur.Rgt - cur.Lft - 1) / 2}
	var posted, draft int64
	if err := q.QueryRowContext(ctx, `SELECT ifnull(sum(b.posted = 1), 0), ifnull(sum(b.posted = 0), 0)
	  FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id WHERE t.ledger_account_id = ?`, int64(cur.ID)).
		Scan(&posted, &draft); err != nil {
		return nil, fmt.Errorf("count lines of account %d: %w", cur.ID, err)
	}
	counts[ledger.UsageLedgerPosted], counts[ledger.UsageLedgerDraft] = posted, draft
	parts := map[string][]string{}
	for _, r := range accountRefs {
		if r.usage == "" {
			continue
		}
		parts[r.usage] = append(parts[r.usage], `SELECT `+r.doc+` FROM `+r.table+` r WHERE r.`+r.column+` = ?1`)
	}
	for usage, selects := range parts {
		var n int64
		//nolint:gosec // таблицы, столбцы и выражения - константы accountRefs
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM (`+strings.Join(selects, ` UNION `)+`)`, int64(cur.ID)).
			Scan(&n); err != nil {
			return nil, fmt.Errorf("count %s of account %d: %w", usage, cur.ID, err)
		}
		counts[usage] = n
	}
	return counts, nil
}

// closedPeriodWarnings возвращает предупреждение ledger.KeyAccountDeleteClosedPeriod, если у самого счета cur есть
// проводки (проведенные и черновики) с моментом не позже границы последнего закрытия. Проводки субсчетов не
// переносятся (субсчета переподчиняются вместе с ними) и не учитываются.
func closedPeriodWarnings(ctx context.Context, q queryer, cur accountNode) ([]ledger.Violation, error) {
	last, ok, err := readLastClose(ctx, q)
	if err != nil || !ok {
		return nil, err
	}
	var n int64
	if err = q.QueryRowContext(ctx, `SELECT count(*) FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  WHERE t.ledger_account_id = ? AND b.date_time <= ?`, int64(cur.ID), last.Boundary).Scan(&n); err != nil {
		return nil, fmt.Errorf("count closed period lines of account %d: %w", cur.ID, err)
	}
	if n == 0 {
		return nil, nil
	}
	format, err := readDateFormat(ctx, q)
	if err != nil {
		return nil, err
	}
	return []ledger.Violation{ledger.AccountDeleteClosedPeriod(last.Date, format, n)}, nil
}

// DeleteAccount удаляет счет id в одной транзакции. Торговый счет и группа торговых счетов не удаляются. Счет без
// ссылок и субсчетов удаляется сразу (target не нужен и не проверяется). Иначе обязателен целевой счет target
// (ledger.AccountDeleteTargetViolations), после переноса документы должны остаться корректными, а полные коды
// переподчиненных субсчетов - свободными; тогда все проводки (проведенные, черновики, автоматические, в закрытом
// периоде) и ссылки переносятся на target, остаток прибавляется к остатку target, складские остатки складываются,
// субсчета переподчиняются target, и счет удаляется. При нарушениях ничего не меняется. Неизвестный id -
// ErrAccountNotFound.
func (s *Service) DeleteAccount(ctx context.Context, id, target ledger.AccountID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin account delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := readAccountNode(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.Trading {
		return []ledger.Violation{ledger.AccountDeleteTrading(id)}, nil
	}
	counts, err := readUsageCounts(ctx, tx, cur)
	if err != nil {
		return nil, err
	}
	usage := ledger.NewAccountUsage(counts, nil)
	if usage.NeedsTarget {
		var vs []ledger.Violation
		var to accountNode
		if to, vs, err = transferViolations(ctx, tx, cur, target, usage.NeedsPostableTarget); err != nil || len(vs) > 0 {
			return vs, err
		}
		if err = transferAccount(ctx, tx, cur, to); err != nil {
			return nil, err
		}
		if cur, err = readAccountNode(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if err = deleteAccountNode(ctx, tx, cur); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit account delete: %w", err)
	}
	return nil, nil
}

// transferViolations проверяет перенос счета cur на целевой счет target и возвращает его узел: целевой счет задан и
// существует, подходит по правилам ledger.AccountDeleteTargetViolations (postable - переносятся проводки или ссылки),
// документы после замены счета остаются корректными и полные коды переподчиненных субсчетов не заняты.
func transferViolations(ctx context.Context, tx *sql.Tx, cur accountNode, target ledger.AccountID,
	postable bool) (accountNode, []ledger.Violation, error) {
	if target == 0 {
		return accountNode{}, []ledger.Violation{ledger.AccountDeleteTargetRequired(cur.ID)}, nil
	}
	to, err := readAccountNode(ctx, tx, target)
	switch {
	case errors.Is(err, ErrAccountNotFound):
		return accountNode{}, []ledger.Violation{ledger.AccountDeleteTargetUnknown(target)}, nil
	case err != nil:
		return accountNode{}, nil, err
	}
	vs := ledger.AccountDeleteTargetViolations(cur.Kind, cur.Currency, ledger.AccountDeleteTarget{ID: to.ID, Kind: to.Kind,
		Currency: to.Currency, Virtual: to.Virtual, Trading: to.Trading,
		InSubtree: to.Lft >= cur.Lft && to.Rgt <= cur.Rgt}, postable)
	if len(vs) > 0 {
		return accountNode{}, vs, nil
	}
	if vs, err = documentConflicts(ctx, tx, cur.ID, to.ID); err != nil || len(vs) > 0 {
		return accountNode{}, vs, err
	}
	if _, vs, err = reparentRenames(ctx, tx, cur, to); err != nil || len(vs) > 0 {
		return accountNode{}, vs, err
	}
	return to, nil, nil
}

// accountPairConflict - проверка документа, в котором после замены счета ?1 на ?2 совпадут два счета, которые должны
// различаться. query возвращает id документа (NULL - конфликтов нет), docKey - ключ перевода названия документа с
// параметром {id}.
type accountPairConflict struct {
	docKey, query string
}

// swapped возвращает условие "столбцы a и b после замены счета ?1 на ?2 совпадут": один из них - ?1, другой - ?2.
func swapped(a, b string) string {
	return `((` + a + ` = ?1 AND ` + b + ` = ?2) OR (` + a + ` = ?2 AND ` + b + ` = ?1))`
}

// contractBalanceAccounts - счета остатка договоров (вклада и кредита) с признаком возобновляемой линии.
const contractBalanceAccounts = `(SELECT contract_id, deposit_account_id AS account_id, 0 AS revolving FROM contract_deposit
	UNION ALL SELECT contract_id, loan_account_id, revolving FROM contract_loan)`

// accountPairConflicts - правила документов о различных счетах (триггеры, CHECK и проверки разноски): движение по
// счету (строка и шапка), обмен («откуда» и «куда»), закупка и продажа (шапка и строка), складской журнал (парный счет
// и счет "N/O" либо счета строк), операция договора (счет операции и счет остатка договора, счета прочего платежа) и
// договор (счет кредита и счета процентов и оплаты, в том числе в изменениях условий; выделенный счет возобновляемой
// линии).
var accountPairConflicts = []accountPairConflict{
	{"account_usage.document.account_movement", `SELECT min(h.id) FROM account_movement_table h
	  JOIN account_movement_trans l ON l.batch_id = h.id WHERE ` + swapped("h.account_id", "l.account_id")},
	{"account_usage.document.exchange", `SELECT min(id) FROM exchange_table WHERE ` + swapped("from_account_id", "to_account_id")},
	{"account_usage.document.purchase", `SELECT min(h.id) FROM purch_table h JOIN purch_line l ON l.purch_table_id = h.id
	  WHERE ` + swapped("h.account_id", "l.ledger_account_id")},
	{"account_usage.document.sale", `SELECT min(h.id) FROM sales_table h JOIN sales_line l ON l.sales_table_id = h.id
	  WHERE ` + swapped("h.account_id", "l.ledger_account_id")},
	{"account_usage.document.invent_journal", `SELECT min(id) FROM (
	  SELECT j.id FROM invent_journal j WHERE j.invent_operation_id IN ('` + string(ledger.InventIncomeOperation) + `', '` +
		string(ledger.InventWriteoffOperation) + `') AND ` + swapped("j.from_account_id", "j.to_account_id") + `
	  UNION ALL SELECT j.id FROM invent_journal j JOIN invent_trans l ON l.invent_journal_id = j.id
	  WHERE (j.invent_operation_id IN ('` + string(ledger.InventIncomeOperation) + `', '` + string(ledger.InventCorrectionOperation) +
		`') AND ` + swapped("j.from_account_id", "l.ledger_account_id") + `)
	     OR (j.invent_operation_id IN ('` + string(ledger.InventWriteoffOperation) + `', '` + string(ledger.InventCorrectionOperation) +
		`') AND ` + swapped("j.to_account_id", "l.ledger_account_id") + `))`},
	{"account_usage.document.contract_operation", `SELECT min(id) FROM (
	  SELECT b.id FROM contract_batch b JOIN ` + contractBalanceAccounts + ` c ON c.contract_id = b.contract_id
	  WHERE ` + swapped("b.account_id", "c.account_id") + `
	  UNION ALL SELECT b.id FROM contract_batch b JOIN contract_trans x ON x.batch_id = b.id
	    JOIN contract_trans y ON y.batch_id = b.id
	  WHERE b.operation_id = '` + string(ledger.ContractOpOtherPayment) + `' AND x.account_id = ?1 AND y.account_id = ?2
	  UNION ALL SELECT b.id FROM contract_batch b JOIN contract_trans x ON x.batch_id = b.id
	    JOIN ` + contractBalanceAccounts + ` c ON c.contract_id = b.contract_id
	  WHERE b.operation_id = '` + string(ledger.ContractOpOtherPayment) + `' AND ` + swapped("x.account_id", "c.account_id") + `)`},
	{"account_usage.document.contract", `SELECT min(id) FROM (
	  SELECT contract_id AS id FROM contract_loan
	  WHERE ` + swapped("loan_account_id", "interest_account_id") + ` OR ` + swapped("loan_account_id", "payment_account_id") + `
	  UNION ALL SELECT l.contract_id FROM contract_loan_amend a JOIN contract_batch b ON b.id = a.batch_id
	    JOIN contract_loan l ON l.contract_id = b.contract_id
	  WHERE ` + swapped("l.loan_account_id", "a.new_interest_account_id") + ` OR ` +
		swapped("l.loan_account_id", "a.new_payment_account_id") + `
	  UNION ALL SELECT x.contract_id FROM ` + contractBalanceAccounts + ` x JOIN ` + contractBalanceAccounts + ` y
	    ON y.contract_id <> x.contract_id
	  WHERE x.account_id = ?1 AND y.account_id = ?2 AND (x.revolving = 1 OR y.revolving = 1))`},
}

// documentConflicts возвращает нарушения ledger.KeyAccountDeleteDocumentInvalid: по первому документу каждого правила
// accountPairConflicts, который замена счета from на to сделает некорректным; документ назван на языке БД.
func documentConflicts(ctx context.Context, q queryer, from, to ledger.AccountID) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	var lang i18n.Lang
	for _, c := range accountPairConflicts {
		var doc sql.NullInt64
		if err := q.QueryRowContext(ctx, c.query, int64(from), int64(to)).Scan(&doc); err != nil {
			return nil, fmt.Errorf("check %s after moving account %d to %d: %w", c.docKey, from, to, err)
		}
		if !doc.Valid {
			continue
		}
		if lang == "" {
			var err error
			if lang, err = dbLanguage(ctx, q); err != nil {
				return nil, err
			}
		}
		name := strings.ReplaceAll(i18n.T(lang, c.docKey), "{id}", strconv.FormatInt(doc.Int64, 10))
		vs = append(vs, ledger.AccountDeleteDocumentInvalid(name))
	}
	return vs, nil
}

// reparentRenames возвращает новые полные коды потомков счета cur после переподчинения его прямых потомков счету to
// (префикс cur заменяется префиксом to) и нарушения: новый код не должен совпадать с кодом счета вне поддерева cur.
func reparentRenames(ctx context.Context, q rowQueryer, cur, to accountNode) ([]subtreeNode, []ledger.Violation, error) {
	subtree, err := readSubtree(ctx, q, cur)
	if err != nil {
		return nil, nil, err
	}
	var res []subtreeNode
	var vs []ledger.Violation
	for _, n := range subtree[1:] { // первый - сам счет cur
		full := to.FullCode + strings.TrimPrefix(n.FullCode, cur.FullCode)
		res = append(res, subtreeNode{ID: n.ID, FullCode: full})
		taken, terr := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM ledger_accounts WHERE full_code = ?
		  AND NOT (lft >= ? AND rgt <= ?))`, full, cur.Lft, cur.Rgt)
		if terr != nil {
			return nil, nil, terr
		}
		if taken {
			vs = append(vs, ledger.AccountDeleteCodeDuplicate(full))
		}
	}
	return res, vs, nil
}

// transferAccount переносит на счет to все, что ссылается на счет cur: проводки и ссылки документов и настроек (при
// действующем обходе защит проведенных и автоматических операций), остаток, складские остатки; затем переподчиняет
// to прямых потомков cur с пересчетом полных кодов. Проверки - в transferViolations.
func transferAccount(ctx context.Context, tx *sql.Tx, cur, to accountNode) error {
	err := withAutoBypass(ctx, tx, func() error {
		for _, r := range accountRefs {
			if r.table == tableItemStocks {
				continue
			}
			//nolint:gosec // таблицы и столбцы - константы accountRefs
			if _, err := tx.ExecContext(ctx, `UPDATE `+r.table+` SET `+r.column+` = ? WHERE `+r.column+` = ?`,
				int64(to.ID), int64(cur.ID)); err != nil {
				return fmt.Errorf("move %s.%s from account %d to %d: %w", r.table, r.column, cur.ID, to.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = addAccountBalance(ctx, tx, cur.ID, to.ID); err != nil {
		return err
	}
	if err = mergeItemStocks(ctx, tx, cur.ID, to.ID); err != nil {
		return err
	}
	return reparentChildren(ctx, tx, cur, to)
}

// addAccountBalance прибавляет остаток счета from к остатку счета to; переполнение - ошибка ledger.ErrAmountOverflow
// (транзакция откатывается).
func addAccountBalance(ctx context.Context, tx *sql.Tx, from, to ledger.AccountID) error {
	var add, balance ledger.Amount
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT balance FROM ledger_accounts WHERE id = ?1),
	  (SELECT balance FROM ledger_accounts WHERE id = ?2)`, int64(from), int64(to)).Scan(&add, &balance); err != nil {
		return fmt.Errorf("read balances of accounts %d and %d: %w", from, to, err)
	}
	sum, err := ledger.AddAmounts(balance, add)
	if err != nil {
		return fmt.Errorf("balance of account %d: %w", to, err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET balance = ? WHERE id = ?`, int64(sum), int64(to)); err != nil {
		return fmt.Errorf("add balance of account %d to %d: %w", from, to, err)
	}
	return nil
}

// stockMerge - строка складского остатка счета from и (если есть) строка счета to той же пары (ТМЦ, место).
type stockMerge struct {
	item, location int64
	currency       string
	qty            ledger.Quantity
	amount         ledger.Amount
	toQty          ledger.Quantity
	toAmount       ledger.Amount
	toExists       bool
}

// mergeItemStocks складывает складские остатки счета from с остатками счета to по паре (ТМЦ, место): количество и
// сумма прибавляются к строке to (она создается, если ее нет), строки from удаляются. Переполнение - ошибка
// ledger.ErrQuantityOverflow или ledger.ErrAmountOverflow (транзакция откатывается).
func mergeItemStocks(ctx context.Context, tx *sql.Tx, from, to ledger.AccountID) error {
	var rows []stockMerge
	err := scanRows(ctx, tx, `SELECT f.item_id, f.location_id, f.currency_id, f.qty, f.amount, ifnull(t.qty, 0),
	  ifnull(t.amount, 0), t.item_id IS NOT NULL FROM item_stocks f LEFT JOIN item_stocks t ON t.item_id = f.item_id
	  AND t.location_id = f.location_id AND t.ledger_account_id = ?2 WHERE f.ledger_account_id = ?1
	  ORDER BY f.item_id, f.location_id`, []any{int64(from), int64(to)}, func(scan func(...any) error) error {
		var m stockMerge
		if serr := scan(&m.item, &m.location, &m.currency, &m.qty, &m.amount, &m.toQty, &m.toAmount, &m.toExists); serr != nil {
			return serr
		}
		rows = append(rows, m)
		return nil
	})
	if err != nil {
		return fmt.Errorf("read item stocks of account %d: %w", from, err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM item_stocks WHERE ledger_account_id = ?`, int64(from)); err != nil {
		return fmt.Errorf("delete item stocks of account %d: %w", from, err)
	}
	for _, m := range rows {
		qty, qerr := ledger.AddQuantities(m.toQty, m.qty)
		if qerr != nil {
			return fmt.Errorf("stock of item %d at location %d on account %d: %w", m.item, m.location, to, qerr)
		}
		amount, aerr := ledger.AddAmounts(m.toAmount, m.amount)
		if aerr != nil {
			return fmt.Errorf("stock of item %d at location %d on account %d: %w", m.item, m.location, to, aerr)
		}
		query := `INSERT INTO item_stocks (qty, amount, item_id, location_id, ledger_account_id, currency_id)
		  VALUES (?, ?, ?, ?, ?, ?)`
		args := []any{int64(qty), int64(amount), m.item, m.location, int64(to), m.currency}
		if m.toExists {
			query = `UPDATE item_stocks SET qty = ?, amount = ? WHERE item_id = ? AND location_id = ? AND ledger_account_id = ?`
			args = args[:5]
		}
		if _, err = tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("merge stock of item %d at location %d into account %d: %w", m.item, m.location, to, err)
		}
	}
	return nil
}

// reparentChildren переносит прямых потомков счета cur (с поддеревьями, по порядку) последними потомками счета to и
// пересчитывает полные коды поддерева. Коды сначала заменяются временными (с ведущим разделителем, которого нет у
// настоящих кодов), чтобы новый код не столкнулся со старым кодом еще не переименованного счета; временный код
// получает и сам cur - новый код потомка может совпасть с его кодом.
func reparentChildren(ctx context.Context, tx *sql.Tx, cur, to accountNode) error {
	if cur.Rgt-cur.Lft == 1 {
		return nil
	}
	renames, _, err := reparentRenames(ctx, tx, cur, to)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET full_code = ? || id WHERE lft >= ? AND rgt <= ?`,
		ledger.FullCodeSeparator, cur.Lft, cur.Rgt); err != nil {
		return fmt.Errorf("set temporary full codes of account %d subtree: %w", cur.ID, err)
	}
	for {
		var child ledger.AccountID
		err = tx.QueryRowContext(ctx, `SELECT c.id FROM ledger_accounts p JOIN ledger_accounts c ON c.lft > p.lft
		  AND c.rgt < p.rgt AND c.level = p.level + 1 WHERE p.id = ? ORDER BY c.lft LIMIT 1`, int64(cur.ID)).Scan(&child)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return fmt.Errorf("read first subaccount of account %d: %w", cur.ID, err)
		}
		node, rerr := readAccountNode(ctx, tx, child)
		if rerr != nil {
			return rerr
		}
		if err = moveSubtree(ctx, tx, node, to); err != nil {
			return err
		}
	}
	for _, n := range renames {
		if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET full_code = ? WHERE id = ?`, n.FullCode, n.ID); err != nil {
			return fmt.Errorf("update full code of account %d: %w", n.ID, err)
		}
	}
	return nil
}
