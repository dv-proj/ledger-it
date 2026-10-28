package demo

import (
	"fmt"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/datatext"
)

// extraAccounts создаёт счета и склад для операций, которых нет в сценарии internal/demo.
func (b *builder) extraAccounts() {
	x, dt := b.t.X, datatext.For(b.lang)
	i := &b.ids
	i.CashRub = b.account(dt.ChartPath("ASSET|MONEY"), "CASH_RUB", x.CashRub, "asset", "cash", 1, 0)
	i.Deposit = b.account(dt.ChartPath("ASSET|DEPOSITS"), "DEPOSIT", x.Deposit, "asset", "deposit", 1, 0)
	i.Loan2 = b.account(dt.ChartPath("LIAB|LOANS"), "LOAN2", x.Loan2, "liability", "loan", 1, i.Sber)
	i.DepositUSD = b.account(dt.ChartPath("ASSET|DEPOSITS"), "DEPOSIT_USD", x.DepositUSD, "asset", "deposit", i.USD, 0)
	i.SubsUSD = b.account(dt.ChartPath("EXPENSE"), "SUBSCRIPTIONS_USD", x.SubsUSD, "expense", "expense", i.USD, 0)
	i.InterestUSD = b.account(dt.ChartPath("INCOME"), "DEPOSIT_INTEREST_USD", x.InterestUSD, "income", "income", i.USD, 0)
	if b.err != nil {
		return
	}
	wh, err := b.c.Dictionary.CreateWarehouse(b.ctx, &ledgerv1.CreateWarehouseRequest{Code: "DACHA", Name: x.Dacha.Name, Note: x.Dacha.Note})
	b.fail("warehouse dacha", err)
	if err == nil {
		i.Dacha = wh.Id
	}
}

// extraOperations добавляет по операции каждого типа, не вошедшего в сценарий internal/demo, и сторно:
// вместе со сценарием получаются все 25 типов и все 6 видов операций. Все операции — в день d26, до переоценки.
func (b *builder) extraOperations() {
	b.extraFinance()
	b.extraStock()
	if b.err != nil {
		return
	}
	b.extraManual()
}

// extraBase — общие поля операций дополнительных операций: день d26, описание и примечания строк.
func (b *builder) extraBase(o op, cp int64) *ledgerv1.OpBase {
	return &ledgerv1.OpBase{Date: b.d.d26, CounterpartyId: cp, Description: o.Desc, LineMemos: o.Memos}
}

// extraStep фиксирует результат операции, если сценарий ещё не упал.
func (b *builder) extraStep(name string, r *ledgerv1.TransactionResponse, err error) {
	if b.err == nil {
		b.txn(name, r, err)
	}
}

