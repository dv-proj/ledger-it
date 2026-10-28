package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

func TestStage4Deposits(t *testing.T) {
	b := newBooks(t)
	fxGain := b.byCode("INCOME|FX_GAIN").Id
	interest := b.byCode("INCOME|INTEREST").Id
	deps := b.byCode("ASSET|DEPOSITS").Id
	dep := b.account(deps, "DEP_RUB", "deposit", 1)
	depUSD := b.account(deps, "DEP_USD", "deposit", b.usd)
	b.opening(20261001, b.card, 2_000_000, nil)
	b.opening(20261001, b.cash, 10_000, v64(900_000))

	r := must(b.op.DepositPut(b.ctx, &ledgerv1.DepositMoveRequest{Op: op(20261002), DepositAccountId: dep, MoneyAccountId: b.card, Amount: 1_000_000}))
	wantPosting(t, r.Transaction, b.card, -1_000_000, -1_000_000)
	wantPosting(t, r.Transaction, dep, 1_000_000, 1_000_000)
	_, err := b.op.DepositPut(b.ctx, &ledgerv1.DepositMoveRequest{Op: op(20261002), DepositAccountId: depUSD, MoneyAccountId: b.card, Amount: 1})
	wantErr(t, err, "COMMODITY_MISMATCH")
	_, err = b.op.DepositPut(b.ctx, &ledgerv1.DepositMoveRequest{Op: op(20261002), DepositAccountId: b.card, MoneyAccountId: b.card, Amount: 1})
	wantErr(t, err, "VALIDATION")

	// проценты на счёт и капитализация
	r = must(b.op.DepositInterest(b.ctx, &ledgerv1.DepositInterestRequest{Op: op(20261030), DepositAccountId: dep, ToAccountId: b.card, Amount: 20_000}))
	wantPosting(t, r.Transaction, b.card, 20_000, 20_000)
	wantPosting(t, r.Transaction, interest, -20_000, -20_000)
	r = must(b.op.DepositInterest(b.ctx, &ledgerv1.DepositInterestRequest{Op: op(20261030), DepositAccountId: dep, Amount: 5_000}))
	wantPosting(t, r.Transaction, dep, 5_000, 5_000)
	wantPosting(t, r.Transaction, interest, -5_000, -5_000)
	b.wantBal(dep, 1_005_000, 1_005_000)

	r = must(b.op.DepositWithdraw(b.ctx, &ledgerv1.DepositMoveRequest{Op: op(20261031), DepositAccountId: dep, MoneyAccountId: b.card, Amount: 500_000}))
	wantPosting(t, r.Transaction, dep, -500_000, -500_000)
	wantPosting(t, r.Transaction, b.card, 500_000, 500_000)

	// валютный вклад: положили 100 USD (себестоимость 90), сняли при курсе 96 → оценка 9 600, fx_gain 600
	r = must(b.op.DepositPut(b.ctx, &ledgerv1.DepositMoveRequest{Op: op(20261005), DepositAccountId: depUSD, MoneyAccountId: b.cash, Amount: 10_000}))
	wantPosting(t, r.Transaction, depUSD, 10_000, 900_000)
	b.setPrice(b.usd, 20261020, 100, 9600)
	r = must(b.op.DepositWithdraw(b.ctx, &ledgerv1.DepositMoveRequest{Op: op(20261021), DepositAccountId: depUSD, MoneyAccountId: b.cash, Amount: 5_000}))
	wantPosting(t, r.Transaction, depUSD, -5_000, -450_000)
	wantPosting(t, r.Transaction, b.cash, 5_000, 480_000)
	wantPosting(t, r.Transaction, fxGain, -30_000, -30_000)
	// валютные проценты с явной оценкой
	r = must(b.op.DepositInterest(b.ctx, &ledgerv1.DepositInterestRequest{Op: op(20261022), DepositAccountId: depUSD, Amount: 100, Value: v64(9_700)}))
	wantPosting(t, r.Transaction, depUSD, 100, 9_700)
	wantPosting(t, r.Transaction, interest, -9_700, -9_700)
}

