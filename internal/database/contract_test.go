package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// contractEnv - БД инвентарных тестов с контрагентами EMP (работодатель) и TAXSVC (налоговая служба) и счетами USD:
// PAY (выплата, активы, без признака "вести по контрагентам"), PAY2 (выплата, активы, с признаком), SAL (зарплата,
// доходы, с признаком), TAX (налоги, расходы, с признаком), PLAIN (доходы, без признака); видами начислений и удержаний:
// оклад, премия (на счете SAL), налог (на счете TAX, контрагент по умолчанию - TAXSVC), прочее начисление (на счете PLAIN).
type contractEnv struct {
	*inventEnv
	cp, cpTax            ledger.CounterpartyID
	pay, sal, tax        ledger.AccountID
	pay2, plain          ledger.AccountID
	wage, bonus, taxKind ledger.SalaryAccountID
	plainKind            ledger.SalaryAccountID
}

func newContractEnv(t *testing.T) *contractEnv {
	t.Helper()
	env := newInventEnv(t)
	acc := func(code string, kind ledger.KindID, required ledger.CounterpartyRequirement) ledger.AccountID {
		return env.createOK(ledger.AccountInput{Code: ledger.AccountCode(code), Name: code, Currency: "USD", Kind: kind,
			CounterpartyRequired: required}).ID
	}
	e := &contractEnv{inventEnv: env, cp: env.newCounterparty("EMP"), cpTax: env.newCounterparty("TAXSVC"),
		pay: acc("PAY", ledger.KindAssets, ledger.RequirementInherit), pay2: acc("PAY2", ledger.KindAssets, ledger.RequirementYes),
		sal: acc("SAL", ledger.KindIncome, ledger.RequirementYes), tax: acc("TAX", ledger.KindExpenses, ledger.RequirementYes),
		plain: acc("PLAIN", ledger.KindIncome, ledger.RequirementInherit)}
	e.wage = e.newSalary("Wage", e.sal, ledger.SalaryAccrual, 0)
	e.bonus = e.newSalary("Bonus", e.sal, ledger.SalaryAccrual, 0)
	e.taxKind = e.newSalary("Tax", e.tax, ledger.SalaryDeduction, e.cpTax)
	e.plainKind = e.newSalary("Other", e.plain, ledger.SalaryAccrual, 0)
	return e
}

func (e *contractEnv) newSalary(name string, acc ledger.AccountID, d ledger.SalaryDirection,
	cp ledger.CounterpartyID) ledger.SalaryAccountID {
	e.t.Helper()
	s, vs, err := e.svc.CreateSalaryAccount(e.ctx, ledger.SalaryAccountInput{Name: name, AccountID: acc, Direction: d,
		CounterpartyID: cp})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create salary account %s: violations = %+v, err = %v", name, vs, err)
	}
	return s.ID
}

// in возвращает значения договора вида «Работа» в USD с контрагентом EMP.
func (e *contractEnv) in() ledger.ContractInput {
	return ledger.ContractInput{CounterpartyID: e.cp, Kind: ledger.ContractKindWork, Currency: "USD", DateStart: 20260101,
		DateEnd: 20261231, Note: "contract"}
}

// newC создает договор в черновике.
func (e *contractEnv) newC() ledger.Contract {
	e.t.Helper()
	c, vs, err := e.svc.CreateContract(e.ctx, e.in())
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create contract: violations = %+v, err = %v", vs, err)
	}
	return c
}

// newOp создает непроведенную операцию открытия или закрытия договора c.
func (e *contractEnv) newOp(c ledger.Contract, op ledger.ContractOperationID) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreateStateOperation(e.ctx, ledger.ContractStateOperationInput{ContractID: c.ID, Operation: op,
		DateTime: 20260102090000, Note: string(op)})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create %s operation: violations = %+v, err = %v", op, vs, err)
	}
	return b
}

// postOp создает операцию открытия или закрытия договора c и проводит ее; возвращает договор после проведения.
func (e *contractEnv) postOp(c ledger.Contract, op ledger.ContractOperationID) ledger.Contract {
	e.t.Helper()
	b := e.newOp(c, op)
	posted, vs, err := e.svc.PostContractBatch(e.ctx, b.ID)
	if err != nil || len(vs) > 0 || !posted.Posted || posted.BatchID != 0 {
		e.t.Fatalf("post %s operation: %+v, violations = %+v, err = %v", op, posted, vs, err)
	}
	got, err := e.svc.GetContract(e.ctx, c.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

// openC создает договор и открывает его (создает и проводит операцию «Открыть»).
func (e *contractEnv) openC() ledger.Contract {
	e.t.Helper()
	return e.postOp(e.newC(), ledger.ContractOpOpen)
}

// payoutIn возвращает значения выплаты по договору c на счет PAY: оклад 1000, премия 200, налог 300 (нетто 900).
func (e *contractEnv) payoutIn(c ledger.Contract) ledger.ContractPayoutInput {
	return ledger.ContractPayoutInput{ContractID: c.ID, DateTime: inventDT, Note: "payout", AccountID: e.pay,
		Lines: []ledger.ContractPayoutLineInput{{SalaryAccountID: e.wage, Amount: 1000}, {SalaryAccountID: e.bonus, Amount: 200},
			{SalaryAccountID: e.taxKind, Amount: 300}}}
}

func (e *contractEnv) newP(in ledger.ContractPayoutInput) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreatePayout(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create payout: violations = %+v, err = %v", vs, err)
	}
	return b
}

func (e *contractEnv) postP(id ledger.ContractBatchID) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.PostContractBatch(e.ctx, id)
	if err != nil || len(vs) > 0 || !b.Posted || b.BatchID == 0 {
		e.t.Fatalf("post payout %d: %+v, violations = %+v, err = %v", id, b, vs, err)
	}
	return b
}

