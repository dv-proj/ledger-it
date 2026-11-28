package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// stockLineJSON - проводка с номенклатурой, местом хранения и количеством в ответе API.
type stockLineJSON struct {
	ID       int64 `json:"id,string"`
	Amount   int64 `json:"amount,string"`
	Qty      int64 `json:"qty,string"`
	Location *struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"location"`
	Item *struct {
		ID            int64  `json:"id,string"`
		SKU           string `json:"sku"`
		Name          string `json:"name"`
		GroupFullCode string `json:"group_full_code"`
		Type          struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"type"`
		Unit struct {
			ID    int64  `json:"id,string"`
			Code  string `json:"code"`
			Name  string `json:"name"`
			Denom int32  `json:"denom"`
		} `json:"unit"`
	} `json:"item"`
}

type stockBatchResultJSON struct {
	Batch *struct {
		Lines []stockLineJSON `json:"lines"`
	} `json:"batch"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func TestBatchLineStockDataInResult(t *testing.T) {
	env := newBatchEnv(t)
	b := storedBatch()
	b.Lines[0].Location = ledger.LocationRef{ID: 2, Code: "MAIN", Name: "Main"}
	b.Lines[0].Item = ledger.LineItem{ID: 5, SKU: "S-1", Name: "Sugar", GroupFullCode: "FOOD~SWEET",
		Type: ledger.ItemType{ID: ledger.ItemTypeItem, Label: "item"},
		Unit: ledger.UnitRef{ID: 3, Code: "kg", Name: "Kilogram", Denom: 1000}}
	b.Lines[0].Qty = -2500
	env.batches.ListBatchesMock.Return([]ledger.Batch{b}, nil)
	resp := env.call(ledgerpb.BatchServiceListBatchesMethod, `{}`)
	var got struct {
		Batches []struct {
			Lines []stockLineJSON `json:"lines"`
		} `json:"batches"`
	}
	decodeResult(t, resp, &got)
	l := got.Batches[0].Lines[0]
	if l.Qty != -2500 || l.Location == nil || l.Location.ID != 2 || l.Location.Code != "MAIN" || l.Item == nil ||
		l.Item.ID != 5 || l.Item.SKU != "S-1" || l.Item.Name != "Sugar" || l.Item.GroupFullCode != "FOOD~SWEET" ||
		l.Item.Type.ID != "item" || l.Item.Unit.ID != 3 || l.Item.Unit.Code != "kg" || l.Item.Unit.Name != "Kilogram" ||
		l.Item.Unit.Denom != 1000 {
		t.Errorf("line = %s", resp.Result)
	}
	// У строки без номенклатуры и места поля пусты.
	if d := got.Batches[0].Lines[1]; d.Location != nil || d.Item != nil || d.Qty != 0 {
		t.Errorf("draft line = %+v", d)
	}
}

func TestSaveBatchConvertsStockInput(t *testing.T) {
	env := newBatchEnv(t)
	want := ledger.BatchInput{DateTime: 20260315123045, Lines: []ledger.BatchLineInput{
		{AccountID: 4, Amount: -1500, LocationID: 2, ItemID: 5, Qty: -2500}, {AccountID: 6, Amount: 1500}}}
	env.batches.SaveBatchMock.Expect(minimock.AnyContext, want).Return(storedBatch(), nil, nil)
	resp := env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"date_time":20260315123045,"lines":[`+
		`{"account_id":4,"amount":-1500,"location_id":2,"item_id":5,"qty":-2500},{"account_id":6,"amount":1500}]}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
}

func TestStockViolationsInBatchResult(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.SaveBatchMock.Return(ledger.Batch{}, []ledger.Violation{ledger.UnknownLineItem(1, 9), ledger.UnknownLineLocation(1, 8)}, nil)
	var got stockBatchResultJSON
	decodeResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"lines":[{},{"item_id":9,"location_id":8}]}`), &got)
	if got.Batch != nil || len(got.Violations) != 2 || got.Violations[0].Field != "lines[1].item_id" ||
		got.Violations[0].Key != "error.line_item_unknown" || got.Violations[0].Params["id"] != "9" ||
		got.Violations[1].Field != "lines[1].location_id" || got.Violations[1].Key != "error.line_location_unknown" {
		t.Errorf("violations = %+v", got.Violations)
	}
	key := ledger.StockKey{Item: 5, Location: 2}
	env.batches.PostBatchMock.Return(ledger.Batch{}, []ledger.Violation{ledger.StockInsufficient(key,
		ledger.StockNames{Item: "Sugar", Location: "MAIN"})}, nil)
	got = stockBatchResultJSON{}
	decodeResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":1}`), &got)
	if len(got.Violations) != 1 || got.Violations[0].Key != "error.stock_insufficient" || got.Violations[0].Field != "lines" ||
		got.Violations[0].Params["item"] != "Sugar" || got.Violations[0].Params["location"] != "MAIN" ||
		got.Violations[0].Params["item_id"] != "5" || got.Violations[0].Params["location_id"] != "2" {
		t.Errorf("post violations = %+v", got.Violations)
	}
}

