package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// violationsJSONList - нарушения в ответах API.
type violationsJSONList []struct {
	Field  string            `json:"field"`
	Key    string            `json:"key"`
	Params map[string]string `json:"params"`
}

// decodeResult разбирает успешный ответ JSON-RPC в dst.
func decodeResult(t *testing.T, resp rpcResponse, dst any) {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	if err := json.Unmarshal(resp.Result, dst); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
}

// assertNoDatabase проверяет, что все вызовы вернули прикладную ошибку "no database is open".
func assertNoDatabase(t *testing.T, env *testEnv, calls map[string]string) {
	t.Helper()
	for method, params := range calls {
		resp := env.call(method, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}

// ---- места хранения ----

func newLocationEnv(t *testing.T) (*testEnv, *LocationShellMock) {
	t.Helper()
	mock := NewLocationShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterLocationServiceServer(env.rpc, NewLocationService(mock))
	return env, mock
}

func TestLocationService(t *testing.T) {
	env, sh := newLocationEnv(t)
	sh.ListLocationsMock.Expect(minimock.AnyContext).Return([]ledger.Location{{ID: 1, Code: "MAIN", Name: "Main", HasStocks: true}}, nil)
	var list struct {
		Locations []struct {
			ID        int64  `json:"id,string"`
			Code      string `json:"code"`
			Name      string `json:"name"`
			HasStocks bool   `json:"has_stocks"`
		} `json:"locations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceListLocationsMethod, `{}`), &list)
	if len(list.Locations) != 1 || list.Locations[0].ID != 1 || list.Locations[0].Code != "MAIN" || !list.Locations[0].HasStocks {
		t.Errorf("list = %+v", list)
	}

	sh.CreateLocationMock.Expect(minimock.AnyContext, ledger.LocationInput{Code: "WH", Name: "Warehouse"}).
		Return(ledger.Location{ID: 2, Code: "WH", Name: "Warehouse"}, nil, nil)
	var created struct {
		Location   *struct{ Code string } `json:"location"`
		Violations violationsJSONList     `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceCreateLocationMethod, `{"code":"WH","name":"Warehouse"}`), &created)
	if created.Location == nil || created.Location.Code != "WH" || created.Violations == nil || len(created.Violations) != 0 {
		t.Errorf("created = %+v", created)
	}

	// Нарушения возвращаются в ответе все сразу, без места хранения.
	sh.UpdateLocationMock.Expect(minimock.AnyContext, 2, ledger.LocationInput{Code: "MAIN", Name: "Main"}).
		Return(ledger.Location{}, []ledger.Violation{ledger.LocationCodeDuplicate("MAIN"), ledger.LocationNameDuplicate("Main")}, nil)
	var updated struct {
		Location   *struct{}          `json:"location"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceUpdateLocationMethod, `{"id":2,"location":{"code":"MAIN","name":"Main"}}`), &updated)
	if updated.Location != nil || len(updated.Violations) != 2 || updated.Violations[0].Key != "error.location_code_duplicate" ||
		updated.Violations[0].Params["code"] != "MAIN" || updated.Violations[1].Field != "name" {
		t.Errorf("updated = %+v", updated)
	}
	if resp := env.call(ledgerpb.LocationServiceUpdateLocationMethod, `{"id":2}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without location: error = %+v", resp.Error)
	}

	sh.DeleteLocationMock.Expect(minimock.AnyContext, 3).Return([]ledger.Violation{ledger.LocationHasStocks(3)}, nil)
	var deleted struct {
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceDeleteLocationMethod, `{"id":3}`), &deleted)
	if len(deleted.Violations) != 1 || deleted.Violations[0].Field != "id" || deleted.Violations[0].Key != "error.location_has_stocks" {
		t.Errorf("deleted = %+v", deleted)
	}
}