// execBypass выполняет запрос с включенным признаком обхода ledger_auto_bypass (как при проведении) и откатывает его.
func (e *contractEnv) execBypass(q string) error {
	e.t.Helper()
	tx, err := e.svc.DB().BeginTx(e.ctx, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(e.ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
		e.t.Fatal(err)
	}
	_, err = tx.ExecContext(e.ctx, q)
	return err
}

func (e *contractEnv) balance(id ledger.AccountID) int64 {
	e.t.Helper()
	return e.queryInt(`SELECT balance FROM ledger_accounts WHERE id = ?`, int64(id))
}

// contractDump возвращает состояние таблиц договоров для проверки, что отклоненная операция ничего не изменила.
func (e *contractEnv) contractDump() string {
	return e.queryStr(`SELECT (SELECT ifnull(group_concat(id || state_id || kind_id || currency_id || note, ';'), '') FROM contract_table)
	  || '#' || (SELECT ifnull(group_concat(id || operation_id || date_time || ifnull(account_id, 'N') || ifnull(ledger_batch_id, 'N') || posted, ';'), '')
	  FROM contract_batch) || '#' || (SELECT ifnull(group_concat(id || ':' || account_id || ':' || amount, ';'), '') FROM contract_trans)
	  || '#' || (SELECT count(*) FROM ledger_batch) || '#' || (SELECT ifnull(sum(balance), 0) FROM ledger_accounts)`)
}

func keysOf(vs []ledger.Violation) []string {
	var res []string
	for _, v := range vs {
		res = append(res, v.Field+"="+v.Key)
	}
	return res
}

// wantKeys проверяет, что нарушения vs - ровно want ("поле=ключ").
func wantKeys(t *testing.T, what string, vs []ledger.Violation, want ...string) {
	t.Helper()
	if got := keysOf(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: violations = %v, want %v", what, got, want)
	}
}

// Схема: таблицы STRICT, перечисления заполнены кодом с названиями на языке БД и совпадают с кодом, виды допускают все
// операции.
func TestContractSchema(t *testing.T) {
	env := newContractEnv(t)
	for _, table := range []string{"contract_kind", "contract_state", "contract_operation", "contract_kind_operation", "contract_table",
		"contract_batch", "contract_trans", "contract_salary_account", "contract_salary_trans", "contract_work", "contract_amend",
		"contract_deposit_amend", "contract_work_amend", "contract_repayment_kind", "contract_loan", "contract_loan_amend"} {
		if got := env.queryInt(`SELECT count(*) FROM pragma_table_list WHERE name = ? AND strict = 1`, table); got != 1 {
			t.Errorf("%s must be a STRICT table", table)
		}
	}
	var kinds, states, ops, repayments []string
	for _, k := range ledger.ContractKinds() {
		kinds = append(kinds, string(k))
	}
	for _, s := range ledger.ContractStates() {
		states = append(states, string(s))
	}
	for _, o := range ledger.ContractOperations() {
		ops = append(ops, string(o))
	}
	for _, r := range ledger.ContractRepaymentKinds() {
		repayments = append(repayments, string(r))
	}
	for table, want := range map[string][]string{"contract_kind": kinds, "contract_state": states, "contract_operation": ops,
		"contract_repayment_kind": repayments} {
		if got := env.queryStr(`SELECT group_concat(id) FROM (SELECT id FROM ` + table + ` ORDER BY rowid)`); got != strings.Join(want, ",") {
			t.Errorf("%s rows = %s, want %v", table, got, want)
		}
	}
	lang, err := dbLanguage(env.ctx, env.svc.DB())
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, k := range ledger.ContractKinds() {
		labels["contract_kind/"+string(k)] = i18n.T(lang, k.NameKey())
	}
	for _, s := range ledger.ContractStates() {
		labels["contract_state/"+string(s)] = i18n.T(lang, s.NameKey())
	}
	for _, o := range ledger.ContractOperations() {
		labels["contract_operation/"+string(o)] = i18n.T(lang, o.NameKey())
	}
	for _, r := range ledger.ContractRepaymentKinds() {
		labels["contract_repayment_kind/"+string(r)] = i18n.T(lang, r.NameKey())
	}
	for key, want := range labels {
		table, id, _ := strings.Cut(key, "/")
		if got := env.queryStr(`SELECT label FROM `+table+` WHERE id = ?`, id); got != want {
			t.Errorf("%s label = %q, want %q", key, got, want)
		}
	}
	for _, k := range ledger.ContractKinds() {
		var want []string
		for _, o := range k.Operations() {
			want = append(want, string(o))
		}
		if got := env.queryStr(`SELECT group_concat(operation_id) FROM (SELECT operation_id FROM contract_kind_operation
		  WHERE kind_id = ? ORDER BY rowid)`, string(k)); got != strings.Join(want, ",") {
			t.Errorf("%s operations = %s, want %v", k, got, want)
		}
	}
	if got := env.queryStr(`SELECT is_auto || '|' || sort_order FROM ledger_operation WHERE id = 'contract_work_payout'`); got != "1|900" {
		t.Errorf("contract operation = %q, want 1|900", got)
	}
	if env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list('contract_batch') WHERE "table" = 'contract_table'`) != 4 {
		t.Error("contract_batch must reference contract_table by two composite keys")
	}
}

// Миграция 00023: Down убирает таблицы и триггеры, восстанавливает триггер 00022 и допускает повторное применение.
func TestMigration23DownAndUp(t *testing.T) {
	env := newTestEnv(t)
	db, err := openSQL(env.ctx, string(env.path("d.ledgerit")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.UpTo(env.ctx, 23); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 22); err != nil {
		t.Fatal(err)
	}
	left := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE 'contract\_%' ESCAPE '\'`)
	kind := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'invent_account_kind_update'
	  AND sql NOT LIKE '%contract_batch%' AND sql LIKE '%sales_line%'`)
	if left != 0 || kind != 1 {
		t.Errorf("objects left after Down: %d, old trigger restored: %d", left, kind)
	}
	if _, err = p.UpTo(env.ctx, 23); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// Ключи переводов договоров есть в обоих языках.
func TestContractTranslations(t *testing.T) {
	keys := []string{"operation.contract_work_payout", "contract_kind.work", "contract_state.draft", "contract_state.open", "contract_state.closed",
		"contract_operation.open", "contract_operation.close", "contract_operation.payout",
		ledger.KeyContractDateInvalid, ledger.KeyContractDatesOrder, ledger.KeyContractCounterpartyRequired,
		ledger.KeyContractCounterpartyUnknown, ledger.KeyContractKindRequired, ledger.KeyContractKindUnknown,
		ledger.KeyContractCurrencyRequired, ledger.KeyContractCurrencyUnknown, ledger.KeyContractHasOperations,
		ledger.KeyContractNotDraft, ledger.KeyContractNotOpen, ledger.KeyContractNotClosed, ledger.KeyContractClosed,
		ledger.KeyContractHasPostedOperations, ledger.KeyContractNotStateOperation, ledger.KeyContractOperationUnsupported, ledger.KeyContractNotPayout, ledger.KeyContractNoLedgerOperation,
		ledger.KeyContractAccountRequired, ledger.KeyContractAccountUnknown, ledger.KeyContractAccountInvalid,
		ledger.KeyContractAccountCurrency, ledger.KeyContractLineAccountRequired, ledger.KeyContractLineSalaryRequired,
		ledger.KeyContractLineSalaryUnknown, ledger.KeyContractLineAmountInvalid, ledger.KeyContractLinesRequired,
		ledger.KeyContractAccrualRequired, ledger.KeyContractNetNotPositive, ledger.KeyContractPosted,
		ledger.KeyContractAlreadyPosted, ledger.KeyContractNotPosted, ledger.KeySalaryAccountNameRequired,
		ledger.KeySalaryAccountNameDuplicate, ledger.KeySalaryAccountAccountRequired, ledger.KeySalaryAccountAccountUnknown,
		ledger.KeySalaryAccountAccountInvalid, ledger.KeySalaryAccountDirectionInvalid, ledger.KeySalaryAccountInUse,
		"contract_operation.amend", "contract_operation.other_payment", "operation.contract_other_payment",
		ledger.KeyContractTermsLocked, ledger.KeyContractWorkSalaryInvalid, ledger.KeyContractNotAmend, ledger.KeyContractAmendNoChanges,
		ledger.KeyContractAmendBeforeLast, ledger.KeyContractAmendNotLast, ledger.KeyContractDateEndBeforeOperations,
		ledger.KeyContractNotOtherPayment, ledger.KeyContractExpenseAccountRequired, ledger.KeyContractExpenseSameAsPayment,
		"testdata.contract_amend_salary", "testdata.deposit_amend_rate", "testdata.deposit_other_payment"}
	for _, lang := range i18n.Languages() {
		for _, k := range keys {
			if got := i18n.T(lang, k); got == k {
				t.Errorf("%s: key %q is not translated", lang, k)
			}
		}
	}
}

func TestContractNoDatabase(t *testing.T) {
	env := newTestEnv(t)
	ctx, svc := env.ctx, env.svc
	if _, err := svc.ListContracts(ctx, ledger.ContractFilter{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("ListContracts: err = %v", err)
	}
	if _, _, err := svc.CreateContract(ctx, ledger.ContractInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("CreateContract: err = %v", err)
	}
	if _, _, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("CreateStateOperation: err = %v", err)
	}
	if _, _, err := svc.UpdateStateOperation(ctx, 1, ledger.ContractStateOperationInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("UpdateStateOperation: err = %v", err)
	}
	if _, err := svc.DeleteContractBatch(ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("DeleteContractBatch: err = %v", err)
	}
	if _, _, err := svc.UnpostContractBatch(ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("UnpostContractBatch: err = %v", err)
	}
	if _, _, err := svc.CreatePayout(ctx, ledger.ContractPayoutInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("CreatePayout: err = %v", err)
	}
	if _, _, err := svc.PostContractBatch(ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("PostPayout: err = %v", err)
	}
	if _, err := svc.ListSalaryAccounts(ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("ListSalaryAccounts: err = %v", err)
	}
	if _, err := svc.ListContractKinds(ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("ListContractKinds: err = %v", err)
	}
}

// Справочные списки: виды, состояния и операции с названиями на языке БД.
func TestContractEnumLists(t *testing.T) {
	env := newContractEnv(t)
	kinds, err := env.svc.ListContractKinds(env.ctx)
	if err != nil || !reflect.DeepEqual(kinds, []ledger.ContractKind{{ID: "work", Label: "Work"}, {ID: "deposit", Label: "Bank deposit"},
		{ID: "loan", Label: "Bank loan"}}) {
		t.Errorf("kinds = %+v, err = %v", kinds, err)
	}
	states, err := env.svc.ListContractStates(env.ctx)
	if err != nil || !reflect.DeepEqual(states, []ledger.ContractState{{ID: "draft", Label: "Draft"}, {ID: "open", Label: "Open"},
		{ID: "closed", Label: "Closed"}}) {
		t.Errorf("states = %+v, err = %v", states, err)
	}
	ops, err := env.svc.ListContractOperations(env.ctx, ledger.ContractKindWork)
	if err != nil || !reflect.DeepEqual(ops, []ledger.ContractOperation{{ID: "open", Label: "Open"}, {ID: "close", Label: "Close"},
		{ID: "amend", Label: "Terms amendment"}, {ID: "payout", Label: "Payout"}}) {
		t.Errorf("operations = %+v, err = %v", ops, err)
	}
	ops, err = env.svc.ListContractOperations(env.ctx, ledger.ContractKindDeposit)
	if err != nil || !reflect.DeepEqual(ops, []ledger.ContractOperation{{ID: "open", Label: "Open"}, {ID: "close", Label: "Close"},
		{ID: "amend", Label: "Terms amendment"}, {ID: "topup", Label: "Top-up"}, {ID: "withdraw", Label: "Partial withdrawal"},
		{ID: "interest", Label: "Interest accrual"}, {ID: "other_payment", Label: "Other payment"}}) {
		t.Errorf("deposit operations = %+v, err = %v", ops, err)
	}
	ops, err = env.svc.ListContractOperations(env.ctx, ledger.ContractKindLoan)
	if err != nil || !reflect.DeepEqual(ops, []ledger.ContractOperation{{ID: "open", Label: "Open"}, {ID: "close", Label: "Close"},
		{ID: "amend", Label: "Terms amendment"}, {ID: "other_payment", Label: "Other payment"}, {ID: "drawdown", Label: "Loan drawdown"},
		{ID: "payment", Label: "Payment"}}) {
		t.Errorf("loan operations = %+v, err = %v", ops, err)
	}
	repayments, err := env.svc.ListContractRepaymentKinds(env.ctx)
	if err != nil || !reflect.DeepEqual(repayments, []ledger.ContractRepaymentKind{{ID: "equal", Label: "Equal installments"},
		{ID: "annuity", Label: "Annuity"}}) {
		t.Errorf("repayment kinds = %+v, err = %v", repayments, err)
	}
	if ops, err = env.svc.ListContractOperations(env.ctx, ""); err != nil || len(ops) != len(ledger.ContractOperations()) {
		t.Errorf("all operations = %+v, err = %v", ops, err)
	}
	if ops, err = env.svc.ListContractOperations(env.ctx, "unknown"); err != nil || len(ops) != 0 {
		t.Errorf("operations of an unknown kind = %+v, err = %v", ops, err)
	}
}

// Создание, чтение, изменение, список с фильтрами и удаление договора.
func TestContractCreateUpdateDeleteList(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	if c.ID == 0 || c.Counterparty.ID != env.cp || c.Counterparty.FullCode != "EMP" || c.Kind.ID != ledger.ContractKindWork ||
		c.Kind.Label != "Work" || c.State.ID != ledger.ContractDraft || c.State.Label != "Draft" || c.Currency.ID != "USD" ||
		c.Currency.Denom != 100 || c.DateStart != 20260101 || c.DateEnd != 20261231 || c.Note != "contract" || c.HasOperations {
		t.Errorf("contract = %+v", c)
	}
	got, err := env.svc.GetContract(env.ctx, c.ID)
	if err != nil || !reflect.DeepEqual(got, c) {
		t.Errorf("GetContract = %+v, err = %v", got, err)
	}
	if _, err = env.svc.GetContract(env.ctx, 999); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("unknown contract: err = %v", err)
	}
	// Изменение: даты необязательны.
	in := env.in()
	in.DateStart, in.DateEnd, in.Note = 0, 0, "changed"
	upd, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in)
	if err != nil || len(vs) > 0 || upd.DateStart != 0 || upd.DateEnd != 0 || upd.Note != "changed" || upd.State.ID != ledger.ContractDraft {
		t.Fatalf("update: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	if _, _, err = env.svc.UpdateContract(env.ctx, 999, in); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("update of an unknown contract: err = %v", err)
	}
	// Список с фильтрами: номер, вид, состояние, контрагент.
	other := env.newCounterparty("OTHER")
	in2 := env.in()
	in2.CounterpartyID = other
	c2, vs, err := env.svc.CreateContract(env.ctx, in2)
	if err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	env.postOp(c2, ledger.ContractOpOpen)
	ids := func(f ledger.ContractFilter) []ledger.ContractID {
		list, lerr := env.svc.ListContracts(env.ctx, f)
		if lerr != nil {
			t.Fatal(lerr)
		}
		var res []ledger.ContractID
		for _, x := range list {
			res = append(res, x.ID)
		}
		return res
	}
	for name, tc := range map[string]struct {
		f    ledger.ContractFilter
		want []ledger.ContractID
	}{
		"all (newest first)": {ledger.ContractFilter{}, []ledger.ContractID{c2.ID, c.ID}},
		"number":             {ledger.ContractFilter{Number: " " + itoa(int64(c2.ID)) + " "}, []ledger.ContractID{c2.ID}},
		"number no match":    {ledger.ContractFilter{Number: "99"}, nil},
		"kind":               {ledger.ContractFilter{Kind: ledger.ContractKindWork}, []ledger.ContractID{c2.ID, c.ID}},
		"unknown kind":       {ledger.ContractFilter{Kind: "x"}, nil},
		"state open":         {ledger.ContractFilter{State: ledger.ContractOpen}, []ledger.ContractID{c2.ID}},
		"state draft":        {ledger.ContractFilter{State: ledger.ContractDraft}, []ledger.ContractID{c.ID}},
		"counterparty":       {ledger.ContractFilter{Counterparty: env.cp}, []ledger.ContractID{c.ID}},
	} {
		if got := ids(tc.f); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: ids = %v, want %v", name, got, tc.want)
		}
	}
	// Удаление: договор без операций удаляется, с операциями - нет.
	if vs, err = env.svc.DeleteContract(env.ctx, c.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete: violations = %+v, err = %v", vs, err)
	}
	if _, err = env.svc.DeleteContract(env.ctx, c.ID); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("repeated delete: err = %v", err)
	}
	before := env.contractDump()
	vs, err = env.svc.DeleteContract(env.ctx, c2.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "delete with operations", vs, "id=error.contract_has_operations")
	if env.contractDump() != before {
		t.Error("rejected delete changed the database")
	}
}

// Нарушения ввода договора: обязательные поля, даты, неизвестные справочники; ничего не сохраняется.
func TestContractViolations(t *testing.T) {
	env := newContractEnv(t)
	before := env.contractDump()
	tests := []struct {
		name string
		edit func(*ledger.ContractInput)
		want []string
	}{
		{"empty", func(in *ledger.ContractInput) { *in = ledger.ContractInput{} },
			[]string{"counterparty_id=error.contract_counterparty_required", "kind_id=error.contract_kind_required",
				"currency_id=error.contract_currency_required"}},
		{"unknown refs", func(in *ledger.ContractInput) { in.CounterpartyID, in.Kind, in.Currency = 9999, "nope", "ZZZ" },
			[]string{"counterparty_id=error.contract_counterparty_unknown", "kind_id=error.contract_kind_unknown",
				"currency_id=error.contract_currency_unknown"}},
		{"dates", func(in *ledger.ContractInput) { in.DateStart, in.DateEnd = 20261231, 20260101 },
			[]string{"date_end=error.contract_dates_order"}},
		{"invalid date", func(in *ledger.ContractInput) { in.DateStart = 20260231 }, []string{"date_start=error.contract_date_invalid"}},
	}
	for _, tt := range tests {
		in := env.in()
		tt.edit(&in)
		_, vs, err := env.svc.CreateContract(env.ctx, in)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		wantKeys(t, tt.name, vs, tt.want...)
	}
	if env.contractDump() != before {
		t.Error("rejected contracts changed the database")
	}
}

// Вид и валюту договора нельзя менять, когда есть операции; остальное - можно.
func TestContractKindAndCurrencyLockedByOperations(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	in := env.in()
	in.Currency = "EUR"
	if upd, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in); err != nil || len(vs) > 0 || upd.Currency.ID != "EUR" {
		t.Fatalf("currency change without operations: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	in.Currency = "USD"
	if _, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	// Непроведенное открытие: договор в черновике, но операция у него уже есть.
	env.newOp(c, ledger.ContractOpOpen)
	in.Currency = "EUR"
	in.Note = "other"
	_, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "currency with operations", vs, "currency_id=error.contract_has_operations")
	in.Currency, in.Kind = "USD", "nope"
	_, vs, _ = env.svc.UpdateContract(env.ctx, c.ID, in)
	wantKeys(t, "kind with operations", vs, "kind_id=error.contract_has_operations", "kind_id=error.contract_kind_unknown")
	// Тот же вид и валюта, другое примечание и контрагент - допустимо.
	in = env.in()
	in.Note, in.CounterpartyID = "other", env.newCounterparty("EMP2")
	if upd, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in); err != nil || len(vs) > 0 || upd.Note != "other" || upd.State.ID != ledger.ContractDraft {
		t.Errorf("update with operations: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	// БД держит то же правило составными внешними ключами.
	if err = env.exec(`UPDATE contract_table SET currency_id = 'EUR' WHERE id = ?`, int64(c.ID)); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("currency change in SQL: err = %v, want a foreign key error", err)
	}
	if err = env.exec(`DELETE FROM contract_table WHERE id = ?`, int64(c.ID)); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("delete in SQL: err = %v, want a foreign key error", err)
	}
}

// Операции открытия и закрытия: создание непроведенными, чтение, изменение и удаление; договор не меняется, проводок нет.
func TestStateOperationCreateUpdateDelete(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	ledgerBatches := env.queryInt(`SELECT count(*) FROM ledger_batch`)
	b := env.newOp(c, ledger.ContractOpOpen)
	if b.ID == 0 || b.ContractID != c.ID || b.Operation.ID != ledger.ContractOpOpen || b.Operation.Label != "Open" ||
		b.DateTime != 20260102090000 || b.Note != "open" || b.Kind != ledger.ContractKindWork || b.Currency.ID != "USD" ||
		b.Account.ID != 0 || len(b.Lines) != 0 || b.Posted || b.BatchID != 0 || b.Net != 0 {
		t.Fatalf("state operation = %+v", b)
	}
	if got, _ := env.svc.GetContract(env.ctx, c.ID); got.State.ID != ledger.ContractDraft || !got.HasOperations {
		t.Errorf("contract after create = %+v: the state must not change, an unposted operation counts as operations", got)
	}
	// Дата по умолчанию - текущий момент.
	fixNow(t, time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC))
	d, vs, err := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpClose})
	if err != nil || len(vs) > 0 || d.DateTime != 20260506070809 || d.Operation.ID != ledger.ContractOpClose {
		t.Fatalf("default date: %+v, violations = %+v, err = %v", d, vs, err)
	}
	// Изменение: дата-время и примечание; операция и договор не меняются.
	upd, vs, err := env.svc.UpdateStateOperation(env.ctx, b.ID, ledger.ContractStateOperationInput{ContractID: 999,
		Operation: ledger.ContractOpClose, DateTime: 20260201000000, Note: "changed"})
	if err != nil || len(vs) > 0 || upd.ID != b.ID || upd.ContractID != c.ID || upd.Operation.ID != ledger.ContractOpOpen ||
		upd.DateTime != 20260201000000 || upd.Note != "changed" || upd.Posted {
		t.Fatalf("update: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	if _, _, err = env.svc.UpdateStateOperation(env.ctx, 9999, ledger.ContractStateOperationInput{}); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("update of an unknown operation: err = %v", err)
	}
	if _, _, err = env.svc.UpdateStateOperation(env.ctx, 0, ledger.ContractStateOperationInput{}); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("update of operation 0: err = %v", err)
	}
	// Удаление: любая непроведенная операция; повтор - неизвестный id.
	for _, id := range []ledger.ContractBatchID{b.ID, d.ID} {
		if vs, err = env.svc.DeleteContractBatch(env.ctx, id); err != nil || len(vs) > 0 {
			t.Errorf("delete %d: violations = %+v, err = %v", id, vs, err)
		}
	}
	if _, err = env.svc.DeleteContractBatch(env.ctx, b.ID); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("repeated delete: err = %v", err)
	}
	if got, _ := env.svc.GetContract(env.ctx, c.ID); got.HasOperations {
		t.Error("the contract must have no operations after the deletes")
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_batch`); got != ledgerBatches {
		t.Errorf("state operations created ledger batches: %d, want %d", got, ledgerBatches)
	}
}

