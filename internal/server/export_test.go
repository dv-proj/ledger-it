package server_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/export/memsink"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Экспорт (этап 1): состав потока операций, диапазон, путь, zip, Commit/Abort. Писатели форматов — фейковый.

// fakeWriter запоминает всё, что выдал Source, и пишет детерминированный текст (id операций).
type fakeWriter struct {
	info  export.Info
	dicts export.Dictionaries
	txns  []export.Transaction

	err      error // вернуть после записи
	failAt   int   // >0: вернуть err на операции с этим номером
	onTxn    func(n int)
	preWrite string // записать до первой операции
}

func (f *fakeWriter) Write(ctx context.Context, w io.Writer, src export.Source) (err error) {
	f.txns = nil
	if f.info, err = src.Info(ctx); err != nil {
		return err
	}
	if f.dicts, err = src.Dictionaries(ctx); err != nil {
		return err
	}
	if _, err = io.WriteString(w, f.preWrite+"FAKE\n"); err != nil {
		return err
	}
	for t, err := range src.Transactions(ctx) {
		if err != nil {
			return err
		}
		f.txns = append(f.txns, t)
		if f.onTxn != nil {
			f.onTxn(len(f.txns))
		}
		if f.failAt > 0 && len(f.txns) == f.failAt {
			return f.err
		}
		if _, err := fmt.Fprintf(w, "%d\n", t.ID); err != nil {
			return err
		}
	}
	return f.err
}

type exportEnv struct {
	*env
	cli  *ledgerv1.ExportServiceClient
	sink *memsink.Sink
	fake *fakeWriter
}

