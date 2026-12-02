package database

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestListLocationsByCode(t *testing.T) {
	env := itemEnv(t)
	for _, in := range []ledger.LocationInput{{Code: "B", Name: "Warehouse B"}, {Code: "A", Name: "Warehouse A"}} {
		if _, vs, err := env.svc.CreateLocation(env.ctx, in); err != nil || len(vs) > 0 {
			t.Fatalf("create %+v: %v, %v", in, vs, err)
		}
	}
	list, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, l := range list {
		codes = append(codes, l.Code)
	}
	if want := []string{"A", "B", "MAIN"}; !reflect.DeepEqual(codes, want) {
		t.Errorf("codes = %v, want %v", codes, want)
	}
}

func TestCreateUpdateLocation(t *testing.T) {
	env := itemEnv(t)
	l, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "  Warehouse  "})
	if err != nil || len(vs) > 0 || l.ID == 0 || l.Code != "WH" || l.Name != "Warehouse" || l.HasStocks {
		t.Fatalf("create: %+v, %v, %v", l, vs, err)
	}
	l, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2"})
	if err != nil || len(vs) > 0 || l.Code != "WH2" || l.Name != "Warehouse 2" {
		t.Fatalf("update: %+v, %v, %v", l, vs, err)
	}
	// Сохранение без изменений не конфликтует само с собой.
	if _, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Warehouse 2"}); err != nil || len(vs) > 0 {
		t.Errorf("update without changes: %v, %v", vs, err)
	}
	if _, _, err = env.svc.UpdateLocation(env.ctx, 999, ledger.LocationInput{Code: "X", Name: "x"}); !errors.Is(err, ErrLocationNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
	if _, _, err = env.svc.UpdateLocation(env.ctx, 0, ledger.LocationInput{Code: "X", Name: "x"}); !errors.Is(err, ErrLocationNotFound) {
		t.Errorf("update id 0: err = %v", err)
	}
}

