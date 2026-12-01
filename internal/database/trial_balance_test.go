package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// trialEnv - БД с тестовыми данными и свободным деревом счетов Z (USD) с подчиненными Z~A (USD), Z~B (EUR) и
// Z~C (USD, без проводок) для отчета «Оборотно-сальдовая ведомость».
type trialEnv struct {
	*testEnv
	z, za, zb, zc ledger.AccountID
	// sets - имена наборов аналитик сценария по id.
	sets map[ledger.AnalyticSetID]string
}

// newTrialEnv создает операции сценария: b1-b3 и b5 проведены, b4 нет; в b3 есть черновая строка без счета.
// Собственные проводки Z: b1 без набора, b3 с набором SB, b5 с набором SA.
func newTrialEnv(t *testing.T) *trialEnv {
	t.Helper()
	env := &trialEnv{testEnv: accountEnv(t)}
	// Счет верхнего уровня виртуальный: Z - субсчет группы R, чтобы на него можно было проводить.
	r := env.createOK(ledger.AccountInput{Code: "R", Name: "Root", Currency: "USD", Kind: ledger.KindAssets})
	z := env.createOK(ledger.AccountInput{Code: "Z", Name: "Trial", Currency: "USD", Parent: r.ID})
	za := env.createOK(ledger.AccountInput{Code: "A", Name: "Trial A", Currency: "USD", Kind: ledger.KindAssets, Parent: z.ID})
	zb := env.createOK(ledger.AccountInput{Code: "B", Name: "Trial B", Currency: "EUR", Kind: ledger.KindAssets, Parent: z.ID})
	zc := env.createOK(ledger.AccountInput{Code: "C", Name: "Trial C", Currency: "USD", Kind: ledger.KindAssets, Parent: z.ID})
	env.z, env.za, env.zb, env.zc = z.ID, za.ID, zb.ID, zc.ID
	sa, sb := env.newAnalyticSet("TBSA"), env.newAnalyticSet("TBSB")
	env.sets = map[ledger.AnalyticSetID]string{0: "-", sa: "SA", sb: "SB"}
	cash := env.accountID(cCash)
	save := func(dt int64, posted bool, lines ...ledger.BatchLineInput) {
		b := env.saveBatch(ledger.BatchInput{DateTime: dt, Lines: lines})
		if posted {
			env.setPosted(b.ID)
		}
	}
	save(20260601000000, true, ledger.BatchLineInput{AccountID: env.z, Amount: 100},
		ledger.BatchLineInput{AccountID: env.za, Amount: 10}, ledger.BatchLineInput{AccountID: cash, Amount: -110})
	save(20260605000000, true, ledger.BatchLineInput{AccountID: env.zb, Amount: 50},
		ledger.BatchLineInput{AccountID: env.za, Amount: -30})
	save(20260610000000, true, ledger.BatchLineInput{AccountID: env.z, Amount: -20, AnalyticSetID: sb},
		ledger.BatchLineInput{Amount: 5})
	save(20260610000000, false, ledger.BatchLineInput{AccountID: env.za, Amount: 7})
	save(20260620000000, true, ledger.BatchLineInput{AccountID: env.z, Amount: 1000, AnalyticSetID: sa})
	return env
}

// rows возвращает строки отчета в виде "счет[/набор] валюта opening/debit/credit/closing".
func (e *trialEnv) rows(r ledger.TrialBalanceReport) []string {
	res := make([]string, len(r.Rows))
	for i, row := range r.Rows {
		s := row.Account.FullCode
		if row.IsAnalytic {
			s += "/" + e.sets[row.AnalyticSet.ID]
		}
		res[i] = s + " " + string(row.Currency.ID) + " " + trialAmounts(row.Opening, row.Debit, row.Credit, row.Closing)
	}
	return res
}

// trialAmounts возвращает суммы через "/".
func trialAmounts(as ...ledger.Amount) string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = itoa(int64(a))
	}
	return strings.Join(s, "/")
}

