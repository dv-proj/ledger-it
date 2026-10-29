package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Адаптеры финансовых операций (этап 4): proto → команды сценариев.

// idReader читает идентификаторы и количества запроса: первая ошибка запоминается.
type idReader struct{ err error }

func (r *idReader) acc(field string, v int64) shared.AccountID {
	a, err := id[shared.AccountID](field, v)
	if r.err == nil {
		r.err = err
	}
	return a
}

func (r *idReader) qty(field string, v int64) shared.Quantity {
	if v < 0 && r.err == nil {
		r.err = shared.Validation(field, "must not be negative").Reason("NOT_NEGATIVE")
	}
	return shared.Quantity(v)
}

// Salary — зарплата.
func (s *Operation) Salary(ctx context.Context, req *ledgerv1.SalaryRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Salary", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.SalaryCmd{OpBase: b, To: r.acc("to_account_id", req.GetToAccountId()), Income: r.acc("income_account_id",
		req.GetIncomeAccountId()),
		TaxAccount: r.acc("tax_account_id", req.GetTaxAccountId()), Amount: shared.Quantity(req.GetAmount()),
		Tax: r.qty("tax_amount", req.GetTaxAmount()), Value: amountPtr(req.Value)}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Salary(ctx, c)
	return call(res, err, txnResponse)
}

// Income — прочий доход.
func (s *Operation) Income(ctx context.Context, req *ledgerv1.IncomeRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Income", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.IncomeCmd{OpBase: b, To: r.acc("to_account_id", req.GetToAccountId()), Income: r.acc("income_account_id",
		req.GetIncomeAccountId()),
		Amount: shared.Quantity(req.GetAmount()), Value: amountPtr(req.Value)}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Income(ctx, c)
	return call(res, err, txnResponse)
}

// Transfer — перевод между своими счетами.
func (s *Operation) Transfer(ctx context.Context, req *ledgerv1.TransferRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Transfer", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.TransferCmd{OpBase: b, From: r.acc("from_account_id", req.GetFromAccountId()), To: r.acc("to_account_id",
		req.GetToAccountId()),
		FeeAccount: r.acc("fee_account_id", req.GetFeeAccountId()), Amount: shared.Quantity(req.GetAmount()), Fee: r.qty("fee_amount",
			req.GetFeeAmount())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Transfer(ctx, c)
	return call(res, err, txnResponse)
}

// Exchange — конвертация валют.
func (s *Operation) Exchange(ctx context.Context, req *ledgerv1.ExchangeRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.Exchange", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.ExchangeCmd{OpBase: b, From: r.acc("from_account_id", req.GetFromAccountId()), To: r.acc("to_account_id",
		req.GetToAccountId()),
		FeeAccount: r.acc("fee_account_id", req.GetFeeAccountId()), FromAmount: shared.Quantity(req.GetFromAmount()),
		ToAmount: shared.Quantity(req.GetToAmount()), Fee: r.qty("fee_amount", req.GetFeeAmount())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.Exchange(ctx, c)
	return call(res, err, txnResponse)
}

func debtCmd(method string, req *ledgerv1.DebtRequest) (commands.DebtCmd, error) {
	b, err := opBase(method, req)
	if err != nil {
		return commands.DebtCmd{}, err
	}
	var r idReader
	c := commands.DebtCmd{OpBase: b, Money: r.acc("money_account_id", req.GetMoneyAccountId()), Debt: r.acc("debt_account_id",
		req.GetDebtAccountId()),
		Amount: shared.Quantity(req.GetAmount()), Value: amountPtr(req.Value)}
	return c, r.err
}

// DebtGive — дал в долг.
func (s *Operation) DebtGive(ctx context.Context, req *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	c, err := debtCmd("Operation.DebtGive", req)
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.DebtGive(ctx, c)
	return call(res, err, txnResponse)
}

// DebtCollect — мне вернули долг.
func (s *Operation) DebtCollect(ctx context.Context, req *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	c, err := debtCmd("Operation.DebtCollect", req)
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.DebtCollect(ctx, c)
	return call(res, err, txnResponse)
}

// DebtTake — взял в долг.
func (s *Operation) DebtTake(ctx context.Context, req *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	c, err := debtCmd("Operation.DebtTake", req)
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.DebtTake(ctx, c)
	return call(res, err, txnResponse)
}

// DebtRepay — вернул долг.
func (s *Operation) DebtRepay(ctx context.Context, req *ledgerv1.DebtRequest) (*ledgerv1.TransactionResponse, error) {
	c, err := debtCmd("Operation.DebtRepay", req)
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.DebtRepay(ctx, c)
	return call(res, err, txnResponse)
}

