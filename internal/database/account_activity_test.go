package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// activityEnv - БД с тестовыми данными и свободным деревом счетов Z (USD), Z~A (USD), Z~B (EUR) для отчета
// «Движение по счету».
type activityEnv struct {
	*testEnv
	z, za, zb, cash ledger.AccountID
	// batches - операции сценария по имени.
	batches map[ledger.BatchID]string
}

// newActivityEnv создает операции сценария: b1-b3 и b5 проведены, b4 нет; в b3 есть черновая строка без счета.
func newActivityEnv(t *testing.T) *activityEnv {
	t.Helper()
	env := &activityEnv{testEnv: accountEnv(t), batches: map[ledger.BatchID]string{}}
	// Счет верхнего уровня виртуальный: Z - субсчет группы R, чтобы на него можно было проводить.
	r := env.createOK(ledger.AccountInput{Code: "R", Name: "Root", Currency: "USD", Kind: ledger.KindAssets})
	z := env.createOK(ledger.AccountInput{Code: "Z", Name: "Activity", Currency: "USD", Parent: r.ID})
	za := env.createOK(ledger.AccountInput{Code: "A", Name: "Activity A", Currency: "USD", Kind: ledger.KindAssets, Parent: z.ID})
	zb := env.createOK(ledger.AccountInput{Code: "B", Name: "Activity B", Currency: "EUR", Kind: ledger.KindAssets, Parent: z.ID})
	env.z, env.za, env.zb, env.cash = z.ID, za.ID, zb.ID, env.accountID(cCash)
	save := func(name string, dt int64, posted bool, lines ...ledger.BatchLineInput) {
		b := env.saveBatch(ledger.BatchInput{DateTime: dt, Notes: name, Lines: lines})
		if posted {
			env.setPosted(b.ID)
		}
		env.batches[b.ID] = name
	}
	save("b1", 20260601000000, true, ledger.BatchLineInput{AccountID: env.z, Amount: 100},
		ledger.BatchLineInput{AccountID: env.za, Amount: 10}, ledger.BatchLineInput{AccountID: env.cash, Amount: -110})
	save("b2", 20260605000000, true, ledger.BatchLineInput{AccountID: env.zb, Amount: 50, Note: "eur"},
		ledger.BatchLineInput{AccountID: env.za, Amount: -30})
	save("b3", 20260610000000, true, ledger.BatchLineInput{AccountID: env.z, Amount: -20},
		ledger.BatchLineInput{Amount: 5})
	save("b4", 20260610000000, false, ledger.BatchLineInput{AccountID: env.za, Amount: 7})
	save("b5", 20260620000000, true, ledger.BatchLineInput{AccountID: env.z, Amount: 1000})
	return env
}

// lines возвращает строки отчета в виде "операция:счет:сумма".
func (e *activityEnv) lines(r ledger.AccountActivityReport) []string {
	res := make([]string, len(r.Lines))
	for i, l := range r.Lines {
		res[i] = e.batches[l.BatchID] + ":" + l.Account.FullCode + ":" + itoa(int64(l.Amount))
	}
	return res
}

// totals возвращает итоги отчета в виде "валюта opening/debit/credit/closing #строк".
func totals(r ledger.AccountActivityReport) []string {
	res := make([]string, len(r.Totals))
	for i, t := range r.Totals {
		res[i] = string(t.Currency.ID) + " " + strings.Join([]string{itoa(int64(t.Opening)), itoa(int64(t.Debit)),
			itoa(int64(t.Credit)), itoa(int64(t.Closing))}, "/") + " #" + itoa(int64(t.LineCount))
	}
	return res
}

