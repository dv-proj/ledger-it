package server_test

import (
	"strconv"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

func (b *books) setPrice(c int64, date int32, qty, value int64) {
	b.t.Helper()
	must(b.pr.Set(b.ctx, &ledgerv1.SetPriceRequest{CommodityId: c, Date: date, Qty: qty, Value: value, Source: "ЦБ"}))
}

func TestStage3Prices(t *testing.T) {
	b := newBooks(t)
	_, err := b.pr.Get(b.ctx, &ledgerv1.PriceKeyRequest{CommodityId: b.usd, Date: 20261001})
	wantErr(t, err, "NO_PRICE")
	_, err = b.pr.Set(b.ctx, &ledgerv1.SetPriceRequest{CommodityId: 1, Date: 20261001, Qty: 1, Value: 1})
	wantErr(t, err, "VALIDATION")
	_, err = b.pr.Set(b.ctx, &ledgerv1.SetPriceRequest{CommodityId: b.usd, Date: 20261001, Qty: 0, Value: 1})
	wantErr(t, err, "VALIDATION")
	_, err = b.pr.Set(b.ctx, &ledgerv1.SetPriceRequest{CommodityId: 999, Date: 20261001, Qty: 1, Value: 1})
	wantErr(t, err, "NOT_FOUND")

	b.setPrice(b.usd, 20261001, 100, 9000)
	b.setPrice(b.usd, 20261001, 100, 9500) // upsert
	b.setPrice(b.usd, 20261010, 100, 9600)
	if p := must(b.pr.Get(b.ctx, &ledgerv1.PriceKeyRequest{CommodityId: b.usd, Date: 20261009})); p.Value != 9500 || p.Date != 20261001 || p.Source != "ЦБ" {
		t.Fatalf("get %+v", p)
	}
	if l := must(b.pr.List(b.ctx, &ledgerv1.ListPricesRequest{CommodityId: b.usd})).Items; len(l) != 2 || l[1].Value != 9600 {
		t.Fatalf("list %+v", l)
	}
	// 33.33 USD по 96 = 3199.68 → 319 968; половина копейки округляется от нуля
	if c := must(b.pr.Convert(b.ctx, &ledgerv1.ConvertRequest{CommodityId: b.usd, Qty: 3333, Date: 20261031})); c.Value != 319_968 || c.Price.Date != 20261010 {
		t.Fatalf("convert %+v", c)
	}
	b.setPrice(b.usd, 20261020, 3, 1)
	if c := must(b.pr.Convert(b.ctx, &ledgerv1.ConvertRequest{CommodityId: b.usd, Qty: -3, Date: 20261031})); c.Value != -1 {
		t.Fatalf("convert %+v", c)
	}
	if c := must(b.pr.Convert(b.ctx, &ledgerv1.ConvertRequest{CommodityId: 1, Qty: 77, Date: 20261031})); c.Value != 77 || c.Price != nil {
		t.Fatalf("convert base %+v", c)
	}
	must(b.pr.Delete(b.ctx, &ledgerv1.PriceKeyRequest{CommodityId: b.usd, Date: 20261020}))
	_, err = b.pr.Delete(b.ctx, &ledgerv1.PriceKeyRequest{CommodityId: b.usd, Date: 20261020})
	wantErr(t, err, "NOT_FOUND")
}

// posting возвращает проводку операции по счёту (nil — нет).
func posting(t *ledgerv1.Transaction, acc int64) *ledgerv1.Posting {
	for _, p := range t.Postings {
		if p.AccountId == acc {
			return p
		}
	}
	return nil
}

func TestStage3MarketValuationAndRevalue(t *testing.T) {
	b := newBooks(t)
	fxGain, fxLoss := b.byCode("INCOME|FX_GAIN").Id, b.byCode("EXPENSE|FX_LOSS").Id
	// рыночная оценка начального остатка: 100 USD по 90
	_, err := b.op.OpeningBalance(b.ctx, &ledgerv1.OpeningBalanceRequest{Op: op(20261001), AccountId: b.cash, Qty: 10_000})
	wantErr(t, err, "NO_PRICE")
	b.setPrice(b.usd, 20261001, 100, 9000)
	b.opening(20261001, b.cash, 10_000, nil)
	b.wantBal(b.cash, 10_000, 900_000)

	// курс вырос: дооценка → fx_gain с отрицательным value
	b.setPrice(b.usd, 20261015, 100, 9600)
	r := must(b.op.Revalue(b.ctx, &ledgerv1.RevalueRequest{Op: op(20261015), AccountId: b.cash}))
	if p := posting(r.Transaction, b.cash); p == nil || p.Qty != 0 || p.Value != 60_000 || r.Transaction.Kind != "revaluation" {
		t.Fatalf("revalue %+v", r.Transaction)
	}
	if p := posting(r.Transaction, fxGain); p == nil || p.Value != -60_000 || p.Qty != -60_000 {
		t.Fatalf("fx_gain %+v", r.Transaction)
	}
	b.wantBal(b.cash, 10_000, 960_000)
	// курс упал: уценка → fx_loss с положительным value
	b.setPrice(b.usd, 20261020, 100, 9300)
	r = must(b.op.Revalue(b.ctx, &ledgerv1.RevalueRequest{Op: op(20261020), AccountId: b.cash}))
	if p := posting(r.Transaction, fxLoss); p == nil || p.Value != 30_000 {
		t.Fatalf("fx_loss %+v", r.Transaction)
	}
	// явная новая стоимость; Δ = 0 → операция не создаётся
	r = must(b.op.Revalue(b.ctx, &ledgerv1.RevalueRequest{Op: op(20261021), AccountId: b.cash, NewValue: v64(930_000)}))
	if r.Transaction != nil || len(r.Warnings) != 1 || r.Warnings[0] != "NOTHING_TO_REVALUE" {
		t.Fatalf("nothing %+v", r)
	}
	_, err = b.op.Revalue(b.ctx, &ledgerv1.RevalueRequest{Op: op(20261021), AccountId: b.card})
	wantErr(t, err, "VALIDATION")

	// обязательство в валюте: рост курса увеличивает долг → fx_loss
	loan := b.account(b.byCode("LIAB|LOANS").Id, "LOAN_USD", "loan", b.usd)
	b.opening(20261021, loan, -10_000, nil) // по 93
	b.wantBal(loan, -10_000, -930_000)
	b.setPrice(b.usd, 20261025, 100, 9500)
	r = must(b.op.Revalue(b.ctx, &ledgerv1.RevalueRequest{Op: op(20261025), AccountId: loan}))
	if p := posting(r.Transaction, loan); p.Value != -20_000 {
		t.Fatalf("loan %+v", r.Transaction)
	}
	if p := posting(r.Transaction, fxLoss); p == nil || p.Value != 20_000 {
		t.Fatalf("loan fx_loss %+v", r.Transaction)
	}
}

func TestStage3RevalueAll(t *testing.T) {
	b := newBooks(t)
	fxGain, fxLoss := b.byCode("INCOME|FX_GAIN").Id, b.byCode("EXPENSE|FX_LOSS").Id
	eur := must(b.dict.CreateCommodity(b.ctx, &ledgerv1.CreateCommodityRequest{Code: "EUR", Name: "Евро", Kind: "currency", Unit: "€", Scale: 2})).Id
	money := b.byCode("ASSET|MONEY").Id
	cashEUR := b.account(money, "CASH_EUR", "cash", eur)
	loan := b.account(b.byCode("LIAB|LOANS").Id, "LOAN_USD", "loan", b.usd)
	b.opening(20261001, b.cash, 10_000, v64(950_000))
	b.opening(20261001, loan, -5_000, v64(-450_000))
	b.opening(20261001, cashEUR, 1_000, v64(100_000))
	b.setPrice(b.usd, 20261031, 100, 9600)

	r := must(b.op.RevalueAll(b.ctx, &ledgerv1.RevalueAllRequest{Op: op(20261031)}))
	tx := r.Transaction
	// USD +10 000 → fx_gain −10 000; кредит −30 000 → fx_loss +30 000; EUR без цены → предупреждение
	if tx == nil || tx.Kind != "revaluation" || len(tx.Postings) != 4 {
		t.Fatalf("revalue all %+v", r)
	}
	if posting(tx, b.cash).Value != 10_000 || posting(tx, loan).Value != -30_000 || posting(tx, fxGain).Value != -10_000 || posting(tx, fxLoss).Value != 30_000 {
		t.Fatalf("postings %+v", tx.Postings)
	}
	if len(r.Warnings) != 1 || r.Warnings[0] != "NO_PRICE:"+strconv.FormatInt(cashEUR, 10) {
		t.Fatalf("warnings %v", r.Warnings)
	}
	b.wantBal(b.cash, 10_000, 960_000)
	b.wantBal(loan, -5_000, -480_000)

	// повтор на ту же дату и цену — строк нет, операция не создаётся
	n := b.total()
	r = must(b.op.RevalueAll(b.ctx, &ledgerv1.RevalueAllRequest{Op: op(20261031)}))
	if r.Transaction != nil || b.total() != n {
		t.Fatalf("repeat created %+v", r.Transaction)
	}
	// фильтр ролей: только cash, EUR по цене
	b.setPrice(eur, 20261031, 100, 10500)
	r = must(b.op.RevalueAll(b.ctx, &ledgerv1.RevalueAllRequest{Op: &ledgerv1.OpBase{Date: 20261031, DryRun: true}, Roles: []string{"cash"}}))
	if tx := r.Transaction; tx == nil || tx.Id != 0 || len(tx.Postings) != 2 || posting(tx, cashEUR).Value != 5_000 || b.total() != n {
		t.Fatalf("roles+dry run %+v", r)
	}
	// товары не входят по умолчанию; с commodity_kinds = goods и без цены — предупреждения нет, если нет остатка
	r = must(b.op.RevalueAll(b.ctx, &ledgerv1.RevalueAllRequest{Op: op(20261031), CommodityKinds: []string{"goods"}}))
	if r.Transaction != nil {
		t.Fatalf("goods %+v", r)
	}
}
