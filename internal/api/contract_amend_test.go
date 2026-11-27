package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Реквизиты трудового договора: из запроса и в ответе.
func TestWorkContractConversion(t *testing.T) {
	env := newContractEnv(t)
	stored := storedContract()
	stored.Work = &ledger.ContractWork{Salary: 300000,
		IncomeAccount: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 7, FullCode: "4~1", Name: "Salary"}, Currency: usd}}
	want := wantContractInput
	want.Work = &ledger.ContractWorkInput{Salary: 300000, IncomeAccountID: 7}
	env.contract.CreateContractMock.Expect(minimock.AnyContext, want, nil, false).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":{"counterparty_id":2,"kind_id":"work","currency_id":"USD",`+
		`"date_start":20260101,"date_end":20261231,"note":"staff","work":{"salary":300000,"income_account_id":7}}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"work":{"salary":"300000","income_account":{"id":"7"`) {
		t.Errorf("create: %s, %+v", resp.Result, resp.Error)
	}
}

// Изменение условий: новые значения из запроса, новые и прежние - в ответе.
func TestContractAmendMethods(t *testing.T) {
	env := newContractEnv(t)
	acc := func(id ledger.AccountID) ledger.InventAccount {
		return ledger.InventAccount{AccountRef: ledger.AccountRef{ID: id, FullCode: "A", Name: "A"}, Currency: usd}
	}
	stored := ledger.ContractBatch{ID: 31, ContractID: 5, Kind: ledger.ContractKindDeposit, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpAmend, Label: "Terms amendment"}, DateTime: 20260315000000, Posted: true,
		Amend: &ledger.ContractAmend{
			New: ledger.ContractTerms{DateEnd: 20270101, Deposit: &ledger.ContractDepositTerms{Rate: 1100, InterestAccount: acc(12), PayoutAccount: acc(13)}},
			Old: &ledger.ContractTerms{DateEnd: 20261231, Deposit: &ledger.ContractDepositTerms{Rate: 1050, InterestAccount: acc(12), PayoutAccount: acc(13)}}}}
	in := ledger.ContractAmendInput{ContractID: 5, DateTime: 20260315000000, Note: "n", Terms: ledger.ContractTermsInput{DateEnd: 20270101,
		Deposit: &ledger.ContractDepositTermsInput{Rate: 1100, Capitalization: true, InterestAccountID: 12, PayoutAccountID: 13},
		Work:    &ledger.ContractWorkInput{Salary: 5}}}
	env.contract.CreateContractAmendMock.Expect(minimock.AnyContext, in).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateContractAmendMethod, `{"contract_id":5,"amend":{"date_time":20260315000000,"note":"n",`+
		`"terms":{"date_end":20270101,"deposit":{"rate":1100,"capitalization":true,"interest_account_id":12,"payout_account_id":13},`+
		`"work":{"salary":5}}}}`)
	for _, part := range []string{`"new_terms":{"date_end":"20270101","deposit":{"rate":"1100"`, `"old_terms":{"date_end":"20261231"`,
		`"rate":"1050"`} {
		if resp.Error != nil || !strings.Contains(string(resp.Result), part) {
			t.Errorf("create: %s has no %s (%+v)", resp.Result, part, resp.Error)
		}
	}
	in.ContractID, in.Terms = 0, ledger.ContractTermsInput{}
	env.contract.UpdateContractAmendMock.Expect(minimock.AnyContext, 31, in).
		Return(ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotAmend(31)}, nil)
	resp = env.call(ledgerpb.ContractServiceUpdateContractAmendMethod, `{"id":31,"amend":{"date_time":20260315000000,"note":"n"}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), ledger.KeyContractNotAmend) {
		t.Errorf("update: %s, %+v", resp.Result, resp.Error)
	}
	for _, method := range []string{ledgerpb.ContractServiceCreateContractAmendMethod, ledgerpb.ContractServiceUpdateContractAmendMethod,
		ledgerpb.ContractServiceCreateOtherPaymentMethod, ledgerpb.ContractServiceUpdateOtherPaymentMethod} {
		if resp = env.call(method, `{"id":31}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s without values: %+v", method, resp.Error)
		}
	}
}

// Прочий платеж: значения из запроса, счет расхода и сумма в ответе.
func TestOtherPaymentMethods(t *testing.T) {
	env := newContractEnv(t)
	pay := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd}
	exp := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 9, FullCode: "5~9", Name: "Fees"}, Currency: usd}
	stored := ledger.ContractBatch{ID: 32, ContractID: 5, Kind: ledger.ContractKindDeposit, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpOtherPayment, Label: "Other payment"}, DateTime: 20260315000000,
		Account: pay, ExpenseAccount: exp, Amount: 300, Lines: []ledger.ContractLine{{ID: 1, Account: exp, Amount: 300}, {ID: 2, Account: pay, Amount: -300}}}
	in := ledger.ContractOtherPaymentInput{ContractID: 5, DateTime: 20260315000000, Note: "fee", ExpenseAccountID: 9, AccountID: 4, Amount: 300}
	env.contract.CreateOtherPaymentMock.Expect(minimock.AnyContext, in).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateOtherPaymentMethod, `{"contract_id":5,"other_payment":{"date_time":20260315000000,`+
		`"note":"fee","expense_account_id":9,"account_id":4,"amount":300}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"expense_account":{"id":"9"`) ||
		!strings.Contains(string(resp.Result), `"amount":"300"`) {
		t.Errorf("create: %s, %+v", resp.Result, resp.Error)
	}
	in.ContractID = 0
	env.contract.UpdateOtherPaymentMock.Expect(minimock.AnyContext, 32, in).Return(stored, nil, nil)
	resp = env.call(ledgerpb.ContractServiceUpdateOtherPaymentMethod, `{"id":32,"other_payment":{"date_time":20260315000000,`+
		`"note":"fee","expense_account_id":9,"account_id":4,"amount":300}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"operation":{"id":"other_payment"`) {
		t.Errorf("update: %s, %+v", resp.Result, resp.Error)
	}
}
