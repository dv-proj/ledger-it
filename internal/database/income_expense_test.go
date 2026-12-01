package database

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// newIncomeExpenseEnv создает (валюта БД по умолчанию - USD, курс тестовых данных EUR/USD 10:11) свободные деревья
// счетов: группа ZI (income, USD, виртуальная) > ZI~N (USD) > ZI~N~A (USD), ZI~N~B (EUR); группа ZE (expenses, USD,
// виртуальная) > ZE~A (USD); ZS~1 (assets, USD) - вне отчета. Часовой пояс пользователя - UTC+3. Дерево упорядочено
// по коду: ZE раньше ZI. Операции (время UTC):
//   - 2031-01-10: ZI~N~A -100 (доход), ZI~N 30 (возврат по самому ZI~N), ZE~A 70, ZS~1 1 - проведена;
//   - 2031-01-12: ZI~N~B -5 EUR и ZE~A -20 (возврат расхода) - проведена;
//   - 2031-01-31 22:30 (местное 1 февраля): ZE~A 40 - проведена;
//   - 2031-01-15: ZE~A 1000 - не проведена;
//   - 2031-01-20: ZI~N~A 500, ZE~A -500 - закрытие периода, проведена;
//   - 2031-03-05: ZI~N~A -7 - проведена.
func newIncomeExpenseEnv(t *testing.T) *testEnv {
	t.Helper()
	env := accountEnv(t)
	pinLocation(t, time.FixedZone("UTC+3", 3*3600))
	zg := env.createOK(ledger.AccountInput{Code: "ZI", Name: "Income group", Currency: "USD", Kind: ledger.KindIncome})
	zi := env.createOK(ledger.AccountInput{Code: "N", Name: "Income", Currency: "USD", Kind: ledger.KindIncome,
		Parent: zg.ID})
	zia := env.createOK(ledger.AccountInput{Code: "A", Name: "Income A", Currency: "USD", Kind: ledger.KindIncome,
		Parent: zi.ID})
	zib := env.createOK(ledger.AccountInput{Code: "B", Name: "Income B", Currency: "EUR", Kind: ledger.KindIncome,
		Parent: zi.ID})
	ze := env.createOK(ledger.AccountInput{Code: "ZE", Name: "Expenses", Currency: "USD", Kind: ledger.KindExpenses})
	zea := env.createOK(ledger.AccountInput{Code: "A", Name: "Expenses A", Currency: "USD", Kind: ledger.KindExpenses,
		Parent: ze.ID})
	zs := env.postableOK(ledger.AccountInput{Code: "ZS", Name: "Assets", Currency: "USD", Kind: ledger.KindAssets})
	save := func(dt int64, posted bool, lines ...ledger.BatchLineInput) ledger.BatchID {
		b := env.saveBatch(ledger.BatchInput{DateTime: dt, Lines: lines})
		if posted {
			env.setPosted(b.ID)
		}
		return b.ID
	}
	line := func(id ledger.AccountID, a ledger.Amount) ledger.BatchLineInput {
		return ledger.BatchLineInput{AccountID: id, Amount: a}
	}
	save(20310110120000, true, line(zia.ID, -100), line(zi.ID, 30), line(zea.ID, 70), line(zs.ID, 1),
		ledger.BatchLineInput{Amount: 3})
	save(20310112120000, true, line(zib.ID, -5), line(zea.ID, -20))
	save(20310131223000, true, line(zea.ID, 40))
	save(20310115120000, false, line(zea.ID, 1000))
	closing := save(20310120120000, false, line(zia.ID, 500), line(zea.ID, -500))
	// Операция закрытия периода автоматическая: меняется с обходом страховки.
	env.inTx(func(tx *sql.Tx) {
		for _, q := range []string{`INSERT INTO ledger_auto_bypass (id) VALUES (1)`,
			`UPDATE ledger_batch SET ledger_operation_id = ?, posted = 1 WHERE id = ?`, `DELETE FROM ledger_auto_bypass`} {
			var args []any
			if strings.HasPrefix(q, "UPDATE") {
				args = []any{string(ledger.PeriodClosing), int64(closing)}
			}
			if _, err := tx.ExecContext(env.ctx, q, args...); err != nil {
				t.Fatalf("mark period close: %v", err)
			}
		}
	})
	save(20310305120000, true, line(zia.ID, -7))
	return env
}