// Счет склада: запрос передает account_id в оболочку, ответ содержит счет и его валюту; нарушения счета - в поле
// account_id.
func TestLocationServiceAccount(t *testing.T) {
	env, sh := newLocationEnv(t)
	loc := ledger.Location{ID: 2, Code: "WH", Name: "Warehouse",
		Account:  ledger.AccountRef{ID: 7, FullCode: "ASSETS~GOODS", Name: "Goods"},
		Currency: ledger.Currency{ID: "EUR", Symbol: "€", Name: "Euro", Denom: 100}}
	sh.CreateLocationMock.Expect(minimock.AnyContext, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: 7}).
		Return(loc, nil, nil)
	var created struct {
		Location struct {
			Account struct {
				ID       int64  `json:"id,string"`
				FullCode string `json:"full_code"`
				Name     string `json:"name"`
			} `json:"account"`
			Currency struct {
				ID    string `json:"id"`
				Denom int    `json:"denom"`
			} `json:"currency"`
		} `json:"location"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceCreateLocationMethod, `{"code":"WH","name":"Warehouse","account_id":7}`), &created)
	if a, c := created.Location.Account, created.Location.Currency; a.ID != 7 || a.FullCode != "ASSETS~GOODS" || a.Name != "Goods" ||
		c.ID != "EUR" || c.Denom != 100 {
		t.Errorf("created = %+v", created)
	}
	sh.UpdateLocationMock.Expect(minimock.AnyContext, 2, ledger.LocationInput{Code: "WH", Name: "Warehouse", Account: 9}).
		Return(ledger.Location{}, []ledger.Violation{ledger.LocationAccountLocked()}, nil)
	var updated struct {
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceUpdateLocationMethod,
		`{"id":2,"location":{"code":"WH","name":"Warehouse","account_id":9}}`), &updated)
	if len(updated.Violations) != 1 || updated.Violations[0].Field != "account_id" ||
		updated.Violations[0].Key != ledger.KeyLocationAccountLocked {
		t.Errorf("updated = %+v", updated)
	}
}

func TestLocationServiceErrors(t *testing.T) {
	env, sh := newLocationEnv(t)
	sh.ListLocationsMock.Return(nil, database.ErrNoDatabase)
	sh.CreateLocationMock.Return(ledger.Location{}, nil, database.ErrNoDatabase)
	sh.UpdateLocationMock.Return(ledger.Location{}, nil, database.ErrNoDatabase)
	sh.DeleteLocationMock.Return(nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{
		ledgerpb.LocationServiceListLocationsMethod:  `{}`,
		ledgerpb.LocationServiceCreateLocationMethod: `{}`,
		ledgerpb.LocationServiceUpdateLocationMethod: `{"id":1,"location":{}}`,
		ledgerpb.LocationServiceDeleteLocationMethod: `{"id":1}`,
	})
	sh2 := NewLocationShellMock(minimock.NewController(t))
	env2 := newTestEnv(t)
	ledgerpb.RegisterLocationServiceServer(env2.rpc, NewLocationService(sh2))
	sh2.UpdateLocationMock.Return(ledger.Location{}, nil, database.ErrLocationNotFound)
	if resp := env2.call(ledgerpb.LocationServiceUpdateLocationMethod, `{"id":99,"location":{}}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "location not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

// ---- единицы измерения ----

func newUnitEnv(t *testing.T) (*testEnv, *UnitShellMock) {
	t.Helper()
	mock := NewUnitShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterUnitServiceServer(env.rpc, NewUnitService(mock))
	return env, mock
}

func TestUnitService(t *testing.T) {
	env, sh := newUnitEnv(t)
	sh.ListUnitsMock.Expect(minimock.AnyContext).Return([]ledger.Unit{{ID: 1, Code: "kg", Name: "kg", Denom: 1000, Used: true}}, nil)
	var list struct {
		Units []struct {
			ID    int64  `json:"id,string"`
			Code  string `json:"code"`
			Name  string `json:"name"`
			Denom int    `json:"denom"`
			Used  bool   `json:"used"`
		} `json:"units"`
	}
	decodeResult(t, env.call(ledgerpb.UnitServiceListUnitsMethod, `{}`), &list)
	if len(list.Units) != 1 || list.Units[0].Denom != 1000 || !list.Units[0].Used || list.Units[0].Code != "kg" {
		t.Errorf("list = %+v", list)
	}

	sh.CreateUnitMock.Expect(minimock.AnyContext, ledger.UnitInput{Code: "m", Name: "Meter", Denom: 100}).
		Return(ledger.Unit{ID: 5, Code: "m", Name: "Meter", Denom: 100}, nil, nil)
	var created struct {
		Unit       *struct{ Denom int } `json:"unit"`
		Violations violationsJSONList   `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.UnitServiceCreateUnitMethod, `{"code":"m","name":"Meter","denom":100}`), &created)
	if created.Unit == nil || created.Unit.Denom != 100 || created.Violations == nil {
		t.Errorf("created = %+v", created)
	}

	sh.UpdateUnitMock.Expect(minimock.AnyContext, 1, ledger.UnitInput{Code: "x", Name: "X", Denom: 10}).
		Return(ledger.Unit{}, []ledger.Violation{ledger.UnitUsed("code", 1, 2), ledger.UnitUsed("denom", 1, 2)}, nil)
	var updated struct {
		Unit       *struct{}          `json:"unit"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.UnitServiceUpdateUnitMethod, `{"id":1,"unit":{"code":"x","name":"X","denom":10}}`), &updated)
	if updated.Unit != nil || len(updated.Violations) != 2 || updated.Violations[0].Key != "error.unit_used" ||
		updated.Violations[0].Field != "code" || updated.Violations[1].Field != "denom" || updated.Violations[1].Params["count"] != "2" {
		t.Errorf("updated = %+v", updated)
	}
	if resp := env.call(ledgerpb.UnitServiceUpdateUnitMethod, `{"id":1}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without unit: error = %+v", resp.Error)
	}

	sh.DeleteUnitMock.Expect(minimock.AnyContext, 1).Return([]ledger.Violation{ledger.UnitUsed("id", 1, 2)}, nil)
	var deleted struct {
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.UnitServiceDeleteUnitMethod, `{"id":1}`), &deleted)
	if len(deleted.Violations) != 1 || deleted.Violations[0].Field != "id" || deleted.Violations[0].Key != "error.unit_used" {
		t.Errorf("deleted = %+v", deleted)
	}
}

func TestUnitServiceErrors(t *testing.T) {
	env, sh := newUnitEnv(t)
	sh.ListUnitsMock.Return(nil, database.ErrNoDatabase)
	sh.CreateUnitMock.Return(ledger.Unit{}, nil, database.ErrNoDatabase)
	sh.UpdateUnitMock.Return(ledger.Unit{}, nil, database.ErrNoDatabase)
	sh.DeleteUnitMock.Return(nil, database.ErrUnitNotFound)
	assertNoDatabase(t, env, map[string]string{
		ledgerpb.UnitServiceListUnitsMethod:  `{}`,
		ledgerpb.UnitServiceCreateUnitMethod: `{}`,
		ledgerpb.UnitServiceUpdateUnitMethod: `{"id":1,"unit":{}}`,
	})
	if resp := env.call(ledgerpb.UnitServiceDeleteUnitMethod, `{"id":99}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "unit not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

// ---- группы номенклатуры ----

func newItemGroupEnv(t *testing.T) (*testEnv, *ItemGroupShellMock) {
	t.Helper()
	mock := NewItemGroupShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterItemGroupServiceServer(env.rpc, NewItemGroupService(mock))
	return env, mock
}

func TestItemGroupService(t *testing.T) {
	env, sh := newItemGroupEnv(t)
	sh.ListItemGroupsMock.Expect(minimock.AnyContext).Return([]ledger.ItemGroup{
		{ItemGroupRow: ledger.ItemGroupRow{ID: 1, Lft: 1, Rgt: 4, Code: "A", FullCode: "A", Name: "Alpha"}, HasChildren: true},
		{ItemGroupRow: ledger.ItemGroupRow{ID: 2, Lft: 2, Rgt: 3, Level: 1, Code: "B", FullCode: "A~B", Name: "Beta", HasItems: true},
			ParentID: 1},
	}, nil)
	var list struct {
		ItemGroups []struct {
			ID          int64  `json:"id,string"`
			Level       int    `json:"level"`
			HasChildren bool   `json:"has_children"`
			ParentID    int64  `json:"parent_id,string"`
			Code        string `json:"code"`
			FullCode    string `json:"full_code"`
			Name        string `json:"name"`
			HasItems    bool   `json:"has_items"`
		} `json:"item_groups"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceListItemGroupsMethod, `{}`), &list)
	if len(list.ItemGroups) != 2 || !list.ItemGroups[0].HasChildren || list.ItemGroups[0].HasItems {
		t.Fatalf("list = %+v", list)
	}
	if g := list.ItemGroups[1]; g.ID != 2 || g.ParentID != 1 || g.Level != 1 || g.FullCode != "A~B" || !g.HasItems || g.Name != "Beta" {
		t.Errorf("child = %+v", g)
	}

	sh.CreateItemGroupMock.Expect(minimock.AnyContext, ledger.ItemGroupInput{Parent: 4, Code: "X", Name: "Ex"}).
		Return(ledger.ItemGroup{ItemGroupRow: ledger.ItemGroupRow{ID: 9, Code: "X", FullCode: "P~X"}, ParentID: 4}, nil, nil)
	var created struct {
		ItemGroup  *struct{}          `json:"item_group"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceCreateItemGroupMethod, `{"parent_id":4,"code":"X","name":"Ex"}`), &created)
	if created.ItemGroup == nil || created.Violations == nil || len(created.Violations) != 0 {
		t.Errorf("created = %+v", created)
	}

	sh.UpdateItemGroupMock.Expect(minimock.AnyContext, 5, ledger.ItemGroupInput{Parent: 2, Code: "X", Name: "Ex"}).
		Return(ledger.ItemGroup{}, []ledger.Violation{ledger.ItemGroupCodeDuplicate("code", "P~X"), ledger.ItemGroupParentCycle(5, 2)}, nil)
	var updated struct {
		ItemGroup  *struct{}          `json:"item_group"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceUpdateItemGroupMethod,
		`{"id":5,"item_group":{"parent_id":2,"code":"X","name":"Ex"}}`), &updated)
	if updated.ItemGroup != nil || len(updated.Violations) != 2 || updated.Violations[0].Params["full_code"] != "P~X" ||
		updated.Violations[1].Key != "error.item_group_parent_cycle" {
		t.Errorf("updated = %+v", updated)
	}
	if resp := env.call(ledgerpb.ItemGroupServiceUpdateItemGroupMethod, `{"id":5}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without item_group: error = %+v", resp.Error)
	}

	sh.DeleteItemGroupMock.Expect(minimock.AnyContext, 3).Return([]ledger.Violation{ledger.ItemGroupHasChildren(3), ledger.ItemGroupHasItems(3)}, nil)
	var deleted struct {
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceDeleteItemGroupMethod, `{"id":3}`), &deleted)
	if len(deleted.Violations) != 2 || deleted.Violations[0].Key != "error.item_group_has_children" ||
		deleted.Violations[1].Key != "error.item_group_has_items" || deleted.Violations[0].Field != "id" {
		t.Errorf("deleted = %+v", deleted)
	}
}

