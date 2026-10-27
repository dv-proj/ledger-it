package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// inventoryRoles — роли счетов, на которые можно принять товар.
var inventoryRoles = []shared.AccountRole{shared.RoleInventory, shared.RoleInvestment, shared.RoleOtherAsset}

// PurchaseLine — строка покупки. Товар: Target (счёт запасов уже найден/создан сценарием) и Qty > 0; услуга: Target.ID = 0.
type PurchaseLine struct {
	Target     Account
	Qty        shared.Quantity
	Amount     shared.Quantity // в единицах счёта оплаты
	ConsumeNow bool
	Expense    Account // услуга — обязателен; товар с ConsumeNow — счёт списания (сценарий подставляет по умолчанию)
	Memo       shared.Memo
	IsGoods    bool
}

// PurchaseInput — покупка.
type PurchaseInput struct {
	Header    Header
	Pay       Account
	PayAmount shared.Quantity
	// PayValue — |value| оплаты в базовой валюте (сценарий считает: база = PayAmount, увеличение обязательства — рынок,
	// уменьшение актива — средняя себестоимость); PayExplicit — задать value строки оплаты явно (увеличение обязательства).
	PayValue    shared.Amount
	PayExplicit bool
	Lines       []PurchaseLine
}

// Purchase: pay −pay_amount; товар → inventory +qty / value_i (value_i — доля |value| оплаты по amount, п. 1.4.5);
// с consume_immediately дополнительно inventory −qty и expense +перенос; услуга → expense +value_i.
func Purchase(env Env, in PurchaseInput) (ledger.Draft, error) {
	if err := roleIn("pay_account_id", in.Pay, shared.RoleCash, shared.RoleBank, shared.RoleLoan); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("pay_amount", in.PayAmount); err != nil {
		return ledger.Draft{}, err
	}
	if len(in.Lines) == 0 {
		return ledger.Draft{}, shared.Validation("lines", "at least one line is required")
	}
	weights := make([]shared.Quantity, len(in.Lines))
	var sum shared.Quantity
	for i, l := range in.Lines {
		if err := positive("lines.amount", l.Amount); err != nil {
			return ledger.Draft{}, err
		}
		if l.IsGoods {
			if l.Qty <= 0 || l.Target.ID == 0 {
				return ledger.Draft{}, shared.Validation("lines.qty", "goods line needs qty > 0 and a warehouse or target account").With("line", i+1)
			}
			if err := roleIn("lines.target_account_id", l.Target, inventoryRoles...); err != nil {
				return ledger.Draft{}, err
			}
			if l.ConsumeNow {
				if err := expenseAccount("lines.expense_account_id", l.Expense); err != nil {
					return ledger.Draft{}, err
				}
			}
		} else if err := expenseAccount("lines.expense_account_id", l.Expense); err != nil {
			return ledger.Draft{}, err
		}
		weights[i] = l.Amount
		var err error
		if sum, err = sum.Add(l.Amount); err != nil {
			return ledger.Draft{}, err
		}
	}
	if sum != in.PayAmount {
		return ledger.Draft{}, shared.Validation("pay_amount", "pay_amount must equal the sum of line amounts").
			With("sum", int64(sum)).With("pay_amount", int64(in.PayAmount))
	}
	vals, err := shared.Allocate(in.PayValue, weights)
	if err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationPurchase)
	var b lines
	pay := ledger.Line{AccountID: in.Pay.ID}
	if pay.Qty, err = neg(in.PayAmount); err != nil {
		return ledger.Draft{}, err
	}
	if in.PayExplicit {
		nv, err := in.PayValue.Neg()
		if err != nil {
			return ledger.Draft{}, err
		}
		pay.Value = &nv
	}
	b.add(pay)
	for i, l := range in.Lines {
		v := vals[i]
		if !l.IsGoods {
			b.add(ledger.Line{AccountID: l.Expense.ID, Qty: 0, Value: &v, Memo: l.Memo})
			continue
		}
		b.add(ledger.Line{AccountID: l.Target.ID, Qty: l.Qty, Value: &v, Memo: l.Memo})
		if l.ConsumeNow {
			n, err := b.out(l.Target.ID, l.Qty)
			if err != nil {
				return ledger.Draft{}, err
			}
			b.carry(l.Expense.ID, 0, n)
		}
	}
	d.Lines = b.ls
	return d, nil
}

// expenseAccount требует счёт расхода.
func expenseAccount(field string, a Account) error {
	if a.ID == 0 {
		return shared.Validation(field, field+" is required")
	}
	if a.Type != shared.TypeExpense {
		return shared.Validation(field, "account must be of type expense").With("account_id", int64(a.ID))
	}
	return nil
}
