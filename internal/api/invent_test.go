package api

import (
	"errors"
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

// inventEnv - JSON-RPC сервер сервиса складских журналов с моком оболочки.
type inventEnv struct {
	*testEnv
	invent *InventShellMock
}

func newInventEnv(t *testing.T) *inventEnv {
	t.Helper()
	mock := NewInventShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterInventServiceServer(env.rpc, NewInventService(mock))
	return &inventEnv{testEnv: env, invent: mock}
}

type inventLineJSON struct {
	ID   int64 `json:"id,string"`
	Item struct {
		ID   int64  `json:"id,string"`
		Name string `json:"name"`
		Unit struct {
			Code string `json:"code"`
		} `json:"unit"`
	} `json:"item"`
	Qty         int64          `json:"qty,string"`
	Amount      int64          `json:"amount,string"`
	Account     accountRefJSON `json:"account"`
	Currency    *currencyJSON  `json:"currency"`
	AnalyticSet *struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
	} `json:"analytic_set"`
}

type inventJournalJSON struct {
	ID        int64  `json:"id,string"`
	DateTime  int64  `json:"date_time,string"`
	Note      string `json:"note"`
	Operation struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"operation"`
	AnalyticSet *struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
	} `json:"analytic_set"`
	FromLocation struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
	} `json:"from_location"`
	ToLocation struct {
		ID   int64  `json:"id,string"`
		Code string `json:"code"`
	} `json:"to_location"`
	FromAccount    accountRefJSON   `json:"from_account"`
	FromCurrency   *currencyJSON    `json:"from_currency"`
	ToAccount      accountRefJSON   `json:"to_account"`
	ToCurrency     *currencyJSON    `json:"to_currency"`
	AmountSum      int64            `json:"amount_sum,string"`
	LedgerBatchID  int64            `json:"ledger_batch_id,string"`
	Posted         bool             `json:"posted"`
	Lines          []inventLineJSON `json:"lines"`
	Currency       *currencyJSON    `json:"currency"`
	LinesSum       int64            `json:"lines_sum,string"`
	AmountCurrency *currencyJSON    `json:"amount_currency"`
	// Счета складов и их валюты.
	FromLocationAccount  accountRefJSON `json:"from_location_account"`
	FromLocationCurrency *currencyJSON  `json:"from_location_currency"`
	ToLocationAccount    accountRefJSON `json:"to_location_account"`
	ToLocationCurrency   *currencyJSON  `json:"to_location_currency"`
}

type inventResultJSON struct {
	Journal    *inventJournalJSON `json:"journal"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func decodeInventResult(t *testing.T, resp rpcResponse) inventResultJSON {
	t.Helper()
	var got inventResultJSON
	decodeResult(t, resp, &got)
	return got
}

// storedInvent - сохраненный разнесенный журнал поступления из тестов: 2 шт. на 10.00 USD (валюта журнала и склада),
// парный счет (from_account) в EUR, сумма во второй валюте 9.00 EUR.
func storedInvent() ledger.InventJournal {
	stock := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8, FullCode: "1~30", Name: "Stock"}, Currency: usd}
	return ledger.InventJournal{ID: 7, DateTime: 20260315123045, Note: "delivery", Operation: ledger.InventOperation{ID: "income", Label: "Receipt"},
		AnalyticSet: ledger.AnalyticSetRef{ID: 2, Code: "P~F", Name: "Friend"}, ToLocation: ledger.LocationRef{ID: 3, Code: "MAIN", Name: "Main"},
		ToStock:     stock,
		FromAccount: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4, FullCode: "1~20", Name: "Bank"}, Currency: eur},
		Currency:    usd, AmountSum: 900, LinesSum: 1000, AmountCurrency: eur, BatchID: 5, Posted: true,
		Lines: []ledger.InventLine{{ID: 11, Item: ledger.LineItem{ID: 6, Name: "Goods", Unit: ledger.UnitRef{ID: 1, Code: "pcs", Denom: 1}},
			Qty: 2, Amount: 1000, Account: stock, AnalyticSet: ledger.AnalyticSetRef{ID: 12, Code: "PRJ~1", Name: "Project"}}}}
}

const inventInputJSON = `{"date_time":20260315123045,"note":"delivery","operation_id":"income","analytic_set_id":2,"to_location_id":3,` +
	`"from_account_id":4,"currency_id":"USD","amount_sum":900,"lines":[{"item_id":6,"qty":2,"amount":1000,"analytic_set_id":12},{"item_id":9,"qty":1}]}`

