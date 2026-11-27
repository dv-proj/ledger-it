package database

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// loanEnv - БД договоров (contractEnv) с банком BNK и счетами USD: LOAN (кредит, обязательства), LINT (проценты по
// кредиту, расходы, с признаком "вести по контрагентам"); счет оплаты - PAY.
type loanEnv struct {
	*contractEnv
	bank       ledger.CounterpartyID
	loan, lint ledger.AccountID
}

func newLoanEnv(t *testing.T) *loanEnv {
	t.Helper()
	e := &loanEnv{contractEnv: newContractEnv(t)}
	e.bank = e.newCounterparty("BNK")
	e.loan = e.createOK(ledger.AccountInput{Code: "LOAN", Name: "LOAN", Currency: "USD", Kind: ledger.KindLiabilities}).ID
	e.lint = e.createOK(ledger.AccountInput{Code: "LINT", Name: "LINT", Currency: "USD", Kind: ledger.KindExpenses,
		CounterpartyRequired: ledger.RequirementYes}).ID
	return e
}

// loanIn возвращает значения кредита в USD с банком BNK на 2026 год: ставка 12,00 %, сумма 3 000,00, 3 платежа, вид
// погашения kind, счета LOAN, LINT и PAY.
func (e *loanEnv) loanIn(kind ledger.ContractRepaymentKindID) ledger.ContractInput {
	return ledger.ContractInput{CounterpartyID: e.bank, Kind: ledger.ContractKindLoan, Currency: "USD", DateStart: 20260101,
		DateEnd: 20261231, Note: "loan", Loan: &ledger.ContractLoanInput{Rate: 1200, Amount: 300000, PaymentsCount: 3,
			RepaymentKind: kind, LoanAccountID: e.loan, InterestAccountID: e.lint, PaymentAccountID: e.pay}}
}

// paymentRule задает договору c единственное правило платежа - day-е число месяца.
func (e *loanEnv) paymentRule(c ledger.Contract, day int) {
	e.t.Helper()
	if _, vs, err := e.svc.ReplaceContractRemindRules(e.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: day}}); err != nil || len(vs) > 0 {
		e.t.Fatalf("payment rule: violations = %+v, err = %v", vs, err)
	}
}

// openLoan создает кредит in с правилом «15-е число месяца» и открывает его.
func (e *loanEnv) openLoan(in ledger.ContractInput) ledger.Contract {
	e.t.Helper()
	c, vs, err := e.svc.CreateContract(e.ctx, in, false)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create loan: violations = %+v, err = %v", vs, err)
	}
	e.paymentRule(c, 15)
	return e.postOp(c, ledger.ContractOpOpen)
}

// drawdown создает получение кредита на сумму amount в момент dt и (если post) проводит его.
func (e *loanEnv) drawdown(c ledger.Contract, dt int64, amount ledger.Amount, post bool) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreateLoanDrawdown(e.ctx, ledger.ContractLoanDrawdownInput{ContractID: c.ID, DateTime: dt, Amount: amount})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create drawdown: violations = %+v, err = %v", vs, err)
	}
	if post {
		return e.postP(b.ID)
	}
	return b
}

// payment создает платеж по кредиту (тело body, проценты interest) в момент dt и (если post) проводит его.
func (e *loanEnv) payment(c ledger.Contract, dt int64, body, interest ledger.Amount, post bool) ledger.ContractBatch {
	e.t.Helper()
	b, vs, err := e.svc.CreateLoanPayment(e.ctx, ledger.ContractLoanPaymentInput{ContractID: c.ID, DateTime: dt, Body: body,
		Interest: interest})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create payment: violations = %+v, err = %v", vs, err)
	}
	if post {
		return e.postP(b.ID)
	}
	return b
}

