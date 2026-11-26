package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// newAmend создает непроведенное изменение условий договора c с моментом dt и новыми условиями terms.
func (e *contractEnv) newAmend(c ledger.Contract, dt int64, terms ledger.ContractTermsInput) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreateContractAmend(e.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: dt, Note: "amend", Terms: terms})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create amendment: violations = %+v, err = %v", vs, err)
	}
	return b
}

// postAmend создает и проводит изменение условий договора c; возвращает проведенную операцию.
func (e *contractEnv) postAmend(c ledger.Contract, dt int64, terms ledger.ContractTermsInput) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.PostContractBatch(e.ctx, e.newAmend(c, dt, terms).ID)
	if err != nil || len(vs) > 0 || !b.Posted || b.BatchID != 0 {
		e.t.Fatalf("post amendment: %+v, violations = %+v, err = %v", b, vs, err)
	}
	return b
}

// contract читает договор.
func (e *contractEnv) contract(id ledger.ContractID) ledger.Contract {
	e.t.Helper()
	c, err := e.svc.GetContract(e.ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// После проведения открытия меняется только примечание; закрытому договору - тоже только примечание.
func TestContractEditLockedAfterOpen(t *testing.T) {
	env := newDepositEnv(t)
	w := env.openC()
	in := env.in()
	in.Note = "changed"
	if got, vs, err := env.svc.UpdateContract(env.ctx, w.ID, in, false); err != nil || len(vs) > 0 || got.Note != "changed" {
		t.Fatalf("note change: %+v, violations = %+v, err = %v", got, vs, err)
	}
	in.CounterpartyID, in.DateStart, in.DateEnd = env.bank, 20260102, 0
	in.Work = &ledger.ContractWorkInput{Salary: 100, IncomeAccountID: env.plain}
	_, vs, err := env.svc.UpdateContract(env.ctx, w.ID, in, false)
	if err != nil {
		t.Fatal(err)
	}
	locked := "=" + ledger.KeyContractTermsLocked
	wantKeys(t, "work terms", vs, "counterparty_id"+locked, "date_start"+locked, "date_end"+locked, "work.salary"+locked,
		"work.income_account_id"+locked)
	d := env.openDep(false)
	din := env.depIn(true)
	din.Deposit.Rate, din.Deposit.InterestAccountID, din.Deposit.PayoutAccountID, din.Deposit.DepositAccountID = 1, env.pay, env.intAcc, env.pay2
	_, vs, _ = env.svc.UpdateContract(env.ctx, d.ID, din, false)
	wantKeys(t, "deposit terms", vs, "deposit.rate"+locked, "deposit.capitalization"+locked, "deposit.deposit_account_id"+locked,
		"deposit.interest_account_id"+locked, "deposit.payout_account_id"+locked)
	if got := env.contract(d.ID); got.Deposit.Rate != 1050 || got.Note != "deposit" {
		t.Errorf("rejected update changed the contract: %+v", got)
	}
	// Закрытый договор: примечание меняется.
	closed := env.postOp(d, ledger.ContractOpClose)
	din = env.depIn(false)
	din.Note = "closed note"
	if got, vs, err := env.svc.UpdateContract(env.ctx, closed.ID, din, false); err != nil || len(vs) > 0 || got.Note != "closed note" {
		t.Errorf("closed note: %+v, violations = %+v, err = %v", got, vs, err)
	}
}

// Изменение условий вклада: проведение заменяет условия, прежние запоминаются; отмена - только последнего, условия
// возвращаются; проведенное не меняется и не удаляется.
func TestDepositAmendPostUnpostLIFO(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(false)
	terms := c.Terms().Input()
	terms.Deposit.Rate = 1100
	a1 := env.postAmend(c, 20260201100000, terms)
	if a1.Amend == nil || a1.Amend.Old == nil || a1.Amend.Old.Deposit.Rate != 1050 || a1.Amend.New.Deposit.Rate != 1100 ||
		a1.Amend.Old.DateEnd != 20261231 || a1.Amend.New.Deposit.PayoutAccount.ID != env.pay {
		t.Fatalf("first amendment = %+v", a1.Amend)
	}
	if got := env.contract(c.ID); got.Deposit.Rate != 1100 {
		t.Fatalf("rate after the first amendment = %d", got.Deposit.Rate)
	}
	// Второе: ставка, капитализация, счет дохода и дата окончания.
	inc2 := env.createOK(ledger.AccountInput{Code: "INT2", Name: "INT2", Currency: "USD", Kind: ledger.KindIncome}).ID
	terms2 := ledger.ContractTermsInput{DateEnd: 20270630, Deposit: &ledger.ContractDepositTermsInput{Rate: 1200, Capitalization: true,
		InterestAccountID: inc2, PayoutAccountID: env.pay}}
	a2 := env.postAmend(env.contract(c.ID), 20260301100000, terms2)
	got := env.contract(c.ID)
	if got.DateEnd != 20270630 || got.Deposit.Rate != 1200 || !got.Deposit.Capitalization || got.Deposit.InterestAccount.ID != inc2 ||
		got.Deposit.DepositAccount.ID != env.dep {
		t.Fatalf("contract after the second amendment = %+v / %+v", got, got.Deposit)
	}
	// Отменить первое нельзя, пока проведено второе.
	_, vs, err := env.svc.UnpostContractBatch(env.ctx, a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "unpost not last", vs, "id="+ledger.KeyContractAmendNotLast)
	if vs[0].Params["id"] != itoa(int64(a2.ID)) {
		t.Errorf("not last params = %v", vs[0].Params)
	}
	// Проведенное не меняется и не удаляется.
	_, vs, _ = env.svc.UpdateContractAmend(env.ctx, a2.ID, ledger.ContractAmendInput{DateTime: 20260301100000, Terms: terms2})
	wantKeys(t, "update posted", vs, "id="+ledger.KeyContractPosted)
	vs, _ = env.svc.DeleteContractBatch(env.ctx, a2.ID)
	wantKeys(t, "delete posted", vs, "id="+ledger.KeyContractPosted)
	for _, q := range []string{`UPDATE contract_deposit_amend SET new_rate = 1 WHERE batch_id = ` + itoa(int64(a2.ID)),
		`UPDATE contract_amend SET new_date_end = 20261231 WHERE batch_id = ` + itoa(int64(a2.ID)),
		`DELETE FROM contract_amend WHERE batch_id = ` + itoa(int64(a2.ID))} {
		if err = env.execBypass(q); err == nil || !strings.Contains(err.Error(), "posted contract amendment") {
			t.Errorf("%s: err = %v", q, err)
		}
	}
	// Отмена второго, затем первого: условия возвращаются, прежние значения очищаются.
	un2, vs, err := env.svc.UnpostContractBatch(env.ctx, a2.ID)
	if err != nil || len(vs) > 0 || un2.Posted || un2.Amend.Old != nil {
		t.Fatalf("unpost second: %+v, violations = %+v, err = %v", un2, vs, err)
	}
	if got = env.contract(c.ID); got.DateEnd != 20261231 || got.Deposit.Rate != 1100 || got.Deposit.Capitalization ||
		got.Deposit.InterestAccount.ID != env.intAcc {
		t.Fatalf("contract after unposting the second = %+v / %+v", got, got.Deposit)
	}
	if n := env.queryInt(`SELECT count(*) FROM contract_deposit_amend WHERE batch_id = ? AND old_rate IS NULL AND new_rate = 1200`,
		int64(a2.ID)); n != 1 {
		t.Error("previous values of the unposted amendment must be cleared, new values kept")
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, a1.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost first: violations = %+v, err = %v", vs, err)
	}
	if got = env.contract(c.ID); got.Deposit.Rate != 1050 {
		t.Errorf("rate after unposting both = %d", got.Deposit.Rate)
	}
	// Непроведенное изменяется и удаляется; прежние значения вне проведения не пишутся.
	terms2.Deposit.Rate = 1300
	upd, vs, err := env.svc.UpdateContractAmend(env.ctx, a2.ID, ledger.ContractAmendInput{DateTime: 20260302100000, Note: "n", Terms: terms2})
	if err != nil || len(vs) > 0 || upd.Amend.New.Deposit.Rate != 1300 || upd.DateTime != 20260302100000 || upd.Note != "n" {
		t.Fatalf("update draft: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	if err = env.exec(`UPDATE contract_amend SET old_date_end = 20260101 WHERE batch_id = ?`, int64(a2.ID)); err == nil {
		t.Error("previous values must be set only by posting")
	}
	if vs, err = env.svc.DeleteContractBatch(env.ctx, a2.ID); err != nil || len(vs) > 0 {
		t.Fatalf("delete draft: violations = %+v, err = %v", vs, err)
	}
	if n := env.queryInt(`SELECT count(*) FROM contract_amend WHERE batch_id = ?`, int64(a2.ID)); n != 0 {
		t.Error("values of a deleted amendment must be deleted")
	}
}

// Нарушения изменения условий при сохранении и проведении.
func TestAmendViolations(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(false)
	cur := c.Terms().Input()
	create := func(dt int64, terms ledger.ContractTermsInput) []ledger.Violation {
		t.Helper()
		_, vs, err := env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: dt, Terms: terms})
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	eur := env.createOK(ledger.AccountInput{Code: "EURX", Name: "EURX", Currency: "EUR", Kind: ledger.KindIncome}).ID
	bad := *cur.Deposit
	bad.Rate, bad.InterestAccountID, bad.PayoutAccountID = -1, eur, 0
	wantKeys(t, "bad values", create(20260201100000, ledger.ContractTermsInput{DateEnd: 20251231, Deposit: &bad}),
		"date_end="+ledger.KeyContractDatesOrder, "deposit.rate="+ledger.KeyContractDepositRateInvalid,
		"deposit.payout_account_id="+ledger.KeyContractDepositAccountRequired, "deposit.interest_account_id="+ledger.KeyContractAccountCurrency,
		"date_end="+ledger.KeyContractDateEndBeforeOperations)
	wantKeys(t, "invalid date", create(20260230100000, ledger.ContractTermsInput{DateEnd: 20260231}),
		"date_time="+ledger.KeyContractDateInvalid, "date_end="+ledger.KeyContractDateInvalid)
	wantKeys(t, "out of range", create(20270201100000, cur), "date_time="+ledger.KeyContractDateOutOfRange)
	// Дата окончания не раньше последней проведенной операции (пополнение 2026-03-01).
	env.postDep(c, ledger.ContractOpTopup, 500, env.pay)
	wantKeys(t, "end before operations", create(20260201100000, ledger.ContractTermsInput{DateEnd: 20260215}),
		"date_end="+ledger.KeyContractDateEndBeforeOperations)
	// Без изменений: сохраняется, но не проводится; без блока вида берутся текущие значения.
	same := env.newAmend(c, 20260310100000, ledger.ContractTermsInput{DateEnd: c.DateEnd})
	if same.Amend == nil || same.Amend.New.Deposit == nil || same.Amend.New.Deposit.Rate != 1050 || same.Amend.Old != nil {
		t.Fatalf("amendment without the deposit block = %+v", same.Amend)
	}
	_, vs, err := env.svc.PostContractBatch(env.ctx, same.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "no changes", vs, "id="+ledger.KeyContractAmendNoChanges)
	// Позже проведенного изменения условий проводить раньше него нельзя.
	early := env.newAmend(c, 20260305100000, ledger.ContractTermsInput{DateEnd: 20261130, Deposit: cur.Deposit})
	env.postAmend(c, 20260306100000, ledger.ContractTermsInput{DateEnd: 20261201, Deposit: cur.Deposit})
	_, vs, _ = env.svc.PostContractBatch(env.ctx, early.ID)
	wantKeys(t, "before last", vs, "date_time="+ledger.KeyContractAmendBeforeLast)
	// Отменить открытие нельзя, пока есть проведенные операции (в том числе изменение условий).
	open, err := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	opening := open[len(open)-1]
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, opening.ID)
	wantKeys(t, "unpost opening", vs, "id="+ledger.KeyContractHasPostedOperations)
	// Не изменение условий; операция вида, который ее не допускает, - нет (у всех видов есть).
	dep := env.depOp(c, ledger.ContractOpTopup, 10, env.pay)
	_, vs, _ = env.svc.UpdateContractAmend(env.ctx, dep.ID, ledger.ContractAmendInput{DateTime: 20260301100000})
	wantKeys(t, "not amend", vs, "id="+ledger.KeyContractNotAmend)
	// Договор не открыт: черновик и закрытый.
	draft := env.newC()
	_, vs, _ = env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: draft.ID, DateTime: 20260201100000})
	wantKeys(t, "draft", vs, "id="+ledger.KeyContractNotOpen)
	w := env.openC()
	later := env.newAmend(w, 20260201100000, ledger.ContractTermsInput{DateEnd: 20261130})
	posted := env.postAmend(w, 20260115100000, ledger.ContractTermsInput{DateEnd: 20261201})
	closed := env.postOp(w, ledger.ContractOpClose)
	_, vs, _ = env.svc.PostContractBatch(env.ctx, later.ID)
	wantKeys(t, "post on closed", vs, "id="+ledger.KeyContractNotOpen)
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, posted.ID)
	wantKeys(t, "unpost on closed", vs, "id="+ledger.KeyContractClosed)
	_, vs, _ = env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: closed.ID, DateTime: 20260201100000})
	wantKeys(t, "closed", vs, "id="+ledger.KeyContractNotOpen)
}

