package server_test

import (
	"fmt"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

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