var wantInventInput = ledger.InventInput{DateTime: 20260315123045, Note: "delivery", OperationID: "income", AnalyticSetID: 2,
	ToLocationID: 3, FromAccountID: 4, CurrencyID: "USD", AmountSum: 900,
	Lines: []ledger.InventLineInput{{ItemID: 6, Qty: 2, Amount: 1000, AnalyticSetID: 12}, {ItemID: 9, Qty: 1}}}

func TestListInventOperationsAndJournals(t *testing.T) {
	env := newInventEnv(t)
	env.invent.ListInventOperationsMock.Return([]ledger.InventOperation{{ID: "income", Label: "Receipt"}}, nil)
	var ops struct {
		Operations []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"operations"`
	}
	decodeResult(t, env.call(ledgerpb.InventServiceListInventOperationsMethod, `{}`), &ops)
	if len(ops.Operations) != 1 || ops.Operations[0].ID != "income" || ops.Operations[0].Label != "Receipt" {
		t.Errorf("operations = %+v", ops)
	}

	draft := storedInvent()
	draft.ID, draft.AnalyticSet, draft.BatchID, draft.Posted, draft.Lines = 8, ledger.AnalyticSetRef{}, 0, false, nil
	draft.FromAccount, draft.AmountCurrency, draft.Currency = ledger.InventAccount{}, ledger.Currency{}, ledger.Currency{}
	env.invent.ListInventJournalsMock.Expect(minimock.AnyContext, ledger.InventFilter{DateFrom: 20260101000000, DateTo: 20261231235959,
		Operation: "income", Posted: ledger.PostedYes, Number: "12"}).Return([]ledger.InventJournal{storedInvent(), draft}, nil)
	var list struct {
		Journals []inventJournalJSON `json:"journals"`
	}
	decodeResult(t, env.call(ledgerpb.InventServiceListInventJournalsMethod,
		`{"date_from":20260101000000,"date_to":20261231235959,"operation_id":"income","posted":"POSTED_FILTER_YES","number":"12"}`), &list)
	if len(list.Journals) != 2 {
		t.Fatalf("list = %+v", list)
	}
	j := list.Journals[0]
	if j.ID != 7 || j.DateTime != 20260315123045 || j.Note != "delivery" || j.Operation.ID != "income" || j.Operation.Label != "Receipt" ||
		j.AnalyticSet == nil || j.AnalyticSet.ID != 2 || j.AnalyticSet.Code != "P~F" || j.ToLocation.ID != 3 || j.ToLocation.Code != "MAIN" ||
		j.FromLocation.ID != 0 || j.ToAccount.ID != 0 || j.ToCurrency != nil ||
		j.FromAccount != (accountRefJSON{4, "1~20", "Bank"}) || j.FromCurrency == nil || j.FromCurrency.ID != "EUR" || j.AmountSum != 900 ||
		j.LedgerBatchID != 5 || !j.Posted || len(j.Lines) != 1 || j.Currency == nil || j.Currency.ID != "USD" || j.LinesSum != 1000 ||
		j.AmountCurrency == nil || j.AmountCurrency.ID != "EUR" {
		t.Errorf("journal = %+v", j)
	}
	if j.ToLocationAccount != (accountRefJSON{8, "1~30", "Stock"}) || j.ToLocationCurrency == nil ||
		j.ToLocationCurrency.ID != "USD" || j.FromLocationAccount.ID != 0 || j.FromLocationCurrency != nil {
		t.Errorf("location accounts = %+v / %+v, %+v / %+v", j.FromLocationAccount, j.FromLocationCurrency,
			j.ToLocationAccount, j.ToLocationCurrency)
	}
	l := j.Lines[0]
	if l.ID != 11 || l.Item.ID != 6 || l.Item.Name != "Goods" || l.Item.Unit.Code != "pcs" || l.Qty != 2 || l.Amount != 1000 ||
		l.Account != (accountRefJSON{8, "1~30", "Stock"}) || l.Currency == nil || l.Currency.ID != "USD" || l.Currency.Denom != 100 ||
		l.AnalyticSet == nil || l.AnalyticSet.ID != 12 || l.AnalyticSet.Code != "PRJ~1" {
		t.Errorf("line = %+v", l)
	}
	d := list.Journals[1]
	if d.Posted || d.LedgerBatchID != 0 || d.AnalyticSet != nil || d.FromAccount.ID != 0 || d.FromCurrency != nil || len(d.Lines) != 0 ||
		d.Currency != nil || d.AmountCurrency != nil {
		t.Errorf("draft = %+v", d)
	}
}

func TestCreateAndUpdateInventJournalConvertRequest(t *testing.T) {
	env := newInventEnv(t)
	env.invent.CreateInventJournalMock.Expect(minimock.AnyContext, wantInventInput).Return(storedInvent(), nil, nil)
	got := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, inventInputJSON))
	if got.Journal == nil || got.Journal.ID != 7 || len(got.Violations) != 0 {
		t.Errorf("create = %+v", got)
	}
	env.invent.UpdateInventJournalMock.Expect(minimock.AnyContext, 7, wantInventInput).Return(storedInvent(), nil, nil)
	got = decodeInventResult(t, env.call(ledgerpb.InventServiceUpdateInventJournalMethod, `{"id":7,"journal":`+inventInputJSON+`}`))
	if got.Journal == nil || got.Journal.ID != 7 {
		t.Errorf("update = %+v", got)
	}
	// Пустой запрос доходит до проверок слоя БД; изменение без журнала - ошибка параметров.
	env.invent.CreateInventJournalMock.Expect(minimock.AnyContext, ledger.InventInput{Lines: []ledger.InventLineInput{}}).
		Return(ledger.InventJournal{}, nil, nil)
	if resp := env.call(ledgerpb.InventServiceCreateInventJournalMethod, `{}`); resp.Error != nil {
		t.Errorf("empty request: %+v", resp.Error)
	}
	if resp := env.call(ledgerpb.InventServiceUpdateInventJournalMethod, `{"id":7}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("update without journal: error = %+v", resp.Error)
	}
}

