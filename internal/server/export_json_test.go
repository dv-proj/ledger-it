package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/export/memsink"
	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Экспорт JSON (этап 2): реальный писатель из реестра по умолчанию, приёмник в памяти.

var (
	reJSONDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reJSONDateTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)
)

type jsonDoc struct {
	Info struct {
		AppVersion          string `json:"appVersion"`
		SchemaVersion       int32  `json:"schemaVersion"`
		ExportFormatVersion int32  `json:"exportFormatVersion"`
		ExportedAt          string `json:"exportedAt"`
		DateFrom            string `json:"dateFrom"`
		DateTo              string `json:"dateTo"`
		Language            string `json:"language"`
		BaseCommodityID     string `json:"baseCommodityId"`
		BaseCommodityCode   string `json:"baseCommodityCode"`
	} `json:"info"`
	Dictionaries struct {
		Accounts []struct {
			ID, Type, Role                                     string
			ParentID, CommodityID, CounterpartyID, WarehouseID *string
			OpenedOn, ClosedOn, CreatedAt                      *string
			DisplayCode                                        string
			BalanceQty, BalanceValue                           *string
		} `json:"accounts"`
		Commodities []struct {
			ID    string
			Scale int32
			Kind  string
		} `json:"commodities"`
		Warehouses     []struct{ ID string } `json:"warehouses"`
		Counterparties []struct {
			ID     string
			KindID *string
		} `json:"counterparties"`
		CounterpartyKinds []struct{ ID string } `json:"counterpartyKinds"`
		Periods           []struct {
			ID, Status       string
			DateFrom, DateTo string
			ClosedAt         *string
			ClosingTxnID     *string
		} `json:"periods"`
		Kinds map[string][]struct {
			Code string
		} `json:"kinds"`
	} `json:"dictionaries"`
	Transactions []jsonTxn `json:"transactions"`
}

type jsonTxn struct {
	ID             string  `json:"id"`
	Date           *string `json:"date"`
	Kind           string  `json:"kind"`
	OperationType  string  `json:"operationType"`
	CounterpartyID *string `json:"counterpartyId"`
	PeriodID       *string `json:"periodId"`
	CreatedAt      *string `json:"createdAt"`
	IsDraft        bool    `json:"isDraft"`
	Postings       []struct {
		ID, AccountID, CommodityID string
		Date                       *string
		CounterpartyID             *string
		Qty, Value                 string
	} `json:"postings"`
}

func jsonExport(t *testing.T, from, to int32) (doc jsonDoc, raw []byte, e *env) {
	t.Helper()
	e = newDemoEnv(t)
	sink := memsink.New()
	h, closer, err := server.New(server.Config{DB: e.db, Version: "v-test", Clock: shared.FixedClock(20261027143005),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), ExportSink: sink})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closer.Close() })
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	cli := ledgerv1.NewExportServiceClient(jsonrpc.NewClient(ts.URL+"/rpc", ts.Client()))
	// черновик тоже входит в выгрузку
	card, other := e.byCode("ASSET|MONEY|CARD").Id, e.byCode("INCOME|OTHER").Id
	must(e.op.Income(e.ctx, &ledgerv1.IncomeRequest{Op: &ledgerv1.OpBase{Date: testdb.NextMonth + 2, SaveDraft: true},
		ToAccountId: card, IncomeAccountId: other, Amount: 70_000}))
	resp := must(cli.Export(e.ctx, &ledgerv1.ExportRequest{DateFrom: from, DateTo: to, Format: "json", Path: "/out/x.json"}))
	raw, ok := sink.File("/out/x.json")
	if !ok || resp.BytesWritten != int64(len(raw)) {
		t.Fatalf("file: ok=%v bytes=%d/%d", ok, resp.BytesWritten, len(raw))
	}
	if err := json.Unmarshal(raw, &doc); err != nil { //nolint:musttag // имена полей совпадают без учёта регистра
		t.Fatal(err)
	}
	if int(resp.Transactions) != len(doc.Transactions) {
		t.Fatalf("transactions %d, response %d", len(doc.Transactions), resp.Transactions)
	}
	return doc, raw, e
}

