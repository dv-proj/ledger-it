package ledger

import (
	"reflect"
	"testing"
)

func TestLoanEnums(t *testing.T) {
	if !ContractKindLoan.AllowsOperation(ContractOpDrawdown) || !ContractKindLoan.AllowsOperation(ContractOpPayment) ||
		!ContractKindLoan.AllowsOperation(ContractOpOtherPayment) || ContractKindDeposit.AllowsOperation(ContractOpPayment) {
		t.Error("loan operations are wrong")
	}
	if !ContractOpDrawdown.HasAmount() || !ContractOpPayment.IsLoanOperation() || ContractOpTopup.IsLoanOperation() ||
		!ContractOpPayment.Plannable() {
		t.Error("loan operation flags are wrong")
	}
	if !RepaymentAnnuity.Valid() || ContractRepaymentKindID("x").Valid() || RepaymentEqual.NameKey() != "contract_repayment_kind.equal" {
		t.Error("repayment kinds are wrong")
	}
	if !reflect.DeepEqual(ContractKindLoan.TermsRemindOperations(), []ContractOperationID{ContractOpPayment}) ||
		ContractKindDeposit.TermsRemindOperations() != nil {
		t.Error("terms remind operations are wrong")
	}
	if !ContractLoanDrawdown.IsAuto() || !ContractLoanPayment.IsAuto() {
		t.Error("loan ledger operations must be automatic")
	}
}