func TestItemGroupServiceErrors(t *testing.T) {
	env, sh := newItemGroupEnv(t)
	sh.ListItemGroupsMock.Return(nil, database.ErrNoDatabase)
	sh.CreateItemGroupMock.Return(ledger.ItemGroup{}, nil, database.ErrNoDatabase)
	sh.UpdateItemGroupMock.Return(ledger.ItemGroup{}, nil, database.ErrNoDatabase)
	sh.DeleteItemGroupMock.Return(nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{
		ledgerpb.ItemGroupServiceListItemGroupsMethod:  `{}`,
		ledgerpb.ItemGroupServiceCreateItemGroupMethod: `{}`,
		ledgerpb.ItemGroupServiceUpdateItemGroupMethod: `{"id":1,"item_group":{}}`,
		ledgerpb.ItemGroupServiceDeleteItemGroupMethod: `{"id":1}`,
	})
}

// ---- номенклатура ----

func newItemEnv(t *testing.T) (*testEnv, *ItemShellMock) {
	t.Helper()
	mock := NewItemShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterItemServiceServer(env.rpc, NewItemService(mock))
	return env, mock
}

func TestItemServiceListItems(t *testing.T) {
	env, sh := newItemEnv(t)
	sh.ListItemsMock.Expect(minimock.AnyContext, ledger.ItemFilter{Group: 3, Subgroups: true, Search: "pen"}).Return([]ledger.Item{{
		ID: 7, SKU: "S1", Name: "Pen", Group: ledger.ItemGroupRef{ID: 3, FullCode: "A~B", Name: "Beta"},
		Type: ledger.ItemType{ID: ledger.ItemTypeItem, Label: "item"},
		Unit: ledger.UnitRef{ID: 2, Code: "kg", Name: "kg", Denom: 1000}, HasStocks: true, CostMethodEffective: ledger.CostFIFO}}, nil)
	var list struct {
		Items []struct {
			ID    int64  `json:"id,string"`
			SKU   string `json:"sku"`
			Name  string `json:"name"`
			Group struct {
				ID       int64  `json:"id,string"`
				FullCode string `json:"full_code"`
			} `json:"group"`
			Type struct {
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"type"`
			Unit struct {
				ID    int64  `json:"id,string"`
				Code  string `json:"code"`
				Name  string `json:"name"`
				Denom int    `json:"denom"`
			} `json:"unit"`
			HasStocks           bool   `json:"has_stocks"`
			CostMethodEffective string `json:"cost_method_effective_id"`
		} `json:"items"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceListItemsMethod, `{"item_group_id":3,"include_subgroups":true,"search":"pen"}`), &list)
	if len(list.Items) != 1 {
		t.Fatalf("list = %+v", list)
	}
	it := list.Items[0]
	if it.ID != 7 || it.SKU != "S1" || it.Group.ID != 3 || it.Group.FullCode != "A~B" || it.Type.ID != "item" || it.Type.Label != "item" ||
		it.Unit.ID != 2 || it.Unit.Code != "kg" || it.Unit.Denom != 1000 || !it.HasStocks ||
		it.CostMethodEffective != "fifo" {
		t.Errorf("item = %+v", it)
	}
}

func TestItemServiceListItemTypes(t *testing.T) {
	env, sh := newItemEnv(t)
	sh.ListItemTypesMock.Expect(minimock.AnyContext).Return([]ledger.ItemType{{ID: "item", Label: "номенклатура"}, {ID: "service", Label: "услуга"}}, nil)
	var got struct {
		ItemTypes []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"item_types"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceListItemTypesMethod, `{}`), &got)
	if len(got.ItemTypes) != 2 || got.ItemTypes[1].ID != "service" || got.ItemTypes[1].Label != "услуга" {
		t.Errorf("types = %+v", got)
	}
}

