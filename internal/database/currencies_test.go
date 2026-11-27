package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// myCoin - своя валюта, на которую в новой БД нет ссылок.
var myCoin = ledger.Currency{ID: "XYZ", Symbol: "X", Name: "My coin", Denom: 100}

// mustCreateCurrency создает валюту и проверяет отсутствие нарушений.
func (e *testEnv) mustCreateCurrency(c ledger.Currency) ledger.Currency {
	e.t.Helper()
	got, vs, err := e.svc.CreateCurrency(e.ctx, c)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create currency: violations = %+v, err = %v", vs, err)
	}
	return got
}

// usedFlags возвращает коды использованных валют справочника.
func (e *testEnv) usedFlags() []string {
	e.t.Helper()
	rows, err := e.svc.ListCurrencyRows(e.ctx)
	if err != nil {
		e.t.Fatalf("list currency rows: %v", err)
	}
	var used []string
	for _, r := range rows {
		if r.Used {
			used = append(used, string(r.Currency.ID))
		}
	}
	return used
}

func TestCurrencyRefsAreFoundDynamically(t *testing.T) {
	env := rateEnv(t)
	refs, err := currencyRefs(env.ctx, env.svc.DB())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, r := range refs {
		got[r.table] = r.columns
	}
	want := map[string][]string{
		"contract_table":       {"currency_id"},
		"exchange_rates":       {"from_currency_id", "to_currency_id"},
		"item_stocks":          {"currency_id"},
		"ledger_accounts":      {"currency_id"},
		"period_close_account": {"currency_id"},
		"settings":             {"default_currency_id"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("refs = %v, want %v", got, want)
	}

	// Новая таблица со ссылкой на валюту подхватывается без изменений кода.
	if err = env.exec(`CREATE TABLE journal (id INTEGER PRIMARY KEY, cur TEXT NOT NULL REFERENCES currency (id)) STRICT`); err != nil {
		t.Fatal(err)
	}
	env.mustCreateCurrency(myCoin)
	if err = env.exec(`INSERT INTO journal (cur) VALUES ('XYZ')`); err != nil {
		t.Fatal(err)
	}
	if used := env.usedFlags(); !reflect.DeepEqual(used, []string{"USD", "XYZ"}) {
		t.Errorf("used = %v, want [USD XYZ]", used)
	}
	vs, err := env.svc.DeleteCurrency(env.ctx, "XYZ")
	if err != nil || len(vs) != 1 || vs[0].Params["tables"] != "journal" {
		t.Errorf("delete: violations = %+v, err = %v", vs, err)
	}
}

func TestListCurrencyRowsUsedFlags(t *testing.T) {
	env := rateEnv(t)
	rows, err := env.svc.ListCurrencyRows(env.ctx)
	if err != nil || int64(len(rows)) != env.queryInt(`SELECT count(*) FROM currency`) {
		t.Fatalf("rows = %d, err = %v", len(rows), err)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].Currency.ID >= rows[i].Currency.ID {
			t.Fatalf("rows are not ordered by id: %s, %s", rows[i-1].Currency.ID, rows[i].Currency.ID)
		}
	}
	// В новой БД используется только валюта по умолчанию (она же валюта счетов).
	if used := env.usedFlags(); !reflect.DeepEqual(used, []string{"USD"}) {
		t.Fatalf("used = %v, want [USD]", used)
	}
	usd := rows[indexOfCurrency(t, rows, "USD")]
	if usd.Currency.Symbol != "$" || usd.Currency.Name != "US Dollar" || usd.Currency.Denom != 100 {
		t.Errorf("usd = %+v", usd)
	}

	// Курс делает используемыми обе валюты пары.
	env.mustCreate(rateInput(20260101000000))
	if used := env.usedFlags(); !reflect.DeepEqual(used, []string{"EUR", "USD"}) {
		t.Errorf("after rate: used = %v, want [EUR USD]", used)
	}
	// Счет в другой валюте.
	if err = env.exec(`UPDATE ledger_accounts SET currency_id = 'GBP' WHERE id = (SELECT min(id) FROM ledger_accounts)`); err != nil {
		t.Fatal(err)
	}
	if used := env.usedFlags(); !reflect.DeepEqual(used, []string{"EUR", "GBP", "USD"}) {
		t.Errorf("after account: used = %v, want [EUR GBP USD]", used)
	}
	// Валюта по умолчанию.
	env.mustCreateCurrency(myCoin)
	if err = env.exec(`UPDATE settings SET default_currency_id = 'XYZ'`); err != nil {
		t.Fatal(err)
	}
	if used := env.usedFlags(); !reflect.DeepEqual(used, []string{"EUR", "GBP", "USD", "XYZ"}) {
		t.Errorf("after default: used = %v", used)
	}
	// Пустое обозначение читается как пустая строка.
	env.mustCreateCurrency(ledger.Currency{ID: "NOS", Name: "No symbol", Denom: 1})
	rows, _ = env.svc.ListCurrencyRows(env.ctx)
	if got := rows[indexOfCurrency(t, rows, "NOS")].Currency; got.Symbol != "" || got.Denom != 1 {
		t.Errorf("no symbol currency = %+v", got)
	}
}

