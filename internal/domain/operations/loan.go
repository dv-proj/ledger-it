package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// LoanReceiveInput — получение кредита.
type LoanReceiveInput struct {
	Header Header
	Loan   Account
	To     Account
	Amount shared.Quantity
	Fee    shared.Quantity // списывается со счёта зачисления
	FeeAcc Account         // ID 0 = bank_fee_expense
}

// LoanReceive — to +amount / оценка; loan −amount / перенос; комиссия: to −fee / себест., bank_fee_expense +fee.
func LoanReceive(env Env, in LoanReceiveInput) (ledger.Draft, error) {
	if err := roleIn("loan_account_id", in.Loan, shared.RoleLoan); err != nil {
		return ledger.Draft{}, err
	}
	if err := roleIn("to_account_id", in.To, cashRoles...); err != nil {
		return ledger.Draft{}, err
	}
	if err := sameCommodity("to_account_id", in.Loan, in.To); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	if err := nonNegative("fee_amount", in.Fee); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationLoanReceive)
	var b lines
	n := b.add(ledger.Line{AccountID: in.To.ID, Qty: in.Amount})
	q, err := in.Amount.Neg()
	if err != nil {
		return ledger.Draft{}, err
	}
	b.carry(in.Loan.ID, q, n)
	if in.Fee > 0 {
		var fee shared.AccountID
		fee, err = env.override("fee_account_id", in.FeeAcc, shared.SysBankFeeExpense, shared.TypeExpense)
		if err != nil {
			return ledger.Draft{}, err
		}
		var nf shared.LineNo
		nf, err = b.out(in.To.ID, in.Fee)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(fee, 0, nf)
	}
	d.Lines = b.ls
	return d, nil
}

// LoanPaymentInput — платёж по кредиту.
type LoanPaymentInput struct {
	Header      Header
	Loan        Account
	From        Account
	Principal   shared.Quantity
	Interest    shared.Quantity
	Fee         shared.Quantity
	InterestAcc Account // ID 0 = loan_interest_expense
	FeeAcc      Account // ID 0 = bank_fee_expense
}

// LoanPayment — loan +principal / себест.; loan_interest_expense +interest; bank_fee_expense +fee;
// from −(principal+interest+fee) / себест.; разница — fx_gain / fx_loss. В базовой валюте списание одной строкой;
// в иностранной — отдельной строкой на каждую часть, проценты и комиссия переносят себестоимость своей доли.
func LoanPayment(env Env, in LoanPaymentInput) (ledger.Draft, error) {
	total, interest, fee, err := in.resolve(env)
	if err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationLoanPayment)
	balanceFx(&d)
	var b lines
	if env.IsBase(in.From) {
		err = in.baseLines(&b, interest, fee, total)
	} else {
		err = in.foreignLines(&b, interest, fee)
	}
	if err != nil {
		return ledger.Draft{}, err
	}
	d.Lines = b.ls
	return d, nil
}

// resolve проверяет входные данные и возвращает общую сумму и счета процентов и комиссии.
func (in LoanPaymentInput) resolve(env Env) (total shared.Quantity, interest, fee shared.AccountID, err error) {
	if err = roleIn("loan_account_id", in.Loan, shared.RoleLoan); err != nil {
		return 0, 0, 0, err
	}
	if err = roleIn("from_account_id", in.From, cashRoles...); err != nil {
		return 0, 0, 0, err
	}
	if err = sameCommodity("from_account_id", in.Loan, in.From); err != nil {
		return 0, 0, 0, err
	}
	for _, f := range []struct {
		name string
		q    shared.Quantity
	}{{"principal", in.Principal}, {"interest", in.Interest}, {"fee", in.Fee}} {
		if err = nonNegative(f.name, f.q); err != nil {
			return 0, 0, 0, err
		}
	}
	if total, err = sumQty(in.Principal, in.Interest, in.Fee); err != nil {
		return 0, 0, 0, err
	}
	if total == 0 {
		return 0, 0, 0, shared.Validation("principal", "principal, interest or fee must be greater than zero")
	}
	if in.Interest > 0 {
		if interest, err = env.override("interest_account_id", in.InterestAcc, shared.SysLoanInterestExpense, shared.TypeExpense); err != nil {
			return 0, 0, 0, err
		}
	}
	if in.Fee > 0 {
		if fee, err = env.override("fee_account_id", in.FeeAcc, shared.SysBankFeeExpense, shared.TypeExpense); err != nil {
			return 0, 0, 0, err
		}
	}
	return total, interest, fee, nil
}

// baseLines — платёж с счёта в базовой валюте: строки частей и одно списание суммы.
func (in LoanPaymentInput) baseLines(b *lines, interest, fee shared.AccountID, total shared.Quantity) error {
	if in.Principal > 0 {
		b.add(ledger.Line{AccountID: in.Loan.ID, Qty: in.Principal})
	}
	if in.Interest > 0 {
		b.add(ledger.Line{AccountID: interest, Qty: in.Interest})
	}
	if in.Fee > 0 {
		b.add(ledger.Line{AccountID: fee, Qty: in.Fee})
	}
	_, err := b.out(in.From.ID, total)
	return err
}

// foreignLines — платёж с счёта в иностранной валюте: отдельное списание на каждую часть.
func (in LoanPaymentInput) foreignLines(b *lines, interest, fee shared.AccountID) error {
	if in.Principal > 0 {
		if _, err := b.out(in.From.ID, in.Principal); err != nil {
			return err
		}
		b.add(ledger.Line{AccountID: in.Loan.ID, Qty: in.Principal})
	}
	for _, p := range []struct {
		acc shared.AccountID
		q   shared.Quantity
	}{{interest, in.Interest}, {fee, in.Fee}} {
		if p.q == 0 {
			continue
		}
		n, err := b.out(in.From.ID, p.q)
		if err != nil {
			return err
		}
		b.carry(p.acc, 0, n)
	}
	return nil
}

// LoanAccrueInterestInput — начисление процентов по кредиту.
type LoanAccrueInterestInput struct {
	Header   Header
	Loan     Account
	Amount   shared.Quantity
	Interest Account // ID 0 = loan_interest_expense
}

// LoanAccrueInterest — loan −amount / оценка; loan_interest_expense +value (перенос).
func LoanAccrueInterest(env Env, in LoanAccrueInterestInput) (ledger.Draft, error) {
	if err := roleIn("loan_account_id", in.Loan, shared.RoleLoan); err != nil {
		return ledger.Draft{}, err
	}
	if err := positive("amount", in.Amount); err != nil {
		return ledger.Draft{}, err
	}
	exp, err := env.override("interest_account_id", in.Interest, shared.SysLoanInterestExpense, shared.TypeExpense)
	if err != nil {
		return ledger.Draft{}, err
	}
	q, err := in.Amount.Neg()
	if err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationLoanInterestAccrual)
	var b lines
	n := b.add(ledger.Line{AccountID: in.Loan.ID, Qty: q})
	b.carry(exp, 0, n)
	d.Lines = b.ls
	return d, nil
}