// Нарушения создания и изменения операции открытия и закрытия: ничего не сохраняется.
func TestStateOperationViolations(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	p := env.newP(env.payoutIn(env.openC()))
	before := env.contractDump()
	for name, tc := range map[string]struct {
		in   ledger.ContractStateOperationInput
		want []string
	}{
		"bad date":     {ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpOpen, DateTime: 5}, []string{"date_time=error.contract_date_invalid"}},
		"payout":       {ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpPayout}, []string{"operation_id=error.contract_not_state_operation"}},
		"unknown":      {ledger.ContractStateOperationInput{ContractID: c.ID, Operation: "nope"}, []string{"operation_id=error.contract_not_state_operation"}},
		"empty":        {ledger.ContractStateOperationInput{ContractID: c.ID}, []string{"operation_id=error.contract_not_state_operation"}},
		"bad and open": {ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpClose, DateTime: 1}, []string{"date_time=error.contract_date_invalid"}},
	} {
		_, vs, err := env.svc.CreateStateOperation(env.ctx, tc.in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantKeys(t, name, vs, tc.want...)
	}
	if _, _, err := env.svc.CreateStateOperation(env.ctx, ledger.ContractStateOperationInput{ContractID: 9999, Operation: ledger.ContractOpOpen}); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("unknown contract: err = %v", err)
	}
	// Вид договора, не допускающий операцию (БД отклоняет другой вид внешним ключом, код - раньше).
	if !ledger.ContractKindWork.AllowsOperation(ledger.ContractOpOpen) {
		t.Fatal("test precondition: the work kind allows opening")
	}
	// Выплата не меняется как операция открытия.
	_, vs, err := env.svc.UpdateStateOperation(env.ctx, p.ID, ledger.ContractStateOperationInput{DateTime: inventDT})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "update a payout as a state operation", vs, "id=error.contract_not_state_operation")
	// Выплата не меняется как открытие, а открытие - как выплата.
	st := env.newOp(c, ledger.ContractOpClose)
	_, vs, _ = env.svc.UpdatePayout(env.ctx, st.ID, ledger.ContractPayoutInput{DateTime: inventDT})
	wantKeys(t, "update a state operation as a payout", vs, "id=error.contract_not_payout")
	before2 := env.contractDump()
	if before2 == before {
		t.Error("the valid operation was not saved")
	}
	// Дата по умолчанию заменяется только нулем: некорректная дата при изменении - нарушение.
	_, vs, _ = env.svc.UpdateStateOperation(env.ctx, st.ID, ledger.ContractStateOperationInput{DateTime: 7})
	wantKeys(t, "update with a bad date", vs, "date_time=error.contract_date_invalid")
	if env.contractDump() != before2 {
		t.Error("rejected updates changed the database")
	}
}