// trialTotals возвращает итоги в виде "валюта opening_d/opening_c/debit/credit/closing_d/closing_c".
func trialTotals(r ledger.TrialBalanceReport) []string {
	res := make([]string, len(r.Totals))
	for i, t := range r.Totals {
		res[i] = string(t.Currency.ID) + " " + trialAmounts(t.OpeningDebit, t.OpeningCredit, t.Debit, t.Credit, t.ClosingDebit,
			t.ClosingCredit)
	}
	return res
}

func TestGetTrialBalance(t *testing.T) {
	env := newTrialEnv(t)
	period := func(f ledger.TrialBalanceFilter) ledger.TrialBalanceFilter {
		f.DateFrom, f.DateTo = 20260605000000, 20260610000000
		return f
	}
	tests := []struct {
		name       string
		f          ledger.TrialBalanceFilter
		rows, tots []string
	}{
		{"period, posted only", period(ledger.TrialBalanceFilter{Account: env.z, Posted: ledger.PostedYes}),
			[]string{"R~Z EUR 0/50/0/50", "R~Z USD 110/0/50/60", "R~Z~A USD 10/0/30/-20", "R~Z~B EUR 0/50/0/50"},
			[]string{"EUR 0/0/50/0/50/0", "USD 110/0/0/50/60/0"}},
		{"zero rows included", period(ledger.TrialBalanceFilter{Account: env.z, Posted: ledger.PostedYes, IncludeZero: true}),
			[]string{"R~Z EUR 0/50/0/50", "R~Z USD 110/0/50/60", "R~Z~A USD 10/0/30/-20", "R~Z~B EUR 0/50/0/50", "R~Z~C USD 0/0/0/0"},
			[]string{"EUR 0/0/50/0/50/0", "USD 110/0/0/50/60/0"}},
		{"posted: any", period(ledger.TrialBalanceFilter{Account: env.z}),
			[]string{"R~Z EUR 0/50/0/50", "R~Z USD 110/7/50/67", "R~Z~A USD 10/7/30/-13", "R~Z~B EUR 0/50/0/50"},
			[]string{"EUR 0/0/50/0/50/0", "USD 110/0/7/50/67/0"}},
		{"posted: no", period(ledger.TrialBalanceFilter{Account: env.z, Posted: ledger.PostedNo}),
			[]string{"R~Z USD 0/7/0/7", "R~Z~A USD 0/7/0/7"}, []string{"USD 0/0/7/0/7/0"}},
		{"subaccount scope, credit balance", period(ledger.TrialBalanceFilter{Account: env.za, Posted: ledger.PostedYes}),
			[]string{"R~Z~A USD 10/0/30/-20"}, []string{"USD 10/0/0/30/0/20"}},
		{"no bounds: no opening balance", ledger.TrialBalanceFilter{Account: env.z, Posted: ledger.PostedYes},
			[]string{"R~Z EUR 0/50/0/50", "R~Z USD 0/1110/50/1060", "R~Z~A USD 0/10/30/-20", "R~Z~B EUR 0/50/0/50"},
			[]string{"EUR 0/0/50/0/50/0", "USD 0/0/1110/50/1060/0"}},
		{"only date from: opening and later turnover", ledger.TrialBalanceFilter{Account: env.z, Posted: ledger.PostedYes,
			DateFrom: 20260611000000},
			[]string{"R~Z EUR 50/0/0/50", "R~Z USD 60/1000/0/1060", "R~Z~A USD -20/0/0/-20", "R~Z~B EUR 50/0/0/50"},
			[]string{"EUR 50/0/0/0/50/0", "USD 60/0/1000/0/1060/0"}},
		{"by analytics: own transactions, no set first", period(ledger.TrialBalanceFilter{Account: env.z,
			Posted: ledger.PostedYes, ByAnalytics: true}),
			[]string{"R~Z EUR 0/50/0/50", "R~Z USD 110/0/50/60", "R~Z/- USD 100/0/0/100", "R~Z/SB USD 0/0/20/-20",
				"R~Z~A USD 10/0/30/-20", "R~Z~A/- USD 10/0/30/-20", "R~Z~B EUR 0/50/0/50", "R~Z~B/- EUR 0/50/0/50"},
			[]string{"EUR 0/0/50/0/50/0", "USD 110/0/0/50/60/0"}},
		{"by analytics, all sets by code", ledger.TrialBalanceFilter{Account: env.z, Posted: ledger.PostedYes,
			ByAnalytics: true, DateFrom: 20260602000000},
			[]string{"R~Z EUR 0/50/0/50", "R~Z USD 110/1000/50/1060", "R~Z/- USD 100/0/0/100", "R~Z/SA USD 0/1000/0/1000",
				"R~Z/SB USD 0/0/20/-20", "R~Z~A USD 10/0/30/-20", "R~Z~A/- USD 10/0/30/-20", "R~Z~B EUR 0/50/0/50",
				"R~Z~B/- EUR 0/50/0/50"},
			[]string{"EUR 0/0/50/0/50/0", "USD 110/0/1000/50/1060/0"}},
		{"nothing in period", ledger.TrialBalanceFilter{Account: env.zc, DateTo: 20260701000000}, nil, nil},
		{"account without transactions: zero row in own currency",
			ledger.TrialBalanceFilter{Account: env.zc, IncludeZero: true, ByAnalytics: true},
			[]string{"R~Z~C USD 0/0/0/0"}, []string{"USD 0/0/0/0/0/0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, vs, err := env.svc.GetTrialBalance(env.ctx, tt.f)
			if err != nil || len(vs) > 0 {
				t.Fatalf("violations = %+v, err = %v", vs, err)
			}
			if got := env.rows(r); !reflect.DeepEqual(got, tt.rows) && (len(got) != 0 || len(tt.rows) != 0) {
				t.Errorf("rows = %v, want %v", got, tt.rows)
			}
			if got := trialTotals(r); !reflect.DeepEqual(got, tt.tots) && (len(got) != 0 || len(tt.tots) != 0) {
				t.Errorf("totals = %v, want %v", got, tt.tots)
			}
		})
	}
}

