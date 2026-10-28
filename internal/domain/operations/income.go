package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// IncomeInput — прочий доход на счёт.
type IncomeInput struct {
	Header Header
	To     Account
	Income Account // обязателен
	Amount shared.Quantity
	Value  *shared.Amount // nil = по правилам движка (рынок для валюты)
}

// Income — to +amount / оценка; income −value (перенос).
func Income(env Env, in IncomeInput) (ledger.Draft, error) {
	if err := roleIn("to_account_id", in.To, moneyRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if in.Income.ID == 0 {
		return ledger.Draft{}, shared.Validation("income_account_id", "income_account_id is required").Reason("REQUIRED")
	}
	if in.Income.Type != shared.TypeIncome {
		return ledger.Draft{}, shared.Validation("income_account_id", "account must be of type income").Reason("ACCOUNT_WRONG_TYPE").With("type", "income")
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationIncome)
	var b lines
	n := b.add(ledger.Line{AccountID: in.To.ID, Qty: in.Amount, Value: in.Value})
	b.carry(in.Income.ID, 0, n)
	d.Lines = b.ls
	return d, nil
}
