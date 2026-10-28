package server_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/export/memsink"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
)

// Файл плана счетов (ExportChart / ImportChart): круговой обход на копии demo-БД и отказы импорта.

const chartPath = "/mem/chart.json"

type chartEnv struct {
	*env
	cli  *ledgerv1.ExportServiceClient
	sink *memsink.Sink
}

// newChartEnv — сервер поверх db с приёмником и читателем файлов в памяти.
func newChartEnv(t *testing.T, db *sql.DB) *chartEnv {
	t.Helper()
	x := &chartEnv{env: envAt(t, db), sink: memsink.New()}
	h, closer, err := server.New(server.Config{DB: db, Version: "test", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ExportSink: x.sink})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	x.cli = ledgerv1.NewExportServiceClient(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
	return x
}

// newEmptyChartEnv — инициализированная БД без плана счетов, со справочниками demo-БД src (по кодам).
func newEmptyChartEnv(t *testing.T, src *env) *chartEnv {
	t.Helper()
	db, err := sqlite.OpenMemory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	x := newChartEnv(t, db)
	must(x.sys.Init(x.ctx, &ledgerv1.InitRequest{BaseCode: "RUB", BaseName: "Ruble", BaseUnit: "RUB", BaseScale: 2, Language: "EN_us"}))
	for _, c := range must(src.dict.ListCommodities(src.ctx, &ledgerv1.ListCommoditiesRequest{})).Items {
		if c.Code == "RUB" {
			continue
		}
		must(x.dict.CreateCommodity(x.ctx, &ledgerv1.CreateCommodityRequest{Code: c.Code, Name: c.Name, Kind: c.Kind, Unit: c.Unit, Scale: c.Scale}))
	}
	for _, w := range must(src.dict.ListWarehouses(src.ctx, &ledgerv1.ListWarehousesRequest{})).Items {
		must(x.dict.CreateWarehouse(x.ctx, &ledgerv1.CreateWarehouseRequest{Code: w.Code, Name: w.Name}))
	}
	kind := must(x.dict.ListCounterpartyKinds(x.ctx, &ledgerv1.Empty{})).Items[0].Id
	for _, c := range must(src.dict.ListCounterparties(src.ctx, &ledgerv1.ListCounterpartiesRequest{})).Items {
		must(x.dict.CreateCounterparty(x.ctx, &ledgerv1.CreateCounterpartyRequest{Code: c.Code, Name: c.Name, KindId: kind}))
	}
	return x
}

func (x *chartEnv) exportChart() (*ledgerv1.ExportChartResponse, error) {
	return x.cli.ExportChart(x.ctx, &ledgerv1.ExportChartRequest{Path: chartPath})
}

func (x *chartEnv) importChart(data []byte) (*ledgerv1.ImportChartResponse, error) {
	x.sink.Put(chartPath, data)
	return x.cli.ImportChart(x.ctx, &ledgerv1.ImportChartRequest{Path: chartPath})
}

func (x *chartEnv) exported() []byte {
	x.t.Helper()
	must(x.exportChart())
	b, ok := x.sink.File(chartPath)
	if !ok {
		x.t.Fatal("chart file was not written")
	}
	return b
}

// jsonErr возвращает прикладную ошибку JSON-RPC.
func jsonErr(t *testing.T, err error) *jsonrpc.Error {
	t.Helper()
	var je *jsonrpc.Error
	if !errors.As(err, &je) || je.Data == nil {
		t.Fatalf("not an application error: %v", err)
	}
	return je
}

func wantField(t *testing.T, err error, name, field string) *jsonrpc.Error {
	t.Helper()
	wantErr(t, err, name)
	je := jsonErr(t, err)
	if got := je.Data.Details["field"]; got != field {
		t.Fatalf("details.field = %v, want %s (%v)", got, field, err)
	}
	return je
}

func decodeChart(t *testing.T, data []byte) chart.File {
	t.Helper()
	return must(app.DecodeChartFile(data))
}

func encodeChart(t *testing.T, f chart.File) []byte {
	t.Helper()
	return must(app.EncodeChartFile(f))
}

func nodeAt(f *chart.File, pred func(*chart.FileAccount) bool) *chart.FileAccount {
	for _, n := range f.Nodes() {
		if pred(n.Account) {
			return n.Account
		}
	}
	return nil
}

func TestChartFileRoundTrip(t *testing.T) {
	src := newChartEnv(t, newDemoEnv(t).db)
	resp := must(src.exportChart())
	data := src.exported()
	all := src.listAll()
	if int(resp.Accounts) != len(all) || int(resp.BytesWritten) != len(data) || resp.Path != chartPath {
		t.Fatalf("response %+v: want %d accounts, %d bytes", resp, len(all), len(data))
	}
	if !bytes.Contains(data, []byte("\n  ")) || !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatalf("file is not pretty-printed:\n%.200s", data)
	}
	for _, bad := range []string{`"id"`, `"lft"`, `"parent_id"`, `"balance`, `"closed_on"`, `"full_code"`} {
		if bytes.Contains(data, []byte(bad)) {
			t.Fatalf("file must not contain %s", bad)
		}
	}
	f := decodeChart(t, data)
	if f.Format != chart.FileFormat || f.Version != 1 || f.Language != "EN_us" {
		t.Fatalf("header %+v", f)
	}
	if nodeAt(&f, func(a *chart.FileAccount) bool { return a.PurposeKind == "warehouse" }) == nil ||
		nodeAt(&f, func(a *chart.FileAccount) bool { return a.WarehouseCode != "" }) == nil ||
		nodeAt(&f, func(a *chart.FileAccount) bool { return a.CounterCode != "" }) == nil ||
		nodeAt(&f, func(a *chart.FileAccount) bool { return a.IsAuto && a.AutoCode != "" }) == nil {
		t.Fatal("demo chart should cover purpose, warehouse, counterparty and auto accounts")
	}

	dst := newEmptyChartEnv(t, src.env)
	got := must(dst.importChart(data))
	if int(got.Accounts) != len(all) {
		t.Fatalf("imported %d, want %d", got.Accounts, len(all))
	}
	if again := dst.exported(); !bytes.Equal(again, data) {
		t.Fatalf("re-exported file differs:\n%s\n---\n%s", data, again)
	}
	if v := must(dst.sys.CheckIntegrity(dst.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Fatalf("integrity: %v", v.Issues)
	}
	// положение в дереве восстановлено так же, как в источнике
	for i, a := range dst.listAll() {
		s := all[i]
		if a.FullCode != s.FullCode || a.Lft != s.Lft || a.Rgt != s.Rgt || a.Depth != s.Depth || a.IsAuto != s.IsAuto {
			t.Fatalf("account %d: got %s [%d,%d,%d], want %s [%d,%d,%d]", i, a.FullCode, a.Lft, a.Rgt, a.Depth, s.FullCode, s.Lft, s.Rgt, s.Depth)
		}
	}
	// повторный импорт и импорт в БД с планом → CONFLICT; план не тронут
	_, err := dst.importChart(data)
	wantErr(t, err, "CONFLICT")
	_, err = src.importChart(data)
	wantErr(t, err, "CONFLICT")
	if got := len(dst.listAll()); got != len(all) {
		t.Fatalf("chart changed after a conflict: %d", got)
	}
}

func TestChartFileNotInitialized(t *testing.T) {
	db, err := sqlite.OpenMemory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	x := newChartEnv(t, db)
	_, err = x.exportChart()
	wantErr(t, err, "NOT_INITIALIZED")
	_, err = x.importChart([]byte("{}"))
	wantErr(t, err, "NOT_INITIALIZED")
}

func TestChartFilePathErrors(t *testing.T) {
	x := newChartEnv(t, newDemoEnv(t).db)
	for _, p := range []string{"", "rel/chart.json", "/mem/chart.csv"} {
		_, err := x.cli.ExportChart(x.ctx, &ledgerv1.ExportChartRequest{Path: p})
		wantField(t, err, "VALIDATION", "path")
		_, err = x.cli.ImportChart(x.ctx, &ledgerv1.ImportChartRequest{Path: p})
		wantField(t, err, "VALIDATION", "path")
	}
	_, err := x.cli.ImportChart(x.ctx, &ledgerv1.ImportChartRequest{Path: "/mem/none.json"})
	wantField(t, err, "VALIDATION", "path")
	x.sink.CreateErr = errors.New("disk full")
	_, err = x.exportChart()
	wantErr(t, err, "EXPORT_WRITE_FAILED")
}

func TestChartFileImportRejects(t *testing.T) {
	src := newChartEnv(t, newDemoEnv(t).db)
	base := src.exported()
	dst := newEmptyChartEnv(t, src.env)

	mutate := func(fn func(f *chart.File)) []byte {
		f := decodeChart(t, base)
		fn(&f)
		return encodeChart(t, f)
	}
	leaf := func(f *chart.File, pred func(*chart.FileAccount) bool) *chart.FileAccount {
		a := nodeAt(f, pred)
		if a == nil {
			t.Fatal("no node for the mutation")
		}
		return a
	}
	isLeaf := func(a *chart.FileAccount) bool { return !a.IsGroup }

	cases := []struct {
		name  string
		data  []byte
		code  string
		field string
	}{
		{"malformed json", []byte(`{"format": `), "VALIDATION", "file"},
		{"empty file", nil, "VALIDATION", "file"},
		{"trailing data", append(bytes.Clone(base), []byte(`{}`)...), "VALIDATION", "file"},
		{"unknown field", bytes.Replace(base, []byte(`"format"`), []byte(`"bogus": 1, "format"`), 1), "VALIDATION", "file"},
		{"wrong format", mutate(func(f *chart.File) { f.Format = "other" }), "VALIDATION", "format"},
		{"wrong version", mutate(func(f *chart.File) { f.Version = 2 }), "VALIDATION", "version"},
		{"no accounts", mutate(func(f *chart.File) { f.Accounts = nil }), "VALIDATION", "accounts"},
		{"empty code", mutate(func(f *chart.File) { f.Accounts[0].Children[1].Code = "" }), "VALIDATION", "accounts[0].children[1].code"},
		{"bad code", mutate(func(f *chart.File) { f.Accounts[0].Children[1].Code = "A:B" }), "VALIDATION", "accounts[0].children[1].code"},
		{"duplicate sibling", mutate(func(f *chart.File) { f.Accounts[0].Children[1].Code = f.Accounts[0].Children[0].Code }),
			"VALIDATION", "accounts[0].children[1].code"},
		{"bad type", mutate(func(f *chart.File) { f.Accounts[0].Children[0].Type = "bogus" }), "VALIDATION", "accounts[0].children[0].type"},
		{"type differs from parent", mutate(func(f *chart.File) { f.Accounts[0].Children[0].Type = "liability" }), "VALIDATION", "accounts[0].children[0].type"},
		{"bad role", mutate(func(f *chart.File) { f.Accounts[0].Role = "bogus" }), "VALIDATION", "accounts[0].role"},
		{"group role mismatch", mutate(func(f *chart.File) { f.Accounts[0].IsGroup = false }), "VALIDATION", "accounts[0].role"},
		{"children missing", mutate(func(f *chart.File) { f.Accounts[1].Children = nil }), "VALIDATION", "accounts[1].children"},
		{"leaf without commodity", mutate(func(f *chart.File) { leaf(f, isLeaf).CommodityCode = "" }), "VALIDATION", ""},
		{"missing system code", mutate(func(f *chart.File) {
			leaf(f, func(a *chart.FileAccount) bool { return a.SystemCode == "opening_equity" }).SystemCode = ""
		}), "VALIDATION", "accounts"},
		{"duplicate system code", mutate(func(f *chart.File) {
			leaf(f, func(a *chart.FileAccount) bool { return a.SystemCode == "opening_equity" }).SystemCode = "retained_earnings"
		}), "VALIDATION", ""},
		{"unknown system code", mutate(func(f *chart.File) {
			leaf(f, func(a *chart.FileAccount) bool { return a.SystemCode == "opening_equity" }).SystemCode = "no_such_code"
		}), "VALIDATION", ""},
		{"bad purpose kind", mutate(func(f *chart.File) {
			leaf(f, func(a *chart.FileAccount) bool { return a.PurposeKind == "warehouse" }).PurposeKind = "bogus"
		}), "VALIDATION", ""},
		{"system code on wrong account", mutate(func(f *chart.File) {
			a := leaf(f, func(a *chart.FileAccount) bool { return a.SystemCode == "opening_equity" })
			b := leaf(f, func(a *chart.FileAccount) bool { return a.SystemCode == "group_money" })
			a.SystemCode, b.SystemCode = b.SystemCode, a.SystemCode
		}), "VALIDATION", ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := dst.importChart(c.data)
			wantErr(t, err, c.code)
			if c.field != "" {
				wantField(t, err, c.code, c.field)
			}
			if n := len(dst.listAll()); n != 0 {
				t.Fatalf("chart is not empty after a rejected import: %d accounts", n)
			}
		})
	}
}