// Проведение и отмена проведения открытия и закрытия: переходы состояния, отказы, проводок главной книги нет.
func TestStateOperationPostUnpost(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	ledgerBatches := env.queryInt(`SELECT count(*) FROM ledger_batch`)
	state := func() ledger.ContractStateID {
		got, err := env.svc.GetContract(env.ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.State.ID
	}
	post := func(id ledger.ContractBatchID) ([]ledger.Violation, ledger.ContractBatch) {
		b, vs, err := env.svc.PostContractBatch(env.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return vs, b
	}
	unpost := func(id ledger.ContractBatchID) []ledger.Violation {
		_, vs, err := env.svc.UnpostContractBatch(env.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	opening, closing := env.newOp(c, ledger.ContractOpOpen), env.newOp(c, ledger.ContractOpClose)
	// Закрыть и отменить непроведенное нельзя, пока договор в черновике.
	before := env.contractDump()
	vs, _ := post(closing.ID)
	wantKeys(t, "close a draft", vs, "id=error.contract_not_open")
	wantKeys(t, "unpost an unposted opening", unpost(opening.ID), "id=error.contract_not_posted")
	if env.contractDump() != before {
		t.Error("rejected posting changed the database")
	}
	// Открытие: draft -> open.
	vs, b := post(opening.ID)
	if len(vs) > 0 || !b.Posted || b.BatchID != 0 || state() != ledger.ContractOpen {
		t.Fatalf("post opening: %+v, violations = %+v, state = %s", b, vs, state())
	}
	if env.queryInt(`SELECT posted FROM contract_batch WHERE id = ?`, int64(opening.ID)) != 1 {
		t.Error("posted column was not set")
	}
	vs, _ = post(opening.ID)
	wantKeys(t, "post twice", vs, "id=error.contract_already_posted")
	// Второе открытие: договор уже не в черновике.
	again := env.newOp(c, ledger.ContractOpOpen)
	vs, _ = post(again.ID)
	wantKeys(t, "open when not a draft", vs, "id=error.contract_not_draft")
	// Закрытие: open -> closed.
	if vs, b = post(closing.ID); len(vs) > 0 || !b.Posted || state() != ledger.ContractClosed {
		t.Fatalf("post closing: %+v, violations = %+v, state = %s", b, vs, state())
	}
	again2 := env.newOp(c, ledger.ContractOpClose)
	vs, _ = post(again2.ID)
	wantKeys(t, "close when not open", vs, "id=error.contract_not_open")
	// Отмена открытия закрытого договора запрещена.
	wantKeys(t, "unpost opening of a closed contract", unpost(opening.ID), "id=error.contract_closed")
	if state() != ledger.ContractClosed {
		t.Errorf("state = %s after a refused unpost", state())
	}
	// Отмена закрытия: closed -> open; затем отмена открытия: open -> draft.
	if vs = unpost(closing.ID); len(vs) > 0 || state() != ledger.ContractOpen {
		t.Fatalf("unpost closing: violations = %+v, state = %s", vs, state())
	}
	wantKeys(t, "unpost closing twice", unpost(closing.ID), "id=error.contract_not_posted")
	if vs = unpost(opening.ID); len(vs) > 0 || state() != ledger.ContractDraft {
		t.Fatalf("unpost opening: violations = %+v, state = %s", vs, state())
	}
	got, _ := env.svc.GetContractBatch(env.ctx, opening.ID)
	if got.Posted || got.BatchID != 0 {
		t.Errorf("opening after unpost = %+v", got)
	}
	// Закрытие с отмененным закрытием: договор не закрыт - отменять нечего (проведенного закрытия нет).
	if _, _, err := env.svc.PostContractBatch(env.ctx, 9999); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("post of an unknown operation: err = %v", err)
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_batch`); got != ledgerBatches {
		t.Errorf("state operations created ledger batches: %d, want %d", got, ledgerBatches)
	}
	if env.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		t.Error("auto bypass was left enabled")
	}
}

// Отмена открытия запрещена, пока есть проведенные выплаты; после отмены их проведения - разрешена. Непроведенные
// выплаты не мешают.
func TestUnpostOpeningWithPostedPayouts(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	opening := env.newOp(c, ledger.ContractOpOpen)
	if _, vs, err := env.svc.PostContractBatch(env.ctx, opening.ID); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	draft := env.newP(env.payoutIn(c))
	posted := env.postP(env.newP(env.payoutIn(c)).ID)
	before := env.contractDump()
	_, vs, err := env.svc.UnpostContractBatch(env.ctx, opening.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "unpost opening with a posted payout", vs, "id=error.contract_has_posted_operations")
	if env.contractDump() != before {
		t.Error("rejected unpost changed the database")
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, posted.ID); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	un, vs, err := env.svc.UnpostContractBatch(env.ctx, opening.ID)
	if err != nil || len(vs) > 0 || un.Posted {
		t.Fatalf("unpost opening: %+v, violations = %+v, err = %v", un, vs, err)
	}
	if got, _ := env.svc.GetContract(env.ctx, c.ID); got.State.ID != ledger.ContractDraft {
		t.Errorf("state = %s, want draft", got.State.ID)
	}
	// Выплату нельзя разнести по договору в черновике, а непроведенная выплата остается.
	_, vs, _ = env.svc.PostContractBatch(env.ctx, draft.ID)
	wantKeys(t, "post a payout for a draft contract", vs, "id=error.contract_not_open")
}

// Проведенные открытие и закрытие не меняются и не удаляются ни кодом, ни БД (триггеры); posted и ledger_batch_id
// ставит только проведение.
func TestPostedStateOperationImmutable(t *testing.T) {
	env := newContractEnv(t)
	c := env.newC()
	env.postOp(c, ledger.ContractOpOpen)
	posted := env.queryInt(`SELECT id FROM contract_batch WHERE posted = 1`)
	un := env.newOp(c, ledger.ContractOpClose)
	draftPayout := env.newP(env.payoutIn(c))
	before := env.contractDump()
	_, vs, err := env.svc.UpdateStateOperation(env.ctx, ledger.ContractBatchID(posted), ledger.ContractStateOperationInput{DateTime: inventDT})
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "update a posted operation", vs, "id=error.contract_posted")
	if vs, err = env.svc.DeleteContractBatch(env.ctx, ledger.ContractBatchID(posted)); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "delete a posted operation", vs, "id=error.contract_posted")
	for name, tc := range map[string]struct{ query, part string }{
		"note":            {`UPDATE contract_batch SET note = 'x' WHERE id = ` + itoa(posted), "posted contract operation"},
		"date":            {`UPDATE contract_batch SET date_time = 20260101000000 WHERE id = ` + itoa(posted), "posted contract operation"},
		"delete":          {`DELETE FROM contract_batch WHERE id = ` + itoa(posted), "posted contract operation"},
		"unpost in SQL":   {`UPDATE contract_batch SET posted = 0 WHERE id = ` + itoa(posted), "only by posting"},
		"post in SQL":     {`UPDATE contract_batch SET posted = 1 WHERE id = ` + itoa(int64(un.ID)), "only by posting"},
		"insert posted":   {`INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, posted) VALUES (` + itoa(int64(c.ID)) + `, 'work', 'USD', 'close', 1)`, "posted contract operation"},
		"ledger batch":    {`UPDATE contract_batch SET ledger_batch_id = 1 WHERE id = ` + itoa(int64(un.ID)), "only by posting"},
		"invalid flag":    {`UPDATE contract_batch SET posted = 2 WHERE id = ` + itoa(int64(un.ID)), "only by posting"},
		"line of the op":  {`INSERT INTO contract_trans (batch_id, currency_id, account_id, amount, line_no) VALUES (` + itoa(int64(un.ID)) + `, 'USD', ` + itoa(int64(env.sal)) + `, -1, 0)`, "an opening, a closing or an amendment has no lines"},
		"account on open": {`UPDATE contract_batch SET account_id = ` + itoa(int64(env.pay)) + ` WHERE id = ` + itoa(int64(un.ID)), "CHECK"},
	} {
		if err := env.exec(tc.query); err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Errorf("%s: err = %v, want it to contain %q", name, err, tc.part)
		}
	}
	// Значения posted и ledger_batch_id выплаты согласованы: CHECK не дает разнести без ссылки и наоборот (даже при обходе).
	if err := env.execBypass(`UPDATE contract_batch SET posted = 1 WHERE id = ` + itoa(int64(draftPayout.ID))); err == nil ||
		!strings.Contains(err.Error(), "CHECK") {
		t.Errorf("payout posted without a ledger batch: err = %v", err)
	}
	if got := env.contractDump(); got != before {
		t.Errorf("rejected changes damaged the contracts: %q, want %q", got, before)
	}
}

// Фильтр списка операций по номеру; у выплаты номер - id операции.
func TestContractBatchListFilters(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.newP(env.payoutIn(c))
	c2 := env.openC()
	p2 := env.newP(env.payoutIn(c2))
	count := func(f ledger.ContractBatchFilter) int {
		list, err := env.svc.ListContractBatches(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if got := count(ledger.ContractBatchFilter{}); got != 4 {
		t.Errorf("all operations = %d, want 4", got)
	}
	if got := count(ledger.ContractBatchFilter{Contract: c.ID}); got != 2 {
		t.Errorf("operations of the first contract = %d, want 2", got)
	}
	if got := count(ledger.ContractBatchFilter{Contract: c2.ID, Number: itoa(int64(p2.ID))}); got != 1 {
		t.Errorf("operations by number = %d, want 1", got)
	}
	if got := count(ledger.ContractBatchFilter{Contract: c.ID, Number: itoa(int64(p2.ID))}); got != 0 {
		t.Errorf("operations of another contract by number = %d, want 0", got)
	}
	if _, err := env.svc.GetContractBatch(env.ctx, p.ID); err != nil {
		t.Error(err)
	}
	if _, err := env.svc.GetContractBatch(env.ctx, 9999); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("unknown operation: err = %v", err)
	}
}

// Создание и чтение выплаты: знак суммы по направлению вида, счет строки копируется из справочника, нетто.
func TestPayoutCreateRead(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	in := env.payoutIn(c)
	in.Lines[1].AccountID = env.pay // счет строки меняется вместо счета справочника
	p := env.newP(in)
	if p.ID == 0 || p.ContractID != c.ID || p.Operation.ID != ledger.ContractOpPayout || p.Operation.Label != "Payout" ||
		p.DateTime != inventDT || p.Note != "payout" || p.Account.ID != env.pay || p.Account.Currency.ID != "USD" ||
		p.Currency.ID != "USD" || p.Posted || p.BatchID != 0 || p.Net != 900 || len(p.Lines) != 3 {
		t.Fatalf("payout = %+v", p)
	}
	want := []struct {
		salary  ledger.SalaryAccountID
		account ledger.AccountID
		amount  ledger.Amount
		dir     ledger.SalaryDirection
	}{{env.wage, env.sal, -1000, ledger.SalaryAccrual}, {env.bonus, env.pay, -200, ledger.SalaryAccrual},
		{env.taxKind, env.tax, 300, ledger.SalaryDeduction}}
	for i, w := range want {
		l := p.Lines[i]
		if l.SalaryAccount.ID != w.salary || l.Account.ID != w.account || l.Amount != w.amount || l.SalaryAccount.Direction != w.dir ||
			l.Positive() != in.Lines[i].Amount || l.Account.Currency.Denom != 100 {
			t.Errorf("line %d = %+v, want %+v", i, l, w)
		}
	}
	if got := env.queryStr(`SELECT group_concat(line_no || ':' || currency_id || ':' || amount) FROM (SELECT * FROM contract_trans ORDER BY id)`); got != "0:USD:-1000,1:USD:-200,2:USD:300" {
		t.Errorf("stored lines = %q", got)
	}
	// Дата по умолчанию - текущий момент; счет выплаты и счета строк могут отсутствовать на черновике.
	fixNow(t, time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC))
	d := env.newP(ledger.ContractPayoutInput{ContractID: c.ID})
	if d.DateTime != 20260506070809 || d.Account.ID != 0 || len(d.Lines) != 0 || d.Net != 0 {
		t.Errorf("empty draft = %+v", d)
	}
}

// Изменение выплаты заменяет строки целиком; удаление выплаты удаляет строки.
func TestPayoutUpdateDelete(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.newP(env.payoutIn(c))
	in := ledger.ContractPayoutInput{ContractID: 12345, DateTime: 20260401000000, Note: "changed", AccountID: env.pay,
		Lines: []ledger.ContractPayoutLineInput{{SalaryAccountID: env.bonus, Amount: 77}}}
	upd, vs, err := env.svc.UpdatePayout(env.ctx, p.ID, in)
	if err != nil || len(vs) > 0 {
		t.Fatalf("update: violations = %+v, err = %v", vs, err)
	}
	if upd.ID != p.ID || upd.ContractID != c.ID || upd.Note != "changed" || upd.DateTime != 20260401000000 || len(upd.Lines) != 1 ||
		upd.Lines[0].Amount != -77 || upd.Net != 77 {
		t.Errorf("updated payout = %+v", upd)
	}
	if got := env.queryInt(`SELECT count(*) FROM contract_trans`); got != 1 {
		t.Errorf("lines after update = %d, want 1", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM contract_salary_trans`); got != 1 {
		t.Errorf("salary lines after update = %d, want 1", got)
	}
	if _, _, err = env.svc.UpdatePayout(env.ctx, 9999, in); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("update of an unknown payout: err = %v", err)
	}
	if vs, err = env.svc.DeleteContractBatch(env.ctx, p.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete: violations = %+v, err = %v", vs, err)
	}
	if got := env.queryInt(`SELECT count(*) FROM contract_trans`) + env.queryInt(`SELECT count(*) FROM contract_salary_trans`); got != 0 {
		t.Errorf("lines left after delete = %d", got)
	}
	if _, err = env.svc.DeleteContractBatch(env.ctx, p.ID); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("repeated delete: err = %v", err)
	}
}

