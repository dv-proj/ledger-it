// JSON-писатель выгрузки (infra/export).

package export

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// jsonFlushEvery — через сколько операций сбрасывать буфер в приёмник.
const jsonFlushEvery = 256

// JSONWriter — писатель формата JSON: документ собирается вручную, операции пишутся по одной.
type JSONWriter struct{}

var _ export.Writer = JSONWriter{}

// DTO: имена json-тегов равны protojson-именам сообщений ledger.v1 (проверяет json_guard_test.go).

type jsonInfo struct {
	AppVersion          string  `json:"appVersion"`
	SchemaVersion       int32   `json:"schemaVersion"`
	ExportFormatVersion int32   `json:"exportFormatVersion"`
	ExportedAt          *string `json:"exportedAt"`
	DateFrom            *string `json:"dateFrom"`
	DateTo              *string `json:"dateTo"`
	Language            string  `json:"language"`
	BaseCommodityID     int64   `json:"baseCommodityId,string"`
	BaseCommodityCode   string  `json:"baseCommodityCode"`
}

type jsonAccount struct {
	ID             int64   `json:"id,string"`
	ParentID       *int64  `json:"parentId,string"`
	Lft            int64   `json:"lft,string"`
	Rgt            int64   `json:"rgt,string"`
	Depth          int32   `json:"depth"`
	Code           string  `json:"code"`
	FullCode       string  `json:"fullCode"`
	DisplayCode    string  `json:"displayCode"`
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Role           string  `json:"role"`
	IsGroup        bool    `json:"isGroup"`
	CommodityID    *int64  `json:"commodityId,string"`
	CounterpartyID *int64  `json:"counterpartyId,string"`
	WarehouseID    *int64  `json:"warehouseId,string"`
	PurposeKind    string  `json:"purposeKind"`
	PurposeID      *int64  `json:"purposeId,string"`
	IsAuto         bool    `json:"isAuto"`
	AutoCode       string  `json:"autoCode"`
	AutoName       string  `json:"autoName"`
	OpenedOn       *string `json:"openedOn"`
	ClosedOn       *string `json:"closedOn"`
	Note           string  `json:"note"`
	CreatedAt      *string `json:"createdAt"`
	UpdatedAt      *string `json:"updatedAt"`
}

type jsonCommodity struct {
	ID                      int64   `json:"id,string"`
	Code                    string  `json:"code"`
	Name                    string  `json:"name"`
	Kind                    string  `json:"kind"`
	Unit                    string  `json:"unit"`
	Scale                   int32   `json:"scale"`
	DefaultExpenseAccountID *int64  `json:"defaultExpenseAccountId,string"`
	IsActive                bool    `json:"isActive"`
	Note                    string  `json:"note"`
	CreatedAt               *string `json:"createdAt"`
	UpdatedAt               *string `json:"updatedAt"`
}

type jsonWarehouse struct {
	ID        int64   `json:"id,string"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	IsActive  bool    `json:"isActive"`
	Note      string  `json:"note"`
	CreatedAt *string `json:"createdAt"`
	UpdatedAt *string `json:"updatedAt"`
}

type jsonCounterparty struct {
	ID        int64   `json:"id,string"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	KindID    *int64  `json:"kindId,string"`
	IsActive  bool    `json:"isActive"`
	Note      string  `json:"note"`
	CreatedAt *string `json:"createdAt"`
	UpdatedAt *string `json:"updatedAt"`
}

type jsonCounterpartyKind struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
}

type jsonPeriod struct {
	ID           int64   `json:"id,string"`
	DateFrom     *string `json:"dateFrom"`
	DateTo       *string `json:"dateTo"`
	Status       string  `json:"status"`
	ClosedAt     *string `json:"closedAt"`
	Note         string  `json:"note"`
	ClosingTxnID *int64  `json:"closingTxnId,string"`
}

type jsonKindItem struct {
	Code      string            `json:"code"`
	Name      string            `json:"name"`
	SortOrder int32             `json:"sortOrder"`
	Extra     map[string]string `json:"extra"`
}

type jsonPosting struct {
	ID             int64   `json:"id,string"`
	LineNo         int32   `json:"lineNo"`
	Date           *string `json:"date"`
	AccountID      int64   `json:"accountId,string"`
	CommodityID    int64   `json:"commodityId,string"`
	Qty            string  `json:"qty"`
	Value          string  `json:"value"`
	CounterpartyID *int64  `json:"counterpartyId,string"`
	Memo           string  `json:"memo"`
}