func TestChartFileImportFieldPaths(t *testing.T) {
	src := newChartEnv(t, newDemoEnv(t).db)
	base := src.exported()
	dst := newEmptyChartEnv(t, src.env)
	empty := func() {
		t.Helper()
		if n := len(dst.listAll()); n != 0 {
			t.Fatalf("chart is not empty after a rejected import: %d accounts", n)
		}
	}

	// все отсутствующие коды справочников перечисляются разом
	f := decodeChart(t, base)
	var wantFields []string
	for _, n := range f.Nodes() {
		switch {
		case n.Account.WarehouseCode != "" && len(wantFields) == 0:
			n.Account.WarehouseCode = "NO_WH"
			wantFields = append(wantFields, n.Path+".warehouse_code")
		case !n.Account.IsGroup && n.Account.CommodityCode == "COFFEE":
			n.Account.CommodityCode = "NO_COMMODITY"
			wantFields = append(wantFields, n.Path+".commodity_code")
		case n.Account.CounterCode != "" && len(wantFields) == 2:
			n.Account.CounterCode = "NO_CP"
			wantFields = append(wantFields, n.Path+".counterparty_code")
		}
	}
	if len(wantFields) != 3 {
		t.Fatalf("mutation covered %v", wantFields)
	}
	_, err := dst.importChart(encodeChart(t, f))
	je := wantField(t, err, "VALIDATION", wantFields[0])
	refs, _ := je.Data.Details["missing_refs"].([]any)
	if len(refs) != 3 {
		t.Fatalf("missing_refs = %v, want 3 entries", je.Data.Details["missing_refs"])
	}
	for i, r := range refs {
		m, _ := r.(map[string]any)
		if m["field"] != wantFields[i] {
			t.Fatalf("missing_refs[%d] = %v, want field %s", i, r, wantFields[i])
		}
	}
	empty()

	// счёт дебиторки без контрагента — ошибка инварианта указывает на поле файла
	f = decodeChart(t, base)
	var path string
	for _, n := range f.Nodes() {
		if n.Account.Role == "cash" && n.Account.SystemCode == "" {
			n.Account.Role, n.Account.CounterCode, path = "receivable", "", n.Path+".counterparty_code"
			break
		}
	}
	if path == "" {
		t.Fatal("no cash account in the chart")
	}
	_, err = dst.importChart(encodeChart(t, f))
	wantField(t, err, "VALIDATION", path)
	empty()

	// назначение: у склада нет такого кода
	f = decodeChart(t, base)
	for _, n := range f.Nodes() {
		if n.Account.PurposeKind == "warehouse" {
			n.Account.PurposeCode, path = "NO_WH", n.Path+".purpose_code"
			break
		}
	}
	_, err = dst.importChart(encodeChart(t, f))
	wantField(t, err, "VALIDATION", path)
	empty()

	// после отказов корректный файл всё ещё импортируется
	must(dst.importChart(base))
	if v := must(dst.sys.CheckIntegrity(dst.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Fatalf("integrity: %v", v.Issues)
	}
	if !strings.Contains(string(dst.exported()), `"format": "ledger-it-chart"`) {
		t.Fatal("unexpected header")
	}
}
