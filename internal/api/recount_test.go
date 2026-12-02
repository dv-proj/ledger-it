package api

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// recountEnv - JSON-RPC сервер сервиса пересчета остатков с моком оболочки.
type recountEnv struct {
	*testEnv
	rc *RecountShellMock
}

func newRecountEnv(t *testing.T) *recountEnv {
	t.Helper()
	mock := NewRecountShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterRecountServiceServer(env.rpc, NewRecountService(mock))
	return &recountEnv{testEnv: env, rc: mock}
}

func (e *recountEnv) result(method, params string, dst any) {
	e.t.Helper()
	resp := e.call(method, params)
	if resp.Error != nil {
		e.t.Fatalf("%s: error = %+v", method, resp.Error)
	}
	if err := json.Unmarshal(resp.Result, dst); err != nil {
		e.t.Fatalf("%s: %v in %s", method, err, resp.Result)
	}
}

type balanceDiffJSON struct {
	AccountID int64  `json:"account_id,string"`
	FullCode  string `json:"full_code"`
	Was       int64  `json:"was,string"`
	Became    int64  `json:"became,string"`
}

type stockDiffJSON struct {
	ItemID       int64 `json:"item_id,string"`
	LocationID   int64 `json:"location_id,string"`
	LotID        int64 `json:"lot_id,string"`
	WasQty       int64 `json:"was_qty,string"`
	WasAmount    int64 `json:"was_amount,string"`
	BecameQty    int64 `json:"became_qty,string"`
	BecameAmount int64 `json:"became_amount,string"`
}

// Флаг fix выбирает режим: нет флага - проверка, fix = true - исправление; расхождения и число проверенных
// возвращаются как есть.
func TestRecountAccountBalances(t *testing.T) {
	env := newRecountEnv(t)
	diffs := []ledger.BalanceDiff{{Account: 7, FullCode: "1~2", Was: 100, Became: 150}}
	env.rc.RecountAccountBalancesMock.When(minimock.AnyContext, ledger.RecountCheck).
		Then(ledger.BalanceRecount{Checked: 12, Diffs: diffs}, nil)
	env.rc.RecountAccountBalancesMock.When(minimock.AnyContext, ledger.RecountFix).
		Then(ledger.BalanceRecount{Checked: 12}, nil)
	var got struct {
		Checked int64             `json:"checked,string"`
		Diffs   []balanceDiffJSON `json:"diffs"`
	}
	env.result(ledgerpb.RecountServiceRecountAccountBalancesMethod, `{}`, &got)
	want := []balanceDiffJSON{{AccountID: 7, FullCode: "1~2", Was: 100, Became: 150}}
	if got.Checked != 12 || !reflect.DeepEqual(got.Diffs, want) {
		t.Errorf("check = %+v", got)
	}
	got.Diffs = nil
	env.result(ledgerpb.RecountServiceRecountAccountBalancesMethod, `{"fix":true}`, &got)
	if got.Checked != 12 || len(got.Diffs) != 0 {
		t.Errorf("fix = %+v", got)
	}
}

func TestRecountItemStocks(t *testing.T) {
	env := newRecountEnv(t)
	diffs := []ledger.StockDiff{{StockKey: ledger.StockKey{Item: 3, Location: 4}, Lot: 5, WasQty: 10, WasAmount: 1000,
		BecameQty: 8, BecameAmount: 800}}
	env.rc.RecountItemStocksMock.When(minimock.AnyContext, ledger.RecountCheck).
		Then(ledger.StockRecount{Checked: 9, Diffs: diffs}, nil)
	env.rc.RecountItemStocksMock.When(minimock.AnyContext, ledger.RecountFix).
		Then(ledger.StockRecount{Checked: 9, Diffs: diffs}, nil)
	var got struct {
		Checked int64           `json:"checked,string"`
		Diffs   []stockDiffJSON `json:"diffs"`
	}
	want := []stockDiffJSON{{ItemID: 3, LocationID: 4, LotID: 5, WasQty: 10, WasAmount: 1000, BecameQty: 8, BecameAmount: 800}}
	for _, params := range []string{`{}`, `{"fix":true}`} {
		got.Diffs = nil
		env.result(ledgerpb.RecountServiceRecountItemStocksMethod, params, &got)
		if got.Checked != 9 || !reflect.DeepEqual(got.Diffs, want) {
			t.Errorf("%s: got %+v", params, got)
		}
	}
}

func TestRecountShellError(t *testing.T) {
	env := newRecountEnv(t)
	env.rc.RecountAccountBalancesMock.Expect(minimock.AnyContext, ledger.RecountCheck).
		Return(ledger.BalanceRecount{}, errors.New("no database is open"))
	env.rc.RecountItemStocksMock.Expect(minimock.AnyContext, ledger.RecountFix).
		Return(ledger.StockRecount{}, errors.New("no database is open"))
	for method, params := range map[string]string{ledgerpb.RecountServiceRecountAccountBalancesMethod: `{}`,
		ledgerpb.RecountServiceRecountItemStocksMethod: `{"fix":true}`} {
		if resp := env.call(method, params); resp.Error == nil || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}