func TestItemServiceCreateUpdateDelete(t *testing.T) {
	env, sh := newItemEnv(t)
	in := ledger.ItemInput{Group: 3, SKU: "S1", Name: "Pen", Type: "item", Unit: 2}
	sh.CreateItemMock.Expect(minimock.AnyContext, in).Return(ledger.Item{ID: 7, Name: "Pen"}, nil, nil)
	var created struct {
		Item       *struct{}          `json:"item"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceCreateItemMethod,
		`{"item_group_id":3,"sku":"S1","name":"Pen","item_type_id":"item","unit_id":2}`), &created)
	if created.Item == nil || created.Violations == nil || len(created.Violations) != 0 {
		t.Errorf("created = %+v", created)
	}

	sh.UpdateItemMock.Expect(minimock.AnyContext, 7, ledger.ItemInput{Group: 3, Name: "Pen", Type: "service", Unit: 2}).
		Return(ledger.Item{}, []ledger.Violation{ledger.ItemHasStocks("item_type_id", 7), ledger.ItemUnitLocked(7),
			ledger.ItemSKUDuplicate("S1"), ledger.ItemNameDuplicate("Pen")}, nil)
	var updated struct {
		Item       *struct{}          `json:"item"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceUpdateItemMethod,
		`{"id":7,"item":{"item_group_id":3,"name":"Pen","item_type_id":"service","unit_id":2}}`), &updated)
	if updated.Item != nil || len(updated.Violations) != 4 || updated.Violations[0].Field != "item_type_id" ||
		updated.Violations[0].Key != "error.item_has_stocks" || updated.Violations[1].Key != "error.item_unit_locked" ||
		updated.Violations[2].Params["sku"] != "S1" || updated.Violations[3].Params["name"] != "Pen" {
		t.Errorf("updated = %+v", updated)
	}
	if resp := env.call(ledgerpb.ItemServiceUpdateItemMethod, `{"id":7}`); resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without item: error = %+v", resp.Error)
	}

	sh.DeleteItemMock.Expect(minimock.AnyContext, 7).Return([]ledger.Violation{ledger.ItemHasStocks("id", 7)}, nil)
	var deleted struct {
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceDeleteItemMethod, `{"id":7}`), &deleted)
	if len(deleted.Violations) != 1 || deleted.Violations[0].Field != "id" || deleted.Violations[0].Key != "error.item_has_stocks" {
		t.Errorf("deleted = %+v", deleted)
	}
}