// incomeExpenseRows возвращает строки отрезка по счетам с кодом, начинающимся с prefix, в виде
// "счет валюта вид own/total report_own/report_total уровень лист".
func incomeExpenseRows(p ledger.IncomeExpensePeriod, prefix string) []string {
	var res []string
	for _, r := range p.Rows {
		if !strings.HasPrefix(r.Account.FullCode, prefix) {
			continue
		}
		leaf := "node"
		if r.IsLeaf {
			leaf = "leaf"
		}
		res = append(res, r.Account.FullCode+" "+string(r.Currency.ID)+" "+string(r.Kind)+" "+itoa(int64(r.Own))+"/"+
			itoa(int64(r.Total))+" "+itoa(int64(r.ReportOwn))+"/"+itoa(int64(r.ReportTotal))+" "+itoa(int64(r.Level))+" "+
			leaf)
	}
	return res
}

func TestGetIncomeExpense(t *testing.T) {
	env := newIncomeExpenseEnv(t)
	// ZI~N~B: 5 EUR -> 5.5 -> 6 USD.
	jan := []string{
		"ZE USD expenses 0/50 0/50 0 node",
		"ZE~A USD expenses 50/50 50/50 1 leaf",
		"ZI USD income 0/76 0/76 0 node",
		"ZI~N USD income -30/76 -30/76 1 node",
		"ZI~N~A USD income 100/100 100/100 2 leaf",
		"ZI~N~B EUR income 5/5 6/6 2 leaf",
	}
	tests := []struct {
		name  string
		f     ledger.IncomeExpenseFilter
		dates []ledger.DateRange
		rows  [][]string
	}{
		{"january, whole", ledger.IncomeExpenseFilter{DateFrom: 20310101, DateTo: 20310131},
			[]ledger.DateRange{{DateFrom: 20310101, DateTo: 20310131}}, [][]string{jan}},
		{"by month with empty month", ledger.IncomeExpenseFilter{DateFrom: 20310101, DateTo: 20310331,
			Split: ledger.SplitMonth},
			[]ledger.DateRange{{DateFrom: 20310101, DateTo: 20310131}, {DateFrom: 20310201, DateTo: 20310228},
				{DateFrom: 20310301, DateTo: 20310331}},
			[][]string{jan, {"ZE USD expenses 0/40 0/40 0 node", "ZE~A USD expenses 40/40 40/40 1 leaf"},
				{"ZI USD income 0/7 0/7 0 node", "ZI~N USD income 0/7 0/7 1 node",
					"ZI~N~A USD income 7/7 7/7 2 leaf"}}},
		{"by day: only some days", ledger.IncomeExpenseFilter{DateFrom: 20310111, DateTo: 20310113, Split: ledger.SplitDay},
			[]ledger.DateRange{{DateFrom: 20310111, DateTo: 20310111}, {DateFrom: 20310112, DateTo: 20310112},
				{DateFrom: 20310113, DateTo: 20310113}},
			[][]string{nil, {"ZE USD expenses 0/-20 0/-20 0 node", "ZE~A USD expenses -20/-20 -20/-20 1 leaf",
				"ZI USD income 0/6 0/6 0 node", "ZI~N USD income 0/6 0/6 1 node", "ZI~N~B EUR income 5/5 6/6 2 leaf"},
				nil}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, vs, err := env.svc.GetIncomeExpense(env.ctx, tt.f)
			if err != nil || len(vs) > 0 {
				t.Fatalf("violations = %+v, err = %v", vs, err)
			}
			if r.Currency.ID != "USD" || r.Currency.Name == "" || r.Currency.Denom != 100 {
				t.Errorf("currency = %+v", r.Currency)
			}
			if len(r.Periods) != len(tt.dates) {
				t.Fatalf("periods = %+v", r.Periods)
			}
			for i, p := range r.Periods {
				if p.DateRange != tt.dates[i] {
					t.Errorf("period %d dates = %+v, want %+v", i, p.DateRange, tt.dates[i])
				}
				if got := incomeExpenseRows(p, "Z"); !reflect.DeepEqual(got, tt.rows[i]) {
					t.Errorf("period %d rows = %q, want %q", i, got, tt.rows[i])
				}
			}
		})
	}
}

