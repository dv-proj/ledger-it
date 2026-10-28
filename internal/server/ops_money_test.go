package server_test

import (
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// wantPosting проверяет проводку операции по счёту: qty / value.
func wantPosting(t *testing.T, tx *ledgerv1.Transaction, acc, qty, value int64) {
	t.Helper()
	p := posting(tx, acc)
	if p == nil || p.Qty != qty || p.Value != value {
		t.Fatalf("posting of account %d = %+v, want %d/%d (tx %+v)", acc, p, qty, value, tx.Postings)
	}
}

func (b *books) cp(code, name string) int64 {
	return must(b.dict.CreateCounterparty(b.ctx, &ledgerv1.CreateCounterpartyRequest{Code: code, Name: name, KindId: 4})).Id
}

func opcp(date int32, cp int64) *ledgerv1.OpBase {
	return &ledgerv1.OpBase{Date: date, CounterpartyId: cp}
}

func TestStage4SalaryIncome(t *testing.T) {
	b := newBooks(t)
	salary, taxes, other := b.byCode("INCOME|SALARY").Id, b.byCode("EXPENSE|TAXES").Id, b.byCode("INCOME|OTHER").Id
	boss := b.cp("ACME", "ООО Ромашка")

	_, err := b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: op(20261005), ToAccountId: b.card, Amount: 100})
	wantErr(t, err, "VALIDATION") // нет работодателя
	_, err = b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261005, boss), ToAccountId: b.card, Amount: 0})
	wantErr(t, err, "VALIDATION")
	_, err = b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261005, boss), ToAccountId: b.food, Amount: 100})
	wantErr(t, err, "VALIDATION") // роль расхода

	r := must(b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261005, boss), ToAccountId: b.card, Amount: 8_700_000, TaxAmount: 1_300_000}))
	tx := r.Transaction
	if tx.OperationType != "salary" || tx.CounterpartyId != boss || len(tx.Postings) != 3 {
		t.Fatalf("salary %+v", tx)
	}
	wantPosting(t, tx, b.card, 8_700_000, 8_700_000)
	wantPosting(t, tx, taxes, 1_300_000, 1_300_000)
	wantPosting(t, tx, salary, -10_000_000, -10_000_000)

	// валютная зарплата: оценка рыночная 90 → 900 000, налог 100 000 → доход −1 000 000
	_, err = b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261006, boss), ToAccountId: b.cash, Amount: 10_000})
	wantErr(t, err, "NO_PRICE")
	b.setPrice(b.usd, 20261001, 100, 9000)
	r = must(b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261006, boss), ToAccountId: b.cash, Amount: 10_000, TaxAmount: 100_000}))
	wantPosting(t, r.Transaction, b.cash, 10_000, 900_000)
	wantPosting(t, r.Transaction, taxes, 100_000, 100_000)
	wantPosting(t, r.Transaction, salary, -1_000_000, -1_000_000)
	// явная оценка
	r = must(b.op.Salary(b.ctx, &ledgerv1.SalaryRequest{Op: opcp(20261007, boss), ToAccountId: b.cash, Amount: 1_000, Value: v64(95_000)}))
	wantPosting(t, r.Transaction, b.cash, 1_000, 95_000)
	wantPosting(t, r.Transaction, salary, -95_000, -95_000)
	b.wantBal(b.cash, 11_000, 995_000)

	// Income
	_, err = b.op.Income(b.ctx, &ledgerv1.IncomeRequest{Op: op(20261008), ToAccountId: b.card, Amount: 10})
	wantErr(t, err, "VALIDATION") // нет счёта дохода
	_, err = b.op.Income(b.ctx, &ledgerv1.IncomeRequest{Op: op(20261008), ToAccountId: b.card, IncomeAccountId: b.food, Amount: 10})
	wantErr(t, err, "VALIDATION") // не доход
	r = must(b.op.Income(b.ctx, &ledgerv1.IncomeRequest{Op: op(20261008), ToAccountId: b.card, IncomeAccountId: other, Amount: 50_000}))
	wantPosting(t, r.Transaction, b.card, 50_000, 50_000)
	wantPosting(t, r.Transaction, other, -50_000, -50_000)
	r = must(b.op.Income(b.ctx, &ledgerv1.IncomeRequest{Op: op(20261009), ToAccountId: b.cash, IncomeAccountId: other, Amount: 200}))
	wantPosting(t, r.Transaction, b.cash, 200, 18_000)
	wantPosting(t, r.Transaction, other, -18_000, -18_000)
	r = must(b.op.Income(b.ctx, &ledgerv1.IncomeRequest{Op: op(20261009), ToAccountId: b.cash, IncomeAccountId: other, Amount: 200, Value: v64(19_000)}))
	wantPosting(t, r.Transaction, other, -19_000, -19_000)
}

