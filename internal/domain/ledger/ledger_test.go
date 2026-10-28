package ledger_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

const (
	rub shared.CommodityID = 1
	usd shared.CommodityID = 2
	oil shared.CommodityID = 3 // товар
	day shared.Date        = 20261010
)

// Счета фикстуры.
const (
	card shared.AccountID = iota + 1
	cashUSD
	fxGain
	fxLoss
	equity
	group
	closed
	expenseUSD
	loanUSD
	incomeUSD
	equityUSD
	stockOil
	incomeOil
)

// fakes — репозитории в памяти.
type fakes struct {
	accs     map[shared.AccountID]*chart.Account
	bal      map[shared.AccountID]ledger.Balance
	later    map[shared.AccountID]bool
	prices   map[shared.CommodityID]pricing.Price
	sys      map[shared.SystemAccountCode]shared.AccountID
	inserted []*ledger.Transaction
	keys     map[shared.IdempotencyKey]*ledger.Transaction
}

func acc(id shared.AccountID, typ shared.AccountType, role shared.AccountRole, c shared.CommodityID) *chart.Account {
	return chart.Restore(chart.Snapshot{ID: id, Type: typ, Role: role, CommodityID: c, IsGroup: role == shared.RoleGroup})
}

func newFakes() *fakes {
	f := &fakes{
		accs: map[shared.AccountID]*chart.Account{
			card:       acc(card, shared.TypeAsset, shared.RoleBank, rub),
			cashUSD:    acc(cashUSD, shared.TypeAsset, shared.RoleCash, usd),
			fxGain:     acc(fxGain, shared.TypeIncome, shared.RoleIncome, rub),
			fxLoss:     acc(fxLoss, shared.TypeExpense, shared.RoleExpense, rub),
			equity:     acc(equity, shared.TypeEquity, shared.RoleEquity, rub),
			group:      acc(group, shared.TypeAsset, shared.RoleGroup, 0),
			closed:     chart.Restore(chart.Snapshot{ID: closed, Type: shared.TypeAsset, Role: shared.RoleBank, CommodityID: rub, ClosedOn: 20261001}),
			expenseUSD: acc(expenseUSD, shared.TypeExpense, shared.RoleExpense, usd),
			loanUSD:    acc(loanUSD, shared.TypeLiability, shared.RoleLoan, usd),
			incomeUSD:  acc(incomeUSD, shared.TypeIncome, shared.RoleIncome, usd),
			equityUSD:  acc(equityUSD, shared.TypeEquity, shared.RoleEquity, usd),
			stockOil:   acc(stockOil, shared.TypeAsset, shared.RoleInventory, oil),
			incomeOil:  acc(incomeOil, shared.TypeIncome, shared.RoleIncome, oil),
		},
		bal:    map[shared.AccountID]ledger.Balance{},
		later:  map[shared.AccountID]bool{},
		prices: map[shared.CommodityID]pricing.Price{},
		sys:    map[shared.SystemAccountCode]shared.AccountID{shared.SysFxGain: fxGain, shared.SysFxLoss: fxLoss, shared.SysOpeningEquity: equity},
		keys:   map[shared.IdempotencyKey]*ledger.Transaction{},
	}
	return f
}

func (f *fakes) Get(_ context.Context, id shared.AccountID) (*chart.Account, error) {
	if a, ok := f.accs[id]; ok {
		return a, nil
	}
	return nil, shared.NotFound("account", id)
}

func (f *fakes) BalanceAt(_ context.Context, id shared.AccountID, _ shared.Date) (ledger.Balance, error) {
	return f.bal[id], nil
}

func (f *fakes) HasLaterDecrease(_ context.Context, id shared.AccountID, _ shared.Date, _ bool) (bool, error) {
	return f.later[id], nil
}

func (f *fakes) Latest(_ context.Context, c shared.CommodityID, d shared.Date) (pricing.Price, error) {
	if p, ok := f.prices[c]; ok {
		return p, nil
	}
	return pricing.Price{}, pricing.NoPrice(c, d)
}

type sysFake struct{ f *fakes }

func (s sysFake) Get(_ context.Context, code shared.SystemAccountCode) (chart.SystemBinding, error) {
	return chart.SystemBinding{Code: code, AccountID: s.f.sys[code]}, nil
}

type txnFake struct{ f *fakes }

