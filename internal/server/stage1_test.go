package server_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// env — сервер на временной БД и сгенерированные клиенты.
type env struct {
	t    *testing.T
	ctx  context.Context
	sys  *ledgerv1.SystemServiceClient
	set  *ledgerv1.SettingsServiceClient
	dict *ledgerv1.DictionaryServiceClient
	acc  *ledgerv1.AccountServiceClient
	txn  *ledgerv1.TransactionServiceClient
	op   *ledgerv1.OperationServiceClient
	pr   *ledgerv1.PriceServiceClient
	rep  *ledgerv1.ReportServiceClient
	per  *ledgerv1.PeriodServiceClient
	db   *sql.DB // БД в памяти (для прямой правки данных в тестах целостности)
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := sqlite.OpenMemory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return envAt(t, db)
}

// newDemoEnv — сервер на копии тестовой БД (internal/testdb, данные EN_us; «сегодня» — testdb.Today).
func newDemoEnv(t *testing.T) *env {
	t.Helper()
	return envAt(t, testdb.DB(t, testdb.EN))
}

func envAt(t *testing.T, db *sql.DB) *env {
	t.Helper()
	h, closer, err := server.New(server.Config{DB: db, Version: "test",
		Clock: shared.FixedClock(20261027143005), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	c := jsonrpc.NewClient(ts.URL+"/rpc", ts.Client())
	return &env{t, context.Background(), ledgerv1.NewSystemServiceClient(c), ledgerv1.NewSettingsServiceClient(c),
		ledgerv1.NewDictionaryServiceClient(c), ledgerv1.NewAccountServiceClient(c), ledgerv1.NewTransactionServiceClient(c),
		ledgerv1.NewOperationServiceClient(c), ledgerv1.NewPriceServiceClient(c), ledgerv1.NewReportServiceClient(c), ledgerv1.NewPeriodServiceClient(c), db}
}

// initRUB инициализирует систему с планом по умолчанию.
func (e *env) initRUB() {
	e.t.Helper()
	if _, err := e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", BaseUnit: "RUB", BaseScale: 2, CreateDefaultChart: true, Language: "EN_us"}); err != nil {
		e.t.Fatal(err)
	}
}

// errName возвращает имя прикладной ошибки ("" если ошибки нет или она не прикладная).
func errName(err error) string {
	var je *jsonrpc.Error
	if errors.As(err, &je) {
		return je.Name()
	}
	if err != nil {
		return "?" + err.Error()
	}
	return ""
}

func wantErr(t *testing.T, err error, name string) {
	t.Helper()
	if got := errName(err); got != name {
		t.Fatalf("error = %v, want %s", err, name)
	}
}

// must возвращает значение или завершает тест паникой с причиной (panic в goroutine теста = падение теста).
func must[T any](v T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("unexpected error: %v", err))
	}
	return v
}

// byCode возвращает счёт по полному коду (любая форма).
func (e *env) byCode(full string) *ledgerv1.Account {
	e.t.Helper()
	return must(e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: full}))
}

// defaultChart — план счетов по умолчанию (ТЗ §7.10) в порядке lft.
var defaultChart = []string{
	"ASSET", "ASSET|DEPOSITS", "ASSET|INVENTORY", "ASSET|MONEY", "ASSET|RECEIVABLE",
	"EQUITY", "EQUITY|OPENING", "EQUITY|RETAINED",
	"EXPENSE", "EXPENSE|BAD_DEBT", "EXPENSE|CONSUMPTION", "EXPENSE|CONSUMPTION|FOOD", "EXPENSE|FEES", "EXPENSE|FX_LOSS",
	"EXPENSE|LOAN_INTEREST", "EXPENSE|REVAL_LOSS", "EXPENSE|SALE_LOSS", "EXPENSE|SHORTAGE", "EXPENSE|TAXES",
	"INCOME", "INCOME|FORGIVEN", "INCOME|FX_GAIN", "INCOME|INTEREST", "INCOME|OTHER", "INCOME|REVAL_GAIN",
	"INCOME|SALARY", "INCOME|SALE_GAIN", "INCOME|SURPLUS",
	"LIAB", "LIAB|LOANS", "LIAB|PAYABLE",
}

func (e *env) listAll() []*ledgerv1.Account {
	return must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{IncludeGroups: true, IncludeClosed: true})).Items
}

