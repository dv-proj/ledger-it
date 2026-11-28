package database

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// rateEnv создает БД с валютами и возвращает окружение.
func rateEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.create("a.ledgerit", env.params(), Options{})
	return env
}

// rateInput возвращает корректный курс EUR/USD на заданное время.
func rateInput(dt int64) ledger.ExchangeRateInput {
	return ledger.ExchangeRateInput{DateTime: dt, From: "EUR", To: "USD", FromAmount: 100, ToAmount: 110}
}

// mustCreate создает курс и проверяет отсутствие нарушений.
func (e *testEnv) mustCreate(in ledger.ExchangeRateInput) ledger.ExchangeRate {
	e.t.Helper()
	r, vs, err := e.svc.CreateExchangeRate(e.ctx, in)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create rate: violations = %+v, err = %v", vs, err)
	}
	return r
}

func violationKeys(vs []ledger.Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

func TestMigration6ExchangeRatesOnEmptyDB(t *testing.T) {
	env := rateEnv(t)
	if got := env.queryInt("SELECT count(*) FROM exchange_rates"); got != 0 {
		t.Errorf("rows = %d, want 0", got)
	}
	if got := env.queryInt("SELECT count(*) FROM pragma_table_list WHERE name = 'exchange_rates' AND strict = 1"); got != 1 {
		t.Error("exchange_rates must be a STRICT table")
	}
	if got := env.queryInt("SELECT count(*) FROM pragma_index_list('exchange_rates') WHERE name LIKE '%currency_id_idx'"); got != 2 {
		t.Errorf("FK indexes = %d, want 2", got)
	}
}

func TestExchangeRatesConstraints(t *testing.T) {
	const ins = "INSERT INTO exchange_rates (date_time, from_currency_id, to_currency_id, from_amount, to_amount) VALUES "
	tests := []struct {
		name    string
		query   string
		wantErr string // подстрока ошибки; пусто - запрос должен выполниться
	}{
		{"valid", ins + "(20260101000000, 'EUR', 'USD', 1, 2)", ""},
		{"equal currencies", ins + "(20260101000000, 'USD', 'USD', 1, 2)", "CHECK"},
		{"wrong order", ins + "(20260101000000, 'USD', 'EUR', 1, 2)", "CHECK"},
		{"zero from amount", ins + "(20260101000000, 'EUR', 'USD', 0, 2)", "CHECK"},
		{"negative from amount", ins + "(20260101000000, 'EUR', 'USD', -1, 2)", "CHECK"},
		{"zero to amount", ins + "(20260101000000, 'EUR', 'USD', 1, 0)", "CHECK"},
		{"negative to amount", ins + "(20260101000000, 'EUR', 'USD', 1, -2)", "CHECK"},
		{"duplicate", ins + "(20260101000000, 'EUR', 'USD', 1, 2), (20260101000000, 'EUR', 'USD', 3, 4)", "UNIQUE"},
		{"same pair another time", ins + "(20260101000000, 'EUR', 'USD', 1, 2), (20260101000001, 'EUR', 'USD', 1, 2)", ""},
		{"unknown from currency", ins + "(20260101000000, 'AAA', 'USD', 1, 2)", "FOREIGN KEY"},
		{"unknown to currency", ins + "(20260101000000, 'EUR', 'ZZZ', 1, 2)", "FOREIGN KEY"},
		{"null amount", ins + "(20260101000000, 'EUR', 'USD', NULL, 2)", "NOT NULL"},
		{"text amount in STRICT table", ins + "(20260101000000, 'EUR', 'USD', 'x', 2)", "cannot store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := rateEnv(t)
			err := env.exec(tt.query)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestExchangeRatesCurrencyRestrict(t *testing.T) {
	env := rateEnv(t)
	if err := env.exec(`INSERT INTO exchange_rates (date_time, from_currency_id, to_currency_id, from_amount, to_amount)
		VALUES (20260101000000, 'EUR', 'GBP', 1, 2)`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"DELETE FROM currency WHERE id = 'EUR'", "DELETE FROM currency WHERE id = 'GBP'",
		"UPDATE currency SET id = 'EUX' WHERE id = 'EUR'"} {
		if err := env.exec(q); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
			t.Errorf("%s: err = %v, want FOREIGN KEY", q, err)
		}
	}
	if err := env.exec("DELETE FROM currency WHERE id = 'CHF'"); err != nil {
		t.Errorf("a currency without rates must be deletable: %v", err)
	}
}

func TestExchangeRatesNoDatabase(t *testing.T) {
	env := newTestEnv(t)
	in := rateInput(20260101000000)
	if _, err := env.svc.ListCurrencies(env.ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("ListCurrencies err = %v", err)
	}
	if _, err := env.svc.ListExchangeRates(env.ctx, ledger.RateFilter{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("ListExchangeRates err = %v", err)
	}
	if _, _, err := env.svc.CreateExchangeRate(env.ctx, in); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("CreateExchangeRate err = %v", err)
	}
	if _, _, err := env.svc.UpdateExchangeRate(env.ctx, 1, in); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("UpdateExchangeRate err = %v", err)
	}
	if _, err := env.svc.DeleteExchangeRate(env.ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("DeleteExchangeRate err = %v", err)
	}
}

func TestListCurrencies(t *testing.T) {
	env := rateEnv(t)
	list, err := env.svc.ListCurrencies(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(list)) != env.queryInt(`SELECT count(*) FROM currency`) {
		t.Fatalf("got %d currencies", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i-1].ID >= list[i].ID {
			t.Fatalf("not sorted at %d: %s, %s", i, list[i-1].ID, list[i].ID)
		}
	}
	for _, c := range list {
		if c.ID == "USD" {
			if want := (ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}); c != want {
				t.Errorf("USD = %+v, want %+v", c, want)
			}
		}
	}
}

func TestCreateExchangeRateNormalizes(t *testing.T) {
	env := rateEnv(t)
	// Порядок валют обратный: курс 80 USD = 100 EUR хранится как 5 EUR = 4 USD.
	got := env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260315123045, From: "USD", To: "EUR", FromAmount: 80, ToAmount: 100})
	if got.ID != 1 || got.DateTime != 20260315123045 || got.From.ID != "EUR" || got.To.ID != "USD" ||
		got.FromAmount != 5 || got.ToAmount != 4 {
		t.Errorf("rate = %+v", got)
	}
	if got.From.Name == "" || got.To != (ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}) {
		t.Errorf("currencies = %+v / %+v", got.From, got.To)
	}
	if n := env.queryInt("SELECT from_amount * 100 + to_amount FROM exchange_rates"); n != 504 {
		t.Errorf("stored amounts = %d", n)
	}
}

