package ledger

import (
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
)

func TestDenomValid(t *testing.T) {
	for _, tc := range []struct {
		d    Denom
		want bool
	}{{1, true}, {100, true}, {1000000, true}, {0, false}, {-1, false}, {5, false}, {10000000, false}} {
		if got := tc.d.Valid(); got != tc.want {
			t.Errorf("Denom(%d).Valid() = %v, want %v", tc.d, got, tc.want)
		}
	}
}

func TestCurrencyValidate(t *testing.T) {
	ok := Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid currency: %v", err)
	}
	for name, mod := range map[string]func(*Currency){
		"empty id":      func(c *Currency) { c.ID = "" },
		"lowercase id":  func(c *Currency) { c.ID = "usd" },
		"digit first":   func(c *Currency) { c.ID = "1AB" },
		"long id":       func(c *Currency) { c.ID = "ABCDEFGHIJK" },
		"empty name":    func(c *Currency) { c.Name = "  " },
		"padded name":   func(c *Currency) { c.Name = " X" },
		"padded symbol": func(c *Currency) { c.Symbol = "$ " },
		"long symbol":   func(c *Currency) { c.Symbol = "123456789" },
		"bad denom":     func(c *Currency) { c.Denom = 7 },
	} {
		c := ok
		mod(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	c := ok
	c.Symbol = ""
	if err := c.Validate(); err != nil {
		t.Errorf("empty symbol: %v", err)
	}
}

func TestISOCurrencies(t *testing.T) {
	for _, lang := range i18n.Languages() {
		list := ISOCurrencies(lang)
		if len(list) < 100 {
			t.Fatalf("%s: too few currencies: %d", lang, len(list))
		}
		ids := map[CurrencyID]bool{}
		names := map[string]CurrencyID{}
		for i, c := range list {
			if err := c.Validate(); err != nil {
				t.Errorf("%s %s: %v", lang, c.ID, err)
			}
			if i > 0 && list[i-1].ID >= c.ID {
				t.Errorf("%s: not sorted at %s", lang, c.ID)
			}
			if ids[c.ID] {
				t.Errorf("duplicate id %s", c.ID)
			}
			ids[c.ID] = true
			if c.Name == "currency."+string(c.ID) {
				t.Errorf("%s %s: no translation", lang, c.ID)
			}
			if prev, dup := names[c.Name]; dup {
				t.Errorf("%s: name %q used by %s and %s", lang, c.Name, prev, c.ID)
			}
			names[c.Name] = c.ID
		}
	}
}

func TestISOCurrency(t *testing.T) {
	c, ok := ISOCurrency(i18n.Default, "USD")
	if !ok || c.Symbol != "$" || c.Denom != 100 || c.Name != "US Dollar" {
		t.Errorf("USD: %+v %v", c, ok)
	}
	if c, ok = ISOCurrency(i18n.Default, "JPY"); !ok || c.Denom != 1 {
		t.Errorf("JPY: %+v %v", c, ok)
	}
	if _, ok = ISOCurrency(i18n.Default, "XAU"); ok {
		t.Error("XAU must not be present")
	}
}

func TestAccountCodeValidate(t *testing.T) {
	for _, tc := range []struct {
		code AccountCode
		ok   bool
	}{{"1", true}, {"A-01", true}, {"", false}, {"a~b", false}, {" 1", false}, {"1 ", false}} {
		if err := tc.code.Validate(); (err == nil) != tc.ok {
			t.Errorf("%q: err=%v, want ok=%v", tc.code, err, tc.ok)
		}
	}
}

func TestFullCode(t *testing.T) {
	if got := FullCode("1", "20", "01"); got != "1~20~01" {
		t.Errorf("got %q", got)
	}
	if got := FullCode(); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestValidateSeparator(t *testing.T) {
	for _, tc := range []struct {
		sep string
		ok  bool
	}{{":", true}, {".", true}, {"-", true}, {"·", true}, {"", false}, {"::", false}, {"~", false}, {"a", false}, {"5", false}, {" ", false}, {"я", false}} {
		if err := ValidateSeparator(tc.sep); (err == nil) != tc.ok {
			t.Errorf("%q: err=%v, want ok=%v", tc.sep, err, tc.ok)
		}
	}
}

func TestKinds(t *testing.T) {
	want := []KindID{KindAssets, KindLiabilities, KindEquity, KindIncome, KindExpenses, KindTrading}
	if !slices.Equal(Kinds(), want) {
		t.Fatalf("kinds: %v", Kinds())
	}
	for _, lang := range i18n.Languages() {
		for _, k := range Kinds() {
			if i18n.T(lang, k.NameKey()) == k.NameKey() {
				t.Errorf("%s: no translation for %s", lang, k.NameKey())
			}
		}
	}
}

// walk обходит план счетов с глубиной (корень - 1).
func walk(accs []ChartAccount, depth int, fn func(a ChartAccount, depth int)) {
	for _, a := range accs {
		fn(a, depth)
		walk(a.Children, depth+1, fn)
	}
}

func checkChart(t *testing.T, chart []ChartAccount) {
	t.Helper()
	var checkLevel func(accs []ChartAccount, kind KindID)
	checkLevel = func(accs []ChartAccount, kind KindID) {
		seen := map[AccountCode]bool{}
		for _, a := range accs {
			for _, lang := range i18n.Languages() {
				code := a.CodeIn(lang)
				if err := code.Validate(); err != nil {
					t.Errorf("%s: code %q: %v", lang, code, err)
				}
				if strings.ContainsAny(string(code), ".:/-| ") {
					t.Errorf("%s: code %q has a separator-like character", lang, code)
				}
				if seen[AccountCode(string(lang)+":"+string(code))] {
					t.Errorf("%s: duplicate sibling code %q", lang, code)
				}
				seen[AccountCode(string(lang)+":"+string(code))] = true
			}
			if kind != "" && a.Kind != kind {
				t.Errorf("account %q: kind %q, want %q", a.Code, a.Kind, kind)
			}
			if !strings.HasPrefix(a.NameKey, "account.") {
				t.Errorf("account %q: bad name key %q", a.Code, a.NameKey)
			}
			for _, lang := range i18n.Languages() {
				if i18n.T(lang, a.NameKey) == a.NameKey {
					t.Errorf("%s: no translation for %s", lang, a.NameKey)
				}
			}
			checkLevel(a.Children, a.Kind)
		}
	}
	checkLevel(chart, "")
}

func TestDefaultChart(t *testing.T) {
	chart := DefaultChart()
	checkChart(t, chart)
	if len(chart) != 5 {
		t.Fatalf("roots: %d", len(chart))
	}
	kinds := map[KindID]bool{}
	for _, a := range chart {
		kinds[a.Kind] = true
		// Под капиталом - только счета итога закрытия периода.
		if a.Kind == KindEquity {
			if len(a.Children) != 2 || a.Children[0].PeriodClose != PeriodCloseIncome ||
				a.Children[1].PeriodClose != PeriodCloseExpense {
				t.Errorf("equity root children = %+v", a.Children)
			}
			continue
		}
		// Остальные корни виртуальные: у каждого ровно один субсчет "1" для проводок.
		if len(a.Children) != 1 || a.Children[0].Code != "1" || len(a.Children[0].Children) != 0 {
			t.Errorf("root %q children = %+v", a.Code, a.Children)
		}
	}
	if len(kinds) != 5 {
		t.Errorf("kinds not distinct: %v", kinds)
	}
}

func TestTestChart(t *testing.T) {
	chart := TestChart("USD")
	checkChart(t, chart)
	if len(chart) != 5 {
		t.Fatalf("roots: %d", len(chart))
	}
	deep := false
	walk(chart, 1, func(_ ChartAccount, depth int) { deep = deep || depth >= 3 })
	if !deep {
		t.Error("no account at depth 3")
	}
}

func TestChartForeignCurrencies(t *testing.T) {
	walk(DefaultChart(), 1, func(a ChartAccount, _ int) {
		if a.Currency != "" {
			t.Errorf("default chart account %q has a currency %q", a.Code, a.Currency)
		}
	})
	for def, want := range map[CurrencyID][2]CurrencyID{"USD": {"EUR", "GBP"}, "EUR": {"USD", "GBP"}, "RUB": {"EUR", "USD"}} {
		got := map[CurrencyID]int{}
		walk(TestChart(def), 1, func(a ChartAccount, _ int) {
			if a.Currency != "" {
				got[a.Currency]++
			}
			if a.Currency == def {
				t.Errorf("%s: account %q is in the default currency", def, a.Code)
			}
		})
		if TestForeignCurrencies(def) != want || got[want[0]] != 2 || got[want[1]] != 2 || len(got) != 2 {
			t.Errorf("%s: foreign currencies = %v, accounts = %v, want %v", def, TestForeignCurrencies(def), got, want)
		}
	}
}

func TestKindInvertSign(t *testing.T) {
	want := map[KindID]bool{KindAssets: false, KindLiabilities: true, KindEquity: true, KindIncome: true, KindExpenses: false, KindTrading: false}
	for _, k := range Kinds() {
		if k.InvertSign() != want[k] {
			t.Errorf("%s: InvertSign = %v, want %v", k, k.InvertSign(), want[k])
		}
	}
	if KindID("custom").InvertSign() {
		t.Error("an unknown kind must not invert the sign")
	}
}

func TestTestChartTextCodes(t *testing.T) {
	if got := ChartFullCode("en_US", "assets", "bank", "checking"); got != "ASSETS~BANK~CHECKING" {
		t.Errorf("en_US full code = %q", got)
	}
	if got := ChartFullCode("ru_RU", "assets", "bank", "checking"); got != "АКТИВЫ~БАНК~РАСЧЕТНЫЙ" {
		t.Errorf("ru_RU full code = %q", got)
	}
	// Стандартный план - числовые коды, тестовый - слова с ключами перевода.
	for _, a := range DefaultChart() {
		if a.CodeKey != "" || a.Code == "" {
			t.Errorf("default chart root %+v", a)
		}
	}
	for _, a := range TestChart("USD") {
		if a.CodeKey == "" || a.Code != "" || a.CodeIn("en_US") == "" {
			t.Errorf("test chart root %+v", a)
		}
	}
}

func TestChartIsFreshCopy(t *testing.T) {
	a := TestChart("USD")
	a[0].Children[0].CodeKey = "changed"
	a[0].Children = a[0].Children[:1]
	if b := TestChart("USD"); b[0].Children[0].CodeKey != "accountcode.cash" || len(b[0].Children) != 6 {
		t.Error("shared state mutated")
	}
}

func TestDateFormatProblem(t *testing.T) {
	for _, tc := range []struct {
		format string
		ok     bool
	}{
		{"YYYY-MM-DD", true}, {"DD.MM.YYYY", true}, {"MM/DD/YYYY", true}, {"YYYYMMDD", true}, {"YYYY MM DD", true},
		{"", false}, {"YYYY-MM", false}, {"YYYY-MM-DD-DD", false}, {"YYYY-MM-DDD", false},
		{"YY-MM-DD", true}, {"DD.MM.YY", true}, {"DDMMYY", true}, {"MM/DD/YY", true},
		{"YY-YYYY-MM-DD", false}, {"YY-MM-DD-YY", false}, {"YYY-MM-DD", false}, {"YYYYY-MM-DD", false}, {"Y-MM-DD", false}, {"MM-DD", false},
		{"YYYY-MM-D", false}, {"yyyy-mm-dd", false}, {"YYYY-MM-DD1", false}, {"YYYY-MM-DDx", false},
	} {
		if got := dateFormatProblem(tc.format); (got == "") != tc.ok {
			t.Errorf("%q: problem = %q, want ok=%v", tc.format, got, tc.ok)
		}
	}
}

func TestTimeFormatProblem(t *testing.T) {
	for _, tc := range []struct {
		format string
		ok     bool
	}{
		{"hh:mm:ss", true}, {"hh:mm", true}, {"hh.mm.ss", true}, {"hhmmss", true}, {"hh mm", true},
		{"", false}, {"hh", false}, {"mm:ss", false}, {"hh:mm:ss:ss", false}, {"hh:mm:mm", false},
		{"HH:mm", false}, {"hh:mm:s", false}, {"hh:mm 1", false}, {"hh:mmm", false},
	} {
		if got := timeFormatProblem(tc.format); (got == "") != tc.ok {
			t.Errorf("%q: problem = %q, want ok=%v", tc.format, got, tc.ok)
		}
	}
}

func TestDecimalSeparatorProblem(t *testing.T) {
	for _, tc := range []struct {
		sep string
		ok  bool
	}{{".", true}, {",", true}, {"·", true}, {"'", true}, {"", false}, {"..", false}, {"5", false}, {"a", false}, {"я", false}} {
		if got := decimalSeparatorProblem(tc.sep); (got == "") != tc.ok {
			t.Errorf("%q: problem = %q, want ok=%v", tc.sep, got, tc.ok)
		}
	}
}

func TestFormatViolationsFields(t *testing.T) {
	vs := FormatViolations(Formats{CodeSeparator: "a", DateFormat: "x", TimeFormat: "x", DecimalSeparator: "x"})
	want := []struct{ field, key string }{
		{"code_separator", KeySeparatorInvalid}, {"date_format", "error.date_format_invalid"},
		{"time_format", "error.time_format_invalid"}, {"decimal_separator", "error.decimal_separator_invalid"},
	}
	if len(vs) != len(want) {
		t.Fatalf("violations = %+v", vs)
	}
	for i, w := range want {
		if vs[i].Field != w.field || vs[i].Key != w.key || vs[i].Message == "" {
			t.Errorf("violation %d = %+v, want %v", i, vs[i], w)
		}
	}
	if vs = FormatViolations(Formats{CodeSeparator: ":", DateFormat: "YYYY-MM-DD", TimeFormat: "hh:mm:ss", DecimalSeparator: "."}); len(vs) != 0 {
		t.Errorf("valid formats: %+v", vs)
	}
}

func TestCurrencyRefViolationsUseShortFieldNames(t *testing.T) {
	vs := CurrencyRefViolations(Currency{ID: "bad", Symbol: " ", Name: "", Denom: 3})
	var fields []string
	for _, v := range vs {
		fields = append(fields, v.Field)
	}
	want := []string{"id", "name", "symbol", "denom"}
	if !slices.Equal(fields, want) {
		t.Errorf("fields = %v, want %v", fields, want)
	}
	if vs := CurrencyRefViolations(Currency{ID: "XYZ", Name: "Coin", Denom: 100}); len(vs) != 0 {
		t.Errorf("violations = %+v, want none", vs)
	}
}

func TestCurrencyUsedViolation(t *testing.T) {
	v := CurrencyUsed(FieldRefCurrencyDenom, "USD", []string{"ledger_accounts", "settings"})
	if v.Field != "denom" || v.Key != "error.currency_used" || v.Params["tables"] != "ledger_accounts, settings" ||
		!strings.Contains(v.Message, "USD") {
		t.Errorf("violation = %+v", v)
	}
}