func TestContractLoanInputViolations(t *testing.T) {
	in := ContractInput{Kind: ContractKindLoan, Loan: &ContractLoanInput{Rate: 1000, Amount: 100, PaymentsCount: 3,
		RepaymentKind: RepaymentEqual, LoanAccountID: 1, InterestAccountID: 2, PaymentAccountID: 3}}
	if vs := ContractLoanInputViolations(in); len(vs) != 0 {
		t.Fatalf("valid loan: %+v", vs)
	}
	in.Loan = &ContractLoanInput{Rate: -1, RepaymentKind: "x"}
	want := []string{"loan.rate=" + KeyContractLoanRateInvalid, "loan.amount=" + KeyContractLoanAmountInvalid,
		"loan.payments_count=" + KeyContractLoanPaymentsCountInvalid, "loan.repayment_kind_id=" + KeyContractLoanRepaymentKindInvalid,
		"loan.loan_account_id=" + KeyContractLoanAccountRequired, "loan.interest_account_id=" + KeyContractLoanAccountRequired,
		"loan.payment_account_id=" + KeyContractLoanAccountRequired}
	if got := contractKeys(ContractLoanInputViolations(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	in.Loan = nil
	if got := contractKeys(ContractLoanInputViolations(in)); !reflect.DeepEqual(got, []string{"loan=" + KeyContractLoanRequired}) {
		t.Errorf("no loan = %v", got)
	}
	if vs := ContractLoanInputViolations(ContractInput{Kind: ContractKindWork}); len(vs) != 0 {
		t.Errorf("work contract: %+v", vs)
	}
}

func TestContractLoanPaymentInputViolations(t *testing.T) {
	cases := map[string]struct {
		body, interest Amount
		want           []string
	}{
		"body and interest": {5, 3, nil},
		"interest only":     {0, 3, nil},
		"zero":              {0, 0, []string{"amount=" + KeyContractLoanPaymentInvalid}},
		"negative body":     {-1, 3, []string{"body=" + KeyContractLoanPaymentInvalid}},
		"negative interest": {5, -3, []string{"interest=" + KeyContractLoanPaymentInvalid}},
	}
	for name, tt := range cases {
		in := ContractLoanPaymentInput{DateTime: 20260101120000, Body: tt.body, Interest: tt.interest}
		if got := contractKeys(ContractLoanPaymentInputViolations(in)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
	if got := contractKeys(ContractLoanDrawdownInputViolations(ContractLoanDrawdownInput{DateTime: 1})); !reflect.DeepEqual(got,
		[]string{"date_time=" + KeyContractDateInvalid, "amount=" + KeyContractAmountInvalid}) {
		t.Errorf("drawdown = %v", got)
	}
}

func TestContractLoanLines(t *testing.T) {
	l := ContractLoan{LoanAccount: InventAccount{AccountRef: AccountRef{ID: 1}}, InterestAccount: InventAccount{AccountRef: AccountRef{ID: 2}}}
	if got := ContractLoanDrawdownLines(l, 3, 100); !reflect.DeepEqual(got, []ContractDepositLine{{3, 100}, {1, -100}}) {
		t.Errorf("drawdown lines = %v", got)
	}
	if got := ContractLoanPaymentLines(l, 3, 70, 30); !reflect.DeepEqual(got, []ContractDepositLine{{1, 70}, {2, 30}, {3, -100}}) {
		t.Errorf("payment lines = %v", got)
	}
	if got := ContractLoanPaymentLines(l, 3, 0, 30); !reflect.DeepEqual(got, []ContractDepositLine{{2, 30}, {3, -30}}) {
		t.Errorf("interest-only lines = %v", got)
	}
	if got := ContractLoanPaymentLines(l, 3, 70, 0); !reflect.DeepEqual(got, []ContractDepositLine{{1, 70}, {3, -70}}) {
		t.Errorf("body-only lines = %v", got)
	}
	c := Contract{Loan: &l, Balance: 50}
	payment := ContractBatch{Operation: ContractOperation{ID: ContractOpPayment}, Body: 70,
		Lines: []ContractLine{{Account: l.LoanAccount, Amount: 70}, {Account: l.InterestAccount, Amount: 30}}}
	if got := c.BalanceEffect(payment); got != -70 {
		t.Errorf("payment effect = %d", got)
	}
	if got := contractKeys(ContractLoanPostViolations(c, payment, 0)); !reflect.DeepEqual(got, []string{"body=" + KeyContractLoanBodyExceedsDebt}) {
		t.Errorf("body over debt = %v", got)
	}
	c.Loan.Amount = 100
	drawdown := ContractBatch{Operation: ContractOperation{ID: ContractOpDrawdown}, Amount: 40}
	if vs := ContractLoanPostViolations(c, drawdown, 60); len(vs) != 0 {
		t.Errorf("drawdown up to the amount: %v", vs)
	}
	if got := contractKeys(ContractLoanPostViolations(c, drawdown, 61)); !reflect.DeepEqual(got, []string{"amount=" + KeyContractLoanAmountExceeded}) {
		t.Errorf("drawdown over the amount = %v", got)
	}
	if got := contractKeys(ContractBalanceViolations(c, -1)); !reflect.DeepEqual(got, []string{"id=" + KeyContractLoanDebtNegative}) {
		t.Errorf("negative debt = %v", got)
	}
	if got := contractKeys(ContractCloseViolations(c)); !reflect.DeepEqual(got, []string{"id=" + KeyContractLoanDebtNotZero}) {
		t.Errorf("close with debt = %v", got)
	}
}

// Открытие кредита требует ровно одного правила периодичности платежа; второе правило отклоняется при сохранении.
func TestLoanPaymentRuleCount(t *testing.T) {
	c := Contract{Kind: ContractKind{ID: ContractKindLoan}}
	if got := contractKeys(ContractOpenViolations(c)); !reflect.DeepEqual(got, []string{"rules=" + KeyRemindTermsRuleCount}) {
		t.Errorf("no rule = %v", got)
	}
	c.RemindRules = []ContractRemindRule{{Operation: ContractOpPayment, Period: RemindMonth, DayNo: 15},
		{Operation: ContractOpDrawdown, Period: RemindMonth, DayNo: 1}}
	if vs := ContractOpenViolations(c); len(vs) != 0 {
		t.Errorf("one rule: %v", vs)
	}
	rules := []ContractRemindRuleInput{{ContractOpPayment, RemindMonth, 15, nil}, {ContractOpPayment, RemindMonth, 20, nil},
		{ContractOpOtherPayment, RemindMonth, 1, nil}, {ContractOpOtherPayment, RemindMonth, 2, nil}}
	if got := contractKeys(RemindRulesViolations(ContractKindLoan, rules)); !reflect.DeepEqual(got,
		[]string{"rules[1].operation_id=" + KeyRemindTermsRuleSingle}) {
		t.Errorf("two payment rules = %v", got)
	}
}

// Условия кредита: правило периодичности входит в условия, изменение блока замечает Same, проверки новых значений.
func TestLoanTerms(t *testing.T) {
	c := Contract{Kind: ContractKind{ID: ContractKindLoan}, DateStart: 20260101, Loan: &ContractLoan{Rate: 1290, Amount: 100,
		PaymentsCount: 12, RepaymentKind: RepaymentAnnuity},
		RemindRules: []ContractRemindRule{{Operation: ContractOpPayment, Period: RemindMonth, DayNo: 15}}}
	terms := c.Terms()
	if terms.Loan == nil || terms.Loan.PaymentRule != (RemindRule{RemindMonth, 15}) || !terms.Same(c.Terms()) {
		t.Fatalf("terms = %+v", terms.Loan)
	}
	in := ContractTermsInput{}.Completed(c)
	if in.Loan == nil || in.Loan.Rate != 1290 {
		t.Fatalf("completed = %+v", in.Loan)
	}
	changed := terms
	changedLoan := *terms.Loan
	changedLoan.PaymentRule.DayNo = 20
	changed.Loan = &changedLoan
	if changed.Same(terms) {
		t.Error("a changed payment rule must differ")
	}
	in.Loan.PaymentRule = RemindRule{RemindMonth, 40}
	in.Loan.Amount = 0
	want := []string{"loan.amount=" + KeyContractLoanAmountInvalid, "loan.interest_account_id=" + KeyContractLoanAccountRequired,
		"loan.payment_account_id=" + KeyContractLoanAccountRequired, "loan.payment_day_no=" + KeyRemindDayInvalid}
	if got := contractKeys(ContractAmendInputViolations(c, 20260301120000, in)); !reflect.DeepEqual(got, want) {
		t.Errorf("amend violations = %v, want %v", got, want)
	}
	in.Loan.PaymentRule = RemindRule{RemindDays, 30}
	c.DateStart = 0
	if got := contractKeys(loanPaymentRuleViolations(in.Loan.PaymentRule, c.DateStart)); !reflect.DeepEqual(got,
		[]string{"date_start=" + KeyRemindStartRequired}) {
		t.Errorf("days rule without start = %v", got)
	}
	if got := contractKeys(ContractLoanTermsLimitViolations(c, ContractLoanTermsInput{Amount: 99, PaymentsCount: 1}, 100, 2)); !reflect.DeepEqual(got,
		[]string{"loan.amount=" + KeyContractLoanAmountBelowDrawn, "loan.payments_count=" + KeyContractLoanPaymentsBelowMade}) {
		t.Errorf("limit violations = %v", got)
	}
	// После открытия реквизиты кредита в диалоге договора не меняются, правило платежа - только изменением условий.
	c.State.ID = ContractOpen
	lockIn := ContractInput{Loan: &ContractLoanInput{Rate: 1, Amount: 100, PaymentsCount: 12, RepaymentKind: RepaymentAnnuity}}
	if got := contractKeys(LockedTermsViolations(c, lockIn)); !reflect.DeepEqual(got, []string{"loan.rate=" + KeyContractTermsLocked}) {
		t.Errorf("locked = %v", got)
	}
	if got := contractKeys(LockedRemindRulesViolations(c, nil)); !reflect.DeepEqual(got, []string{"rules=" + KeyContractTermsLocked}) {
		t.Errorf("locked rules = %v", got)
	}
	// Возобновляемость - вид кредита: после открытия не меняется.
	lockIn.Loan.Rate, lockIn.Loan.Revolving = c.Loan.Rate, true
	if got := contractKeys(LockedTermsViolations(c, lockIn)); !reflect.DeepEqual(got, []string{"loan.revolving=" + KeyContractTermsLocked}) {
		t.Errorf("locked revolving = %v", got)
	}
}

// Возобновляемая линия: лимит вместо суммы получений, доступный остаток, лимит при изменении условий, долг расчета.
func TestRevolvingLoan(t *testing.T) {
	c := Contract{Kind: ContractKind{ID: ContractKindLoan}, Balance: 70, Loan: &ContractLoan{Amount: 100, Revolving: true}}
	if !c.IsRevolving() || c.Available() != 30 {
		t.Fatalf("available = %d", c.Available())
	}
	drawdown := ContractBatch{Operation: ContractOperation{ID: ContractOpDrawdown}, Amount: 30}
	// Сумма прошлых получений не важна: проверяется долг после получения против лимита.
	if vs := ContractLoanPostViolations(c, drawdown, 1000); len(vs) != 0 {
		t.Errorf("drawdown up to the limit: %v", vs)
	}
	drawdown.Amount = 31
	if got := contractKeys(ContractLoanPostViolations(c, drawdown, 0)); !reflect.DeepEqual(got, []string{"amount=" + KeyContractLoanLimitExceeded}) {
		t.Errorf("drawdown over the limit = %v", got)
	}
	// Отмена платежа: долг растет - не выше лимита; уменьшение долга при долге сверх лимита допустимо.
	if got := contractKeys(ContractLoanLimitViolations(c, FieldContractID, 101)); !reflect.DeepEqual(got, []string{"id=" + KeyContractLoanLimitExceeded}) {
		t.Errorf("unpost over the limit = %v", got)
	}
	over := c
	over.Balance = 150
	if over.Available() != -50 {
		t.Errorf("available over the limit = %d", over.Available())
	}
	if vs := ContractLoanLimitViolations(over, FieldContractID, 120); len(vs) != 0 {
		t.Errorf("debt decrease over the limit: %v", vs)
	}
	payment := ContractBatch{Operation: ContractOperation{ID: ContractOpPayment}, Body: 71}
	if got := contractKeys(ContractLoanPostViolations(c, payment, 0)); !reflect.DeepEqual(got, []string{"body=" + KeyContractLoanBodyExceedsDebt}) {
		t.Errorf("payment over the debt = %v", got)
	}
	if got := contractKeys(ContractLoanTermsLimitViolations(c, ContractLoanTermsInput{Amount: 69, PaymentsCount: 1}, 1000, 0)); !reflect.DeepEqual(got,
		[]string{"loan.amount=" + KeyContractLoanLimitBelowDebt}) {
		t.Errorf("limit below debt = %v", got)
	}
	if vs := ContractLoanTermsLimitViolations(c, ContractLoanTermsInput{Amount: 70, PaymentsCount: 1}, 1000, 0); len(vs) != 0 {
		t.Errorf("limit equal to debt: %v", vs)
	}
	if c.Balance = 0; len(ContractCloseViolations(c)) != 0 {
		t.Error("close without debt must pass")
	}
	// Долг расчета - текущий долг по счету (Balance), с черновиками - плюс их получения и минус их тело.
	c.Balance = 500
	batches := []ContractBatch{
		{Operation: ContractOperation{ID: ContractOpDrawdown}, DateTime: 20260110100000, Posted: true, Amount: 1000},
		{Operation: ContractOperation{ID: ContractOpDrawdown}, DateTime: 20260112100000, Amount: 200},
		{Operation: ContractOperation{ID: ContractOpPayment}, DateTime: 20260215100000, Amount: 60, Body: 50},
	}
	if got := LoanStateOfContract(c, batches, false); got.Debt != 500 || !got.HasDrawdown {
		t.Errorf("posted only = %+v", got)
	}
	if got := LoanStateOfContract(c, batches, true); got.Debt != 650 || got.Start != 20260215100000 {
		t.Errorf("with drafts = %+v", got)
	}
	// Карта без получений и платежей: долг от покупок, исходная точка - дата начала договора; без нее - нет точки отсчета.
	c.DateStart = 20260105
	if got := LoanStateOfContract(c, nil, true); got.Debt != 500 || !got.HasDrawdown || got.StartDate != 20260105 || got.Start != 0 {
		t.Errorf("card without drawdowns = %+v", got)
	}
	if got := LoanStateOfContract(c, batches[2:], true); got.StartDate != 0 || got.Start != 20260215100000 {
		t.Errorf("card with a payment = %+v", got)
	}
	c.DateStart = 0
	if got := LoanStateOfContract(c, nil, true); got.HasDrawdown || len(LoanStateViolations(got, 10)) == 0 {
		t.Errorf("card without start date = %+v", got)
	}
	c.Loan.Revolving = false
	if got := LoanStateOfContract(c, batches, false); got.Debt != 1000 {
		t.Errorf("not revolving = %+v", got)
	}
}

func TestLoanStateOf(t *testing.T) {
	op := func(id ContractOperationID, dt int64, posted bool, amount, body Amount) ContractBatch {
		return ContractBatch{Operation: ContractOperation{ID: id}, DateTime: dt, Posted: posted, Amount: amount, Body: body}
	}
	batches := []ContractBatch{
		op(ContractOpDrawdown, 20260110100000, true, 1000, 0),
		op(ContractOpDrawdown, 20260112100000, false, 500, 0),
		op(ContractOpPayment, 20260215100000, true, 120, 100),
		op(ContractOpPayment, 20260315100000, false, 110, 100),
		op(ContractOpPayment, 20260320100000, true, 7, 0),
		op(ContractOpOtherPayment, 20260401100000, true, 9, 0),
	}
	if got := LoanStateOf(batches, true); got != (LoanState{Debt: 1300, Made: 2, Start: 20260320100000, HasDrawdown: true, LastPayment: 20260320100000}) {
		t.Errorf("with drafts = %+v", got)
	}
	if got := LoanStateOf(batches, false); got != (LoanState{Debt: 900, Made: 1, Start: 20260320100000, HasDrawdown: true, LastPayment: 20260320100000}) {
		t.Errorf("posted only = %+v", got)
	}
	if got := LoanStateOf(batches[:2], false); got != (LoanState{Debt: 1000, Start: 20260110100000, HasDrawdown: true}) {
		t.Errorf("no payments = %+v", got)
	}
	for name, tt := range map[string]struct {
		st    LoanState
		count int
		key   string
	}{
		"no drawdown": {LoanState{}, 3, KeyLoanNoDrawdown},
		"no debt":     {LoanState{HasDrawdown: true}, 3, KeyLoanNoDebt},
		"no payments": {LoanState{HasDrawdown: true, Debt: 5, Made: 3}, 3, KeyLoanNoPaymentsLeft},
	} {
		if got := contractKeys(LoanStateViolations(tt.st, tt.count)); !reflect.DeepEqual(got, []string{"id=" + tt.key}) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestLoanPaymentsInputViolations(t *testing.T) {
	if vs := LoanPaymentsInputViolations(LoanPaymentsInput{Periods: 120, TimeOfDay: 235959}); len(vs) != 0 {
		t.Errorf("valid: %v", vs)
	}
	want := []string{"periods=" + KeyLoanPeriodsInvalid, "value=" + KeyLoanValueInvalid, "time_of_day=" + KeyRemindTimeInvalid}
	if got := contractKeys(LoanPaymentsInputViolations(LoanPaymentsInput{Periods: 121, Value: -1, TimeOfDay: 126000})); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v", got)
	}
}

// Эталонные примеры расчета: значения посчитаны независимо (проценты - D × ставка × дни / дней в году, округление
// половины от нуля; аннуитет - A = D·i / (1 − (1 + i)^−R)).
func TestLoanSchedule(t *testing.T) {
	month := RemindRule{RemindMonth, 15}
	// Аннуитет: 12 000,00 под 12,90 % на 12 месяцев, получение 16 января.
	a := LoanScheduleValue(RepaymentAnnuity, 1290, month, 1_200_000, 12)
	if a != 107124 {
		t.Fatalf("annuity payment = %d, want 107124", a)
	}
	rows := LoanScheduleRows(RepaymentAnnuity, 1290, 1_200_000, 12, 20260116, []int64{20260215, 20260315, 20260415}, a)
	want := []LoanScheduleRow{{20260215, 94401, 12723, 107124, 1105599}, {20260315, 96183, 10941, 107124, 1009416},
		{20260415, 96065, 11059, 107124, 913351}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("annuity rows = %v, want %v", rows, want)
	}
	// Равными долями в високосном году: 6 000,00 под 9,90 % на 6 платежей; 29 дней до 29.02.2028 - 366 дней в году.
	body := LoanScheduleValue(RepaymentEqual, 990, month, 600_000, 6)
	rows = LoanScheduleRows(RepaymentEqual, 990, 600_000, 6, 20280131, []int64{20280229, 20280330}, body)
	if want := []LoanScheduleRow{{20280229, 100000, 4707, 104707, 500000}, {20280330, 100000, 4057, 104057, 400000}}; body != 100000 ||
		!reflect.DeepEqual(rows, want) {
		t.Errorf("equal rows = %v (body %d), want %v", rows, body, want)
	}
	if got := LoanInterest(600_000, 990, 20270131, 20270301); got != 4719 {
		t.Errorf("interest in a common year = %d, want 4719", got)
	}
	// R доходит до 1: последний платеж гасит весь долг, дальше дат нет.
	rows = LoanScheduleRows(RepaymentEqual, 1200, 1000, 3, 20260101, []int64{20260201, 20260301, 20260401, 20260501},
		LoanScheduleValue(RepaymentEqual, 1200, month, 1000, 3))
	if want := []LoanScheduleRow{{20260201, 333, 10, 343, 667}, {20260301, 333, 6, 339, 334}, {20260401, 334, 3, 337, 0}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("last payment rows = %v, want %v", rows, want)
	}
	a = LoanScheduleValue(RepaymentAnnuity, 1200, month, 100_000, 2)
	rows = LoanScheduleRows(RepaymentAnnuity, 1200, 100_000, 2, 20260101, []int64{20260201, 20260301}, a)
	if want := []LoanScheduleRow{{20260201, 49732, 1019, 50751, 50268}, {20260301, 50268, 463, 50731, 0}}; a != 50751 ||
		!reflect.DeepEqual(rows, want) {
		t.Errorf("annuity last rows = %v (A %d), want %v", rows, a, want)
	}
	// Ставка за период правила «раз в X дней» - ставка × X / 365; нулевая ставка - D / R.
	if got := LoanScheduleValue(RepaymentAnnuity, 1000, RemindRule{RemindDays, 30}, 500_000, 4); got != 127579 {
		t.Errorf("days annuity = %d, want 127579", got)
	}
	if got := LoanScheduleValue(RepaymentAnnuity, 0, month, 1000, 3); got != 333 {
		t.Errorf("zero rate annuity = %d, want 333", got)
	}
	// Поправленный платеж больше расчетного: долг гасится раньше, лишних строк нет; аннуитет меньше процентов - тело 0.
	rows = LoanScheduleRows(RepaymentEqual, 0, 1000, 5, 20260101, []int64{20260201, 20260301, 20260401}, 600)
	if want := []LoanScheduleRow{{20260201, 600, 0, 600, 400}, {20260301, 400, 0, 400, 0}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("override rows = %v, want %v", rows, want)
	}
	rows = LoanScheduleRows(RepaymentAnnuity, 1200, 100_000, 5, 20260101, []int64{20260201}, 500)
	if want := []LoanScheduleRow{{20260201, 0, 1019, 1019, 100_000}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("small annuity rows = %v, want %v", rows, want)
	}
}

// Аннуитет считается точно (целые числа, округление только в конце): эталоны посчитаны дробями без потери точности
// и совпадают с прежним расчетом в float64; большой долг и 360 платежей не переполняют.
func TestLoanScheduleValueAnnuityExact(t *testing.T) {
	month := RemindRule{RemindMonth, 15}
	tests := []struct {
		name      string
		rate      int64
		rule      RemindRule
		debt      Amount
		remaining int
		want      Amount
	}{
		{"1 000 000.00 at 12% for 12 months", 1200, month, 100_000_000, 12, 8_884_879},
		{"10^13 at 12% for 360 months", 1200, month, 10_000_000_000_000, 360, 102_861_259_693},
		{"10 000.00 at 0.01% for 12 months", 1, month, 1_000_000, 12, 83_338},
		{"500 000.00 at 7.5% for 360 months", 750, month, 50_000_000, 360, 349_607},
		{"5 000.00 at 10% every 30 days", 1000, RemindRule{RemindDays, 30}, 500_000, 4, 127_579},
		{"10^13 at 999.99% quarterly for 360", 99_999, RemindRule{RemindQuarter, 1}, 10_000_000_000_000, 360, 24_999_750_000_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LoanScheduleValue(RepaymentAnnuity, tt.rate, tt.rule, tt.debt, tt.remaining); got != tt.want {
				t.Errorf("annuity = %d, want %d", got, tt.want)
			}
		})
	}
}