func TestItemServiceErrors(t *testing.T) {
	env, sh := newItemEnv(t)
	sh.ListItemsMock.Return(nil, database.ErrNoDatabase)
	sh.ListItemTypesMock.Return(nil, database.ErrNoDatabase)
	sh.CreateItemMock.Return(ledger.Item{}, nil, database.ErrNoDatabase)
	sh.UpdateItemMock.Return(ledger.Item{}, nil, database.ErrNoDatabase)
	sh.DeleteItemMock.Return(nil, database.ErrItemNotFound)
	assertNoDatabase(t, env, map[string]string{
		ledgerpb.ItemServiceListItemsMethod:     `{}`,
		ledgerpb.ItemServiceListItemTypesMethod: `{}`,
		ledgerpb.ItemServiceCreateItemMethod:    `{}`,
		ledgerpb.ItemServiceUpdateItemMethod:    `{"id":1,"item":{}}`,
	})
	if resp := env.call(ledgerpb.ItemServiceDeleteItemMethod, `{"id":99}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "item not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

// ---- остатки ----

func TestItemStockService(t *testing.T) {
	mock := NewItemStockShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterItemStockServiceServer(env.rpc, NewItemStockService(mock))
	mock.ListItemStocksMock.Expect(minimock.AnyContext, ledger.ItemStockFilter{Location: 1, Group: 2, Item: 3, Currency: "USD",
		Account: 7, Search: "pen", HideZero: true}).Return([]ledger.ItemStock{{
		Item:     ledger.StockItem{ID: 3, SKU: "S1", Name: "Pen", GroupFullCode: "A~B"},
		Type:     ledger.ItemType{ID: ledger.ItemTypeItem, Label: "item"},
		Location: ledger.LocationRef{ID: 1, Code: "MAIN", Name: "Main"},
		Account:  ledger.StockAccount{ID: 7, FullCode: "10~1", Name: "Goods"},
		Currency: ledger.StockCurrency{ID: "USD", Denom: 100, Symbol: "$"},
		Unit:     ledger.UnitRef{ID: 4, Code: "kg", Name: "kg", Denom: 1000},
		Qty:      2500, Amount: 123456}}, nil)
	var got struct {
		ItemStocks []struct {
			Item struct {
				ID            int64  `json:"id,string"`
				SKU           string `json:"sku"`
				Name          string `json:"name"`
				GroupFullCode string `json:"group_full_code"`
			} `json:"item"`
			Type struct {
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"type"`
			Location struct {
				ID   int64  `json:"id,string"`
				Code string `json:"code"`
				Name string `json:"name"`
			} `json:"location"`
			Account struct {
				ID       int64  `json:"id,string"`
				FullCode string `json:"full_code"`
				Name     string `json:"name"`
			} `json:"account"`
			Currency struct {
				ID     string `json:"id"`
				Denom  int    `json:"denom"`
				Symbol string `json:"symbol"`
			} `json:"currency"`
			Unit struct {
				Code  string `json:"code"`
				Name  string `json:"name"`
				Denom int    `json:"denom"`
			} `json:"unit"`
			Qty    int64 `json:"qty,string"`
			Amount int64 `json:"amount,string"`
		} `json:"item_stocks"`
	}
	decodeResult(t, env.call(ledgerpb.ItemStockServiceListItemStocksMethod,
		`{"location_id":1,"item_group_id":2,"item_id":3,"currency_id":"USD","account_id":7,"search":"pen","hide_zero":true}`), &got)
	if len(got.ItemStocks) != 1 {
		t.Fatalf("stocks = %+v", got)
	}
	s := got.ItemStocks[0]
	if s.Item.ID != 3 || s.Item.SKU != "S1" || s.Item.GroupFullCode != "A~B" || s.Type.ID != "item" || s.Location.Code != "MAIN" ||
		s.Account.ID != 7 || s.Account.FullCode != "10~1" || s.Account.Name != "Goods" ||
		s.Currency.ID != "USD" || s.Currency.Denom != 100 || s.Currency.Symbol != "$" || s.Unit.Code != "kg" || s.Unit.Denom != 1000 ||
		s.Qty != 2500 || s.Amount != 123456 {
		t.Errorf("stock = %+v", s)
	}

	// Без фильтра, пустой результат - пустой список, ошибка БД - прикладная ошибка.
	mock.ListItemStocksMock.Expect(minimock.AnyContext, ledger.ItemStockFilter{}).Return(nil, nil)
	if resp := env.call(ledgerpb.ItemStockServiceListItemStocksMethod, `{}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"item_stocks":[]`) {
		t.Errorf("empty: result = %s, error = %+v", resp.Result, resp.Error)
	}
	// По партиям: партия FIFO с операцией и документом; у строки средней партии нет.
	mock.ListItemStocksMock.Expect(minimock.AnyContext, ledger.ItemStockFilter{ByLots: true}).Return([]ledger.ItemStock{
		{Qty: 1},
		{Qty: 2, Lot: ledger.StockLot{ID: 5, DateTime: 20260102030405, Batch: 9,
			Operation: ledger.Operation{ID: ledger.Purch, Label: "Purchase", IsAuto: true}, DocID: 4}}}, nil)
	resp := env.call(ledgerpb.ItemStockServiceListItemStocksMethod, `{"by_lots":true}`)
	if resp.Error != nil || strings.Count(string(resp.Result), `"lot":{`) != 1 || !strings.Contains(string(resp.Result),
		`"lot":{"id":"5","date_time":"20260102030405","batch_id":"9","operation":{"id":"purch","label":"Purchase","is_auto":true},"doc_id":"4"}`) {
		t.Errorf("by lots: result = %s, error = %+v", resp.Result, resp.Error)
	}
	mock.ListItemStocksMock.Expect(minimock.AnyContext, ledger.ItemStockFilter{}).Return(nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{ledgerpb.ItemStockServiceListItemStocksMethod: `{}`})
}