// Правила создания выплаты: договор открыт, поля строк, счета и валюта; при нарушениях ничего не сохраняется.
func TestPayoutViolations(t *testing.T) {
	env := newContractEnv(t)
	draft := env.newC()
	c := env.openC()
	before := env.contractDump()
	// Черновик договора: выплата не создается.
	_, vs, err := env.svc.CreatePayout(env.ctx, env.payoutIn(draft))
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "draft contract", vs, "id=error.contract_not_open")
	if _, _, err = env.svc.CreatePayout(env.ctx, ledger.ContractPayoutInput{ContractID: 9999}); !errors.Is(err, ErrContractNotFound) {
		t.Errorf("unknown contract: err = %v", err)
	}
	virtual := ledger.AccountID(env.virtualAccount())
	trading := ledger.AccountID(env.tradingAccount())
	tests := []struct {
		name string
		edit func(*ledger.ContractPayoutInput)
		want []string
	}{
		{"bad date", func(in *ledger.ContractPayoutInput) { in.DateTime = 7 }, []string{"date_time=error.contract_date_invalid"}},
		{"unknown payout account", func(in *ledger.ContractPayoutInput) { in.AccountID = 9999 }, []string{"account_id=error.contract_account_unknown"}},
		{"virtual payout account", func(in *ledger.ContractPayoutInput) { in.AccountID = virtual }, []string{"account_id=error.contract_account_invalid"}},
		{"trading payout account", func(in *ledger.ContractPayoutInput) { in.AccountID = trading }, []string{"account_id=error.contract_account_invalid"}},
		{"payout account currency", func(in *ledger.ContractPayoutInput) { in.AccountID = env.eur },
			[]string{"account_id=error.contract_account_currency_mismatch"}},
		{"salary account missing", func(in *ledger.ContractPayoutInput) { in.Lines[0].SalaryAccountID = 0 },
			[]string{"lines[0].salary_account_id=error.contract_line_salary_account_required"}},
		{"salary account unknown", func(in *ledger.ContractPayoutInput) { in.Lines[1].SalaryAccountID = 9999 },
			[]string{"lines[1].salary_account_id=error.contract_line_salary_account_unknown"}},
		{"zero amount", func(in *ledger.ContractPayoutInput) { in.Lines[0].Amount = 0 }, []string{"lines[0].amount=error.contract_line_amount_invalid"}},
		{"negative amount", func(in *ledger.ContractPayoutInput) { in.Lines[2].Amount = -5 }, []string{"lines[2].amount=error.contract_line_amount_invalid"}},
		{"line account unknown", func(in *ledger.ContractPayoutInput) { in.Lines[0].AccountID = 9999 },
			[]string{"lines[0].account_id=error.contract_account_unknown"}},
		{"line account virtual", func(in *ledger.ContractPayoutInput) { in.Lines[1].AccountID = virtual },
			[]string{"lines[1].account_id=error.contract_account_invalid"}},
		{"line account currency", func(in *ledger.ContractPayoutInput) { in.Lines[2].AccountID = env.eur },
			[]string{"lines[2].account_id=error.contract_account_currency_mismatch"}},
		{"sum overflow", func(in *ledger.ContractPayoutInput) {
			in.Lines = []ledger.ContractPayoutLineInput{{SalaryAccountID: env.wage, Amount: 1 << 62},
				{SalaryAccountID: env.wage, Amount: 1 << 62}, {SalaryAccountID: env.wage, Amount: 1 << 62}}
		}, []string{"lines[2].amount=error.contract_line_amount_invalid"}},
	}
	for _, tt := range tests {
		in := env.payoutIn(c)
		tt.edit(&in)
		_, vs, err = env.svc.CreatePayout(env.ctx, in)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		wantKeys(t, tt.name, vs, tt.want...)
	}
	// Справочник в другой валюте: счет строки по умолчанию не подходит, пока не указан другой.
	eurSal := env.createOK(ledger.AccountInput{Code: "ESAL", Name: "ESAL", Currency: "EUR", Kind: ledger.KindIncome}).ID
	eurKind := env.newSalary("Euro", eurSal, ledger.SalaryAccrual, 0)
	in := env.payoutIn(c)
	in.Lines[0].SalaryAccountID = eurKind
	_, vs, _ = env.svc.CreatePayout(env.ctx, in)
	wantKeys(t, "salary account currency", vs, "lines[0].account_id=error.contract_account_currency_mismatch")
	in.Lines[0].AccountID = env.sal
	if _, vs, err = env.svc.CreatePayout(env.ctx, in); err != nil || len(vs) > 0 {
		t.Errorf("override of the salary account: violations = %+v, err = %v", vs, err)
	}
	if env.contractDump() == before {
		t.Error("the valid payout was not saved")
	}
	// Обновление не требует открытого договора, но сохраняет те же проверки.
	p := env.newP(env.payoutIn(c))
	in = env.payoutIn(c)
	in.Lines[0].Amount = 0
	_, vs, _ = env.svc.UpdatePayout(env.ctx, p.ID, in)
	wantKeys(t, "update", vs, "lines[0].amount=error.contract_line_amount_invalid")
	if got, _ := env.svc.GetContractBatch(env.ctx, p.ID); !reflect.DeepEqual(got, p) {
		t.Error("rejected update changed the payout")
	}
}

// БД сама отклоняет строки и счета выплаты в другой валюте и неподходящие счета (составные внешние ключи, триггеры).
func TestPayoutDatabaseConstraints(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.newP(env.payoutIn(c))
	d := env.newP(ledger.ContractPayoutInput{ContractID: c.ID})
	history := int64(env.newOp(c, ledger.ContractOpClose).ID) // непроведенное закрытие
	before := env.contractDump()
	postedOp := env.queryInt(`SELECT min(id) FROM contract_batch`) // проведенное открытие
	virtual, trading := env.virtualAccount(), env.tradingAccount()
	insTrans := `INSERT INTO contract_trans (batch_id, currency_id, account_id, amount, line_no) VALUES (?, ?, ?, ?, 9)`
	tests := []struct {
		name    string
		query   string
		args    []any
		wantErr string
	}{
		{"line currency differs from the operation", insTrans, []any{int64(d.ID), "EUR", int64(env.eur), 5}, "FOREIGN KEY"},
		{"line account currency differs", insTrans, []any{int64(d.ID), "USD", int64(env.eur), 5}, "FOREIGN KEY"},
		{"line account is virtual", insTrans, []any{int64(d.ID), "USD", virtual, 5}, "virtual or trading"},
		{"line account is trading", insTrans, []any{int64(d.ID), "USD", trading, 5}, "virtual or trading"},
		{"zero line amount", insTrans, []any{int64(d.ID), "USD", int64(env.sal), 0}, "CHECK"},
		{"line of a state operation", insTrans, []any{history, "USD", int64(env.sal), 5}, "an opening, a closing or an amendment has no lines"},
		{"payout account currency differs", `UPDATE contract_batch SET account_id = ? WHERE id = ?`, []any{int64(env.eur), int64(d.ID)}, "FOREIGN KEY"},
		{"payout account is virtual", `UPDATE contract_batch SET account_id = ? WHERE id = ?`, []any{virtual, int64(d.ID)}, "virtual or trading"},
		{"payout account on a state operation", `UPDATE contract_batch SET account_id = ? WHERE id = ?`, []any{int64(env.pay), history}, "CHECK"},
		{"payout account on a posted state operation", `UPDATE contract_batch SET account_id = ? WHERE id = ?`, []any{int64(env.pay), postedOp}, "posted"},
		{"line of a posted state operation", insTrans, []any{postedOp, "USD", int64(env.sal), 5}, "posted"},
		{"operation of another contract kind", `INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id) VALUES (?, 'other', 'USD', 'payout')`,
			[]any{int64(c.ID)}, "FOREIGN KEY"},
		{"operation not allowed for the kind", `INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id) VALUES (?, 'work', 'USD', 'nope')`,
			[]any{int64(c.ID)}, "FOREIGN KEY"},
		{"operation currency differs from the contract", `INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id) VALUES (?, 'work', 'EUR', 'payout')`,
			[]any{int64(c.ID)}, "FOREIGN KEY"},
		{"account on an opening", `INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, account_id) VALUES (?, 'work', 'USD', 'open', ?)`,
			[]any{int64(c.ID), int64(env.pay)}, "CHECK"},
		{"salary sign mismatch", `INSERT INTO contract_salary_trans (trans_id, salary_account_id) VALUES (?, ?)`,
			[]any{p.Lines[0].ID, int64(env.taxKind)}, "sign"},
		{"salary account of another direction update", `UPDATE contract_salary_trans SET salary_account_id = ? WHERE trans_id = ?`,
			[]any{int64(env.taxKind), p.Lines[0].ID}, "sign"},
		{"virtual salary account", `INSERT INTO contract_salary_account (name, account_id, currency_id, direction) VALUES ('v', ?, 'USD', 'accrual')`,
			[]any{virtual}, "virtual or trading"},
		{"salary direction", `INSERT INTO contract_salary_account (name, account_id, currency_id, direction) VALUES ('v', ?, 'USD', 'x')`,
			[]any{int64(env.sal)}, "CHECK"},
		{"salary name duplicate", `INSERT INTO contract_salary_account (name, account_id, currency_id, direction) VALUES ('Wage', ?, 'USD', 'accrual')`,
			[]any{int64(env.sal)}, "UNIQUE"},
		{"end before start", `UPDATE contract_table SET date_start = 20260201, date_end = 20260101 WHERE id = ?`, []any{int64(c.ID)}, "CHECK"},
		{"bad date", `UPDATE contract_table SET date_start = 5 WHERE id = ?`, []any{int64(c.ID)}, "CHECK"},
		{"unknown state", `UPDATE contract_table SET state_id = 'x' WHERE id = ?`, []any{int64(c.ID)}, "FOREIGN KEY"},
	}
	for _, tt := range tests {
		if err := env.exec(tt.query, tt.args...); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("%s: err = %v, want it to contain %q", tt.name, err, tt.wantErr)
		}
	}
	// Вид счета, указанного в договорах, нельзя сделать виртуальным или торговым.
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.tax)); err == nil {
		t.Error("an account used in a contract was made virtual")
	}
	if env.contractDump() != before {
		t.Error("rejected statements changed the database")
	}
}

// Разноска: проводки по строкам и нетто на счет выплаты, баланс, проведение, примечание, остатки счетов.
func TestPayoutPostPlanAndLedger(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.postP(env.newP(env.payoutIn(c)).ID)
	b := env.batchOf(p.BatchID)
	if !b.Posted || b.Operation.ID != ledger.ContractWorkPayout || !b.Operation.IsAuto || b.DateTime != inventDT ||
		b.Notes != "№"+itoa(int64(p.ID))+" payout" {
		t.Errorf("ledger batch = %+v", b)
	}
	if len(b.Lines) != 4 {
		t.Fatalf("entries = %+v, want 4", b.Lines)
	}
	want := []struct {
		acc    ledger.AccountID
		amount ledger.Amount
		cp     ledger.CounterpartyID
	}{{env.sal, -1000, env.cp}, {env.sal, -200, env.cp}, {env.tax, 300, env.cpTax}, {env.pay, 900, 0}}
	var sum ledger.Amount
	for i, w := range want {
		if l := b.Lines[i]; l.AccountID != w.acc || l.Amount != w.amount || l.Currency.ID != "USD" || l.Counterparty.ID != w.cp {
			t.Errorf("entry %d = %+v, want %+v", i, l, w)
		}
		sum += b.Lines[i].Amount
	}
	if sum != 0 {
		t.Errorf("entries are unbalanced: %d", sum)
	}
	for acc, bal := range map[ledger.AccountID]int64{env.sal: -1200, env.tax: 300, env.pay: 900} {
		if got := env.balance(acc); got != bal {
			t.Errorf("balance of %d = %d, want %d", acc, got, bal)
		}
	}
	if p.Net != 900 || !p.Posted || p.BatchID != b.ID {
		t.Errorf("posted payout = %+v", p)
	}
	if _, vs, _ := env.svc.PostContractBatch(env.ctx, p.ID); len(vs) != 1 || vs[0].Key != ledger.KeyContractAlreadyPosted {
		t.Errorf("repeated post: violations = %+v", vs)
	}
	// Состояние договора разноска не меняет.
	if got, _ := env.svc.GetContract(env.ctx, c.ID); got.State.ID != ledger.ContractOpen {
		t.Errorf("contract state = %s", got.State.ID)
	}
}

