package database

import (
	"slices"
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

func TestBuildCurrencies(t *testing.T) {
	isoCount := len(ledger.ISOCurrencies("en_US"))
	tests := []struct {
		name    string
		user    ledger.Currency
		wantLen int
		check   func(t *testing.T, got []ledger.Currency)
	}{
		{name: "new id is appended", user: ledger.Currency{ID: "XYZ", Symbol: "#", Name: "My coin", Denom: 1000},
			wantLen: isoCount + 1},
		{name: "ISO id is replaced", user: ledger.Currency{ID: "USD", Symbol: "US$", Name: "Dollar!", Denom: 10}, wantLen: isoCount,
			check: func(t *testing.T, got []ledger.Currency) {
				for _, c := range got {
					if c.ID == "USD" && (c.Symbol != "US$" || c.Name != "Dollar!" || c.Denom != 10) {
						t.Errorf("USD = %+v", c)
					}
				}
			}},
		{name: "empty symbol", user: ledger.Currency{ID: "XYZ", Name: "My coin", Denom: 100}, wantLen: isoCount + 1},
		{name: "duplicate symbol is accepted", user: ledger.Currency{ID: "XYZ", Symbol: "$", Name: "My coin", Denom: 100}, wantLen: isoCount + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildCurrencies("en_US", tt.user)
			if len(got) != tt.wantLen {
				t.Fatalf("len = %d, want %d", len(got), tt.wantLen)
			}
			if tt.check != nil {
				tt.check(t, got)
			}
		})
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
		if r.FullCode != string(r.Code) || r.Code == "" || r.Code[0] < '1' || r.Code[0] > '5' {
			t.Errorf("default chart row %+v must have a numeric code", r)
		}
	}
}
