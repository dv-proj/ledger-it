package server_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"slices"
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

// Экспорт, ODS-писатель: пакет, листы по периодам, строки, значения, справочники, диапазоны, формулы, перенос листов.

const (
	odsPath  = "/out/book.ods"
	odsMime  = "application/vnd.oasis.opendocument.spreadsheet"
	odsClock = 20261115120000 // «сегодня» testdb: октябрь закрыт, ноябрь открыт и текущий
)

// odsDictSheetsEN — листы справочников в порядке ТЗ §4.2 (EN_us).
var odsDictSheetsEN = []string{"Accounts", "Commodities", "Counterparties", "Counterparty kinds", "Warehouses", "Periods",
	"Transaction kinds", "Operation types", "Account types", "Account roles", "Period statuses"}

// newODSEnv — копия demo-БД, сервер с приёмником в памяти и ODS-писателем (язык UI uiLang, предел строк листа limit; 0 — по умолчанию).
func newODSEnv(t *testing.T, uiLang string, limit int) *exportEnv {
	t.Helper()
	e := newDemoEnv(t)
	x := &exportEnv{env: e, sink: memsink.New()}
	w := infraexport.NewODS(infraexport.NewTranslate(uiLang))
	if limit > 0 {
		w = w.WithRowLimit(limit)
	}
	reg := export.Registry{}
	reg.Register(export.FormatODS, w)
	h, closer, err := server.New(server.Config{DB: e.db, Version: "v-test", Clock: shared.FixedClock(odsClock),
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

// odsCell — разобранная ячейка (атрибуты office:/table: и текст абзацев через "\n").
type odsCell struct {
	typ, value, date, boolean, str, formula, style, valid, text string
}

// val — значение ячейки для сравнения ключей: число — office:value, строка — string-value или текст.
func (c odsCell) val() string {
	switch {
	case c.typ == "float":
		return c.value
	case c.str != "":
		return c.str
	}
	return c.text
}

type odsSheet struct {
	name string
	rows [][]odsCell
}

// cell возвращает ячейку строки r (с 0) колонки col; за концом строки — пустая.
func (s *odsSheet) cell(r, col int) odsCell {
	if col < len(s.rows[r]) {
		return s.rows[r][col]
	}
	return odsCell{}
}

type odsDoc struct {
	raw       []byte
	zip       *zip.Reader
	entries   map[string][]byte
	sheets    []*odsSheet
	ranges    map[string]string // именованный диапазон → адрес
	valids    map[string]string // проверка → условие
	dbTargets []string          // адреса автофильтров
	styles    map[string]bool   // имена стилей content.xml
	meta      map[string]string // пользовательские свойства meta.xml
	generator string
}

func (d *odsDoc) sheet(t *testing.T, name string) *odsSheet {
	t.Helper()
	for _, s := range d.sheets {
		if s.name == name {
			return s
		}
	}
	t.Fatalf("no sheet %q", name)
	return nil
}

var reRange = regexp.MustCompile(`^\$'((?:[^']|'')+)'\.\$([A-Z]+)\$(\d+):\.\$([A-Z]+)\$(\d+)$`)

// rangeValues — значения ячеек именованного диапазона (одна колонка).
func (d *odsDoc) rangeValues(t *testing.T, name string) []string {
	t.Helper()
	m := reRange.FindStringSubmatch(d.ranges[name])
	if m == nil || m[2] != m[4] {
		t.Fatalf("range %s address %q", name, d.ranges[name])
	}
	s := d.sheet(t, strings.ReplaceAll(m[1], "''", "'"))
	col := letterIndex(m[2])
	from, _ := strconv.Atoi(m[3])
	to, _ := strconv.Atoi(m[5])
	var res []string
	for r := from - 1; r < to && r < len(s.rows); r++ {
		res = append(res, s.cell(r, col).val())
	}
	return res
}

func letterIndex(s string) int {
	n := 0
	for _, c := range s {
		n = n*26 + int(c-'A'+1)
	}
	return n - 1
}

var (
	reIndex = regexp.MustCompile(`^INDEX\((\w+);MATCH\((.*);(\w+);0\)\)$`)
	reRef   = regexp.MustCompile(`^\[\.\$([A-Z]+)(\d+)\]$`)
)

// eval вычисляет формулу подстановки INDEX/MATCH (с вложением) по именованным диапазонам документа.
func (d *odsDoc) eval(t *testing.T, s *odsSheet, expr string) string {
	t.Helper()
	if m := reRef.FindStringSubmatch(expr); m != nil {
		r, _ := strconv.Atoi(m[2])
		return s.cell(r-1, letterIndex(m[1])).val()
	}
	m := reIndex.FindStringSubmatch(expr)
	if m == nil {
		t.Fatalf("formula %q", expr)
	}
	key := d.eval(t, s, m[2])
	keys, names := d.rangeValues(t, m[3]), d.rangeValues(t, m[1])
	i := slices.Index(keys, key)
	if i < 0 || i >= len(names) {
		t.Fatalf("formula %q: key %q not found in %s", expr, key, m[3])
	}
	return names[i]
}

func attrMap(e xml.StartElement) map[string]string {
	m := make(map[string]string, len(e.Attr))
	for _, a := range e.Attr {
		m[a.Name.Local] = a.Value
	}
	return m
}

// wellFormed разбирает XML целиком (строгий режим encoding/xml).
func wellFormed(t *testing.T, name string, b []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		if _, err := dec.Token(); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatalf("%s: not well-formed: %v", name, err)
		}
	}
}

func parseODS(t *testing.T, raw []byte) *odsDoc {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	d := &odsDoc{raw: raw, zip: zr, entries: map[string][]byte{}, ranges: map[string]string{}, valids: map[string]string{},
		styles: map[string]bool{}, meta: map[string]string{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		d.entries[f.Name], _ = io.ReadAll(rc)
		rc.Close()
		if strings.HasSuffix(f.Name, ".xml") {
			wellFormed(t, f.Name, d.entries[f.Name])
		}
	}
	d.parseMeta(t)
	d.parseContent(t)
	return d
}

func (d *odsDoc) parseMeta(t *testing.T) {
	dec := xml.NewDecoder(bytes.NewReader(d.entries["meta.xml"]))
	var key string
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			key = e.Name.Local
			if key == "user-defined" {
				key = "user:" + attrMap(e)["name"]
			}
		case xml.CharData:
			if key == "generator" {
				d.generator += string(e)
			} else if strings.HasPrefix(key, "user:") {
				d.meta[strings.TrimPrefix(key, "user:")] += string(e)
			}
		case xml.EndElement:
			key = ""
		}
	}
}

