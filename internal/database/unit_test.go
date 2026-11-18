package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

func TestListUnitsWithUsedFlag(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	env.goods(g.ID, "Pen") // единица "pcs"
	list, err := env.svc.ListUnits(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, u := range list {
		s := u.Code
		if u.Used {
			s += "*"
		}
		got = append(got, s)
	}
	if want := []string{"h", "kg", "l", "pcs*"}; !reflect.DeepEqual(got, want) {
		t.Errorf("units = %v, want %v", got, want)
	}
	for _, u := range list {
		if u.Code == "kg" && (u.Denom != 1000 || u.Name != "kg") {
			t.Errorf("kg = %+v", u)
		}
	}
}

func TestCreateUnit(t *testing.T) {
	env := itemEnv(t)
	u, vs, err := env.svc.CreateUnit(env.ctx, ledger.UnitInput{Code: "m", Name: " Meter ", Denom: 100})
	if err != nil || len(vs) > 0 || u.ID == 0 || u.Name != "Meter" || u.Denom != 100 || u.Used {
		t.Errorf("create: %+v, %v, %v", u, vs, err)
	}
}

func TestUnitViolations(t *testing.T) {
	env := itemEnv(t)
	tests := []struct {
		name string
		in   ledger.UnitInput
		want [][2]string
	}{
		{"empty code", ledger.UnitInput{Code: "", Name: "n", Denom: 1}, [][2]string{{"code", "error.unit_code_invalid"}}},
		{"code with edge spaces", ledger.UnitInput{Code: "x ", Name: "n", Denom: 1}, [][2]string{{"code", "error.unit_code_invalid"}}},
		{"empty name", ledger.UnitInput{Code: "x", Name: "", Denom: 1}, [][2]string{{"name", "error.unit_name_required"}}},
		{"zero denom", ledger.UnitInput{Code: "x", Name: "n", Denom: 0}, [][2]string{{"denom", "error.unit_denom_invalid"}}},
		{"negative denom", ledger.UnitInput{Code: "x", Name: "n", Denom: -5}, [][2]string{{"denom", "error.unit_denom_invalid"}}},
		{"huge denom", ledger.UnitInput{Code: "x", Name: "n", Denom: ledger.MaxUnitDenom + 1}, [][2]string{{"denom", "error.unit_denom_invalid"}}},
		{"duplicate code", ledger.UnitInput{Code: "kg", Name: "n", Denom: 1}, [][2]string{{"code", "error.unit_code_duplicate"}}},
		{"duplicate name", ledger.UnitInput{Code: "x", Name: "pcs", Denom: 1}, [][2]string{{"name", "error.unit_name_duplicate"}}},
		{"all at once", ledger.UnitInput{Code: "kg", Name: "pcs", Denom: 0}, [][2]string{{"denom", "error.unit_denom_invalid"},
			{"code", "error.unit_code_duplicate"}, {"name", "error.unit_name_duplicate"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := env.queryInt(`SELECT count(*) FROM unit`)
			_, vs, err := env.svc.CreateUnit(env.ctx, tt.in)
			got := violationPairs(vs)
			if err != nil || len(got) != len(tt.want) {
				t.Fatalf("violations = %v, err = %v, want %v", got, err, tt.want)
			}
			for _, w := range tt.want {
				found := false
				for _, g := range got {
					found = found || g == w
				}
				if !found {
					t.Errorf("violations = %v, want %v", got, tt.want)
				}
			}
			if env.queryInt(`SELECT count(*) FROM unit`) != before {
				t.Error("a rejected unit must not be saved")
			}
		})
	}
}

func TestUpdateUnitLockedWhenUsed(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	env.goods(g.ID, "Pen")
	pcs := env.unitByCode("pcs")
	free := env.unitByCode("kg")
	// Название меняется всегда.
	u, vs, err := env.svc.UpdateUnit(env.ctx, pcs, ledger.UnitInput{Code: "pcs", Name: "Pieces", Denom: 1})
	if err != nil || len(vs) > 0 || u.Name != "Pieces" || !u.Used {
		t.Fatalf("rename used unit: %+v, %v, %v", u, vs, err)
	}
	// Код и точность - нет; нарушения сразу все.
	before := env.queryStr(`SELECT code || '/' || denom FROM unit WHERE id = ?`, int64(pcs))
	_, vs, err = env.svc.UpdateUnit(env.ctx, pcs, ledger.UnitInput{Code: "piece", Name: "Pieces", Denom: 100})
	if want := [][2]string{{"code", "error.unit_used"}, {"denom", "error.unit_used"}}; err != nil ||
		!reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("update used: %v, %v, want %v", violationPairs(vs), err, want)
	}
	if vs[0].Params["count"] != "1" {
		t.Errorf("params = %v", vs[0].Params)
	}
	if got := env.queryStr(`SELECT code || '/' || denom FROM unit WHERE id = ?`, int64(pcs)); got != before {
		t.Errorf("unit after a rejected update = %q, want %q", got, before)
	}
	// Неиспользуемая единица меняется целиком.
	u, vs, err = env.svc.UpdateUnit(env.ctx, free, ledger.UnitInput{Code: "kilo", Name: "Kilo", Denom: 10})
	if err != nil || len(vs) > 0 || u.Code != "kilo" || u.Denom != 10 {
		t.Errorf("update free unit: %+v, %v, %v", u, vs, err)
	}
	if _, _, err = env.svc.UpdateUnit(env.ctx, 999, ledger.UnitInput{Code: "x", Name: "x", Denom: 1}); !errors.Is(err, ErrUnitNotFound) {
		t.Errorf("update unknown: err = %v", err)
	}
}

func TestDeleteUnit(t *testing.T) {
	env := itemEnv(t)
	g := env.createGroup("G")
	env.goods(g.ID, "Pen")
	vs, err := env.svc.DeleteUnit(env.ctx, env.unitByCode("pcs"))
	if want := [][2]string{{"id", "error.unit_used"}}; err != nil || !reflect.DeepEqual(violationPairs(vs), want) {
		t.Errorf("delete used: %v, %v", violationPairs(vs), err)
	}
	kg := env.unitByCode("kg")
	if vs, err = env.svc.DeleteUnit(env.ctx, kg); err != nil || len(vs) > 0 {
		t.Errorf("delete free: %v, %v", vs, err)
	}
	if _, err = env.svc.DeleteUnit(env.ctx, kg); !errors.Is(err, ErrUnitNotFound) {
		t.Errorf("delete unknown: err = %v", err)
	}
}