// glCounterparties возвращает контрагентов проводок операции главной книги выплаты p по счетам (в порядке проводок).
func (e *contractEnv) glCounterparties(p ledger.ContractBatch) map[ledger.AccountID][]ledger.CounterpartyID {
	e.t.Helper()
	res := map[ledger.AccountID][]ledger.CounterpartyID{}
	for _, l := range e.batchOf(p.BatchID).Lines {
		res[l.AccountID] = append(res[l.AccountID], l.Counterparty.ID)
	}
	return res
}

// Контрагент ставится только в проводки по счетам с признаком "вести по контрагентам": начисления - работодатель
// (контрагент договора), удержание - налоговая служба (контрагент вида); по счету выплаты без признака - пусто.
func TestPayoutPostStampsCounterparty(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.postP(env.newP(env.payoutIn(c)).ID)
	want := map[ledger.AccountID][]ledger.CounterpartyID{env.sal: {env.cp, env.cp}, env.tax: {env.cpTax}, env.pay: {0}}
	if got := env.glCounterparties(p); !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
}

// Контрагент строки выбирается при сохранении: заданный в строке, иначе контрагента вида, иначе контрагента договора;
// выбранное значение хранится в строке.
func TestPayoutLineCounterpartyResolution(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	other := env.newCounterparty("OTHER")
	in := env.payoutIn(c)
	in.Lines = []ledger.ContractPayoutLineInput{
		{SalaryAccountID: env.wage, Amount: 1000, CounterpartyID: other},        // заданный в строке
		{SalaryAccountID: env.bonus, Amount: 200},                               // вид без контрагента: договор
		{SalaryAccountID: env.taxKind, Amount: 100},                             // контрагент вида
		{SalaryAccountID: env.taxKind, Amount: 50, CounterpartyID: other},       // строка важнее вида
		{SalaryAccountID: env.plainKind, Amount: 10, CounterpartyID: env.cpTax}, // счет без признака: хранится, в проводку не идет
	}
	b := env.newP(in)
	var got []ledger.CounterpartyID
	for _, l := range b.Lines {
		got = append(got, l.Counterparty.ID)
	}
	if want := []ledger.CounterpartyID{other, env.cp, env.cpTax, other, env.cpTax}; !reflect.DeepEqual(got, want) {
		t.Errorf("stored counterparties = %v, want %v", got, want)
	}
	if b.Lines[0].Counterparty.FullCode != "OTHER" || b.Lines[0].Counterparty.Name == "" {
		t.Errorf("counterparty ref = %+v", b.Lines[0].Counterparty)
	}
	// Обновление выплаты пересчитывает контрагентов строк.
	in.Lines = in.Lines[1:3]
	b, vs, err := env.svc.UpdatePayout(env.ctx, b.ID, in)
	if err != nil || len(vs) > 0 || len(b.Lines) != 2 || b.Lines[0].Counterparty.ID != env.cp || b.Lines[1].Counterparty.ID != env.cpTax {
		t.Fatalf("update: lines = %+v, violations = %+v, err = %v", b.Lines, vs, err)
	}
	// В проводку по счету без признака контрагент строки не попадает.
	in.Lines = []ledger.ContractPayoutLineInput{{SalaryAccountID: env.wage, Amount: 1000},
		{SalaryAccountID: env.plainKind, Amount: 10, CounterpartyID: other}}
	p := env.postP(env.newP(in).ID)
	if got, want := env.glCounterparties(p), map[ledger.AccountID][]ledger.CounterpartyID{env.sal: {env.cp}, env.plain: {0},
		env.pay: {0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
}

// Неизвестный контрагент строки - нарушение lines[i].counterparty_id; ничего не сохраняется.
func TestPayoutLineCounterpartyUnknown(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	in := env.payoutIn(c)
	in.Lines[1].CounterpartyID = 9999
	in.Lines[2].CounterpartyID = 8888
	before := env.contractDump()
	_, vs, err := env.svc.CreatePayout(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "create", vs, "lines[1].counterparty_id=error.contract_line_counterparty_unknown",
		"lines[2].counterparty_id=error.contract_line_counterparty_unknown")
	if len(vs) > 0 && vs[0].Params["id"] != "9999" {
		t.Errorf("params = %v", vs[0].Params)
	}
	if after := env.contractDump(); after != before {
		t.Errorf("database changed after rejected payout:\n%s\n%s", before, after)
	}
	good := env.newP(env.payoutIn(c))
	_, vs, err = env.svc.UpdatePayout(env.ctx, good.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "update", vs, "lines[1].counterparty_id=error.contract_line_counterparty_unknown",
		"lines[2].counterparty_id=error.contract_line_counterparty_unknown")
}

// Контрагент копируется в строку: изменение вида начисления позже не меняет сохраненные строки и проводки.
func TestPayoutLineCounterpartyIsCopied(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	b := env.newP(env.payoutIn(c))
	other := env.newCounterparty("OTHER")
	if _, vs, err := env.svc.UpdateSalaryAccount(env.ctx, env.taxKind, ledger.SalaryAccountInput{Name: "Tax", AccountID: env.tax,
		Direction: ledger.SalaryDeduction, CounterpartyID: other}); err != nil || len(vs) > 0 {
		t.Fatalf("update salary account: violations = %+v, err = %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateSalaryAccount(env.ctx, env.wage, ledger.SalaryAccountInput{Name: "Wage", AccountID: env.sal,
		Direction: ledger.SalaryAccrual, CounterpartyID: other}); err != nil || len(vs) > 0 {
		t.Fatalf("update salary account: violations = %+v, err = %v", vs, err)
	}
	got, err := env.svc.GetContractBatch(env.ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Lines, b.Lines) {
		t.Errorf("lines changed after the reference edit: %+v, want %+v", got.Lines, b.Lines)
	}
	p := env.postP(b.ID)
	want := map[ledger.AccountID][]ledger.CounterpartyID{env.sal: {env.cp, env.cp}, env.tax: {env.cpTax}, env.pay: {0}}
	if got := env.glCounterparties(p); !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
	// Новая строка берет уже новое значение справочника.
	if nb := env.newP(env.payoutIn(c)); nb.Lines[2].Counterparty.ID != other || nb.Lines[0].Counterparty.ID != other {
		t.Errorf("new lines = %+v, want counterparty %d", nb.Lines, other)
	}
}

// Проводка на счет выплаты получает контрагента договора, если у счета включен признак "вести по контрагентам".
func TestPayoutAccountLineCounterparty(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	in := env.payoutIn(c)
	in.AccountID = env.pay2
	p := env.postP(env.newP(in).ID)
	want := map[ledger.AccountID][]ledger.CounterpartyID{env.sal: {env.cp, env.cp}, env.tax: {env.cpTax}, env.pay2: {env.cp}}
	if got := env.glCounterparties(p); !reflect.DeepEqual(got, want) {
		t.Errorf("counterparties = %v, want %v", got, want)
	}
}

// Контрагент вида начисления: сохраняется и читается, неизвестный - нарушение counterparty_id; контрагента, заданного у
// вида или в строке выплаты, удалить нельзя.
func TestSalaryAccountCounterparty(t *testing.T) {
	env := newContractEnv(t)
	got, err := env.svc.GetSalaryAccount(env.ctx, env.taxKind)
	if err != nil || got.Counterparty.ID != env.cpTax || got.Counterparty.FullCode != "TAXSVC" || got.Counterparty.Name == "" {
		t.Fatalf("salary account = %+v, err = %v", got, err)
	}
	if got, _ = env.svc.GetSalaryAccount(env.ctx, env.wage); got.Counterparty.ID != 0 {
		t.Errorf("counterparty of a kind without one = %+v", got.Counterparty)
	}
	in := ledger.SalaryAccountInput{Name: "Bad", AccountID: env.tax, Direction: ledger.SalaryDeduction, CounterpartyID: 9999}
	_, vs, err := env.svc.CreateSalaryAccount(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "create", vs, "counterparty_id=error.contract_salary_account_counterparty_unknown")
	_, vs, err = env.svc.UpdateSalaryAccount(env.ctx, env.taxKind, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "update", vs, "counterparty_id=error.contract_salary_account_counterparty_unknown")
	// Снять контрагента вида можно.
	in = ledger.SalaryAccountInput{Name: "Tax", AccountID: env.tax, Direction: ledger.SalaryDeduction}
	if got, vs, err = env.svc.UpdateSalaryAccount(env.ctx, env.taxKind, in); err != nil || len(vs) > 0 || got.Counterparty.ID != 0 {
		t.Fatalf("clear counterparty: %+v, violations = %+v, err = %v", got, vs, err)
	}
}

// Контрагент, заданный по умолчанию у вида начисления или использованный в строке выплаты, не удаляется.
func TestDeleteCounterpartyUsedInContracts(t *testing.T) {
	env := newContractEnv(t)
	byKind := env.cpTax
	vs, err := env.svc.DeleteCounterparty(env.ctx, byKind)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "default of a salary account", vs, "id=error.counterparty_default_of_salary_account")
	// Контрагент только в строке выплаты (в договоре и справочнике его нет).
	other := env.newCounterparty("OTHER")
	c := env.openC()
	in := env.payoutIn(c)
	in.Lines[0].CounterpartyID = other
	env.newP(in)
	if vs, err = env.svc.DeleteCounterparty(env.ctx, other); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "used in a line", vs, "id=error.counterparty_has_operations")
	if _, err = env.svc.DB().ExecContext(env.ctx, `DELETE FROM counterparty WHERE id = ?`, int64(other)); err == nil {
		t.Error("the foreign key must forbid deleting a counterparty of a payout line")
	}
	if _, err = env.svc.DB().ExecContext(env.ctx, `DELETE FROM counterparty WHERE id = ?`, int64(byKind)); err == nil {
		t.Error("the foreign key must forbid deleting a counterparty of a salary account")
	}
}

