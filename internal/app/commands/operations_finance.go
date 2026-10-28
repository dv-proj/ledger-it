package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/operations"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Сценарии финансовых операций (domain/operations/README.md): загрузка счетов → построитель operations.* → PostingService.

// result — результат построителя без дополнительных предупреждений.
func result(d ledger.Draft, err error) (ledger.Draft, []shared.Warning, error) { return d, nil, err }

// optAccount загружает необязательный счёт-замену; id = 0 → пустой Account (используется счёт по умолчанию).
func optAccount(ctx context.Context, r app.Repositories, field string, id shared.AccountID) (operations.Account, error) {
	if id == 0 {
		return operations.Account{}, nil
	}
	a, err := account(ctx, r, field, id)
	if err != nil {
		return operations.Account{}, err
	}
	return operations.AccountOf(a), nil
}

// opAccount загружает обязательный счёт операции.
func opAccount(ctx context.Context, r app.Repositories, field string, id shared.AccountID) (operations.Account, error) {
	a, err := account(ctx, r, field, id)
	if err != nil {
		return operations.Account{}, err
	}
	return operations.AccountOf(a), nil
}

// debtAccount возвращает долговой счёт: заданный (id ≠ 0) или найденный/автосозданный по роли, контрагенту и commodity.
func debtAccount(ctx context.Context, r app.Repositories, o *Operations, role shared.AccountRole, cp shared.CounterpartyID,
	c shared.CommodityID, id shared.AccountID) (operations.Account, error) {
	if id != 0 {
		return opAccount(ctx, r, "debt_account_id", id)
	}
	if cp == 0 {
		return operations.Account{}, shared.Validation("op.counterparty_id", "the counterparty is required").Reason("REQUIRED")
	}
	st, err := app.RequireInit(ctx, r)
	if err != nil {
		return operations.Account{}, err
	}
	a, err := autoAccounts(r, st, o.clock.Now()).DebtAccount(ctx, role, cp, c)
	if err != nil {
		return operations.Account{}, err
	}
	return operations.AccountOf(a), nil
}

// marketValue — рыночная оценка qty в базовой валюте; nil для базовой валюты счёта.
func marketValue(ctx context.Context, r app.Repositories, env operations.Env, a operations.Account, d shared.Date,
	qty shared.Quantity) (*shared.Amount, error) {
	if env.IsBase(a) {
		return nil, nil //nolint:nilnil // nil — «оценка не нужна»
	}
	p, err := r.Prices().Latest(ctx, a.CommodityID, d)
	if err != nil {
		return nil, err
	}
	v, err := p.ValueOf(qty)
	return &v, err
}

// limitDebt не даёт уменьшить долг в базовой валюте больше остатка (для иностранных валют это делает движок:
// INSUFFICIENT_QTY по средней себестоимости).
func limitDebt(ctx context.Context, r app.Repositories, env operations.Env, a operations.Account, d shared.Date,
	amount shared.Quantity) error {
	if !env.IsBase(a) || amount <= 0 || (a.Role != shared.RoleReceivable && a.Role != shared.RolePayable && a.Role != shared.RoleLoan) {
		return nil
	}
	b, err := r.Balances().BalanceAt(ctx, a.ID, d)
	if err != nil {
		return err
	}
	avail := b.Qty
	if a.Type == shared.TypeLiability {
		avail = -avail
	}
	if amount > avail {
		return shared.NewError(shared.NameInsufficientQty, "amount %d exceeds the debt %d", amount, avail).Reason("DEBT_EXCEEDED").With("amount", int64(amount)).With("debt", int64(avail)).
			With("field", "amount").With("account_id", int64(a.ID)).With("balance_qty", int64(b.Qty))
	}
	return nil
}

// SalaryCmd — зарплата.
type SalaryCmd struct {
	OpBase
	To, Income, TaxAccount shared.AccountID
	Amount, Tax            shared.Quantity
	Value                  *shared.Amount
}

// Salary проводит зарплату.
func (o *Operations) Salary(ctx context.Context, c SalaryCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		to, err := opAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		in := operations.SalaryInput{Header: c.Header, To: to, Amount: c.Amount, Value: c.Value, Tax: c.Tax}
		if in.Value == nil && c.Amount > 0 {
			if in.Value, err = marketValue(ctx, r, env, to, c.Header.Date, c.Amount); err != nil {
				return result(ledger.Draft{}, err)
			}
		}
		if in.Income, err = optAccount(ctx, r, "income_account_id", c.Income); err != nil {
			return result(ledger.Draft{}, err)
		}
		if in.TaxAcc, err = optAccount(ctx, r, "tax_account_id", c.TaxAccount); err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.Salary(env, in))
	})
}

// IncomeCmd — прочий доход.
type IncomeCmd struct {
	OpBase
	To, Income shared.AccountID
	Amount     shared.Quantity
	Value      *shared.Amount
}