func TestNotInitializedGate(t *testing.T) {
	e := newEnv(t)
	// разрешено до Init
	if v := must(e.sys.Version(e.ctx, &ledgerv1.Empty{})); v.SchemaVersion != 2 {
		t.Errorf("schema_version = %d", v.SchemaVersion)
	}
	must(e.sys.Ping(e.ctx, &ledgerv1.Empty{}))
	// справочники и настройки заполняет Init: до него пусто
	if l := must(e.set.List(e.ctx, &ledgerv1.Empty{})); len(l.Items) != 0 {
		t.Errorf("settings: %d", len(l.Items))
	}
	if k := must(e.dict.ListKinds(e.ctx, &ledgerv1.ListKindsRequest{Table: "account_types"})); len(k.Items) != 0 {
		t.Errorf("kinds: %d", len(k.Items))
	}
	// запрещено до Init
	_, err := e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{})
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"})
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = e.dict.ListWarehouses(e.ctx, &ledgerv1.ListWarehousesRequest{})
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = e.sys.RebuildTree(e.ctx, &ledgerv1.Empty{})
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: "/"})
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = e.set.ListAccountTemplates(e.ctx, &ledgerv1.Empty{})
	wantErr(t, err, "NOT_INITIALIZED")
}

func TestInitCreatesDefaultChart(t *testing.T) {
	e := newEnv(t)
	// неудачный Init откатывается целиком
	_, err := e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", AccountSeparator: "|", CreateDefaultChart: true, Language: "EN_us"})
	wantErr(t, err, "INVALID_SEPARATOR")
	_, err = e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "", BaseName: "Рубль"})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", BaseScale: 10})
	wantErr(t, err, "VALIDATION")
	for _, it := range must(e.set.List(e.ctx, &ledgerv1.Empty{})).Items {
		if it.Key != "account_separator" && it.Value != "" {
			t.Fatalf("failed Init left %s = %q", it.Key, it.Value)
		}
	}

	res := must(e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", BaseUnit: "₽", BaseScale: 2, CreateDefaultChart: true, Language: "EN_us"}))
	vals := map[string]string{}
	for _, it := range res.Items {
		vals[it.Key] = it.Value
	}
	if vals["account_separator"] != ":" || vals["base_commodity_id"] == "" || vals["initialized_at"] != "20261027143005" {
		t.Fatalf("settings after init: %v", vals)
	}
	_, err = e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "USD", BaseName: "Доллар"})
	wantErr(t, err, "CONFLICT")

	var got []string
	for _, a := range e.listAll() {
		got = append(got, a.FullCode)
	}
	if strings.Join(got, ",") != strings.Join(defaultChart, ",") {
		t.Fatalf("chart:\n got %v\nwant %v", got, defaultChart)
	}
	if a := e.byCode("EXPENSE:CONSUMPTION:FOOD"); a.DisplayCode != "EXPENSE:CONSUMPTION:FOOD" || a.FullCode != "EXPENSE|CONSUMPTION|FOOD" ||
		a.Depth != 2 || a.Role != "expense" || a.Type != "expense" || a.CommodityId != 1 {
		t.Errorf("FOOD: %+v", a)
	}
	sys := must(e.acc.ListSystem(e.ctx, &ledgerv1.Empty{}))
	if len(sys.Items) != 27 {
		t.Errorf("system codes: %d", len(sys.Items))
	}
	for _, s := range sys.Items {
		if s.AccountId == 0 {
			t.Errorf("system code %s is not bound", s.Code)
		}
	}
	if s := sys.Items[0]; s.Code != "opening_equity" || e.byCode("EQUITY|OPENING").Id != s.AccountId {
		t.Errorf("opening_equity binding: %+v", s)
	}
	if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Errorf("integrity: %v", v.Issues)
	}
	if r := must(e.sys.RebuildTree(e.ctx, &ledgerv1.Empty{})); r.Changed != 0 {
		t.Errorf("rebuild changed %d", r.Changed)
	}
	if f := must(e.sys.RecalculateBalances(e.ctx, &ledgerv1.RecalculateRequest{})); len(f.Fixed) != 0 {
		t.Errorf("recalculate: %v", f.Fixed)
	}
	// Init без плана и с другим разделителем — на отдельной БД
	e2 := newEnv(t)
	must(e2.sys.Init(e2.ctx, &ledgerv1.InitRequest{BaseCode: "USD", BaseName: "Доллар", AccountSeparator: "/"}))
	if n := len(e2.listAll()); n != 0 {
		t.Errorf("no chart expected, got %d accounts", n)
	}
	if g := must(e2.set.Get(e2.ctx, &ledgerv1.GetSettingRequest{Key: "account_separator"})); g.Value != "/" {
		t.Errorf("separator %q", g.Value)
	}
}