func TestItemAndLocationHasOperationsInResult(t *testing.T) {
	env, items := newItemEnv(t)
	items.ListItemsMock.Return([]ledger.Item{{ID: 1, Name: "Pen", HasOperations: true}, {ID: 2, Name: "Ink", HasStocks: true}}, nil)
	var gotItems struct {
		Items []struct {
			HasStocks     bool `json:"has_stocks"`
			HasOperations bool `json:"has_operations"`
		} `json:"items"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceListItemsMethod, `{}`), &gotItems)
	if len(gotItems.Items) != 2 || !gotItems.Items[0].HasOperations || gotItems.Items[0].HasStocks ||
		gotItems.Items[1].HasOperations || !gotItems.Items[1].HasStocks {
		t.Errorf("items = %+v", gotItems)
	}
	env, locs := newLocationEnv(t)
	locs.ListLocationsMock.Return([]ledger.Location{{ID: 1, Code: "MAIN", HasOperations: true}}, nil)
	var gotLocs struct {
		Locations []struct {
			HasOperations bool `json:"has_operations"`
		} `json:"locations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceListLocationsMethod, `{}`), &gotLocs)
	if len(gotLocs.Locations) != 1 || !gotLocs.Locations[0].HasOperations {
		t.Errorf("locations = %+v", gotLocs)
	}
}

// Движение по ТМЦ через настоящую оболочку: сохранение с номенклатурой, проведение, остаток, снятие проведения.
func TestStockPostingWithRealShell(t *testing.T) {
	env := newPostingEnv(t)
	group, vs, err := env.db.CreateItemGroup(t.Context(), ledger.ItemGroupInput{Code: "G", Name: "Goods"})
	if err != nil || len(vs) > 0 {
		t.Fatalf("group: %v, %v", vs, err)
	}
	// Остаток склада MAIN ведется на его счете (счет товаров тестовых данных).
	var unitID, locID int64
	var stockAcc string
	if err = env.db.DB().QueryRow(`SELECT (SELECT id FROM unit WHERE code = 'kg'), l.id, a.full_code
	  FROM location l JOIN ledger_accounts a ON a.id = l.account_id WHERE l.code = 'MAIN'`).
		Scan(&unitID, &locID, &stockAcc); err != nil {
		t.Fatal(err)
	}
	item, vs, err := env.db.CreateItem(t.Context(), ledger.ItemInput{Group: group.ID, Name: "Sugar", Type: ledger.ItemTypeItem,
		Unit: ledger.UnitID(unitID)})
	if err != nil || len(vs) > 0 {
		t.Fatalf("item: %v, %v", vs, err)
	}
	line := func(account string, amount, itemID, loc, qty int64) string {
		return `{"account_id":` + itoa64(env.accounts[account]) + `,"amount":` + itoa64(amount) + `,"item_id":` + itoa64(itemID) +
			`,"location_id":` + itoa64(loc) + `,"qty":` + itoa64(qty) + `}`
	}
	save := func(lines ...string) stockBatchResultJSON {
		var got stockBatchResultJSON
		decodeResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod,
			`{"date_time":20260301101500,"lines":[`+strings.Join(lines, ",")+`]}`), &got)
		return got
	}
	// Количество без номенклатуры и неизвестные ссылки.
	if bad := save(line(postFood, 100, 99999, 99998, 1)); bad.Batch != nil || len(bad.Violations) != 2 ||
		bad.Violations[0].Key != "error.line_item_unknown" || bad.Violations[1].Key != "error.line_location_unknown" {
		t.Errorf("unknown refs = %+v", bad)
	}
	saved := save(line(stockAcc, 2500, int64(item.ID), locID, 2500), line(postChecking, -2500, 0, 0, 0))
	if saved.Batch == nil || len(saved.Violations) != 0 {
		t.Fatalf("save = %+v", saved)
	}
	l := saved.Batch.Lines[0]
	if l.Qty != 2500 || l.Location == nil || l.Location.Code != "MAIN" || l.Item == nil || l.Item.Name != "Sugar" ||
		l.Item.Unit.Code != "kg" || l.Item.Unit.Denom != 1000 || l.Item.GroupFullCode != "G" || l.Item.Type.ID != "item" {
		t.Errorf("saved line = %+v", l)
	}
	var id int64
	if err = env.db.DB().QueryRow(`SELECT max(id) FROM ledger_batch`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	post := func() stockBatchResultJSON {
		var got stockBatchResultJSON
		decodeResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+itoa64(id)+`}`), &got)
		return got
	}
	stock := func() string {
		var s string
		if err = env.db.DB().QueryRow(`SELECT ifnull((SELECT qty || '/' || amount FROM item_stocks WHERE item_id = ?), 'none')`,
			int64(item.ID)).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := post(); got.Batch == nil || len(got.Violations) != 0 || stock() != "2500/2500" {
		t.Fatalf("post = %+v, stock = %s", got, stock())
	}
	// Списание больше остатка - нарушение с названиями, а не техническая ошибка.
	out := save(line(stockAcc, -3000, int64(item.ID), locID, -3000), line(postChecking, 3000, 0, 0, 0))
	if out.Batch == nil {
		t.Fatalf("save out = %+v", out)
	}
	if err = env.db.DB().QueryRow(`SELECT max(id) FROM ledger_batch`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if got := post(); got.Batch != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.stock_insufficient" ||
		got.Violations[0].Params["item"] != "Sugar" || got.Violations[0].Params["location"] != "MAIN" || stock() != "2500/2500" {
		t.Errorf("write-off = %+v, stock = %s", got, stock())
	}
}