// newExportEnv — копия demo-БД, сервер с приёмником в памяти и фейковым писателем всех форматов.
func newExportEnv(t *testing.T) *exportEnv {
	t.Helper()
	e := newDemoEnv(t)
	x := &exportEnv{env: e, sink: memsink.New(), fake: &fakeWriter{}}
	reg := export.Registry{}
	for _, f := range export.Formats {
		reg.Register(f, x.fake)
	}
	h, closer, err := server.New(server.Config{DB: e.db, Version: "v-test", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ExportSink: x.sink, ExportWriters: reg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	x.cli = ledgerv1.NewExportServiceClient(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
	return x
}

func (x *exportEnv) export(from, to int32, format, path string, zipped bool) (*ledgerv1.ExportResponse, error) {
	return x.cli.Export(x.ctx, &ledgerv1.ExportRequest{DateFrom: from, DateTo: to, Format: format, Path: path, Zip: zipped})
}

// journal возвращает операции диапазона через Transaction.List (с проводками), date ASC, id ASC.
func (x *exportEnv) journal(from, to int32) []*ledgerv1.Transaction {
	x.t.Helper()
	r := must(x.txn.List(x.ctx, &ledgerv1.ListTransactionsRequest{DateFrom: from, DateTo: to, IncludePostings: true,
		Page: &ledgerv1.PageRequest{Limit: 1000}}))
	if int(r.Total) != len(r.Items) {
		x.t.Fatalf("journal paged: total %d items %d", r.Total, len(r.Items))
	}
	items := r.Items
	sort.Slice(items, func(i, j int) bool {
		if items[i].Date != items[j].Date {
			return items[i].Date < items[j].Date
		}
		return items[i].Id < items[j].Id
	})
	return items
}

func sameTxn(t *testing.T, got export.Transaction, want *ledgerv1.Transaction) {
	t.Helper()
	if int64(got.ID) != want.Id || int32(got.Date) != want.Date || string(got.Kind) != want.Kind ||
		string(got.OperationType) != want.OperationType || int64(got.CounterpartyID) != want.CounterpartyId ||
		string(got.Description) != want.Description || int64(got.ReversesID) != want.ReversesTxnId ||
		string(got.IdempotencyKey) != want.IdempotencyKey || int64(got.CreatedAt) != want.CreatedAt ||
		int64(got.UpdatedAt) != want.UpdatedAt || got.IsDraft != want.IsDraft || string(got.Params) != want.Params {
		t.Fatalf("txn %d header: got %+v want %+v", want.Id, got, want)
	}
	if want.Kind == "closing" && int64(got.PeriodID) != want.PeriodId {
		t.Fatalf("closing txn %d period %d want %d", want.Id, got.PeriodID, want.PeriodId)
	}
	if len(got.Postings) != len(want.Postings) {
		t.Fatalf("txn %d postings %d want %d", want.Id, len(got.Postings), len(want.Postings))
	}
	for i, p := range want.Postings {
		g := got.Postings[i]
		if int64(g.ID) != p.Id || int32(g.LineNo) != p.LineNo || int32(g.Date) != p.Date || int64(g.AccountID) != p.AccountId ||
			int64(g.CommodityID) != p.CommodityId || int64(g.Qty) != p.Qty || int64(g.Value) != p.Value ||
			int64(g.CounterpartyID) != p.CounterpartyId || string(g.Memo) != p.Memo {
			t.Fatalf("txn %d posting %d: got %+v want %+v", want.Id, i, g, p)
		}
	}
}

func TestExportComposition(t *testing.T) {
	x := newExportEnv(t)
	// черновик: операция без проводок тоже входит в выгрузку
	card, other := x.byCode("ASSET|MONEY|CARD").Id, x.byCode("INCOME|OTHER").Id
	draft := must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 2, SaveDraft: true},
		ToAccountId: card, IncomeAccountId: other, Amount: 70_000})).Transaction
	if !draft.IsDraft {
		t.Fatal("draft expected")
	}

	const from, to = int32(20260101), int32(20271231)
	want := x.journal(from, to)
	resp := must(x.export(from, to, "json", "/out/all.json", false))
	if int(resp.Transactions) != len(want) || len(x.fake.txns) != len(want) || len(want) == 0 {
		t.Fatalf("transactions %d, stream %d, List %d", resp.Transactions, len(x.fake.txns), len(want))
	}
	kinds := map[string]bool{}
	drafts := 0
	for i, w := range want {
		sameTxn(t, x.fake.txns[i], w)
		kinds[w.Kind] = true
		if w.IsDraft {
			drafts++
		}
	}
	if !kinds["closing"] || drafts == 0 {
		t.Fatalf("closing/draft missing: kinds=%v drafts=%d", kinds, drafts)
	}
	// у обычных операций период — содержащий дату
	for _, tx := range x.fake.txns {
		if tx.PeriodID == 0 {
			continue
		}
		var p *export.Period
		for i := range x.fake.dicts.Periods {
			if x.fake.dicts.Periods[i].ID == tx.PeriodID {
				p = &x.fake.dicts.Periods[i]
			}
		}
		if p == nil || tx.Date < p.DateFrom || tx.Date > p.DateTo {
			t.Fatalf("txn %d date %d outside period %+v", tx.ID, tx.Date, p)
		}
	}

	// сведения: версии и язык равны System.Version/настройкам
	ver := must(x.sys.Version(x.ctx, &ledgerv1.Empty{}))
	info := resp.Info
	if info.AppVersion != "v-test" || info.SchemaVersion != ver.SchemaVersion || info.ExportFormatVersion != 1 ||
		info.ExportedAt != 20261027143005 || info.DateFrom != from || info.DateTo != to || info.Language != "EN_us" ||
		info.BaseCommodityId == 0 || info.BaseCommodityCode == "" {
		t.Fatalf("info %+v", info)
	}
	if got := x.fake.info; got.AppVersion != "v-test" || got.ExportedAt != 20261027143005 || got.BaseCommodityCode == "" {
		t.Fatalf("writer info %+v", got)
	}

	// справочники целиком
	d := x.fake.dicts
	if len(d.Accounts) == 0 || len(d.Commodities) == 0 || len(d.Counterparties) == 0 || len(d.CounterpartyKinds) == 0 ||
		len(d.Periods) == 0 || len(d.Kinds) != len(export.KindTables) {
		t.Fatalf("dictionaries incomplete: %d accounts, %d commodities, %d counterparties, %d kinds, %d periods, %d kind tables",
			len(d.Accounts), len(d.Commodities), len(d.Counterparties), len(d.CounterpartyKinds), len(d.Periods), len(d.Kinds))
	}
	accs := must(x.acc.List(x.ctx, &ledgerv1.ListAccountsRequest{IncludeClosed: true, IncludeGroups: true}))
	if len(accs.Items) != len(d.Accounts) {
		t.Fatalf("accounts %d want %d", len(d.Accounts), len(accs.Items))
	}
	byID := map[int64]*ledgerv1.Account{}
	for _, a := range accs.Items {
		byID[a.Id] = a
	}
	for _, a := range d.Accounts {
		w := byID[int64(a.ID)]
		if w == nil || w.DisplayCode != string(a.DisplayCode) || w.FullCode != string(a.FullCode) || w.Lft != a.Left || w.Name != string(a.Name) {
			t.Fatalf("account %+v want %+v", a, w)
		}
	}
	// dictionaries.kinds как Dictionary.ListKinds
	for _, kt := range d.Kinds {
		w := must(x.dict.ListKinds(x.ctx, &ledgerv1.ListKindsRequest{Table: string(kt.Table)}))
		if len(w.Items) != len(kt.Items) {
			t.Fatalf("kinds %s: %d want %d", kt.Table, len(kt.Items), len(w.Items))
		}
		for i, it := range w.Items {
			if string(kt.Items[i].Code) != it.Code || string(kt.Items[i].Name) != it.Name {
				t.Fatalf("kinds %s[%d]: %+v want %+v", kt.Table, i, kt.Items[i], it)
			}
		}
	}
}