func (d *odsDoc) parseContent(t *testing.T) {
	dec := xml.NewDecoder(bytes.NewReader(d.entries["content.xml"]))
	var (
		sheet *odsSheet
		cur   *odsCell
		rep   int
		paras int
		inP   bool
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			a := attrMap(e)
			switch e.Name.Local {
			case "style", "number-style", "date-style", "boolean-style":
				d.styles[a["name"]] = true
			case "content-validation":
				d.valids[a["name"]] = a["condition"]
			case "named-range":
				d.ranges[a["name"]] = a["cell-range-address"]
			case "database-range":
				if a["display-filter-buttons"] == "true" {
					d.dbTargets = append(d.dbTargets, a["target-range-address"])
				}
			case "table":
				sheet = &odsSheet{name: a["name"]}
				d.sheets = append(d.sheets, sheet)
			case "table-row":
				sheet.rows = append(sheet.rows, nil)
			case "table-cell":
				cur = &odsCell{typ: a["value-type"], value: a["value"], date: a["date-value"], boolean: a["boolean-value"],
					str: a["string-value"], formula: a["formula"], style: a["style-name"], valid: a["content-validation-name"]}
				rep, paras = 1, 0
				if n := a["number-columns-repeated"]; n != "" {
					rep, _ = strconv.Atoi(n)
				}
			case "p":
				if paras > 0 {
					cur.text += "\n"
				}
				paras++
				inP = true
			case "s":
				n := 1
				if c := a["c"]; c != "" {
					n, _ = strconv.Atoi(c)
				}
				cur.text += strings.Repeat(" ", n)
			case "tab":
				cur.text += "\t"
			}
		case xml.CharData:
			if inP && cur != nil {
				cur.text += string(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "p":
				inP = false
			case "table-cell":
				row := &sheet.rows[len(sheet.rows)-1]
				for range rep {
					*row = append(*row, *cur)
				}
				cur = nil
			}
		}
	}
}

