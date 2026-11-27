package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Договор-вклад: параметры вклада, остаток и правила в ответе; параметры вклада из запроса.
func TestDepositContractConversion(t *testing.T) {
	env := newContractEnv(t)
	acc := func(id ledger.AccountID) ledger.InventAccount {
		return ledger.InventAccount{AccountRef: ledger.AccountRef{ID: id, FullCode: "A", Name: "A"}, Currency: usd}
	}
	stored := storedContract()
	stored.Kind = ledger.ContractKind{ID: ledger.ContractKindDeposit, Label: "Bank deposit"}
	stored.Deposit = &ledger.ContractDeposit{Rate: 1025, Capitalization: true, DepositAccount: acc(11), InterestAccount: acc(12),
		PayoutAccount: acc(13)}
	stored.Balance = 70000
	stored.RemindRules = []ledger.ContractRemindRule{{ID: 3, Operation: ledger.ContractOpInterest, Period: ledger.RemindMonth, DayNo: 28}}
	want := wantContractInput
	want.Kind = ledger.ContractKindDeposit
	want.Deposit = &ledger.ContractDepositInput{Rate: 1025, Capitalization: true, DepositAccountID: 11, InterestAccountID: 12, PayoutAccountID: 13}
	env.contract.CreateContractMock.Expect(minimock.AnyContext, want, nil, false).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":{"counterparty_id":2,"kind_id":"deposit","currency_id":"USD",`+
		`"date_start":20260101,"date_end":20261231,"note":"staff","deposit":{"rate":1025,"capitalization":true,"deposit_account_id":11,`+
		`"interest_account_id":12,"payout_account_id":13}}}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	for _, part := range []string{`"rate":"1025"`, `"capitalization":true`, `"deposit_account":{"id":"11"`, `"payout_account":{"id":"13"`,
		`"balance":"70000"`, `"remind_rules":[{"id":"3","operation_id":"interest","period_kind":"month","day_no":"28"}]`} {
		if !strings.Contains(string(resp.Result), part) {
			t.Errorf("result %s has no %s", resp.Result, part)
		}
	}
	// У договора «Работа» параметров вклада нет.
	env.contract.GetContractMock.Expect(minimock.AnyContext, 5).Return(storedContract(), nil)
	resp = env.call(ledgerpb.ContractServiceGetContractMethod, `{"id":5}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"deposit":null`) {
		t.Errorf("work contract: %s, %+v", resp.Result, resp.Error)
	}
}

func TestDepositOperationMethods(t *testing.T) {
	env := newContractEnv(t)
	acc := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd}
	stored := ledger.ContractBatch{ID: 30, ContractID: 5, Kind: ledger.ContractKindDeposit, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpTopup, Label: "Top-up"}, DateTime: 20260315000000, Account: acc,
		Amount: 500, Lines: []ledger.ContractLine{{ID: 1, Account: acc, Amount: 500}, {ID: 2, Account: acc, Amount: -500}}}
	in := ledger.ContractDepositOperationInput{ContractID: 5, Operation: ledger.ContractOpTopup, DateTime: 20260315000000, Note: "n",
		AccountID: 4, Amount: 500}
	env.contract.CreateDepositOperationMock.Expect(minimock.AnyContext, in).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateDepositOperationMethod, `{"contract_id":5,"operation_id":"topup",`+
		`"deposit_operation":{"date_time":20260315000000,"note":"n","account_id":4,"amount":500}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"amount":"500"`) ||
		!strings.Contains(string(resp.Result), `"salary_account":null`) {
		t.Errorf("create: %s, %+v", resp.Result, resp.Error)
	}
	in.ContractID, in.Operation = 0, ""
	env.contract.UpdateDepositOperationMock.Expect(minimock.AnyContext, 30, in).
		Return(ledger.ContractBatch{}, []ledger.Violation{ledger.ContractAmountInvalid(0)}, nil)
	resp = env.call(ledgerpb.ContractServiceUpdateDepositOperationMethod, `{"id":30,`+
		`"deposit_operation":{"date_time":20260315000000,"note":"n","account_id":4,"amount":500}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.contract_amount_invalid") {
		t.Errorf("update: %s, %+v", resp.Result, resp.Error)
	}
	for _, method := range []string{ledgerpb.ContractServiceCreateDepositOperationMethod, ledgerpb.ContractServiceUpdateDepositOperationMethod} {
		if resp = env.call(method, `{"id":30}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s without values: %+v", method, resp.Error)
		}
	}
}

func TestRemindRuleMethods(t *testing.T) {
	env := newContractEnv(t)
	rules := []ledger.ContractRemindRule{{ID: 1, Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5}}
	env.contract.ListContractRemindRulesMock.Expect(minimock.AnyContext, 5).Return(rules, nil)
	resp := env.call(ledgerpb.ContractServiceListContractRemindRulesMethod, `{"id":5}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"period_kind":"month"`) {
		t.Errorf("list: %s, %+v", resp.Result, resp.Error)
	}
	env.contract.ReplaceContractRemindRulesMock.Expect(minimock.AnyContext, 5,
		[]ledger.ContractRemindRuleInput{{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5}}).Return(rules, nil, nil)
	resp = env.call(ledgerpb.ContractServiceReplaceContractRemindRulesMethod,
		`{"contract_id":5,"rules":[{"operation_id":"payout","period_kind":"month","day_no":5}]}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"day_no":"5"`) {
		t.Errorf("replace: %s, %+v", resp.Result, resp.Error)
	}
}

func TestCreateRemindDrafts(t *testing.T) {
	env := newContractEnv(t)
	in := ledger.RemindDraftsInput{ContractID: 5, Operation: ledger.ContractOpPayout, Mode: ledger.RemindModeCount, From: 20260101,
		Count: 3, SampleID: 9, TimeOfDay: 93000}
	env.contract.CreateRemindDraftsMock.Expect(minimock.AnyContext, in).Return(ledger.RemindDraftsResult{Created: []ledger.ContractBatchID{40, 41},
		Skipped: []ledger.RemindDraftSkip{{Date: 20260105, Reason: ledger.RemindSkipExists}}}, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateRemindDraftsMethod, `{"contract_id":5,"operation_id":"payout","mode":"count",`+
		`"date_from":20260101,"count":3,"sample_id":9,"time_of_day":93000}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"created_ids":["40","41"]`) ||
		!strings.Contains(string(resp.Result), `"skipped":[{"date":"20260105","reason":"exists"}]`) {
		t.Errorf("drafts: %s, %+v", resp.Result, resp.Error)
	}
	env.contract.CreateRemindDraftsMock.Expect(minimock.AnyContext, ledger.RemindDraftsInput{ContractID: 5}).
		Return(ledger.RemindDraftsResult{}, []ledger.Violation{ledger.RemindRulesMissing("")}, nil)
	resp = env.call(ledgerpb.ContractServiceCreateRemindDraftsMethod, `{"contract_id":5}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.contract_remind_rules_missing") ||
		strings.Contains(string(resp.Result), "created_ids\":[\"") {
		t.Errorf("violations: %s, %+v", resp.Result, resp.Error)
	}
}
