package commands

import (
	"context"
	"errors"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Сценарии хозяйственных операций (domain/operations/README.md): склады, товары, автосчета запасов.

// inventoryAccount возвращает счёт запасов: заданный (id ≠ 0) либо по складу и товару — найденный или автосозданный
// (create) либо только найденный.
func inventoryAccount(ctx context.Context, r app.Repositories, o *Operations, field string, id shared.AccountID,
	w shared.WarehouseID, c shared.CommodityID, create bool) (operations.Account, error) {
	if id != 0 {
		return opAccount(ctx, r, field, id)
	}
	if w == 0 || c == 0 {
		return operations.Account{}, shared.Validation(field, "account_id or warehouse_id with commodity_id is required").Reason("ACCOUNT_OR_WAREHOUSE_REQUIRED")
	}
	var a *chart.Account
	var err error
	if create {
		st, ierr := app.RequireInit(ctx, r)
		if ierr != nil {
			return operations.Account{}, ierr
		}
		a, err = autoAccounts(r, st, o.clock.Now()).InventoryAccount(ctx, w, c)
	} else {
		a, err = r.Accounts().FindInventory(ctx, w, c)
	}
	if err != nil {
		return operations.Account{}, err
	}
	return operations.AccountOf(a), nil
}

// expenseFor выбирает счёт расхода списания: заданный → commodity.default_expense_account_id → consumption_default_expense.
func expenseFor(ctx context.Context, r app.Repositories, env operations.Env, id shared.AccountID,
	c shared.CommodityID) (operations.Account, error) {
	if id != 0 {
		return opAccount(ctx, r, "expense_account_id", id)
	}
	cm, err := r.Commodities().Get(ctx, c)
	if err != nil {
		return operations.Account{}, err
	}
	if def := cm.Snapshot().DefaultExpenseAccountID; def != 0 {
		return opAccount(ctx, r, "expense_account_id", def)
	}
	sys, err := env.System(shared.SysConsumptionDefaultExpense)
	if err != nil {
		return operations.Account{}, err
	}
	return opAccount(ctx, r, "expense_account_id", sys)
}

// PurchaseLineCmd — строка покупки.
type PurchaseLineCmd struct {
	CommodityID shared.CommodityID
	Qty         shared.Quantity
	Warehouse   shared.WarehouseID
	Target      shared.AccountID
	Amount      shared.Quantity
	ConsumeNow  bool
	Expense     shared.AccountID
	Memo        shared.Memo
}

// PurchaseCmd — покупка.
type PurchaseCmd struct {
	OpBase
	Pay       shared.AccountID
	PayAmount shared.Quantity
	Lines     []PurchaseLineCmd
}

// payValue считает |value| оплаты: база — amount; увеличение обязательства — рынок (явное value); уменьшение — средняя.
func payValue(ctx context.Context, r app.Repositories, env operations.Env, pay operations.Account, d shared.Date,
	amount shared.Quantity) (v shared.Amount, explicit bool, err error) {
	if amount <= 0 || env.IsBase(pay) {
		return shared.AmountOfBase(amount), false, nil
	}
	b, err := r.Balances().BalanceAt(ctx, pay.ID, d)
	if err != nil {
		return 0, false, err
	}
	decrease := b.Qty > 0 || (b.Qty == 0 && pay.Type == shared.TypeAsset)
	if decrease {
		neg, nerr := amount.Neg()
		if nerr != nil {
			return 0, false, nerr
		}
		v, err = ledger.AverageCost(b, neg)
		if err != nil {
			return 0, false, err
		}
		v, err = v.Neg()
		return v, false, err
	}
	m, err := marketValue(ctx, r, env, pay, d, amount)
	if err != nil {
		return 0, false, err
	}
	return *m, true, nil
}

// Purchase проводит покупку товаров и услуг.
func (o *Operations) Purchase(ctx context.Context, c PurchaseCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		pay, err := opAccount(ctx, r, "pay_account_id", c.Pay)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		in := operations.PurchaseInput{Header: c.Header, Pay: pay, PayAmount: c.PayAmount}
		for _, l := range c.Lines {
			var pl operations.PurchaseLine
			if pl, err = o.purchaseLine(ctx, r, env, l); err != nil {
				return result(ledger.Draft{}, err)
			}
			in.Lines = append(in.Lines, pl)
		}
		// сумму строк проверяет построитель; расчёт value оплаты нужен только при совпадении сумм
		if in.PayValue, in.PayExplicit, err = payValue(ctx, r, env, pay, c.Header.Date, c.PayAmount); err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.Purchase(env, in))
	})
}