func TestExportRangeInclusiveAndEmpty(t *testing.T) {
	x := newExportEnv(t)
	all := x.journal(20260101, 20271231)
	// граница включительна с обеих сторон: берём однодневный диапазон по каждой дате
	days := map[int32]int{}
	for _, tx := range all {
		days[tx.Date]++
	}
	n := 0
	for day, cnt := range days {
		resp := must(x.export(day, day, "csv", "/out/day.csv", false))
		if int(resp.Transactions) != cnt || len(x.fake.txns) != cnt {
			t.Fatalf("day %d: %d/%d want %d", day, resp.Transactions, len(x.fake.txns), cnt)
		}
		if n++; n == 5 {
			break
		}
	}
	// пустой диапазон — валидный файл без операций
	resp := must(x.export(20100101, 20100131, "ods", "/out/empty.ods", false))
	if resp.Transactions != 0 || len(x.fake.txns) != 0 {
		t.Fatalf("empty range: %+v", resp)
	}
	if b, ok := x.sink.File("/out/empty.ods"); !ok || string(b) != "FAKE\n" || resp.BytesWritten != int64(len(b)) {
		t.Fatalf("empty file %q bytes=%d", b, resp.BytesWritten)
	}
}

func TestExportValidation(t *testing.T) {
	x := newExportEnv(t)
	good := func() *ledgerv1.ExportRequest {
		return &ledgerv1.ExportRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo, Format: "json", Path: "/out/a.json"}
	}
	cases := map[string]func(r *ledgerv1.ExportRequest){
		"from after to":     func(r *ledgerv1.ExportRequest) { r.DateFrom, r.DateTo = r.DateTo, r.DateFrom },
		"from missing":      func(r *ledgerv1.ExportRequest) { r.DateFrom = 0 },
		"to missing":        func(r *ledgerv1.ExportRequest) { r.DateTo = 0 },
		"bad date":          func(r *ledgerv1.ExportRequest) { r.DateFrom = 20261301 },
		"bad format":        func(r *ledgerv1.ExportRequest) { r.Format = "xml" },
		"empty path":        func(r *ledgerv1.ExportRequest) { r.Path = "" },
		"relative path":     func(r *ledgerv1.ExportRequest) { r.Path = "out/a.json" },
		"wrong extension":   func(r *ledgerv1.ExportRequest) { r.Path = "/out/a.csv" },
		"zip without .zip":  func(r *ledgerv1.ExportRequest) { r.Zip = true },
		".zip without flag": func(r *ledgerv1.ExportRequest) { r.Path = "/out/a.zip" },
		"empty file name":   func(r *ledgerv1.ExportRequest) { r.Path = "/out/.json" },
		"directory missing": func(r *ledgerv1.ExportRequest) { x.sink.CreateErr = &export.DirMissingError{Dir: "/out"} },
	}
	for name, mut := range cases {
		x.sink.CreateErr = nil
		r := good()
		mut(r)
		_, err := x.cli.Export(x.ctx, r)
		if errName(err) != "VALIDATION" {
			t.Errorf("%s: error %v, want VALIDATION", name, err)
		}
	}
	x.sink.CreateErr = nil
	if len(x.sink.Commits()) != 0 {
		t.Fatalf("validation errors committed files: %v", x.sink.Commits())
	}
	// валидный запрос проходит
	must(x.cli.Export(x.ctx, good()))
}

