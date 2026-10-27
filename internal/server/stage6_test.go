package server_test

import (
	"database/sql"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// balMap возвращает остатки (value) листовых счетов; as_of = 0 — текущие.
func (b *books) balMap(asOf int32) map[int64][2]int64 {
	b.t.Helper()
	res := map[int64][2]int64{}
	for _, r := range must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{AsOf: asOf})).Rows {
		res[r.AccountId] = [2]int64{r.Qty, r.Value}
	}
	return res
}

// fromPostings — полный пересчёт остатков на дату по проводкам журнала.
func (b *books) fromPostings(asOf int32) map[int64][2]int64 {
	b.t.Helper()
	res := map[int64][2]int64{}
	for _, t := range must(b.txn.List(b.ctx, &ledgerv1.ListTransactionsRequest{IncludePostings: true, Page: &ledgerv1.PageRequest{Limit: 1000}})).Items {
		if t.Date > asOf {
			continue
		}
		for _, p := range t.Postings {
			v := res[p.AccountId]
			res[p.AccountId] = [2]int64{v[0] + p.Qty, v[1] + p.Value}
		}
	}
	for id, v := range res {
		if v == [2]int64{} {
			delete(res, id)
		}
	}
	return res
}

func sameBalances(t *testing.T, what string, got, want map[int64][2]int64) {
	t.Helper()
	for id, v := range want {
		if got[id] != v {
			t.Fatalf("%s: account %d = %v, want %v", what, id, got[id], v)
		}
	}
	for id, v := range got {
		if want[id] != v {
			t.Fatalf("%s: account %d = %v, want %v", what, id, v, want[id])
		}
	}
}

func (b *books) mkPeriod(from, to int32) (*ledgerv1.Period, error) {
	return b.per.Create(b.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: from, DateTo: to})
}

func TestStage6PeriodsCreateGenerateDelete(t *testing.T) {
	b := newBooks(t)
	p1 := must(b.mkPeriod(20261001, 20261031))
	if p1.Status != "open" || p1.ClosingTxnId != 0 {
		t.Fatalf("period %+v", p1)
	}
	for _, c := range [][2]int32{{20261102, 20261130}, {20261015, 20261130}, {20261001, 20261031}, {20261101, 20261031}} {
		_, err := b.mkPeriod(c[0], c[1])
		if c[0] > c[1] {
			wantErr(t, err, "VALIDATION")
		} else {
			wantErr(t, err, "CONFLICT")
		}
	}
	_, err := b.per.Generate(b.ctx, &ledgerv1.GeneratePeriodsRequest{Start: 20261105, Unit: "month", Count: 2})
	wantErr(t, err, "CONFLICT")
	_, err = b.per.Generate(b.ctx, &ledgerv1.GeneratePeriodsRequest{Start: 20261101, Unit: "year", Count: 2})
	wantErr(t, err, "VALIDATION")
	g := must(b.per.Generate(b.ctx, &ledgerv1.GeneratePeriodsRequest{Start: 20261101, Unit: "month", Count: 3})).Items
	if len(g) != 3 || g[0].DateTo != 20261130 || g[1].DateFrom != 20261201 || g[1].DateTo != 20261231 || g[2].DateFrom != 20270101 || g[2].DateTo != 20270131 {
		t.Fatalf("generate %+v", g)
	}
	w := must(b.per.Generate(b.ctx, &ledgerv1.GeneratePeriodsRequest{Start: 20270201, Unit: "week", Step: 2, Count: 2})).Items
	if w[0].DateTo != 20270214 || w[1].DateFrom != 20270215 || w[1].DateTo != 20270228 {
		t.Fatalf("weeks %+v", w)
	}
	d := must(b.per.Generate(b.ctx, &ledgerv1.GeneratePeriodsRequest{Start: 20270301, Unit: "day", Count: 1})).Items
	if d[0].DateFrom != 20270301 || d[0].DateTo != 20270301 {
		t.Fatalf("day %+v", d)
	}
	if l := must(b.per.List(b.ctx, &ledgerv1.Empty{})).Items; len(l) != 7 {
		t.Fatalf("list %d", len(l))
	}
	// удалить можно только последний период
	_, err = b.per.Delete(b.ctx, &ledgerv1.IdRequest{Id: g[0].Id})
	wantErr(t, err, "CONFLICT")
	must(b.per.Delete(b.ctx, &ledgerv1.IdRequest{Id: d[0].Id}))
	_, err = b.per.Delete(b.ctx, &ledgerv1.IdRequest{Id: d[0].Id})
	wantErr(t, err, "NOT_FOUND")
	must(b.mkPeriod(20270301, 20270331))
}

