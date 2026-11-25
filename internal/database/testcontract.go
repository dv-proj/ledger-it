package database

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Счет налогов и взносов тестового плана (удержания с зарплаты), контрагент-работодатель, налоговая служба и профсоюз.
var (
	tdTaxes    = []string{slugExpenses, "taxes"}
	tdEmployer = ledger.CounterpartyFullCode(ledger.TestCounterpartyEmployer)
	tdTaxCP    = ledger.CounterpartyFullCode(ledger.TestCounterpartyTax)
	tdUnionCP  = ledger.CounterpartyFullCode(ledger.TestCounterpartyUnion)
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
// полный код контрагента по умолчанию (пусто - не задан: в строку идет контрагент договора).
type tdSalaryKind struct {
	nameKey      string
	account      []string
	direction    ledger.SalaryDirection
	counterparty string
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
	counterparties map[string]ledger.CounterpartyID, first time.Time, params CreateParams) error {
	salary, err := seedTestSalaryKinds(ctx, svc, accounts, counterparties, params)
	if err != nil {
		return err
	}
	payout, err := testAccountID(accounts, params, tdChecking)
	if err != nil {
		return err
	}
	open, err := seedTestWorkContracts(ctx, svc, counterparties[tdEmployer], first, params)
	if err != nil {
		return err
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
	return nil
}

// seedTestSalaryKinds создает тестовый справочник «Начисления и удержания по зарплате»; возвращает id по ключу названия.
func seedTestSalaryKinds(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	counterparties map[string]ledger.CounterpartyID, params CreateParams) (map[string]ledger.SalaryAccountID, error) {
	salary := map[string]ledger.SalaryAccountID{}
	for _, k := range testSalaryKinds() {
		acc, err := testAccountID(accounts, params, k.account)
		if err != nil {
			return nil, err
		}
		var cp ledger.CounterpartyID
		if k.counterparty != "" {
			if cp = counterparties[k.counterparty]; cp == 0 {
				return nil, fmt.Errorf("seed test data: counterparty %q not found", k.counterparty)
			}
		}
		created, vs, cerr := svc.CreateSalaryAccount(ctx, ledger.SalaryAccountInput{Name: i18n.T(params.Language, k.nameKey),
			AccountID: acc, Direction: k.direction, CounterpartyID: cp})
		if cerr != nil || len(vs) > 0 {
			return nil, seedFailure("seed test salary account "+k.nameKey, vs, cerr)
		}
		salary[k.nameKey] = created.ID
	}
	return salary, nil
}

// seedTestWorkContracts создает договор-черновик и открытый договор с работодателем employer; возвращает id открытого.
func seedTestWorkContracts(ctx context.Context, svc *Service, employer ledger.CounterpartyID, first time.Time,
	params CreateParams) (ledger.ContractID, error) {
	date := func(month, day int) int64 {
		n, _ := strconv.ParseInt(tdMoment(first, month, day, 0, 0).Format("20060102"), 10, 64)
		return n
	}
	in := ledger.ContractInput{CounterpartyID: employer, Kind: ledger.ContractKindWork, Currency: params.Currency.ID}
	// Договор-черновик: не открыт, операций нет.
	in.DateStart, in.Note = date(3, 20), i18n.T(params.Language, "testdata.contract_draft")
	if _, vs, err := svc.CreateContract(ctx, in); err != nil || len(vs) > 0 {
		return 0, seedFailure("seed test draft contract", vs, err)
	}
	in.DateStart, in.DateEnd, in.Note = date(3, 1), date(3, 28), i18n.T(params.Language, "testdata.contract_open")
	open, vs, err := svc.CreateContract(ctx, in)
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
	return open.ID, nil
}