// opsSheets — листы операций: между Info и листами справочников.
func (d *odsDoc) opsSheets(t *testing.T) []*odsSheet {
	t.Helper()
	if len(d.sheets) < 1+len(odsDictSheetsEN) {
		t.Fatalf("sheets %d", len(d.sheets))
	}
	return d.sheets[1 : len(d.sheets)-len(odsDictSheetsEN)]
}

func (x *exportEnv) exportODS(from, to int32) *odsDoc {
	x.t.Helper()
	resp := must(x.export(from, to, "ods", odsPath, false))
	raw, ok := x.sink.File(odsPath)
	if !ok || resp.BytesWritten != int64(len(raw)) {
		x.t.Fatalf("file: ok=%v bytes=%d/%d", ok, resp.BytesWritten, len(raw))
	}
	return parseODS(x.t, raw)
}

// periodSheetNames — ожидаемые имена листов операций: периоды с операциями по порядку потока.
func (x *exportEnv) periodSheetNames(txns []*ledgerv1.Transaction, current, noPeriod string) []string {
	ps := must(x.per.List(x.ctx, &ledgerv1.Empty{})).Items
	var names []string
	for _, tx := range txns {
		n := noPeriod
		for _, p := range ps {
			if tx.Date < p.DateFrom || tx.Date > p.DateTo {
				continue
			}
			n = export.DateString(shared.Date(p.DateFrom)) + " — " + export.DateString(shared.Date(p.DateTo))
			if p.Status == "open" && p.DateFrom <= odsClock/1_000_000 && odsClock/1_000_000 <= p.DateTo {
				n = current + " " + n
			}
		}
		if len(names) == 0 || names[len(names)-1] != n {
			names = append(names, n)
		}
	}
	return names
}

// openNovember создаёт открытый текущий период (ноябрь; в demo-БД закрыт только октябрь).
func (x *exportEnv) openNovember() {
	x.t.Helper()
	must(x.per.Create(x.ctx, &ledgerv1.CreatePeriodRequest{DateFrom: testdb.NextMonth, DateTo: testdb.NextMonth + 29}))
}

func colIdx(t *testing.T, name string) int {
	t.Helper()
	i := slices.Index(infraexport.Columns, name)
	if i < 0 {
		t.Fatalf("no column %s", name)
	}
	return i
}

