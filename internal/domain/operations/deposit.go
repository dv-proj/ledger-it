package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// DepositMoveInput — пополнение или снятие вклада.
type DepositMoveInput struct {
	Header  Header
	Deposit Account
	Money   Account
	Amount  shared.Quantity
}

func (in DepositMoveInput) check() error {
	if err := roleIn("deposit_account_id", in.Deposit, shared.RoleDeposit, shared.RoleInvestment); err != nil {
		return err
	}
	if err := roleIn("money_account_id", in.Money, cashRoles...); err != nil {
		return err
	}
	if err := sameCommodity("money_account_id", in.Deposit, in.Money); err != nil {
		return err
	}
	return positive("amount", in.Amount)
}

// DepositPut — M −amount / себест.; deposit +amount / перенос.
func DepositPut(_ Env, in DepositMoveInput) (ledger.Draft, error) {
	if err := in.check(); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDepositPut)
	var b lines
	n, err := b.out(in.Money.ID, in.Amount)
	if err != nil {
		return ledger.Draft{}, err
	}
	b.carry(in.Deposit.ID, in.Amount, n)
	d.Lines = b.ls
	return d, nil
}

// DepositWithdraw — M +amount / оценка (рынок); deposit −amount / себест.; разница — fx_gain / fx_loss.
func DepositWithdraw(_ Env, in DepositMoveInput) (ledger.Draft, error) {
	if err := in.check(); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDepositWithdraw)
	balanceFx(&d)
	var b lines
	b.add(ledger.Line{AccountID: in.Money.ID, Qty: in.Amount})
	if _, err := b.out(in.Deposit.ID, in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	d.Lines = b.ls
	return d, nil
}

// DepositInterestInput — проценты по вкладу.
type DepositInterestInput struct {
	Header  Header
	Deposit Account
	To      Account // ID 0 = капитализация на сам вклад
	Amount  shared.Quantity
	Value   *shared.Amount
	Income  Account // ID 0 = interest_income
}

// DepositInterest — to (или deposit) +amount / оценка; interest_income −value.
func DepositInterest(env Env, in DepositInterestInput) (ledger.Draft, error) {
	if err := roleIn("deposit_account_id", in.Deposit, shared.RoleDeposit, shared.RoleInvestment); err != nil {
		return ledger.Draft{}, err
	}
	to := in.Deposit
	if in.To.ID != 0 {
		if err := roleIn("to_account_id", in.To, moneyRoles...); err != nil {
			return ledger.Draft{}, err
		}
		if err := sameCommodity("to_account_id", in.Deposit, in.To); err != nil {
			return ledger.Draft{}, err
		}
		to = in.To
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	income, err := env.override("income_account_id", in.Income, shared.SysInterestIncome, shared.TypeIncome)
	if err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDepositInterest)
	var b lines
	n := b.add(ledger.Line{AccountID: to.ID, Qty: in.Amount, Value: in.Value})
	b.carry(income, 0, n)
	d.Lines = b.ls
	return d, nil
}
