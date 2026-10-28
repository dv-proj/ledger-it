package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// ExchangeInput — конвертация валют.
type ExchangeInput struct {
	Header     Header
	From, To   Account
	FromAmount shared.Quantity
	ToAmount   shared.Quantity
	Fee        shared.Quantity // в единицах From
	FeeAcc     Account         // ID 0 = bank_fee_expense
}

// Exchange — from −from_amount / себест. (база: = qty); to +to_amount (база: qty, иначе перенос стоимости from);
// комиссия — отдельное списание с from в расход. Разница оценки — fx_gain / fx_loss.
func Exchange(env Env, in ExchangeInput) (ledger.Draft, error) {
	if err := roleIn("from_account_id", in.From, moneyRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if err := roleIn("to_account_id", in.To, moneyRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if in.From.CommodityID == in.To.CommodityID {
		return ledger.Draft{}, shared.NewError(shared.NameCommodityMismatch, "exchange accounts must have different commodities").Reason("EXCHANGE_SAME_COMMODITY").
			With("field", "to_account_id")
	}
	if err := positive("from_amount", in.FromAmount); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("to_amount", in.ToAmount); err != nil {
		return ledger.Draft{}, err
	}
	if err := nonNegative("fee_amount", in.Fee); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationExchange)
	balanceFx(&d)
	var b lines
	n, err := b.out(in.From.ID, in.FromAmount)
	if err != nil {
		return ledger.Draft{}, err
	}
	if env.IsBase(in.To) {
		b.add(ledger.Line{AccountID: in.To.ID, Qty: in.ToAmount})
	} else {
		b.carry(in.To.ID, in.ToAmount, n)
	}
	if in.Fee > 0 {
		var fee shared.AccountID
		fee, err = env.override("fee_account_id", in.FeeAcc, shared.SysBankFeeExpense, shared.TypeExpense)
		if err != nil {
			return ledger.Draft{}, err
		}
		var nf shared.LineNo
		nf, err = b.out(in.From.ID, in.Fee)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(fee, 0, nf)
	}
	d.Lines = b.ls
	return d, nil
}
