package database

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Счет налогов и взносов тестового плана (удержания с зарплаты), счета кредита банка и процентов по кредитам,
// работодатель, налоговая служба и профсоюз.
var (
	tdTaxes        = []string{slugExpenses, "taxes"}
	tdBankLoan     = []string{slugLiabilities, "bank_loan"}
	tdLoanInterest = []string{slugExpenses, "loan_interest"}
	tdEmployer     = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyEmployer)
	tdTaxCP        = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyTax)
	tdUnionCP      = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyUnion)
)

// Ключи названий видов начислений и удержаний тестовых договоров.
const (
	tdSalaryWage         = "testdata.contract_salary_wage"
	tdSalaryBonusMonth   = "testdata.contract_salary_bonus_month"
	tdSalaryBonusQuarter = "testdata.contract_salary_bonus_quarter"
	tdSalaryTax          = "testdata.contract_salary_ndfl"
	tdSalaryUnion        = "testdata.contract_salary_union"
)

// tdSalaryKind - вид начисления или удержания тестового справочника: ключ названия, счет (путь слагов), направление и
// полный код набора аналитик по умолчанию (пусто - не задан: в строку идет набор аналитик договора).
type tdSalaryKind struct {
	nameKey   string
	account   []string
	direction ledger.SalaryDirection
	value     string
}

// testSalaryKinds возвращает тестовый справочник «Начисления и удержания по зарплате»: три начисления на счет
// зарплаты (доход) и два удержания на счет налогов и взносов (расход); НДФЛ - с налоговой службой, профвзнос - с
// профсоюзом по умолчанию.
func testSalaryKinds() []tdSalaryKind {
	return []tdSalaryKind{
		{tdSalaryWage, tdSalary, ledger.SalaryAccrual, ""},
		{tdSalaryBonusMonth, tdSalary, ledger.SalaryAccrual, ""},
		{tdSalaryBonusQuarter, tdSalary, ledger.SalaryAccrual, ""},
		{tdSalaryTax, tdTaxes, ledger.SalaryDeduction, tdTaxCP},
		{tdSalaryUnion, tdTaxes, ledger.SalaryDeduction, tdUnionCP},
	}
}

// tdPayoutLine - строка тестовой выплаты: ключ названия вида и сумма в целых единицах валюты договора.
type tdPayoutLine struct {
	kindKey string
	units   int64
}

// tdPayout - тестовая выплата: момент, ключ примечания, строки и признак разноски.
type tdPayout struct {
	month, day, hour, minute int
	noteKey                  string
	lines                    []tdPayoutLine
	posted                   bool
}

// testPayouts возвращает тестовые выплаты по открытому договору: две разнесенные (оклад с месячной и с квартальной
// премией, налоги и взнос) и один черновик. Дни 14, 24 и 28 прошлого месяца.
func testPayouts() []tdPayout {
	return []tdPayout{
		{3, 14, 10, 20, "testdata.contract_payout_1", []tdPayoutLine{{tdSalaryWage, 3000}, {tdSalaryBonusMonth, 500},
			{tdSalaryTax, 455}, {tdSalaryUnion, 35}}, true},
		{3, 24, 15, 40, "testdata.contract_payout_2", []tdPayoutLine{{tdSalaryWage, 3000}, {tdSalaryBonusQuarter, 1200},
			{tdSalaryTax, 546}, {tdSalaryUnion, 42}}, true},
		{3, 28, 9, 15, "testdata.contract_payout_planned", []tdPayoutLine{{tdSalaryWage, 3000}, {tdSalaryTax, 390}}, false},
	}
}