// purchaseLine строит строку покупки: счёт запасов для товара и счёт расхода, если купленное сразу расходуется.
func (o *Operations) purchaseLine(ctx context.Context, r app.Repositories, env operations.Env,
	l PurchaseLineCmd) (operations.PurchaseLine, error) {
	pl := operations.PurchaseLine{Amount: l.Amount, ConsumeNow: l.ConsumeNow, Memo: l.Memo, Qty: l.Qty,
		IsGoods: l.CommodityID != 0 || l.Target != 0}
	if !pl.IsGoods && l.Qty != 0 {
		return pl, shared.Validation("lines.commodity_id", "commodity_id or target_account_id is required for goods").Reason("COMMODITY_OR_TARGET_REQUIRED")
	}
	var err error
	if pl.IsGoods {
		if pl.Target, err = o.goodsTarget(ctx, r, l); err != nil {
			return pl, err
		}
	}
	if !pl.IsGoods || l.ConsumeNow {
		if pl.IsGoods {
			pl.Expense, err = expenseFor(ctx, r, env, l.Expense, pl.Target.CommodityID)
		} else {
			pl.Expense, err = opAccount(ctx, r, "lines.expense_account_id", l.Expense)
		}
		if err != nil {
			return pl, err
		}
	}
	return pl, nil
}

// goodsTarget возвращает счёт запасов строки покупки (создаёт при необходимости) и проверяет его commodity.
func (o *Operations) goodsTarget(ctx context.Context, r app.Repositories, l PurchaseLineCmd) (operations.Account, error) {
	t, err := inventoryAccount(ctx, r, o, "lines.target_account_id", l.Target, l.Warehouse, l.CommodityID, true)
	if err != nil {
		return t, err
	}
	if l.CommodityID != 0 && t.CommodityID != l.CommodityID {
		return t, shared.NewError(shared.NameCommodityMismatch, "target account has another commodity").Reason("TARGET_COMMODITY_MISMATCH").
			With("field", "lines.target_account_id")
	}
	return t, nil
}

// ConsumeLineCmd — строка списания.
type ConsumeLineCmd struct {
	Account   shared.AccountID
	Warehouse shared.WarehouseID
	Commodity shared.CommodityID
	Qty       shared.Quantity
	All       bool
	Expense   shared.AccountID
	Memo      shared.Memo
}

// ConsumeCmd — списание.
type ConsumeCmd struct {
	OpBase
	Lines []ConsumeLineCmd
}

// availableQty — остаток счёта на дату за вычетом уже списанного в этой операции (used).
func availableQty(ctx context.Context, r app.Repositories, a operations.Account, d shared.Date,
	used map[shared.AccountID]shared.Quantity) (shared.Quantity, error) {
	b, err := r.Balances().BalanceAt(ctx, a.ID, d)
	if err != nil {
		return 0, err
	}
	return b.Qty.Sub(used[a.ID])
}

func nothingLeft(a operations.Account) error {
	return shared.NewError(shared.NameInsufficientQty, "the account has no balance").Reason("NO_BALANCE").With("account_id", int64(a.ID))
}

