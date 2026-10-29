package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// SalaryInput — зарплата: деньги на счёт, налог в расход, доход.
type SalaryInput struct {
	Header Header
	To     Account
	Amount shared.Quantity
	// Value — оценка зачисления; для счёта не в базовой валюте сценарий подставляет рыночную, если её не передал клиент.
	Value  *shared.Amount
	Tax    shared.Quantity // налог в базовой валюте
	Income Account         // ID 0 = salary_income
	TaxAcc Account         // ID 0 = tax_expense
}

// Salary — to +amount / оценка; tax_expense +tax; income −(value+tax) (счёт дохода в валюте to: qty −amount).
func Salary(env Env, in SalaryInput) (ledger.Draft, error) {
	if in.Header.CounterpartyID == 0 {
		return ledger.Draft{}, shared.Validation("op.counterparty_id", "the employer is required").Reason("REQUIRED")
	}
	if err := roleIn("to_account_id", in.To, shared.RoleCash, shared.RoleBank, shared.RoleDeposit); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	if err := nonNegative("tax_amount", in.Tax); err != nil {
		return ledger.Draft{}, err
	}
	value := shared.AmountOfBase(in.Amount)
	if !env.IsBase(in.To) {
		if in.Value == nil {
			return ledger.Draft{}, shared.Validation("value", "value is required for a foreign currency salary").Reason("VALUE_REQUIRED_FOREIGN")
		}
		value = *in.Value
	}
	gross, err := value.Add(shared.Amount(in.Tax))
	if err != nil {
		return ledger.Draft{}, err
	}
	income, err := env.override("income_account_id", in.Income, shared.SysSalaryIncome, shared.TypeIncome)
	if err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationSalary)
	var b lines
	b.add(ledger.Line{AccountID: in.To.ID, Qty: in.Amount, Value: in.Value})
	if in.Tax > 0 {
		var tax shared.AccountID
		tax, err = env.override("tax_account_id", in.TaxAcc, shared.SysTaxExpense, shared.TypeExpense)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.baseAmount(tax, in.Tax)
	}
	g, err := gross.Neg()
	if err != nil {
		return ledger.Draft{}, err
	}
	var q shared.Quantity // доход в базовой валюте: qty = value
	if in.Income.ID != 0 && !env.IsBase(in.Income) && in.Income.CommodityID == in.To.CommodityID {
		if q, err = in.Amount.Neg(); err != nil { // доход в валюте зачисления: qty = −amount, value включает налог
			return ledger.Draft{}, err
		}
	}
	b.add(ledger.Line{AccountID: income, Qty: q, Value: &g})
	d.Lines = b.ls
	return d, nil
}