func TestStage4Transfer(t *testing.T) {
	b := newBooks(t)
	fees := b.byCode("EXPENSE|FEES").Id
	money := b.byCode("ASSET|MONEY").Id
	card2 := b.account(money, "CARD2", "bank", 1)
	cash2 := b.account(money, "CASH2_USD", "cash", b.usd)
	b.opening(20261001, b.card, 1_000_000, nil)
	b.opening(20261001, b.cash, 10_000, v64(900_000))

	r := must(b.op.Transfer(b.ctx, &ledgerv1.TransferRequest{Op: op(20261002), FromAccountId: b.card, ToAccountId: card2, Amount: 300_000, FeeAmount: 3_000}))
	wantPosting(t, r.Transaction, b.card, -303_000, -303_000)
	wantPosting(t, r.Transaction, card2, 300_000, 300_000)
	wantPosting(t, r.Transaction, fees, 3_000, 3_000)

	// валюта: перевод 40 USD и комиссия 1 USD по средней себестоимости 90
	r = must(b.op.Transfer(b.ctx, &ledgerv1.TransferRequest{Op: op(20261003), FromAccountId: b.cash, ToAccountId: cash2, Amount: 4_000, FeeAmount: 100}))
	wantPosting(t, r.Transaction, cash2, 4_000, 360_000)
	wantPosting(t, r.Transaction, fees, 9_000, 9_000)
	if p := r.Transaction.Postings[0]; p.AccountId != b.cash || p.Qty != -4_000 || p.Value != -360_000 {
		t.Fatalf("from %+v", r.Transaction.Postings)
	}
	b.wantBal(b.cash, 5_900, 531_000)
	b.wantBal(cash2, 4_000, 360_000)

	_, err := b.op.Transfer(b.ctx, &ledgerv1.TransferRequest{Op: op(20261003), FromAccountId: b.card, ToAccountId: cash2, Amount: 1})
	wantErr(t, err, "COMMODITY_MISMATCH")
	_, err = b.op.Transfer(b.ctx, &ledgerv1.TransferRequest{Op: op(20261003), FromAccountId: b.card, ToAccountId: b.card, Amount: 1})
	wantErr(t, err, "VALIDATION")
	_, err = b.op.Transfer(b.ctx, &ledgerv1.TransferRequest{Op: op(20261003), FromAccountId: b.cash, ToAccountId: cash2, Amount: 100_000})
	wantErr(t, err, "INSUFFICIENT_QTY")
	// счёт комиссии не расход
	_, err = b.op.Transfer(b.ctx, &ledgerv1.TransferRequest{Op: op(20261003), FromAccountId: b.card, ToAccountId: card2, Amount: 1, FeeAmount: 1, FeeAccountId: b.card})
	wantErr(t, err, "VALIDATION")
}

func TestStage4Exchange(t *testing.T) {
	b := newBooks(t)
	fxGain, fxLoss := b.byCode("INCOME|FX_GAIN").Id, b.byCode("EXPENSE|FX_LOSS").Id
	fees := b.byCode("EXPENSE|FEES").Id
	b.opening(20261001, b.card, 2_000_000, nil)
	b.opening(20261001, b.cash, 10_000, v64(900_000)) // себестоимость 90

	// RUB → USD: перенос стоимости, разницы нет
	r := must(b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261002), FromAccountId: b.card, FromAmount: 960_000, ToAccountId: b.cash, ToAmount: 10_000}))
	wantPosting(t, r.Transaction, b.card, -960_000, -960_000)
	wantPosting(t, r.Transaction, b.cash, 10_000, 960_000)
	if len(r.Transaction.Postings) != 2 {
		t.Fatalf("postings %+v", r.Transaction.Postings)
	}
	b.wantBal(b.cash, 20_000, 1_860_000) // средняя 93

	// USD → RUB по 96 выше себестоимости 93: продаём 5 000 (50 USD), себестоимость 465 000, получаем 480 000 → fx_gain 15 000
	r = must(b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261003), FromAccountId: b.cash, FromAmount: 5_000, ToAccountId: b.card, ToAmount: 480_000}))
	wantPosting(t, r.Transaction, b.cash, -5_000, -465_000)
	wantPosting(t, r.Transaction, b.card, 480_000, 480_000)
	wantPosting(t, r.Transaction, fxGain, -15_000, -15_000)
	// по курсу ниже себестоимости: 5 000 USD (465 000) за 450 000 → fx_loss 15 000
	r = must(b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261004), FromAccountId: b.cash, FromAmount: 5_000, ToAccountId: b.card, ToAmount: 450_000}))
	wantPosting(t, r.Transaction, fxLoss, 15_000, 15_000)
	b.wantBal(b.cash, 10_000, 930_000)

	// комиссия в валюте from: 100 USD-центов по 93 = 9 300 в расход
	r = must(b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261005), FromAccountId: b.cash, FromAmount: 1_000, ToAccountId: b.card, ToAmount: 93_000, FeeAmount: 100}))
	wantPosting(t, r.Transaction, fees, 9_300, 9_300)
	if p := r.Transaction.Postings; p[0].Qty != -1_000 || p[0].Value != -93_000 || p[1].AccountId != b.card || p[2].Qty != -100 || p[2].Value != -9_300 {
		t.Fatalf("lines %+v", p)
	}
	for _, p := range r.Transaction.Postings {
		if p.AccountId == fxGain || p.AccountId == fxLoss {
			t.Fatalf("unexpected fx line %+v", r.Transaction.Postings)
		}
	}

	_, err := b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261005), FromAccountId: b.card, FromAmount: 1, ToAccountId: b.card, ToAmount: 1})
	wantErr(t, err, "COMMODITY_MISMATCH")
	_, err = b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261005), FromAccountId: b.card, FromAmount: 0, ToAccountId: b.cash, ToAmount: 1})
	wantErr(t, err, "VALIDATION")
	_, err = b.op.Exchange(b.ctx, &ledgerv1.ExchangeRequest{Op: op(20261005), FromAccountId: b.cash, FromAmount: 999_999, ToAccountId: b.card, ToAmount: 1})
	wantErr(t, err, "INSUFFICIENT_QTY")
}
