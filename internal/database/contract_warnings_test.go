package database

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Предупреждения сохранения договора: без подтверждения ничего не сохраняется, с подтверждением договор сохраняется
// (окончание раньше начала, счет процентов совпадает со счетом кредита); запрещающие нарушения (в том числе счет в
// другой валюте и виртуальный счет - их не хранит БД) не сохраняются и с подтверждением.
func TestContractWarningsSave(t *testing.T) {
	env := newLoanEnv(t)
	env.ensureEUR()
	eur := env.postableOK(ledger.AccountInput{Code: "EURPAY", Name: "EURPAY", Currency: "EUR", Kind: ledger.KindAssets}).ID
	in := env.loanIn(ledger.RepaymentEqual)
	in.Loan.InterestAccountID = env.loan
	in.DateStart, in.DateEnd = 20261231, 20260101
	want := []string{"date_end=" + ledger.KeyContractDatesOrder, "loan.interest_account_id=" + ledger.KeyContractAccountSameAsLoan}
	before := env.contractDump()
	c, vs, err := env.svc.CreateContract(env.ctx, in, false)
	if err != nil || c.ID != 0 {
		t.Fatalf("unconfirmed: %+v, err = %v", c, err)
	}
	wantKeys(t, "unconfirmed", vs, want...)
	if env.contractDump() != before {
		t.Error("unconfirmed warnings changed the database")
	}
	// Запрещающие нарушения вместе с предупреждениями: не сохраняются и с подтверждением.
	for name, acc := range map[string]ledger.AccountID{"currency": eur, "virtual": ledger.AccountID(env.virtualAccount())} {
		bad := in
		badLoan := *in.Loan
		badLoan.PaymentAccountID = acc
		bad.Loan = &badLoan
		key := map[string]string{"currency": ledger.KeyContractAccountCurrency, "virtual": ledger.KeyContractAccountInvalid}[name]
		if c, vs, err = env.svc.CreateContract(env.ctx, bad, true); err != nil || c.ID != 0 {
			t.Fatalf("%s with confirmation: %+v, violations = %v, err = %v", name, c, keysOf(vs), err)
		}
		if blocking, _ := ledger.SplitContractViolations(vs); len(blocking) != 1 || blocking[0].Field != ledger.FieldContractLoanPaymentAccount ||
			blocking[0].Key != key {
			t.Errorf("%s: blocking = %v", name, keysOf(blocking))
		}
	}
	if env.contractDump() != before {
		t.Error("blocking violations changed the database")
	}
	// Подтверждено: договор хранит обратный порядок дат и счет процентов, совпадающий со счетом кредита.
	c, vs, err = env.svc.CreateContract(env.ctx, in, true)
	if err != nil || c.ID == 0 || c.Loan.InterestAccount.ID != env.loan || c.DateEnd != 20260101 {
		t.Fatalf("confirmed: %+v, err = %v", c, err)
	}
	wantKeys(t, "confirmed", vs, want...)
	// Изменение: те же правила.
	in.Note = "changed"
	if got, vs, err := env.svc.UpdateContract(env.ctx, c.ID, in, false); err != nil || got.ID != 0 || len(vs) != 2 {
		t.Errorf("unconfirmed update: %+v, violations = %v, err = %v", got, keysOf(vs), err)
	}
	// Даты в порядке (иначе операция открытия вне срока договора), счет процентов по-прежнему совпадает со счетом кредита.
	in.DateStart, in.DateEnd = 20260101, 20261231
	if got, _, err := env.svc.UpdateContract(env.ctx, c.ID, in, true); err != nil || got.Note != "changed" {
		t.Errorf("confirmed update: %+v, err = %v", got, err)
	}
	// Открытие несогласованного договора не проводится; поля - как в диалоге договора.
	env.paymentRule(c, 20)
	open := env.newOp(c, ledger.ContractOpOpen)
	if _, vs, err = env.svc.PostContractBatch(env.ctx, open.ID); err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "open", vs, want[1:]...)
	if got := env.contract(c.ID); got.State.ID != ledger.ContractDraft {
		t.Errorf("state = %s", got.State.ID)
	}
	// Исправленный договор открывается.
	if _, vs, err = env.svc.UpdateContract(env.ctx, c.ID, env.loanIn(ledger.RepaymentEqual), false); err != nil || len(vs) > 0 {
		t.Fatalf("fix: violations = %v, err = %v", keysOf(vs), err)
	}
	if b, vs, err := env.svc.PostContractBatch(env.ctx, open.ID); err != nil || len(vs) > 0 || !b.Posted {
		t.Errorf("open fixed: violations = %v, err = %v", keysOf(vs), err)
	}
}

// Проведение изменения условий проверяет договор с новыми условиями всеми правилами сохранения: счет кредита (не
// меняется изменением условий) не из раздела «Обязательства» запрещает проведение.
func TestContractAmendPostFullCheck(t *testing.T) {
	env := newLoanEnv(t)
	c := env.openLoan(env.loanIn(ledger.RepaymentEqual))
	terms := env.contract(c.ID).Terms().Input()
	newLoan := *terms.Loan
	newLoan.Rate = 1500
	terms.Loan = &newLoan
	amend := env.newAmend(c, 20260301100000, terms)
	if err := env.exec(`UPDATE contract_loan SET loan_account_id = ? WHERE contract_id = ?`, int64(env.sal), int64(c.ID)); err != nil {
		t.Fatal(err)
	}
	_, vs, err := env.svc.PostContractBatch(env.ctx, amend.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys(t, "amend", vs, "loan.loan_account_id="+ledger.KeyContractLoanAccountKind)
}