// Реквизиты трудового договора: сохраняются и читаются, проверяются; изменение условий меняет оклад и счет доходов.
func TestWorkContractTermsAndAmend(t *testing.T) {
	env := newContractEnv(t)
	in := env.in()
	in.Work = &ledger.ContractWorkInput{Salary: 5000, IncomeAccountID: env.plain}
	c, vs, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || len(vs) > 0 || c.Work == nil || c.Work.Salary != 5000 || c.Work.IncomeAccount.ID != env.plain ||
		c.Work.IncomeAccount.Currency.ID != "USD" {
		t.Fatalf("create: %+v, violations = %+v, err = %v", c, vs, err)
	}
	// Без реквизитов строка вида есть с пустыми значениями.
	empty := env.newC()
	if empty.Work == nil || *empty.Work != (ledger.ContractWork{}) {
		t.Errorf("empty work terms = %+v", empty.Work)
	}
	eur := env.createOK(ledger.AccountInput{Code: "EURX", Name: "EURX", Currency: "EUR", Kind: ledger.KindIncome}).ID
	in.Work = &ledger.ContractWorkInput{Salary: -1, IncomeAccountID: eur}
	_, vs, _ = env.svc.CreateContract(env.ctx, in, false)
	wantKeys(t, "bad work terms", vs, "work.salary="+ledger.KeyContractWorkSalaryInvalid,
		"work.income_account_id="+ledger.KeyContractAccountCurrency)
	in.Work.Salary, in.Work.IncomeAccountID = 0, 99999
	_, vs, _ = env.svc.CreateContract(env.ctx, in, false)
	wantKeys(t, "unknown income account", vs, "work.income_account_id="+ledger.KeyContractAccountUnknown)
	if err = env.exec(`UPDATE contract_work SET salary = -1 WHERE contract_id = ?`, int64(c.ID)); err == nil {
		t.Error("negative salary must be rejected by the database")
	}
	c = env.postOp(c, ledger.ContractOpOpen)
	a := env.postAmend(c, 20260201100000, ledger.ContractTermsInput{DateEnd: c.DateEnd,
		Work: &ledger.ContractWorkInput{Salary: 6000}})
	if a.Amend.Old == nil || a.Amend.Old.Work.Salary != 5000 || a.Amend.Old.Work.IncomeAccount.ID != env.plain ||
		a.Amend.New.Work.Salary != 6000 || a.Amend.New.Work.IncomeAccount.ID != 0 {
		t.Fatalf("work amendment = %+v / %+v", a.Amend.New.Work, a.Amend.Old)
	}
	if got := env.contract(c.ID); got.Work.Salary != 6000 || got.Work.IncomeAccount.ID != 0 {
		t.Fatalf("work terms after amendment = %+v", got.Work)
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, a.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost: violations = %+v, err = %v", vs, err)
	}
	if got := env.contract(c.ID); !reflect.DeepEqual(got.Work, c.Work) {
		t.Errorf("work terms after unposting = %+v, want %+v", got.Work, c.Work)
	}
}