func (t txnFake) Insert(_ context.Context, x *ledger.Transaction) error {
	t.f.inserted = append(t.f.inserted, x)
	x.Stored(shared.TransactionID(len(t.f.inserted)), nil)
	if k := x.Header().IdempotencyKey; k != "" {
		t.f.keys[k] = x
	}
	return nil
}
func (t txnFake) Get(context.Context, shared.TransactionID) (*ledger.Transaction, error) {
	return nil, nil
}
func (t txnFake) FindByIdempotencyKey(_ context.Context, k shared.IdempotencyKey) (*ledger.Transaction, error) {
	if x, ok := t.f.keys[k]; ok {
		return x, nil
	}
	return nil, shared.NotFound("transaction", k)
}
func (t txnFake) SaveHeader(context.Context, *ledger.Transaction) error { return nil }
func (t txnFake) Update(context.Context, *ledger.Transaction) error     { return nil }
func (t txnFake) DraftUpTo(context.Context, shared.Date) (shared.TransactionID, error) {
	return 0, nil
}
func (t txnFake) Delete(context.Context, shared.TransactionID) error { return nil }
func (t txnFake) ReversedBy(context.Context, shared.TransactionID) (shared.TransactionID, error) {
	return 0, nil
}

func (f *fakes) repos() ledger.Repositories {
	return ledger.Repositories{Transactions: txnFake{f}, Accounts: f, Balances: f, Prices: f, System: sysFake{f}}
}

func amt(v shared.Amount) *shared.Amount { return &v }

func post(t *testing.T, f *fakes, d ledger.Draft) (ledger.Result, error) {
	t.Helper()
	if d.Date == 0 {
		d.Date = day
	}
	if d.Kind == "" {
		d.Kind, d.OperationType = shared.KindRegular, shared.OperationManual
	}
	return ledger.NewPostingService(rub, 20261010120000).Post(context.Background(), f.repos(), d, false)
}

func values(r ledger.Result) []shared.Amount {
	var vs []shared.Amount
	for _, p := range r.Transaction.Postings() {
		vs = append(vs, p.Value)
	}
	return vs
}

func wantName(t *testing.T, err error, name shared.ErrorName) {
	t.Helper()
	if !errors.Is(err, &shared.Error{Name: name}) {
		t.Fatalf("error = %v, want %s", err, name)
	}
}

func TestNewTransactionInvariants(t *testing.T) {
	h := ledger.Header{Date: day, Kind: shared.KindRegular, OperationType: shared.OperationManual}
	one := []ledger.Posting{{AccountID: card, CommodityID: rub, Qty: 1, Value: 1}}
	if _, err := ledger.NewTransaction(h, one, rub); err == nil {
		t.Fatal("one posting accepted")
	}
	unbalanced := []ledger.Posting{{AccountID: card, CommodityID: rub, Qty: 5, Value: 5}, {AccountID: equity, CommodityID: rub, Qty: -4, Value: -4}}
	_, err := ledger.NewTransaction(h, unbalanced, rub)
	wantName(t, err, shared.NameUnbalanced)
	baseMismatch := []ledger.Posting{{AccountID: card, CommodityID: rub, Qty: 5, Value: 4}, {AccountID: equity, CommodityID: rub, Qty: -4, Value: -4}}
	_, err = ledger.NewTransaction(h, baseMismatch, rub)
	wantName(t, err, shared.NameValidation)
	ok := []ledger.Posting{{AccountID: cashUSD, CommodityID: usd, Qty: 100, Value: 9000}, {AccountID: equity, CommodityID: rub, Qty: -9000, Value: -9000}}
	x, err := ledger.NewTransaction(h, ok, rub)
	if err != nil {
		t.Fatal(err)
	}
	if ps := x.Postings(); ps[0].LineNo != 1 || ps[1].LineNo != 2 {
		t.Fatalf("line numbers %+v", ps)
	}
	rev, err := x.Reversal(ledger.ReversalParams{Date: day}, rub)
	if err != nil {
		t.Fatal(err)
	}
	if p := rev.Postings()[0]; p.Qty != -100 || p.Value != -9000 || rev.Header().Kind != shared.KindReversal {
		t.Fatalf("reversal %+v", rev.Postings())
	}
}

func TestPostAverageCost(t *testing.T) {
	f := newFakes()
	f.bal[cashUSD] = ledger.Balance{Qty: 300, Value: 28000}
	// списание 100 из 300: round(28000 × −100 / 300) = −9333; перенос на расход в базовой валюте
	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: -100}, {AccountID: card, Qty: 9333}}})
	if err != nil {
		t.Fatal(err)
	}
	if vs := values(r); vs[0] != -9333 || len(vs) != 2 {
		t.Fatalf("values %v", vs)
	}
	// списание всего остатка: value = −V без остатков округления
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: -300}, {AccountID: card, CarryFromLine: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); ps[0].Value != -28000 || ps[1].Qty != 28000 || ps[1].Value != 28000 {
		t.Fatalf("postings %+v", ps)
	}
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: -301}, {AccountID: card, CarryFromLine: 1}}})
	wantName(t, err, shared.NameInsufficientQty)
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: -1, Value: amt(-90)}, {AccountID: card, Qty: 90}}})
	wantName(t, err, shared.NameValidation)
}

