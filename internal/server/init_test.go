package server_test

import (
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// defaultChart — план счетов по умолчанию (domain/chart/README.md) в порядке lft.
var defaultChart = []string{
	"ASSET", "ASSET|DEPOSITS", "ASSET|INVENTORY", "ASSET|MONEY", "ASSET|RECEIVABLE",
	"EQUITY", "EQUITY|OPENING", "EQUITY|RETAINED",
	"EXPENSE", "EXPENSE|BAD_DEBT", "EXPENSE|CONSUMPTION", "EXPENSE|CONSUMPTION|FOOD", "EXPENSE|FEES", "EXPENSE|FX_LOSS",
	"EXPENSE|LOAN_INTEREST", "EXPENSE|REVAL_LOSS", "EXPENSE|SALE_LOSS", "EXPENSE|SHORTAGE", "EXPENSE|TAXES",
	"INCOME", "INCOME|FORGIVEN", "INCOME|FX_GAIN", "INCOME|INTEREST", "INCOME|OTHER", "INCOME|REVAL_GAIN",
	"INCOME|SALARY", "INCOME|SALE_GAIN", "INCOME|SURPLUS",
	"LIAB", "LIAB|LOANS", "LIAB|PAYABLE",
}

func TestNotInitializedGate(t *testing.T) {
	e := newEnv(t)
	// разрешено до Init
	if v := must(e.sys.Version(e.ctx, &ledgerv1.Empty{})); v.SchemaVersion != 5 {
		t.Errorf("schema_version = %d", v.SchemaVersion)
	}
	must(e.sys.Ping(e.ctx, &ledgerv1.Empty{}))
	// строку настроек и справочники заполняет Init: до него действуют только умолчания
	for _, it := range must(e.set.List(e.ctx, &ledgerv1.Empty{})).Items {
		if it.Value != it.DefaultValue {
			t.Errorf("setting %s = %q before Init, default %q", it.Key, it.Value, it.DefaultValue)
		}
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
	_, err = e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", DateFormat: "DD.MM"})
	wantErr(t, err, "VALIDATION")
	_, err = e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "", BaseName: "Рубль"})
	wantErr(t, err, "INVALID_CODE")
	_, err = e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", BaseScale: 10})
	wantErr(t, err, "VALIDATION")
	for _, it := range must(e.set.List(e.ctx, &ledgerv1.Empty{})).Items {
		if it.Value != it.DefaultValue {
			t.Fatalf("failed Init left %s = %q", it.Key, it.Value)
		}
	}

	res := must(e.sys.Init(e.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Рубль", BaseUnit: "₽", BaseScale: 2, CreateDefaultChart: true, Language: "EN_us",
		DateFormat: "YYYY-MM-DD", TimeFormat: "hh:mm A"}))
	vals := map[string]string{}
	for _, it := range res.Items {
		vals[it.Key] = it.Value
	}
	if vals["account_separator"] != ":" || vals["base_commodity_id"] == "" || vals["initialized_at"] != "20261027143005" ||
		vals["date_format"] != "YYYY-MM-DD" || vals["time_format"] != "hh:mm A" || vals["data_language"] != "EN_us" {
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
	_, err := e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "X", Name: "X", KindId: 999})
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

func TestListKinds(t *testing.T) {
	e := newEnv(t)
	e.initRUB() // справочники заполняет Init
	for table, n := range map[string]int{"account_types": 5, "account_roles": 18, "account_purpose_kinds": 3, "commodity_kinds": 5,
		"transaction_kinds": 6, "operation_types": 25, "period_statuses": 3, "system_account_codes": 27} {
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
