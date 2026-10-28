package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// DebtInput — выдача, возврат, получение и погашение долга.
type DebtInput struct {
	Header Header // CounterpartyID обязателен
	Money  Account
	Debt   Account // долговой счёт: найден или автосоздан сценарием
	Amount shared.Quantity
	Value  *shared.Amount // оценка поступления денег (DebtCollect, DebtTake)
}

func (in DebtInput) check(role shared.AccountRole) error {
	if in.Header.CounterpartyID == 0 {
		return shared.Validation("op.counterparty_id", "the counterparty is required").Reason("REQUIRED")
	}
	if err := roleIn("money_account_id", in.Money, cashRoles...); err != nil {
		return err
	}
	if err := roleIn("debt_account_id", in.Debt, role); err != nil {
		return err
	}
	if in.Debt.CounterpartyID != 0 && in.Debt.CounterpartyID != in.Header.CounterpartyID {
		return shared.Validation("debt_account_id", "the debt account belongs to another counterparty").Reason("DEBT_ACCOUNT_OTHER_PARTY").With("account_id", int64(in.Debt.ID))
	}
	if err := sameCommodity("debt_account_id", in.Money, in.Debt); err != nil {
		return err
	}
	return positive("amount", in.Amount)
}

// DebtGive — M −amount / себест.; receivable(cp) +amount / перенос.
func DebtGive(_ Env, in DebtInput) (ledger.Draft, error) {
	if err := in.check(shared.RoleReceivable); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDebtGive)
	var b lines
	n, err := b.out(in.Money.ID, in.Amount)
	if err != nil {
		return ledger.Draft{}, err
	}
	b.carry(in.Debt.ID, in.Amount, n)
	d.Lines = b.ls
	return d, nil
}

// DebtCollect — M +amount / оценка; receivable(cp) −amount / себест.; разница — fx_gain / fx_loss.
func DebtCollect(_ Env, in DebtInput) (ledger.Draft, error) {
	if err := in.check(shared.RoleReceivable); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDebtCollect)
	balanceFx(&d)
	var b lines
	b.add(ledger.Line{AccountID: in.Money.ID, Qty: in.Amount, Value: in.Value})
	if _, err := b.out(in.Debt.ID, in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	d.Lines = b.ls
	return d, nil
}

// DebtTake — M +amount / оценка; payable(cp) −amount / перенос.
func DebtTake(_ Env, in DebtInput) (ledger.Draft, error) {
	if err := in.check(shared.RolePayable); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDebtTake)
	var b lines
	n := b.add(ledger.Line{AccountID: in.Money.ID, Qty: in.Amount, Value: in.Value})
	q, err := in.Amount.Neg()
	if err != nil {
		return ledger.Draft{}, err
	}
	b.carry(in.Debt.ID, q, n)
	d.Lines = b.ls
	return d, nil
}

// DebtRepay — payable(cp) +amount / себест.; M −amount / себест.; разница — fx_gain / fx_loss.
func DebtRepay(_ Env, in DebtInput) (ledger.Draft, error) {
	if err := in.check(shared.RolePayable); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDebtRepay)
	balanceFx(&d)
	var b lines
	b.add(ledger.Line{AccountID: in.Debt.ID, Qty: in.Amount})
	if _, err := b.out(in.Money.ID, in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	d.Lines = b.ls
	return d, nil
}

// DebtWriteOffInput — списание долга.
type DebtWriteOffInput struct {
	Header Header
	Debt   Account // receivable или payable
	Amount shared.Quantity
	Result Account // ID 0 = bad_debt_expense / debt_forgiven_income
}

// DebtWriteOff — receivable −amount / себест. ↔ bad_debt_expense; payable +amount / себест. ↔ debt_forgiven_income.
func DebtWriteOff(env Env, in DebtWriteOffInput) (ledger.Draft, error) {
	if err := roleIn("debt_account_id", in.Debt, shared.RoleReceivable, shared.RolePayable); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationDebtWriteOff)
	if d.CounterpartyID == 0 {
		d.CounterpartyID = in.Debt.CounterpartyID
	}
	var b lines
	var res shared.AccountID
	var err error
	if in.Debt.Role == shared.RoleReceivable {
		res, err = env.override("result_account_id", in.Result, shared.SysBadDebtExpense, shared.TypeExpense)
		if err != nil {
			return ledger.Draft{}, err
		}
		var n shared.LineNo
		n, err = b.out(in.Debt.ID, in.Amount)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(res, 0, n)
	} else {
		res, err = env.override("result_account_id", in.Result, shared.SysDebtForgivenIncome, shared.TypeIncome)
		if err != nil {
			return ledger.Draft{}, err
		}
		n := b.add(ledger.Line{AccountID: in.Debt.ID, Qty: in.Amount})
		b.carry(res, 0, n)
	}
	d.Lines = b.ls
	return d, nil
}