func TestEnumFKViolationIsValidation(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	_, err := e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "X", Name: "X", Kind: "nope"})
	wantErr(t, err, "VALIDATION")
	_, err = e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "X", Name: "X", Kind: "nope", Unit: "шт"})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{Code: "X", Name: "X", Type: "asset", Role: "cash", CommodityId: 1, ParentId: 0, CounterpartyId: 99})
	wantErr(t, err, "VALIDATION") // FK: нет такого контрагента
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{Code: "X", Name: "X", Type: "asset", Role: "nope", CommodityId: 1})
	wantErr(t, err, "VALIDATION") // FK: нет такой роли
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{Code: "X", Name: "X", Type: "asset", Role: "payable", CommodityId: 1, CounterpartyId: 1})
	wantErr(t, err, "VALIDATION") // FK (role, type): роль payable не для asset
}

func TestCatalogCodes(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	for _, code := range []string{"", "A|B", " X", strings.Repeat("a", 65)} {
		_, err := e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: code, Name: "Дом"})
		wantErr(t, err, "INVALID_CODE")
		_, err = e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: code, Name: "Иван", Kind: "Private person"})
		wantErr(t, err, "INVALID_CODE")
		_, err = e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: code, Name: "Кофе", Kind: "goods", Unit: "г"})
		wantErr(t, err, "INVALID_CODE")
	}
	wh := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"}))
	cp := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "IVAN", Name: "Иван", Kind: "Private person"}))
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

func ptr[T any](v T) *T { return &v }

func TestAccountCodeRules(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	money := e.byCode("ASSET|MONEY")
	create := func(parent int64, code string) (*ledgerv1.Account, error) {
		return e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: "Касса", Type: "asset", Role: "cash", CommodityId: 1})
	}
	for _, code := range []string{"", "A|B", "A:B", " A", strings.Repeat("я", 65)} {
		_, err := create(money.Id, code)
		wantErr(t, err, "INVALID_CODE")
	}
	a := must(create(money.Id, "CASH"))
	if a.FullCode != "ASSET|MONEY|CASH" || a.DisplayCode != "ASSET:MONEY:CASH" || a.ParentId != money.Id || a.Depth != 2 {
		t.Errorf("created: %+v", a)
	}
	_, err := create(money.Id, "CASH") // дубликат в группе
	wantErr(t, err, "INVALID_CODE")
	if _, err := create(e.byCode("ASSET|DEPOSITS").Id, "CASH"); err != nil { // тот же код в другой группе
		t.Fatal(err)
	}
	// смена кода: на занятый → INVALID_CODE; на разделитель → INVALID_CODE; на новый → full_code и порядок
	must(create(money.Id, "BANK"))
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("BANK")})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("A:B")})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("")})
	wantErr(t, err, "INVALID_CODE")
	up := must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: a.Id, Code: ptr("ZZ"), Name: ptr("Новая")}))
	if up.FullCode != "ASSET|MONEY|ZZ" || up.Name != "Новая" {
		t.Errorf("renamed: %+v", up)
	}
	kids := must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{SubtreeOf: money.Id}))
	if len(kids.Items) != 2 || kids.Items[0].Code != "BANK" || kids.Items[1].Code != "ZZ" {
		t.Errorf("sibling order after rename: %+v", kids.Items)
	}
	// income/expense/equity — только в базовой валюте
	usd := must(e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "USD", Name: "Доллар", Kind: "currency", Unit: "$", Scale: 2}))
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("INCOME").Id, Code: "USD_IN", Name: "x", Type: "income", Role: "income", CommodityId: usd.Id})
	wantErr(t, err, "VALIDATION")
	must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: money.Id, Code: "USD", Name: "Доллары", Type: "asset", Role: "cash", CommodityId: usd.Id}))
}

