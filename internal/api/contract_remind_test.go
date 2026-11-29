package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Диапазон уведомления правила: передается в обе стороны, не заданный - nil.
func TestRemindRuleNotifyDays(t *testing.T) {
	env := newContractEnv(t)
	seven := 7
	env.contract.ReplaceContractRemindRulesMock.Expect(minimock.AnyContext, 5, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5, NotifyDays: &seven},
		{Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 20}}).Return([]ledger.ContractRemindRule{
		{ID: 1, Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 5, NotifyDays: &seven},
		{ID: 2, Operation: ledger.ContractOpPayout, Period: ledger.RemindMonth, DayNo: 20}}, nil, nil)
	resp := env.call(ledgerpb.ContractServiceReplaceContractRemindRulesMethod, `{"contract_id":5,"rules":[`+
		`{"operation_id":"payout","period_kind":"month","day_no":5,"notify_days":7},`+
		`{"operation_id":"payout","period_kind":"month","day_no":20}]}`)
	if resp.Error != nil || strings.Count(string(resp.Result), `"notify_days"`) != 1 ||
		!strings.Contains(string(resp.Result), `"notify_days":"7"`) {
		t.Errorf("replace: %s, %+v", resp.Result, resp.Error)
	}
}

// Отчет ближайших операций и дата уведомления договора в ответе.
func TestListNearestContractOperations(t *testing.T) {
	env := newContractEnv(t)
	env.contract.ListNearestContractOperationsMock.Expect(minimock.AnyContext, true).Return([]ledger.NearestContractOperation{
		{ContractID: 3, Kind: ledger.ContractKind{ID: ledger.ContractKindLoan, Label: "Loan"},
			Counterparty: ledger.CounterpartyRef{ID: 4, FullCode: "BNK", Name: "Bank"}, Note: "n",
			Operation: ledger.ContractOpPayment, Date: 20260215, Overdue: true}}, nil)
	resp := env.call(ledgerpb.ContractServiceListNearestContractOperationsMethod, `{"notify_only":true}`)
	for _, want := range []string{`"contract_id":"3"`, `"id":"loan"`, `"full_code":"BNK"`, `"note":"n"`, `"date":"20260215"`,
		`"overdue":true`, `"operation_id":"payment"`} {
		if resp.Error != nil || !strings.Contains(string(resp.Result), want) {
			t.Errorf("nearest: %s, %+v, want %s", resp.Result, resp.Error, want)
		}
	}
	env.contract.GetContractMock.Expect(minimock.AnyContext, 3).Return(ledger.Contract{ID: 3, NotifyDate: 20260215, NotifyOverdue: true,
		NotifyOperation: ledger.ContractOpPayment}, nil)
	resp = env.call(ledgerpb.ContractServiceGetContractMethod, `{"id":3}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"notify_date":"20260215"`) ||
		!strings.Contains(string(resp.Result), `"notify_overdue":true`) ||
		!strings.Contains(string(resp.Result), `"notify_operation_id":"payment"`) {
		t.Errorf("get: %s, %+v", resp.Result, resp.Error)
	}
}
