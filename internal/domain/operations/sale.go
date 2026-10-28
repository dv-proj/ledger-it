package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// SaleInput — продажа имущества.
type SaleInput struct {
	Header Header
	Source Account
	Qty    shared.Quantity
	To     Account
	Amount shared.Quantity // выручка в единицах To
	Fee    shared.Quantity
	FeeAcc Account // ID 0 = bank_fee_expense
	// Revenue — оценка всей выручки Amount в базовой валюте (To не в базовой валюте; сценарий подставляет рынок).
	Revenue *shared.Amount
}

// Sale — to +(amount−fee) / оценка; fee-расход +fee; source −qty / себест.; разница — asset_sale_gain / asset_sale_loss.
func Sale(env Env, in SaleInput) (ledger.Draft, error) {
	if err := roleIn("source_account_id", in.Source, inventoryRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if err := roleIn("to_account_id", in.To, moneyRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("qty", in.Qty); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	if err := nonNegative("fee_amount", in.Fee); err != nil {
		return ledger.Draft{}, err
	}
	if in.Fee >= in.Amount {
		return ledger.Draft{}, shared.Validation("fee_amount", "fee must be less than amount").Reason("FEE_NOT_LESS_THAN_AMOUNT")
	}
	net := in.Amount - in.Fee
	var toVal, feeVal *shared.Amount
	if !env.IsBase(in.To) {
		if in.Revenue == nil {
			return ledger.Draft{}, shared.Validation("received_value", "valuation of the revenue is required").Reason("VALUE_REQUIRED")
		}
		parts, err := shared.Allocate(*in.Revenue, []shared.Quantity{net, in.Fee})
		if err != nil {
			return ledger.Draft{}, err
		}
		toVal, feeVal = &parts[0], &parts[1]
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationSale)
	d.BalanceTo, d.BalanceToLoss = shared.SysAssetSaleGain, shared.SysAssetSaleLoss
	var b lines
	b.add(ledger.Line{AccountID: in.To.ID, Qty: net, Value: toVal})
	if in.Fee > 0 {
		fee, err := env.override("fee_account_id", in.FeeAcc, shared.SysBankFeeExpense, shared.TypeExpense)
		if err != nil {
			return ledger.Draft{}, err
		}
		switch {
		case feeVal == nil:
			b.baseAmount(fee, in.Fee)
		case in.FeeAcc.ID != 0 && in.FeeAcc.CommodityID == in.To.CommodityID: // расход в валюте выручки
			b.add(ledger.Line{AccountID: fee, Qty: in.Fee, Value: feeVal})
		default:
			b.add(ledger.Line{AccountID: fee, Value: feeVal})
		}
	}
	if _, err := b.out(in.Source.ID, in.Qty); err != nil {
		return ledger.Draft{}, err
	}
	d.Lines = b.ls
	return d, nil
}