func TestSeparatorRules(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	for _, bad := range []string{"|", " ", "ab", "", "\t"} {
		_, err := e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: bad})
		wantErr(t, err, "INVALID_SEPARATOR")
	}
	// символ встречается в кодах счетов (REVAL_LOSS) и в шаблонах (Warehouse_{code})
	_, err := e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: "_"})
	wantErr(t, err, "INVALID_SEPARATOR")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "base_commodity_id", Value: "5"})
	wantErr(t, err, "IMMUTABLE")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "initialized_at", Value: "20260101000000"})
	wantErr(t, err, "IMMUTABLE")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "no_such_key", Value: "x"})
	wantErr(t, err, "NOT_FOUND")

	food := e.byCode("EXPENSE|CONSUMPTION|FOOD")
	must(e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: "/"}))
	f2 := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: food.Id}))
	if f2.DisplayCode != "EXPENSE/CONSUMPTION/FOOD" || f2.FullCode != "EXPENSE|CONSUMPTION|FOOD" {
		t.Errorf("after separator change: %+v", f2)
	}
	if g := must(e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: "EXPENSE/CONSUMPTION/FOOD"})); g.Id != food.Id {
		t.Error("GetByFullCode with new separator")
	}
	// код с новым разделителем теперь недопустим, со старым — допустим
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "A/B", Name: "x", Type: "asset", Role: "cash", CommodityId: 1})
	wantErr(t, err, "INVALID_CODE")
	must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "A:B", Name: "x", Type: "asset", Role: "cash", CommodityId: 1}))
	// символ встречается в коде счёта: "/" нельзя поставить, если есть такой код
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: ":"})
	wantErr(t, err, "INVALID_SEPARATOR") // "A:B" уже существует
	if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Errorf("integrity: %v", v.Issues)
	}
}

func TestGetByFullCodeBothForms(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	want := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: e.byCode("EXPENSE|CONSUMPTION|FOOD").Id}))
	for _, form := range []string{"EXPENSE|CONSUMPTION|FOOD", "EXPENSE:CONSUMPTION:FOOD"} {
		if g := must(e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: form})); g.Id != want.Id {
			t.Errorf("%s -> %+v", form, g)
		}
	}
	_, err := e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: "EXPENSE:NOPE"})
	wantErr(t, err, "NOT_FOUND")
	for _, bad := range []string{"", "A::B", ":A"} {
		_, err = e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: bad})
		wantErr(t, err, "INVALID_CODE")
	}
}