// Consume списывает запасы в расход.
func (o *Operations) Consume(ctx context.Context, c ConsumeCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		in := operations.ConsumeInput{Header: c.Header}
		used := map[shared.AccountID]shared.Quantity{}
		for _, l := range c.Lines {
			cl, err := o.consumeLine(ctx, r, env, c.Header.Date, used, l)
			if err != nil {
				return result(ledger.Draft{}, err)
			}
			in.Lines = append(in.Lines, cl)
		}
		return result(operations.Consume(env, in))
	})
}

// consumeLine строит строку списания; used накапливает уже списанное в операции.
func (o *Operations) consumeLine(ctx context.Context, r app.Repositories, env operations.Env, d shared.Date,
	used map[shared.AccountID]shared.Quantity, l ConsumeLineCmd) (operations.ConsumeLine, error) {
	inv, err := inventoryAccount(ctx, r, o, "lines.account_id", l.Account, l.Warehouse, l.Commodity, false)
	if err != nil {
		return operations.ConsumeLine{}, err
	}
	qty, err := takeQty(ctx, r, inv, d, used, l.Qty, l.All)
	if err != nil {
		return operations.ConsumeLine{}, err
	}
	exp, err := expenseFor(ctx, r, env, l.Expense, inv.CommodityID)
	if err != nil {
		return operations.ConsumeLine{}, err
	}
	return operations.ConsumeLine{Inventory: inv, Qty: qty, Expense: exp, Memo: l.Memo}, nil
}

// takeQty определяет количество строки (all = весь остаток) и добавляет его к used.
func takeQty(ctx context.Context, r app.Repositories, inv operations.Account, d shared.Date,
	used map[shared.AccountID]shared.Quantity, q shared.Quantity, all bool) (shared.Quantity, error) {
	qty := q
	if all {
		var err error
		if qty, err = availableQty(ctx, r, inv, d, used); err != nil {
			return 0, err
		}
		if qty <= 0 {
			return 0, nothingLeft(inv)
		}
	}
	sum, err := used[inv.ID].Add(qty)
	if err != nil {
		return 0, err
	}
	used[inv.ID] = sum
	return qty, nil
}

// StockTransferLineCmd — строка перемещения.
type StockTransferLineCmd struct {
	Commodity shared.CommodityID
	Qty       shared.Quantity
	All       bool
}

// StockTransferCmd — перемещение между складами.
type StockTransferCmd struct {
	OpBase
	From, To shared.WarehouseID
	Lines    []StockTransferLineCmd
}

// StockTransfer перемещает товары между складами.
func (o *Operations) StockTransfer(ctx context.Context, c StockTransferCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		if c.From == 0 || c.To == 0 || c.From == c.To {
			return result(ledger.Draft{}, shared.Validation("to_warehouse_id", "two different warehouses are required").Reason("WAREHOUSES_MUST_DIFFER"))
		}
		in := operations.StockTransferInput{Header: c.Header}
		used := map[shared.AccountID]shared.Quantity{}
		for _, l := range c.Lines {
			tl, err := o.transferLine(ctx, r, c, used, l)
			if err != nil {
				return result(ledger.Draft{}, err)
			}
			in.Lines = append(in.Lines, tl)
		}
		return result(operations.StockTransfer(env, in))
	})
}

// transferLine строит строку перемещения; used накапливает уже перемещённое в операции.
func (o *Operations) transferLine(ctx context.Context, r app.Repositories, c StockTransferCmd,
	used map[shared.AccountID]shared.Quantity, l StockTransferLineCmd) (operations.StockTransferLine, error) {
	from, err := inventoryAccount(ctx, r, o, "lines.commodity_id", 0, c.From, l.Commodity, false)
	if shared.IsNotFound(err) {
		err = nothingLeft(operations.Account{})
	}
	if err != nil {
		return operations.StockTransferLine{}, err
	}
	qty, err := takeQty(ctx, r, from, c.Header.Date, used, l.Qty, l.All)
	if err != nil {
		return operations.StockTransferLine{}, err
	}
	to, err := inventoryAccount(ctx, r, o, "lines.commodity_id", 0, c.To, l.Commodity, true)
	if err != nil {
		return operations.StockTransferLine{}, err
	}
	return operations.StockTransferLine{From: from, To: to, Qty: qty}, nil
}