// Расход в иностранной валюте: qty в валюте счёта, value в базовой.
func TestPostForeignExpense(t *testing.T) {
	f := newFakes()
	f.bal[cashUSD] = ledger.Balance{Qty: 300, Value: 28000}
	// перенос без qty со списания той же валюты: qty = −qty источника, value = себестоимость списания
	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: -15}, {AccountID: expenseUSD, CarryFromLine: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); ps[1].CommodityID != usd || ps[1].Qty != 15 || ps[1].Value != 1400 || ps[0].Value != -1400 {
		t.Fatalf("carry %+v", ps)
	}
	// явные qty и value; разница с себестоимостью — fx_loss
	r, err = post(t, f, ledger.Draft{BalanceTo: shared.SysFxGain, BalanceToLoss: shared.SysFxLoss,
		Lines: []ledger.Line{{AccountID: expenseUSD, Qty: 10, Value: amt(1000)}, {AccountID: cashUSD, Qty: -10}}})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); len(ps) != 3 || ps[0].Qty != 10 || ps[1].Value != -933 || ps[2].AccountID != fxGain || ps[2].Value != -67 {
		t.Fatalf("explicit %+v", ps)
	}
	// qty в валюте неизвестна: только value или перенос из другой commodity
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: expenseUSD, Value: amt(500)}, {AccountID: card, Qty: -500}}})
	wantName(t, err, shared.NameCommodityMismatch)
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: -500}, {AccountID: expenseUSD, CarryFromLine: 1}}})
	wantName(t, err, shared.NameCommodityMismatch)
}

// Доход в иностранной валюте и в натуральной форме: qty в commodity счёта (отрицательный), value в базовой.
func TestPostForeignIncome(t *testing.T) {
	f := newFakes()
	// перенос без qty с зачисления той же валюты: qty = −qty источника, value = −оценка зачисления
	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 20, Value: amt(1800)}, {AccountID: incomeUSD, CarryFromLine: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); ps[1].CommodityID != usd || ps[1].Qty != -20 || ps[1].Value != -1800 {
		t.Fatalf("carry %+v", ps)
	}
	// товар в счёт дохода по рыночной цене
	p, _ := pricing.NewPrice(oil, 20261001, 1, 70, "", 0)
	f.prices[oil] = p
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: stockOil, Qty: 3}, {AccountID: incomeOil, CarryFromLine: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); ps[0].Value != 210 || ps[1].CommodityID != oil || ps[1].Qty != -3 || ps[1].Value != -210 {
		t.Fatalf("in kind %+v", ps)
	}
	// явные qty и value
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 10, Value: amt(900)}, {AccountID: incomeUSD, Qty: -10, Value: amt(-900)}}})
	if err != nil || r.Transaction.Postings()[1].Qty != -10 {
		t.Fatalf("explicit %v %v", r, err)
	}
	// qty в commodity дохода неизвестна: только value или перенос из другой commodity
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: 500}, {AccountID: incomeUSD, Value: amt(-500)}}})
	wantName(t, err, shared.NameCommodityMismatch)
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 5, Value: amt(450)}, {AccountID: incomeOil, CarryFromLine: 1}}})
	wantName(t, err, shared.NameCommodityMismatch)
}

// Капитал в иностранной валюте: тот же перенос qty, что для доходов и расходов.
func TestPostForeignEquity(t *testing.T) {
	f := newFakes()
	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 50, Value: amt(4500)}, {AccountID: equityUSD, CarryFromLine: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); ps[1].CommodityID != usd || ps[1].Qty != -50 || ps[1].Value != -4500 {
		t.Fatalf("carry %+v", ps)
	}
	// изъятие: уменьшение по средней себестоимости
	f.bal[equityUSD] = ledger.Balance{Qty: -50, Value: -4500}
	f.bal[cashUSD] = ledger.Balance{Qty: 50, Value: 4500}
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: equityUSD, Qty: 10}, {AccountID: cashUSD, Qty: -10}}})
	if err != nil || r.Transaction.Postings()[0].Value != 900 {
		t.Fatalf("withdrawal %v %v", r, err)
	}
	// value из базовой валюты без qty → отказ
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: 500}, {AccountID: equityUSD, Value: amt(-500)}}})
	wantName(t, err, shared.NameCommodityMismatch)
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: 500}, {AccountID: equityUSD, CarryFromLine: 1}}})
	wantName(t, err, shared.NameCommodityMismatch)
}