func TestTreeOperationsAndErrors(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	money, dep := e.byCode("ASSET|MONEY"), e.byCode("ASSET|DEPOSITS")
	grp := func(parent int64, code string) *ledgerv1.Account {
		return must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: code, Type: "asset", Role: "group", IsGroup: true}))
	}
	leaf := func(parent int64, code string) *ledgerv1.Account {
		return must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: code, Type: "asset", Role: "cash", CommodityId: 1}))
	}
	cards, bank := grp(money.Id, "CARDS"), leaf(money.Id, "WALLET")
	visa := leaf(cards.Id, "VISA")
	leaf(cards.Id, "MIR")

	// переименование группы пересчитывает full_code всего поддерева
	must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: cards.Id, Code: ptr("PLASTIC")}))
	if a := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: visa.Id})); a.FullCode != "ASSET|MONEY|PLASTIC|VISA" || a.Depth != 3 {
		t.Errorf("after rename: %+v", a)
	}
	// перемещение группы: full_code, depth, parent
	moved := must(e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: cards.Id, NewParentId: dep.Id}))
	if moved.FullCode != "ASSET|DEPOSITS|PLASTIC" || moved.ParentId != dep.Id {
		t.Errorf("moved: %+v", moved)
	}
	for _, c := range []struct{ code, full string }{{"VISA", "ASSET|DEPOSITS|PLASTIC|VISA"}, {"MIR", "ASSET|DEPOSITS|PLASTIC|MIR"}} {
		if a := e.byCode(c.full); a.Code != c.code || a.Depth != 3 {
			t.Errorf("%s: %+v", c.code, a)
		}
	}
	if tr := must(e.acc.Tree(e.ctx, &ledgerv1.AccountTreeRequest{RootId: dep.Id})); len(tr.Nodes) != 4 || tr.Nodes[0].Account.Id != dep.Id ||
		tr.Nodes[1].Account.Id != cards.Id || tr.Nodes[2].Account.Code != "MIR" {
		t.Errorf("tree: %v", tr.Nodes)
	}
	if tr := must(e.acc.Tree(e.ctx, &ledgerv1.AccountTreeRequest{RootId: dep.Id, MaxDepth: 2})); len(tr.Nodes) != 2 {
		t.Errorf("tree max_depth: %d", len(tr.Nodes))
	}
	if tr := must(e.acc.Tree(e.ctx, &ledgerv1.AccountTreeRequest{MaxDepth: 1})); len(tr.Nodes) != 5 || !tr.Nodes[0].QtyDefined {
		t.Errorf("tree roots: %d", len(tr.Nodes))
	}
	// в корень
	root := must(e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: bank.Id, NewParentId: 0}))
	if root.ParentId != 0 || root.Depth != 0 || root.FullCode != "WALLET" {
		t.Errorf("to root: %+v", root)
	}

	// ошибки дерева
	_, err := e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: dep.Id, NewParentId: cards.Id}) // в своё поддерево
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: dep.Id, NewParentId: dep.Id})
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: cards.Id, NewParentId: e.byCode("INCOME").Id}) // родитель другого типа
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: cards.Id, NewParentId: visa.Id}) // родитель — не группа
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: visa.Id, Code: "X", Name: "x", Type: "asset", Role: "cash", CommodityId: 1})
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("INCOME").Id, Code: "X", Name: "x", Type: "asset", Role: "cash", CommodityId: 1})
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: 9999, NewParentId: 0})
	wantErr(t, err, "NOT_FOUND")
	_, err = e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: cards.Id}) // есть потомки
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: dep.Id}) // системная группа с потомками
	wantErr(t, err, "TREE_CONFLICT")
	_, err = e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: e.byCode("INCOME|SALARY").Id}) // привязан к system_accounts
	wantErr(t, err, "CONFLICT")
	// код, занятый в новой группе
	leaf(dep.Id, "VISA")
	_, err = e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: visa.Id, NewParentId: dep.Id})
	wantErr(t, err, "INVALID_CODE")

	// удаление листа: нумерация остаётся непрерывной
	before := len(e.listAll())
	must(e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: bank.Id}))
	if len(e.listAll()) != before-1 {
		t.Error("delete")
	}
	_, err = e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: bank.Id})
	wantErr(t, err, "NOT_FOUND")
	if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Errorf("integrity: %v", v.Issues)
	}
	if r := must(e.sys.RebuildTree(e.ctx, &ledgerv1.Empty{})); r.Changed != 0 {
		t.Errorf("rebuild changed %d", r.Changed)
	}
}

func TestCloseReopenSetSystem(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	a := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "C", Name: "C", Type: "asset", Role: "cash", CommodityId: 1}))
	c := must(e.acc.Close(e.ctx, &ledgerv1.CloseAccountRequest{Id: a.Id, Date: 20261001}))
	if c.ClosedOn != 20261001 {
		t.Errorf("closed_on %d", c.ClosedOn)
	}
	if l := must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{Role: "cash"})); len(l.Items) != 0 {
		t.Error("closed account must be hidden by default")
	}
	if l := must(e.acc.List(e.ctx, &ledgerv1.ListAccountsRequest{Role: "cash", IncludeClosed: true})); len(l.Items) != 1 {
		t.Error("include_closed")
	}
	if r := must(e.acc.Reopen(e.ctx, &ledgerv1.IdRequest{Id: a.Id})); r.ClosedOn != 0 {
		t.Error("reopen")
	}
	_, err := e.acc.Close(e.ctx, &ledgerv1.CloseAccountRequest{Id: a.Id, Date: 20261301})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Close(e.ctx, &ledgerv1.CloseAccountRequest{Id: e.byCode("ASSET").Id, Date: 20261001})
	wantErr(t, err, "VALIDATION")

	// SetSystem: роль и тип должны совпасть
	_, err = e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "opening_equity", AccountId: a.Id})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "nope", AccountId: a.Id})
	wantErr(t, err, "NOT_FOUND")
	other := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("EQUITY").Id, Code: "OPEN2", Name: "x", Type: "equity", Role: "equity", CommodityId: 1}))
	if s := must(e.acc.SetSystem(e.ctx, &ledgerv1.SetSystemRequest{Code: "opening_equity", AccountId: other.Id})); s.AccountId != other.Id {
		t.Errorf("set system: %+v", s)
	}
	must(e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: a.Id}))
}