// seedTestContracts создает тестовые договоры вида «Работа»: справочник начислений и удержаний, договор-черновик и
// открытый договор с работодателем (проведенная операция «Открыть»), по которому две разнесенные выплаты и один черновик
// выплаты. Все создается
// через сервис (CreateSalaryAccount, CreateContract, CreateStateOperation, CreatePayout, PostContractBatch); любое нарушение или
// ошибка прерывает создание. Выплаты идут на расчетный счет.
func seedTestContracts(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	analyticSets map[string]ledger.AnalyticSetID, first time.Time, params CreateParams) error {
	salary, err := seedTestSalaryKinds(ctx, svc, accounts, analyticSets, params)
	if err != nil {
		return err
	}
	payout, err := testAccountID(accounts, params, tdChecking)
	if err != nil {
		return err
	}
	income, err := testAccountID(accounts, params, tdSalary)
	if err != nil {
		return err
	}
	open, err := seedTestWorkContracts(ctx, svc, analyticSets[tdEmployer], income, first, params)
	if err != nil {
		return err
	}
	// Правила напоминаний открытого договора: выплата 5-го и 20-го числа каждого месяца.
	if _, vs, rerr := svc.ReplaceContractRemindRules(ctx, open, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5},
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 20}}); rerr != nil || len(vs) > 0 {
		return seedFailure("seed test remind rules of the work contract", vs, rerr)
	}
	for _, p := range testPayouts() {
		in := ledger.ContractPayoutInput{ContractID: open, DateTime: FormatDateTime(tdMoment(first, p.month, p.day, p.hour, p.minute)),
			Note: i18n.T(params.Language, p.noteKey), AccountID: payout}
		for _, l := range p.lines {
			in.Lines = append(in.Lines, ledger.ContractPayoutLineInput{SalaryAccountID: salary[l.kindKey],
				Amount: ledger.Amount(l.units * int64(params.Currency.Denom))})
		}
		saved, vs, cerr := svc.CreatePayout(ctx, in)
		if cerr != nil || len(vs) > 0 {
			return seedFailure("seed test contract payout "+p.noteKey, vs, cerr)
		}
		if !p.posted {
			continue
		}
		if _, vs, cerr = svc.PostContractBatch(ctx, saved.ID); cerr != nil || len(vs) > 0 {
			return seedFailure("post test contract payout "+p.noteKey, vs, cerr)
		}
	}
	if err = seedTestDeposits(ctx, svc, accounts, analyticSets[tdBank], first, params); err != nil {
		return err
	}
	return seedTestLoans(ctx, svc, accounts, analyticSets[tdBank], first, params)
}

// seedTestSalaryKinds создает тестовый справочник «Начисления и удержания по зарплате»; возвращает id по ключу названия.
func seedTestSalaryKinds(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	analyticSets map[string]ledger.AnalyticSetID, params CreateParams) (map[string]ledger.SalaryAccountID, error) {
	salary := map[string]ledger.SalaryAccountID{}
	for _, k := range testSalaryKinds() {
		acc, err := testAccountID(accounts, params, k.account)
		if err != nil {
			return nil, err
		}
		var cp ledger.AnalyticSetID
		if k.value != "" {
			if cp = analyticSets[k.value]; cp == 0 {
				return nil, fmt.Errorf("seed test data: analytic value %q not found", k.value)
			}
		}
		created, vs, cerr := svc.CreateSalaryAccount(ctx, ledger.SalaryAccountInput{Name: i18n.T(params.Language, k.nameKey),
			AccountID: acc, Direction: k.direction, AnalyticSetID: cp})
		if cerr != nil || len(vs) > 0 {
			return nil, seedFailure("seed test salary account "+k.nameKey, vs, cerr)
		}
		salary[k.nameKey] = created.ID
	}
	return salary, nil
}