// Отмена разноски возвращает остатки, удаляет операцию главной книги и не меняет состояние договора; выплату можно
// разнести снова; отмена непроведенной - нарушение.
func TestPayoutUnpost(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.newP(env.payoutIn(c))
	before := env.contractDump()
	if _, vs, err := env.svc.UnpostContractBatch(env.ctx, p.ID); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyContractNotPosted {
		t.Errorf("unpost of an unposted payout: violations = %+v, err = %v", vs, err)
	}
	posted := env.postP(p.ID)
	un, vs, err := env.svc.UnpostContractBatch(env.ctx, p.ID)
	if err != nil || len(vs) > 0 || un.Posted || un.BatchID != 0 || !reflect.DeepEqual(un.Lines, p.Lines) {
		t.Fatalf("unpost: %+v, violations = %+v, err = %v", un, vs, err)
	}
	if env.contractDump() != before {
		t.Error("post and unpost changed the database")
	}
	if got := env.queryInt(`SELECT count(*) FROM ledger_batch WHERE id = ?`, int64(posted.BatchID)); got != 0 {
		t.Error("the ledger batch was not deleted")
	}
	for _, acc := range []ledger.AccountID{env.sal, env.tax, env.pay} {
		if env.balance(acc) != 0 {
			t.Errorf("balance of %d = %d, want 0", acc, env.balance(acc))
		}
	}
	// Отмена разрешена и по закрытому договору; состояние не меняется.
	env.postP(p.ID)
	env.postOp(c, ledger.ContractOpClose)
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, p.ID); err != nil || len(vs) > 0 {
		t.Errorf("unpost for a closed contract: violations = %+v, err = %v", vs, err)
	}
	if got, _ := env.svc.GetContract(env.ctx, c.ID); got.State.ID != ledger.ContractClosed {
		t.Errorf("contract state = %s, want closed", got.State.ID)
	}
	// Закрытый договор: разнести выплату нельзя, создать новую - тоже.
	_, vs, _ = env.svc.PostContractBatch(env.ctx, p.ID)
	wantKeys(t, "post for a closed contract", vs, "id=error.contract_not_open")
	_, vs, _ = env.svc.CreatePayout(env.ctx, env.payoutIn(c))
	wantKeys(t, "create for a closed contract", vs, "id=error.contract_not_open")
}

// Нарушения разноски: ничего не создается и не меняется; у проводок указано поле выплаты.
func TestPayoutPostViolations(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	lines := func(l ...ledger.ContractPayoutLineInput) []ledger.ContractPayoutLineInput { return l }
	tests := []struct {
		name string
		edit func(*ledger.ContractPayoutInput)
		want []string
	}{
		{"no lines", func(in *ledger.ContractPayoutInput) { in.Lines = nil }, []string{"lines=error.contract_lines_required"}},
		{"no payout account", func(in *ledger.ContractPayoutInput) { in.AccountID = 0 }, []string{"account_id=error.contract_account_required"}},
		{"no accrual", func(in *ledger.ContractPayoutInput) {
			in.Lines = lines(ledger.ContractPayoutLineInput{SalaryAccountID: env.taxKind, Amount: 5})
		},
			[]string{"lines=error.contract_accrual_required", "lines=error.contract_net_not_positive"}},
		{"net is zero", func(in *ledger.ContractPayoutInput) {
			in.Lines = lines(ledger.ContractPayoutLineInput{SalaryAccountID: env.wage, Amount: 5},
				ledger.ContractPayoutLineInput{SalaryAccountID: env.taxKind, Amount: 5})
		}, []string{"lines=error.contract_net_not_positive"}},
		{"net is negative", func(in *ledger.ContractPayoutInput) { in.Lines[2].Amount = 5000 }, []string{"lines=error.contract_net_not_positive"}},
	}
	for _, tt := range tests {
		in := env.payoutIn(c)
		tt.edit(&in)
		p := env.newP(in)
		before := env.contractDump()
		_, vs, err := env.svc.PostContractBatch(env.ctx, p.ID)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		wantKeys(t, tt.name, vs, tt.want...)
		if env.contractDump() != before {
			t.Errorf("%s: rejected post changed the database", tt.name)
		}
	}
	if _, _, err := env.svc.PostContractBatch(env.ctx, 9999); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("post of an unknown payout: err = %v", err)
	}
	if _, _, err := env.svc.UnpostContractBatch(env.ctx, 9999); !errors.Is(err, ErrContractBatchNotFound) {
		t.Errorf("unpost of an unknown payout: err = %v", err)
	}
}

// Нарушениям проводок разноски добавляется поле выплаты, которое нужно исправить.
func TestMarkContractFields(t *testing.T) {
	env := newContractEnv(t)
	p := env.newP(env.payoutIn(env.openC()))
	marked := markContractFields([]ledger.Violation{{Field: "lines[1].amount", Params: map[string]string{"a": "b"}},
		{Field: "lines[3].account_id"}, {Field: "lines"}}, p)
	if marked[0].Params[ledger.ParamContractField] != "lines[1].amount" || marked[0].Params["a"] != "b" ||
		marked[1].Params[ledger.ParamContractField] != ledger.FieldContractAccount || marked[2].Params != nil {
		t.Errorf("marked = %+v", marked)
	}
}

// Разнесенная выплата не меняется и не удаляется ни кодом, ни БД (триггеры); ledger_batch_id только при разноске.
func TestPostedPayoutImmutable(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.postP(env.newP(env.payoutIn(c)).ID)
	d := env.newP(env.payoutIn(c))
	before := env.contractDump()
	if _, vs, err := env.svc.UpdatePayout(env.ctx, p.ID, env.payoutIn(c)); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyContractPosted {
		t.Errorf("update: violations = %+v, err = %v", vs, err)
	}
	if vs, err := env.svc.DeleteContractBatch(env.ctx, p.ID); err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyContractPosted {
		t.Errorf("delete: violations = %+v, err = %v", vs, err)
	}
	line := p.Lines[0].ID
	for name, tc := range map[string]struct{ query, part string }{
		"header update":      {`UPDATE contract_batch SET note = 'x' WHERE id = ` + itoa(int64(p.ID)), "posted"},
		"header account":     {`UPDATE contract_batch SET account_id = ` + itoa(int64(env.tax)) + ` WHERE id = ` + itoa(int64(p.ID)), "posted"},
		"header delete":      {`DELETE FROM contract_batch WHERE id = ` + itoa(int64(p.ID)), "posted"},
		"unlink":             {`UPDATE contract_batch SET ledger_batch_id = NULL WHERE id = ` + itoa(int64(p.ID)), "only by posting"},
		"relink":             {`UPDATE contract_batch SET ledger_batch_id = 999999 WHERE id = ` + itoa(int64(p.ID)), "only by posting"},
		"line insert":        {`INSERT INTO contract_trans (batch_id, currency_id, account_id, amount, line_no) VALUES (` + itoa(int64(p.ID)) + `, 'USD', ` + itoa(int64(env.sal)) + `, -1, 9)`, "posted"},
		"line update":        {`UPDATE contract_trans SET amount = amount - 1 WHERE id = ` + itoa(line), "posted"},
		"line delete":        {`DELETE FROM contract_trans WHERE id = ` + itoa(line), "posted"},
		"salary line update": {`UPDATE contract_salary_trans SET salary_account_id = ` + itoa(int64(env.bonus)) + ` WHERE trans_id = ` + itoa(line), "posted"},
		"salary line delete": {`DELETE FROM contract_salary_trans WHERE trans_id = ` + itoa(line), "posted"},
		"salary line insert": {`INSERT INTO contract_salary_trans (trans_id, salary_account_id) VALUES (` + itoa(line) + `, 1)`, "posted"},
	} {
		if err := env.exec(tc.query); err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Errorf("%s: err = %v, want it to contain %q", name, err, tc.part)
		}
	}
	// Ссылку на операцию главной книги нельзя поставить без обхода разноски и у неразнесенной выплаты.
	if err := env.exec(`UPDATE contract_batch SET ledger_batch_id = ? WHERE id = ?`, int64(p.BatchID), int64(d.ID)); err == nil ||
		!strings.Contains(err.Error(), "only by posting") {
		t.Errorf("link without posting: err = %v", err)
	}
	if got := env.contractDump(); got != before {
		t.Errorf("rejected changes damaged the contracts: %q, want %q", got, before)
	}
}

// Справочник «Начисления и удержания»: создание, чтение, изменение, удаление, названия и счета, использование.
func TestSalaryAccountCRUD(t *testing.T) {
	env := newContractEnv(t)
	list, err := env.svc.ListSalaryAccounts(env.ctx)
	if err != nil || len(list) != 4 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	w := list[0]
	if w.ID != env.wage || w.Name != "Wage" || w.Account.ID != env.sal || w.Account.FullCode != "SAL" || w.Account.Currency.ID != "USD" ||
		w.Direction != ledger.SalaryAccrual || w.InUse {
		t.Errorf("wage = %+v", w)
	}
	if got, err := env.svc.GetSalaryAccount(env.ctx, env.taxKind); err != nil || got.Direction != ledger.SalaryDeduction || got.Account.ID != env.tax {
		t.Errorf("GetSalaryAccount = %+v, err = %v", got, err)
	}
	if _, err = env.svc.GetSalaryAccount(env.ctx, 999); !errors.Is(err, ErrSalaryAccountNotFound) {
		t.Errorf("unknown: err = %v", err)
	}
	// Название обрезается; повтор и пустые поля - нарушения; виртуальный счет и неизвестный счет - тоже.
	in := ledger.SalaryAccountInput{Name: "  Wage ", AccountID: env.sal, Direction: ledger.SalaryAccrual}
	_, vs, err := env.svc.CreateSalaryAccount(env.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "duplicate", vs, "name=error.contract_salary_account_name_duplicate")
	_, vs, _ = env.svc.CreateSalaryAccount(env.ctx, ledger.SalaryAccountInput{})
	wantKeys(t, "empty", vs, "name=error.contract_salary_account_name_required", "account_id=error.contract_salary_account_account_required",
		"direction=error.contract_salary_account_direction_invalid")
	_, vs, _ = env.svc.CreateSalaryAccount(env.ctx, ledger.SalaryAccountInput{Name: "v", AccountID: ledger.AccountID(env.virtualAccount()),
		Direction: ledger.SalaryAccrual})
	wantKeys(t, "virtual", vs, "account_id=error.contract_salary_account_account_invalid")
	_, vs, _ = env.svc.CreateSalaryAccount(env.ctx, ledger.SalaryAccountInput{Name: "v", AccountID: 9999, Direction: ledger.SalaryAccrual})
	wantKeys(t, "unknown account", vs, "account_id=error.contract_salary_account_account_unknown")
	// Изменение: свое название не считается повтором; счет и направление меняются.
	upd, vs, err := env.svc.UpdateSalaryAccount(env.ctx, env.wage, ledger.SalaryAccountInput{Name: "Wage", AccountID: env.pay,
		Direction: ledger.SalaryDeduction})
	if err != nil || len(vs) > 0 || upd.Account.ID != env.pay || upd.Direction != ledger.SalaryDeduction {
		t.Fatalf("update: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	if _, _, err = env.svc.UpdateSalaryAccount(env.ctx, 999, in); !errors.Is(err, ErrSalaryAccountNotFound) {
		t.Errorf("update of an unknown: err = %v", err)
	}
	// Удаление: неиспользуемый удаляется, используемый - нет.
	extra := env.newSalary("Extra", env.sal, ledger.SalaryAccrual, 0)
	if vs, err = env.svc.DeleteSalaryAccount(env.ctx, extra); err != nil || len(vs) > 0 {
		t.Errorf("delete unused: violations = %+v, err = %v", vs, err)
	}
	if _, err = env.svc.DeleteSalaryAccount(env.ctx, extra); !errors.Is(err, ErrSalaryAccountNotFound) {
		t.Errorf("repeated delete: err = %v", err)
	}
	env.newP(env.payoutIn(env.openC()))
	if used, _ := env.svc.GetSalaryAccount(env.ctx, env.bonus); !used.InUse {
		t.Error("InUse must be true for a kind used in a payout")
	}
	before := env.contractDump()
	vs, err = env.svc.DeleteSalaryAccount(env.ctx, env.bonus)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "delete used", vs, "id=error.contract_salary_account_in_use")
	if env.contractDump() != before {
		t.Error("rejected delete changed the database")
	}
	if err = env.exec(`DELETE FROM contract_salary_account WHERE id = ?`, int64(env.bonus)); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("delete of a used kind in SQL: err = %v", err)
	}
}