func TestPurposeRules(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	h1 := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"}))
	h2 := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "DACHA", Name: "Дача"}))
	inv := e.byCode("ASSET|INVENTORY")
	mk := func(code string, id int64, typ string) (*ledgerv1.Account, error) {
		return e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: inv.Id, Code: code, Name: code, Type: typ, Role: "group", IsGroup: true, PurposeKind: "warehouse", PurposeId: id})
	}
	g1 := must(mk("G1", h1.Id, "asset"))
	if g1.PurposeKind != "warehouse" || g1.PurposeId != h1.Id || g1.IsAuto {
		t.Errorf("g1: %+v", g1)
	}
	if f := must(e.acc.FindByPurpose(e.ctx, &ledgerv1.FindByPurposeRequest{PurposeKind: "warehouse", PurposeId: h1.Id})); f.Id != g1.Id {
		t.Errorf("find: %+v", f)
	}
	_, err := e.acc.FindByPurpose(e.ctx, &ledgerv1.FindByPurposeRequest{PurposeKind: "warehouse", PurposeId: h2.Id})
	wantErr(t, err, "NOT_FOUND")

	// занятое назначение → CONFLICT (создание и Update)
	_, err = mk("G1B", h1.Id, "asset")
	wantErr(t, err, "CONFLICT")
	g2 := must(mk("G2", h2.Id, "asset"))
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g2.Id, PurposeKind: ptr("warehouse"), PurposeId: ptr(h1.Id)})
	wantErr(t, err, "CONFLICT")
	// назначение листу → VALIDATION
	leaf := must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: g1.Id, Code: "L", Name: "L", Type: "asset", Role: "cash", CommodityId: 1}))
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: leaf.Id, PurposeKind: ptr("warehouse"), PurposeId: ptr(h2.Id)})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: g1.Id, Code: "L2", Name: "L", Type: "asset", Role: "cash", CommodityId: 1, PurposeKind: "warehouse", PurposeId: 5})
	wantErr(t, err, "VALIDATION")
	// несуществующий объект, неизвестный вид, неполная пара, чужой тип
	_, err = mk("G3", 999, "asset")
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: inv.Id, Code: "G4", Name: "x", Type: "asset", Role: "group", IsGroup: true, PurposeKind: "nope", PurposeId: 1})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: inv.Id, Code: "G5", Name: "x", Type: "asset", Role: "group", IsGroup: true, PurposeKind: "warehouse"})
	wantErr(t, err, "VALIDATION")
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{Code: "LG", Name: "x", Type: "liability", Role: "group", IsGroup: true, PurposeKind: "warehouse", PurposeId: h2.Id})
	wantErr(t, err, "VALIDATION") // warehouse → группы типа asset
	_, err = e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g2.Id, PurposeKind: ptr("warehouse")})
	wantErr(t, err, "VALIDATION")
	// снять и переназначить
	cleared := must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g1.Id, PurposeKind: ptr(""), PurposeId: ptr(int64(0))}))
	if cleared.PurposeKind != "" || cleared.PurposeId != 0 {
		t.Errorf("clear: %+v", cleared)
	}
	if u := must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: g2.Id, PurposeKind: ptr("warehouse"), PurposeId: ptr(h1.Id)})); u.PurposeId != h1.Id {
		t.Errorf("reassign: %+v", u)
	}
}

