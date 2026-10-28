package server_test

import (
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

func TestCatalogCodes(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	for _, code := range []string{"", "A|B", " X", strings.Repeat("a", 65)} {
		_, err := e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: code, Name: "Дом"})
		wantErr(t, err, "INVALID_CODE")
		_, err = e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: code, Name: "Иван", KindId: 4})
		wantErr(t, err, "INVALID_CODE")
		_, err = e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: code, Name: "Кофе", Kind: "goods", Unit: "г"})
		wantErr(t, err, "INVALID_CODE")
	}
	wh := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"}))
	cp := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "IVAN", Name: "Иван", KindId: 4}))
	cm := must(e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "COFFEE", Name: "Кофе в зёрнах", Kind: "goods", Unit: "г"}))
	if !wh.IsActive || !cp.IsActive || !cm.IsActive || wh.CreatedAt != 20261027143005 {
		t.Errorf("created: %+v %+v %+v", wh, cp, cm)
	}
	_, err := e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом 2"})
	wantErr(t, err, "CONFLICT")

	// смена кода через Update; Get находит по новому коду
	up := must(e.dict.UpdateWarehouse(e.ctx, &ledgerv1.UpdateWarehouseRequest{Id: wh.Id, Code: ptr("HOUSE")}))
	if up.Warehouse.Code != "HOUSE" || len(up.RegeneratedAccounts) != 0 {
		t.Errorf("update: %+v", up)
	}
	if g := must(e.dict.GetWarehouse(e.ctx, &ledgerv1.GetWarehouseRequest{Code: "HOUSE"})); g.Id != wh.Id {
		t.Errorf("get by new code: %+v", g)
	}
	_, err = e.dict.GetWarehouse(e.ctx, &ledgerv1.GetWarehouseRequest{Code: "HOME"})
	wantErr(t, err, "NOT_FOUND")
	_, err = e.dict.GetWarehouse(e.ctx, &ledgerv1.GetWarehouseRequest{})
	wantErr(t, err, "VALIDATION")
	_, err = e.dict.UpdateWarehouse(e.ctx, &ledgerv1.UpdateWarehouseRequest{Id: wh.Id, Code: ptr("A|B")})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.dict.UpdateWarehouse(e.ctx, &ledgerv1.UpdateWarehouseRequest{Id: 999, Name: ptr("x")})
	wantErr(t, err, "NOT_FOUND")
	if g := must(e.dict.GetCounterparty(e.ctx, &ledgerv1.GetCounterpartyRequest{Id: cp.Id})); g.Code != "IVAN" {
		t.Errorf("get by id: %+v", g)
	}
	must(e.dict.UpdateCounterparty(e.ctx, &ledgerv1.UpdateCounterpartyRequest{Id: cp.Id, IsActive: ptr(false)}))
	if l := must(e.dict.ListCounterparties(e.ctx, &ledgerv1.ListCounterpartiesRequest{ActiveOnly: true})); len(l.Items) != 0 {
		t.Errorf("active_only: %d", len(l.Items))
	}
	if l := must(e.dict.ListCommodities(e.ctx, &ledgerv1.ListCommoditiesRequest{Query: "COF"})); len(l.Items) != 1 {
		t.Errorf("query: %d", len(l.Items))
	}
	if l := must(e.dict.ListCommodities(e.ctx, &ledgerv1.ListCommoditiesRequest{Kind: "currency"})); len(l.Items) != 1 || l.Items[0].Code != "RUB" {
		t.Errorf("kind filter: %+v", l.Items)
	}
	// scale без проводок менять можно
	must(e.dict.UpdateCommodity(e.ctx, &ledgerv1.UpdateCommodityRequest{Id: cm.Id, Scale: ptr(int32(3))}))
	_, err = e.dict.UpdateCommodity(e.ctx, &ledgerv1.UpdateCommodityRequest{Id: cm.Id, Scale: ptr(int32(11))})
	wantErr(t, err, "VALIDATION")
}
