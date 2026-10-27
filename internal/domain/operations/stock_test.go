package operations_test

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func TestPurchaseAllocationAndChecks(t *testing.T) {
	card := operations.Account{ID: 1, CommodityID: 1, Type: shared.TypeAsset, Role: shared.RoleBank}
	inv := operations.Account{ID: 2, CommodityID: 5, Type: shared.TypeAsset, Role: shared.RoleInventory}
	exp := operations.Account{ID: 3, CommodityID: 1, Type: shared.TypeExpense, Role: shared.RoleExpense}
	in := operations.PurchaseInput{Pay: card, PayAmount: 10, PayValue: 100, Lines: []operations.PurchaseLine{
		{IsGoods: true, Target: inv, Qty: 1, Amount: 3}, {IsGoods: true, Target: inv, Qty: 1, Amount: 3, ConsumeNow: true, Expense: exp},
		{Expense: exp, Amount: 4}}}
	d, err := operations.Purchase(finEnv(), in)
	if err != nil {
		t.Fatal(err)
	}
	// pay, inv, inv, inv(-), expense(carry), expense(service)
	if len(d.Lines) != 6 || d.Lines[1].Value == nil || *d.Lines[1].Value != 30 || *d.Lines[2].Value != 30 || *d.Lines[5].Value != 40 {
		t.Fatalf("lines %+v", d.Lines)
	}
	in.PayAmount = 9
	if _, err := operations.Purchase(finEnv(), in); err == nil {
		t.Fatal("sum mismatch must fail")
	}
}

func TestStockBuildersChecks(t *testing.T) {
	inv := operations.Account{ID: 2, CommodityID: 5, Type: shared.TypeAsset, Role: shared.RoleInventory}
	if _, err := operations.Consume(finEnv(), operations.ConsumeInput{Lines: []operations.ConsumeLine{{Inventory: inv, Qty: 1}}}); err == nil {
		t.Fatal("expense account is required")
	}
	if _, err := operations.StockTransfer(finEnv(), operations.StockTransferInput{Lines: []operations.StockTransferLine{{From: inv, To: inv, Qty: 1}}}); err == nil {
		t.Fatal("same account must fail")
	}
}
