package ledger

import "testing"

// Новые условия дополняются текущими значениями вида договора; сравнение условий - по id счетов.
func TestContractTermsCompletedAndSame(t *testing.T) {
	acc := func(id AccountID) InventAccount { return InventAccount{AccountRef: AccountRef{ID: id, FullCode: "X"}} }
	dep := Contract{Kind: ContractKind{ID: ContractKindDeposit}, DateEnd: 20261231,
		Deposit: &ContractDeposit{Rate: 1050, DepositAccount: acc(1), InterestAccount: acc(2), PayoutAccount: acc(3)}}
	in := ContractTermsInput{DateEnd: 20270101, Work: &ContractWorkInput{Salary: 5}}.Completed(dep)
	if in.Work != nil || in.Deposit == nil || *in.Deposit != (ContractDepositTermsInput{Rate: 1050, InterestAccountID: 2, PayoutAccountID: 3}) {
		t.Errorf("completed deposit terms = %+v / %+v", in.Deposit, in.Work)
	}
	if !dep.Terms().Same(ContractTerms{DateEnd: 20261231, Deposit: &ContractDepositTerms{Rate: 1050, InterestAccount: acc(2),
		PayoutAccount: InventAccount{AccountRef: AccountRef{ID: 3}}}}) {
		t.Error("terms with the same account ids must be the same")
	}
	if dep.Terms().Same(ContractTerms{DateEnd: 20261231}) {
		t.Error("terms without the deposit block must differ")
	}
	work := Contract{Kind: ContractKind{ID: ContractKindWork}, Work: &ContractWork{Salary: 7, IncomeAccount: acc(9)}}
	if in = (ContractTermsInput{}).Completed(work); in.Work == nil || *in.Work != (ContractWorkInput{Salary: 7, IncomeAccountID: 9}) {
		t.Errorf("completed work terms = %+v", in.Work)
	}
	if got := PayoutLineDefaultAccount(work, SalaryAccrual, 4); got != 9 {
		t.Errorf("accrual default = %d, want the income account 9", got)
	}
	if got := PayoutLineDefaultAccount(work, SalaryDeduction, 4); got != 4 {
		t.Errorf("deduction default = %d, want the salary account 4", got)
	}
	if got := PayoutLineDefaultAccount(Contract{}, SalaryAccrual, 4); got != 4 {
		t.Errorf("default without work terms = %d, want 4", got)
	}
	if vs := LockedRemindRulesViolations(Contract{State: ContractState{ID: ContractOpen}, Kind: ContractKind{ID: ContractKindDeposit}},
		[]ContractRemindRuleInput{{Operation: ContractOpInterest, Period: RemindMonth, DayNo: 1}}); len(vs) != 0 {
		t.Errorf("remind rules of an open deposit are free: %+v", vs)
	}
}