// seedTestWorkContracts создает договор-черновик и открытый договор с работодателем employer (оклад и счет доходов
// income; проведенное изменение условий повышает оклад); возвращает id открытого.
func seedTestWorkContracts(ctx context.Context, svc *Service, employer ledger.AnalyticSetID, income ledger.AccountID,
	first time.Time, params CreateParams) (ledger.ContractID, error) {
	date := func(month, day int) int64 { return tdDate(first, month, day) }
	in := ledger.ContractInput{AnalyticSetID: employer, Kind: ledger.ContractKindWork, Currency: params.Currency.ID}
	// Договор-черновик: не открыт, операций нет.
	in.DateStart, in.Note = date(3, 20), i18n.T(params.Language, "testdata.contract_draft")
	if _, vs, err := svc.CreateContract(ctx, in, false); err != nil || len(vs) > 0 {
		return 0, seedFailure("seed test draft contract", vs, err)
	}
	in.DateStart, in.DateEnd, in.Note = date(3, 1), date(3, 28), i18n.T(params.Language, "testdata.contract_open")
	denom := int64(params.Currency.Denom)
	in.Work = &ledger.ContractWorkInput{Salary: ledger.Amount(3000 * denom), IncomeAccountID: income}
	open, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return 0, seedFailure("seed test open contract", vs, err)
	}
	// Операция «Открыть» создается и проводится: договор становится открытым.
	opening, vs, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: open.ID,
		Operation: ledger.ContractOpOpen, DateTime: FormatDateTime(tdMoment(first, 3, 2, 9, 0)),
		Note: i18n.T(params.Language, "testdata.contract_open_note")})
	if err != nil || len(vs) > 0 {
		return 0, seedFailure("create opening of the test contract", vs, err)
	}
	if _, vs, err = svc.PostContractBatch(ctx, opening.ID); err != nil || len(vs) > 0 {
		return 0, seedFailure("post opening of the test contract", vs, err)
	}
	// Изменение условий: оклад повышен (дата окончания и счет доходов прежние).
	amend := ledger.ContractAmendInput{ContractID: open.ID, DateTime: FormatDateTime(tdMoment(first, 3, 15, 12, 0)),
		Note: i18n.T(params.Language, "testdata.contract_amend_salary"), Terms: ledger.ContractTermsInput{DateEnd: in.DateEnd,
			Work: &ledger.ContractWorkInput{Salary: ledger.Amount(3300 * denom), IncomeAccountID: income}}}
	if err = seedTestAmend(ctx, svc, amend); err != nil {
		return 0, err
	}
	return open.ID, nil
}

// seedTestAmend создает и проводит изменение условий тестового договора.
func seedTestAmend(ctx context.Context, svc *Service, in ledger.ContractAmendInput) error {
	amend, vs, err := svc.CreateContractAmend(ctx, in)
	if err != nil || len(vs) > 0 {
		return seedFailure("create test contract amendment "+in.Note, vs, err)
	}
	if _, vs, err = svc.PostContractBatch(ctx, amend.ID); err != nil || len(vs) > 0 {
		return seedFailure("post test contract amendment "+in.Note, vs, err)
	}
	return nil
}

// tdDate возвращает дату YYYYMMDD тестовой записи (см. tdMoment).
func tdDate(first time.Time, month, day int) int64 { return tdYMD(tdMoment(first, month, day, 0, 0)) }

// tdYMD возвращает дату момента t в формате YYYYMMDD.
func tdYMD(t time.Time) int64 {
	n, _ := strconv.ParseInt(t.Format("20060102"), 10, 64)
	return n
}

// tdDepositOp - операция тестового вклада: вид, момент, ключ примечания, сумма в целых единицах валюты договора, счет
// (путь слагов; nil - счет по умолчанию из параметров вклада) и признак проведения.
type tdDepositOp struct {
	op                       ledger.ContractOperationID
	month, day, hour, minute int
	noteKey                  string
	units                    int64
	account                  []string
	posted                   bool
}

// noteDepositInterest - ключ примечания начисления процентов по тестовым вкладам.
const noteDepositInterest = "testdata.deposit_interest"

// testDepositOps возвращает операции тестового вклада с капитализацией: два пополнения с расчетного счета и два
// начисления процентов (проведены), затем непроведенное начисление. Дни не позже 28-го.
func testDepositOps() []tdDepositOp {
	return []tdDepositOp{
		{ledger.ContractOpTopup, 1, 10, 10, 0, "testdata.deposit_topup_first", 5000, tdChecking, true},
		{ledger.ContractOpTopup, 2, 10, 10, 0, "testdata.deposit_topup_second", 2000, tdChecking, true},
		{ledger.ContractOpInterest, 2, 28, 9, 0, noteDepositInterest, 41, nil, true},
		{ledger.ContractOpInterest, 3, 28, 9, 0, noteDepositInterest, 49, nil, true},
		{ledger.ContractOpInterest, 3, 27, 9, 0, "testdata.deposit_interest_planned", 49, nil, false},
	}
}