func TestExchangeRateViolations(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ledger.ExchangeRateInput)
		want   [][2]string
		params map[string]string
	}{
		{"bad date", func(in *ledger.ExchangeRateInput) { in.DateTime = 20261301000000 }, [][2]string{{"date_time", "error.rate_date_invalid"}}, nil},
		{"unknown from", func(in *ledger.ExchangeRateInput) { in.From = "QQQ" }, [][2]string{{"from_currency_id", "error.rate_currency_unknown"}},
			map[string]string{"id": "QQQ"}},
		{"unknown to", func(in *ledger.ExchangeRateInput) { in.To = "QQQ" }, [][2]string{{"to_currency_id", "error.rate_currency_unknown"}},
			map[string]string{"id": "QQQ"}},
		{"same currency", func(in *ledger.ExchangeRateInput) { in.To = in.From }, [][2]string{{"to_currency_id", "error.rate_currency_same"}}, nil},
		{"zero amount", func(in *ledger.ExchangeRateInput) { in.FromAmount = 0 }, [][2]string{{"from_amount", "error.rate_amount_invalid"}}, nil},
		{"negative amount", func(in *ledger.ExchangeRateInput) { in.ToAmount = -5 }, [][2]string{{"to_amount", "error.rate_amount_invalid"}}, nil},
		{"several", func(in *ledger.ExchangeRateInput) { in.DateTime, in.FromAmount = 5, 0 },
			[][2]string{{"date_time", "error.rate_date_invalid"}, {"from_amount", "error.rate_amount_invalid"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := rateEnv(t)
			in := rateInput(20260315123045)
			tt.mutate(&in)
			for _, op := range []string{"create", "update"} {
				var (
					vs  []ledger.Violation
					err error
				)
				if op == "create" {
					_, vs, err = env.svc.CreateExchangeRate(env.ctx, in)
				} else {
					id := env.mustCreate(rateInput(20260101000000)).ID
					_, vs, err = env.svc.UpdateExchangeRate(env.ctx, id, in)
				}
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(violationKeys(vs), tt.want) {
					t.Fatalf("%s: violations = %+v, want %v", op, vs, tt.want)
				}
				if tt.params != nil && !reflect.DeepEqual(vs[0].Params, tt.params) {
					t.Errorf("%s: params = %v, want %v", op, vs[0].Params, tt.params)
				}
			}
			// Ничего не сохранено: остался только курс, созданный для проверки изменения.
			if got := env.queryInt("SELECT count(*) FROM exchange_rates"); got != 1 {
				t.Errorf("rows = %d, want 1", got)
			}
			if got := env.queryInt("SELECT date_time FROM exchange_rates"); got != 20260101000000 {
				t.Errorf("the stored rate changed: date_time = %d", got)
			}
		})
	}
}