// Ссылка на счет, валюта и родитель строки заполнены.
func TestGetIncomeExpenseRowRefs(t *testing.T) {
	env := newIncomeExpenseEnv(t)
	r, _, err := env.svc.GetIncomeExpense(env.ctx, ledger.IncomeExpenseFilter{DateFrom: 20310305, DateTo: 20310305})
	if err != nil || len(r.Periods) != 1 {
		t.Fatalf("report = %+v, err = %v", r, err)
	}
	var group, node, leaf ledger.IncomeExpenseRow
	for _, row := range r.Periods[0].Rows {
		switch row.Account.FullCode {
		case "ZI":
			group = row
		case "ZI~N":
			node = row
		case "ZI~N~A":
			leaf = row
		}
	}
	if group.Account.ID == 0 || group.ParentID != 0 || node.Account.Name != "Income" ||
		node.ParentID != group.Account.ID || leaf.ParentID != node.Account.ID ||
		leaf.Account.Name != "Income A" || leaf.Currency.ID != "USD" || leaf.Currency.Name == "" ||
		leaf.Currency.Denom != 100 {
		t.Errorf("group = %+v, node = %+v, leaf = %+v", group, node, leaf)
	}
}

// janRows возвращает строки января 2031 года (весь месяц одним отрезком) по счетам с префиксом prefix и валюту
// отчета.
func (e *testEnv) janRows(prefix string) ([]string, ledger.CurrencyID) {
	e.t.Helper()
	r, vs, err := e.svc.GetIncomeExpense(e.ctx, ledger.IncomeExpenseFilter{DateFrom: 20310101, DateTo: 20310131})
	if err != nil || len(vs) > 0 || len(r.Periods) != 1 {
		e.t.Fatalf("report = %+v, violations = %+v, err = %v", r, vs, err)
	}
	return incomeExpenseRows(r.Periods[0], prefix), r.Currency.ID
}

// subtree создает группу верхнего уровня code (виртуальную) вида kind в валюте parentCur с подчиненным "S" в
// валюте childCur и проводит по подчиненному сумму amount 15 января 2031 года.
func (e *testEnv) subtree(code ledger.AccountCode, kind ledger.KindID, parentCur, childCur ledger.CurrencyID,
	amount ledger.Amount) {
	e.t.Helper()
	p := e.createOK(ledger.AccountInput{Code: code, Name: "Parent " + string(code), Currency: parentCur, Kind: kind})
	c := e.createOK(ledger.AccountInput{Code: "S", Name: "Child " + string(code), Currency: childCur, Kind: kind,
		Parent: p.ID})
	b := e.saveBatch(ledger.BatchInput{DateTime: 20310115120000, Lines: []ledger.BatchLineInput{{AccountID: c.ID,
		Amount: amount}}})
	e.setPosted(b.ID)
}