// SaleCmd — продажа имущества.
type SaleCmd struct {
	OpBase
	Source        shared.AccountID
	Warehouse     shared.WarehouseID
	Commodity     shared.CommodityID
	Qty           shared.Quantity
	To            shared.AccountID
	Amount        shared.Quantity
	ReceivedValue *shared.Amount
	Fee           shared.Quantity
	FeeAccount    shared.AccountID
}

// Sale продаёт имущество; разница с балансовой стоимостью — asset_sale_gain / asset_sale_loss.
func (o *Operations) Sale(ctx context.Context, c SaleCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		src, err := inventoryAccount(ctx, r, o, "source_account_id", c.Source, c.Warehouse, c.Commodity, false)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		to, err := opAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		in := operations.SaleInput{Header: c.Header, Source: src, Qty: c.Qty, To: to, Amount: c.Amount, Fee: c.Fee, Revenue: c.ReceivedValue}
		if in.Revenue == nil && c.Amount > 0 {
			if in.Revenue, err = marketValue(ctx, r, env, to, c.Header.Date, c.Amount); err != nil {
				return result(ledger.Draft{}, err)
			}
		}
		if in.FeeAcc, err = optAccount(ctx, r, "fee_account_id", c.FeeAccount); err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.Sale(env, in))
	})
}

// InventoryAdjustCmd — инвентаризация.
type InventoryAdjustCmd struct {
	OpBase
	Account      shared.AccountID
	Warehouse    shared.WarehouseID
	Commodity    shared.CommodityID
	ActualQty    shared.Quantity
	SurplusValue *shared.Amount
}

// surplusValue оценивает излишек qty: явное значение → рынок (если есть цена) → средняя по остатку.
func surplusValue(ctx context.Context, r app.Repositories, env operations.Env, inv operations.Account, d shared.Date,
	b ledger.Balance, delta shared.Quantity, explicit *shared.Amount) (shared.Amount, error) {
	if explicit != nil {
		return *explicit, nil
	}
	if env.IsBase(inv) {
		return shared.AmountOfBase(delta), nil
	}
	m, err := marketValue(ctx, r, env, inv, d, delta)
	if err == nil {
		return *m, nil
	}
	if !errors.Is(err, shared.ErrNoPrice) {
		return 0, err
	}
	if b.Qty <= 0 {
		return 0, err
	}
	return shared.MulDiv(b.Value, delta, b.Qty)
}

// InventoryAdjust приводит учётный остаток к фактическому.
func (o *Operations) InventoryAdjust(ctx context.Context, c InventoryAdjustCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		if c.ActualQty < 0 {
			return result(ledger.Draft{}, shared.Validation("actual_qty", "actual_qty must not be negative").Reason("NOT_NEGATIVE"))
		}
		inv, err := inventoryAccount(ctx, r, o, "account_id", c.Account, c.Warehouse, c.Commodity, true)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		b, err := r.Balances().BalanceAt(ctx, inv.ID, c.Header.Date)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		in := operations.InventoryAdjustInput{Header: c.Header, Inventory: inv}
		if in.Delta, err = c.ActualQty.Sub(b.Qty); err != nil {
			return result(ledger.Draft{}, err)
		}
		if in.Delta > 0 {
			if in.SurplusValue, err = surplusValue(ctx, r, env, inv, c.Header.Date, b, in.Delta, c.SurplusValue); err != nil {
				return result(ledger.Draft{}, err)
			}
		}
		d, err := operations.InventoryAdjust(env, in)
		if err == nil && len(d.Lines) == 0 {
			return d, []shared.Warning{operations.WarnNothingToAdjust}, nil
		}
		return d, nil, err
	})
}
