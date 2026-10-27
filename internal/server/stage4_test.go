package server_test

import (
	"fmt"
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
	return must(b.dict.CreateCounterparty(b.ctx, &ledgerv1.CreateCounterpartyRequest{Code: code, Name: name, Kind: "Private person"})).Id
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

func TestStage4Debts(t *testing.T) {
	b := newBooks(t)
	fxGain := b.byCode("INCOME|FX_GAIN").Id
	badDebt, forgiven := b.byCode("EXPENSE|BAD_DEBT").Id, b.byCode("INCOME|FORGIVEN").Id
	recv, pay := b.byCode("ASSET|RECEIVABLE"), b.byCode("LIAB|PAYABLE")
	ivan := b.cp("IVAN", "Иван")
	b.opening(20261001, b.card, 1_000_000, nil)
	b.opening(20261001, b.cash, 10_000, v64(900_000))

	_, err := b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: op(20261002), MoneyAccountId: b.card, Amount: 1})
	wantErr(t, err, "VALIDATION") // нет контрагента

	// выдача в RUB: автосчёт Debts_<id>_RUB прямо в «Мне должны»
	r := must(b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261002, ivan), MoneyAccountId: b.card, Amount: 100_000}))
	var rub int64
	for _, p := range r.Transaction.Postings {
		if p.AccountId != b.card {
			rub = p.AccountId
		}
	}
	a := must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: rub}))
	if a.ParentId != recv.Id || a.Code != fmt.Sprintf("Debts_%d_RUB", ivan) || a.Name != "Иван (RUB)" || !a.IsAuto || a.Role != "receivable" || a.CounterpartyId != ivan {
		t.Fatalf("auto account %+v", a)
	}
	wantPosting(t, r.Transaction, b.card, -100_000, -100_000)
	wantPosting(t, r.Transaction, rub, 100_000, 100_000)

	// повторная выдача использует тот же счёт; USD — отдельный счёт того же контрагента
	r = must(b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261003, ivan), MoneyAccountId: b.card, Amount: 20_000}))
	wantPosting(t, r.Transaction, rub, 20_000, 20_000)
	r = must(b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261003, ivan), MoneyAccountId: b.cash, Amount: 5_000}))
	wantPosting(t, r.Transaction, b.cash, -5_000, -450_000)
	var usd int64
	for _, p := range r.Transaction.Postings {
		if p.AccountId != b.cash {
			usd = p.AccountId
			if p.Qty != 5_000 || p.Value != 450_000 {
				t.Fatalf("usd debt %+v", p)
			}
		}
	}
	au := must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: usd}))
	if usd == rub || au.ParentId != recv.Id || au.Code != fmt.Sprintf("Debts_%d_USD", ivan) || au.CommodityId != b.usd {
		t.Fatalf("usd account %+v", au)
	}
	b.wantBal(rub, 120_000, 120_000)

	// явный долговой счёт другой commodity → COMMODITY_MISMATCH
	_, err = b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261004, ivan), MoneyAccountId: b.card, Amount: 1, DebtAccountId: usd})
	wantErr(t, err, "COMMODITY_MISMATCH")

	// возврат: RUB без разницы; USD по 96 при себестоимости 90 → fx_gain
	r = must(b.op.DebtCollect(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261010, ivan), MoneyAccountId: b.card, Amount: 50_000}))
	wantPosting(t, r.Transaction, b.card, 50_000, 50_000)
	wantPosting(t, r.Transaction, rub, -50_000, -50_000)
	if len(r.Transaction.Postings) != 2 {
		t.Fatalf("collect %+v", r.Transaction.Postings)
	}
	b.setPrice(b.usd, 20261010, 100, 9600)
	r = must(b.op.DebtCollect(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261010, ivan), MoneyAccountId: b.cash, Amount: 2_000}))
	wantPosting(t, r.Transaction, b.cash, 2_000, 192_000)
	wantPosting(t, r.Transaction, usd, -2_000, -180_000)
	wantPosting(t, r.Transaction, fxGain, -12_000, -12_000)
	_, err = b.op.DebtCollect(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261011, ivan), MoneyAccountId: b.card, Amount: 70_001})
	wantErr(t, err, "INSUFFICIENT_QTY")

	// списание остатка долга
	r = must(b.op.DebtWriteOff(b.ctx, &ledgerv1.DebtWriteOffRequest{Op: op(20261012), DebtAccountId: rub, Amount: 70_000}))
	wantPosting(t, r.Transaction, rub, -70_000, -70_000)
	wantPosting(t, r.Transaction, badDebt, 70_000, 70_000)
	if r.Transaction.CounterpartyId != ivan {
		t.Fatalf("write-off counterparty %d", r.Transaction.CounterpartyId)
	}
	b.wantBal(rub, 0, 0)
	_, err = b.op.DebtWriteOff(b.ctx, &ledgerv1.DebtWriteOffRequest{Op: op(20261012), DebtAccountId: rub, Amount: 1})
	wantErr(t, err, "INSUFFICIENT_QTY")
	_, err = b.op.DebtWriteOff(b.ctx, &ledgerv1.DebtWriteOffRequest{Op: op(20261012), DebtAccountId: b.card, Amount: 1})
	wantErr(t, err, "VALIDATION")

	// мой долг: взял 50 000, вернул 20 000, остальное простили
	petr := b.cp("PETR", "Пётр")
	r = must(b.op.DebtTake(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261013, petr), MoneyAccountId: b.card, Amount: 50_000}))
	var due int64
	for _, p := range r.Transaction.Postings {
		if p.AccountId != b.card {
			due = p.AccountId
		}
	}
	ad := must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: due}))
	if ad.ParentId != pay.Id || ad.Role != "payable" || ad.Code != fmt.Sprintf("Debts_%d_RUB", petr) || ad.Name != "Пётр (RUB)" {
		t.Fatalf("payable %+v", ad)
	}
	wantPosting(t, r.Transaction, b.card, 50_000, 50_000)
	wantPosting(t, r.Transaction, due, -50_000, -50_000)
	r = must(b.op.DebtRepay(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261014, petr), MoneyAccountId: b.card, Amount: 20_000}))
	wantPosting(t, r.Transaction, due, 20_000, 20_000)
	wantPosting(t, r.Transaction, b.card, -20_000, -20_000)
	r = must(b.op.DebtWriteOff(b.ctx, &ledgerv1.DebtWriteOffRequest{Op: op(20261015), DebtAccountId: due, Amount: 30_000}))
	wantPosting(t, r.Transaction, due, 30_000, 30_000)
	wantPosting(t, r.Transaction, forgiven, -30_000, -30_000)
	b.wantBal(due, 0, 0)

	// валютный долг: взял 100 USD (по рынку 96), вернул из наличных 50 USD по себестоимости 90 → fx_loss
	b.setPrice(b.usd, 20261016, 100, 9600)
	r = must(b.op.DebtTake(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261016, petr), MoneyAccountId: b.cash, Amount: 10_000}))
	var dueUSD int64
	for _, p := range r.Transaction.Postings {
		if p.AccountId != b.cash {
			dueUSD = p.AccountId
			if p.Qty != -10_000 || p.Value != -960_000 {
				t.Fatalf("usd payable %+v", p)
			}
		}
	}
	if dueUSD == due {
		t.Fatal("RUB and USD debts of one counterparty must be different accounts")
	}
	r = must(b.op.DebtRepay(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261017, petr), MoneyAccountId: b.cash, Amount: 5_000}))
	wantPosting(t, r.Transaction, dueUSD, 5_000, 480_000)
	if len(r.Transaction.Postings) != 3 { // разница стоимости между долгом и деньгами
		t.Fatalf("repay %+v", r.Transaction.Postings)
	}

	// dry run не пишет операцию
	n := b.total()
	must(b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: &ledgerv1.OpBase{Date: 20261020, CounterpartyId: ivan, DryRun: true}, MoneyAccountId: b.card, Amount: 10}))
	if b.total() != n {
		t.Fatal("dry run wrote an operation")
	}
}

