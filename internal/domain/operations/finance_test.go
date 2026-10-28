package operations_test

import (
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func finEnv() operations.Env {
	return operations.Env{Base: 1, System: func(c shared.SystemAccountCode) (shared.AccountID, error) {
		ids := map[shared.SystemAccountCode]shared.AccountID{shared.SysLoanInterestExpense: 81, shared.SysBankFeeExpense: 82, shared.SysSalaryIncome: 83, shared.SysTaxExpense: 84}
		if id, ok := ids[c]; ok {
			return id, nil
		}
		return 0, shared.NotFound("system account", c)
	}}
}

func TestLoanPaymentLines(t *testing.T) {
	loan := operations.Account{ID: 10, CommodityID: 1, Type: shared.TypeLiability, Role: shared.RoleLoan}
	card := operations.Account{ID: 11, CommodityID: 1, Type: shared.TypeAsset, Role: shared.RoleBank}
	d, err := operations.LoanPayment(finEnv(), operations.LoanPaymentInput{Loan: loan, From: card, Principal: 2_000_000, Interest: 1_500_000})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		acc shared.AccountID
		qty shared.Quantity
	}{{10, 2_000_000}, {81, 1_500_000}, {11, -3_500_000}}
	if len(d.Lines) != len(want) || d.BalanceTo != shared.SysFxGain || d.BalanceToLoss != shared.SysFxLoss {
		t.Fatalf("lines %+v", d)
	}
	for i, w := range want {
		l := d.Lines[i]
		if l.Qty == 0 && l.Value != nil { // строка расхода в базовой валюте задана через value (qty = value в движке)
			l.Qty = shared.Quantity(*l.Value)
		}
		if l.AccountID != w.acc || l.Qty != w.qty {
			t.Fatalf("line %d = %+v", i+1, d.Lines[i])
		}
	}
	_, err = operations.LoanPayment(finEnv(), operations.LoanPaymentInput{Loan: loan, From: card})
	if !errors.Is(err, shared.ErrValidation) {
		t.Fatalf("err %v", err)
	}
	usd := operations.Account{ID: 12, CommodityID: 2, Type: shared.TypeAsset, Role: shared.RoleCash}
	_, err = operations.LoanPayment(finEnv(), operations.LoanPaymentInput{Loan: loan, From: usd, Principal: 1})
	if !errors.Is(err, shared.ErrCommodityMismatch) {
		t.Fatalf("err %v", err)
	}
}

func TestSalaryRequiresEmployerAndValue(t *testing.T) {
	usd := operations.Account{ID: 12, CommodityID: 2, Type: shared.TypeAsset, Role: shared.RoleCash}
	_, err := operations.Salary(finEnv(), operations.SalaryInput{To: usd, Amount: 5})
	if !errors.Is(err, shared.ErrValidation) {
		t.Fatalf("err %v", err)
	}
	h := operations.Header{CounterpartyID: 3}
	if _, err = operations.Salary(finEnv(), operations.SalaryInput{Header: h, To: usd, Amount: 5}); !errors.Is(err, shared.ErrValidation) {
		t.Fatalf("no value: %v", err)
	}
	v := shared.Amount(500)
	d, err := operations.Salary(finEnv(), operations.SalaryInput{Header: h, To: usd, Amount: 5, Value: &v, Tax: 100})
	if err != nil || len(d.Lines) != 3 || *d.Lines[2].Value != -600 {
		t.Fatalf("lines %+v err %v", d.Lines, err)
	}
}

// Доход в иностранной валюте или товаре: qty строки дохода — из суммы в той же commodity (Salary) или переносом (движок).
func TestForeignIncomeLines(t *testing.T) {
	h := operations.Header{CounterpartyID: 3}
	usd := operations.Account{ID: 12, CommodityID: 2, Type: shared.TypeAsset, Role: shared.RoleCash}
	incUSD := operations.Account{ID: 20, CommodityID: 2, Type: shared.TypeIncome, Role: shared.RoleIncome}
	v := shared.Amount(500)
	d, err := operations.Salary(finEnv(), operations.SalaryInput{Header: h, To: usd, Amount: 5, Value: &v, Tax: 100, Income: incUSD})
	if err != nil || len(d.Lines) != 3 || d.Lines[2].AccountID != 20 || d.Lines[2].Qty != -5 || *d.Lines[2].Value != -600 {
		t.Fatalf("salary %+v err %v", d.Lines, err)
	}
	// доход в другой валюте: qty не задаётся, движок отклонит строку (NON_BASE_QTY_REQUIRED)
	incEUR := operations.Account{ID: 21, CommodityID: 3, Type: shared.TypeIncome, Role: shared.RoleIncome}
	d, err = operations.Salary(finEnv(), operations.SalaryInput{Header: h, To: usd, Amount: 5, Value: &v, Income: incEUR})
	if err != nil || d.Lines[1].Qty != 0 {
		t.Fatalf("salary eur %+v err %v", d.Lines, err)
	}
	// Income и DepositInterest: строка дохода — перенос со строки зачисления
	gold := operations.Account{ID: 13, CommodityID: 4, Type: shared.TypeAsset, Role: shared.RoleInvestment}
	incGold := operations.Account{ID: 22, CommodityID: 4, Type: shared.TypeIncome, Role: shared.RoleIncome}
	d, err = operations.Income(finEnv(), operations.IncomeInput{Header: h, To: gold, Income: incGold, Amount: 3})
	if err != nil || len(d.Lines) != 2 || d.Lines[1].AccountID != 22 || d.Lines[1].CarryFromLine != 1 || d.Lines[1].Qty != 0 {
		t.Fatalf("income in kind %+v err %v", d.Lines, err)
	}
	dep := operations.Account{ID: 14, CommodityID: 2, Type: shared.TypeAsset, Role: shared.RoleDeposit}
	d, err = operations.DepositInterest(finEnv(), operations.DepositInterestInput{Header: h, Deposit: dep, Amount: 7, Income: incUSD})
	if err != nil || len(d.Lines) != 2 || d.Lines[0].AccountID != 14 || d.Lines[1].AccountID != 20 || d.Lines[1].CarryFromLine != 1 {
		t.Fatalf("deposit interest %+v err %v", d.Lines, err)
	}
}