func TestInventViolationsAreReturnedInResult(t *testing.T) {
	env := newInventEnv(t)
	post := ledger.InventAccountsSame("from_account_id", 4)
	post.Params = map[string]string{"id": "4", ledger.ParamInventField: "from_account_id"}
	env.invent.CreateInventJournalMock.Return(ledger.InventJournal{}, []ledger.Violation{ledger.InventLocationRequired("to_location_id"),
		ledger.InventItemService(1, 9)}, nil)
	env.invent.PostInventJournalMock.Expect(minimock.AnyContext, 7).Return(ledger.InventJournal{}, []ledger.Violation{post}, nil)
	env.invent.UnpostInventJournalMock.Expect(minimock.AnyContext, 7).Return(ledger.InventJournal{}, []ledger.Violation{ledger.InventNotPosted(7)}, nil)
	got := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, inventInputJSON))
	if got.Journal != nil || len(got.Violations) != 2 || got.Violations[0].Field != "to_location_id" ||
		got.Violations[0].Key != "error.invent_location_required" || got.Violations[1].Field != "lines[1].item_id" ||
		got.Violations[1].Key != "error.invent_item_service" || got.Violations[1].Params["id"] != "9" {
		t.Errorf("create violations = %+v", got)
	}
	got = decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":7}`))
	if got.Journal != nil || len(got.Violations) != 1 || got.Violations[0].Key != "error.invent_accounts_same" ||
		got.Violations[0].Params["invent_field"] != "from_account_id" {
		t.Errorf("post violations = %+v", got)
	}
	got = decodeInventResult(t, env.call(ledgerpb.InventServiceUnpostInventJournalMethod, `{"id":7}`))
	if got.Journal != nil || len(got.Violations) != 1 || got.Violations[0].Field != "id" || got.Violations[0].Key != "error.invent_not_posted" {
		t.Errorf("unpost violations = %+v", got)
	}
}

