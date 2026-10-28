package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// TransferInput — перевод между своими счетами одной commodity.
type TransferInput struct {
	Header   Header
	From, To Account
	Amount   shared.Quantity
	Fee      shared.Quantity // дополнительное списание с From
	FeeAcc   Account         // ID 0 = bank_fee_expense
}

// Transfer — from −(amount+fee) / себест.; to +amount / перенос; fee-расход получает остаток стоимости.
// Для счёта в иностранной валюте списание разбито на две строки (перевод и комиссия), чтобы каждая часть
// получила свою долю себестоимости; в базовой валюте — одна строка −(amount+fee).
func Transfer(env Env, in TransferInput) (ledger.Draft, error) {
	if err := roleIn("from_account_id", in.From, moneyRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if err := roleIn("to_account_id", in.To, moneyRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if in.From.ID == in.To.ID {
		return ledger.Draft{}, shared.Validation("to_account_id", "source and destination accounts must differ").Reason("SAME_ACCOUNT_TRANSFER")
	}
	if err := sameCommodity("to_account_id", in.From, in.To); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	if err := nonNegative("fee_amount", in.Fee); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationTransfer)
	var b lines
	if in.Fee == 0 {
		n, err := b.out(in.From.ID, in.Amount)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(in.To.ID, in.Amount, n)
		d.Lines = b.ls
		return d, nil
	}
	fee, err := env.override("fee_account_id", in.FeeAcc, shared.SysBankFeeExpense, shared.TypeExpense)
	if err != nil {
		return ledger.Draft{}, err
	}
	if env.IsBase(in.From) {
		var total shared.Quantity
		total, err = sumQty(in.Amount, in.Fee)
		if err != nil {
			return ledger.Draft{}, err
		}
		var n shared.LineNo
		n, err = b.out(in.From.ID, total)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(in.To.ID, in.Amount, n)
		b.baseAmount(fee, in.Fee)
		d.Lines = b.ls
		return d, nil
	}
	n, err := b.out(in.From.ID, in.Amount)
	if err != nil {
		return ledger.Draft{}, err
	}
	b.carry(in.To.ID, in.Amount, n)
	nf, err := b.out(in.From.ID, in.Fee)
	if err != nil {
		return ledger.Draft{}, err
	}
	b.carry(fee, 0, nf)
	d.Lines = b.ls
	return d, nil
}