func TestExportODS(t *testing.T) {
	x := newODSEnv(t, "EN_us", 0)
	x.openNovember()
	card, other := x.byCode("ASSET|MONEY|CARD").Id, x.byCode("INCOME|OTHER").Id
	tricky := "  a  b\tc\nline <2> & \"q\" "
	must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 2, SaveDraft: true,
		Description: tricky}, ToAccountId: card, IncomeAccountId: other, Amount: 70_000}))
	must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 3, Description: "posted",
		LineMemos: []string{tricky}}, ToAccountId: card, IncomeAccountId: other, Amount: 70_001}))
	// операция вне периодов (декабрь) — отдельный лист «No period»
	must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: 20261210, Description: "december"},
		ToAccountId: card, IncomeAccountId: other, Amount: 1_005}))

	const from, to = int32(20260101), int32(20271231)
	want := x.journal(from, to)
	d := x.exportODS(from, to)

	// пакет: mimetype первым, без сжатия и дескриптора; остальные части на месте
	f0 := d.zip.File[0]
	if f0.Name != "mimetype" || f0.Method != zip.Store || f0.Flags&0x8 != 0 || len(f0.Extra) != 0 ||
		string(d.raw[30:38]) != "mimetype" || string(d.raw[38:38+len(odsMime)]) != odsMime {
		t.Fatalf("mimetype entry %+v", f0.FileHeader)
	}
	for _, p := range []string{"META-INF/manifest.xml", "meta.xml", "styles.xml", "content.xml", "settings.xml"} {
		if _, ok := d.entries[p]; !ok {
			t.Fatalf("no %s", p)
		}
		if p != "META-INF/manifest.xml" && !bytes.Contains(d.entries["META-INF/manifest.xml"], []byte(`full-path="`+p+`"`)) {
			t.Fatalf("manifest misses %s", p)
		}
	}

	// сведения: meta.xml и лист Info равны System.Version
	ver := must(x.sys.Version(x.ctx, &ledgerv1.Empty{}))
	sv := strconv.Itoa(int(ver.SchemaVersion))
	if !strings.HasPrefix(d.generator, "Ledger It") || d.meta["LedgerIt.AppVersion"] != "v-test" ||
		d.meta["LedgerIt.SchemaVersion"] != sv || d.meta["LedgerIt.ExportFormatVersion"] != "1" {
		t.Fatalf("meta: generator %q, props %v", d.generator, d.meta)
	}
	info := d.sheets[0]
	if info.name != "Info" {
		t.Fatalf("first sheet %q", info.name)
	}
	iv := map[string]odsCell{}
	for _, r := range info.rows[1:] {
		iv[r[0].text] = r[2]
	}
	if iv["app_version"].text != "v-test" || iv["schema_version"].typ != "float" || iv["schema_version"].value != sv ||
		iv["export_format_version"].value != "1" || iv["exported_at"].typ != "date" ||
		iv["exported_at"].date != "2026-11-15T12:00:00" || iv["date_from"].date != "2026-01-01" ||
		iv["date_to"].date != "2027-12-31" || iv["language"].text != "EN_us" || len(iv) != 8 {
		t.Fatalf("info sheet %+v", iv)
	}

	// листы: Info, периоды с операциями (закрытый — один лист, текущий помечен), справочники по ТЗ §4.2
	ops := d.opsSheets(t)
	var names []string
	for _, s := range ops {
		names = append(names, s.name)
	}
	wantNames := x.periodSheetNames(want, "Current", "No period")
	if !slices.Equal(names, wantNames) || len(names) != 3 || names[1] != "Current 2026-11-01 — 2026-11-30" || names[2] != "No period" {
		t.Fatalf("operation sheets %q, want %q", names, wantNames)
	}
	for i, n := range odsDictSheetsEN {
		if s := d.sheets[len(d.sheets)-len(odsDictSheetsEN)+i]; s.name != n {
			t.Fatalf("dictionary sheet %d: %q want %q", i, s.name, n)
		}
	}
	for _, s := range d.sheets {
		if len([]rune(s.name)) > 31 || strings.ContainsAny(s.name, `:\/?*[]`) {
			t.Fatalf("bad sheet name %q", s.name)
		}
	}

	// строки = проводки + черновики; шапка операции повторена в каждой строке
	var rows [][]odsCell
	var rowSheet []*odsSheet
	var rowNo []int
	for _, s := range ops {
		if len(s.rows) == 0 || s.rows[0][0].text != "Transaction ID" || len(s.rows[0]) != len(infraexport.Columns) {
			t.Fatalf("sheet %s header %+v", s.name, s.rows)
		}
		for i, r := range s.rows[1:] {
			rows, rowSheet, rowNo = append(rows, r), append(rowSheet, s), append(rowNo, i+1)
		}
	}
	n := 0
	for _, tx := range want {
		n += max(len(tx.Postings), 1)
	}
	if len(rows) != n {
		t.Fatalf("rows %d want %d", len(rows), n)
	}

	names2 := map[string]map[string]string{}
	for _, tb := range []string{"transaction_kinds", "operation_types", "account_types", "account_roles", "period_statuses"} {
		names2[tb] = map[string]string{}
		for _, it := range must(x.dict.ListKinds(x.ctx, &ledgerv1.ListKindsRequest{Table: tb})).Items {
			names2[tb][it.Code] = it.Name
		}
	}
	accs := map[int64]*ledgerv1.Account{}
	for _, a := range must(x.acc.List(x.ctx, &ledgerv1.ListAccountsRequest{IncludeClosed: true, IncludeGroups: true})).Items {
		accs[a.Id] = a
	}
	keyCols := map[string]string{"kind_code": "val_transaction_kinds_code", "operation_type_code": "val_operation_types_code",
		"counterparty_code": "val_counterparties_code", "period_id": "val_periods_id", "period_status_code": "val_period_statuses_code",
		"account_id": "val_accounts_id", "account_type_code": "val_account_types_code", "account_role_code": "val_account_roles_code",
		"commodity_code": "val_commodities_code", "posting_counterparty_code": "val_counterparties_code"}
	c := func(i int, name string) odsCell { return rowSheet[i].cell(rowNo[i], colIdx(t, name)) }
	i, formulas, drafts, sawTricky := 0, 0, 0, 0
	for _, tx := range want {
		for k := range max(len(tx.Postings), 1) {
			if c(i, "txn_id").typ != "float" || c(i, "txn_id").value != strconv.FormatInt(tx.Id, 10) ||
				c(i, "description").text != tx.Description || c(i, "kind_code").text != tx.Kind ||
				c(i, "kind_name").str != names2["transaction_kinds"][tx.Kind] ||
				c(i, "operation_type_name").str != names2["operation_types"][tx.OperationType] {
				t.Fatalf("txn %d row %d header %+v", tx.Id, k, rows[i][:10])
			}
			if dt, err := time.Parse(time.DateOnly, c(i, "date").date); err != nil || c(i, "date").typ != "date" ||
				dt.Format("20060102") != strconv.Itoa(int(tx.Date)) {
				t.Fatalf("txn %d date %+v", tx.Id, c(i, "date"))
			}
			if _, err := time.Parse(export.LayoutISODateTime, c(i, "created_at").date); err != nil || c(i, "created_at").style != "ceDT" {
				t.Fatalf("created_at %+v", c(i, "created_at"))
			}
			if b := c(i, "is_draft"); b.typ != "boolean" || b.boolean != strconv.FormatBool(tx.IsDraft) {
				t.Fatalf("is_draft %+v", b)
			}
			if tx.Description == tricky {
				sawTricky++
			}
			for kc, v := range keyCols {
				if cc := c(i, kc); cc.typ != "" && cc.valid != v {
					t.Fatalf("key column %s validation %q want %q", kc, cc.valid, v)
				}
			}
			// формулы: кэш = вычисление по диапазонам справочников, стиль формул
			for col := range infraexport.Columns {
				cc := rowSheet[i].cell(rowNo[i], col)
				if cc.formula == "" {
					continue
				}
				formulas++
				expr, ok := strings.CutPrefix(cc.formula, "of:=")
				if !ok || cc.typ != "string" || cc.str == "" || cc.text != cc.str || cc.style != "ceF" {
					t.Fatalf("formula cell %+v", cc)
				}
				if got := d.eval(t, rowSheet[i], expr); got != cc.str {
					t.Fatalf("formula %s = %q, cached %q", expr, got, cc.str)
				}
			}
			if len(tx.Postings) == 0 {
				drafts++
				for col := infraexport.PostingFrom; col < len(infraexport.Columns); col++ {
					if rowSheet[i].cell(rowNo[i], col).typ != "" {
						t.Fatalf("draft row has posting cells: %+v", rows[i])
					}
				}
				i++
				continue
			}
			p := tx.Postings[k]
			a := accs[p.AccountId]
			if c(i, "account_id").value != strconv.FormatInt(a.Id, 10) || c(i, "account_name").str != a.Name ||
				!strings.Contains(c(i, "account_name").formula, "dict_accounts_name") ||
				c(i, "account_full_code").text != a.DisplayCode || c(i, "account_type_name").str != names2["account_types"][a.Type] ||
				c(i, "account_role_name").str != names2["account_roles"][a.Role] || c(i, "memo").text != p.Memo ||
				c(i, "line_no").value != strconv.Itoa(int(p.LineNo)) {
				t.Fatalf("posting row %+v want account %+v", rows[i][20:], a)
			}
			if p.Memo == tricky {
				sawTricky++
			}
			// суммы: float, office:value — точная десятичная запись, стиль по числу знаков
			for _, pair := range []struct {
				col  string
				want int64
			}{{"qty", p.Qty}, {"value", p.Value}} {
				cc := c(i, pair.col)
				u, scale := decimalToUnits(t, cc.value)
				if cc.typ != "float" || u != pair.want || cc.style != "ceN"+strconv.Itoa(scale) || cc.text != cc.value {
					t.Fatalf("txn %d %s cell %+v want %d", tx.Id, pair.col, cc, pair.want)
				}
			}
			i++
		}
	}
	if formulas == 0 || drafts == 0 || sawTricky < 2 {
		t.Fatalf("formulas %d drafts %d tricky %d", formulas, drafts, sawTricky)
	}

	// стили, на которые ссылаются ячейки, объявлены
	for _, s := range d.sheets {
		for _, r := range s.rows {
			for _, cc := range r {
				if cc.style != "" && !d.styles[cc.style] {
					t.Fatalf("sheet %s: undeclared style %q", s.name, cc.style)
				}
			}
		}
	}

	// именованные диапазоны указывают на колонки справочников; проверки — на те же диапазоны
	accIDs := d.rangeValues(t, "dict_accounts_id")
	accNames := d.rangeValues(t, "dict_accounts_name")
	if len(accIDs) != len(accs) || len(accNames) != len(accs) {
		t.Fatalf("accounts ranges %d/%d want %d", len(accIDs), len(accNames), len(accs))
	}
	for j, id := range accIDs {
		v, _ := strconv.ParseInt(id, 10, 64)
		if accs[v] == nil || accs[v].Name != accNames[j] {
			t.Fatalf("accounts range row %d: %s %q", j, id, accNames[j])
		}
	}
	for _, r := range []string{"dict_accounts_id", "dict_accounts_name", "dict_commodities_id", "dict_commodities_code",
		"dict_commodities_name", "dict_counterparties_code", "dict_counterparties_name", "dict_counterparties_kind_id",
		"dict_counterparty_kinds_id", "dict_counterparty_kinds_name", "dict_warehouses_code", "dict_periods_id",
		"dict_transaction_kinds_code", "dict_transaction_kinds_name", "dict_operation_types_code", "dict_account_types_name",
		"dict_account_roles_code", "dict_period_statuses_name"} {
		if d.ranges[r] == "" {
			t.Fatalf("no named range %s", r)
		}
	}
	for _, v := range keyCols {
		dict := "dict_" + strings.TrimPrefix(v, "val_")
		if cond := d.valids[v]; cond != "of:cell-content-is-in-list(["+d.ranges[dict]+"])" {
			t.Fatalf("validation %s: %q, range %q", v, cond, d.ranges[dict])
		}
	}

	// автофильтр на каждом листе операций по всей таблице; закреплённый заголовок в settings.xml
	settings := string(d.entries["settings.xml"])
	for _, s := range ops {
		q := "'" + s.name + "'"
		target := q + ".A1:" + q + ".AI" + strconv.Itoa(len(s.rows))
		if !slices.Contains(d.dbTargets, target) {
			t.Fatalf("no autofilter %s in %q", target, d.dbTargets)
		}
		if !strings.Contains(settings, `config:name="`+s.name+`"`) {
			t.Fatalf("settings misses sheet %s", s.name)
		}
	}
	if !strings.Contains(settings, `"VerticalSplitPosition" config:type="int">1<`) {
		t.Fatal("no frozen header row")
	}
}