func TestStage6CloseReopen(t *testing.T) {
	b := newBooks(t)
	salary, retained := b.byCode("INCOME|SALARY").Id, b.byCode("EQUITY|RETAINED").Id
	p1 := must(b.mkPeriod(20261001, 20261031))
	p2 := must(b.mkPeriod(20261101, 20261130))

	b.opening(20261001, b.card, 100_000, nil)
	t1 := must(b.manual(op(20261005), line(b.card, 50_000), line(salary, -50_000))).Transaction
	must(b.manual(op(20261010), line(b.food, 12_000), line(b.card, -12_000)))
	must(b.manual(op(20261105), line(b.card, 7_000), line(salary, -7_000)))

	before := b.balMap(0)
	_, err := b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p2.Id})
	wantErr(t, err, "CONFLICT") // предыдущий период не закрыт
	_, err = b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: 999})
	wantErr(t, err, "NOT_FOUND")

	c := must(b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p1.Id}))
	if c.Period.Status != "closed" || c.Period.ClosedAt != 20261027143005 || c.ClosingTxnId == 0 || c.RevaluationTxnId != 0 || c.Period.ClosingTxnId != c.ClosingTxnId {
		t.Fatalf("close %+v", c)
	}
	ct := must(b.txn.Get(b.ctx, &ledgerv1.IdRequest{Id: c.ClosingTxnId}))
	if ct.Kind != "closing" || ct.OperationType != "period_closing" || ct.Date != 20261031 || ct.PeriodId != p1.Id {
		t.Fatalf("closing txn %+v", ct)
	}
	// остатки доходов/расходов = 0 (на date_to), нераспределённый результат = результат периода (прибыль 38 000 = кредит)
	if q, v := b.bal(b.food); q != 0 || v != 0 {
		t.Fatalf("food %d/%d", q, v)
	}
	b.wantBal(retained, -38_000, -38_000)
	b.wantBal(salary, -7_000, -7_000) // остаток = оборот открытого периода (ноябрь)
	b.wantBal(b.card, 145_000, 145_000)

	// операции в закрытом периоде
	_, err = b.manual(op(20261015), line(b.card, 1), line(b.food, -1))
	wantErr(t, err, "PERIOD_CLOSED")
	_, err = b.manual(op(20261031), line(b.card, 1), line(b.food, -1))
	wantErr(t, err, "PERIOD_CLOSED")
	_, err = b.txn.UpdateHeader(b.ctx, &ledgerv1.UpdateTransactionHeaderRequest{Id: t1.Id, Description: strp("правка")})
	wantErr(t, err, "PERIOD_CLOSED")
	_, err = b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: t1.Id})
	wantErr(t, err, "PERIOD_CLOSED")
	_, err = b.txn.Reverse(b.ctx, &ledgerv1.ReverseTransactionRequest{Id: t1.Id, Date: 20261020})
	wantErr(t, err, "PERIOD_CLOSED")
	_, err = b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: c.ClosingTxnId})
	wantErr(t, err, "IMMUTABLE")
	// сторно в открытом периоде допустимо
	must(b.txn.Reverse(b.ctx, &ledgerv1.ReverseTransactionRequest{Id: t1.Id, Date: 20261110}))
	// закрытый период нельзя ни удалить, ни закрыть повторно
	_, err = b.per.Delete(b.ctx, &ledgerv1.IdRequest{Id: p1.Id})
	wantErr(t, err, "CONFLICT")
	_, err = b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p1.Id})
	wantErr(t, err, "CONFLICT")
	if is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues; len(is) != 0 {
		t.Fatalf("issues %+v", is)
	}
	must(b.txn.Delete(b.ctx, &ledgerv1.IdRequest{Id: must(b.txn.List(b.ctx, &ledgerv1.ListTransactionsRequest{Kind: "reversal"})).Items[0].Id}))

	// Report.Balances(as_of) = полный пересчёт: до закрытия, на date_to, внутри следующего периода
	for _, d := range []int32{20260930, 20261005, 20261031, 20261104, 20261130, 20271231} {
		sameBalances(t, "as_of", b.balMap(d), b.fromPostings(d))
	}

	// закрыть второй период, затем переоткрывать нельзя первый
	c2 := must(b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p2.Id}))
	b.wantBal(retained, -45_000, -45_000)
	b.wantBal(salary, 0, 0)
	for _, d := range []int32{20261031, 20261115, 20261130, 20261231} {
		sameBalances(t, "as_of after 2nd close", b.balMap(d), b.fromPostings(d))
	}
	_, err = b.per.Reopen(b.ctx, &ledgerv1.IdRequest{Id: p1.Id})
	wantErr(t, err, "CONFLICT")
	_, err = b.per.Delete(b.ctx, &ledgerv1.IdRequest{Id: p2.Id})
	wantErr(t, err, "CONFLICT")
	if r := must(b.per.Reopen(b.ctx, &ledgerv1.IdRequest{Id: p2.Id})); r.Status != "open" || r.ClosedAt != 0 {
		t.Fatalf("reopen %+v", r)
	}
	_, err = b.txn.Get(b.ctx, &ledgerv1.IdRequest{Id: c2.ClosingTxnId})
	wantErr(t, err, "NOT_FOUND")
	b.wantBal(salary, -7_000, -7_000)
	b.wantBal(retained, -38_000, -38_000)
	_, err = b.per.Reopen(b.ctx, &ledgerv1.IdRequest{Id: p2.Id})
	wantErr(t, err, "CONFLICT") // уже открыт

	// переоткрыть первый: состояние как до закрытия
	must(b.per.Reopen(b.ctx, &ledgerv1.IdRequest{Id: p1.Id}))
	sameBalances(t, "after reopen", b.balMap(0), before)
	b.wantBal(retained, 0, 0)
	must(b.manual(op(20261015), line(b.card, 1), line(b.food, -1))) // период снова открыт
	if is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues; len(is) != 0 {
		t.Fatalf("issues after reopen %+v", is)
	}
	// последний открытый период без closing можно удалить
	must(b.per.Delete(b.ctx, &ledgerv1.IdRequest{Id: p2.Id}))
	if l := must(b.per.List(b.ctx, &ledgerv1.Empty{})).Items; len(l) != 1 || l[0].Id != p1.Id {
		t.Fatalf("list %+v", l)
	}
}

