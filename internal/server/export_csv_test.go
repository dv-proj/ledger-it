package server_test

import (
	"bytes"
	"encoding/csv"
	"io"
	"log/slog"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	infraexport "github.com/dv-proj/ledger-it/internal/infra/export"
	"github.com/dv-proj/ledger-it/internal/infra/export/memsink"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Экспорт, CSV-писатель: формат файла, колонки, значения, заголовки по языку UI.

const csvPath = "/out/ops.csv"

// newCSVEnv — копия demo-БД, сервер с приёмником в памяти и настоящим CSV-писателем (язык UI uiLang).
func newCSVEnv(t *testing.T, uiLang string) *exportEnv {
	t.Helper()
	e := newDemoEnv(t)
	x := &exportEnv{env: e, sink: memsink.New()}
	reg := export.Registry{}
	reg.Register(export.FormatCSV, infraexport.NewCSV(infraexport.NewTranslate(uiLang)))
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

// csvFile — разобранный CSV: сырой файл, блок сведений, заголовок и строки данных.
type csvFile struct {
	raw    []byte
	info   map[string]string
	header []string
	rows   [][]string
}

func parseCSV(t *testing.T, raw []byte) csvFile {
	t.Helper()
	f := csvFile{raw: raw, info: map[string]string{}}
	if !bytes.HasPrefix(raw, []byte("\xef\xbb\xbf")) {
		t.Fatal("no BOM")
	}
	body := raw[3:]
	// блок сведений: строки "# ключ;значение", затем пустая строка
	rest := body
	for bytes.HasPrefix(rest, []byte("# ")) {
		i := bytes.Index(rest, []byte("\r\n"))
		kv := strings.SplitN(string(rest[2:i]), ";", 2)
		f.info[kv[0]] = kv[1]
		rest = rest[i+2:]
	}
	if !bytes.HasPrefix(rest, []byte("\r\n")) {
		t.Fatalf("no blank line after info block: %.60q", rest)
	}
	// все переводы строк между записями — CRLF
	if bytes.Contains(bytes.ReplaceAll(body, []byte("\r\n"), nil), []byte("\n")) {
		t.Fatal("bare LF in file")
	}
	r := csv.NewReader(bytes.NewReader(body))
	r.Comma, r.Comment = ';', '#'
	recs, err := r.ReadAll() // ReadAll проверяет одинаковое число полей во всех записях
	if err != nil {
		t.Fatal(err)
	}
	f.header, f.rows = recs[0], recs[1:]
	return f
}

func (f csvFile) col(t *testing.T, name string) int {
	t.Helper()
	for i, c := range infraexport.Columns {
		if c == name {
			return i
		}
	}
	t.Fatalf("no column %s", name)
	return -1
}

// decimalToUnits разбирает десятичную запись обратно в мин. единицы; возвращает и число знаков.
func decimalToUnits(t *testing.T, s string) (units int64, scale int) {
	t.Helper()
	whole, frac, _ := strings.Cut(s, ".")
	scale = len(frac)
	v, err := strconv.ParseInt(strings.Replace(whole, "-", "", 1)+frac, 10, 64)
	if err != nil {
		t.Fatalf("decimal %q: %v", s, err)
	}
	if strings.HasPrefix(s, "-") {
		v = -v
	}
	return v, scale
}

func TestExportCSV(t *testing.T) {
	x := newCSVEnv(t, "EN_us")
	card, other := x.byCode("ASSET|MONEY|CARD").Id, x.byCode("INCOME|OTHER").Id
	// черновик со спецсимволами в описании и проведённая операция с ними же в примечании
	tricky := "a;b\nc \"q\""
	must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 2, SaveDraft: true,
		Description: tricky}, ToAccountId: card, IncomeAccountId: other, Amount: 70_000}))
	must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 3, Description: "posted",
		LineMemos: []string{tricky}}, ToAccountId: card, IncomeAccountId: other, Amount: 70_001}))

	const from, to = int32(20260101), int32(20271231)
	want := x.journal(from, to)
	resp := must(x.export(from, to, "csv", csvPath, false))
	raw, ok := x.sink.File(csvPath)
	if !ok || resp.BytesWritten != int64(len(raw)) {
		t.Fatalf("file: ok=%v bytes=%d/%d", ok, resp.BytesWritten, len(raw))
	}
	f := parseCSV(t, raw)

	// сведения: ключи технические, версии равны System.Version
	ver := must(x.sys.Version(x.ctx, &ledgerv1.Empty{}))
	if f.info["app_version"] != "v-test" || f.info["schema_version"] != strconv.Itoa(int(ver.SchemaVersion)) ||
		f.info["export_format_version"] != "1" || f.info["exported_at"] != "2026-10-27 14:30:05" ||
		f.info["date_from"] != "2026-01-01" || f.info["date_to"] != "2027-12-31" || f.info["language"] != "EN_us" ||
		f.info["base_commodity_code"] != resp.Info.BaseCommodityCode || len(f.info) != 8 {
		t.Fatalf("info %v", f.info)
	}
	if _, err := time.Parse(time.DateTime, f.info["exported_at"]); err != nil {
		t.Fatal(err)
	}

	// число колонок и строк: проводки + черновики + заголовок
	if len(f.header) != len(infraexport.Columns) || len(infraexport.Columns) != 35 {
		t.Fatalf("columns %d", len(f.header))
	}
	n := 0
	for _, tx := range want {
		n += max(len(tx.Postings), 1)
	}
	if len(f.rows) != n {
		t.Fatalf("rows %d want %d", len(f.rows), n)
	}

	// справочники для проверки пар код/имя
	names := map[string]map[string]string{}
	for _, tb := range []string{"transaction_kinds", "operation_types", "account_types", "account_roles", "period_statuses"} {
		names[tb] = map[string]string{}
		for _, it := range must(x.dict.ListKinds(x.ctx, &ledgerv1.ListKindsRequest{Table: tb})).Items {
			names[tb][it.Code] = it.Name
		}
	}
	accs := map[int64]*ledgerv1.Account{}
	for _, a := range must(x.acc.List(x.ctx, &ledgerv1.ListAccountsRequest{IncludeClosed: true, IncludeGroups: true})).Items {
		accs[a.Id] = a
	}
	c := func(row []string, name string) string { return row[f.col(t, name)] }
	scales := map[string]int{}
	i := 0
	sawTricky, sawDraft := 0, 0
	for _, tx := range want {
		lines := max(len(tx.Postings), 1)
		for k := 0; k < lines; k++ {
			row := f.rows[i]
			i++
			if c(row, "txn_id") != strconv.FormatInt(tx.Id, 10) || c(row, "kind_code") != tx.Kind ||
				c(row, "kind_name") != names["transaction_kinds"][tx.Kind] ||
				c(row, "operation_type_code") != tx.OperationType ||
				c(row, "operation_type_name") != names["operation_types"][tx.OperationType] ||
				c(row, "description") != tx.Description || c(row, "idempotency_key") != tx.IdempotencyKey {
				t.Fatalf("txn %d header row %v", tx.Id, row)
			}
			d, err := time.Parse(time.DateOnly, c(row, "date"))
			if err != nil || d.Format("20060102") != strconv.Itoa(int(tx.Date)) {
				t.Fatalf("txn %d date %q", tx.Id, c(row, "date"))
			}
			if _, err := time.Parse(time.DateTime, c(row, "created_at")); err != nil {
				t.Fatalf("created_at %q", c(row, "created_at"))
			}
			if (c(row, "reverses_txn_id") == "") != (tx.ReversesTxnId == 0) {
				t.Fatalf("reverses %q vs %d", c(row, "reverses_txn_id"), tx.ReversesTxnId)
			}
			if c(row, "is_draft") != map[bool]string{true: "1", false: "0"}[tx.IsDraft] {
				t.Fatalf("is_draft %q", c(row, "is_draft"))
			}
			if c(row, "period_id") != "" {
				if c(row, "period_status_name") != names["period_statuses"][c(row, "period_status_code")] ||
					c(row, "period_date_from") == "" || c(row, "period_date_to") == "" {
					t.Fatalf("period cells %v", row[15:20])
				}
			}
			if tx.Description == tricky {
				sawTricky++
			}
			if len(tx.Postings) == 0 {
				sawDraft++
				for _, v := range row[infraexport.PostingFrom:] {
					if v != "" {
						t.Fatalf("draft row has posting cells: %v", row)
					}
				}
				continue
			}
			p := tx.Postings[k]
			a := accs[p.AccountId]
			if c(row, "line_no") != strconv.Itoa(int(p.LineNo)) || c(row, "account_id") != strconv.FormatInt(a.Id, 10) ||
				c(row, "account_full_code") != a.DisplayCode || c(row, "account_name") != a.Name ||
				c(row, "account_type_code") != a.Type || c(row, "account_type_name") != names["account_types"][a.Type] ||
				c(row, "account_role_code") != a.Role || c(row, "account_role_name") != names["account_roles"][a.Role] ||
				c(row, "memo") != p.Memo || c(row, "commodity_code") == "" || c(row, "commodity_name") == "" {
				t.Fatalf("posting row %v want account %+v", row, a)
			}
			if p.Memo == tricky {
				sawTricky++
			}
			// суммы разбираются обратно в мин. единицы; scale един для commodity (qty) и базовой валюты (value)
			q, qs := decimalToUnits(t, c(row, "qty"))
			v, vs := decimalToUnits(t, c(row, "value"))
			if q != p.Qty || v != p.Value {
				t.Fatalf("txn %d line %d: qty %q value %q want %d %d", tx.Id, p.LineNo, c(row, "qty"), c(row, "value"), p.Qty, p.Value)
			}
			if s, ok := scales[c(row, "commodity_code")]; ok && s != qs {
				t.Fatalf("commodity %s scale %d vs %d", c(row, "commodity_code"), s, qs)
			}
			scales[c(row, "commodity_code")] = qs
			if s, ok := scales["\x00base"]; ok && s != vs {
				t.Fatalf("value scale %d vs %d", s, vs)
			}
			scales["\x00base"] = vs
		}
	}
	if sawTricky < 2 || sawDraft == 0 {
		t.Fatalf("tricky=%d drafts=%d", sawTricky, sawDraft)
	}
	if !bytes.Contains(raw, []byte("\"a;b\r\nc \"\"q\"\"\"")) {
		t.Fatal("field with ';' and newline is not RFC 4180 escaped")
	}
}

func TestExportCSVHeadersByLanguage(t *testing.T) {
	heads := map[string][]string{}
	for _, lang := range []string{"EN_us", "RU_ru"} {
		x := newCSVEnv(t, lang)
		must(x.export(testdb.DateFrom, testdb.DateTo, "csv", csvPath, false))
		raw, _ := x.sink.File(csvPath)
		heads[lang] = parseCSV(t, raw).header
		for i, h := range heads[lang] {
			if h == "" || strings.HasPrefix(h, infraexport.ColumnKeyPrefix) {
				t.Fatalf("%s: column %s has no translation: %q", lang, infraexport.Columns[i], h)
			}
		}
	}
	if heads["EN_us"][0] != "Transaction ID" || heads["RU_ru"][0] != "ID операции" || heads["EN_us"][1] == heads["RU_ru"][1] {
		t.Fatalf("headers: %v / %v", heads["EN_us"][:2], heads["RU_ru"][:2])
	}
}
