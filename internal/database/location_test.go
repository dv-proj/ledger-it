package database

import (
	"errors"
	"reflect"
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