// Income проводит прочий доход.
func (o *Operations) Income(ctx context.Context, c IncomeCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		to, err := opAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		inc, err := opAccount(ctx, r, "income_account_id", c.Income)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.Income(env, operations.IncomeInput{Header: c.Header, To: to, Income: inc, Amount: c.Amount, Value: c.Value}))
	})
}

// TransferCmd — перевод между своими счетами.
type TransferCmd struct {
	OpBase
	From, To, FeeAccount shared.AccountID
	Amount, Fee          shared.Quantity
}

// Transfer проводит перевод между своими счетами.
func (o *Operations) Transfer(ctx context.Context, c TransferCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		from, err := opAccount(ctx, r, "from_account_id", c.From)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		to, err := opAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		fee, err := optAccount(ctx, r, "fee_account_id", c.FeeAccount)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.Transfer(env, operations.TransferInput{Header: c.Header, From: from, To: to, Amount: c.Amount, Fee: c.Fee,
			FeeAcc: fee}))
	})
}

// ExchangeCmd — конвертация валют.
type ExchangeCmd struct {
	OpBase
	From, To, FeeAccount shared.AccountID
	FromAmount, ToAmount shared.Quantity
	Fee                  shared.Quantity
}

// Exchange проводит конвертацию валют.
func (o *Operations) Exchange(ctx context.Context, c ExchangeCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		from, err := opAccount(ctx, r, "from_account_id", c.From)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		to, err := opAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		fee, err := optAccount(ctx, r, "fee_account_id", c.FeeAccount)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.Exchange(env, operations.ExchangeInput{Header: c.Header, From: from, To: to,
			FromAmount: c.FromAmount, ToAmount: c.ToAmount, Fee: c.Fee, FeeAcc: fee}))
	})
}

// DebtCmd — выдача, возврат, получение и погашение долга.
type DebtCmd struct {
	OpBase
	Money, Debt shared.AccountID
	Amount      shared.Quantity
	Value       *shared.Amount
}

// debt — общий сценарий Debt*: денежный счёт, долговой счёт (авто) → построитель.
func (o *Operations) debt(ctx context.Context, c DebtCmd, role shared.AccountRole, op shared.OperationType,
	build func(operations.Env, operations.DebtInput) (ledger.Draft, error)) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		money, err := opAccount(ctx, r, "money_account_id", c.Money)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		debt, err := debtAccount(ctx, r, o, role, c.Header.CounterpartyID, money.CommodityID, c.Debt)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		if role == shared.RoleReceivable && op == shared.OperationDebtCollect || role == shared.RolePayable && op == shared.OperationDebtRepay {
			if err = limitDebt(ctx, r, env, debt, c.Header.Date, c.Amount); err != nil {
				return result(ledger.Draft{}, err)
			}
		}
		return result(build(env, operations.DebtInput{Header: c.Header, Money: money, Debt: debt, Amount: c.Amount, Value: c.Value}))
	})
}

// DebtGive — дал в долг.
func (o *Operations) DebtGive(ctx context.Context, c DebtCmd) (ledger.Result, error) {
	return o.debt(ctx, c, shared.RoleReceivable, shared.OperationDebtGive, operations.DebtGive)
}

// DebtCollect — мне вернули долг.
func (o *Operations) DebtCollect(ctx context.Context, c DebtCmd) (ledger.Result, error) {
	return o.debt(ctx, c, shared.RoleReceivable, shared.OperationDebtCollect, operations.DebtCollect)
}

// DebtTake — взял в долг.
func (o *Operations) DebtTake(ctx context.Context, c DebtCmd) (ledger.Result, error) {
	return o.debt(ctx, c, shared.RolePayable, shared.OperationDebtTake, operations.DebtTake)
}

// DebtRepay — вернул долг.
func (o *Operations) DebtRepay(ctx context.Context, c DebtCmd) (ledger.Result, error) {
	return o.debt(ctx, c, shared.RolePayable, shared.OperationDebtRepay, operations.DebtRepay)
}

// DebtWriteOffCmd — списание долга.
type DebtWriteOffCmd struct {
	OpBase
	Debt, Result shared.AccountID
	Amount       shared.Quantity
}

// DebtWriteOff списывает долг.
func (o *Operations) DebtWriteOff(ctx context.Context, c DebtWriteOffCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		debt, err := opAccount(ctx, r, "debt_account_id", c.Debt)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		if err = limitDebt(ctx, r, env, debt, c.Header.Date, c.Amount); err != nil {
			return result(ledger.Draft{}, err)
		}
		res, err := optAccount(ctx, r, "result_account_id", c.Result)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.DebtWriteOff(env, operations.DebtWriteOffInput{Header: c.Header, Debt: debt, Amount: c.Amount, Result: res}))
	})
}

