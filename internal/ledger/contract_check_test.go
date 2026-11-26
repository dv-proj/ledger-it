package ledger

import (
	"reflect"
	"testing"
)

// Классификация нарушений сохранения договора: согласованность значений - предупреждения, остальное - запрещающие.
func TestSplitContractViolations(t *testing.T) {
	warnings := []Violation{ContractLoanAccountKindInvalid(2),
		ContractAccountSameAsLoan(FieldContractLoanPaymentAccount, 3), ContractLoanAccountNotDedicated(FieldContractLoanAccount, 4, 5),
		ContractDatesOrder()}
	blocking := []Violation{ContractCounterpartyRequired(), ContractKindUnknown("x"), ContractCurrencyRequired(),
		ContractAccountCurrencyMismatch(FieldContractDepositAccount, "EUR", "USD"), ContractAccountInvalid(FieldContractPayoutAccount, 1),
		ContractAccountUnknown(FieldContractWorkIncomeAccount, 9), ContractDepositAccountUnknown(FieldContractDepositAccount, 9),
		ContractDateInvalid(FieldContractDateStart, 1), ContractHasOperations(FieldContractKind, 1), ContractTermsLocked(FieldContractDateEnd, 1)}
	blocking = append(blocking, ContractLoanInputViolations(ContractInput{Kind: ContractKindLoan, Loan: &ContractLoanInput{Rate: -1}})...)
	var all []Violation
	for i := range max(len(warnings), len(blocking)) {
		if i < len(blocking) {
			all = append(all, blocking[i])
		}
		if i < len(warnings) {
			all = append(all, warnings[i])
		}
	}
	gotBlocking, gotWarnings := SplitContractViolations(all)
	if !reflect.DeepEqual(gotBlocking, blocking) || !reflect.DeepEqual(gotWarnings, warnings) {
		t.Errorf("blocking = %+v\nwarnings = %+v", gotBlocking, gotWarnings)
	}
	if got := UniqueViolations(append(append([]Violation{}, warnings...), warnings[0], ContractDatesOrder())); !reflect.DeepEqual(got, warnings) {
		t.Errorf("unique = %+v", got)
	}
}

// Значения ввода из договора и новые условия: изменение условий не трогает счет вклада, счет и вид кредита.
func TestContractInputWithTerms(t *testing.T) {
	acc := func(id AccountID) InventAccount { return InventAccount{AccountRef: AccountRef{ID: id}} }
	c := Contract{Counterparty: CounterpartyRef{ID: 1}, Kind: ContractKind{ID: ContractKindLoan}, Currency: Currency{ID: "USD"},
		DateStart: 20260101, DateEnd: 20261231, Note: "n",
		Loan: &ContractLoan{Revolving: true, Rate: 100, Amount: 5000, PaymentsCount: 12, RepaymentKind: RepaymentEqual,
			LoanAccount: acc(1), InterestAccount: acc(2), PaymentAccount: acc(3)}}
	in := c.Input()
	want := ContractInput{CounterpartyID: 1, Kind: ContractKindLoan, Currency: "USD", DateStart: 20260101, DateEnd: 20261231, Note: "n",
		Loan: &ContractLoanInput{Revolving: true, Rate: 100, Amount: 5000, PaymentsCount: 12, RepaymentKind: RepaymentEqual,
			LoanAccountID: 1, InterestAccountID: 2, PaymentAccountID: 3}}
	if !reflect.DeepEqual(in, want) {
		t.Fatalf("input = %+v", in)
	}
	got := in.WithTerms(ContractTermsInput{DateEnd: 20271231, Loan: &ContractLoanTermsInput{Rate: 200, Amount: 6000, PaymentsCount: 6,
		RepaymentKind: RepaymentAnnuity, InterestAccountID: 4, PaymentAccountID: 5}})
	want.DateEnd = 20271231
	want.Loan = &ContractLoanInput{Revolving: true, Rate: 200, Amount: 6000, PaymentsCount: 6, RepaymentKind: RepaymentAnnuity,
		LoanAccountID: 1, InterestAccountID: 4, PaymentAccountID: 5}
	if !reflect.DeepEqual(got, want) || in.Loan.Rate != 100 {
		t.Errorf("with terms = %+v, source = %+v", got, in.Loan)
	}
}