func indexOfCurrency(t *testing.T, rows []ledger.CurrencyRow, id ledger.CurrencyID) int {
	t.Helper()
	for i, r := range rows {
		if r.Currency.ID == id {
			return i
		}
	}
	t.Fatalf("currency %s not found", id)
	return -1
}

func TestCreateCurrency(t *testing.T) {
	env := rateEnv(t)
	got := env.mustCreateCurrency(myCoin)
	if got != myCoin {
		t.Errorf("stored = %+v, want %+v", got, myCoin)
	}
	if env.queryInt(`SELECT count(*) FROM currency WHERE id = 'XYZ'`) != 1 {
		t.Error("currency was not inserted")
	}

	tests := []struct {
		name string
		in   ledger.Currency
		want [][2]string // поле и ключ
	}{
		{"bad id", ledger.Currency{ID: "xyz1!", Name: "Q", Denom: 100}, [][2]string{{"id", "dialog.create_db.error.code_invalid"}}},
		{"empty name", ledger.Currency{ID: "QQQ", Denom: 100}, [][2]string{{"name", "dialog.create_db.error.name_required"}}},
		{"long symbol", ledger.Currency{ID: "QQQ", Symbol: "123456789", Name: "Q", Denom: 100},
			[][2]string{{"symbol", "dialog.create_db.error.symbol_invalid"}}},
		{"bad denom", ledger.Currency{ID: "QQQ", Name: "Q", Denom: 7}, [][2]string{{"denom", "dialog.create_db.error.denom_invalid"}}},
		{"duplicate id", ledger.Currency{ID: "XYZ", Name: "Other", Denom: 100}, [][2]string{{"id", "error.currency_id_duplicate"}}},
		{"duplicate name", ledger.Currency{ID: "QQQ", Name: "My coin", Denom: 100},
			[][2]string{{"name", "dialog.create_db.error.name_conflict"}}},
		{"all", ledger.Currency{ID: "", Name: "", Symbol: " ", Denom: 0}, [][2]string{{"id", "dialog.create_db.error.code_invalid"},
			{"name", "dialog.create_db.error.name_required"}, {"symbol", "dialog.create_db.error.symbol_invalid"},
			{"denom", "dialog.create_db.error.denom_invalid"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM currency`)
			c, vs, err := env.svc.CreateCurrency(env.ctx, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("violations = %v, want %v", violationKeys(vs), tt.want)
			}
			if c != (ledger.Currency{}) || env.queryInt(`SELECT count(*) FROM currency`) != before {
				t.Errorf("currency was saved: %+v", c)
			}
		})
	}
	_, vs, _ := env.svc.CreateCurrency(env.ctx, tests[5].in)
	if vs[0].Params["id"] != "XYZ" {
		t.Errorf("name conflict params = %v, want id=XYZ", vs[0].Params)
	}
}

func TestUpdateCurrencyFreeFieldsWhenUsed(t *testing.T) {
	env := rateEnv(t)
	// USD используется (валюта по умолчанию и счетов): символ и название меняются всегда.
	got, vs, err := env.svc.UpdateCurrency(env.ctx, "USD", ledger.Currency{ID: "USD", Symbol: "US$", Name: "Dollar", Denom: 100})
	if err != nil || len(vs) > 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	if want := (ledger.Currency{ID: "USD", Symbol: "US$", Name: "Dollar", Denom: 100}); got != want {
		t.Errorf("stored = %+v, want %+v", got, want)
	}
	if env.queryStr(`SELECT name FROM currency WHERE id = 'USD'`) != "Dollar" {
		t.Error("name was not saved")
	}
	// Пустое обозначение сохраняется как NULL.
	if _, vs, err = env.svc.UpdateCurrency(env.ctx, "USD", ledger.Currency{ID: "USD", Name: "Dollar", Denom: 100}); err != nil || len(vs) > 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	if env.queryInt(`SELECT symbol IS NULL FROM currency WHERE id = 'USD'`) != 1 {
		t.Error("empty symbol must be stored as NULL")
	}
}

func TestUpdateCurrencyLockedWhenUsed(t *testing.T) {
	env := rateEnv(t)
	env.mustCreate(rateInput(20260101000000)) // EUR/USD: EUR используется только в exchange_rates
	tests := []struct {
		name       string
		id         ledger.CurrencyID
		in         ledger.Currency
		want       [][2]string
		wantTables string
	}{
		{"id of default currency", "USD", ledger.Currency{ID: "USX", Symbol: "$", Name: "US Dollar", Denom: 100},
			[][2]string{{"id", "error.currency_used"}}, "exchange_rates, ledger_accounts, period_close_account, settings"},
		{"denom of rate currency", "EUR", ledger.Currency{ID: "EUR", Symbol: "€", Name: "Euro", Denom: 1000},
			[][2]string{{"denom", "error.currency_used"}}, "exchange_rates"},
		{"id and denom", "EUR", ledger.Currency{ID: "EUX", Symbol: "€", Name: "Euro", Denom: 1000},
			[][2]string{{"id", "error.currency_used"}, {"denom", "error.currency_used"}}, "exchange_rates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, vs, err := env.svc.UpdateCurrency(env.ctx, tt.id, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Fatalf("violations = %v, want %v", violationKeys(vs), tt.want)
			}
			for _, v := range vs {
				if v.Params["tables"] != tt.wantTables {
					t.Errorf("tables = %q, want %q", v.Params["tables"], tt.wantTables)
				}
			}
			if env.queryInt(`SELECT count(*) FROM currency WHERE id = ?`, string(tt.id)) != 1 {
				t.Error("currency must stay unchanged")
			}
		})
	}
	// Название тоже не сохраняется, если есть нарушение другого поля.
	_, vs, _ := env.svc.UpdateCurrency(env.ctx, "EUR", ledger.Currency{ID: "EUR", Name: "Changed", Denom: 1000})
	if len(vs) != 1 || env.queryStr(`SELECT name FROM currency WHERE id = 'EUR'`) != "Euro" {
		t.Errorf("violations = %+v, name must stay unchanged", vs)
	}
}

func TestUpdateCurrencyUnused(t *testing.T) {
	env := rateEnv(t)
	env.mustCreateCurrency(myCoin)
	got, vs, err := env.svc.UpdateCurrency(env.ctx, "XYZ", ledger.Currency{ID: "ABC", Symbol: "A", Name: "Abc coin", Denom: 1000})
	if err != nil || len(vs) > 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	if want := (ledger.Currency{ID: "ABC", Symbol: "A", Name: "Abc coin", Denom: 1000}); got != want {
		t.Errorf("stored = %+v, want %+v", got, want)
	}
	if env.queryInt(`SELECT count(*) FROM currency WHERE id IN ('XYZ', 'ABC')`) != 1 {
		t.Error("old id must be replaced by the new one")
	}
	// Неизменные код и точность допустимы у используемой валюты, даже если остальное совпадает.
	if _, vs, err = env.svc.UpdateCurrency(env.ctx, "USD", ledger.Currency{ID: "USD", Symbol: "$", Name: "US Dollar", Denom: 100}); err != nil || len(vs) > 0 {
		t.Errorf("no-op update: violations = %+v, err = %v", vs, err)
	}
}

func TestUpdateCurrencyViolations(t *testing.T) {
	env := rateEnv(t)
	env.mustCreateCurrency(myCoin)
	tests := []struct {
		name string
		id   ledger.CurrencyID
		in   ledger.Currency
		want [][2]string
	}{
		{"name of another currency", "XYZ", ledger.Currency{ID: "XYZ", Name: "US Dollar", Denom: 100},
			[][2]string{{"name", "dialog.create_db.error.name_conflict"}}},
		{"new id exists", "XYZ", ledger.Currency{ID: "EUR", Name: "My coin", Denom: 100},
			[][2]string{{"id", "error.currency_id_duplicate"}}},
		{"invalid values", "XYZ", ledger.Currency{ID: "bad", Name: " ", Denom: 3}, [][2]string{{"id", "dialog.create_db.error.code_invalid"},
			{"name", "dialog.create_db.error.name_required"}, {"denom", "dialog.create_db.error.denom_invalid"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, vs, err := env.svc.UpdateCurrency(env.ctx, tt.id, tt.in)
			if err != nil || !reflect.DeepEqual(violationKeys(vs), tt.want) {
				t.Errorf("violations = %v, err = %v, want %v", violationKeys(vs), err, tt.want)
			}
		})
	}
	// Собственное название не конфликтует.
	if _, vs, err := env.svc.UpdateCurrency(env.ctx, "XYZ", ledger.Currency{ID: "XYZ", Symbol: "Y", Name: "My coin", Denom: 100}); err != nil || len(vs) > 0 {
		t.Errorf("own name: violations = %+v, err = %v", vs, err)
	}
	if _, _, err := env.svc.UpdateCurrency(env.ctx, "NOP", myCoin); !errors.Is(err, ErrCurrencyNotFound) {
		t.Errorf("unknown id: err = %v, want ErrCurrencyNotFound", err)
	}
}

func TestDeleteCurrency(t *testing.T) {
	env := rateEnv(t)
	env.mustCreateCurrency(myCoin)
	vs, err := env.svc.DeleteCurrency(env.ctx, "XYZ")
	if err != nil || len(vs) > 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
	if env.queryInt(`SELECT count(*) FROM currency WHERE id = 'XYZ'`) != 0 {
		t.Error("currency was not deleted")
	}
	if _, err = env.svc.DeleteCurrency(env.ctx, "XYZ"); !errors.Is(err, ErrCurrencyNotFound) {
		t.Errorf("repeated delete: err = %v, want ErrCurrencyNotFound", err)
	}

	env.mustCreate(rateInput(20260101000000))
	for id, tables := range map[ledger.CurrencyID]string{"USD": "exchange_rates, ledger_accounts, period_close_account, settings", "EUR": "exchange_rates"} {
		vs, err = env.svc.DeleteCurrency(env.ctx, id)
		if err != nil || len(vs) != 1 || vs[0].Field != "id" || vs[0].Key != "error.currency_used" || vs[0].Params["tables"] != tables {
			t.Errorf("%s: violations = %+v, err = %v, want tables %q", id, vs, err, tables)
		}
		if strings.Contains(vs[0].Message, "FOREIGN KEY") {
			t.Errorf("message leaks SQLite text: %q", vs[0].Message)
		}
		if env.queryInt(`SELECT count(*) FROM currency WHERE id = ?`, string(id)) != 1 {
			t.Errorf("%s must not be deleted", id)
		}
	}
}

func TestCurrencyServiceWithoutDatabase(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.ListCurrencyRows(env.ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("list: err = %v", err)
	}
	if _, _, err := env.svc.CreateCurrency(env.ctx, myCoin); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("create: err = %v", err)
	}
	if _, _, err := env.svc.UpdateCurrency(env.ctx, "XYZ", myCoin); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("update: err = %v", err)
	}
	if _, err := env.svc.DeleteCurrency(env.ctx, "XYZ"); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("delete: err = %v", err)
	}
}