// Счет строки выплаты по умолчанию: у начисления - счет доходов договора, если он задан, иначе счет вида; у удержания -
// счет вида; заданный в строке счет важнее.
func TestPayoutLineDefaultAccount(t *testing.T) {
	env := newContractEnv(t)
	in := env.in()
	in.Work = &ledger.ContractWorkInput{IncomeAccountID: env.plain}
	c, vs, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	c = env.postOp(c, ledger.ContractOpOpen)
	pin := env.payoutIn(c)
	pin.Lines[1].AccountID = env.sal // явный счет у премии
	p := env.newP(pin)
	got := []ledger.AccountID{p.Lines[0].Account.ID, p.Lines[1].Account.ID, p.Lines[2].Account.ID}
	if want := []ledger.AccountID{env.plain, env.sal, env.tax}; !reflect.DeepEqual(got, want) {
		t.Errorf("line accounts with an income account = %v, want %v", got, want)
	}
	plain := env.openC()
	p = env.newP(env.payoutIn(plain))
	got = []ledger.AccountID{p.Lines[0].Account.ID, p.Lines[1].Account.ID, p.Lines[2].Account.ID}
	if want := []ledger.AccountID{env.sal, env.sal, env.tax}; !reflect.DeepEqual(got, want) {
		t.Errorf("line accounts without an income account = %v, want %v", got, want)
	}
}