// extraFinance — денежные операции: доход, перевод, вклад, заём, долги.
func (b *builder) extraFinance() {
	c, ctx, i, x := b.c, b.ctx, &b.ids, b.t.X
	base, step := b.extraBase, b.extraStep
	dt := datatext.For(b.lang)
	usdValue := int64(24_000) // оценка 250 USD по курсу 96
	acc := func(path string) int64 { return b.accountID(dt.ChartPath(path)) }
	other, fees, interest := acc("INCOME|OTHER"), acc("EXPENSE|FEES"), acc("INCOME|INTEREST")
	loanInterest, badDebt := acc("EXPENSE|LOAN_INTEREST"), acc("EXPENSE|BAD_DEBT")
	r, err := c.Operation.Income(ctx, &ledgerv1.IncomeRequest{Op: base(x.Income, 0), ToAccountId: i.Card, IncomeAccountId: other,
		Amount: 30_000})
	step("income", r, err)
	r, err = c.Operation.Transfer(ctx, &ledgerv1.TransferRequest{Op: base(x.Transfer, 0), FromAccountId: i.Card, ToAccountId: i.CashRub,
		Amount: 1_000_000, FeeAmount: 10_000, FeeAccountId: fees})
	step("transfer", r, err)
	r, err = c.Operation.DepositPut(ctx, &ledgerv1.DepositMoveRequest{Op: base(x.DepositPut, i.Sber), DepositAccountId: i.Deposit,
		MoneyAccountId: i.Card, Amount: 2_000_000})
	step("deposit put", r, err)
	r, err = c.Operation.DepositInterest(ctx, &ledgerv1.DepositInterestRequest{Op: base(x.DepositInterest, i.Sber),
		DepositAccountId: i.Deposit,
		ToAccountId:      i.Card, IncomeAccountId: interest, Amount: 15_000})
	step("deposit interest", r, err)
	// валютные счета дохода и расхода: qty строки в валюте счёта берётся из суммы операции
	r, err = c.Operation.Purchase(ctx, &ledgerv1.PurchaseRequest{Op: base(x.SubsPurchase, 0), PayAccountId: i.CashUSD, PayAmount: 500,
		Lines: []*ledgerv1.PurchaseLine{{Amount: 500, ExpenseAccountId: i.SubsUSD, Memo: x.SubsPurchase.Memos[1]}}})
	step("purchase usd service", r, err)
	r, err = c.Operation.DepositInterest(ctx, &ledgerv1.DepositInterestRequest{Op: base(x.DepositInterestUSD, i.Sber),
		DepositAccountId: i.DepositUSD, IncomeAccountId: i.InterestUSD, Amount: 250, Value: &usdValue})
	step("deposit interest usd", r, err)
	r, err = c.Operation.DepositWithdraw(ctx, &ledgerv1.DepositMoveRequest{Op: base(x.DepositWithdraw, i.Sber), DepositAccountId: i.Deposit,
		MoneyAccountId: i.Card, Amount: 500_000})
	step("deposit withdraw", r, err)
	r, err = c.Operation.LoanReceive(ctx, &ledgerv1.LoanReceiveRequest{Op: base(x.LoanReceive, i.Sber), LoanAccountId: i.Loan2,
		ToAccountId: i.Card, Amount: 3_000_000, FeeAmount: 30_000, FeeAccountId: fees})
	step("loan receive", r, err)
	r, err = c.Operation.LoanAccrueInterest(ctx, &ledgerv1.LoanAccrueInterestRequest{Op: base(x.LoanAccrue, i.Sber), LoanAccountId: i.Car,
		InterestAccountId: loanInterest, Amount: 100_000})
	step("loan accrue", r, err)
	r, err = c.Operation.DebtCollect(ctx, &ledgerv1.DebtRequest{Op: base(x.DebtCollect, i.Ivan), MoneyAccountId: i.Card, Amount: 100_000})
	step("debt collect", r, err)
	r, err = c.Operation.DebtTake(ctx, &ledgerv1.DebtRequest{Op: base(x.DebtTake, i.Ivan), MoneyAccountId: i.Card, Amount: 200_000})
	step("debt take", r, err)
	r, err = c.Operation.DebtRepay(ctx, &ledgerv1.DebtRequest{Op: base(x.DebtRepay, i.Ivan), MoneyAccountId: i.Card, Amount: 50_000})
	step("debt repay", r, err)
	prefix := map[bool]string{true: "Debts_", false: "Долги_"}[b.lang == "EN_us"]
	recv := b.accountID(datatext.For(b.lang).ChartPath(fmt.Sprintf("ASSET|RECEIVABLE|%s%d_RUB", prefix, i.Ivan)))
	if b.err == nil {
		r, err = c.Operation.DebtWriteOff(ctx, &ledgerv1.DebtWriteOffRequest{Op: base(x.DebtWriteOff, i.Ivan), DebtAccountId: recv,
			ResultAccountId: badDebt, Amount: 50_000})
		step("debt write off", r, err)
	}
}

// extraStock — складские операции: перемещение, продажа, инвентаризация.
func (b *builder) extraStock() {
	c, ctx, i, x := b.c, b.ctx, &b.ids, b.t.X
	base, step := b.extraBase, b.extraStep
	var r *ledgerv1.TransactionResponse
	var err error
	r, err = c.Operation.StockTransfer(ctx, &ledgerv1.StockTransferRequest{Op: base(x.StockTransfer, 0), FromWarehouseId: i.Home,
		ToWarehouseId: i.Dacha,
		Lines:         []*ledgerv1.StockTransferLine{{CommodityId: i.Coffee, Qty: 100}}})
	step("stock transfer", r, err)
	r, err = c.Operation.Sale(ctx, &ledgerv1.SaleRequest{Op: base(x.Sale, 0), WarehouseId: i.Home, CommodityId: i.Coffee, Qty: 50,
		ToAccountId: i.Card, Amount: 12_000})
	step("sale", r, err)
	r, err = c.Operation.InventoryAdjust(ctx, &ledgerv1.InventoryAdjustRequest{Op: base(x.Adjust, 0), WarehouseId: i.Home,
		CommodityId: i.Coffee,
		ActualQty:   590})
	step("inventory adjust", r, err)
}

// extraManual — ручная проводка, корректировка и сторно ручной проводки.
func (b *builder) extraManual() {
	c, ctx, i, x := b.c, b.ctx, &b.ids, b.t.X
	base, step := b.extraBase, b.extraStep
	fees := b.accountID(datatext.For(b.lang).ChartPath("EXPENSE|FEES"))
	r, err := c.Transaction.Create(ctx, &ledgerv1.CreateTransactionRequest{Op: base(x.Manual, 0), Postings: []*ledgerv1.PostingInput{
		{AccountId: i.Card, Qty: -20_000, Memo: x.Manual.Memos[0]}, {AccountId: i.Food, Qty: 20_000, Memo: x.Manual.Memos[1]}}})
	step("manual", r, err)
	adj, err := c.Transaction.Create(ctx, &ledgerv1.CreateTransactionRequest{Op: base(x.Correct, 0), Kind: "adjustment",
		Postings: []*ledgerv1.PostingInput{
			{AccountId: i.Card, Qty: -5_000}, {AccountId: fees, Qty: 5_000}}})
	step("adjustment", adj, err)
	if b.err != nil {
		return
	}
	r, err = c.Transaction.Reverse(ctx, &ledgerv1.ReverseTransactionRequest{Id: r.Transaction.Id, Date: b.d.d26, Description: x.ReverseDesc})
	step("reverse", r, err)
}