func TestPostUnpostDeleteInventJournal(t *testing.T) {
	env := newInventEnv(t)
	posted := storedInvent()
	env.invent.PostInventJournalMock.Expect(minimock.AnyContext, 7).Return(posted, nil, nil)
	got := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":7}`))
	if got.Journal == nil || !got.Journal.Posted || got.Journal.LedgerBatchID != 5 || len(got.Violations) != 0 {
		t.Errorf("post = %+v", got)
	}
	posted.Posted, posted.BatchID = false, 0
	env.invent.UnpostInventJournalMock.Expect(minimock.AnyContext, 7).Return(posted, nil, nil)
	got = decodeInventResult(t, env.call(ledgerpb.InventServiceUnpostInventJournalMethod, `{"id":7}`))
	if got.Journal == nil || got.Journal.Posted || got.Journal.LedgerBatchID != 0 {
		t.Errorf("unpost = %+v", got)
	}
	env.invent.DeleteInventJournalMock.Expect(minimock.AnyContext, 7).Return(nil, nil)
	resp := env.call(ledgerpb.InventServiceDeleteInventJournalMethod, `{"id":7}`)
	if resp.Error != nil || strings.Contains(string(resp.Result), "key") {
		t.Errorf("delete: %s, %+v", resp.Result, resp.Error)
	}
	env.invent.DeleteInventJournalMock.Expect(minimock.AnyContext, 8).Return([]ledger.Violation{ledger.InventPosted(8)}, nil)
	resp = env.call(ledgerpb.InventServiceDeleteInventJournalMethod, `{"id":8}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), "error.invent_posted") {
		t.Errorf("delete posted: %s, %+v", resp.Result, resp.Error)
	}
}

func TestInventErrors(t *testing.T) {
	env := newInventEnv(t)
	env.invent.ListInventOperationsMock.Return(nil, database.ErrNoDatabase)
	env.invent.ListInventJournalsMock.Return(nil, database.ErrNoDatabase)
	env.invent.CreateInventJournalMock.Return(ledger.InventJournal{}, nil, database.ErrNoDatabase)
	env.invent.UpdateInventJournalMock.Return(ledger.InventJournal{}, nil, database.ErrInventJournalNotFound)
	env.invent.DeleteInventJournalMock.Return(nil, errors.New("inventory journal not found: id 5"))
	env.invent.PostInventJournalMock.Return(ledger.InventJournal{}, nil, database.ErrInventJournalNotFound)
	env.invent.UnpostInventJournalMock.Return(ledger.InventJournal{}, nil, database.ErrNoDatabase)
	for method, want := range map[string]string{
		ledgerpb.InventServiceListInventOperationsMethod: "no database is open",
		ledgerpb.InventServiceListInventJournalsMethod:   "no database is open",
		ledgerpb.InventServiceCreateInventJournalMethod:  "no database is open",
		ledgerpb.InventServiceUpdateInventJournalMethod:  "inventory journal not found",
		ledgerpb.InventServiceDeleteInventJournalMethod:  "not found",
		ledgerpb.InventServicePostInventJournalMethod:    "inventory journal not found",
		ledgerpb.InventServiceUnpostInventJournalMethod:  "no database is open",
	} {
		resp := env.call(method, `{"id":5,"journal":{}}`)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, want) {
			t.Errorf("%s: error = %+v, want %q", method, resp.Error, want)
		}
	}
}

// Журнал через настоящие оболочку и БД (с тестовыми данными: склад MAIN привязан к счету товаров, WAREHOUSE_2 - к
// счету материалов, оба в USD): создание с валютой склада, разноска (автоматическая операция в
// списке операций главной книги), запрет обычного API, отмена разноски; списание и перемещение.
func TestInventWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterBatchServiceServer(env.rpc, NewBatchService(sh))
	ledgerpb.RegisterAccountServiceServer(env.rpc, NewAccountService(sh))
	ledgerpb.RegisterLocationServiceServer(env.rpc, NewLocationService(sh))
	ledgerpb.RegisterUnitServiceServer(env.rpc, NewUnitService(sh))
	ledgerpb.RegisterItemGroupServiceServer(env.rpc, NewItemGroupService(sh))
	ledgerpb.RegisterItemServiceServer(env.rpc, NewItemService(sh))
	ledgerpb.RegisterAnalyticServiceServer(env.rpc, NewAnalyticService(sh))
	ledgerpb.RegisterInventServiceServer(env.rpc, NewInventService(sh))

	if resp := env.call(ledgerpb.InventServiceListInventJournalsMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("without database: error = %+v", resp.Error)
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	reopenTestDataPeriod(t, db)
	var ops struct {
		Operations []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"operations"`
	}
	decodeResult(t, env.call(ledgerpb.InventServiceListInventOperationsMethod, `{}`), &ops)
	if len(ops.Operations) != 4 || ops.Operations[0].ID != "income" || ops.Operations[0].Label == "" ||
		ops.Operations[1].ID != "transfer" || ops.Operations[2].ID != "correction" || ops.Operations[3].ID != "writeoff" {
		t.Fatalf("operations = %+v", ops)
	}
	// Склады со счетами, обычный счет USD для парного счета, единица измерения.
	var locs struct {
		Locations []struct {
			ID      int64          `json:"id,string"`
			Code    string         `json:"code"`
			Account accountRefJSON `json:"account"`
		} `json:"locations"`
	}
	decodeResult(t, env.call(ledgerpb.LocationServiceListLocationsMethod, `{}`), &locs)
	var loc, loc2 string
	var stockID, stock2ID int64
	for _, l := range locs.Locations {
		switch l.Code {
		case "MAIN":
			loc, stockID = itoa64(l.ID), l.Account.ID
		case "WAREHOUSE_2":
			loc2, stock2ID = itoa64(l.ID), l.Account.ID
		}
	}
	if stockID == 0 || stock2ID == 0 {
		t.Fatalf("locations = %+v", locs)
	}
	stock := itoa64(stockID)
	var accs struct {
		Accounts []struct {
			ID          int64        `json:"id,string"`
			Currency    currencyJSON `json:"currency"`
			IsVirtual   bool         `json:"is_virtual"`
			IsTrading   bool         `json:"is_trading"`
			HasChildren bool         `json:"has_children"`
		} `json:"accounts"`
	}
	decodeResult(t, env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`), &accs)
	var headerID int64
	for _, a := range accs.Accounts {
		if !a.IsVirtual && !a.IsTrading && !a.HasChildren && a.Currency.ID == "USD" && a.ID != stockID && a.ID != stock2ID {
			headerID = a.ID
			break
		}
	}
	if headerID == 0 {
		t.Fatalf("no accounts: %+v", accs.Accounts)
	}
	header := itoa64(headerID)
	var units struct {
		Units []struct {
			ID int64 `json:"id,string"`
		} `json:"units"`
	}
	decodeResult(t, env.call(ledgerpb.UnitServiceListUnitsMethod, `{}`), &units)
	if len(units.Units) == 0 {
		t.Fatalf("no unit: %+v", units)
	}
	// Группа, номенклатура, набор аналитик тестовых данных.
	var group struct {
		Group struct {
			ID int64 `json:"id,string"`
		} `json:"item_group"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceCreateItemGroupMethod, `{"code":"GG","name":"Goods"}`), &group)
	var item struct {
		Item struct {
			ID int64 `json:"id,string"`
		} `json:"item"`
	}
	decodeResult(t, env.call(ledgerpb.ItemServiceCreateItemMethod,
		`{"item_group_id":`+itoa64(group.Group.ID)+`,"name":"Widget","item_type_id":"item","unit_id":`+itoa64(units.Units[0].ID)+`}`), &item)
	var sets struct {
		Sets []struct {
			ID int64 `json:"id,string"`
		} `json:"sets"`
	}
	decodeResult(t, env.call(ledgerpb.AnalyticServiceListAnalyticSetsMethod, `{}`), &sets)
	if group.Group.ID == 0 || item.Item.ID == 0 || len(sets.Sets) == 0 {
		t.Fatalf("setup failed: %+v %+v %+v", group, item, sets)
	}
	itemID, cpID := itoa64(item.Item.ID), itoa64(sets.Sets[0].ID)

	// Создание с явным парным счетом (по умолчанию он не подставляется); валюта журнала - валюта склада, счет строки -
	// счет склада.
	body := `{"date_time":20260315123045,"note":"delivery","analytic_set_id":` + cpID + `,"to_location_id":` + loc +
		`,"from_account_id":` + header + `,"lines":[{"item_id":` + itemID + `,"qty":3,"amount":1200}]}`
	created := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, body))
	if created.Journal == nil || created.Journal.Posted || created.Journal.Operation.ID != "income" || created.Journal.AmountSum != 1200 ||
		created.Journal.LinesSum != 1200 || created.Journal.Currency == nil || created.Journal.Currency.ID != "USD" ||
		created.Journal.AmountCurrency != nil || created.Journal.FromAccount.ID != headerID || created.Journal.FromCurrency == nil ||
		len(created.Journal.Lines) != 1 || created.Journal.Lines[0].Account.ID != stockID {
		t.Fatalf("created = %+v", created)
	}
	bad := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, `{}`))
	if bad.Journal != nil || len(bad.Violations) == 0 {
		t.Errorf("bad = %+v", bad)
	}
	id := itoa64(created.Journal.ID)
	posted := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":`+id+`}`))
	if posted.Journal == nil || !posted.Journal.Posted || posted.Journal.LedgerBatchID == 0 {
		t.Fatalf("posted = %+v", posted)
	}
	type batchList struct {
		Batches []struct {
			batchJSON
			IsAuto bool `json:"is_auto"`
		} `json:"batches"`
	}
	// findBatch ищет операцию в списке операций по счету account.
	findBatch := func(account string, batchID int64) (found bool, auto, posted bool, op string, lines int, notes string) {
		var list batchList
		decodeResult(t, env.call(ledgerpb.BatchServiceListBatchesMethod, `{"account_id":`+account+`}`), &list)
		for _, b := range list.Batches {
			if b.ID == batchID {
				return true, b.IsAuto, b.Posted, b.Operation.ID, len(b.Lines), b.Notes
			}
		}
		return false, false, false, "", 0, ""
	}
	if found, auto, ok, op, n, notes := findBatch(stock, posted.Journal.LedgerBatchID); !found || !auto || !ok || op != "invent_income" ||
		n != 2 || notes != "№"+id+" delivery" {
		t.Errorf("income batch: found %v, auto %v, posted %v, %s, %d lines, %q", found, auto, ok, op, n, notes)
	}
	// Обычное API не меняет и не удаляет операцию; журнал разнесен - менять и удалять нельзя.
	batchID := itoa64(posted.Journal.LedgerBatchID)
	res := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"id":`+batchID+`,"notes":"x"}`))
	if res.Batch != nil || len(res.Violations) != 1 || res.Violations[0].Key != "error.batch_auto_readonly" {
		t.Errorf("save auto batch: %+v", res)
	}
	upd := decodeInventResult(t, env.call(ledgerpb.InventServiceUpdateInventJournalMethod, `{"id":`+id+`,"journal":`+body+`}`))
	if upd.Journal != nil || len(upd.Violations) != 1 || upd.Violations[0].Key != "error.invent_posted" {
		t.Errorf("update posted = %+v", upd)
	}
	if del := env.call(ledgerpb.InventServiceDeleteInventJournalMethod, `{"id":`+id+`}`); del.Error != nil ||
		!strings.Contains(string(del.Result), "error.invent_posted") {
		t.Errorf("delete posted: %s, %+v", del.Result, del.Error)
	}
	unposted := decodeInventResult(t, env.call(ledgerpb.InventServiceUnpostInventJournalMethod, `{"id":`+id+`}`))
	if unposted.Journal == nil || unposted.Journal.Posted || unposted.Journal.LedgerBatchID != 0 {
		t.Fatalf("unposted = %+v", unposted)
	}
	if del := env.call(ledgerpb.InventServiceDeleteInventJournalMethod, `{"id":`+id+`}`); del.Error != nil ||
		strings.Contains(string(del.Result), "key") {
		t.Errorf("delete: %s, %+v", del.Result, del.Error)
	}
	if resp := env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":`+id+`}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "not found") {
		t.Errorf("post deleted: %+v", resp.Error)
	}

	// Списание: набор аналитик, оприходованный товар, разноска и отмена.
	buyerID := cpID
	income := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, body))
	if income.Journal == nil {
		t.Fatalf("income = %+v", income)
	}
	if r := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":`+itoa64(income.Journal.ID)+`}`)); r.Journal == nil {
		t.Fatalf("post income = %+v", r)
	}
	woBody := `{"date_time":20260316123045,"note":"sold","operation_id":"writeoff","analytic_set_id":` + buyerID + `,"from_location_id":` + loc +
		`,"to_account_id":` + header + `,"currency_id":"EUR","lines":[{"item_id":` + itemID + `,"qty":1,"amount":400},{"item_id":` + itemID + `,"qty":1,"amount":0}]}`
	wo := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, woBody))
	if wo.Journal == nil || wo.Journal.Operation.ID != "writeoff" || wo.Journal.AmountSum != 400 || wo.Journal.ToAccount.ID != headerID ||
		wo.Journal.Currency == nil || wo.Journal.Currency.ID != "USD" || len(wo.Journal.Lines) != 2 ||
		wo.Journal.Lines[0].Account.ID != stockID || wo.Journal.Lines[1].Amount != 0 {
		t.Fatalf("writeoff created = %+v", wo)
	}
	woID := itoa64(wo.Journal.ID)
	var byOps struct {
		Journals []inventJournalJSON `json:"journals"`
	}
	decodeResult(t, env.call(ledgerpb.InventServiceListInventJournalsMethod, `{"operation_ids":["writeoff"]}`), &byOps)
	if !hasJournal(byOps.Journals, wo.Journal.ID) || hasJournal(byOps.Journals, income.Journal.ID) {
		t.Errorf("filtered journals = %+v", byOps.Journals)
	}
	woPosted := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":`+woID+`}`))
	if woPosted.Journal == nil || !woPosted.Journal.Posted {
		t.Fatalf("writeoff posted = %+v", woPosted)
	}
	if found, auto, ok, op, n, _ := findBatch(stock, woPosted.Journal.LedgerBatchID); !found || !auto || !ok || op != "invent_writeoff" || n != 3 {
		t.Errorf("writeoff batch: found %v, auto %v, posted %v, %s, %d lines", found, auto, ok, op, n)
	}
	// Остатка на второе списание не хватает: нарушение, журнал остается неразнесенным.
	big := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod,
		strings.Replace(woBody, `"qty":1,"amount":400`, `"qty":9,"amount":400`, 1)))
	if big.Journal == nil {
		t.Fatalf("big = %+v", big)
	}
	short := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":`+itoa64(big.Journal.ID)+`}`))
	if short.Journal != nil || len(short.Violations) != 1 || short.Violations[0].Key != "error.stock_insufficient" {
		t.Errorf("short stock = %+v", short)
	}
	if r := decodeInventResult(t, env.call(ledgerpb.InventServiceUnpostInventJournalMethod, `{"id":`+woID+`}`)); r.Journal == nil || r.Journal.Posted {
		t.Errorf("unpost writeoff = %+v", r)
	}

	// Перемещение на второй склад: набора аналитик и парных счетов нет, счета - счета складов.
	trBody := `{"date_time":20260317123045,"note":"move","operation_id":"transfer","from_location_id":` + loc +
		`,"to_location_id":` + loc2 + `,"lines":[{"item_id":` + itemID + `,"qty":2,"amount":800}]}`
	tr := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod, trBody))
	if tr.Journal == nil || tr.Journal.Operation.ID != "transfer" || tr.Journal.AmountSum != 800 || tr.Journal.AnalyticSet != nil ||
		tr.Journal.FromAccount.ID != 0 || tr.Journal.ToAccount.ID != 0 || tr.Journal.AmountCurrency != nil ||
		len(tr.Journal.Lines) != 1 || tr.Journal.Lines[0].Account.ID != stockID {
		t.Fatalf("transfer created = %+v", tr)
	}
	withCp := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod,
		strings.Replace(trBody, `"note":"move"`, `"note":"move","analytic_set_id":`+cpID+`,"to_account_id":`+header, 1)))
	if withCp.Journal != nil || len(withCp.Violations) != 2 || withCp.Violations[0].Field != "analytic_set_id" ||
		withCp.Violations[0].Key != "error.invent_field_unused" || withCp.Violations[1].Field != "to_account_id" {
		t.Errorf("transfer with an analytic set = %+v", withCp)
	}
	trPosted := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":`+itoa64(tr.Journal.ID)+`}`))
	if trPosted.Journal == nil || !trPosted.Journal.Posted || trPosted.Journal.LedgerBatchID == 0 {
		t.Fatalf("transfer posted = %+v", trPosted)
	}
	if found, auto, ok, op, n, notes := findBatch(itoa64(stock2ID), trPosted.Journal.LedgerBatchID); !found || !auto || !ok ||
		op != "invent_transfer" || n != 2 || notes != "№"+itoa64(tr.Journal.ID)+" move" {
		t.Errorf("transfer batch: found %v, auto %v, posted %v, %s, %d lines, %q", found, auto, ok, op, n, notes)
	}
	if r := decodeInventResult(t, env.call(ledgerpb.InventServiceUnpostInventJournalMethod, `{"id":`+itoa64(tr.Journal.ID)+`}`)); r.Journal == nil || r.Journal.Posted {
		t.Errorf("unpost transfer = %+v", r)
	}
}

