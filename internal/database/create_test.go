package database

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// countAccounts считает счета плана вместе с вложенными.
// countForeign возвращает число счетов плана с валютой, отличной от валюты по умолчанию.
func countForeign(chart []ledger.ChartAccount) int {
	n := 0
	for _, a := range chart {
		if a.Currency != "" {
			n++
		}
		n += countForeign(a.Children)
	}
	return n
}

func countAccounts(chart []ledger.ChartAccount) int {
	n := 0
	for _, a := range chart {
		n += 1 + countAccounts(a.Children)
	}
	return n
}

// assertNestedSet проверяет инварианты вложенных множеств по таблице ledger_accounts.
func assertNestedSet(t *testing.T, env *testEnv) {
	t.Helper()
	assertNestedSetOf(t, env, tableAccounts)
}

// assertNestedSetOf проверяет инварианты вложенных множеств по таблице table (счета или набор аналитикы).
func assertNestedSetOf(t *testing.T, env *testEnv, table string) {
	t.Helper()
	rows, err := env.svc.DB().QueryContext(env.ctx, `SELECT lft, rgt, level, full_code FROM `+table+` ORDER BY lft`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	type node struct {
		lft, rgt, level int64
		code            string
	}
	var nodes []node
	for rows.Next() {
		var n node
		if err = rows.Scan(&n.lft, &n.rgt, &n.level, &n.code); err != nil {
			t.Fatal(err)
		}
		nodes = append(nodes, n)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, n := range nodes {
		if n.lft >= n.rgt || seen[n.lft] || seen[n.rgt] {
			t.Fatalf("broken numbering at %+v", n)
		}
		seen[n.lft], seen[n.rgt] = true, true
		descendants := 0
		for _, m := range nodes {
			if m.lft > n.lft && m.rgt < n.rgt {
				descendants++
			}
		}
		if int64(descendants*2) != n.rgt-n.lft-1 {
			t.Errorf("%s: %d descendants do not fit into [%d, %d]", n.code, descendants, n.lft, n.rgt)
		}
		if wantLevel := int64(strings.Count(n.code, ledger.FullCodeSeparator)); n.level != wantLevel {
			t.Errorf("%s: level = %d, want %d", n.code, n.level, wantLevel)
		}
	}
	// Нумерация сквозная: числа от 1 до 2n без пропусков.
	for i := int64(1); i <= int64(len(nodes)*2); i++ {
		if !seen[i] {
			t.Fatalf("number %d is missing", i)
		}
	}
}

func TestCreate(t *testing.T) {
	tests := []struct {
		name     string
		language i18n.Lang
		testData bool
		chart    []ledger.ChartAccount
	}{
		{"default chart en_US", "en_US", false, ledger.DefaultChart()},
		{"test chart ru_RU", "ru_RU", true, ledger.TestChart("USD")},
		{"test chart en_US", "en_US", true, ledger.TestChart("USD")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.Language, p.TestData = tt.language, tt.testData
			env.createPlain("a.ledgerit", p, Options{})

			// Справочник валют - только валюта БД по умолчанию; с тестовыми данными - еще две иностранные.
			wantCurrencies := "USD"
			if tt.testData {
				wantCurrencies = "EUR,GBP,USD"
				if got := env.queryStr("SELECT name FROM currency WHERE id = 'EUR'"); got != i18n.T(tt.language, "currency.EUR") {
					t.Errorf("EUR name = %q", got)
				}
			}
			if got := env.queryStr("SELECT group_concat(id, ',') FROM (SELECT id FROM currency ORDER BY id)"); got != wantCurrencies {
				t.Errorf("currencies = %s, want %s", got, wantCurrencies)
			}
			// У каждой валюты - торговый счет под виртуальной группой торговых счетов в валюте по умолчанию.
			if got := env.queryInt(`SELECT count(*) FROM currency c WHERE (SELECT count(*) FROM ledger_accounts a
			  WHERE a.account_kind_id = 'trading' AND a.is_virtual = 0 AND a.currency_id = c.id AND a.level = 1) != 1`); got != 0 {
				t.Errorf("%d currencies without exactly one trading account", got)
			}
			if got := env.queryStr(`SELECT code || '|' || currency_id || '|' || is_virtual FROM ledger_accounts
			  WHERE level = 0 AND account_kind_id = 'trading'`); got != i18n.T(tt.language, "accountcode.trading")+"|USD|1" {
				t.Errorf("virtual trading group = %q", got)
			}
			// Счета верхнего уровня (в том числе корни плана счетов) виртуальные, субсчета (кроме торговых) - нет.
			if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE is_virtual != (level = 0)`); got != 0 {
				t.Errorf("%d accounts with is_virtual not matching the top level", got)
			}
			if got := env.queryInt("SELECT count(*) FROM settings"); got != 1 {
				t.Fatalf("settings rows = %d", got)
			}
			if got := env.queryStr("SELECT title || '|' || default_currency_id || '|' || language || '|' || code_separator || '|' || date_format || '|' || time_format || '|' || decimal_separator FROM settings"); got != "Home|USD|"+string(tt.language)+"|:|YYYY.MM.DD|hh:mm:ss|," {
				t.Errorf("settings = %q", got)
			}
			if got := env.queryInt("SELECT count(*) FROM account_kind"); got != int64(len(ledger.Kinds())) {
				t.Errorf("kinds = %d", got)
			}
			for _, k := range ledger.Kinds() {
				if got := env.queryStr("SELECT name FROM account_kind WHERE id = ?", string(k)); got != i18n.T(tt.language, k.NameKey()) {
					t.Errorf("kind %s name = %q", k, got)
				}
				wantInvert := int64(0)
				if k == ledger.KindLiabilities || k == ledger.KindEquity || k == ledger.KindIncome {
					wantInvert = 1
				}
				if got := env.queryInt("SELECT invert_sign FROM account_kind WHERE id = ?", string(k)); got != wantInvert {
					t.Errorf("kind %s invert_sign = %d, want %d", k, got, wantInvert)
				}
			}
			// Группа торговых счетов и торговые счета всех валют БД (с тестовыми данными - трех); с тестовыми данными еще
			// субсчета валют счетов итога, созданные закрытием периода: доходы и расходы в валюте БД, расходы в первой
			// иностранной валюте и доходы во второй.
			wantAccounts, wantForeign := countAccounts(tt.chart)+1+1, countForeign(tt.chart)
			if tt.testData {
				wantAccounts, wantForeign = wantAccounts+2+4, wantForeign+2+2
			}
			if got := env.queryInt("SELECT count(*) FROM ledger_accounts"); got != int64(wantAccounts) {
				t.Errorf("accounts = %d, want %d", got, wantAccounts)
			}
			// Коды счетов: стандартный план - числовые, тестовый - слова на языке БД.
			code := func(numeric string, slugs ...string) string {
				if !tt.testData {
					return numeric
				}
				return ledger.ChartFullCode(tt.language, slugs...)
			}
			if got := env.queryStr("SELECT name FROM ledger_accounts WHERE full_code = " + q(code("1", "assets"))); got != i18n.T(tt.language, "account.assets") {
				t.Errorf("account 1 name = %q", got)
			}
			if got := env.queryInt("SELECT count(*) FROM ledger_accounts WHERE currency_id <> 'USD'"); got != int64(wantForeign) {
				t.Errorf("%d accounts in foreign currencies, want %d", got, wantForeign)
			}
			if tt.testData {
				for slugs, cur := range map[string]string{"assets foreign foreign_first": "EUR", "assets foreign foreign_second": "GBP",
					"income freelance": "GBP", "expenses travel abroad": "EUR", "expenses travel": "USD"} {
					full := ledger.ChartFullCode(tt.language, strings.Fields(slugs)...)
					if got := env.queryStr("SELECT currency_id FROM ledger_accounts WHERE full_code = ?", full); got != cur {
						t.Errorf("currency of %s = %s, want %s", full, got, cur)
					}
				}
				if got := env.queryStr("SELECT name FROM ledger_accounts WHERE full_code = " +
					q(ledger.ChartFullCode(tt.language, "assets", "foreign", "foreign_first"))); got !=
					i18n.T(tt.language, "account.bank_foreign_account")+" EUR" {
					t.Errorf("name of the first foreign account = %q", got)
				}
			}
			if got := env.queryInt("SELECT count(*) FROM ledger_accounts WHERE balance <> 0"); (got != 0) == !tt.testData {
				t.Errorf("%d accounts with non-zero balance, test data = %v", got, tt.testData)
			}
			if got := env.queryStr("SELECT account_kind_id FROM ledger_accounts WHERE full_code = " + q(code("5", "expenses"))); got != string(ledger.KindExpenses) {
				t.Errorf("kind of the expenses root = %q", got)
			}
			if tt.testData {
				if got := env.queryStr("SELECT account_kind_id FROM ledger_accounts WHERE full_code = " + q(code("", "expenses", "housing", "rent"))); got != string(ledger.KindExpenses) {
					t.Errorf("kind of the rent account = %q", got)
				}
			}
			assertNestedSet(t, env)
			if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
				t.Errorf("user_version = %d", got)
			}
			if got := env.queryInt("PRAGMA application_id"); got != ApplicationID {
				t.Errorf("application_id = %d", got)
			}
			if got := env.files(); !slices.Equal(got, []string{"a.ledgerit"}) {
				t.Errorf("files = %v", got)
			}
		})
	}
}

func TestCreateCustomCurrency(t *testing.T) {
	tests := []struct {
		name      string
		cur       ledger.Currency
		wantCount int64
		wantRow   string // id|symbol|name|denom
	}{
		{"new id", ledger.Currency{ID: "XYZ", Symbol: "#", Name: "My coin", Denom: 1000}, 1, "XYZ|#|My coin|1000"},
		{"override ISO", ledger.Currency{ID: "USD", Symbol: "US$", Name: "Dollar", Denom: 10}, 1, "USD|US$|Dollar|10"},
		{"empty symbol is NULL", ledger.Currency{ID: "XYZ", Name: "My coin", Denom: 100}, 1, "XYZ|<null>|My coin|100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			p.Currency = tt.cur
			env.createPlain("a.ledgerit", p, Options{})
			if got := env.queryInt("SELECT count(*) FROM currency"); got != tt.wantCount {
				t.Errorf("currencies = %d, want %d", got, tt.wantCount)
			}
			row := env.queryStr("SELECT id || '|' || ifnull(symbol, '<null>') || '|' || name || '|' || denom FROM currency WHERE id = ?",
				string(tt.cur.ID))
			if row != tt.wantRow {
				t.Errorf("row = %q, want %q", row, tt.wantRow)
			}
			if got := env.queryStr("SELECT default_currency_id FROM settings"); got != string(tt.cur.ID) {
				t.Errorf("default currency = %q", got)
			}
			if got := env.queryInt("SELECT count(*) FROM ledger_accounts WHERE currency_id = ?", string(tt.cur.ID)); got == 0 {
				t.Error("accounts must use the default currency")
			}
		})
	}
}

func TestCreateValidation(t *testing.T) {
	iso := ledger.ISOCurrencies("en_US")
	tests := []struct {
		name      string
		path      Path
		mutate    func(p *CreateParams)
		wantField string
		wantKey   string
	}{
		{name: "blank title", path: "x", mutate: func(p *CreateParams) { p.Title = "  \t" },
			wantField: "title", wantKey: "dialog.create_db.error.title_required"},
		{name: "unknown language", path: "x", mutate: func(p *CreateParams) { p.Language = "xx_XX" },
			wantField: "language", wantKey: "dialog.create_db.error.language_unknown"},
		{name: "empty language", path: "x", mutate: func(p *CreateParams) { p.Language = "" },
			wantField: "language", wantKey: "dialog.create_db.error.language_unknown"},
		{name: "bad currency id", path: "x", mutate: func(p *CreateParams) { p.Currency = ledger.Currency{ID: "usd", Name: "N", Denom: 100} },
			wantField: "currency.id", wantKey: "dialog.create_db.error.code_invalid"},
		{name: "empty currency name", path: "x", mutate: func(p *CreateParams) { p.Currency.Name = "" },
			wantField: "currency.name", wantKey: "dialog.create_db.error.name_required"},
		{name: "bad denom", path: "x", mutate: func(p *CreateParams) { p.Currency.Denom = 7 },
			wantField: "currency.denom", wantKey: "dialog.create_db.error.denom_invalid"},
		{name: "separator tilde", path: "x", mutate: func(p *CreateParams) { p.CodeSeparator = "~" },
			wantField: "code_separator", wantKey: "dialog.create_db.error.separator_invalid"},
		{name: "separator two chars", path: "x", mutate: func(p *CreateParams) { p.CodeSeparator = "::" },
			wantField: "code_separator", wantKey: "dialog.create_db.error.separator_invalid"},
		{name: "separator letter", path: "x", mutate: func(p *CreateParams) { p.CodeSeparator = "a" },
			wantField: "code_separator", wantKey: "dialog.create_db.error.separator_invalid"},
		{name: "date format without day", path: "x", mutate: func(p *CreateParams) { p.DateFormat = "YYYY-MM" },
			wantField: "date_format", wantKey: "error.date_format_invalid"},
		{name: "time format without minutes", path: "x", mutate: func(p *CreateParams) { p.TimeFormat = "hh" },
			wantField: "time_format", wantKey: "error.time_format_invalid"},
		{name: "decimal separator digit", path: "x", mutate: func(p *CreateParams) { p.DecimalSeparator = cAssets },
			wantField: "decimal_separator", wantKey: "error.decimal_separator_invalid"},
		{name: "empty decimal separator", path: "x", mutate: func(p *CreateParams) { p.DecimalSeparator = "" },
			wantField: "decimal_separator", wantKey: "error.decimal_separator_invalid"},
		{name: "name conflict", path: "x",
			mutate:    func(p *CreateParams) { p.Currency = ledger.Currency{ID: "XYZ", Name: iso[0].Name, Denom: 100} },
			wantField: "currency.name", wantKey: "dialog.create_db.error.name_conflict"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			p := env.params()
			if tt.mutate != nil {
				tt.mutate(&p)
			}
			path := tt.path
			if path != "" {
				path = env.path("a.ledgerit")
			}
			vs, err := env.svc.Create(env.ctx, path, p, Options{})
			if err != nil {
				t.Fatalf("err = %v, want violations", err)
			}
			if len(vs) != 1 || vs[0].Field != tt.wantField || vs[0].Key != tt.wantKey {
				t.Fatalf("violations = %+v, want %s %s", vs, tt.wantField, tt.wantKey)
			}
			if got := env.files(); len(got) != 0 {
				t.Errorf("files left: %v", got)
			}
			if env.svc.Path() != "" {
				t.Error("no database must be open")
			}
		})
	}
}

func TestCreateReportsAllViolations(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.Title = ""
	p.CodeSeparator = "a"
	p.Currency = ledger.Currency{ID: "x", Name: "N", Denom: 100}
	vs, err := env.svc.Create(env.ctx, env.path("a.ledgerit"), p, Options{})
	if err != nil || len(vs) != 3 {
		t.Fatalf("err = %v, violations = %+v", err, vs)
	}
}

func TestCreateEmptyPath(t *testing.T) {
	env := newTestEnv(t)
	if vs, err := env.svc.Create(env.ctx, "", env.params(), Options{}); !errors.Is(err, ErrEmptyPath) || vs != nil {
		t.Fatalf("err = %v, violations = %+v, want ErrEmptyPath", err, vs)
	}
	if got := env.files(); len(got) != 0 {
		t.Errorf("files left: %v", got)
	}
}

func TestCreateAcceptsDuplicateSymbol(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.Currency = ledger.Currency{ID: "XYZ", Symbol: "$", Name: "My dollar", Denom: 100}
	p.TestData = true // иностранные валюты тестовых данных - EUR и USD (тоже "$")
	env.createPlain("a.ledgerit", p, Options{})
	if got := env.queryInt("SELECT count(*) FROM currency WHERE symbol = '$'"); got < 2 {
		t.Errorf("currencies with symbol $: %d", got)
	}
}

func TestCreateFailureIsAtomic(t *testing.T) {
	t.Run("canceled context leaves an existing target untouched", func(t *testing.T) {
		env := newTestEnv(t)
		target := env.path("a.ledgerit")
		if err := os.WriteFile(string(target), []byte("precious"), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := canceledContext()
		defer cancel()
		if _, err := env.svc.Create(ctx, target, env.params(), Options{}); err == nil {
			t.Fatal("expected an error")
		}
		if !bytes.Equal(readFile(t, string(target)), []byte("precious")) {
			t.Error("the target was modified")
		}
		if got := env.files(); !slices.Equal(got, []string{"a.ledgerit"}) {
			t.Errorf("files = %v", got)
		}
	})
	t.Run("target is a directory", func(t *testing.T) {
		env := newTestEnv(t)
		target := env.path("a.ledgerit")
		if err := os.Mkdir(string(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := env.svc.Create(env.ctx, target, env.params(), Options{}); err == nil {
			t.Fatal("expected an error")
		}
		if got := env.files(); !slices.Equal(got, []string{"a.ledgerit"}) {
			t.Errorf("files = %v", got)
		}
	})
	t.Run("directory does not exist", func(t *testing.T) {
		env := newTestEnv(t)
		if _, err := env.svc.Create(env.ctx, env.path("no/such/dir/a.ledgerit"), env.params(), Options{}); err == nil {
			t.Fatal("expected an error")
		}
	})
}

func TestCreateReplacesExistingTarget(t *testing.T) {
	env := newTestEnv(t)
	target := env.path("a.ledgerit")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.WriteFile(string(target)+suffix, []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env.create("a.ledgerit", env.params(), Options{})
	if got := env.queryStr("SELECT title FROM settings"); got != "Home" {
		t.Errorf("title = %q", got)
	}
	if got := env.files(); !slices.Equal(got, []string{"a.ledgerit"}) {
		t.Errorf("files = %v", got)
	}
}

func TestCreateOverOpenDatabase(t *testing.T) {
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{WAL: true})
	p := env.params()
	p.Title = "Again"
	env.create("a.ledgerit", p, Options{WAL: true})
	if got := env.queryStr("SELECT title FROM settings"); got != "Again" {
		t.Errorf("title = %q", got)
	}
}

// canceledContext возвращает уже отмененный контекст.
func canceledContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx, cancel
}
