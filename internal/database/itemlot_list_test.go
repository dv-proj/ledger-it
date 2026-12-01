package database

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// lotKeys возвращает партии как "<номенклатура>@b<операция-источник>/<тип операции>=<остаток qty>/<amount> <валюта>".
func lotKeys(list []ledger.ItemLot) []string {
	res := make([]string, len(list))
	for i, l := range list {
		res[i] = l.Item.Name + "@" + bref(l.Batch) + "/" + string(l.Operation.ID) + "=" + itoa(int64(l.Qty)) + "/" +
			itoa(int64(l.Amount)) + " " + string(l.Currency.ID)
	}
	return res
}

// lotEntryKeys возвращает проводки партии как "b<операция>:<склад>:<счет>:<qty>/<amount>".
func lotEntryKeys(list []ledger.ItemLotEntry) []string {
	res := make([]string, len(list))
	for i, e := range list {
		res[i] = bref(e.Batch) + ":" + e.Location.Code + ":" + e.Account.FullCode + ":" + itoa(int64(e.Qty)) + "/" +
			itoa(int64(e.Amount))
	}
	return res
}

// Список партий: порядок FIFO (дата партии, id), операция-источник и остаток по всем складам; фильтры по номенклатуре
// и типам операций (по отдельности и вместе). Проводки партии: приход, расход и перемещение по дате операции.
func TestListItemLots(t *testing.T) {
	env := newFIFOEnv(t)
	other := env.goods(env.group, "Other").ID
	in := ledger.BatchLineInput{AccountID: env.stock, Amount: 300, ItemID: other, LocationID: env.loc, Qty: 3}
	bank := ledger.BatchLineInput{AccountID: env.bank, Amount: -300}
	r0id := env.general(fifoDay(1), in, bank)
	in.LotID = env.newLot(other, r0id)
	env.saveBatch(ledger.BatchInput{ID: r0id, DateTime: fifoDay(1), Lines: []ledger.BatchLineInput{in, bank}})
	r0 := env.post(r0id)
	r1 := env.receipt(fifoDay(2), 10, 1000)
	p := env.purchAt(fifoDay(3), 5, 600)
	exp := env.post(env.expense(fifoDay(4), env.lotOf(r1.ID), 4, 400))
	wh2 := env.newLocation("WH2", env.stock)
	tr, vs := env.postTransfer(fifoDay(5), env.loc, wh2, 8)
	if len(vs) > 0 {
		t.Fatalf("transfer: %v", vs)
	}

	list, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{})
	if err != nil {
		t.Fatal(err)
	}
	// r1: 10 - 4 = 6 (все перенесены на WH2); p: 3 на MAIN и 2 на WH2.
	want := []string{"Other@" + bref(r0.ID) + "/general=3/300 USD", "Goods@" + bref(r1.ID) + "/general=6/600 USD",
		"Goods@" + bref(p.BatchID) + "/purch=5/600 USD"}
	if got := lotKeys(list); !reflect.DeepEqual(got, want) {
		t.Fatalf("lots = %v, want %v", got, want)
	}
	l := list[1]
	if l.ID != env.lotOf(r1.ID) || l.DateTime != fifoDay(2) || l.BatchDateTime != fifoDay(2) || !l.Posted ||
		l.Item.ID != env.item || l.Unit.Code != "pcs" || l.Currency.Denom != 100 || l.Operation.Label == "" {
		t.Errorf("lot = %+v", l)
	}
	if list[2].Operation.IsAuto != ledger.Purch.IsAuto() {
		t.Errorf("purch lot operation = %+v", list[2].Operation)
	}

	for name, tc := range map[string]struct {
		f    ledger.ItemLotFilter
		want []string
	}{
		"item":         {ledger.ItemLotFilter{Items: []ledger.ItemID{other}}, want[:1]},
		"operation":    {ledger.ItemLotFilter{Operations: []ledger.OperationID{ledger.Purch}}, want[2:]},
		"both":         {ledger.ItemLotFilter{Items: []ledger.ItemID{env.item}, Operations: []ledger.OperationID{ledger.General}}, want[1:2]},
		"several":      {ledger.ItemLotFilter{Items: []ledger.ItemID{env.item, other}, Operations: []ledger.OperationID{ledger.General, ledger.Purch}}, want},
		"no match":     {ledger.ItemLotFilter{Operations: []ledger.OperationID{ledger.InventTransfer}}, nil},
		"unknown item": {ledger.ItemLotFilter{Items: []ledger.ItemID{999}}, nil},
	} {
		got, err := env.svc.ListItemLots(env.ctx, tc.f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if keys := lotKeys(got); len(keys) != len(tc.want) || (len(keys) > 0 && !reflect.DeepEqual(keys, tc.want)) {
			t.Errorf("%s: lots = %v, want %v", name, keys, tc.want)
		}
	}

	// Выбор партии в строке операции: партии номенклатуры, сначала новые.
	newest, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{Items: []ledger.ItemID{env.item}, NewestFirst: true})
	if err != nil || !reflect.DeepEqual(lotKeys(newest), []string{want[2], want[1]}) {
		t.Errorf("newest first = %v, %v", lotKeys(newest), err)
	}

	entries, err := env.svc.ListItemLotEntries(env.ctx, env.lotOf(r1.ID))
	if err != nil {
		t.Fatal(err)
	}
	wantEntries := []string{bref(r1.ID) + ":MAIN:STOCK~1:10/1000", bref(exp.ID) + ":MAIN:STOCK~1:-4/-400",
		bref(tr) + ":MAIN:STOCK~1:-6/-600", bref(tr) + ":WH2:STOCK~1:6/600"}
	if got := lotEntryKeys(entries); !reflect.DeepEqual(got, wantEntries) {
		t.Errorf("entries = %v, want %v", got, wantEntries)
	}
	e := entries[0]
	if e.BatchDateTime != fifoDay(2) || e.Operation.ID != ledger.General || e.Currency.ID != "USD" || e.Account.ID != env.stock ||
		e.Location.ID != env.loc {
		t.Errorf("entry = %+v", e)
	}
	if entries[2].Operation.ID != ledger.InventTransfer || !entries[2].Operation.IsAuto {
		t.Errorf("transfer entry operation = %+v", entries[2].Operation)
	}
	if got, err := env.svc.ListItemLotEntries(env.ctx, 999); err != nil || len(got) != 0 {
		t.Errorf("unknown lot: %v, %v", got, err)
	}
}

func TestListItemLotsNoDatabase(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.ListItemLots(env.ctx, ledger.ItemLotFilter{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("list: err = %v", err)
	}
	if _, err := env.svc.ListItemLotEntries(env.ctx, 1); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("entries: err = %v", err)
	}
}