// intOf переводит десятичную строку по scale в минимальные единицы; проверяет формат.
func intOf(t *testing.T, s string, scale int32) int64 {
	t.Helper()
	re := regexp.MustCompile(`^-?\d+$`)
	if scale > 0 {
		re = regexp.MustCompile(`^-?\d+\.\d{` + string(rune('0'+scale)) + `}$`)
	}
	if !re.MatchString(s) {
		t.Fatalf("amount %q does not match scale %d", s, scale)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("amount %q", s)
	}
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)))
	if !r.IsInt() {
		t.Fatalf("amount %q not integral at scale %d", s, scale)
	}
	return r.Num().Int64()
}

func TestExportJSONDocument(t *testing.T) {
	const from, to = int32(20260101), int32(20271231)
	doc, raw, e := jsonExport(t, from, to)

	// порядок ключей верхнего уровня и потоковый разбор transactions через Decoder.Token
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, _ := dec.Token(); tok != json.Delim('{') {
		t.Fatalf("first token %v", tok)
	}
	var keys []string
	streamed := 0
	for dec.More() {
		tk, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tk.(string))
		if tk != "transactions" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if _, err := dec.Token(); err != nil { // [
			t.Fatal(err)
		}
		for dec.More() {
			var tx jsonTxn
			if err := dec.Decode(&tx); err != nil { //nolint:musttag // имена полей совпадают без учёта регистра
				t.Fatal(err)
			}
			streamed++
		}
		if _, err := dec.Token(); err != nil { // ]
			t.Fatal(err)
		}
	}
	if strings.Join(keys, ",") != "info,dictionaries,transactions" || streamed != len(doc.Transactions) || streamed == 0 {
		t.Fatalf("keys %v streamed %d std %d", keys, streamed, len(doc.Transactions))
	}

	// сведения о выгрузке
	ver := must(e.sys.Version(e.ctx, &ledgerv1.Empty{}))
	in := doc.Info
	if in.AppVersion != "v-test" || in.SchemaVersion != ver.SchemaVersion || in.ExportFormatVersion != 1 ||
		in.ExportedAt != "2026-10-27 14:30:05" || in.DateFrom != "2026-01-01" || in.DateTo != "2027-12-31" ||
		in.Language != "EN_us" || in.BaseCommodityID == "" || in.BaseCommodityCode == "" {
		t.Fatalf("info %+v", in)
	}

	// наборы идентификаторов справочников
	d := doc.Dictionaries
	set := func(n int, id func(i int) string) map[string]bool {
		m := map[string]bool{}
		for i := 0; i < n; i++ {
			m[id(i)] = true
		}
		return m
	}
	accs := set(len(d.Accounts), func(i int) string { return d.Accounts[i].ID })
	coms := set(len(d.Commodities), func(i int) string { return d.Commodities[i].ID })
	cps := set(len(d.Counterparties), func(i int) string { return d.Counterparties[i].ID })
	kindIDs := set(len(d.CounterpartyKinds), func(i int) string { return d.CounterpartyKinds[i].ID })
	whs := set(len(d.Warehouses), func(i int) string { return d.Warehouses[i].ID })
	pers := set(len(d.Periods), func(i int) string { return d.Periods[i].ID })
	code := func(table string) map[string]bool {
		m := map[string]bool{}
		for _, k := range d.Kinds[table] {
			m[k.Code] = true
		}
		if len(m) == 0 {
			t.Fatalf("kinds %s empty", table)
		}
		return m
	}
	txKinds, opTypes, accTypes, accRoles, perStatuses := code("transaction_kinds"), code("operation_types"),
		code("account_types"), code("account_roles"), code("period_statuses")
	code("account_purpose_kinds")
	code("commodity_kinds")
	ref := func(what string, id *string, in map[string]bool) {
		t.Helper()
		if id != nil && !in[*id] {
			t.Fatalf("dangling %s %s", what, *id)
		}
	}
	if !coms[in.BaseCommodityID] {
		t.Fatalf("base commodity %s", in.BaseCommodityID)
	}
	scale := map[string]int32{}
	zeroScale := false
	for _, c := range d.Commodities {
		scale[c.ID] = c.Scale
		zeroScale = zeroScale || c.Scale == 0
	}
	for _, a := range d.Accounts {
		ref("account.parentId", a.ParentID, accs)
		ref("account.commodityId", a.CommodityID, coms)
		ref("account.counterpartyId", a.CounterpartyID, cps)
		ref("account.warehouseId", a.WarehouseID, whs)
		if !accTypes[a.Type] || !accRoles[a.Role] || a.BalanceQty != nil || a.BalanceValue != nil || a.CreatedAt == nil ||
			!reJSONDateTime.MatchString(*a.CreatedAt) {
			t.Fatalf("account %+v", a)
		}
	}
	for _, c := range d.Counterparties {
		ref("counterparty.kindId", c.KindID, kindIDs)
	}
	for _, p := range d.Periods {
		if !perStatuses[p.Status] || !reJSONDate.MatchString(p.DateFrom) || !reJSONDate.MatchString(p.DateTo) {
			t.Fatalf("period %+v", p)
		}
	}

	// сопоставление с Transaction.List: значения, ссылки, суммы
	journal := must(e.txn.List(e.ctx, &ledgerv1.ListTransactionsRequest{DateFrom: from, DateTo: to, IncludePostings: true,
		Page: &ledgerv1.PageRequest{Limit: 1000}})).Items
	if len(journal) != len(doc.Transactions) {
		t.Fatalf("journal %d vs %d", len(journal), len(doc.Transactions))
	}
	byID := map[string]*ledgerv1.Transaction{}
	for _, w := range journal {
		byID[strconv.FormatInt(w.Id, 10)] = w
	}
	negatives, zeroQty, drafts := 0, 0, 0
	for _, tx := range doc.Transactions {
		w := byID[tx.ID]
		if w == nil || len(w.Postings) != len(tx.Postings) || w.IsDraft != tx.IsDraft {
			t.Fatalf("txn %s differs from journal", tx.ID)
		}
		if tx.Date == nil || !reJSONDate.MatchString(*tx.Date) || tx.CreatedAt == nil || !reJSONDateTime.MatchString(*tx.CreatedAt) {
			t.Fatalf("txn %s dates %+v", tx.ID, tx)
		}
		if !txKinds[tx.Kind] || !opTypes[tx.OperationType] {
			t.Fatalf("txn %s kind %q op %q", tx.ID, tx.Kind, tx.OperationType)
		}
		ref("txn.counterpartyId", tx.CounterpartyID, cps)
		ref("txn.periodId", tx.PeriodID, pers)
		if tx.CounterpartyID == nil && w.CounterpartyId != 0 {
			t.Fatalf("txn %s counterparty lost", tx.ID)
		}
		if tx.IsDraft {
			drafts++
		}
		var sum int64
		for i, p := range tx.Postings {
			if !accs[p.AccountID] || !coms[p.CommodityID] {
				t.Fatalf("txn %s posting dangling %+v", tx.ID, p)
			}
			ref("posting.counterpartyId", p.CounterpartyID, cps)
			if p.Date == nil || !reJSONDate.MatchString(*p.Date) {
				t.Fatalf("posting date %+v", p)
			}
			q := intOf(t, p.Qty, scale[p.CommodityID])
			v := intOf(t, p.Value, scale[in.BaseCommodityID])
			if wp := w.Postings[i]; q != wp.Qty || v != wp.Value || p.ID != strconv.FormatInt(wp.Id, 10) {
				t.Fatalf("txn %s posting %d: %s/%s vs %+v", tx.ID, i, p.Qty, p.Value, wp)
			}
			sum += v
			if v < 0 {
				negatives++
			}
			if scale[p.CommodityID] == 0 {
				zeroQty++
				if strings.Contains(p.Qty, ".") {
					t.Fatalf("scale 0 qty %q", p.Qty)
				}
			}
		}
		if sum != 0 {
			t.Fatalf("txn %s value sum %d", tx.ID, sum)
		}
	}
	for _, p := range d.Periods {
		if p.ClosedAt != nil {
			if !reJSONDateTime.MatchString(*p.ClosedAt) {
				t.Fatalf("period closedAt %q", *p.ClosedAt)
			}
		}
	}
	if negatives == 0 || drafts == 0 || !zeroScale || zeroQty == 0 {
		t.Fatalf("coverage: negatives=%d drafts=%d zeroScale=%v zeroQtyPostings=%d", negatives, drafts, zeroScale, zeroQty)
	}
	// пустые значения — null, а не "" или 0
	if bytes.Contains(raw, []byte(`"parentId":"0"`)) || bytes.Contains(raw, []byte(`"counterpartyId":"0"`)) ||
		bytes.Contains(raw, []byte(`"closedOn":""`)) || !bytes.Contains(raw, []byte(`"parentId":null`)) {
		t.Fatal("empty values must be null")
	}
}
