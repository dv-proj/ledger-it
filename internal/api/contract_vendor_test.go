package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Договор с поставщиком: реквизиты и шаблон из запроса и в ответе (ожидаемые затраты - сумма шаблона).
func TestVendorContractConversion(t *testing.T) {
	env := newContractEnv(t)
	acc := func(id ledger.AccountID) ledger.InventAccount {
		return ledger.InventAccount{AccountRef: ledger.AccountRef{ID: id, FullCode: "A", Name: "A"}, Currency: usd}
	}
	item := ledger.LineItem{ID: 7, Name: "Paper", Type: ledger.ItemType{ID: ledger.ItemTypeItem}}
	stored := storedContract()
	stored.Kind = ledger.ContractKind{ID: ledger.ContractKindVendor, Label: "With vendor"}
	stored.Vendor = &ledger.ContractVendor{BalanceAccount: acc(11), ExpenseAccount: acc(12), Location: ledger.LocationRef{ID: 3, Code: "W"},
		Template: []ledger.ContractVendorLine{{ID: 1, Item: item, Qty: 2, Amount: 400, Expensed: true}, {ID: 2, Item: item, Qty: 1, Amount: 100}}}
	stored.Balance = -500
	want := wantContractInput
	want.Kind = ledger.ContractKindVendor
	want.Vendor = &ledger.ContractVendorInput{BalanceAccountID: 11, ExpenseAccountID: 12, LocationID: 3,
		Template: []ledger.ContractVendorLineInput{{ItemID: 7, Qty: 2, Amount: 400, Expensed: true}}}
	env.contract.CreateContractMock.Expect(minimock.AnyContext, want, nil, false).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateContractMethod, `{"contract":{"counterparty_id":2,"kind_id":"vendor","currency_id":"USD",`+
		`"date_start":20260101,"date_end":20261231,"note":"staff","vendor":{"balance_account_id":11,"expense_account_id":12,`+
		`"location_id":3,"template":[{"item_id":7,"qty":2,"amount":400,"expensed":true}]}}}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	for _, part := range []string{`"balance_account":{"id":"11"`, `"location":{"id":"3","code":"W"`, `"amount_sum":"500"`,
		`"qty":"2","amount":"400","expensed":true`, `"balance":"-500"`} {
		if !strings.Contains(string(resp.Result), part) {
			t.Errorf("result %s has no %s", resp.Result, part)
		}
	}
}

// Операции договора с поставщиком: поставка, платеж и значения по умолчанию.
func TestVendorOperationMethods(t *testing.T) {
	env := newContractEnv(t)
	acc := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: usd}
	item := ledger.LineItem{ID: 7, Name: "Paper", Type: ledger.ItemType{ID: ledger.ItemTypeItem}}
	stored := ledger.ContractBatch{ID: 30, ContractID: 5, Kind: ledger.ContractKindVendor, Currency: usd,
		Operation: ledger.ContractOperation{ID: ledger.ContractOpDelivery, Label: "Delivery"}, DateTime: 20260315000000, Account: acc,
		Amount: 600, Location: ledger.LocationRef{ID: 3, Code: "W"}, VendorLines: []ledger.ContractVendorLine{{ID: 9, Item: item, Qty: 1, Amount: 600}}}
	delivery := ledger.ContractVendorDeliveryInput{ContractID: 5, DateTime: 20260315000000, Note: "n", LocationID: 3, AccountID: 4, Amount: 600,
		Lines: []ledger.ContractVendorLineInput{{ItemID: 7, Qty: 1, Amount: 600}}}
	env.contract.CreateVendorDeliveryMock.Expect(minimock.AnyContext, delivery).Return(stored, nil, nil)
	resp := env.call(ledgerpb.ContractServiceCreateVendorDeliveryMethod, `{"contract_id":5,"delivery":{"date_time":20260315000000,`+
		`"note":"n","location_id":3,"account_id":4,"amount":600,"lines":[{"item_id":7,"qty":1,"amount":600}]}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"vendor_lines":[{"id":"9","item":{"id":"7"`) ||
		!strings.Contains(string(resp.Result), `"location":{"id":"3","code":"W"`) {
		t.Errorf("create delivery: %s, %+v", resp.Result, resp.Error)
	}
	delivery.ContractID = 0
	env.contract.UpdateVendorDeliveryMock.Expect(minimock.AnyContext, 30, delivery).Return(stored, nil, nil)
	if resp = env.call(ledgerpb.ContractServiceUpdateVendorDeliveryMethod, `{"id":30,"delivery":{"date_time":20260315000000,`+
		`"note":"n","location_id":3,"account_id":4,"amount":600,"lines":[{"item_id":7,"qty":1,"amount":600}]}}`); resp.Error != nil {
		t.Errorf("update delivery: %+v", resp.Error)
	}
	payment := ledger.ContractVendorPaymentInput{ContractID: 5, Operation: ledger.ContractOpRefund, DateTime: 20260315000000, AccountID: 4,
		Amount: 50}
	env.contract.CreateVendorPaymentMock.Expect(minimock.AnyContext, payment).Return(ledger.ContractBatch{}, []ledger.Violation{
		ledger.ContractAmountInvalid(0)}, nil)
	resp = env.call(ledgerpb.ContractServiceCreateVendorPaymentMethod, `{"contract_id":5,"operation_id":"refund",`+
		`"payment":{"date_time":20260315000000,"account_id":4,"amount":50}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"key":"error.contract_amount_invalid"`) {
		t.Errorf("create refund: %s, %+v", resp.Result, resp.Error)
	}
	payment.ContractID, payment.Operation = 0, ""
	env.contract.UpdateVendorPaymentMock.Expect(minimock.AnyContext, 31, payment).Return(stored, nil, nil)
	if resp = env.call(ledgerpb.ContractServiceUpdateVendorPaymentMethod, `{"id":31,`+
		`"payment":{"date_time":20260315000000,"account_id":4,"amount":50}}`); resp.Error != nil {
		t.Errorf("update payment: %+v", resp.Error)
	}
	env.contract.GetVendorDefaultsMock.Expect(minimock.AnyContext, 5).Return(ledger.VendorDefaults{PaymentAccount: acc, Debt: 70}, nil)
	resp = env.call(ledgerpb.ContractServiceGetVendorDefaultsMethod, `{"id":5}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"payment_account":{"id":"4"`) ||
		!strings.Contains(string(resp.Result), `"debt":"70"`) {
		t.Errorf("defaults: %s, %+v", resp.Result, resp.Error)
	}
	for method, body := range map[string]string{ledgerpb.ContractServiceCreateVendorDeliveryMethod: `{"contract_id":5}`,
		ledgerpb.ContractServiceUpdateVendorPaymentMethod: `{"id":5}`} {
		if resp = env.call(method, body); resp.Error == nil {
			t.Errorf("%s without values must fail", method)
		}
	}
}