func TestGetAccountActivity(t *testing.T) {
	env := newActivityEnv(t)
	period := func(f ledger.AccountActivityFilter) ledger.AccountActivityFilter {
		f.DateFrom, f.DateTo = 20260605000000, 20260610000000
		return f
	}
	tests := []struct {
		name        string
		f           ledger.AccountActivityFilter
		lines, tots []string
	}{
		{"period with subaccounts, posted only", period(ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.z}),
			[]string{"b2:R~Z~B:50", "b2:R~Z~A:-30", "b3:R~Z:-20"},
			[]string{"EUR 0/50/0/50 #1", "USD 110/0/50/60 #2"}},
		{"posted: any", period(ledger.AccountActivityFilter{Account: env.z}),
			[]string{"b2:R~Z~B:50", "b2:R~Z~A:-30", "b3:R~Z:-20", "b4:R~Z~A:7"},
			[]string{"EUR 0/50/0/50 #1", "USD 110/7/50/67 #3"}},
		{"posted: no", period(ledger.AccountActivityFilter{Account: env.z, Posted: ledger.PostedNo}),
			[]string{"b4:R~Z~A:7"}, []string{"USD 0/7/0/7 #1"}},
		{"subaccounts excluded", period(ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.z, ExcludeSubaccounts: true}),
			[]string{"b3:R~Z:-20"}, []string{"USD 100/0/20/80 #1"}},
		{"no bounds: no opening balance", ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.z},
			[]string{"b1:R~Z:100", "b1:R~Z~A:10", "b2:R~Z~B:50", "b2:R~Z~A:-30", "b3:R~Z:-20", "b5:R~Z:1000"},
			[]string{"EUR 0/50/0/50 #1", "USD 0/1110/50/1060 #5"}},
		{"single moment, both bounds inclusive",
			ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.za, DateFrom: 20260601000000, DateTo: 20260601000000},
			[]string{"b1:R~Z~A:10"}, []string{"USD 0/10/0/10 #1"}},
		{"only date to", ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.z, DateTo: 20260601000000},
			[]string{"b1:R~Z:100", "b1:R~Z~A:10"}, []string{"USD 0/110/0/110 #2"}},
		{"opening only, no lines", ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.zb, DateFrom: 20260606000000},
			nil, []string{"EUR 50/0/0/50 #0"}},
		{"no opening and no lines: no totals",
			ledger.AccountActivityFilter{Posted: ledger.PostedYes, Account: env.zb, DateFrom: 20260602000000, DateTo: 20260603000000}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, vs, err := env.svc.GetAccountActivity(env.ctx, tt.f)
			if err != nil || len(vs) > 0 {
				t.Fatalf("violations = %+v, err = %v", vs, err)
			}
			if got := env.lines(r); !reflect.DeepEqual(got, tt.lines) && (len(got) != 0 || len(tt.lines) != 0) {
				t.Errorf("lines = %v, want %v", got, tt.lines)
			}
			if got := totals(r); !reflect.DeepEqual(got, tt.tots) && (len(got) != 0 || len(tt.tots) != 0) {
				t.Errorf("totals = %v, want %v", got, tt.tots)
			}
			if r.Account.ID != tt.f.Account {
				t.Errorf("account = %+v", r.Account)
			}
		})
	}
}

func TestGetAccountActivityLineFields(t *testing.T) {
	env := newActivityEnv(t)
	r, _, err := env.svc.GetAccountActivity(env.ctx, ledger.AccountActivityFilter{Account: env.z, DateFrom: 20260605000000,
		DateTo: 20260605000000})
	if err != nil {
		t.Fatal(err)
	}
	if r.Account != (ledger.AccountRef{ID: env.z, FullCode: "R~Z", Name: "Activity"}) {
		t.Errorf("report account = %+v", r.Account)
	}
	if len(r.Lines) != 2 {
		t.Fatalf("lines = %+v", r.Lines)
	}
	l := r.Lines[0]
	if l.TransID == 0 || l.DateTime != 20260605000000 || l.Operation.ID != ledger.General || !l.Posted ||
		l.BatchNotes != "b2" || l.Account != (ledger.AccountRef{ID: env.zb, FullCode: "R~Z~B", Name: "Activity B"}) ||
		l.Currency.ID != "EUR" || l.Currency.Denom == 0 || l.Currency.Name == "" || l.Note != "eur" ||
		l.AnalyticSet.ID != 0 || l.Location.ID != 0 || l.Item.ID != 0 || l.Qty != 0 {
		t.Errorf("line = %+v", l)
	}
	if r.Lines[1].TransID <= l.TransID || r.Lines[1].BatchID != l.BatchID {
		t.Errorf("lines of one batch are not ordered by trans id: %+v", r.Lines)
	}
}

func TestGetAccountActivityViolations(t *testing.T) {
	env := newActivityEnv(t)
	for name, tc := range map[string]struct {
		id  ledger.AccountID
		key string
	}{
		"account required":  {0, ledger.KeyAccountActivityAccountRequired},
		"account not found": {999999, ledger.KeyAccountActivityAccountNotFound},
	} {
		r, vs, err := env.svc.GetAccountActivity(env.ctx, ledger.AccountActivityFilter{Account: tc.id})
		if err != nil || len(vs) != 1 || vs[0].Key != tc.key || vs[0].Field != ledger.FieldAccountActivityAccount ||
			len(r.Lines) != 0 || len(r.Totals) != 0 {
			t.Errorf("%s: report = %+v, violations = %+v, err = %v", name, r, vs, err)
		}
	}
}

func TestGetAccountActivityWithoutDatabase(t *testing.T) {
	env := newTestEnv(t)
	if _, _, err := env.svc.GetAccountActivity(env.ctx, ledger.AccountActivityFilter{Account: 1}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("err = %v, want ErrNoDatabase", err)
	}
}

func TestGetAccountActivityBalances(t *testing.T) {
	env := newActivityEnv(t)
	r, _, err := env.svc.GetAccountActivity(env.ctx, ledger.AccountActivityFilter{Account: env.z, Posted: ledger.PostedYes,
		DateFrom: 20260605000000, DateTo: 20260610000000})
	if err != nil {
		t.Fatal(err)
	}
	// Остатки нарастают по валюте от входящего остатка: EUR 0 -> 50, USD 110 -> 80 -> 60.
	var got []string
	for _, l := range r.Lines {
		got = append(got, string(l.Currency.ID)+" "+itoa(int64(l.BalanceBefore))+"/"+itoa(int64(l.BalanceAfter)))
	}
	if want := []string{"EUR 0/50", "USD 110/80", "USD 80/60"}; !reflect.DeepEqual(got, want) {
		t.Errorf("balances = %v, want %v", got, want)
	}
}