func TestPostRunningBalanceWithinDraft(t *testing.T) {
	f := newFakes()
	// приход 100 / 9000 и сразу списание 100 той же операцией: себестоимость берётся с учётом первой строки
	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{
		{AccountID: cashUSD, Qty: 100, Value: amt(9000)}, {AccountID: cashUSD, Qty: -100}, {AccountID: card, Qty: 0, CarryFromLine: 1}, {AccountID: card, CarryFromLine: 2},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if vs := values(r); vs[1] != -9000 || vs[2] != -9000 || vs[3] != 9000 {
		t.Fatalf("values %v", vs)
	}
}

func TestPostMarketCarryAndBalancing(t *testing.T) {
	f := newFakes()
	_, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 100}, {AccountID: equity, CarryFromLine: 1}}})
	wantName(t, err, shared.NameNoPrice)
	p, _ := pricing.NewPrice(usd, 20261001, 100, 9600, "", 0)
	f.prices[usd] = p
	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 150}, {AccountID: equity, CarryFromLine: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if vs := values(r); vs[0] != 14400 || vs[1] != -14400 {
		t.Fatalf("market values %v", vs)
	}
	// обмен: перенос value из строки-источника (строка источника идёт позже); остаток USD 150/14400
	f.bal[cashUSD] = ledger.Balance{Qty: 150, Value: 14400}
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: 10000}, {AccountID: cashUSD, Qty: -100}},
		BalanceTo: shared.SysFxGain, BalanceToLoss: shared.SysFxLoss})
	if err != nil {
		t.Fatal(err)
	}
	// продали 100 USD с себестоимостью 9600 за 10000 → доход 400 (строка −400 на fx_gain)
	if ps := r.Transaction.Postings(); len(ps) != 3 || ps[1].Value != -9600 || ps[2].AccountID != fxGain || ps[2].Value != -400 {
		t.Fatalf("exchange %+v", ps)
	}
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: 9000}, {AccountID: cashUSD, Qty: -100}},
		BalanceTo: shared.SysFxGain, BalanceToLoss: shared.SysFxLoss})
	if err != nil {
		t.Fatal(err)
	}
	if ps := r.Transaction.Postings(); ps[2].AccountID != fxLoss || ps[2].Value != 600 {
		t.Fatalf("loss %+v", ps)
	}
	_, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: 9000}, {AccountID: cashUSD, Qty: -100}}})
	wantName(t, err, shared.NameUnbalanced)
}

func TestPostAccountChecksAndWarnings(t *testing.T) {
	f := newFakes()
	two := func(a shared.AccountID) []ledger.Line {
		return []ledger.Line{{AccountID: a, Qty: 1}, {AccountID: equity, Qty: -1}}
	}
	_, err := post(t, f, ledger.Draft{Lines: two(group)})
	wantName(t, err, shared.NameValidation)
	_, err = post(t, f, ledger.Draft{Lines: two(closed)})
	wantName(t, err, shared.NameAccountClosed)
	_, err = post(t, f, ledger.Draft{Lines: two(99)})
	wantName(t, err, shared.NameValidation)

	r, err := post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: card, Qty: -5}, {AccountID: equity, Qty: 5}}})
	if err != nil || len(r.Warnings) != 1 || r.Warnings[0] != ledger.WarnNegativeMoney {
		t.Fatalf("warnings %v, %v", r.Warnings, err)
	}
	f.later[cashUSD] = true
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: cashUSD, Qty: 10, Value: amt(900)}, {AccountID: equity, CarryFromLine: 1}}})
	if err != nil || len(r.Warnings) != 1 || r.Warnings[0] != ledger.WarnBackdated {
		t.Fatalf("warnings %v, %v", r.Warnings, err)
	}
	// обязательство в валюте: первое увеличение по рынку, затем гашение по средней
	p, _ := pricing.NewPrice(usd, 20261001, 1, 90, "", 0)
	f.prices[usd] = p
	r, err = post(t, f, ledger.Draft{Lines: []ledger.Line{{AccountID: loanUSD, Qty: -100}, {AccountID: equity, CarryFromLine: 1}}})
	if err != nil || values(r)[0] != -9000 {
		t.Fatalf("loan %v %v", err, r)
	}
}

func TestPostIdempotencyAndDryRun(t *testing.T) {
	f := newFakes()
	d := ledger.Draft{Date: day, Kind: shared.KindRegular, OperationType: shared.OperationManual, IdempotencyKey: "k1",
		Lines: []ledger.Line{{AccountID: card, Qty: 5}, {AccountID: equity, Qty: -5}}}
	svc := ledger.NewPostingService(rub, 20261010120000)
	r, err := svc.Post(context.Background(), f.repos(), d, true)
	if err != nil || len(f.inserted) != 0 || r.Transaction.ID() != 0 {
		t.Fatalf("dry run wrote: %v %d", err, len(f.inserted))
	}
	if _, err := svc.Post(context.Background(), f.repos(), d, false); err != nil {
		t.Fatal(err)
	}
	r, err = svc.Post(context.Background(), f.repos(), d, false)
	if err != nil || !r.Replayed || len(f.inserted) != 1 {
		t.Fatalf("replay: %v %v %d", err, r.Replayed, len(f.inserted))
	}
}