// Перенос на лист «<имя> (2)» при пределе строк; операция не разрывается; итог строк не меняется.
func TestExportODSSheetSplit(t *testing.T) {
	const limit = 15
	x := newODSEnv(t, "EN_us", limit)
	want := x.journal(testdb.DateFrom, testdb.DateTo)
	d := x.exportODS(testdb.DateFrom, testdb.DateTo)
	ops := d.opsSheets(t)
	base := x.periodSheetNames(want, "Current", "No period")
	if len(base) != 1 || len(ops) < 3 {
		t.Fatalf("sheets %d, periods %q", len(ops), base)
	}
	total := 0
	seen := map[string]string{} // txn_id → лист
	for k, s := range ops {
		name := base[0]
		if k > 0 {
			name += " (" + strconv.Itoa(k+1) + ")"
		}
		// предел превышается только листом из одной операции (операция не разрывается)
		if s.name != name || len(s.rows) < 2 || len(s.rows) > limit && s.rows[1][0].value != s.rows[len(s.rows)-1][0].value {
			t.Fatalf("sheet %d: %q rows %d, want %q ≤ %d", k, s.name, len(s.rows), name, limit)
		}
		// следующая операция не поместилась бы: лист закрыт по пределу, а не раньше
		if k+1 < len(ops) && len(s.rows)+txnRows(ops[k+1]) <= limit {
			t.Fatalf("sheet %s closed early: %d rows + next %d ≤ %d", s.name, len(s.rows), txnRows(ops[k+1]), limit)
		}
		for _, r := range s.rows[1:] {
			id := r[0].value
			if sh, ok := seen[id]; ok && sh != s.name {
				t.Fatalf("txn %s split between %s and %s", id, sh, s.name)
			}
			seen[id] = s.name
			total++
		}
	}
	n := 0
	for _, tx := range want {
		n += max(len(tx.Postings), 1)
	}
	if total != n || len(seen) != len(want) {
		t.Fatalf("rows %d want %d, txns %d want %d", total, n, len(seen), len(want))
	}
}