func TestLocationViolations(t *testing.T) {
	env := itemEnv(t)
	tests := []struct {
		name string
		in   ledger.LocationInput
		want [][2]string
	}{
		{"empty code", ledger.LocationInput{Code: "", Name: "n"}, [][2]string{{"code", "error.location_code_invalid"}}},
		{"code with separator", ledger.LocationInput{Code: "A~B", Name: "n"}, [][2]string{{"code", "error.location_code_invalid"}}},
		{"code with edge spaces", ledger.LocationInput{Code: " A", Name: "n"}, [][2]string{{"code", "error.location_code_invalid"}}},
		{"empty name", ledger.LocationInput{Code: "X", Name: " "}, [][2]string{{"name", "error.location_name_required"}}},
		{"duplicate code", ledger.LocationInput{Code: "MAIN", Name: "n"}, [][2]string{{"code", "error.location_code_duplicate"}}},
		{"duplicate name", ledger.LocationInput{Code: "X", Name: "Main"}, [][2]string{{"name", "error.location_name_duplicate"}}},
		{"all at once", ledger.LocationInput{Code: "MAIN", Name: "Main"},
			[][2]string{{"code", "error.location_code_duplicate"}, {"name", "error.location_name_duplicate"}}},
		{"invalid code and empty name", ledger.LocationInput{}, [][2]string{{"code", "error.location_code_invalid"},
			{"name", "error.location_name_required"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM location`)
			_, vs, err := env.svc.CreateLocation(env.ctx, tt.in)
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("violations = %v, err = %v, want %v", violationPairs(vs), err, tt.want)
			}
			if env.queryInt(`SELECT count(*) FROM location`) != before {
				t.Error("a rejected location must not be saved")
			}
		})
	}
	// Изменение: нарушения те же, ничего не меняется.
	l, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse"})
	_, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "MAIN", Name: "Main"})
	if err != nil || len(vs) != 2 {
		t.Fatalf("update violations = %v, err = %v", vs, err)
	}
	if got := env.queryStr(`SELECT code || '/' || name FROM location WHERE id = ?`, int64(l.ID)); got != "WH/Warehouse" {
		t.Errorf("location after a rejected update = %q", got)
	}
}

func TestDeleteLocation(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	it := env.goods(g.ID, "Pen")
	used, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "USED", Name: "Used"})
	free, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "FREE", Name: "Free"})
	if err := env.putStock(it.ID, used.ID, "USD", 0, 0); err != nil { // даже нулевая строка остатка
		t.Fatal(err)
	}
	if list, _ := env.svc.ListLocations(env.ctx); !hasStocksOf(list, "USED") || hasStocksOf(list, "FREE") {
		t.Errorf("has_stocks flags are wrong: %+v", list)
	}
	vs, err := env.svc.DeleteLocation(env.ctx, used.ID)
	if err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"id", "error.location_has_stocks"}}) {
		t.Errorf("delete used: %v, %v", vs, err)
	}
	if vs, err = env.svc.DeleteLocation(env.ctx, free.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete free: %v, %v", vs, err)
	}
	if _, err = env.svc.DeleteLocation(env.ctx, free.ID); !errors.Is(err, ErrLocationNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
}

func hasStocksOf(list []ledger.Location, code string) bool {
	for _, l := range list {
		if l.Code == code {
			return l.HasStocks
		}
	}
	return false
}

// locationEnv - БД с тестовым планом счетов и номенклатурой для проверок счета склада.
func locationEnv(t *testing.T) (*testEnv, ledger.Item) {
	t.Helper()
	env := batchEnv(t)
	return env, env.goods(env.createGroup("G").ID, "Pen")
}

func TestCreateUpdateLocationAccount(t *testing.T) {
	env, _ := locationEnv(t)
	goods, materials := env.accountID(cGoods), env.accountID(cMaterials)
	l, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: goods})
	if err != nil || len(vs) > 0 {
		t.Fatalf("create: %v, %v", vs, err)
	}
	if l.Account.ID != goods || l.Account.FullCode != cGoods || l.Account.Name == "" || l.Currency.ID != "USD" ||
		l.Currency.Denom != 100 {
		t.Errorf("created location = %+v", l)
	}
	// Без остатков счет меняется и снимается.
	if l, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse",
		Account: materials}); err != nil || len(vs) > 0 || l.Account.ID != materials {
		t.Errorf("change account: %+v, %v, %v", l, vs, err)
	}
	if l, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse"}); err != nil ||
		len(vs) > 0 || l.Account.ID != 0 || l.Currency.ID != "" {
		t.Errorf("clear account: %+v, %v, %v", l, vs, err)
	}
	// Несколько складов на одном счете.
	if _, vs, err = env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH3", Name: "Warehouse 3",
		Account: goods}); err != nil || len(vs) > 0 {
		t.Errorf("second location on the same account: %v, %v", vs, err)
	}
	// Список возвращает счет и валюту.
	list, err := env.svc.ListLocations(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.Code == "WH3" && (x.Account.ID != goods || x.Currency.ID != "USD") {
			t.Errorf("listed location = %+v", x)
		}
	}
}

func TestLocationAccountViolations(t *testing.T) {
	env, _ := locationEnv(t)
	virtual, trading := env.virtualAccount("QVIRT", ledger.KindAssets), env.accountID(cTradingOf("USD"))
	tests := []struct {
		name    string
		account ledger.AccountID
		want    [][2]string
		id      ledger.AccountID
	}{
		{"unknown", 99999, [][2]string{{"account_id", ledger.KeyLocationAccountUnknown}}, 99999},
		{"virtual", virtual, [][2]string{{"account_id", ledger.KeyLocationAccountInvalid}}, virtual},
		{"trading", trading, [][2]string{{"account_id", ledger.KeyLocationAccountInvalid}}, trading},
		{"group of trading accounts", env.accountID(cTrading), [][2]string{{"account_id", ledger.KeyLocationAccountInvalid}},
			env.accountID(cTrading)},
	}
	l, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse"})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM location`)
			_, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "X", Name: "x", Account: tt.account})
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) || vs[0].Params["id"] != itoa(int64(tt.id)) {
				t.Errorf("create: %v, %v, want %v", vs, err, tt.want)
			}
			if env.queryInt(`SELECT count(*) FROM location`) != before {
				t.Error("a rejected location must not be saved")
			}
			_, vs, err = env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: tt.account})
			if err != nil || !reflect.DeepEqual(violationPairs(vs), tt.want) {
				t.Errorf("update: %v, %v, want %v", vs, err, tt.want)
			}
			if got := env.queryInt(`SELECT ifnull(account_id, 0) FROM location WHERE id = ?`, int64(l.ID)); got != 0 {
				t.Errorf("account after a rejected update = %d", got)
			}
		})
	}
	// Триггеры БД повторяют запрет виртуального и торгового счета.
	for name, id := range map[string]ledger.AccountID{"virtual": virtual, "trading": trading} {
		if err := env.exec(`INSERT INTO location (code, name, account_id) VALUES ('RAW', 'Raw', ?)`, int64(id)); err == nil ||
			!strings.Contains(err.Error(), "virtual or trading account as a location account") {
			t.Errorf("raw insert with a %s account: err = %v", name, err)
		}
		if err := env.exec(`UPDATE location SET account_id = ? WHERE id = ?`, int64(id), int64(l.ID)); err == nil ||
			!strings.Contains(err.Error(), "virtual or trading account as a location account") {
			t.Errorf("raw update to a %s account: err = %v", name, err)
		}
	}
}