// Изменение справочника не меняет сохраненные строки выплат: счет копируется в строку при сохранении.
func TestSalaryAccountChangeKeepsLines(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.newP(env.payoutIn(c))
	other := env.createOK(ledger.AccountInput{Code: "SAL2", Name: "SAL2", Currency: "USD", Kind: ledger.KindIncome}).ID
	if _, vs, err := env.svc.UpdateSalaryAccount(env.ctx, env.wage, ledger.SalaryAccountInput{Name: "Wage2", AccountID: other,
		Direction: ledger.SalaryAccrual}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	got, err := env.svc.GetContractBatch(env.ctx, p.ID)
	if err != nil || got.Lines[0].Account.ID != env.sal || got.Lines[0].SalaryAccount.Name != "Wage2" || got.Lines[0].Amount != -1000 {
		t.Errorf("line after the reference change = %+v, err = %v", got.Lines[0], err)
	}
	// Новая выплата получает уже новый счет.
	n := env.newP(env.payoutIn(c))
	if n.Lines[0].Account.ID != other {
		t.Errorf("new line account = %d, want %d", n.Lines[0].Account.ID, other)
	}
	// Дублирование выплаты (как делает слой API): строки пересоздаются через CreatePayout с теми же значениями.
	dup := ledger.ContractPayoutInput{ContractID: c.ID, Note: "dup", AccountID: p.Account.ID}
	for _, l := range p.Lines {
		dup.Lines = append(dup.Lines, ledger.ContractPayoutLineInput{SalaryAccountID: l.SalaryAccount.ID, AccountID: l.Account.ID, Amount: l.Positive()})
	}
	d := env.newP(dup)
	if d.ID == p.ID || d.Posted || d.Net != p.Net || len(d.Lines) != len(p.Lines) || d.Lines[0].Account.ID != env.sal {
		t.Errorf("duplicate = %+v", d)
	}
}

// Счета и контрагент, использованные в договорах, считаются использованными: у контрагента и счета есть операции.
func TestContractUsageFlags(t *testing.T) {
	env := newContractEnv(t)
	cps := env.counterparties()
	if cps["EMP"].HasOperations {
		t.Error("counterparty without contracts must be free")
	}
	env.newC()
	if !env.counterparties()["EMP"].HasOperations {
		t.Error("counterparty of a contract must be used")
	}
	if vs, err := env.svc.DeleteCounterparty(env.ctx, env.cp); err != nil || len(vs) == 0 {
		t.Errorf("delete of a counterparty of a contract: violations = %+v, err = %v", vs, err)
	}
	accounts := env.accounts()
	if !accounts["SAL"].HasOperations || !accounts["TAX"].HasOperations || accounts["PAY"].HasOperations {
		t.Errorf("account usage: SAL=%v TAX=%v PAY=%v", accounts["SAL"].HasOperations, accounts["TAX"].HasOperations, accounts["PAY"].HasOperations)
	}
}

// Тестовые данные: справочник начислений и удержаний, два договора (черновик и открытый с окладом и счетом доходов),
// проведенное повышение оклада, две разнесенные выплаты и черновик выплаты; проводки сбалансированы, а нетто - на
// расчетном счете.
func TestTestDataContracts(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		env := testDataEnv(t, at, lang, 100)
		sal, err := env.svc.ListSalaryAccounts(env.ctx)
		if err != nil || len(sal) != 5 {
			t.Fatalf("%s: salary accounts = %+v, err = %v", lang, sal, err)
		}
		var names []string
		var accruals int
		for _, s := range sal {
			names = append(names, s.Name)
			if s.Direction == ledger.SalaryAccrual {
				accruals++
			}
		}
		wantNames := []string{i18n.T(lang, tdSalaryWage), i18n.T(lang, tdSalaryBonusMonth), i18n.T(lang, tdSalaryBonusQuarter),
			i18n.T(lang, tdSalaryTax), i18n.T(lang, tdSalaryUnion)}
		if !reflect.DeepEqual(names, wantNames) || accruals != 3 {
			t.Errorf("%s: names = %v (accruals %d), want %v", lang, names, accruals, wantNames)
		}
		// Контрагент по умолчанию: налоговая служба у НДФЛ, профсоюз у профвзноса, у начислений его нет.
		wantCP := map[string]string{i18n.T(lang, tdSalaryTax): "TAX", i18n.T(lang, tdSalaryUnion): "UNION"}
		for _, s := range sal {
			if s.Counterparty.FullCode != wantCP[s.Name] || (s.Counterparty.ID != 0) != (wantCP[s.Name] != "") {
				t.Errorf("%s: counterparty of %q = %+v, want %q", lang, s.Name, s.Counterparty, wantCP[s.Name])
			}
		}
		contracts, err := env.svc.ListContracts(env.ctx, ledger.ContractFilter{Kind: ledger.ContractKindWork})
		if err != nil || len(contracts) != 2 {
			t.Fatalf("%s: contracts = %+v, err = %v", lang, contracts, err)
		}
		open, draft := contracts[0], contracts[1]
		// Правила напоминаний открытого договора: выплата 5-го и 20-го числа.
		if rules := open.RemindRules; len(rules) != 2 || rules[0].Period != ledger.RemindMonth || rules[0].DayNo != 5 ||
			rules[1].DayNo != 20 || rules[1].Operation != ledger.ContractOpPayout || len(draft.RemindRules) != 0 {
			t.Errorf("%s: remind rules = %+v / %+v", lang, open.RemindRules, draft.RemindRules)
		}
		if draft.State.ID != ledger.ContractDraft || draft.HasOperations || open.State.ID != ledger.ContractOpen || !open.HasOperations ||
			draft.Counterparty.FullCode != "EMPLOYER" || open.Counterparty.FullCode != "EMPLOYER" || draft.Currency.ID != "USD" {
			t.Errorf("%s: contracts = %+v", lang, contracts)
		}
		salaryCode := ledger.ChartFullCode(lang, slugIncome, "salary")
		if open.Work == nil || open.Work.Salary != 3300*100 || open.Work.IncomeAccount.FullCode != salaryCode ||
			draft.Work == nil || draft.Work.Salary != 0 {
			t.Errorf("%s: work terms = %+v / %+v", lang, open.Work, draft.Work)
		}
		batches, err := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: open.ID})
		if err != nil || len(batches) != 5 {
			t.Fatalf("%s: operations = %d, err = %v", lang, len(batches), err)
		}
		var posted, unposted, history int
		for _, b := range batches {
			switch {
			case b.Operation.ID == ledger.ContractOpAmend:
				if !b.Posted || b.Amend.Old == nil || b.Amend.Old.Work.Salary != 3000*100 || b.Amend.New.Work.Salary != 3300*100 {
					t.Errorf("%s: salary amendment = %+v", lang, b.Amend)
				}
			case b.Operation.ID != ledger.ContractOpPayout:
				if b.Operation.ID != ledger.ContractOpOpen || !b.Posted || b.BatchID != 0 {
					t.Errorf("%s: state operation = %+v, want a posted opening", lang, b)
				}
				history++
			case b.Posted:
				posted++
				if b.Net <= 0 || len(b.Lines) != 4 || env.batchOf(b.BatchID).Operation.ID != ledger.ContractWorkPayout {
					t.Errorf("%s: posted payout = %+v", lang, b)
				}
				// Строки хранят контрагента (работодатель, налоговая служба, профсоюз); в проводки идут по счетам с признаком,
				// а строка расчетного счета остается без контрагента.
				for _, l := range b.Lines {
					want := "EMPLOYER"
					if c := wantCP[l.SalaryAccount.Name]; c != "" {
						want = c
					}
					if l.Counterparty.FullCode != want {
						t.Errorf("%s: line %q counterparty = %q, want %q", lang, l.SalaryAccount.Name, l.Counterparty.FullCode, want)
					}
				}
				gl := map[string]map[string]int{}
				for _, l := range env.batchOf(b.BatchID).Lines {
					if gl[l.AccountFullCode] == nil {
						gl[l.AccountFullCode] = map[string]int{}
					}
					gl[l.AccountFullCode][l.Counterparty.FullCode]++
				}
				wantGL := map[string]map[string]int{
					ledger.ChartFullCode(lang, slugIncome, "salary"):           {"EMPLOYER": 2},
					ledger.ChartFullCode(lang, slugExpenses, "taxes"):          {"TAX": 1, "UNION": 1},
					ledger.ChartFullCode(lang, slugAssets, "bank", "checking"): {"": 1},
				}
				if !reflect.DeepEqual(gl, wantGL) {
					t.Errorf("%s: counterparties of the payout entries = %v, want %v", lang, gl, wantGL)
				}
			default:
				unposted++
			}
		}
		if posted != 2 || unposted != 1 || history != 1 {
			t.Errorf("%s: posted = %d, unposted = %d, state operations = %d, want 2, 1, 1", lang, posted, unposted, history)
		}
	}
}

// Связь операций договора с типами операций главной книги задана данными: выплата вида «Работа» - contract_work_payout,
// открытие и закрытие проводок не создают.
func TestContractKindOperationLedgerMapping(t *testing.T) {
	env := newContractEnv(t)
	for op, want := range map[string]string{"payout": "contract_work_payout", "open": "", "close": ""} {
		got := env.queryStr(`SELECT coalesce(ledger_operation_id, '') FROM contract_kind_operation
			WHERE kind_id = 'work' AND operation_id = ?`, op)
		if got != want {
			t.Errorf("ledger operation of work/%s = %q, want %q", op, got, want)
		}
	}
	if err := env.exec(`UPDATE contract_kind_operation SET ledger_operation_id = 'unknown_op'
		WHERE kind_id = 'work' AND operation_id = 'payout'`); err == nil {
		t.Error("an unknown ledger operation was accepted")
	}
}

// Разноска берет тип операции главной книги из contract_kind_operation: без него - нарушение, с другим - он.
func TestPayoutPostUsesLedgerOperationFromTable(t *testing.T) {
	env := newContractEnv(t)
	c := env.openC()
	p := env.newP(env.payoutIn(c))
	if err := env.exec(`UPDATE contract_kind_operation SET ledger_operation_id = NULL
		WHERE kind_id = 'work' AND operation_id = 'payout'`); err != nil {
		t.Fatal(err)
	}
	b, vs, err := env.svc.PostContractBatch(env.ctx, p.ID)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyContractNoLedgerOperation || b.Posted {
		t.Fatalf("post without ledger operation: violations = %+v, err = %v", vs, err)
	}
	if err = env.exec(`UPDATE contract_kind_operation SET ledger_operation_id = 'general'
		WHERE kind_id = 'work' AND operation_id = 'payout'`); err != nil {
		t.Fatal(err)
	}
	posted := env.postP(p.ID)
	if got := env.batchOf(posted.BatchID).Operation.ID; got != ledger.General {
		t.Errorf("ledger operation = %q, want general", got)
	}
}