func TestStage4DebtAccountPlacementAndRename(t *testing.T) {
	b := newBooks(t)
	recv := b.byCode("ASSET|RECEIVABLE")
	anna := b.cp("ANNA", "Анна")
	b.opening(20261001, b.card, 1_000_000, nil)

	// пользовательская группа с назначением (debtor, id) принимает новые листья
	g := must(b.acc.Create(b.ctx, &ledgerv1.CreateAccountRequest{ParentId: recv.Id, Code: "ANNA_GRP", Name: "Анна", Type: "asset", Role: "group",
		IsGroup: true, PurposeKind: "debtor", PurposeId: anna}))
	r := must(b.op.DebtGive(b.ctx, &ledgerv1.DebtRequest{Op: opcp(20261002, anna), MoneyAccountId: b.card, Amount: 100}))
	var leaf int64
	for _, p := range r.Transaction.Postings {
		if p.AccountId != b.card {
			leaf = p.AccountId
		}
	}
	a := must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: leaf}))
	if a.ParentId != g.Id || a.Code != fmt.Sprintf("Debts_%d_RUB", anna) {
		t.Fatalf("leaf %+v", a)
	}

	// переименование контрагента пересчитывает имена долговых счетов
	up := must(b.dict.UpdateCounterparty(b.ctx, &ledgerv1.UpdateCounterpartyRequest{Id: anna, Name: ptr("Анна Петровна"), Code: ptr("ANNA2")}))
	if len(up.RegeneratedAccounts) == 0 {
		t.Fatalf("no regenerated accounts %+v", up)
	}
	if a = must(b.acc.Get(b.ctx, &ledgerv1.IdRequest{Id: leaf})); a.Name != "Анна Петровна (RUB)" {
		t.Fatalf("renamed leaf %+v", a)
	}
}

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

	// пример ТЗ: тело 2 000 000 + проценты 1 500 000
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
