package database

import (
	"slices"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestBuildAccounts(t *testing.T) {
	chart := []ledger.ChartAccount{
		{Code: "1", NameKey: "account.assets", Kind: ledger.KindAssets, Children: []ledger.ChartAccount{
			{Code: "10", NameKey: "account.cash", Kind: ledger.KindAssets},
			{Code: "20", NameKey: "account.bank", Kind: ledger.KindAssets, Children: []ledger.ChartAccount{
				{Code: "01", NameKey: "account.bank_checking", Kind: ledger.KindAssets},
			}},
		}},
		{Code: "2", NameKey: "account.liabilities", Kind: ledger.KindLiabilities},
	}
	got := buildAccounts(chart, "en_US")
	want := []accountRow{
		{Lft: 1, Rgt: 8, Level: 0, Code: "1", FullCode: "1", Name: i18n.T("en_US", "account.assets"), Kind: ledger.KindAssets},
		{Lft: 2, Rgt: 3, Level: 1, Code: "10", FullCode: "1~10", Name: i18n.T("en_US", "account.cash"), Kind: ledger.KindAssets},
		{Lft: 4, Rgt: 7, Level: 1, Code: "20", FullCode: "1~20", Name: i18n.T("en_US", "account.bank"), Kind: ledger.KindAssets},
		{Lft: 5, Rgt: 6, Level: 2, Code: "01", FullCode: "1~20~01", Name: i18n.T("en_US", "account.bank_checking"),
			Kind: ledger.KindAssets},
		{Lft: 9, Rgt: 10, Level: 0, Code: "2", FullCode: "2", Name: i18n.T("en_US", "account.liabilities"),
			Kind: ledger.KindLiabilities},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got = buildAccounts(nil, "en_US"); len(got) != 0 {
		t.Errorf("empty chart: %+v", got)
	}
}

// Справочник новой БД - только валюта пользователя; с тестовыми данными - еще две иностранные валюты из ISO.
func TestBuildCurrencies(t *testing.T) {
	user := ledger.Currency{ID: "USD", Symbol: "US$", Name: "Dollar!", Denom: 10}
	if got := buildCurrencies("en_US", user, false); len(got) != 1 || got[0] != user {
		t.Fatalf("without test data = %+v, want only %+v", got, user)
	}
	got := buildCurrencies("en_US", user, true)
	foreign := ledger.TestForeignCurrencies(user.ID)
	if len(got) != 3 || got[0] != user {
		t.Fatalf("with test data = %+v", got)
	}
	for i, c := range got[1:] {
		if c.ID != foreign[i] || c.Name == "" || c.Denom <= 0 {
			t.Errorf("foreign currency %d = %+v, want ISO %s", i, c, foreign[i])
		}
	}
}

// Тестовый план строится с текстовыми кодами на языке БД, стандартный - с числовыми.
func TestBuildAccountsTextCodes(t *testing.T) {
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		rows := buildAccounts(ledger.TestChart("USD"), lang)
		byFull := map[string]accountRow{}
		for _, r := range rows {
			if err := r.Code.Validate(); err != nil {
				t.Errorf("%s: code %q: %v", lang, r.Code, err)
			}
			if _, dup := byFull[r.FullCode]; dup {
				t.Errorf("%s: duplicate full code %q", lang, r.FullCode)
			}
			byFull[r.FullCode] = r
		}
		full := ledger.ChartFullCode(lang, "assets", "bank", "checking")
		if r, ok := byFull[full]; !ok || r.Level != 2 || string(r.Code) != i18n.T(lang, "accountcode.checking") ||
			r.Kind != ledger.KindAssets {
			t.Errorf("%s: account %q = %+v, ok = %v", lang, full, r, ok)
		}
		if _, ok := byFull[ledger.ChartFullCode(lang, "expenses", "travel", "abroad")]; !ok {
			t.Errorf("%s: travel account not found", lang)
		}
	}
	for _, r := range buildAccounts(ledger.DefaultChart(), "ru_RU") {
		if r.PeriodClose != "" {
			// Счета результата закрытия периода - под капиталом "3".
			if r.Level != 1 || !strings.HasPrefix(r.FullCode, "3"+ledger.FullCodeSeparator) {
				t.Errorf("default chart period close row %+v must be under equity", r)
			}
			continue
		}
		if r.Level == 0 {
			if r.FullCode != string(r.Code) || r.Code == "" || r.Code[0] < '1' || r.Code[0] > '5' {
				t.Errorf("default chart root %+v must have a numeric code", r)
			}
			continue
		}
		// Субсчет для проводок под виртуальным корнем: код "1".
		if r.Level != 1 || r.Code != "1" {
			t.Errorf("default chart row %+v must be subaccount 1 of a root", r)
		}
	}
}