// seedTestDeposits создает тестовые договоры вида «Вклад» с банком bank: вклад с капитализацией (открыт,
// пополнения и начисления процентов, проведенные повышение ставки и прочий платеж - комиссия, правило напоминаний
// «начисление 28-го числа») и вклад без капитализации (черновик,
// правило «каждые 30 дней»). Счет вклада - накопительный, дохода по процентам - «Проценты по вкладам»,
// зачисления - расчетный. Все создается через сервис; любое нарушение или ошибка прерывает создание.
func seedTestDeposits(ctx context.Context, svc *Service, accounts map[string]tdAccount, bank ledger.AnalyticSetID,
	first time.Time, params CreateParams) error {
	deposit, err := testAccountID(accounts, params, tdSavings)
	if err != nil {
		return err
	}
	interest, err := testAccountID(accounts, params, tdDepositInterest)
	if err != nil {
		return err
	}
	payout, err := testAccountID(accounts, params, tdChecking)
	if err != nil {
		return err
	}
	// Начало - за день до открытия (9:00 UTC): местная дата открытия не раньше начала в любом часовом поясе.
	in := ledger.ContractInput{AnalyticSetID: bank, Kind: ledger.ContractKindDeposit, Currency: params.Currency.ID,
		DateStart: tdDate(first, 1, 9), DateEnd: tdYMD(first.AddDate(1, 0, 0)),
		Deposit: &ledger.ContractDepositInput{Rate: 1050, Capitalization: true, DepositAccountID: deposit,
			InterestAccountID: interest, PayoutAccountID: payout}}
	in.Note = i18n.T(params.Language, "testdata.contract_deposit_cap")
	capital, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test deposit with capitalization", vs, err)
	}
	if _, vs, err = svc.ReplaceContractRemindRules(ctx, capital.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpInterest, Period: ledger.RemindMonth, DayNo: 28}}); err != nil || len(vs) > 0 {
		return seedFailure("seed test remind rules of the deposit", vs, err)
	}
	if err = seedTestDepositOps(ctx, svc, accounts, capital.ID, tdMoment(first, 1, 10, 9, 0), testDepositOps(), first,
		params); err != nil {
		return err
	}
	if err = seedTestDepositExtras(ctx, svc, accounts, capital, first, params); err != nil {
		return err
	}
	if err = seedTestShortDeposit(ctx, svc, accounts, in, first, params); err != nil {
		return err
	}
	// Вклад без капитализации: черновик, проценты зачисляются на расчетный счет.
	in.DateStart = tdDate(first, 3, 1)
	in.Note = i18n.T(params.Language, "testdata.contract_deposit_plain")
	in.Deposit = &ledger.ContractDepositInput{Rate: 800, DepositAccountID: deposit, InterestAccountID: interest, PayoutAccountID: payout}
	plain, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test deposit without capitalization", vs, err)
	}
	if _, vs, err = svc.ReplaceContractRemindRules(ctx, plain.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpInterest, Period: ledger.RemindDays, DayNo: 30}}); err != nil || len(vs) > 0 {
		return seedFailure("seed test remind rules of the plain deposit", vs, err)
	}
	return nil
}

// seedTestDepositOps открывает тестовый вклад id в момент openAt (операция «Открыть» проводится) и создает его операции
// ops.
func seedTestDepositOps(ctx context.Context, svc *Service, accounts map[string]tdAccount, id ledger.ContractID,
	openAt time.Time, ops []tdDepositOp, first time.Time, params CreateParams) error {
	opening, vs, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: id,
		Operation: ledger.ContractOpOpen, DateTime: FormatDateTime(openAt),
		Note: i18n.T(params.Language, "testdata.deposit_open_note")})
	if err != nil || len(vs) > 0 {
		return seedFailure("create opening of the test deposit", vs, err)
	}
	if _, vs, err = svc.PostContractBatch(ctx, opening.ID); err != nil || len(vs) > 0 {
		return seedFailure("post opening of the test deposit", vs, err)
	}
	for _, o := range ops {
		op := ledger.ContractDepositOperationInput{ContractID: id, Operation: o.op,
			DateTime: FormatDateTime(tdMoment(first, o.month, o.day, o.hour, o.minute)),
			Note:     i18n.T(params.Language, o.noteKey), Amount: ledger.Amount(o.units * int64(params.Currency.Denom))}
		if o.account != nil {
			if op.AccountID, err = testAccountID(accounts, params, o.account); err != nil {
				return err
			}
		}
		saved, dvs, cerr := svc.CreateDepositOperation(ctx, op)
		if cerr != nil || len(dvs) > 0 {
			return seedFailure("seed test deposit operation "+o.noteKey, dvs, cerr)
		}
		if !o.posted {
			continue
		}
		if _, dvs, cerr = svc.PostContractBatch(ctx, saved.ID); cerr != nil || len(dvs) > 0 {
			return seedFailure("post test deposit operation "+o.noteKey, dvs, cerr)
		}
	}
	return nil
}