// Пока у склада есть остатки (даже нулевая строка), его счет не меняется и не снимается - ни через приложение, ни
// прямым UPDATE; остальные поля менять можно.
func TestLocationAccountLockedByStock(t *testing.T) {
	env, pen := locationEnv(t)
	goods, materials := env.accountID(cGoods), env.accountID(cMaterials)
	l, _, _ := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: goods})
	if err := env.putStock(pen.ID, l.ID, "USD", 0, 0); err != nil {
		t.Fatal(err)
	}
	for name, acc := range map[string]ledger.AccountID{"change": materials, "clear": 0} {
		_, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: acc})
		if err != nil || !reflect.DeepEqual(violationPairs(vs), [][2]string{{"account_id", ledger.KeyLocationAccountLocked}}) {
			t.Errorf("%s: %v, %v", name, vs, err)
		}
	}
	if got, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Renamed",
		Account: goods}); err != nil || len(vs) > 0 || got.Name != "Renamed" || got.Account.ID != goods {
		t.Errorf("rename with stock: %+v, %v, %v", got, vs, err)
	}
	for _, acc := range []any{int64(materials), nil} {
		if err := env.exec(`UPDATE location SET account_id = ? WHERE id = ?`, acc, int64(l.ID)); err == nil ||
			!strings.Contains(err.Error(), "location with stock") {
			t.Errorf("raw update to %v: err = %v", acc, err)
		}
	}
	if got := env.queryInt(`SELECT account_id FROM location WHERE id = ?`, int64(l.ID)); got != int64(goods) {
		t.Errorf("account = %d, want %d", got, goods)
	}
	// Без остатков счет снова меняется.
	if err := env.execStock(`DELETE FROM item_stocks WHERE location_id = ?`, int64(l.ID)); err != nil {
		t.Fatal(err)
	}
	if _, vs, err := env.svc.UpdateLocation(env.ctx, l.ID, ledger.LocationInput{Code: "WH2", Name: "Renamed",
		Account: materials}); err != nil || len(vs) > 0 {
		t.Errorf("change without stock: %v, %v", vs, err)
	}
}