// Кредит: реквизиты сохраняются и читаются, нарушения реквизитов, при смене вида строка реквизитов удаляется.
func TestLoanContractSaveAndRead(t *testing.T) {
	env := newLoanEnv(t)
	c, vs, err := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentAnnuity), false)
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: violations = %+v, err = %v", vs, err)
	}
	l := c.Loan
	if l == nil || l.Rate != 1200 || l.Amount != 300000 || l.PaymentsCount != 3 || l.RepaymentKind != ledger.RepaymentAnnuity ||
		l.LoanAccount.ID != env.loan || l.InterestAccount.ID != env.lint || l.PaymentAccount.ID != env.pay ||
		l.LoanAccount.Currency.ID != "USD" || c.Balance != 0 {
		t.Fatalf("loan = %+v / %+v", c, l)
	}
	if c, vs, err = env.svc.UpdateContract(env.ctx, c.ID, env.in(), false); err != nil || len(vs) > 0 || c.Loan != nil {
		t.Fatalf("to work: %+v, violations = %+v, err = %v", c, vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM contract_loan`) != 0 {
		t.Error("loan row must be deleted")
	}
	env.ensureEUR()
	eur := env.createOK(ledger.AccountInput{Code: "EURLOAN", Name: "EURLOAN", Currency: "EUR", Kind: ledger.KindLiabilities}).ID
	cases := map[string]struct {
		change func(*ledger.ContractInput)
		want   []string
	}{
		"no parameters":   {func(in *ledger.ContractInput) { in.Loan = nil }, []string{"loan=" + ledger.KeyContractLoanRequired}},
		"zero amount":     {func(in *ledger.ContractInput) { in.Loan.Amount = 0 }, []string{"loan.amount=" + ledger.KeyContractLoanAmountInvalid}},
		"unknown kind":    {func(in *ledger.ContractInput) { in.Loan.RepaymentKind = "x" }, []string{"loan.repayment_kind_id=" + ledger.KeyContractLoanRepaymentKindInvalid}},
		"asset loan":      {func(in *ledger.ContractInput) { in.Loan.LoanAccountID = env.pay }, []string{"loan.loan_account_id=" + ledger.KeyContractLoanAccountKind, "loan.payment_account_id=" + ledger.KeyContractAccountSameAsLoan}},
		"same as loan":    {func(in *ledger.ContractInput) { in.Loan.InterestAccountID = env.loan }, []string{"loan.interest_account_id=" + ledger.KeyContractAccountSameAsLoan}},
		"currency":        {func(in *ledger.ContractInput) { in.Loan.LoanAccountID = eur }, []string{"loan.loan_account_id=" + ledger.KeyContractAccountCurrency}},
		"unknown account": {func(in *ledger.ContractInput) { in.Loan.PaymentAccountID = 9999 }, []string{"loan.payment_account_id=" + ledger.KeyContractAccountUnknown}},
	}
	for name, tt := range cases {
		in := env.loanIn(ledger.RepaymentEqual)
		tt.change(&in)
		_, vs, err := env.svc.CreateContract(env.ctx, in, false)
		if err != nil {
			t.Fatal(err)
		}
		wantKeys(t, name, vs, tt.want...)
	}
}

// Периодичность платежа - одно правило: второе не сохраняется, без него открытие не проводится, после открытия правило
// меняется только изменением условий, а реквизиты - не меняются в диалоге договора.
func TestLoanPaymentRuleAndOpen(t *testing.T) {
	env := newLoanEnv(t)
	c, _, _ := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentEqual), false)
	opening := env.newOp(c, ledger.ContractOpOpen)
	_, vs, err := env.svc.PostContractBatch(env.ctx, opening.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "open without a rule", vs, "rules="+ledger.KeyRemindTermsRuleCount)
	_, vs, _ = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 15},
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 25}})
	wantKeys(t, "two payment rules", vs, "rules[1].operation_id="+ledger.KeyRemindTermsRuleSingle)
	env.paymentRule(c, 15)
	if _, vs, err = env.svc.PostContractBatch(env.ctx, opening.ID); err != nil || len(vs) > 0 {
		t.Fatalf("open: violations = %+v, err = %v", vs, err)
	}
	_, vs, _ = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 20}})
	wantKeys(t, "change payment rule after open", vs, "rules="+ledger.KeyContractTermsLocked)
	if _, vs, err = env.svc.ReplaceContractRemindRules(env.ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 15},
		{Operation: ledger.ContractOpOtherPayment, Period: ledger.RemindMonth, DayNo: 1}}); err != nil || len(vs) > 0 {
		t.Fatalf("other rules stay editable: violations = %+v, err = %v", vs, err)
	}
	in := env.loanIn(ledger.RepaymentEqual)
	in.Loan.Rate, in.Loan.LoanAccountID = 1300, env.lint
	_, vs, _ = env.svc.UpdateContract(env.ctx, c.ID, in, false)
	wantKeys(t, "update after open", vs, "loan.rate="+ledger.KeyContractTermsLocked, "loan.loan_account_id="+ledger.KeyContractTermsLocked)
}

// Получение кредита и платежи: проводки, остаток долга, ограничения суммы кредита и долга, закрытие и отмены.
func TestLoanOperations(t *testing.T) {
	env := newLoanEnv(t)
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	d := env.drawdown(c, 20260110100000, 200000, true)
	if d.Amount != 200000 || d.Account.ID != env.pay || len(d.Lines) != 2 {
		t.Fatalf("drawdown = %+v", d)
	}
	if got := env.contract(c.ID).Balance; got != 200000 || env.balance(env.loan) != -200000 || env.balance(env.pay) != 200000 {
		t.Fatalf("debt = %d, loan = %d, pay = %d", got, env.balance(env.loan), env.balance(env.pay))
	}
	over := env.drawdown(c, 20260111100000, 100001, false)
	_, vs, _ := env.svc.PostContractBatch(env.ctx, over.ID)
	wantKeys(t, "drawdowns over the amount", vs, "amount="+ledger.KeyContractLoanAmountExceeded)
	big := env.payment(c, 20260115100000, 200001, 0, false)
	_, vs, _ = env.svc.PostContractBatch(env.ctx, big.ID)
	wantKeys(t, "body over the debt", vs, "body="+ledger.KeyContractLoanBodyExceedsDebt)
	// Платеж: тело и проценты; проценты - с банком (счет ведется по контрагентам), счет оплаты - без контрагента.
	p, vs, err := env.svc.UpdateLoanPayment(env.ctx, big.ID, ledger.ContractLoanPaymentInput{DateTime: 20260115100000, Body: 50000,
		Interest: 1000})
	if err != nil || len(vs) > 0 || p.Body != 50000 || p.Interest != 1000 || p.Amount != 51000 || len(p.Lines) != 3 {
		t.Fatalf("update payment: %+v, violations = %+v, err = %v", p, vs, err)
	}
	p = env.postP(p.ID)
	if got := env.glCounterparties(p); !reflect.DeepEqual(got, map[ledger.AccountID][]ledger.CounterpartyID{env.loan: {0},
		env.lint: {env.bank}, env.pay: {0}}) {
		t.Errorf("payment counterparties = %v", got)
	}
	if got := env.contract(c.ID).Balance; got != 150000 || env.balance(env.lint) != 1000 || env.balance(env.pay) != 149000 {
		t.Errorf("debt after payment = %d", got)
	}
	interestOnly := env.payment(c, 20260116100000, 0, 700, false)
	if len(interestOnly.Lines) != 2 || interestOnly.Body != 0 || interestOnly.Interest != 700 {
		t.Errorf("interest-only payment = %+v", interestOnly)
	}
	_, vs, _ = env.svc.UpdateLoanDrawdown(env.ctx, interestOnly.ID, ledger.ContractLoanDrawdownInput{Amount: 1})
	wantKeys(t, "drawdown update of a payment", vs, "id="+ledger.KeyContractNotLoanOperation)
	_, vs, _ = env.svc.CreateLoanPayment(env.ctx, ledger.ContractLoanPaymentInput{ContractID: c.ID, DateTime: 20260116100000,
		AccountID: env.loan, Body: 1})
	wantKeys(t, "payment from the loan account", vs, "account_id="+ledger.KeyContractAccountSameAsLoan)
	_, vs, _ = env.svc.CreateLoanPayment(env.ctx, ledger.ContractLoanPaymentInput{ContractID: c.ID, DateTime: 20270116100000, Body: 1})
	wantKeys(t, "out of range", vs, "date_time="+ledger.KeyContractDateOutOfRange)
	// Прочий платеж: счет оплаты по умолчанию - счет оплаты кредита; счет кредита как счет расхода - нарушение; долг не меняет.
	_, vs, _ = env.svc.CreateOtherPayment(env.ctx, ledger.ContractOtherPaymentInput{ContractID: c.ID, DateTime: 20260117100000,
		ExpenseAccountID: env.loan, Amount: 300})
	wantKeys(t, "penalty on the loan account", vs, "expense_account_id="+ledger.KeyContractAccountSameAsLoan)
	penalty, vs, err := env.svc.CreateOtherPayment(env.ctx, ledger.ContractOtherPaymentInput{ContractID: c.ID, DateTime: 20260117100000,
		ExpenseAccountID: env.lint, Amount: 300})
	if err != nil || len(vs) > 0 || penalty.Account.ID != env.pay {
		t.Fatalf("penalty: %+v, violations = %+v, err = %v", penalty, vs, err)
	}
	env.postP(penalty.ID)
	// Отмена получения сделала бы долг отрицательным; отмена открытия - есть проведенные операции; закрытие - есть долг.
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, d.ID)
	wantKeys(t, "unpost drawdown", vs, "id="+ledger.KeyContractLoanDebtNegative)
	opening := env.queryInt(`SELECT id FROM contract_batch WHERE contract_id = ? AND operation_id = 'open'`, int64(c.ID))
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, ledger.ContractBatchID(opening))
	wantKeys(t, "unpost opening", vs, "id="+ledger.KeyContractHasPostedOperations)
	closing := env.newOp(c, ledger.ContractOpClose)
	_, vs, _ = env.svc.PostContractBatch(env.ctx, closing.ID)
	wantKeys(t, "close with debt", vs, "id="+ledger.KeyContractLoanDebtNotZero)
	// Остаток долга погашен - закрытие проводится; пока договор закрыт, отмена проведения платежа запрещена.
	last := env.payment(c, 20260120100000, 150000, 0, true)
	if _, vs, err = env.svc.PostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("close: violations = %+v, err = %v", vs, err)
	}
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, last.ID)
	wantKeys(t, "unpost while closed", vs, "id="+ledger.KeyContractClosed)
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("reopen: violations = %+v, err = %v", vs, err)
	}
	if _, vs, err = env.svc.UnpostContractBatch(env.ctx, last.ID); err != nil || len(vs) > 0 || env.contract(c.ID).Balance != 150000 {
		t.Fatalf("unpost payment: violations = %+v, err = %v", vs, err)
	}
	// Счет кредита не меняется, пока у договора есть операции (в том числе у черновика).
	draft, _, _ := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentEqual), false)
	env.newOp(draft, ledger.ContractOpOpen)
	in := env.loanIn(ledger.RepaymentEqual)
	other := env.createOK(ledger.AccountInput{Code: "LOAN2", Name: "LOAN2", Currency: "USD", Kind: ledger.KindLiabilities}).ID
	in.Loan.LoanAccountID = other
	_, vs, _ = env.svc.UpdateContract(env.ctx, draft.ID, in, false)
	wantKeys(t, "loan account with operations", vs, "loan.loan_account_id="+ledger.KeyContractHasOperations)
}

// Изменение условий кредита: проверки по проведенным операциям, замена реквизитов и правила платежа, отмена.
func TestLoanAmend(t *testing.T) {
	env := newLoanEnv(t)
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	env.drawdown(c, 20260110100000, 200000, true)
	env.payment(c, 20260115100000, 10000, 500, true)
	env.payment(c, 20260215100000, 10000, 500, true)
	terms := env.contract(c.ID).Terms().Input()
	if terms.Loan == nil || terms.Loan.PaymentRule != (ledger.RemindRule{Period: ledger.RemindMonth, DayNo: 15}) {
		t.Fatalf("terms = %+v", terms.Loan)
	}
	bad := terms
	badLoan := *terms.Loan
	badLoan.Amount, badLoan.PaymentsCount, badLoan.InterestAccountID = 199999, 1, env.loan
	badLoan.PaymentRule = ledger.RemindRule{Period: "x", DayNo: 1}
	bad.Loan = &badLoan
	_, vs, _ := env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: 20260301100000, Terms: bad})
	wantKeys(t, "bad loan terms", vs, "loan.payment_period_kind="+ledger.KeyRemindPeriodInvalid,
		"loan.interest_account_id="+ledger.KeyContractAccountSameAsLoan, "loan.amount="+ledger.KeyContractLoanAmountBelowDrawn,
		"loan.payments_count="+ledger.KeyContractLoanPaymentsBelowMade)
	newLoan := *terms.Loan
	newLoan.Rate, newLoan.PaymentsCount, newLoan.RepaymentKind = 1500, 6, ledger.RepaymentAnnuity
	newLoan.PaymentRule = ledger.RemindRule{Period: ledger.RemindMonth, DayNo: 20}
	terms.Loan = &newLoan
	amend := env.postAmend(c, 20260301100000, terms)
	if amend.Amend == nil || amend.Amend.New.Loan == nil || amend.Amend.Old == nil || amend.Amend.Old.Loan == nil ||
		amend.Amend.Old.Loan.Rate != 1200 || amend.Amend.Old.Loan.PaymentRule.DayNo != 15 || amend.Amend.New.Loan.PaymentRule.DayNo != 20 {
		t.Fatalf("amendment = %+v", amend.Amend)
	}
	got := env.contract(c.ID)
	if rule, _ := got.PaymentRule(); got.Loan.Rate != 1500 || got.Loan.PaymentsCount != 6 || got.Loan.RepaymentKind != ledger.RepaymentAnnuity ||
		rule.DayNo != 20 || len(got.RemindRules) != 1 {
		t.Errorf("amended loan = %+v, rules = %+v", got.Loan, got.RemindRules)
	}
	if _, vs, err := env.svc.UnpostContractBatch(env.ctx, amend.ID); err != nil || len(vs) > 0 {
		t.Fatalf("unpost amendment: violations = %+v, err = %v", vs, err)
	}
	got = env.contract(c.ID)
	if rule, _ := got.PaymentRule(); got.Loan.Rate != 1200 || got.Loan.PaymentsCount != 3 || rule.DayNo != 15 {
		t.Errorf("restored loan = %+v, rules = %+v", got.Loan, got.RemindRules)
	}
	if env.queryInt(`SELECT count(*) FROM contract_loan_amend WHERE old_rate IS NOT NULL`) != 0 {
		t.Error("previous values must be cleared")
	}
}

// Расчет платежей равными долями: исходная точка, черновики (учитываются и нет), пропуски, поправленное тело, предел R.
func TestLoanPaymentsCalc(t *testing.T) {
	env := newLoanEnv(t)
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	calc := func(periods int, drafts bool, value ledger.Amount) ledger.LoanSchedule {
		t.Helper()
		res, vs, err := env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: periods,
			IncludeDrafts: drafts, Value: value})
		if err != nil || len(vs) > 0 {
			t.Fatalf("preview: violations = %+v, err = %v", vs, err)
		}
		return res
	}
	_, vs, _ := env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 1})
	wantKeys(t, "no drawdown", vs, "id="+ledger.KeyLoanNoDrawdown)
	env.drawdown(c, 20260110100000, 300000, true)
	// R = 3 ограничивает 5 периодов; последний платеж гасит весь долг.
	res := calc(5, true, 0)
	want := []ledger.LoanScheduleRow{{Date: 20260115, Body: 100000, Interest: 493, Total: 100493, DebtAfter: 200000},
		{Date: 20260215, Body: 100000, Interest: 2038, Total: 102038, DebtAfter: 100000},
		{Date: 20260315, Body: 100000, Interest: 921, Total: 100921, DebtAfter: 0}}
	if res.StartDate != 20260110 || res.Debt != 300000 || res.Remaining != 3 || res.Computed != 100000 || !reflect.DeepEqual(res.Rows, want) {
		t.Fatalf("preview = %+v", res)
	}
	if n := env.queryInt(`SELECT count(*) FROM contract_batch WHERE operation_id = 'payment'`); n != 0 {
		t.Fatalf("preview created %d payments", n)
	}
	created, vs, err := env.svc.CreateLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 1, IncludeDrafts: true,
		TimeOfDay: 120000})
	if err != nil || len(vs) > 0 || len(created.Created) != 1 {
		t.Fatalf("create: %+v, violations = %+v, err = %v", created, vs, err)
	}
	draft, _ := env.svc.GetContractBatch(env.ctx, created.Created[0])
	if draft.Posted || draft.DateTime != 20260115120000 || draft.Body != 100000 || draft.Interest != 493 ||
		draft.Note != i18n.T(i18n.Default, remindNoteKey) || draft.Account.ID != env.pay {
		t.Errorf("draft = %+v", draft)
	}
	// С черновиками: исходная точка - черновик платежа; без них - получение, а дата черновика пропускается.
	res = calc(3, true, 0)
	if res.StartDate != 20260115 || res.Debt != 200000 || res.Remaining != 2 || len(res.Rows) != 2 || res.Rows[0].Interest != 2038 {
		t.Errorf("with drafts = %+v", res)
	}
	res = calc(3, false, 0)
	want = []ledger.LoanScheduleRow{{Date: 20260215, Body: 100000, Interest: 3551, Total: 103551, DebtAfter: 200000},
		{Date: 20260315, Body: 100000, Interest: 1841, Total: 101841, DebtAfter: 100000}}
	if res.StartDate != 20260110 || res.Debt != 300000 || res.Remaining != 3 || !reflect.DeepEqual(res.Rows, want) ||
		!reflect.DeepEqual(res.Skipped, []ledger.RemindDraftSkip{{Date: 20260115, Reason: ledger.RemindSkipExists}}) {
		t.Errorf("posted only = %+v", res)
	}
	// Поправленное тело больше расчетного: последний платеж (R = 1) - остаток долга.
	res = calc(2, true, 150000)
	if res.Computed != 100000 || res.Value != 150000 || len(res.Rows) != 2 || res.Rows[0].Body != 150000 || res.Rows[1].Body != 50000 ||
		res.Rows[1].Interest != 460 || res.Rows[1].DebtAfter != 0 {
		t.Errorf("override = %+v", res)
	}
	// Черновики на весь долг созданы - рассчитывать нечего.
	if _, vs, err = env.svc.CreateLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 5, IncludeDrafts: true}); err != nil || len(vs) > 0 {
		t.Fatalf("create rest: violations = %+v, err = %v", vs, err)
	}
	_, vs, _ = env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 1, IncludeDrafts: true})
	wantKeys(t, "no debt left", vs, "id="+ledger.KeyLoanNoDebt)
	_, vs, _ = env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 0, TimeOfDay: -1})
	wantKeys(t, "bad request", vs, "periods="+ledger.KeyLoanPeriodsInvalid, "time_of_day="+ledger.KeyRemindTimeInvalid)
	_, vs, _ = env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: env.openC().ID, Periods: 1})
	wantKeys(t, "not a loan", vs, "kind_id="+ledger.KeyContractOperationUnsupported)
	draftLoan, _, _ := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentEqual), false)
	_, vs, _ = env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: draftLoan.ID, Periods: 1})
	wantKeys(t, "not open", vs, "id="+ledger.KeyContractNotOpen)
}

// Расчет аннуитета: даты вне срока договора пропускаются, черновики создаются в местное время пользователя.
func TestLoanPaymentsAnnuityLocalTime(t *testing.T) {
	env := newLoanEnv(t)
	pinLocation(t, time.FixedZone("UTC+3", 3*3600))
	in := env.loanIn(ledger.RepaymentAnnuity)
	in.DateEnd = 20260220
	c := env.openLoan(in)
	env.drawdown(c, 20260110100000, 300000, true)
	res, vs, err := env.svc.CreateLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 3, IncludeDrafts: true,
		TimeOfDay: 10000})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: violations = %+v, err = %v", vs, err)
	}
	a := ledger.LoanScheduleValue(ledger.RepaymentAnnuity, 1200, ledger.RemindRule{Period: ledger.RemindMonth, DayNo: 15}, 300000, 3)
	if res.Computed != a || len(res.Rows) != 2 || len(res.Created) != 2 || res.Rows[0].Total != a ||
		!reflect.DeepEqual(res.Skipped, []ledger.RemindDraftSkip{{Date: 20260315, Reason: ledger.RemindSkipOutOfRange}}) {
		t.Fatalf("result = %+v (A %d)", res, a)
	}
	var stamps []int64
	for _, id := range res.Created {
		b, _ := env.svc.GetContractBatch(env.ctx, id)
		stamps = append(stamps, b.DateTime)
	}
	// Местное 15-е 01:00 (UTC+3) - 14-е 22:00 UTC.
	if want := []int64{20260114220000, 20260214220000}; !reflect.DeepEqual(stamps, want) {
		t.Errorf("stamps = %v, want %v", stamps, want)
	}
}

// purchase проводит операцию главной книги вне договоров - покупку по счету account на сумму amount в момент dt: Дт
// счет расходов TAX (с банком) / Кт account.
func (e *loanEnv) purchase(account ledger.AccountID, dt int64, amount ledger.Amount) ledger.Batch {
	e.t.Helper()
	b := e.saveBatch(ledger.BatchInput{DateTime: dt, Notes: "purchase", Lines: []ledger.BatchLineInput{
		{AccountID: e.tax, Amount: amount, CounterpartyID: e.bank}, {AccountID: account, Amount: -amount}}})
	posted, vs, err := e.svc.PostBatch(e.ctx, b.ID)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("post purchase: violations = %+v, err = %v", vs, err)
	}
	return posted
}

// Возобновляемая линия: выделенный счет, долг по всем проводкам счета (и покупкам вне договора), лимит при получении,
// отмене платежа и изменении условий, тело платежа не больше долга, закрытие с долгом, вид не меняется после открытия.
func TestRevolvingLoan(t *testing.T) {
	env := newLoanEnv(t)
	card := env.createOK(ledger.AccountInput{Code: "CARD", Name: "CARD", Currency: "USD", Kind: ledger.KindLiabilities}).ID
	if _, vs, err := env.svc.CreateContract(env.ctx, env.loanIn(ledger.RepaymentEqual), false); err != nil || len(vs) > 0 {
		t.Fatalf("plain loan: violations = %+v, err = %v", vs, err)
	}
	in := env.loanIn(ledger.RepaymentEqual)
	in.Loan.Revolving = true
	// Счет кредита другого договора - не выделенный.
	_, vs, _ := env.svc.CreateContract(env.ctx, in, false)
	wantKeys(t, "shared loan account", vs, "loan.loan_account_id="+ledger.KeyContractLoanAccountNotDedicated)
	in.Loan.LoanAccountID = card
	c, vs, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || len(vs) > 0 || !c.Loan.Revolving || !c.IsRevolving() {
		t.Fatalf("create revolving: %+v, violations = %+v, err = %v", c.Loan, vs, err)
	}
	// Повторное сохранение того же договора - не нарушение; счет карты в другом кредите, второй линии и вкладе - нарушение.
	if _, vs, err = env.svc.UpdateContract(env.ctx, c.ID, in, false); err != nil || len(vs) > 0 {
		t.Fatalf("update revolving: violations = %+v, err = %v", vs, err)
	}
	for name, revolving := range map[string]bool{"plain loan on the card": false, "second revolving": true} {
		other := env.loanIn(ledger.RepaymentEqual)
		other.Loan.LoanAccountID, other.Loan.Revolving = card, revolving
		_, vs, _ = env.svc.CreateContract(env.ctx, other, false)
		wantKeys(t, name, vs, "loan.loan_account_id="+ledger.KeyContractLoanAccountNotDedicated)
	}
	dep := ledger.ContractInput{CounterpartyID: env.bank, Kind: ledger.ContractKindDeposit, Currency: "USD", DateStart: 20260101,
		Deposit: &ledger.ContractDepositInput{Rate: 100, DepositAccountID: card, InterestAccountID: env.plain, PayoutAccountID: env.pay}}
	_, vs, _ = env.svc.CreateContract(env.ctx, dep, false)
	wantKeys(t, "deposit on the card", vs, "deposit.deposit_account_id="+ledger.KeyContractLoanAccountNotDedicated)
	// Вторая линия на счете карты сохраняется после подтверждения предупреждения, но открыть первую с ней нельзя.
	second := env.loanIn(ledger.RepaymentEqual)
	second.Loan.LoanAccountID, second.Loan.Revolving = card, true
	draft, vs, err := env.svc.CreateContract(env.ctx, second, true)
	if err != nil || draft.ID == 0 {
		t.Fatalf("confirmed second revolving: violations = %+v, err = %v", vs, err)
	}
	wantKeys(t, "confirmed second revolving", vs, "loan.loan_account_id="+ledger.KeyContractLoanAccountNotDedicated)
	env.paymentRule(c, 15)
	open := env.newOp(c, ledger.ContractOpOpen)
	_, vs, err = env.svc.PostContractBatch(env.ctx, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "open with a shared card", vs, "loan.loan_account_id="+ledger.KeyContractLoanAccountNotDedicated)
	if _, err = env.svc.DeleteContract(env.ctx, draft.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = env.svc.DeleteContractBatch(env.ctx, open.ID); err != nil {
		t.Fatal(err)
	}
	c = env.postOp(c, ledger.ContractOpOpen)
	// Вид кредита после открытия не меняется.
	plain := in
	plainLoan := *in.Loan
	plainLoan.Revolving = false
	plain.Loan = &plainLoan
	_, vs, _ = env.svc.UpdateContract(env.ctx, c.ID, plain, false)
	wantKeys(t, "revolving after open", vs, "loan.revolving="+ledger.KeyContractTermsLocked)
	// Покупка по карте вне договора - долг линии; лимит 3 000,00.
	env.purchase(card, 20260105100000, 100000)
	if got := env.contract(c.ID); got.Balance != 100000 || got.Available() != 200000 {
		t.Fatalf("debt = %d, available = %d", got.Balance, got.Available())
	}
	over := env.drawdown(c, 20260106100000, 200001, false)
	_, vs, _ = env.svc.PostContractBatch(env.ctx, over.ID)
	wantKeys(t, "drawdown over the limit", vs, "amount="+ledger.KeyContractLoanLimitExceeded)
	env.drawdown(c, 20260107100000, 200000, true)
	big := env.payment(c, 20260110100000, 300001, 0, false)
	_, vs, _ = env.svc.PostContractBatch(env.ctx, big.ID)
	wantKeys(t, "body over the debt", vs, "body="+ledger.KeyContractLoanBodyExceedsDebt)
	paid := env.payment(c, 20260111100000, 250000, 1000, true)
	if got := env.contract(c.ID).Balance; got != 50000 {
		t.Fatalf("debt after payment = %d", got)
	}
	// Изменение условий: лимит не ниже текущего долга (проведенные получения 2 000,00 не ограничивают).
	terms := env.contract(c.ID).Terms().Input()
	terms.Loan.Amount = 49999
	_, vs, _ = env.svc.CreateContractAmend(env.ctx, ledger.ContractAmendInput{ContractID: c.ID, DateTime: 20260112100000, Terms: terms})
	wantKeys(t, "limit below the debt", vs, "loan.amount="+ledger.KeyContractLoanLimitBelowDebt)
	terms.Loan.Amount = 50000
	env.postAmend(c, 20260112100000, terms)
	// Покупки сверх лимита не проверяются; отмена платежа увеличила бы долг сверх лимита.
	env.purchase(card, 20260113100000, 10000)
	if got := env.contract(c.ID); got.Balance != 60000 || got.Available() != -10000 {
		t.Fatalf("over the limit: debt = %d, available = %d", got.Balance, got.Available())
	}
	_, vs, _ = env.svc.UnpostContractBatch(env.ctx, paid.ID)
	wantKeys(t, "unpost payment over the limit", vs, "id="+ledger.KeyContractLoanLimitExceeded)
	// Расчет платежей: долг - по счету карты, с черновиками - плюс получение и минус тело черновиков.
	for _, id := range []ledger.ContractBatchID{over.ID, big.ID} {
		if vs, err = env.svc.DeleteContractBatch(env.ctx, id); err != nil || len(vs) > 0 {
			t.Fatalf("delete draft %d: violations = %+v, err = %v", id, vs, err)
		}
	}
	env.drawdown(c, 20260114100000, 5000, false)
	env.payment(c, 20260114100000, 15000, 0, false)
	res, vs, err := env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 1})
	if err != nil || len(vs) > 0 || res.Debt != 60000 {
		t.Fatalf("preview: %+v, violations = %+v, err = %v", res, vs, err)
	}
	if res, vs, err = env.svc.PreviewLoanPayments(env.ctx, ledger.LoanPaymentsInput{ContractID: c.ID, Periods: 1,
		IncludeDrafts: true}); err != nil || len(vs) > 0 || res.Debt != 50000 {
		t.Fatalf("preview with drafts: %+v, violations = %+v, err = %v", res, vs, err)
	}
	// Закрытие - только без долга по счету карты.
	closing := env.newOp(c, ledger.ContractOpClose)
	_, vs, _ = env.svc.PostContractBatch(env.ctx, closing.ID)
	wantKeys(t, "close with debt", vs, "id="+ledger.KeyContractLoanDebtNotZero)
	env.payment(c, 20260115100000, 60000, 0, true)
	if _, vs, err = env.svc.PostContractBatch(env.ctx, closing.ID); err != nil || len(vs) > 0 {
		t.Fatalf("close: violations = %+v, err = %v", vs, err)
	}
}

// Тестовые данные: аннуитетный кредит открыт, по нему получение, два проведенных платежа и пени; кредит равными долями -
// черновик; кредитная карта - открытая возобновляемая линия: долг - остаток счета карты (покупки минус платеж и движения по
// карте).
func TestTestDataLoans(t *testing.T) {
	env := testDataEnv(t, time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC), i18n.Default, 100)
	list, err := env.svc.ListContracts(env.ctx, ledger.ContractFilter{Kind: ledger.ContractKindLoan})
	if err != nil || len(list) != 3 {
		t.Fatalf("loans = %d, err = %v", len(list), err)
	}
	card, equal, annuity := list[0], list[1], list[2]
	if card.State.ID != ledger.ContractOpen || !card.IsRevolving() || card.Balance != 345*100 || card.Available() != 1155*100 ||
		card.Balance != ledger.Amount(-env.queryInt(`SELECT balance FROM ledger_accounts WHERE id = ?`, int64(card.Loan.LoanAccount.ID))) {
		t.Errorf("credit card = %+v / %+v", card, card.Loan)
	}
	if equal.IsRevolving() || annuity.IsRevolving() {
		t.Error("only the credit card is revolving")
	}
	if equal.State.ID != ledger.ContractDraft || equal.Loan.RepaymentKind != ledger.RepaymentEqual || len(equal.RemindRules) != 1 {
		t.Errorf("equal loan = %+v", equal)
	}
	rule, _ := annuity.PaymentRule()
	if annuity.State.ID != ledger.ContractOpen || annuity.Loan.RepaymentKind != ledger.RepaymentAnnuity ||
		rule != (ledger.RemindRule{Period: ledger.RemindMonth, DayNo: 15}) {
		t.Errorf("annuity loan = %+v", annuity)
	}
	ops, err := env.svc.ListContractBatches(env.ctx, ledger.ContractBatchFilter{Contract: annuity.ID})
	if err != nil {
		t.Fatal(err)
	}
	count := map[ledger.ContractOperationID]int{}
	var bodies ledger.Amount
	for _, b := range ops {
		if !b.Posted {
			t.Errorf("operation %d is not posted", b.ID)
		}
		count[b.Operation.ID]++
		bodies += b.Body
	}
	if !reflect.DeepEqual(count, map[ledger.ContractOperationID]int{ledger.ContractOpOpen: 1, ledger.ContractOpDrawdown: 1,
		ledger.ContractOpPayment: 2, ledger.ContractOpOtherPayment: 1}) || annuity.Balance != annuity.Loan.Amount-bodies || bodies <= 0 {
		t.Errorf("operations = %v, debt = %d, bodies = %d", count, annuity.Balance, bodies)
	}
}

// Целостность в БД: реквизиты кредита только у вида «Банковский кредит», значения в диапазонах, счета не виртуальные и
// не становятся виртуальными, проведенное изменение условий кредита не меняется.
func TestLoanConstraints(t *testing.T) {
	env := newLoanEnv(t)
	work := env.newC()
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	ins := `INSERT INTO contract_loan (contract_id, kind_id, currency_id, rate, amount, payments_count, repayment_kind_id,
	  loan_account_id, interest_account_id, payment_account_id) VALUES (?, ?, 'USD', 0, ?, ?, ?, ?, ?, ?)`
	for name, args := range map[string][]any{
		"work kind":      {int64(work.ID), "work", 1, 1, "equal"},
		"wrong kind":     {int64(work.ID), "loan", 1, 1, "equal"},
		"zero amount":    {int64(c.ID), "loan", 0, 1, "equal"},
		"zero count":     {int64(c.ID), "loan", 1, 0, "equal"},
		"unknown repaid": {int64(c.ID), "loan", 1, 1, "x"},
	} {
		if err := env.exec(ins, append(args, int64(env.loan), int64(env.lint), int64(env.pay))...); err == nil {
			t.Errorf("%s: loan row accepted", name)
		}
	}
	if err := env.exec(`UPDATE contract_loan SET payment_account_id = ? WHERE contract_id = ?`, env.virtualAccount(),
		int64(c.ID)); err == nil || !strings.Contains(err.Error(), "virtual or trading") {
		t.Errorf("virtual payment account: err = %v", err)
	}
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.lint)); err == nil {
		t.Error("an account of a loan became virtual")
	}
	env.drawdown(c, 20260110100000, 1000, true)
	terms := env.contract(c.ID).Terms().Input()
	terms.Loan.Rate = 1300
	amend := env.postAmend(c, 20260201100000, terms)
	for _, q := range []string{`UPDATE contract_loan_amend SET new_rate = 1 WHERE batch_id = ?`,
		`UPDATE contract_loan_amend SET old_rate = 1 WHERE batch_id = ?`, `DELETE FROM contract_loan_amend WHERE batch_id = ?`} {
		if err := env.exec(q, int64(amend.ID)); err == nil {
			t.Errorf("%s: posted amendment changed", q)
		}
	}
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE id = ?`, int64(env.pay)); err == nil {
		t.Error("an account of a loan amendment became virtual")
	}
}