func TestExchangeRateDuplicate(t *testing.T) {
	env := rateEnv(t)
	first := env.mustCreate(rateInput(20260101000000))
	other := env.mustCreate(rateInput(20260102000000))

	// Дубликат определяется по нормализованной паре, в том числе при обратном порядке валют.
	swapped := ledger.ExchangeRateInput{DateTime: 20260101000000, From: "USD", To: "EUR", FromAmount: 7, ToAmount: 9}
	want := [][2]string{{"date_time", "error.rate_duplicate"}}
	if _, vs, err := env.svc.CreateExchangeRate(env.ctx, swapped); err != nil || !reflect.DeepEqual(violationKeys(vs), want) {
		t.Errorf("create duplicate: violations = %+v, err = %v", vs, err)
	}
	// Перенос другого курса на занятое время - дубликат.
	if _, vs, err := env.svc.UpdateExchangeRate(env.ctx, other.ID, rateInput(20260101000000)); err != nil ||
		!reflect.DeepEqual(violationKeys(vs), want) {
		t.Errorf("update duplicate: violations = %+v, err = %v", vs, err)
	}
	// Курс не конфликтует сам с собой.
	upd := rateInput(20260101000000)
	upd.FromAmount, upd.ToAmount = 3, 5
	got, vs, err := env.svc.UpdateExchangeRate(env.ctx, first.ID, upd)
	if err != nil || len(vs) > 0 || got.ID != first.ID || got.FromAmount != 3 || got.ToAmount != 5 {
		t.Errorf("update itself: rate = %+v, violations = %+v, err = %v", got, vs, err)
	}
	// Та же пара в другое время или другая пара в то же время - не дубликат.
	if _, vs, err = env.svc.CreateExchangeRate(env.ctx, rateInput(20260103000000)); err != nil || len(vs) > 0 {
		t.Errorf("another time: violations = %+v, err = %v", vs, err)
	}
	in := rateInput(20260101000000)
	in.To = "GBP"
	if _, vs, err = env.svc.CreateExchangeRate(env.ctx, in); err != nil || len(vs) > 0 {
		t.Errorf("another pair: violations = %+v, err = %v", vs, err)
	}
}

func TestUpdateExchangeRate(t *testing.T) {
	env := rateEnv(t)
	r := env.mustCreate(rateInput(20260101000000))
	got, vs, err := env.svc.UpdateExchangeRate(env.ctx, r.ID, ledger.ExchangeRateInput{DateTime: 20260202030405,
		From: "USD", To: "GBP", FromAmount: 10, ToAmount: 4})
	if err != nil || len(vs) > 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	// GBP < USD: пара меняется местами, суммы сокращаются на 2.
	if got.ID != r.ID || got.DateTime != 20260202030405 || got.From.ID != "GBP" || got.To.ID != "USD" ||
		got.FromAmount != 2 || got.ToAmount != 5 {
		t.Errorf("rate = %+v", got)
	}
	if n := env.queryInt("SELECT count(*) FROM exchange_rates"); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
	for _, id := range []ledger.RateID{999, 0, -1} {
		if _, _, err = env.svc.UpdateExchangeRate(env.ctx, id, rateInput(20260101000000)); !errors.Is(err, ErrRateNotFound) {
			t.Errorf("id %d: err = %v, want ErrRateNotFound", id, err)
		}
	}
}

