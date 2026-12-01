package api

import (
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Партии: фильтр запроса доходит до оболочки, партия и проводка переводятся в сообщения API; пустой результат -
// пустой список, нет БД - прикладная ошибка.
func TestItemLotService(t *testing.T) {
	mock := NewItemLotShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterItemLotServiceServer(env.rpc, NewItemLotService(mock))

	mock.ListItemLotsMock.Expect(minimock.AnyContext, ledger.ItemLotFilter{Items: []ledger.ItemID{3, 4},
		Operations: []ledger.OperationID{ledger.General, ledger.Purch}}).Return([]ledger.ItemLot{{
		ID: 5, Item: ledger.StockItem{ID: 3, SKU: "S1", Name: "Pen", GroupFullCode: "A~B"},
		Unit: ledger.UnitRef{ID: 2, Code: "kg", Name: "kg", Denom: 1000}, DateTime: 20260102030405, Batch: 9,
		BatchDateTime: 20260102030405, Operation: ledger.Operation{ID: ledger.Purch, Label: "Purchase", IsAuto: true},
		BatchNotes: "note", Posted: true, Qty: 2500, Amount: 12345,
		Currency: ledger.StockCurrency{ID: "USD", Denom: 100, Symbol: "$"}}}, nil)
	resp := env.call(ledgerpb.ItemLotServiceListItemLotsMethod, `{"item_ids":[3,4],"operation_ids":["general","purch"]}`)
	want := `{"id":"5","item":{"id":"3","sku":"S1","name":"Pen","group_full_code":"A~B"},` +
		`"unit":{"id":"2","code":"kg","name":"kg","denom":1000},"date_time":"20260102030405","batch_id":"9",` +
		`"batch_date_time":"20260102030405","operation":{"id":"purch","label":"Purchase","is_auto":true},` +
		`"batch_notes":"note","posted":true,"qty":"2500","amount":"12345","currency":{"id":"USD","denom":100,"symbol":"$"}}`
	if resp.Error != nil || !strings.Contains(string(resp.Result), want) {
		t.Errorf("lots: result = %s, error = %+v", resp.Result, resp.Error)
	}
	mock.ListItemLotsMock.Expect(minimock.AnyContext, ledger.ItemLotFilter{Items: []ledger.ItemID{3}, NewestFirst: true, Location: 7}).Return(nil, nil)
	if resp = env.call(ledgerpb.ItemLotServiceListItemLotsMethod, `{"item_ids":[3],"newest_first":true,"location_id":7}`); resp.Error != nil {
		t.Errorf("newest first: error = %+v", resp.Error)
	}
	mock.ListItemLotsMock.Expect(minimock.AnyContext, ledger.ItemLotFilter{}).Return(nil, nil)
	if resp = env.call(ledgerpb.ItemLotServiceListItemLotsMethod, `{}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"item_lots":[]`) {
		t.Errorf("empty lots: result = %s, error = %+v", resp.Result, resp.Error)
	}

	mock.ListItemLotEntriesMock.Expect(minimock.AnyContext, 5).Return([]ledger.ItemLotEntry{{
		ID: 11, Batch: 9, BatchDateTime: 20260102030405, Operation: ledger.Operation{ID: ledger.General, Label: "General"},
		Account: ledger.StockAccount{ID: 7, FullCode: "10~1", Name: "Goods"}, Currency: ledger.StockCurrency{ID: "USD", Denom: 100},
		Location: ledger.LocationRef{ID: 1, Code: "MAIN", Name: "Main"}, Qty: -500, Amount: -2000, Note: "n"}}, nil)
	resp = env.call(ledgerpb.ItemLotServiceListItemLotEntriesMethod, `{"lot_id":5}`)
	want = `{"id":"11","batch_id":"9","batch_date_time":"20260102030405","operation":{"id":"general","label":"General",` +
		`"is_auto":false},"account":{"id":"7","full_code":"10~1","name":"Goods"},"currency":{"id":"USD","denom":100,"symbol":""},` +
		`"location":{"id":"1","code":"MAIN","name":"Main"},"qty":"-500","amount":"-2000","note":"n"}`
	if resp.Error != nil || !strings.Contains(string(resp.Result), want) {
		t.Errorf("entries: result = %s, error = %+v", resp.Result, resp.Error)
	}

	mock.ListItemLotsMock.Expect(minimock.AnyContext, ledger.ItemLotFilter{}).Return(nil, database.ErrNoDatabase)
	mock.ListItemLotEntriesMock.Expect(minimock.AnyContext, 0).Return(nil, database.ErrNoDatabase)
	mock.CreateItemLotMock.Expect(minimock.AnyContext, 0, 0).Return(ledger.ItemLot{}, nil, database.ErrNoDatabase)
	mock.DeleteItemLotMock.Expect(minimock.AnyContext, 0).Return(nil, database.ErrNoDatabase)
	assertNoDatabase(t, env, map[string]string{ledgerpb.ItemLotServiceListItemLotsMethod: `{}`,
		ledgerpb.ItemLotServiceListItemLotEntriesMethod: `{}`, ledgerpb.ItemLotServiceCreateItemLotMethod: `{}`,
		ledgerpb.ItemLotServiceDeleteItemLotMethod: `{}`})
}

// Создание и удаление партии: запрос доходит до оболочки, при успехе - партия, при нарушениях - они (партии нет).
func TestItemLotCreateDelete(t *testing.T) {
	mock := NewItemLotShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterItemLotServiceServer(env.rpc, NewItemLotService(mock))

	mock.CreateItemLotMock.Expect(minimock.AnyContext, 9, 3).Return(ledger.ItemLot{ID: 5, Item: ledger.StockItem{ID: 3, Name: "Pen"},
		DateTime: 20260102030405, Batch: 9, BatchDateTime: 20260102030405, Operation: ledger.Operation{ID: ledger.General}}, nil, nil)
	resp := env.call(ledgerpb.ItemLotServiceCreateItemLotMethod, `{"batch_id":9,"item_id":3}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"item_lot":{"id":"5"`) ||
		!strings.Contains(string(resp.Result), `"batch_id":"9"`) || !strings.Contains(string(resp.Result), `"violations":[]`) {
		t.Errorf("create: result = %s, error = %+v", resp.Result, resp.Error)
	}
	mock.CreateItemLotMock.Expect(minimock.AnyContext, 9, 3).Return(ledger.ItemLot{},
		[]ledger.Violation{ledger.ItemLotBatchPosted(ledger.FieldItemLotBatch, 9)}, nil)
	resp = env.call(ledgerpb.ItemLotServiceCreateItemLotMethod, `{"batch_id":9,"item_id":3}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), `"item_lot":{`) ||
		!strings.Contains(string(resp.Result), `"field":"batch_id","key":"error.item_lot_batch_posted"`) {
		t.Errorf("create violation: result = %s, error = %+v", resp.Result, resp.Error)
	}

	mock.DeleteItemLotMock.Expect(minimock.AnyContext, 5).Return(nil, nil)
	if resp = env.call(ledgerpb.ItemLotServiceDeleteItemLotMethod, `{"id":5}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"violations":[]`) {
		t.Errorf("delete: result = %s, error = %+v", resp.Result, resp.Error)
	}
	mock.DeleteItemLotMock.Expect(minimock.AnyContext, 5).Return([]ledger.Violation{ledger.ItemLotUsed(5, 12)}, nil)
	if resp = env.call(ledgerpb.ItemLotServiceDeleteItemLotMethod, `{"id":5}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"key":"error.item_lot_used"`) {
		t.Errorf("delete violation: result = %s, error = %+v", resp.Result, resp.Error)
	}
}