// Прочий платеж по вкладу: счет оплаты по умолчанию - счет зачисления, проводки Дт счет расхода (с банком, если счет
// ведется по контрагентам) / Кт счет оплаты, остаток вклада не меняется; нарушения.
func TestDepositOtherPayment(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(true)
	env.postDep(c, ledger.ContractOpTopup, 1000, env.pay2)
	create := func(in ledger.ContractOtherPaymentInput) (ledger.ContractBatch, []ledger.Violation) {
		t.Helper()
		in.ContractID = c.ID
		b, vs, err := env.svc.CreateOtherPayment(env.ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return b, vs
	}
	b, vs := create(ledger.ContractOtherPaymentInput{DateTime: inventDT, Note: "fee", ExpenseAccountID: env.tax, Amount: 30})
	if len(vs) > 0 || b.Operation.ID != ledger.ContractOpOtherPayment || b.Account.ID != env.pay || b.ExpenseAccount.ID != env.tax ||
		b.Amount != 30 || b.Net != 0 || len(b.Lines) != 2 {
		t.Fatalf("other payment = %+v, violations = %+v", b, vs)
	}
	before := env.balanceOf(c)
	posted := env.postP(b.ID)
	if got := env.glCounterparties(posted); !reflect.DeepEqual(got, map[ledger.AccountID][]ledger.CounterpartyID{
		env.tax: {env.bank}, env.pay: {0}}) {
		t.Errorf("ledger counterparties = %v", got)
	}
	if gl := env.batchOf(posted.BatchID); gl.Operation.ID != ledger.ContractOtherPayment || gl.Lines[0].Amount != 30 || gl.Lines[1].Amount != -30 {
		t.Errorf("ledger batch = %+v", gl)
	}
	if env.balanceOf(c) != before || env.balance(env.tax) != 30 {
		t.Errorf("deposit balance = %d (was %d), tax = %d", env.balanceOf(c), before, env.balance(env.tax))
	}
	_, vs, _ = env.svc.UpdateOtherPayment(env.ctx, b.ID, ledger.ContractOtherPaymentInput{DateTime: inventDT, ExpenseAccountID: env.tax, Amount: 1})
	wantKeys(t, "update posted", vs, "id="+ledger.KeyContractPosted)
	// Изменение черновика: явный счет оплаты.
	draft, _ := create(ledger.ContractOtherPaymentInput{DateTime: inventDT, ExpenseAccountID: env.tax, Amount: 5})
	upd, vs, err := env.svc.UpdateOtherPayment(env.ctx, draft.ID, ledger.ContractOtherPaymentInput{DateTime: inventDT,
		ExpenseAccountID: env.tax, AccountID: env.pay2, Amount: 7})
	if err != nil || len(vs) > 0 || upd.Account.ID != env.pay2 || upd.Amount != 7 {
		t.Fatalf("update: %+v, violations = %+v, err = %v", upd, vs, err)
	}
	dep := env.depOp(c, ledger.ContractOpTopup, 10, env.pay)
	_, vs, _ = env.svc.UpdateOtherPayment(env.ctx, dep.ID, ledger.ContractOtherPaymentInput{DateTime: inventDT})
	wantKeys(t, "not other payment", vs, "id="+ledger.KeyContractNotOtherPayment)
	// Нарушения ввода.
	_, vs = create(ledger.ContractOtherPaymentInput{DateTime: inventDT})
	wantKeys(t, "empty", vs, "amount="+ledger.KeyContractAmountInvalid, "expense_account_id="+ledger.KeyContractExpenseAccountRequired)
	_, vs = create(ledger.ContractOtherPaymentInput{DateTime: inventDT, ExpenseAccountID: env.dep, AccountID: env.dep, Amount: 1})
	wantKeys(t, "deposit account", vs, "account_id="+ledger.KeyContractAccountSameAsDeposit,
		"expense_account_id="+ledger.KeyContractAccountSameAsDeposit, "expense_account_id="+ledger.KeyContractExpenseSameAsPayment)
	// Вид «Работа» прочего платежа не допускает.
	w := env.openC()
	_, vs, _ = env.svc.CreateOtherPayment(env.ctx, ledger.ContractOtherPaymentInput{ContractID: w.ID, DateTime: inventDT,
		ExpenseAccountID: env.tax, Amount: 1})
	wantKeys(t, "work contract", vs, "kind_id="+ledger.KeyContractOperationUnsupported)
	// Черновики по правилу напоминаний копируют счета и сумму.
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpOtherPayment, Period: ledger.RemindMonth, DayNo: 5}}); err != nil || len(vs) > 0 {
		t.Fatal(vs, err)
	}
	res, vs, err := env.svc.CreateRemindDrafts(env.ctx, ledger.RemindDraftsInput{ContractID: c.ID, Operation: ledger.ContractOpOtherPayment,
		Mode: ledger.RemindModeCount, From: 20260401, Count: 1, SampleID: upd.ID})
	if err != nil || len(vs) > 0 || len(res.Created) != 1 {
		t.Fatalf("remind drafts: %+v, violations = %+v, err = %v", res, vs, err)
	}
	if copied, _ := env.svc.GetContractBatch(env.ctx, res.Created[0]); copied.ExpenseAccount.ID != env.tax || copied.Account.ID != env.pay2 ||
		copied.Amount != 7 {
		t.Errorf("draft copy = %+v", copied)
	}
	// Изменение условий в правилах напоминаний не планируется.
	_, vs, _ = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpAmend, Period: ledger.RemindMonth, DayNo: 5}})
	wantKeys(t, "amend rule", vs, "rules[0].operation_id="+ledger.KeyRemindOperationInvalid)
	// У закрытого договора отменить проведение нельзя.
	for _, id := range []ledger.ContractBatchID{dep.ID, upd.ID, res.Created[0]} {
		if vs, err = env.svc.DeleteContractBatch(env.ctx, id); err != nil || len(vs) > 0 {
			t.Fatal(vs, err)
		}
	}
	env.postDep(c, ledger.ContractOpWithdraw, env.balanceOf(c), env.pay)
	env.postOp(c, ledger.ContractOpClose)
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, posted.ID)
	wantKeys(t, "unpost on closed", vs, "id="+ledger.KeyContractClosed)
}