func TestDeleteExchangeRate(t *testing.T) {
	env := rateEnv(t)
	keep := env.mustCreate(rateInput(20260101000000))
	r := env.mustCreate(rateInput(20260202000000))
	if vs, err := env.svc.DeleteExchangeRate(env.ctx, r.ID); err != nil || len(vs) > 0 {
		t.Fatalf("vs = %v, err = %v", vs, err)
	}
	if n := env.queryInt("SELECT count(*) FROM exchange_rates WHERE id = " + strconv.FormatInt(int64(r.ID), 10)); n != 0 {
		t.Errorf("deleted row still present: %d", n)
	}
	if n := env.queryInt("SELECT count(*) FROM exchange_rates"); n != 1 {
		t.Errorf("rows = %d, want 1 (id %d kept)", n, keep.ID)
	}
	for _, id := range []ledger.RateID{r.ID, 999, 0, -1} {
		if _, err := env.svc.DeleteExchangeRate(env.ctx, id); !errors.Is(err, ErrRateNotFound) {
			t.Errorf("id %d: err = %v, want ErrRateNotFound", id, err)
		}
	}
}

func TestListExchangeRates(t *testing.T) {
	env := rateEnv(t)
	mk := func(dt int64, from, to ledger.CurrencyID) ledger.RateID {
		return env.mustCreate(ledger.ExchangeRateInput{DateTime: dt, From: from, To: to, FromAmount: 1, ToAmount: 2}).ID
	}
	a := mk(20260101000000, "EUR", "USD")
	b := mk(20260103000000, "EUR", "GBP")
	c := mk(20260103000000, "EUR", "USD")
	d := mk(20260103000000, "CHF", "USD")
	e := mk(20260102120000, "GBP", "USD")

	tests := []struct {
		name string
		f    ledger.RateFilter
		want []ledger.RateID
	}{
		// Порядок: date_time по убыванию, затем from_currency_id, to_currency_id.
		{"all ordered", ledger.RateFilter{}, []ledger.RateID{d, b, c, e, a}},
		{"date from inclusive", ledger.RateFilter{DateFrom: 20260102120000}, []ledger.RateID{d, b, c, e}},
		{"date to inclusive", ledger.RateFilter{DateTo: 20260102120000}, []ledger.RateID{e, a}},
		{"date range", ledger.RateFilter{DateFrom: 20260102000000, DateTo: 20260102235959}, []ledger.RateID{e}},
		{"currency either side", ledger.RateFilter{Currency: "GBP"}, []ledger.RateID{b, e}},
		{"currency first side", ledger.RateFilter{Currency: "CHF"}, []ledger.RateID{d}},
		{"currency and dates", ledger.RateFilter{Currency: "USD", DateFrom: 20260103000000}, []ledger.RateID{d, c}},
		{"nothing matches", ledger.RateFilter{Currency: "JPY"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := env.svc.ListExchangeRates(env.ctx, tt.f)
			if err != nil {
				t.Fatal(err)
			}
			var got []ledger.RateID
			for _, r := range list {
				got = append(got, r.ID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
		})
	}
	list, err := env.svc.ListExchangeRates(env.ctx, ledger.RateFilter{Currency: "CHF"})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if r := list[0]; r.From.ID != "CHF" || r.From.Name == "" || r.From.Denom == 0 || r.To.Symbol != "$" || r.To.Denom != 100 {
		t.Errorf("currencies are not fully loaded: %+v", r)
	}
}

// Поиск курса: прямой курс пары в любом направлении (последний не позже даты), кросс-курс только через валюту БД по
// умолчанию, одинаковые валюты - 1:1; суммы курса сокращены.
func TestResolveRate(t *testing.T) {
	env := rateEnv(t)
	for _, in := range []ledger.ExchangeRateInput{
		{DateTime: 20260101000000, From: "EUR", To: "USD", FromAmount: 100, ToAmount: 110},
		{DateTime: 20260201000000, From: "EUR", To: "USD", FromAmount: 100, ToAmount: 120},
		{DateTime: 20260101000000, From: "CHF", To: "USD", FromAmount: 100, ToAmount: 125},
		// Пара без валюты БД: кросс-курс через EUR не строится.
		{DateTime: 20260101000000, From: "EUR", To: "GBP", FromAmount: 10, ToAmount: 8},
		{DateTime: 20260101000000, From: "EUR", To: "JPY", FromAmount: 1, ToAmount: 160},
	} {
		env.mustCreate(in)
	}
	tests := []struct {
		name     string
		from, to ledger.CurrencyID
		at       int64
		want     string // "from/to" или "none"
	}{
		{"direct", "EUR", "USD", 20260115000000, "10/11"},
		{"reverse direction", "USD", "EUR", 20260115000000, "11/10"},
		{"latest rate not after the date", "EUR", "USD", 20260215000000, "5/6"},
		{"rate at exactly the date", "EUR", "USD", 20260201000000, "5/6"},
		{"before the first rate", "EUR", "USD", 20251231000000, "none"},
		{"cross rate via the default currency", "CHF", "EUR", 20260115000000, "22/25"},
		{"cross rate, reverse", "EUR", "CHF", 20260115000000, "25/22"},
		{"cross rate uses rates not after the date", "CHF", "EUR", 20260215000000, "24/25"},
		{"no cross rate via another currency", "GBP", "JPY", 20260115000000, "none"},
		{"no rate", "GBP", "USD", 20260115000000, "none"},
		{"same currency", "USD", "USD", 20260115000000, "1/1"},
		{"unknown currency", "XXX", "USD", 20260115000000, "none"},
		{"unknown same currency", "XXX", "XXX", 20260115000000, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to, found, err := env.svc.ResolveRate(env.ctx, tt.from, tt.to, tt.at)
			got := "none"
			if found {
				got = strconv.FormatInt(int64(from), 10) + "/" + strconv.FormatInt(int64(to), 10)
			}
			if err != nil || got != tt.want {
				t.Errorf("rate = %s, err = %v, want %s", got, err, tt.want)
			}
		})
	}
	// Прямой курс важнее кросс-курса.
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260110000000, From: "CHF", To: "EUR", FromAmount: 1, ToAmount: 1})
	if from, to, found, err := env.svc.ResolveRate(env.ctx, "CHF", "EUR", 20260115000000); err != nil || !found || from != 1 || to != 1 {
		t.Errorf("direct over cross: %d/%d, %v, %v", from, to, found, err)
	}
	// Нулевая дата - текущий момент.
	fixNow(t, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	if from, to, found, err := env.svc.ResolveRate(env.ctx, "EUR", "USD", 0); err != nil || !found || from != 10 || to != 11 {
		t.Errorf("rate now: %d/%d, %v, %v", from, to, found, err)
	}
}

// Кросс-курс, сокращенные суммы которого не помещаются в int64, считается отсутствующим.
func TestResolveRateOverflow(t *testing.T) {
	env := rateEnv(t)
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "CHF", To: "USD", FromAmount: 1, ToAmount: 10000000019})
	env.mustCreate(ledger.ExchangeRateInput{DateTime: 20260101000000, From: "EUR", To: "USD", FromAmount: 10000000033, ToAmount: 1})
	if from, to, found, err := env.svc.ResolveRate(env.ctx, "CHF", "EUR", 20260115000000); err != nil || found {
		t.Errorf("rate = %d/%d, found = %v, err = %v, want none", from, to, found, err)
	}
}

func TestResolveRateNoDatabase(t *testing.T) {
	if _, _, _, err := New().ResolveRate(context.Background(), "EUR", "USD", 0); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("err = %v", err)
	}
}