// Фильтр журналов передает типы операций: operation_ids вместе с operation_id.
func TestListInventJournalsOperationIDsFilter(t *testing.T) {
	env := newInventEnv(t)
	env.invent.ListInventJournalsMock.Expect(minimock.AnyContext, ledger.InventFilter{Operation: "income",
		Operations: []ledger.InventOperationID{"writeoff", "income"}, Posted: ledger.PostedNo}).Return(nil, nil)
	var list struct {
		Journals []inventJournalJSON `json:"journals"`
	}
	decodeResult(t, env.call(ledgerpb.InventServiceListInventJournalsMethod,
		`{"operation_id":"income","operation_ids":["writeoff","income"],"posted":"POSTED_FILTER_NO"}`), &list)
	if len(list.Journals) != 0 {
		t.Errorf("list = %+v", list)
	}
}

// Перемещение: запрос переводится в доменный тип с обоими местами хранения, без набора аналитик; сумма во второй валюте и
// ее валюта отдаются в ответе.
func TestCreateInventJournalTransferRequest(t *testing.T) {
	env := newInventEnv(t)
	want := ledger.InventInput{DateTime: 20260315123045, Note: "move", OperationID: "transfer", FromLocationID: 3, ToLocationID: 5,
		AmountSum: 900, Lines: []ledger.InventLineInput{{ItemID: 6, Qty: 2, Amount: 1000}}}
	src := ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4}, Currency: usd}
	env.invent.CreateInventJournalMock.Expect(minimock.AnyContext, want).Return(ledger.InventJournal{
		ID: 1, Operation: ledger.InventOperation{ID: "transfer", Label: "Transfer"}, FromLocation: ledger.LocationRef{ID: 3},
		ToLocation: ledger.LocationRef{ID: 5}, FromStock: src, ToStock: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8}, Currency: eur},
		Currency: usd, AmountSum: 900, LinesSum: 1000, AmountCurrency: eur,
		Lines: []ledger.InventLine{{ID: 1, Qty: 2, Amount: 1000, Account: src}}}, nil, nil)
	got := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod,
		`{"date_time":20260315123045,"note":"move","operation_id":"transfer","from_location_id":3,"to_location_id":5,`+
			`"amount_sum":900,"lines":[{"item_id":6,"qty":2,"amount":1000}]}`))
	if got.Journal == nil || got.Journal.Operation.ID != "transfer" || got.Journal.AnalyticSet != nil || got.Journal.FromLocation.ID != 3 ||
		got.Journal.ToLocation.ID != 5 || got.Journal.FromAccount.ID != 0 || got.Journal.ToAccount.ID != 0 || got.Journal.AmountSum != 900 ||
		got.Journal.AmountCurrency == nil || got.Journal.AmountCurrency.ID != "EUR" || got.Journal.LinesSum != 1000 ||
		got.Journal.Lines[0].Account.ID != 4 {
		t.Errorf("result = %+v", got)
	}
}

