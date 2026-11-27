package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Договор-кредит: реквизиты кредита (возобновляемая линия: доступный остаток) в ответе и из запроса; виды погашения.
func TestLoanContractConversion(t *testing.T) {
	env := newContractEnv(t)
	acc := func(id ledger.AccountID) ledger.InventAccount {
		return ledger.InventAccount{AccountRef: ledger.AccountRef{ID: id, FullCode: "A", Name: "A"}, Currency: usd}
	}
	stored := storedContract()
	stored.Kind = ledger.ContractKind{ID: ledger.ContractKindLoan, Label: "Bank loan"}
	stored.Loan = &ledger.ContractLoan{Rate: 1290, Amount: 1200000, PaymentsCount: 12, RepaymentKind: ledger.RepaymentAnnuity,
		LoanAccount: acc(11), InterestAccount: acc(12), PaymentAccount: acc(13), Revolving: true}
	stored.Balance = 900000
	want := wantContractInput
	want.Kind = ledger.ContractKindLoan
	want.Loan = &ledger.ContractLoanInput{Rate: 1290, Amount: 1200000, PaymentsCount: 12, RepaymentKind: ledger.RepaymentAnnuity,
		LoanAccountID: 11, InterestAccountID: 12, PaymentAccountID: 13, Revolving: true}
	env.contract.CreateContractMock.Expect(minimock.AnyContext, want, nil, false).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":{"counterparty_id":2,"kind_id":"loan","currency_id":"USD",`+
		`"date_start":20260101,"date_end":20261231,"note":"staff","loan":{"rate":1290,"amount":1200000,"payments_count":12,`+
		`"repayment_kind_id":"annuity","loan_account_id":11,"interest_account_id":12,"payment_account_id":13,"revolving":true}}}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	for _, part := range []string{`"loan":{"rate":"1290","amount":"1200000","payments_count":"12","repayment_kind_id":"annuity"`,
		`"loan_account":{"id":"11"`, `"payment_account":{"id":"13"`, `"revolving":true`, `"balance":"900000"`, `"available":"300000"`} {
		if !strings.Contains(string(resp.Result), part) {
			t.Errorf("result %s has no %s", resp.Result, part)
		}
	}
	env.contract.ListContractRepaymentKindsMock.Return([]ledger.ContractRepaymentKind{{ID: ledger.RepaymentEqual, Label: "Equal"}}, nil)
	resp = env.call(ledgerpb.ContractServiceListContractRepaymentKindsMethod, `{}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"kinds":[{"id":"equal","label":"Equal"}]`) {
		t.Errorf("repayment kinds: %s, %+v", resp.Result, resp.Error)
	}
}

func TestLoanOperationMethods(t *testing.T) {
	env := newContractEnv(t)
	acc := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd}
	stored := ledger.ContractBatch{ID: 30, ContractID: 5, Kind: ledger.ContractKindLoan, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpPayment, Label: "Payment"}, DateTime: 20260315000000, Account: acc,
		Amount: 600, Body: 500, Interest: 100}
	payment := ledger.ContractLoanPaymentInput{ContractID: 5, DateTime: 20260315000000, Note: "n", AccountID: 4, Body: 500, Interest: 100}
	env.contract.CreateLoanPaymentMock.Expect(minimock.AnyContext, payment).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateLoanPaymentMethod, `{"contract_id":5,`+
		`"payment":{"date_time":20260315000000,"note":"n","account_id":4,"body":500,"interest":100}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"body":"500","interest":"100"`) {
		t.Errorf("create payment: %s, %+v", resp.Result, resp.Error)
	}
	payment.ContractID = 0
	env.contract.UpdateLoanPaymentMock.Expect(minimock.AnyContext, 30, payment).
		Return(ledger.ContractBatch{}, []ledger.Violation{ledger.ContractNotLoanOperation(ledger.FieldContractID, ledger.ContractOpTopup)}, nil)
	resp = env.call(ledgerpb.ContractServiceUpdateLoanPaymentMethod, `{"id":30,`+
		`"payment":{"date_time":20260315000000,"note":"n","account_id":4,"body":500,"interest":100}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), ledger.KeyContractNotLoanOperation) {
		t.Errorf("update payment: %s, %+v", resp.Result, resp.Error)
	}
	drawdown := ledger.ContractLoanDrawdownInput{ContractID: 5, DateTime: 20260310000000, Amount: 1000}
	env.contract.CreateLoanDrawdownMock.Expect(minimock.AnyContext, drawdown).Return(stored, nil, nil)
	if resp = env.call(ledgerpb.ContractServiceCreateLoanDrawdownMethod, `{"contract_id":5,"drawdown":{"date_time":20260310000000,`+
		`"amount":1000}}`); resp.Error != nil {
		t.Errorf("create drawdown: %+v", resp.Error)
	}
	drawdown.ContractID = 0
	env.contract.UpdateLoanDrawdownMock.Expect(minimock.AnyContext, 30, drawdown).Return(stored, nil, nil)
	if resp = env.call(ledgerpb.ContractServiceUpdateLoanDrawdownMethod, `{"id":30,"drawdown":{"date_time":20260310000000,`+
		`"amount":1000}}`); resp.Error != nil {
		t.Errorf("update drawdown: %+v", resp.Error)
	}
	for _, method := range []string{ledgerpb.ContractServiceCreateLoanDrawdownMethod, ledgerpb.ContractServiceUpdateLoanDrawdownMethod,
		ledgerpb.ContractServiceCreateLoanPaymentMethod, ledgerpb.ContractServiceUpdateLoanPaymentMethod} {
		if resp = env.call(method, `{"id":30}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s without values: %+v", method, resp.Error)
		}
	}
}

// Расчет платежей: include_drafts по умолчанию true, строки и пропуски в ответе, нарушения без расчета.
func TestLoanPaymentsMethods(t *testing.T) {
	env := newContractEnv(t)
	res := ledger.LoanSchedule{StartDate: 20260110, Debt: 300000, Remaining: 3, Computed: 100000, Value: 100000,
		Rows:    []ledger.LoanScheduleRow{{Date: 20260115, Body: 100000, Interest: 493, Total: 100493, DebtAfter: 200000}},
		Skipped: []ledger.RemindDraftSkip{{Date: 20260215, Reason: ledger.RemindSkipOutOfRange}}, Created: []ledger.ContractBatchID{40}}
	env.contract.CreateLoanPaymentsMock.Expect(minimock.AnyContext, ledger.LoanPaymentsInput{ContractID: 5, Periods: 2, IncludeDrafts: true,
		TimeOfDay: 93000}).Return(res, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateLoanPaymentsMethod, `{"contract_id":5,"periods":2,"time_of_day":93000}`)
	for _, part := range []string{`"start_date":"20260110"`, `"computed_value":"100000"`, `"created_ids":["40"]`,
		`"rows":[{"date":"20260115","body":"100000","interest":"493","total":"100493","debt_after":"200000"}]`,
		`"skipped":[{"date":"20260215","reason":"out_of_range"}]`} {
		if resp.Error != nil || !strings.Contains(string(resp.Result), part) {
			t.Errorf("create: %s has no %s (%+v)", resp.Result, part, resp.Error)
		}
	}
	env.contract.PreviewLoanPaymentsMock.Expect(minimock.AnyContext, ledger.LoanPaymentsInput{ContractID: 5, Periods: 2, Value: 7}).
		Return(ledger.LoanSchedule{}, []ledger.Violation{{Field: ledger.FieldContractID, Key: ledger.KeyLoanNoDebt}}, nil)
	resp = env.call(ledgerpb.ContractServicePreviewLoanPaymentsMethod, `{"contract_id":5,"periods":2,"include_drafts":false,"value":7}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), ledger.KeyLoanNoDebt) || strings.Contains(string(resp.Result), `"rows":[{`) {
		t.Errorf("preview: %s, %+v", resp.Result, resp.Error)
	}
}