func TestStage6CloseWithRevaluation(t *testing.T) {
	b := newBooks(t)
	fxGain, retained := b.byCode("INCOME|FX_GAIN").Id, b.byCode("EQUITY|RETAINED").Id
	p1 := must(b.mkPeriod(20261001, 20261031))
	b.setPrice(b.usd, 20261001, 100, 9000)
	b.opening(20261001, b.cash, 10_000, nil) // 900 000
	b.setPrice(b.usd, 20261030, 100, 9600)

	c := must(b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p1.Id, RevalueCurrencies: true}))
	if c.RevaluationTxnId == 0 || c.ClosingTxnId == 0 {
		t.Fatalf("close %+v", c)
	}
	b.wantBal(b.cash, 10_000, 960_000)
	b.wantBal(fxGain, 0, 0)
	b.wantBal(retained, -60_000, -60_000)
	// закрытый период: снимок хранит валютный остаток
	sameBalances(t, "as_of", b.balMap(20261031), b.fromPostings(20261031))
	sameBalances(t, "as_of fresh", b.balMap(20261201), b.fromPostings(20261201))
	// нулевые остатки по запросу include_zero
	if n := len(must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{AsOf: 20261031, IncludeZero: true})).Rows); n <= len(b.balMap(20261031)) {
		t.Fatalf("include_zero rows = %d", n)
	}
	// фильтры по счетам и ролям работают и для as_of
	if rs := must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{AsOf: 20261031, AccountIds: []int64{b.cash}})).Rows; len(rs) != 1 || rs[0].Value != 960_000 {
		t.Fatalf("filtered %+v", rs)
	}
	if rs := must(b.rep.Balances(b.ctx, &ledgerv1.BalancesRequest{AsOf: 20261031, Roles: []string{"cash"}})).Rows; len(rs) != 1 {
		t.Fatalf("roles %+v", rs)
	}
	// списание после закрытия использует среднюю из снимка (BalanceAt через снимок)
	must(b.manual(op(20261105), line(b.cash, -5_000), line(b.food, 480_000)))
	b.wantBal(b.cash, 5_000, 480_000)
}

func TestStage6IntegrityChecks(t *testing.T) {
	b := newBooks(t)
	salary := b.byCode("INCOME|SALARY").Id
	p1 := must(b.mkPeriod(20261001, 20261031))
	b.opening(20261001, b.card, 100_000, nil)
	must(b.manual(op(20261005), line(b.card, 50_000), line(salary, -50_000)))
	must(b.per.Close(b.ctx, &ledgerv1.ClosePeriodRequest{Id: p1.Id}))
	if is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues; len(is) != 0 {
		t.Fatalf("issues %+v", is)
	}
	db, err := sql.Open("sqlite", "file:"+b.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE balance_snapshots SET value = value + 1 WHERE account_id = ?", b.card); err != nil {
		t.Fatal(err)
	}
	is := must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues
	if len(is) != 1 || is[0].Code != "SNAPSHOT_MISMATCH" || is[0].AccountId != b.card {
		t.Fatalf("issues %+v", is)
	}
	if _, err := db.Exec("DELETE FROM balance_snapshots"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE periods SET date_from = date_from + 1 WHERE id = ?", p1.Id); err != nil {
		t.Fatal(err)
	}
	must(b.per.Create(b.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: 20261101, DateTo: 20261130}))
	codes := map[string]bool{}
	for _, i := range must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues {
		codes[i.Code] = true
	}
	if !codes["SNAPSHOT_MISMATCH"] || codes["PERIOD_GAP"] {
		t.Fatalf("codes %v", codes)
	}
	if _, err := db.Exec("UPDATE periods SET date_from = 20261102 WHERE id = (SELECT MAX(id) FROM periods)"); err != nil {
		t.Fatal(err)
	}
	codes = map[string]bool{}
	for _, i := range must(b.sys.CheckIntegrity(b.ctx, &ledgerv1.Empty{})).Issues {
		codes[i.Code] = true
	}
	if !codes["PERIOD_GAP"] {
		t.Fatalf("codes %v", codes)
	}
}
