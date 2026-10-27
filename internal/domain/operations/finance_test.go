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
		if d.Lines[i].AccountID != w.acc || d.Lines[i].Qty != w.qty {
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