// Корректировка: значения строк и amount_sum передаются со знаком как есть, склад - from_location_id, парные счета -
// from_account_id (излишки) и to_account_id (недостачи); журнал отдается со знаками.
func TestCreateInventJournalCorrectionRequest(t *testing.T) {
	env := newInventEnv(t)
	want := ledger.InventInput{DateTime: 20260315123045, Note: "fix", OperationID: "correction", AnalyticSetID: 2, FromLocationID: 3,
		ToLocationID: 3, FromAccountID: 4, ToAccountID: 5, AmountSum: -90,
		Lines: []ledger.InventLineInput{{ItemID: 6, Qty: -2, Amount: -100}, {ItemID: 7, Qty: 0, Amount: 0}, {ItemID: 9, Qty: 3}}}
	env.invent.CreateInventJournalMock.Expect(minimock.AnyContext, want).Return(ledger.InventJournal{
		ID: 1, Operation: ledger.InventOperation{ID: "correction", Label: "Correction"}, AnalyticSet: ledger.AnalyticSetRef{ID: 2},
		FromLocation: ledger.LocationRef{ID: 3}, ToLocation: ledger.LocationRef{ID: 3},
		FromAccount: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 4}, Currency: eur},
		ToAccount:   ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 5}, Currency: eur}, AmountSum: -90,
		Lines: []ledger.InventLine{{ID: 1, Qty: -2, Amount: -100, Account: ledger.InventAccount{AccountRef: ledger.AccountRef{ID: 8}, Currency: usd}}}}, nil, nil)
	got := decodeInventResult(t, env.call(ledgerpb.InventServiceCreateInventJournalMethod,
		`{"date_time":20260315123045,"note":"fix","operation_id":"correction","analytic_set_id":2,"from_location_id":3,"to_location_id":3,`+
			`"from_account_id":4,"to_account_id":5,"amount_sum":-90,"lines":[{"item_id":6,"qty":-2,"amount":-100},`+
			`{"item_id":7,"qty":0,"amount":0},{"item_id":9,"qty":3}]}`))
	if got.Journal == nil || got.Journal.Operation.ID != "correction" || got.Journal.AmountSum != -90 || got.Journal.FromLocation.ID != 3 ||
		got.Journal.ToLocation.ID != 3 || got.Journal.FromAccount.ID != 4 || got.Journal.ToAccount.ID != 5 || got.Journal.ToCurrency == nil ||
		len(got.Journal.Lines) != 1 || got.Journal.Lines[0].Qty != -2 || got.Journal.Lines[0].Amount != -100 {
		t.Errorf("result = %+v", got)
	}
}