// Ограничения БД: значения изменения условий есть только у операции amend своего вида; прежние значения вне проведения
// не вставляются.
func TestAmendDatabaseConstraints(t *testing.T) {
	env := newDepositEnv(t)
	c := env.openDep(false)
	dep := env.depOp(c, ledger.ContractOpTopup, 10, env.pay)
	a := env.newAmend(c, 20260201100000, ledger.ContractTermsInput{DateEnd: 20261130})
	w := env.openC()
	wa := env.newAmend(w, 20260201100000, ledger.ContractTermsInput{DateEnd: 20261130})
	for name, q := range map[string]string{
		"values of a top-up": `INSERT INTO contract_amend (batch_id, new_date_end) VALUES (` + itoa(int64(dep.ID)) + `, NULL)`,
		"work values of a deposit": `INSERT INTO contract_work_amend (batch_id, kind_id, currency_id) VALUES (` + itoa(int64(a.ID)) +
			`, 'work', 'USD')`,
		"deposit values of a work contract": `INSERT INTO contract_deposit_amend (batch_id, kind_id, currency_id, new_rate,
		  new_capitalization, new_interest_account_id, new_payout_account_id) VALUES (` + itoa(int64(wa.ID)) + `, 'deposit', 'USD', 1, 0, ` +
			itoa(int64(env.intAcc)) + `, ` + itoa(int64(env.pay)) + `)`,
		"previous values outside posting": `UPDATE contract_deposit_amend SET old_rate = 1, old_capitalization = 0,
		  old_interest_account_id = new_interest_account_id, old_payout_account_id = new_payout_account_id WHERE batch_id = ` + itoa(int64(a.ID)),
		"lines of an amendment": `INSERT INTO contract_trans (batch_id, currency_id, account_id, amount, line_no) VALUES (` +
			itoa(int64(a.ID)) + `, 'USD', ` + itoa(int64(env.pay)) + `, 1, 0)`,
	} {
		if err := env.exec(q); err == nil {
			t.Errorf("%s: want a constraint error", name)
		}
	}
	if err := env.execBypass(`UPDATE contract_deposit_amend SET old_rate = 1 WHERE batch_id = ` + itoa(int64(a.ID))); err == nil ||
		!strings.Contains(err.Error(), "CHECK") {
		t.Errorf("partial previous values: err = %v, want a CHECK error", err)
	}
}