type jsonTransaction struct {
	ID             int64         `json:"id,string"`
	Date           *string       `json:"date"`
	Kind           string        `json:"kind"`
	OperationType  string        `json:"operationType"`
	CounterpartyID *int64        `json:"counterpartyId,string"`
	Description    string        `json:"description"`
	ReversesTxnID  *int64        `json:"reversesTxnId,string"`
	PeriodID       *int64        `json:"periodId,string"`
	IdempotencyKey string        `json:"idempotencyKey"`
	CreatedAt      *string       `json:"createdAt"`
	UpdatedAt      *string       `json:"updatedAt"`
	Postings       []jsonPosting `json:"postings"`
	IsDraft        bool          `json:"isDraft"`
	Params         string        `json:"params"`
}

// optStr — nil для пустой строки (дата 0).
func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func jDate(d shared.Date) *string         { return optStr(export.DateString(d)) }
func jDateTime(t shared.DateTime) *string { return optStr(export.DateTimeString(t)) }

// optID — nil для id = 0 (пустая ссылка).
func optID[T ~int64](id T) *int64 {
	if id == 0 {
		return nil
	}
	v := int64(id)
	return &v
}

// Write пишет документ {info, dictionaries, transactions}.
func (JSONWriter) Write(ctx context.Context, w io.Writer, src export.Source) error {
	info, err := src.Info(ctx)
	if err != nil {
		return err
	}
	dicts, err := src.Dictionaries(ctx)
	if err != nil {
		return err
	}
	scales := commodityScales(dicts)
	baseScale, ok := scales[info.BaseCommodityID]
	if !ok {
		return fmt.Errorf("export json: base commodity %d not in dictionaries", info.BaseCommodityID)
	}

	bw := bufio.NewWriter(w)
	jw := &jsonDoc{bw: bw}
	writeJSONHead(jw, info, dicts)
	if jw.err != nil {
		return jw.err
	}

	n := 0
	for t, terr := range src.Transactions(ctx) {
		if terr != nil {
			return terr
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		jt, jerr := toJSONTransaction(t, scales, baseScale)
		if jerr != nil {
			return jerr
		}
		if n > 0 {
			jw.raw(",")
		}
		jw.raw("\n")
		jw.value(jt)
		if n++; n%jsonFlushEvery == 0 && jw.err == nil {
			jw.err = bw.Flush()
		}
		if jw.err != nil {
			return jw.err
		}
	}
	if n > 0 {
		jw.raw("\n")
	}
	jw.raw("]}\n")
	if jw.err != nil {
		return jw.err
	}
	return bw.Flush()
}

// commodityScales — точность товаров по ID.
func commodityScales(dicts export.Dictionaries) map[shared.CommodityID]shared.Scale {
	scales := make(map[shared.CommodityID]shared.Scale, len(dicts.Commodities))
	for _, c := range dicts.Commodities {
		scales[c.ID] = c.Scale
	}
	return scales
}

// writeJSONHead пишет info и dictionaries и открывает массив transactions.
func writeJSONHead(jw *jsonDoc, info export.Info, dicts export.Dictionaries) {
	jw.raw(`{"info":`)
	//nolint:gosec // значение ограничено схемой БД
	jw.value(jsonInfo{info.AppVersion, int32(info.SchemaVersion), int32(info.FormatVersion), jDateTime(info.ExportedAt),
		jDate(info.DateFrom), jDate(info.DateTo), string(info.Language), int64(info.BaseCommodityID), string(info.BaseCommodityCode)})
	jw.raw(`,"dictionaries":{"accounts":`)
	jw.value(mapSlice(dicts.Accounts, toJSONAccount))
	jw.raw(`,"commodities":`)
	jw.value(mapSlice(dicts.Commodities, toJSONCommodity))
	jw.raw(`,"warehouses":`)
	jw.value(mapSlice(dicts.Warehouses, toJSONWarehouse))
	jw.raw(`,"counterparties":`)
	jw.value(mapSlice(dicts.Counterparties, toJSONCounterparty))
	jw.raw(`,"counterpartyKinds":`)
	jw.value(mapSlice(dicts.CounterpartyKinds, func(k export.CounterpartyKind) jsonCounterpartyKind {
		return jsonCounterpartyKind{int64(k.ID), string(k.Name)}
	}))
	jw.raw(`,"periods":`)
	jw.value(mapSlice(dicts.Periods, toJSONPeriod))
	jw.raw(`,"kinds":{`)
	for i, kt := range dicts.Kinds {
		if i > 0 {
			jw.raw(",")
		}
		jw.value(string(kt.Table))
		jw.raw(":")
		jw.value(mapSlice(kt.Items, toJSONKind))
	}
	jw.raw(`}},"transactions":[`)
}

// jsonDoc — запись фрагментов с запоминанием первой ошибки.
type jsonDoc struct {
	bw  *bufio.Writer
	err error
}

func (d *jsonDoc) raw(s string) {
	if d.err == nil {
		_, d.err = d.bw.WriteString(s)
	}
}

// value маршалит одно значение.
func (d *jsonDoc) value(v any) {
	if d.err != nil {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		d.err = err
		return
	}
	_, d.err = d.bw.Write(b)
}

// mapSlice преобразует срез; результат всегда не nil (в JSON — [], не null).
func mapSlice[S, D any](in []S, f func(S) D) []D {
	out := make([]D, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}

func toJSONAccount(a export.Account) jsonAccount {
	return jsonAccount{int64(a.ID), optID(a.ParentID), a.Left, a.Right, a.Depth, string(a.Code), string(a.FullCode),
		string(a.DisplayCode), string(a.Name), string(a.Type), string(a.Role), a.IsGroup, optID(a.CommodityID),
		optID(a.CounterpartyID), optID(a.WarehouseID), string(a.PurposeKind), optID(a.PurposeID), a.IsAuto,
		string(a.AutoCode), string(a.AutoName), jDate(a.OpenedOn), jDate(a.ClosedOn), string(a.Note),
		jDateTime(a.CreatedAt), jDateTime(a.UpdatedAt)}
}

func toJSONCommodity(c export.Commodity) jsonCommodity {
	return jsonCommodity{int64(c.ID), string(c.Code), string(c.Name), string(c.Kind), string(c.Unit), int32(c.Scale),
		optID(c.DefaultExpenseAccountID), c.IsActive, string(c.Note), jDateTime(c.CreatedAt), jDateTime(c.UpdatedAt)}
}

func toJSONWarehouse(w export.Warehouse) jsonWarehouse {
	return jsonWarehouse{int64(w.ID), string(w.Code), string(w.Name), w.IsActive, string(w.Note),
		jDateTime(w.CreatedAt), jDateTime(w.UpdatedAt)}
}

func toJSONCounterparty(c export.Counterparty) jsonCounterparty {
	return jsonCounterparty{int64(c.ID), string(c.Code), string(c.Name), optID(c.KindID), c.IsActive, string(c.Note),
		jDateTime(c.CreatedAt), jDateTime(c.UpdatedAt)}
}

func toJSONPeriod(p export.Period) jsonPeriod {
	return jsonPeriod{int64(p.ID), jDate(p.DateFrom), jDate(p.DateTo), string(p.Status), jDateTime(p.ClosedAt),
		string(p.Note), optID(p.ClosingTxnID)}
}

func toJSONKind(k export.Kind) jsonKindItem {
	extra := make(map[string]string, len(k.Extra))
	for key, v := range k.Extra {
		extra[key] = v
	}
	return jsonKindItem{string(k.Code), string(k.Name), k.SortOrder, extra}
}

func toJSONTransaction(t export.Transaction, scales map[shared.CommodityID]shared.Scale, baseScale shared.Scale) (jsonTransaction, error) {
	ps := make([]jsonPosting, 0, len(t.Postings))
	for _, p := range t.Postings {
		sc, ok := scales[p.CommodityID]
		if !ok {
			return jsonTransaction{}, fmt.Errorf("export json: txn %d posting %d: commodity %d not in dictionaries", t.ID, p.ID, p.CommodityID)
		}
		ps = append(ps, jsonPosting{int64(p.ID), int32(p.LineNo), jDate(p.Date), int64(p.AccountID), int64(p.CommodityID),
			export.QtyString(p.Qty, sc), export.ValueString(p.Value, baseScale), optID(p.CounterpartyID), string(p.Memo)})
	}
	return jsonTransaction{int64(t.ID), jDate(t.Date), string(t.Kind), string(t.OperationType), optID(t.CounterpartyID),
		string(t.Description), optID(t.ReversesID), optID(t.PeriodID), string(t.IdempotencyKey), jDateTime(t.CreatedAt),
		jDateTime(t.UpdatedAt), ps, t.IsDraft, string(t.Params)}, nil
}