func TestAccountTemplates(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	home := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"}))
	coffee := must(e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "COFFEE", Name: "Кофе в зёрнах", Kind: "goods", Unit: "г"}))
	ivan := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "IVAN", Name: "Иван", Kind: "Private person"}))

	if l := must(e.set.ListAccountTemplates(e.ctx, &ledgerv1.Empty{})); len(l.Items) != 3 || l.Items[0].PurposeKind != "warehouse" ||
		l.Items[0].GroupCodeTemplate != "Warehouse_{code}" || l.Items[1].GroupCodeTemplate != "" || l.Items[1].ParentSystemCode != "group_receivable" {
		t.Errorf("templates: %+v", l.Items)
	}
	p := must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "warehouse", PurposeId: home.Id, CommodityId: coffee.Id}))
	if p.GroupCode != "Warehouse_HOME" || p.GroupName != "Дом" || p.ItemCode != "COFFEE" || p.ItemName != "Кофе в зёрнах" {
		t.Errorf("preview warehouse: %+v", p)
	}
	p = must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "debtor", PurposeId: ivan.Id, CommodityId: 1}))
	if p.GroupCode != "" || p.GroupName != "" || p.ItemCode != fmt.Sprintf("Debts_%d_RUB", ivan.Id) || p.ItemName != "Иван (RUB)" {
		t.Errorf("preview debtor: %+v", p)
	}
	_, err := e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "warehouse", PurposeId: 99, CommodityId: 1})
	wantErr(t, err, "VALIDATION")
	_, err = e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "nope", PurposeId: 1, CommodityId: 1})
	wantErr(t, err, "NOT_FOUND")

	// недопустимые шаблоны: '|', текущий разделитель, неизвестная подстановка, синтаксис, подстановка листа в группе
	for _, bad := range []*ledgerv1.SetAccountTemplatesRequest{
		{PurposeKind: "warehouse", ItemCodeTemplate: ptr("a|{code}")},
		{PurposeKind: "warehouse", ItemCodeTemplate: ptr("a:{code}")},
		{PurposeKind: "warehouse", ItemNameTemplate: ptr("{unknown}")},
		{PurposeKind: "warehouse", ItemNameTemplate: ptr("{code")},
		{PurposeKind: "warehouse", GroupCodeTemplate: ptr("{commodity_code}"), GroupNameTemplate: ptr("x")},
		{PurposeKind: "debtor", GroupCodeTemplate: ptr("G_{code}")}, // у debtor имени группы нет
		{PurposeKind: "warehouse", ItemCodeTemplate: ptr("")},
	} {
		_, err := e.set.SetAccountTemplates(e.ctx, bad)
		wantErr(t, err, "VALIDATION")
	}
	// допустимое обновление: частичное; существующие данные не меняются
	u := must(e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "debtor", ItemCodeTemplate: ptr("{{D}}_{id}_{commodity_code}")}))
	if u.ItemCodeTemplate != "{{D}}_{id}_{commodity_code}" || u.ItemNameTemplate != "{name} ({commodity_code})" {
		t.Errorf("partial update: %+v", u)
	}
	p = must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "debtor", PurposeId: ivan.Id, CommodityId: 1}))
	if p.ItemCode != fmt.Sprintf("{D}_%d_RUB", ivan.Id) {
		t.Errorf("escaped braces: %q", p.ItemCode)
	}
	// обнуление шаблонов группы: группа не создаётся
	c := must(e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ClearGroupTemplates: true}))
	if c.GroupCodeTemplate != "" || c.GroupNameTemplate != "" {
		t.Errorf("clear: %+v", c)
	}
	p = must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "warehouse", PurposeId: home.Id, CommodityId: coffee.Id}))
	if p.GroupCode != "" || p.ItemCode != "COFFEE" {
		t.Errorf("preview without group: %+v", p)
	}
	_, err = e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ClearGroupTemplates: true, GroupCodeTemplate: ptr("x")})
	wantErr(t, err, "VALIDATION")
	_, err = e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "nope"})
	wantErr(t, err, "NOT_FOUND")
	// вернуть группу
	must(e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", GroupCodeTemplate: ptr("Warehouse_{code}"), GroupNameTemplate: ptr("{name}")}))
}

func TestListKinds(t *testing.T) {
	e := newEnv(t)
	e.initRUB() // справочники заполняет Init
	for table, n := range map[string]int{"account_types": 5, "account_roles": 18, "account_purpose_kinds": 3, "commodity_kinds": 5,
		"counterparty_kinds": 7, "transaction_kinds": 6, "operation_types": 25, "period_statuses": 3, "system_account_codes": 27,
		"setting_keys": 4, "setting_value_types": 7} {
		r := must(e.dict.ListKinds(e.ctx, &ledgerv1.ListKindsRequest{Table: table}))
		if len(r.Items) != n {
			t.Errorf("%s: %d items, want %d", table, len(r.Items), n)
		}
	}
	r := must(e.dict.ListKinds(e.ctx, &ledgerv1.ListKindsRequest{Table: "operation_types"}))
	if it := r.Items[2]; it.Code != "salary" || it.Extra["kind"] != "regular" || it.Name == "" {
		t.Errorf("operation_types[2] = %+v", it)
	}
	_, err := e.dict.ListKinds(e.ctx, &ledgerv1.ListKindsRequest{Table: "accounts; DROP TABLE accounts"})
	wantErr(t, err, "VALIDATION")
}