func TestGetTrialBalanceRowFields(t *testing.T) {
	env := newTrialEnv(t)
	r, _, err := env.svc.GetTrialBalance(env.ctx, ledger.TrialBalanceFilter{Account: env.z, ByAnalytics: true,
		DateTo: 20260601000000})
	if err != nil {
		t.Fatal(err)
	}
	// Z USD, Z/-, Z~A USD, Z~A/-.
	if len(r.Rows) != 4 {
		t.Fatalf("rows = %v", env.rows(r))
	}
	if row := r.Rows[0]; row.Account != (ledger.AccountRef{ID: env.z, FullCode: "R~Z", Name: "Trial"}) || row.Level != 1 ||
		row.IsLeaf || row.IsAnalytic || row.Currency.ID != "USD" || row.Currency.Name == "" || row.Currency.Denom == 0 {
		t.Errorf("account row = %+v", row)
	}
	if row := r.Rows[3]; row.Account.ID != env.za || row.Level != 2 || !row.IsLeaf || !row.IsAnalytic ||
		row.AnalyticSet.ID != 0 || row.Closing != 10 {
		t.Errorf("analytic row = %+v", row)
	}
	r, _, err = env.svc.GetTrialBalance(env.ctx, ledger.TrialBalanceFilter{Account: env.z, ByAnalytics: true,
		DateFrom: 20260610000000, DateTo: 20260610000000, Posted: ledger.PostedYes})
	if err != nil {
		t.Fatal(err)
	}
	// Z EUR, Z USD, Z/-, Z/SB, ...
	if len(r.Rows) < 4 || r.Rows[3].AnalyticSet.ID == 0 || !strings.HasSuffix(r.Rows[3].AnalyticSet.Code, "TBSB") ||
		r.Rows[3].AnalyticSet.Name == "" {
		t.Errorf("analytic set row = %+v", r.Rows)
	}
}