func TestExportFormatNotRegistered(t *testing.T) {
	e := newDemoEnv(t)
	sink := memsink.New()
	h, closer, err := server.New(server.Config{DB: e.db, Version: "v", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ExportSink: sink, ExportWriters: export.Registry{}})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	ts := httptest.NewServer(h)
	defer ts.Close()
	cli := ledgerv1.NewExportServiceClient(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
	_, err = cli.Export(e.ctx, &ledgerv1.ExportRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo, Format: "json", Path: "/out/a.json"})
	wantErr(t, err, "VALIDATION")
	var je *jsonrpc.Error
	if !errors.As(err, &je) || !strings.Contains(je.Message, "not supported") {
		t.Fatalf("message: %v", err)
	}
	if len(sink.Commits())+len(sink.Aborts()) != 0 {
		t.Fatal("sink must not be touched")
	}

	// реестр по умолчанию (exportWriters): все форматы зарегистрированы, неизвестный формат — VALIDATION
	h2, closer2, err := server.New(server.Config{DB: e.db, Version: "v", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ExportSink: sink})
	if err != nil {
		t.Fatal(err)
	}
	defer closer2.Close()
	ts2 := httptest.NewServer(h2)
	defer ts2.Close()
	cli2 := ledgerv1.NewExportServiceClient(jsonrpc.NewClient(ts2.URL+"/rpc", ts2.Client()))
	for _, f := range export.Formats {
		must(cli2.Export(e.ctx, &ledgerv1.ExportRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo, Format: string(f),
			Path: "/out/a" + f.Ext()}))
	}
	_, err = cli2.Export(e.ctx, &ledgerv1.ExportRequest{DateFrom: testdb.DateFrom, DateTo: testdb.DateTo, Format: "xlsx", Path: "/out/a.xlsx"})
	wantErr(t, err, "VALIDATION")
	if len(sink.Commits()) != len(export.Formats) {
		t.Fatalf("default writers: commits %v", sink.Commits())
	}
}