// testShortDepositOps возвращает операции краткосрочного тестового вклада (все проведены): пополнение с расчетного
// счета, начисление процентов (капитализация), частичное снятие и снятие остатка на счет зачисления.
func testShortDepositOps() []tdDepositOp {
	return []tdDepositOp{
		{ledger.ContractOpTopup, 2, 2, 10, 30, "testdata.deposit_short_topup", 1000, tdChecking, true},
		{ledger.ContractOpInterest, 3, 2, 9, 5, noteDepositInterest, 8, nil, true},
		{ledger.ContractOpWithdraw, 3, 5, 11, 0, "testdata.deposit_withdraw_part", 500, nil, true},
		{ledger.ContractOpWithdraw, 3, 12, 11, 0, "testdata.deposit_withdraw_rest", 508, nil, true},
	}
}

// seedTestShortDeposit создает краткосрочный тестовый вклад по условиям base (вклад с капитализацией) с началом
// 1-го числа позапрошлого месяца: открыт 2-го, операции testShortDepositOps снимают весь остаток, после чего проводится
// закрытие договора (12-го числа прошлого месяца).
func seedTestShortDeposit(ctx context.Context, svc *Service, accounts map[string]tdAccount, base ledger.ContractInput,
	first time.Time, params CreateParams) error {
	in := base
	in.DateStart, in.Note = tdDate(first, 2, 1), i18n.T(params.Language, "testdata.contract_deposit_short")
	c, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test short deposit", vs, err)
	}
	if err = seedTestDepositOps(ctx, svc, accounts, c.ID, tdMoment(first, 2, 2, 9, 0), testShortDepositOps(), first,
		params); err != nil {
		return err
	}
	closing, vs, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpClose, DateTime: FormatDateTime(tdMoment(first, 3, 12, 11, 30)),
		Note: i18n.T(params.Language, "testdata.deposit_close_note")})
	if err != nil || len(vs) > 0 {
		return seedFailure("create closing of the test short deposit", vs, err)
	}
	if _, vs, err = svc.PostContractBatch(ctx, closing.ID); err != nil || len(vs) > 0 {
		return seedFailure("post closing of the test short deposit", vs, err)
	}
	return nil
}

// seedTestDepositExtras проводит по открытому тестовому вкладу c повышение ставки (10,50 % -> 11,00 %, остальные
// условия прежние) и прочий платеж - комиссию банка со счета зачисления на счет налогов и взносов.
func seedTestDepositExtras(ctx context.Context, svc *Service, accounts map[string]tdAccount, c ledger.Contract, first time.Time,
	params CreateParams) error {
	terms := c.Terms().Input()
	terms.Deposit.Rate = 1100
	if err := seedTestAmend(ctx, svc, ledger.ContractAmendInput{ContractID: c.ID, DateTime: FormatDateTime(tdMoment(first, 2, 15, 12, 0)),
		Note: i18n.T(params.Language, "testdata.deposit_amend_rate"), Terms: terms}); err != nil {
		return err
	}
	expense, err := testAccountID(accounts, params, tdTaxes)
	if err != nil {
		return err
	}
	payment, vs, err := svc.CreateOtherPayment(ctx, ledger.ContractOtherPaymentInput{ContractID: c.ID,
		DateTime: FormatDateTime(tdMoment(first, 2, 20, 12, 0)), Note: i18n.T(params.Language, "testdata.deposit_other_payment"),
		ExpenseAccountID: expense, Amount: ledger.Amount(3 * int64(params.Currency.Denom))})
	if err != nil || len(vs) > 0 {
		return seedFailure("create test deposit other payment", vs, err)
	}
	if _, vs, err = svc.PostContractBatch(ctx, payment.ID); err != nil || len(vs) > 0 {
		return seedFailure("post test deposit other payment", vs, err)
	}
	return nil
}