// Нарушения корректировки возвращаются в ответе с полем, ключом и параметрами.
func TestCorrectionViolationsAreReturnedInResult(t *testing.T) {
	env := newInventEnv(t)
	env.invent.PostInventJournalMock.Expect(minimock.AnyContext, 7).Return(ledger.InventJournal{}, []ledger.Violation{
		ledger.InventPairAccountRequired("to_account_id"), ledger.InventLineSignMismatch(1), ledger.InventLocationMismatch("to_location_id"),
		ledger.InventPairCurrencyMismatch("from_account_id", []ledger.CurrencyID{"EUR", "USD"}), ledger.InventAmountSumSign()}, nil)
	got := decodeInventResult(t, env.call(ledgerpb.InventServicePostInventJournalMethod, `{"id":7}`))
	if got.Journal != nil || len(got.Violations) != 5 {
		t.Fatalf("result = %+v", got)
	}
	for i, w := range [][2]string{{"to_account_id", "error.invent_header_account_required"}, {"lines[1].amount", "error.invent_line_sign_mismatch"},
		{"to_location_id", "error.invent_location_mismatch"}, {"from_account_id", "error.invent_pair_currency_mismatch"},
		{"amount_sum", "error.invent_amount_sum_sign"}} {
		if got.Violations[i].Field != w[0] || got.Violations[i].Key != w[1] {
			t.Errorf("violation %d = %+v, want %v", i, got.Violations[i], w)
		}
	}
	if got.Violations[3].Params["currencies"] != "EUR, USD" {
		t.Errorf("params = %v", got.Violations[3].Params)
	}
}

// hasJournal сообщает, что список содержит журнал с заданным id.
func hasJournal(list []inventJournalJSON, id int64) bool {
	for _, j := range list {
		if j.ID == id {
			return true
		}
	}
	return false
}