// DebtWriteOff — списание долга.
func (s *Operation) DebtWriteOff(ctx context.Context, req *ledgerv1.DebtWriteOffRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.DebtWriteOff", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.DebtWriteOffCmd{OpBase: b, Debt: r.acc("debt_account_id", req.GetDebtAccountId()),
		Result: r.acc("result_account_id", req.GetResultAccountId()), Amount: shared.Quantity(req.GetAmount())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.DebtWriteOff(ctx, c)
	return call(res, err, txnResponse)
}

func depositMoveCmd(method string, req *ledgerv1.DepositMoveRequest) (commands.DepositMoveCmd, error) {
	b, err := opBase(method, req)
	if err != nil {
		return commands.DepositMoveCmd{}, err
	}
	var r idReader
	c := commands.DepositMoveCmd{OpBase: b, Deposit: r.acc("deposit_account_id", req.GetDepositAccountId()),
		Money: r.acc("money_account_id", req.GetMoneyAccountId()), Amount: shared.Quantity(req.GetAmount())}
	return c, r.err
}

// DepositPut — пополнение вклада.
func (s *Operation) DepositPut(ctx context.Context, req *ledgerv1.DepositMoveRequest) (*ledgerv1.TransactionResponse, error) {
	c, err := depositMoveCmd("Operation.DepositPut", req)
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.DepositPut(ctx, c)
	return call(res, err, txnResponse)
}

// DepositWithdraw — снятие со вклада.
func (s *Operation) DepositWithdraw(ctx context.Context, req *ledgerv1.DepositMoveRequest) (*ledgerv1.TransactionResponse, error) {
	c, err := depositMoveCmd("Operation.DepositWithdraw", req)
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := s.cmd.DepositWithdraw(ctx, c)
	return call(res, err, txnResponse)
}

// DepositInterest — проценты по вкладу.
func (s *Operation) DepositInterest(ctx context.Context, req *ledgerv1.DepositInterestRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.DepositInterest", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.DepositInterestCmd{OpBase: b, Deposit: r.acc("deposit_account_id", req.GetDepositAccountId()),
		To: r.acc("to_account_id", req.GetToAccountId()), Income: r.acc("income_account_id", req.GetIncomeAccountId()),
		Amount: shared.Quantity(req.GetAmount()), Value: amountPtr(req.Value)}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.DepositInterest(ctx, c)
	return call(res, err, txnResponse)
}

// LoanReceive — получение кредита.
func (s *Operation) LoanReceive(ctx context.Context, req *ledgerv1.LoanReceiveRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.LoanReceive", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.LoanReceiveCmd{OpBase: b, Loan: r.acc("loan_account_id", req.GetLoanAccountId()), To: r.acc("to_account_id",
		req.GetToAccountId()),
		FeeAccount: r.acc("fee_account_id", req.GetFeeAccountId()), Amount: shared.Quantity(req.GetAmount()), Fee: r.qty("fee_amount",
			req.GetFeeAmount())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.LoanReceive(ctx, c)
	return call(res, err, txnResponse)
}

// LoanPayment — платёж по кредиту.
func (s *Operation) LoanPayment(ctx context.Context, req *ledgerv1.LoanPaymentRequest) (*ledgerv1.TransactionResponse, error) {
	b, err := opBase("Operation.LoanPayment", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.LoanPaymentCmd{OpBase: b, Loan: r.acc("loan_account_id", req.GetLoanAccountId()), From: r.acc("from_account_id",
		req.GetFromAccountId()),
		InterestAccount: r.acc("interest_account_id", req.GetInterestAccountId()), FeeAccount: r.acc("fee_account_id", req.GetFeeAccountId()),
		Principal: r.qty("principal", req.GetPrincipal()), Interest: r.qty("interest", req.GetInterest()), Fee: r.qty("fee", req.GetFee())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.LoanPayment(ctx, c)
	return call(res, err, txnResponse)
}

// LoanAccrueInterest — начисление процентов по кредиту.
func (s *Operation) LoanAccrueInterest(ctx context.Context, req *ledgerv1.LoanAccrueInterestRequest) (*ledgerv1.TransactionResponse,
	error) {
	b, err := opBase("Operation.LoanAccrueInterest", req)
	if err != nil {
		return nil, mapErr(err)
	}
	var r idReader
	c := commands.LoanAccrueInterestCmd{OpBase: b, Loan: r.acc("loan_account_id", req.GetLoanAccountId()),
		InterestAccount: r.acc("interest_account_id", req.GetInterestAccountId()), Amount: shared.Quantity(req.GetAmount())}
	if r.err != nil {
		return nil, mapErr(r.err)
	}
	res, err := s.cmd.LoanAccrueInterest(ctx, c)
	return call(res, err, txnResponse)
}