// seedTestLoans создает тестовые договоры вида «Кредит» с банком bank: аннуитетный кредит (открыт 16-го числа
// первого месяца, получение кредита на расчетный счет, правило «15-е число месяца», два платежа - черновики из расчета
// платежей, затем проведены, проведенный прочий платеж - пени), кредит равными долями (черновик) и кредитную карту
// (seedTestCreditCard). Счет кредита - «Кредит банка», процентов - «Проценты и пени по кредитам», оплаты - расчетный.
// Все создается через сервис; любое нарушение или ошибка прерывает создание.
func seedTestLoans(ctx context.Context, svc *Service, accounts map[string]tdAccount, bank ledger.AnalyticSetID,
	first time.Time, params CreateParams) error {
	ids := make([]ledger.AccountID, 3)
	for i, path := range [][]string{tdBankLoan, tdLoanInterest, tdChecking} {
		var err error
		if ids[i], err = testAccountID(accounts, params, path); err != nil {
			return err
		}
	}
	denom := ledger.Amount(params.Currency.Denom)
	in := ledger.ContractInput{AnalyticSetID: bank, Kind: ledger.ContractKindLoan, Currency: params.Currency.ID,
		DateStart: tdDate(first, 1, 15), DateEnd: tdYMD(first.AddDate(1, 0, 0)), Note: i18n.T(params.Language, "testdata.contract_loan_annuity"),
		Loan: &ledger.ContractLoanInput{Rate: 1290, Amount: 12000 * denom, PaymentsCount: 12, RepaymentKind: ledger.RepaymentAnnuity,
			LoanAccountID: ids[0], InterestAccountID: ids[1], PaymentAccountID: ids[2]}}
	annuity, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test annuity loan", vs, err)
	}
	if _, vs, err = svc.ReplaceContractRemindRules(ctx, annuity.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 15}}); err != nil || len(vs) > 0 {
		return seedFailure("seed test payment rule of the loan", vs, err)
	}
	if err = seedTestLoanOps(ctx, svc, annuity.ID, ids[1], first, params); err != nil {
		return err
	}
	// Кредит равными долями: черновик с правилом «каждые 30 дней».
	in.DateStart, in.Note = tdDate(first, 3, 1), i18n.T(params.Language, "testdata.contract_loan_equal")
	in.Loan.Rate, in.Loan.Amount, in.Loan.PaymentsCount, in.Loan.RepaymentKind = 990, 6000*denom, 6, ledger.RepaymentEqual
	equal, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test equal-installment loan", vs, err)
	}
	if _, vs, err = svc.ReplaceContractRemindRules(ctx, equal.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindDays, DayNo: 30}}); err != nil || len(vs) > 0 {
		return seedFailure("seed test payment rule of the equal loan", vs, err)
	}
	return seedTestCreditCard(ctx, svc, accounts, bank, ids[1], ids[2], first, params)
}

// seedTestCreditCard создает тестовую кредитную карту - возобновляемую линию с банком bank: лимит 1 500, ставка
// 24,90 %, правило «25-е число месяца», выделенный счет кредита «Кредитная карта» (долг - его остаток: начальный долг и
// покупки по карте из тестовых операций главной книги), счета процентов interest и оплаты payment. Карта открыта,
// проведен один платеж с расчетного счета.
func seedTestCreditCard(ctx context.Context, svc *Service, accounts map[string]tdAccount, bank ledger.AnalyticSetID,
	interest, payment ledger.AccountID, first time.Time, params CreateParams) error {
	card, err := testAccountID(accounts, params, tdCreditCard)
	if err != nil {
		return err
	}
	denom := ledger.Amount(params.Currency.Denom)
	in := ledger.ContractInput{AnalyticSetID: bank, Kind: ledger.ContractKindLoan, Currency: params.Currency.ID,
		DateStart: tdDate(first, 1, 1), DateEnd: tdYMD(first.AddDate(2, 0, 0)), Note: i18n.T(params.Language, "testdata.contract_loan_card"),
		Loan: &ledger.ContractLoanInput{Revolving: true, Rate: 2490, Amount: 1500 * denom, PaymentsCount: 12,
			RepaymentKind: ledger.RepaymentEqual, LoanAccountID: card, InterestAccountID: interest, PaymentAccountID: payment}}
	c, vs, err := svc.CreateContract(ctx, in, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test credit card", vs, err)
	}
	if _, vs, err = svc.ReplaceContractRemindRules(ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayment, Period: ledger.RemindMonth, DayNo: 25}}); err != nil || len(vs) > 0 {
		return seedFailure("seed test payment rule of the credit card", vs, err)
	}
	post := func(what string, b ledger.ContractBatch, vs []ledger.Violation, err error) error {
		if err != nil || len(vs) > 0 {
			return seedFailure("create "+what, vs, err)
		}
		if _, vs, err = svc.PostContractBatch(ctx, b.ID); err != nil || len(vs) > 0 {
			return seedFailure("post "+what, vs, err)
		}
		return nil
	}
	opening, vs, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: c.ID, Operation: ledger.ContractOpOpen,
		DateTime: FormatDateTime(tdMoment(first, 1, 2, 9, 0)), Note: i18n.T(params.Language, "testdata.loan_open_note")})
	if err = post("opening of the test credit card", opening, vs, err); err != nil {
		return err
	}
	pay, vs, err := svc.CreateLoanPayment(ctx, ledger.ContractLoanPaymentInput{ContractID: c.ID,
		DateTime: FormatDateTime(tdMoment(first, 3, 18, 12, 0)), Note: i18n.T(params.Language, "testdata.loan_card_payment"),
		Body: 200 * denom, Interest: 15 * denom})
	return post("payment of the test credit card", pay, vs, err)
}