// txnRows — число строк первой операции листа.
func txnRows(s *odsSheet) int {
	n := 0
	for _, r := range s.rows[1:] {
		if r[0].value != s.rows[1][0].value {
			break
		}
		n++
	}
	return n
}

// Язык UI задаёт имена листов и заголовки; пустой диапазон — валидная книга без листов операций.
func TestExportODSLanguageAndEmpty(t *testing.T) {
	x := newODSEnv(t, "RU_ru", 0)
	x.openNovember()
	card, other := x.byCode("ASSET|MONEY|CARD").Id, x.byCode("INCOME|OTHER").Id
	must(x.op.Income(x.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 3},
		ToAccountId: card, IncomeAccountId: other, Amount: 1}))
	d := x.exportODS(testdb.NextMonth, testdb.NextMonth+29)
	if d.sheets[0].name != "Сведения" || d.sheets[1].name != "Текущий 2026-11-01 — 2026-11-30" ||
		d.sheets[len(d.sheets)-1].name != "Статусы периодов" || d.sheets[len(d.sheets)-11].name != "Счета" {
		t.Fatalf("sheets %q %q %q", d.sheets[0].name, d.sheets[1].name, d.sheets[len(d.sheets)-1].name)
	}
	for _, s := range d.sheets {
		for _, h := range s.rows[0] {
			if h.text == "" || strings.HasPrefix(h.text, "export.") {
				t.Fatalf("sheet %s: untranslated header %q", s.name, h.text)
			}
		}
	}
	if h := d.sheets[1].rows[0][0].text; h != "ID операции" {
		t.Fatalf("header %q", h)
	}

	e := x.exportODS(20100101, 20100131)
	if len(e.sheets) != 1+len(odsDictSheetsEN) || len(e.opsSheets(t)) != 0 || len(e.ranges) == 0 || len(e.valids) == 0 {
		t.Fatalf("empty range: %d sheets", len(e.sheets))
	}
}