func TestGetIncomeExpenseConversion(t *testing.T) {
	rub := ledger.Currency{ID: "RUB", Name: "Ruble", Denom: 100}
	t.Run("report in DB currency at end-date rate", func(t *testing.T) {
		env := newIncomeExpenseEnv(t)
		env.mustCreateCurrency(rub)
		if err := env.exec(`UPDATE settings SET default_currency_id = 'RUB'`); err != nil {
			t.Fatal(err)
		}
		// Конец 31 января 2031 года местного (UTC+3) - 20:59:59 UTC: курс 1:100 в 21:00 UTC уже не действует.
		env.mustCreate(ledger.ExchangeRateInput{DateTime: 20300101000000, From: "USD", To: "RUB", FromAmount: 1,
			ToAmount: 90})
		env.mustCreate(ledger.ExchangeRateInput{DateTime: 20310131210000, From: "USD", To: "RUB", FromAmount: 1,
			ToAmount: 100})
		env.mustCreate(ledger.ExchangeRateInput{DateTime: 20300101000000, From: "EUR", To: "RUB", FromAmount: 1,
			ToAmount: 100})
		want := []string{
			"ZE USD expenses 0/50 0/4500 0 node",
			"ZE~A USD expenses 50/50 4500/4500 1 leaf",
			"ZI USD income 0/76 0/6800 0 node",
			"ZI~N USD income -30/76 -2700/6800 1 node",
			"ZI~N~A USD income 100/100 9000/9000 2 leaf",
			"ZI~N~B EUR income 5/5 500/500 2 leaf",
		}
		got, cur := env.janRows("Z")
		if !reflect.DeepEqual(got, want) || cur != "RUB" {
			t.Errorf("rows = %q, currency %s, want %q", got, cur, want)
		}
	})
	t.Run("parent in other currency", func(t *testing.T) {
		env := newIncomeExpenseEnv(t)
		env.mustCreateCurrency(rub)
		env.mustCreate(ledger.ExchangeRateInput{DateTime: 20300101000000, From: "USD", To: "RUB", FromAmount: 1,
			ToAmount: 90})
		env.subtree("YR", ledger.KindExpenses, "RUB", "USD", 10)
		want := []string{"YR RUB expenses 0/900 0/10 0 node", "YR~S USD expenses 10/10 10/10 1 leaf"}
		if got, _ := env.janRows("YR"); !reflect.DeepEqual(got, want) {
			t.Errorf("rows = %q, want %q", got, want)
		}
	})
	t.Run("cross rate via DB currency", func(t *testing.T) {
		env := newIncomeExpenseEnv(t)
		// JPY (denom 1): 100 центов = 150 иен. EUR -> JPY через USD: 10 * 11/10 * 150/100 = 16.5 -> 17.
		env.mustCreate(ledger.ExchangeRateInput{DateTime: 20300101000000, From: "USD", To: "JPY", FromAmount: 100,
			ToAmount: 150})
		env.subtree("YJ", ledger.KindExpenses, "JPY", "EUR", 10)
		want := []string{"YJ JPY expenses 0/17 0/11 0 node", "YJ~S EUR expenses 10/10 11/11 1 leaf"}
		if got, _ := env.janRows("YJ"); !reflect.DeepEqual(got, want) {
			t.Errorf("rows = %q, want %q", got, want)
		}
	})
	t.Run("rate missing", func(t *testing.T) {
		env := newIncomeExpenseEnv(t)
		// Без курсов нужны пары EUR -> USD (ZI~N~B) и CHF -> GBP, GBP -> USD (YG); первая в порядке кодов - CHF -> GBP.
		env.subtree("YG", ledger.KindIncome, "GBP", "CHF", -10)
		if err := env.exec(`DELETE FROM exchange_rates`); err != nil {
			t.Fatal(err)
		}
		r, vs, err := env.svc.GetIncomeExpense(env.ctx, ledger.IncomeExpenseFilter{DateFrom: 20310101, DateTo: 20310131})
		want := []ledger.Violation{ledger.IncomeExpenseRateMissing("CHF", "GBP", 20310131)}
		if err != nil || !reflect.DeepEqual(vs, want) || len(r.Periods) != 0 || r.Currency.ID != "USD" {
			t.Errorf("report = %+v, violations = %+v, err = %v", r, vs, err)
		}
	})
}

func TestGetIncomeExpenseViolations(t *testing.T) {
	env := newIncomeExpenseEnv(t)
	r, vs, err := env.svc.GetIncomeExpense(env.ctx, ledger.IncomeExpenseFilter{DateFrom: 20310201, DateTo: 20310101})
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyIncomeExpensePeriodInvalid || len(r.Periods) != 0 ||
		r.Currency.ID != "USD" {
		t.Errorf("report = %+v, violations = %+v, err = %v", r, vs, err)
	}
}