// Справочники номенклатуры через JSON-RPC поверх настоящей оболочки и БД (язык БД - русский).
func TestItemCatalogsWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterLocationServiceServer(env.rpc, NewLocationService(sh))
	ledgerpb.RegisterUnitServiceServer(env.rpc, NewUnitService(sh))
	ledgerpb.RegisterItemGroupServiceServer(env.rpc, NewItemGroupService(sh))
	ledgerpb.RegisterItemServiceServer(env.rpc, NewItemService(sh))
	ledgerpb.RegisterItemStockServiceServer(env.rpc, NewItemStockService(sh))

	assertNoDatabase(t, env, map[string]string{
		ledgerpb.LocationServiceListLocationsMethod:    `{}`,
		ledgerpb.UnitServiceListUnitsMethod:            `{}`,
		ledgerpb.ItemGroupServiceListItemGroupsMethod:  `{}`,
		ledgerpb.ItemServiceListItemsMethod:            `{}`,
		ledgerpb.ItemStockServiceListItemStocksMethod:  `{}`,
		ledgerpb.ItemServiceListItemTypesMethod:        `{}`,
		ledgerpb.ItemGroupServiceCreateItemGroupMethod: `{"code":"A","name":"A"}`,
		ledgerpb.LocationServiceDeleteLocationMethod:   `{"id":1}`,
		ledgerpb.ItemServiceDeleteItemMethod:           `{"id":1}`,
		ledgerpb.UnitServiceUpdateUnitMethod:           `{"id":1,"unit":{"code":"x","name":"x","denom":1}}`,
		ledgerpb.ItemGroupServiceDeleteItemGroupMethod: `{"id":1}`,
		ledgerpb.LocationServiceUpdateLocationMethod:   `{"id":1,"location":{"code":"x","name":"x"}}`,
		ledgerpb.ItemServiceUpdateItemMethod:           `{"id":1,"item":{"item_group_id":1}}`,
		ledgerpb.UnitServiceDeleteUnitMethod:           `{"id":1}`,
		ledgerpb.LocationServiceCreateLocationMethod:   `{"code":"x","name":"x"}`,
		ledgerpb.UnitServiceCreateUnitMethod:           `{"code":"x","name":"x","denom":1}`,
		ledgerpb.ItemServiceCreateItemMethod:           `{"item_group_id":1,"name":"x","item_type_id":"item","unit_id":1}`,
	})
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	// Начальные данные на языке БД.
	var locs struct {
		Locations []struct{ Code, Name string } `json:"locations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceListLocationsMethod, `{}`), &locs)
	// Кроме места хранения по умолчанию в тестовых данных есть второй склад.
	if len(locs.Locations) != 2 || locs.Locations[0].Code != "MAIN" || locs.Locations[0].Name != "Основной" {
		t.Errorf("locations = %+v", locs)
	}
	var units struct {
		Units []struct {
			ID    int64  `json:"id,string"`
			Code  string `json:"code"`
			Name  string `json:"name"`
			Denom int    `json:"denom"`
		} `json:"units"`
	}
	decodeResult(t, env.call(ledgerpb.UnitServiceListUnitsMethod, `{}`), &units)
	if len(units.Units) != 4 || units.Units[0].Code != "h" || units.Units[0].Name != "час" || units.Units[0].Denom != 100 {
		t.Fatalf("units = %+v", units)
	}
	var types struct {
		ItemTypes []struct{ ID, Label string } `json:"item_types"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceListItemTypesMethod, `{}`), &types)
	if len(types.ItemTypes) != 2 || types.ItemTypes[0].Label != "номенклатура" || types.ItemTypes[1].Label != "услуга" {
		t.Errorf("types = %+v", types)
	}

	// Группа, номенклатура, перенос, нарушения, остатки.
	var group struct {
		ItemGroup *struct {
			ID int64 `json:"id,string"`
		} `json:"item_group"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceCreateItemGroupMethod, `{"code":"G","name":"Goods"}`), &group)
	if group.ItemGroup == nil {
		t.Fatal("group was not created")
	}
	gid, uid := itoa64(group.ItemGroup.ID), itoa64(units.Units[3].ID) // "pcs"
	var item struct {
		Item *struct {
			ID int64 `json:"id,string"`
		} `json:"item"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceCreateItemMethod,
		`{"item_group_id":`+gid+`,"sku":"","name":"Pen","item_type_id":"item","unit_id":`+uid+`}`), &item)
	if item.Item == nil || len(item.Violations) != 0 {
		t.Fatalf("item = %+v", item)
	}
	var dup struct {
		Item       *struct{}          `json:"item"`
		Violations violationsJSONList `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceCreateItemMethod,
		`{"item_group_id":`+gid+`,"name":"Pen","item_type_id":"bad","unit_id":999}`), &dup)
	if dup.Item != nil || len(dup.Violations) != 3 || dup.Violations[0].Key != "error.item_type_unknown" ||
		dup.Violations[1].Key != "error.item_unit_unknown" || dup.Violations[2].Key != "error.item_name_duplicate" {
		t.Errorf("violations = %+v", dup)
	}
	if resp := env.call(ledgerpb.ItemServiceListItemsMethod, `{"item_group_id":`+gid+`,"search":"PE"}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"name":"Pen"`) {
		t.Errorf("list items: %s, %+v", resp.Result, resp.Error)
	}
	// У новой номенклатуры остатков нет (остатки тестовых данных зависят от их состава).
	if resp := env.call(ledgerpb.ItemStockServiceListItemStocksMethod, `{}`); resp.Error != nil ||
		strings.Contains(string(resp.Result), `"name":"Pen"`) {
		t.Errorf("list stocks: %s, %+v", resp.Result, resp.Error)
	}
	// Группа с номенклатурой и единица в использовании не удаляются.
	if resp := env.call(ledgerpb.ItemGroupServiceDeleteItemGroupMethod, `{"id":`+gid+`}`); !strings.Contains(string(resp.Result), "error.item_group_has_items") {
		t.Errorf("delete used group = %s", resp.Result)
	}
	if resp := env.call(ledgerpb.UnitServiceDeleteUnitMethod, `{"id":`+uid+`}`); !strings.Contains(string(resp.Result), "error.unit_used") {
		t.Errorf("delete used unit = %s", resp.Result)
	}
	if resp := env.call(ledgerpb.ItemServiceDeleteItemMethod, `{"id":`+itoa64(item.Item.ID)+`}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"violations":[]`) {
		t.Errorf("delete item: %s, %+v", resp.Result, resp.Error)
	}
}
