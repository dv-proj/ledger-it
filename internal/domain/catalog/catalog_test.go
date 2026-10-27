package catalog

import (
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func TestNewRequiresValidCode(t *testing.T) {
	for _, code := range []shared.Code{"", "A|B", " X"} {
		if _, err := NewWarehouse(code, "Дом", "", 1); !errors.Is(err, shared.ErrInvalidCode) {
			t.Errorf("warehouse %q: %v", code, err)
		}
		if _, err := NewCounterparty(code, "Иван", shared.CounterpartyPerson, "", 1); !errors.Is(err, shared.ErrInvalidCode) {
			t.Errorf("counterparty %q: %v", code, err)
		}
		if _, err := NewCommodity(NewCommodityParams{Code: code, Name: "n", Kind: shared.CommodityGoods, Unit: "шт"}); !errors.Is(err, shared.ErrInvalidCode) {
			t.Errorf("commodity %q: %v", code, err)
		}
	}
	if _, err := NewWarehouse("HOME", " ", "", 1); !errors.Is(err, shared.ErrValidation) {
		t.Error("empty name")
	}
}

func TestWarehouseUpdate(t *testing.T) {
	w, _ := NewWarehouse("HOME", "Дом", "", 1)
	code, name, off := shared.Code("HOME2"), shared.Name("Дом 2"), false
	if renamed, err := w.Update(WarehousePatch{Note: new(shared.Note)}, 2); err != nil || renamed {
		t.Fatalf("note only: %v %v", renamed, err)
	}
	if renamed, err := w.Update(WarehousePatch{Code: &code, Name: &name, Active: &off}, 3); err != nil || !renamed {
		t.Fatalf("rename: %v %v", renamed, err)
	}
	if s := w.Snapshot(); s.Code != "HOME2" || s.Name != "Дом 2" || s.Active || s.UpdatedAt != 3 {
		t.Fatalf("%+v", s)
	}
	bad := shared.Code("A|B")
	if _, err := w.Update(WarehousePatch{Code: &bad}, 4); !errors.Is(err, shared.ErrInvalidCode) || w.Snapshot().Code != "HOME2" {
		t.Errorf("bad code: %v", err)
	}
}

func TestCommodityScaleRule(t *testing.T) {
	c, _ := NewCommodity(NewCommodityParams{Code: "RUB", Name: "Рубль", Kind: shared.CommodityCurrency, Unit: "RUB", Scale: 2})
	s := shared.Scale(3)
	if _, err := c.Update(CommodityPatch{Scale: &s}, true, 2); !errors.Is(err, shared.ErrConflict) {
		t.Errorf("scale in use: %v", err)
	}
	if _, err := c.Update(CommodityPatch{Scale: &s}, false, 2); err != nil || c.Snapshot().Scale != 3 {
		t.Errorf("scale free: %v", err)
	}
}