// seedTestLoanOps открывает тестовый кредит id и проводит получение кредита, два расчетных платежа (15-го числа второго
// и третьего месяцев) и прочий платеж - пени на счет процентов interest.
func seedTestLoanOps(ctx context.Context, svc *Service, id ledger.ContractID, interest ledger.AccountID, first time.Time,
	params CreateParams) error {
	post := func(what string, b ledger.ContractBatch, vs []ledger.Violation, err error) error {
		if err != nil || len(vs) > 0 {
			return seedFailure("create "+what, vs, err)
		}
		if _, vs, err = svc.PostContractBatch(ctx, b.ID); err != nil || len(vs) > 0 {
			return seedFailure("post "+what, vs, err)
		}
		return nil
	}
	opening, vs, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: id, Operation: ledger.ContractOpOpen,
		DateTime: FormatDateTime(tdMoment(first, 1, 16, 9, 0)), Note: i18n.T(params.Language, "testdata.loan_open_note")})
	if err = post("opening of the test loan", opening, vs, err); err != nil {
		return err
	}
	denom := ledger.Amount(params.Currency.Denom)
	drawdown, vs, err := svc.CreateLoanDrawdown(ctx, ledger.ContractLoanDrawdownInput{ContractID: id,
		DateTime: FormatDateTime(tdMoment(first, 1, 16, 10, 0)), Note: i18n.T(params.Language, "testdata.loan_drawdown"),
		Amount: 12000 * denom})
	if err = post("drawdown of the test loan", drawdown, vs, err); err != nil {
		return err
	}
	calc, vs, err := svc.CreateLoanPayments(ctx, ledger.LoanPaymentsInput{ContractID: id, Periods: 2, IncludeDrafts: true,
		TimeOfDay: 120000})
	if err != nil || len(vs) > 0 || len(calc.Created) != 2 {
		return seedFailure("calculate payments of the test loan", vs, err)
	}
	for _, p := range calc.Created {
		b, gerr := svc.GetContractBatch(ctx, p)
		if gerr != nil {
			return gerr
		}
		b, vs, err = svc.UpdateLoanPayment(ctx, p, ledger.ContractLoanPaymentInput{DateTime: b.DateTime,
			Note: i18n.T(params.Language, "testdata.loan_payment"), AccountID: b.Account.ID, Body: b.Body, Interest: b.Interest})
		if err = post("payment of the test loan", b, vs, err); err != nil {
			return err
		}
	}
	penalty, vs, err := svc.CreateOtherPayment(ctx, ledger.ContractOtherPaymentInput{ContractID: id,
		DateTime: FormatDateTime(tdMoment(first, 3, 20, 12, 0)), Note: i18n.T(params.Language, "testdata.loan_penalty"),
		ExpenseAccountID: interest, Amount: 5 * denom})
	return post("penalty of the test loan", penalty, vs, err)
}