func TestExportZip(t *testing.T) {
	x := newExportEnv(t)
	plain := must(x.export(testdb.DateFrom, testdb.DateTo, "csv", "/out/jan.csv", false))
	want, _ := x.sink.File("/out/jan.csv")
	zipped := must(x.export(testdb.DateFrom, testdb.DateTo, "csv", "/out/jan.zip", true))
	archive, ok := x.sink.File("/out/jan.zip")
	if !ok || zipped.BytesWritten != int64(len(archive)) || plain.Transactions != zipped.Transactions {
		t.Fatalf("zip response %+v, %d bytes", zipped, len(archive))
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "jan.csv" || zr.File[0].Method != zip.Deflate {
		t.Fatalf("archive entries: %+v", zr.File)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, want) {
		t.Fatal("zip content differs from plain export")
	}
	// ods в архиве: имя внутри по формату
	must(x.export(testdb.DateFrom, testdb.DateTo, "ods", "/out/book.zip", true))
	a2, _ := x.sink.File("/out/book.zip")
	zr, _ = zip.NewReader(bytes.NewReader(a2), int64(len(a2)))
	if len(zr.File) != 1 || zr.File[0].Name != "book.ods" {
		t.Fatalf("ods entry %+v", zr.File)
	}
}

func TestExportCommitAbort(t *testing.T) {
	x := newExportEnv(t)
	x.sink.Put("/out/a.json", []byte("previous"))

	// успех: Commit, содержимое заменено
	must(x.export(testdb.DateFrom, testdb.DateTo, "json", "/out/a.json", false))
	if got := x.sink.Commits(); len(got) != 1 || len(x.sink.Aborts()) != 0 {
		t.Fatalf("commits %v aborts %v", got, x.sink.Aborts())
	}
	if b, _ := x.sink.File("/out/a.json"); !strings.HasPrefix(string(b), "FAKE\n") {
		t.Fatalf("content %q", b)
	}

	// ошибка писателя: Abort без Commit, прежнее содержимое не изменено
	x.sink.Put("/out/b.json", []byte("previous"))
	x.fake.err, x.fake.failAt = errors.New("writer broke"), 2
	_, err := x.export(testdb.DateFrom, testdb.DateTo, "json", "/out/b.json", false)
	if err == nil || errName(err) == "EXPORT_WRITE_FAILED" || errName(err) == "VALIDATION" {
		t.Fatalf("writer error: %v", err)
	}
	x.fake.err, x.fake.failAt = nil, 0
	if got := x.sink.Aborts(); len(got) != 1 || got[0] != "/out/b.json" || len(x.sink.Commits()) != 1 {
		t.Fatalf("after writer error: commits %v aborts %v", x.sink.Commits(), got)
	}
	if b, _ := x.sink.File("/out/b.json"); string(b) != "previous" {
		t.Fatalf("previous content changed: %q", b)
	}
}

func TestExportSinkFailures(t *testing.T) {
	x := newExportEnv(t)
	x.sink.Put("/out/a.json", []byte("previous"))
	req := func() error {
		_, err := x.export(testdb.DateFrom, testdb.DateTo, "json", "/out/a.json", false)
		return err
	}

	for name, set := range map[string]func(){
		"create": func() { x.sink.CreateErr = errors.New("permission denied") },
		"write":  func() { x.sink.WriteErr = errors.New("no space left on device") },
		"commit": func() { x.sink.CommitErr = errors.New("rename failed") },
	} {
		x.sink.CreateErr, x.sink.WriteErr, x.sink.CommitErr = nil, nil, nil
		set()
		wantErr(t, req(), "EXPORT_WRITE_FAILED")
		if b, _ := x.sink.File("/out/a.json"); string(b) != "previous" {
			t.Fatalf("%s: previous content changed: %q", name, b)
		}
	}
	// zip: ошибка записи архива тоже EXPORT_WRITE_FAILED
	x.sink.CreateErr, x.sink.WriteErr, x.sink.CommitErr = nil, errors.New("no space"), nil
	_, err := x.export(testdb.DateFrom, testdb.DateTo, "json", "/out/a.zip", true)
	wantErr(t, err, "EXPORT_WRITE_FAILED")
	if len(x.sink.Commits()) != 0 {
		t.Fatalf("commits after failures: %v", x.sink.Commits())
	}
}

func TestExportContextCancel(t *testing.T) {
	x := newExportEnv(t)
	x.sink.Put("/out/a.json", []byte("previous"))
	ctx, cancel := context.WithCancel(x.ctx)
	defer cancel()
	x.fake.onTxn = func(n int) {
		if n == 3 {
			cancel()
		}
	}
	// отмена посреди потока (запрос напрямую, без транспорта): источник отдаёт ctx.Err(), Abort без Commit
	reg := export.Registry{export.FormatJSON: x.fake}
	q := queries.NewExporter(sqlite.NewUnitOfWork(x.db), shared.FixedClock(20261027143005), x.sink, reg, "v")
	_, err := q.Export(ctx, 20260101, 20271231, export.FormatJSON, "/out/a.json", false)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled export: %v", err)
	}
	if len(x.sink.Commits()) != 0 || len(x.sink.Aborts()) != 1 {
		t.Fatalf("commits %v aborts %v", x.sink.Commits(), x.sink.Aborts())
	}
	if b, _ := x.sink.File("/out/a.json"); string(b) != "previous" {
		t.Fatalf("previous content changed: %q", b)
	}
	if len(x.fake.txns) != 3 {
		t.Fatalf("stream continued after cancel: %d", len(x.fake.txns))
	}
}

// Экспорт до System.Init отклоняется как остальные сценарии.
func TestExportNotInitialized(t *testing.T) {
	e := newEnv(t)
	sink := memsink.New()
	reg := export.Registry{}
	reg.Register(export.FormatJSON, &fakeWriter{})
	h, closer, err := server.New(server.Config{DB: e.db, Version: "v", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ExportSink: sink, ExportWriters: reg})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	ts := httptest.NewServer(h)
	defer ts.Close()
	cli := ledgerv1.NewExportServiceClient(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
	_, err = cli.Export(e.ctx, &ledgerv1.ExportRequest{DateFrom: 20260101, DateTo: 20260131, Format: "json", Path: "/out/a.json"})
	wantErr(t, err, "NOT_INITIALIZED")
	if len(sink.Commits()) != 0 || len(sink.Aborts()) != 1 {
		t.Fatalf("commits %v aborts %v", sink.Commits(), sink.Aborts())
	}
}