// DepositMoveCmd — пополнение или снятие вклада.
type DepositMoveCmd struct {
	OpBase
	Deposit, Money shared.AccountID
	Amount         shared.Quantity
}

func (o *Operations) depositMove(ctx context.Context, c DepositMoveCmd,
	build func(operations.Env, operations.DepositMoveInput) (ledger.Draft, error)) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		dep, err := opAccount(ctx, r, "deposit_account_id", c.Deposit)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		money, err := opAccount(ctx, r, "money_account_id", c.Money)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(build(env, operations.DepositMoveInput{Header: c.Header, Deposit: dep, Money: money, Amount: c.Amount}))
	})
}

// DepositPut пополняет вклад.
func (o *Operations) DepositPut(ctx context.Context, c DepositMoveCmd) (ledger.Result, error) {
	return o.depositMove(ctx, c, operations.DepositPut)
}

// DepositWithdraw снимает деньги со вклада.
func (o *Operations) DepositWithdraw(ctx context.Context, c DepositMoveCmd) (ledger.Result, error) {
	return o.depositMove(ctx, c, operations.DepositWithdraw)
}

// DepositInterestCmd — проценты по вкладу.
type DepositInterestCmd struct {
	OpBase
	Deposit, To, Income shared.AccountID
	Amount              shared.Quantity
	Value               *shared.Amount
}

// DepositInterest начисляет проценты по вкладу.
func (o *Operations) DepositInterest(ctx context.Context, c DepositInterestCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		dep, err := opAccount(ctx, r, "deposit_account_id", c.Deposit)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		to, err := optAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		inc, err := optAccount(ctx, r, "income_account_id", c.Income)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.DepositInterest(env, operations.DepositInterestInput{Header: c.Header, Deposit: dep, To: to,
			Amount: c.Amount, Value: c.Value, Income: inc}))
	})
}

// LoanReceiveCmd — получение кредита.
type LoanReceiveCmd struct {
	OpBase
	Loan, To, FeeAccount shared.AccountID
	Amount, Fee          shared.Quantity
}

// LoanReceive проводит получение кредита.
func (o *Operations) LoanReceive(ctx context.Context, c LoanReceiveCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		loan, err := opAccount(ctx, r, "loan_account_id", c.Loan)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		to, err := opAccount(ctx, r, "to_account_id", c.To)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		fee, err := optAccount(ctx, r, "fee_account_id", c.FeeAccount)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.LoanReceive(env, operations.LoanReceiveInput{Header: c.Header, Loan: loan, To: to, Amount: c.Amount,
			Fee: c.Fee, FeeAcc: fee}))
	})
}

// LoanPaymentCmd — платёж по кредиту.
type LoanPaymentCmd struct {
	OpBase
	Loan, From, InterestAccount, FeeAccount shared.AccountID
	Principal, Interest, Fee                shared.Quantity
}

// LoanPayment проводит платёж по кредиту.
func (o *Operations) LoanPayment(ctx context.Context, c LoanPaymentCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		loan, err := opAccount(ctx, r, "loan_account_id", c.Loan)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		from, err := opAccount(ctx, r, "from_account_id", c.From)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		if err = limitDebt(ctx, r, env, loan, c.Header.Date, c.Principal); err != nil {
			return result(ledger.Draft{}, err)
		}
		ia, err := optAccount(ctx, r, "interest_account_id", c.InterestAccount)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		fa, err := optAccount(ctx, r, "fee_account_id", c.FeeAccount)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.LoanPayment(env, operations.LoanPaymentInput{Header: c.Header, Loan: loan, From: from,
			Principal: c.Principal, Interest: c.Interest, Fee: c.Fee, InterestAcc: ia, FeeAcc: fa}))
	})
}

// LoanAccrueInterestCmd — начисление процентов по кредиту.
type LoanAccrueInterestCmd struct {
	OpBase
	Loan, InterestAccount shared.AccountID
	Amount                shared.Quantity
}

// LoanAccrueInterest начисляет проценты по кредиту.
func (o *Operations) LoanAccrueInterest(ctx context.Context, c LoanAccrueInterestCmd) (ledger.Result, error) {
	return o.post(ctx, c.OpBase, func(ctx context.Context, r app.Repositories, env operations.Env) (ledger.Draft, []shared.Warning, error) {
		loan, err := opAccount(ctx, r, "loan_account_id", c.Loan)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		ia, err := optAccount(ctx, r, "interest_account_id", c.InterestAccount)
		if err != nil {
			return result(ledger.Draft{}, err)
		}
		return result(operations.LoanAccrueInterest(env, operations.LoanAccrueInterestInput{Header: c.Header, Loan: loan, Amount: c.Amount,
			Interest: ia}))
	})
}