func TestStage4Loans(t *testing.T) {
	b := newBooks(t)
	fees := b.byCode("EXPENSE|FEES").Id
	loanInt := b.byCode("EXPENSE|LOAN_INTEREST").Id
	fxGain, fxLoss := b.byCode("INCOME|FX_GAIN").Id, b.byCode("EXPENSE|FX_LOSS").Id
	loans := b.byCode("LIAB|LOANS").Id
	loan := b.account(loans, "LOAN", "loan", 1)
	loanUSD := b.account(loans, "LOAN_USD", "loan", b.usd)
	b.opening(20261001, b.card, 1_000_000, nil)

	_, err := b.op.LoanReceive(b.ctx, &ledgerv1.LoanReceiveRequest{Op: op(20261002), LoanAccountId: b.card, ToAccountId: b.card, Amount: 1})
	wantErr(t, err, "VALIDATION")
	_, err = b.op.LoanReceive(b.ctx, &ledgerv1.LoanReceiveRequest{Op: op(20261002), LoanAccountId: loanUSD, ToAccountId: b.card, Amount: 1})
	wantErr(t, err, "COMMODITY_MISMATCH")

	r := must(b.op.LoanReceive(b.ctx, &ledgerv1.LoanReceiveRequest{Op: op(20261002), LoanAccountId: loan, ToAccountId: b.card, Amount: 5_000_000, FeeAmount: 50_000}))
	if p := r.Transaction.Postings; len(p) != 4 || p[0].Qty != 5_000_000 || p[1].AccountId != loan || p[1].Qty != -5_000_000 || p[1].Value != -5_000_000 ||
		p[2].AccountId != b.card || p[2].Qty != -50_000 {
		t.Fatalf("receive %+v", p)
	}
	wantPosting(t, r.Transaction, fees, 50_000, 50_000)
	b.wantBal(b.card, 5_950_000, 5_950_000)
	b.wantBal(loan, -5_000_000, -5_000_000)

	// пример: тело 2 000 000 + проценты 1 500 000
	r = must(b.op.LoanPayment(b.ctx, &ledgerv1.LoanPaymentRequest{Op: op(20261031), LoanAccountId: loan, FromAccountId: b.card, Principal: 2_000_000, Interest: 1_500_000}))
	wantPosting(t, r.Transaction, loan, 2_000_000, 2_000_000)
	wantPosting(t, r.Transaction, loanInt, 1_500_000, 1_500_000)
	wantPosting(t, r.Transaction, b.card, -3_500_000, -3_500_000)
	if len(r.Transaction.Postings) != 3 || r.Transaction.OperationType != "loan_payment" {
		t.Fatalf("payment %+v", r.Transaction)
	}
	b.wantBal(loan, -3_000_000, -3_000_000)
	r = must(b.op.LoanPayment(b.ctx, &ledgerv1.LoanPaymentRequest{Op: op(20261101), LoanAccountId: loan, FromAccountId: b.card, Principal: 100_000, Fee: 1_000}))
	wantPosting(t, r.Transaction, fees, 1_000, 1_000)
	wantPosting(t, r.Transaction, b.card, -101_000, -101_000)
	_, err = b.op.LoanPayment(b.ctx, &ledgerv1.LoanPaymentRequest{Op: op(20261101), LoanAccountId: loan, FromAccountId: b.card})
	wantErr(t, err, "VALIDATION")
	_, err = b.op.LoanPayment(b.ctx, &ledgerv1.LoanPaymentRequest{Op: op(20261101), LoanAccountId: loan, FromAccountId: b.card, Principal: 9_000_000})
	wantErr(t, err, "INSUFFICIENT_QTY")

	// начисление процентов
	r = must(b.op.LoanAccrueInterest(b.ctx, &ledgerv1.LoanAccrueInterestRequest{Op: op(20261130), LoanAccountId: loan, Amount: 25_000}))
	wantPosting(t, r.Transaction, loan, -25_000, -25_000)
	wantPosting(t, r.Transaction, loanInt, 25_000, 25_000)

	// валютный кредит: получен 1000 USD по рынку 90, платёж из USD с себестоимостью 95
	b.setPrice(b.usd, 20261001, 100, 9000)
	r = must(b.op.LoanReceive(b.ctx, &ledgerv1.LoanReceiveRequest{Op: op(20261003), LoanAccountId: loanUSD, ToAccountId: b.cash, Amount: 100_000}))
	wantPosting(t, r.Transaction, b.cash, 100_000, 9_000_000)
	wantPosting(t, r.Transaction, loanUSD, -100_000, -9_000_000)
	b.opening(20261004, b.cash, 10_000, v64(950_000)) // средняя по счёту: 9 950 000 / 110 000
	r = must(b.op.LoanAccrueInterest(b.ctx, &ledgerv1.LoanAccrueInterestRequest{Op: op(20261004), LoanAccountId: loanUSD, Amount: 1_000}))
	wantPosting(t, r.Transaction, loanUSD, -1_000, -90_000)
	wantPosting(t, r.Transaction, loanInt, 90_000, 90_000)
	b.wantBal(loanUSD, -101_000, -9_090_000)

	// платёж: тело 40 000 (долг: 40 000/101 000 × 9 090 000 = 3 600 000), проценты 1 000; всё со счёта cash
	r = must(b.op.LoanPayment(b.ctx, &ledgerv1.LoanPaymentRequest{Op: op(20261010), LoanAccountId: loanUSD, FromAccountId: b.cash, Principal: 40_000, Interest: 1_000}))
	wantPosting(t, r.Transaction, loanUSD, 40_000, 3_600_000)
	var sum int64
	for _, p := range r.Transaction.Postings {
		sum += p.Value
	}
	if sum != 0 {
		t.Fatalf("unbalanced %+v", r.Transaction.Postings)
	}
	if posting(r.Transaction, fxGain) == nil && posting(r.Transaction, fxLoss) == nil {
		t.Fatalf("expected an fx line %+v", r.Transaction.Postings)
	}
	if posting(r.Transaction, loanInt) == nil {
		t.Fatalf("no interest line %+v", r.Transaction.Postings)
	}
}