// Все счета: строки по lft, проводки без счета не учитываются, итоги - по строкам счетов верхнего уровня.
func TestGetTrialBalanceAllAccounts(t *testing.T) {
	env := newTrialEnv(t)
	f := ledger.TrialBalanceFilter{Posted: ledger.PostedYes, DateFrom: 20260605000000, DateTo: 20260610000000}
	r, vs, err := env.svc.GetTrialBalance(env.ctx, f)
	if err != nil || len(vs) > 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	var z []string
	for _, s := range env.rows(r) {
		if strings.HasPrefix(s, "R~Z ") || strings.HasPrefix(s, "R~Z~") {
			z = append(z, s)
		}
	}
	if want := []string{"R~Z EUR 0/50/0/50", "R~Z USD 110/0/50/60", "R~Z~A USD 10/0/30/-20", "R~Z~B EUR 0/50/0/50"}; !reflect.DeepEqual(z, want) {
		t.Errorf("R~Z rows = %v, want %v", z, want)
	}
	lft := map[ledger.AccountID]int64{}
	for _, row := range r.Rows {
		lft[row.Account.ID] = env.queryInt(`SELECT lft FROM ledger_accounts WHERE id = ?`, int64(row.Account.ID))
	}
	want := map[ledger.CurrencyID]*ledger.TrialBalanceTotal{}
	for i, row := range r.Rows {
		if i > 0 && lft[row.Account.ID] < lft[r.Rows[i-1].Account.ID] {
			t.Errorf("row %d out of tree order: %+v", i, row)
		}
		if row.Level != 0 || row.IsAnalytic {
			continue
		}
		tot := want[row.Currency.ID]
		if tot == nil {
			tot = &ledger.TrialBalanceTotal{Currency: row.Currency}
			want[row.Currency.ID] = tot
		}
		tot.Debit += row.Debit
		tot.Credit += row.Credit
		for _, p := range []struct {
			a      ledger.Amount
			db, cr *ledger.Amount
		}{{row.Opening, &tot.OpeningDebit, &tot.OpeningCredit}, {row.Closing, &tot.ClosingDebit, &tot.ClosingCredit}} {
			if p.a > 0 {
				*p.db += p.a
			} else {
				*p.cr -= p.a
			}
		}
	}
	if len(r.Totals) != len(want) {
		t.Fatalf("totals = %+v, want %d currencies", r.Totals, len(want))
	}
	for _, tot := range r.Totals {
		if w := want[tot.Currency.ID]; w == nil || *w != tot {
			t.Errorf("total = %+v, want %+v", tot, w)
		}
	}
}

func TestGetTrialBalanceViolations(t *testing.T) {
	env := newTrialEnv(t)
	inverted := ledger.TrialBalanceFilter{DateFrom: 20260602000000, DateTo: 20260601000000}
	for name, tc := range map[string]struct {
		f    ledger.TrialBalanceFilter
		want [][2]string
	}{
		"account not found": {ledger.TrialBalanceFilter{Account: 999999},
			[][2]string{{ledger.FieldTrialBalanceAccount, ledger.KeyTrialBalanceAccountNotFound}}},
		"period inverted": {inverted, [][2]string{{ledger.FieldTrialBalanceDateTo, ledger.KeyTrialBalancePeriodInvalid}}},
		"both": {ledger.TrialBalanceFilter{Account: 999999, DateFrom: inverted.DateFrom, DateTo: inverted.DateTo},
			[][2]string{{ledger.FieldTrialBalanceDateTo, ledger.KeyTrialBalancePeriodInvalid},
				{ledger.FieldTrialBalanceAccount, ledger.KeyTrialBalanceAccountNotFound}}},
	} {
		r, vs, err := env.svc.GetTrialBalance(env.ctx, tc.f)
		if err != nil || !reflect.DeepEqual(violationPairs(vs), tc.want) || len(r.Rows) != 0 || len(r.Totals) != 0 {
			t.Errorf("%s: report = %+v, violations = %+v, err = %v", name, r, vs, err)
		}
	}
}

func TestGetTrialBalanceWithoutDatabase(t *testing.T) {
	env := newTestEnv(t)
	if _, _, err := env.svc.GetTrialBalance(env.ctx, ledger.TrialBalanceFilter{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("err = %v, want ErrNoDatabase", err)
	}
}
