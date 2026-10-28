package export

import (
	"slices"

	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// colType — тип колонки: определяет ширину (стиль колонки).
type colType uint8

const (
	ctText colType = iota
	ctCode
	ctName
	ctID
	ctNum
	ctDate
	ctDateTime
	ctBool
	ctCount // число типов
)

// colWidths — фиксированные ширины колонок по типу (поток не позволяет считать по содержимому).
var colWidths = [ctCount]string{"6cm", "3.2cm", "5cm", "2.2cm", "3cm", "2.6cm", "3.8cm", "2cm"}

// Ключи листов справочников (часть имени диапазона dict_<ключ>_<поле> и ключа перевода).
const (
	dAccounts       = "accounts"
	dCommodities    = "commodities"
	dCounterparties = "counterparties"
	dCpKinds        = "counterparty_kinds"
	dWarehouses     = "warehouses"
	dPeriods        = "periods"
)

// dictKindTables — справочные таблицы перечислений с листами, в порядке листов (ТЗ §4.2).
var dictKindTables = []shared.LookupTable{
	shared.TableTransactionKinds, shared.TableOperationTypes, shared.TableAccountTypes,
	shared.TableAccountRoles, shared.TablePeriodStatuses,
}

// Префиксы ключей перевода листов ODS.
const (
	sheetKeyPrefix = "export.ods.sheet."
	fieldKeyPrefix = "export.ods.field."
	infoKeyPrefix  = "export.ods.info."
)

// field — колонка листа справочника: имя поля .proto, тип, значение из элемента.
type field[T any] struct {
	name string
	t    colType
	get  func(T) cell
}

// dictSheet — лист справочника; размер известен заранее, поэтому диапазоны объявляются до листов.
type dictSheet struct {
	key   string   // accounts, transaction_kinds, …
	name  string   // имя листа
	cols  []string // имена полей
	types []colType
	named []string // поля с именованными диапазонами
	n     int      // строк данных
	fill  func(i int, r []cell)
}

func newDict[T any](key string, items []T, fields []field[T], named ...string) *dictSheet {
	d := &dictSheet{key: key, n: len(items), named: named}
	for _, f := range fields {
		d.cols = append(d.cols, f.name)
		d.types = append(d.types, f.t)
	}
	d.fill = func(i int, r []cell) {
		for j, f := range fields {
			r[j] = f.get(items[i])
		}
	}
	return d
}

// col возвращает индекс поля name.
func (d *dictSheet) col(name string) int { return slices.Index(d.cols, name) }

// rangeName — имя именованного диапазона колонки field справочника dict.
func rangeName(dict, field string) string { return "dict_" + dict + "_" + field }

// validName — имя проверки ввода по колонке field справочника dict.
func validName(dict, field string) string { return "val_" + dict + "_" + field }

// dictSheets — листы справочников в порядке ТЗ §4.2.
func dictSheets(d dx.Dictionaries) []*dictSheet {
	res := []*dictSheet{
		newDict(dAccounts, d.Accounts, accountFields, "id", "name"),
		newDict(dCommodities, d.Commodities, commodityFields, "id", "code", "name"),
		newDict(dCounterparties, d.Counterparties, counterpartyFields, "id", "code", "name", "kind_id"),
		newDict(dCpKinds, d.CounterpartyKinds, []field[dx.CounterpartyKind]{
			{"id", ctID, func(k dx.CounterpartyKind) cell { return idCell(int64(k.ID)) }},
			{"name", ctName, func(k dx.CounterpartyKind) cell { return strCell(string(k.Name)) }},
		}, "id", "name"),
		newDict(dWarehouses, d.Warehouses, warehouseFields, "id", "code", "name"),
		newDict(dPeriods, d.Periods, periodFields, "id"),
	}
	for _, t := range dictKindTables {
		var items []dx.Kind
		for _, kt := range d.Kinds {
			if kt.Table == t {
				items = kt.Items
			}
		}
		res = append(res, newDict(string(t), items, kindFields(items), "code", "name"))
	}
	return res
}

// kindFields — код, имя, порядок и дополнительные колонки таблицы (по алфавиту).
func kindFields(items []dx.Kind) []field[dx.Kind] {
	fs := []field[dx.Kind]{
		{"code", ctCode, func(k dx.Kind) cell { return strCell(string(k.Code)) }},
		{"name", ctName, func(k dx.Kind) cell { return strCell(string(k.Name)) }},
		{"sort_order", ctID, func(k dx.Kind) cell { return intCell(int64(k.SortOrder)) }},
	}
	var extra []string
	for _, k := range items {
		for c := range k.Extra {
			if !slices.Contains(extra, c) {
				extra = append(extra, c)
			}
		}
	}
	slices.Sort(extra)
	for _, c := range extra {
		fs = append(fs, field[dx.Kind]{c, ctCode, func(k dx.Kind) cell { return strCell(k.Extra[c]) }})
	}
	return fs
}

var accountFields = []field[dx.Account]{
	{"id", ctID, func(a dx.Account) cell { return idCell(int64(a.ID)) }},
	{"parent_id", ctID, func(a dx.Account) cell { return idCell(int64(a.ParentID)) }},
	{"lft", ctID, func(a dx.Account) cell { return intCell(a.Left) }},
	{"rgt", ctID, func(a dx.Account) cell { return intCell(a.Right) }},
	{"depth", ctID, func(a dx.Account) cell { return intCell(int64(a.Depth)) }},
	{"code", ctCode, func(a dx.Account) cell { return strCell(string(a.Code)) }},
	{"full_code", ctCode, func(a dx.Account) cell { return strCell(string(a.FullCode)) }},
	{"display_code", ctCode, func(a dx.Account) cell { return strCell(string(a.DisplayCode)) }},
	{"name", ctName, func(a dx.Account) cell { return strCell(string(a.Name)) }},
	{"type", ctCode, func(a dx.Account) cell { return strCell(string(a.Type)) }},
	{"role", ctCode, func(a dx.Account) cell { return strCell(string(a.Role)) }},
	{"is_group", ctBool, func(a dx.Account) cell { return flagCell(a.IsGroup) }},
	{"commodity_id", ctID, func(a dx.Account) cell { return idCell(int64(a.CommodityID)) }},
	{"counterparty_id", ctID, func(a dx.Account) cell { return idCell(int64(a.CounterpartyID)) }},
	{"warehouse_id", ctID, func(a dx.Account) cell { return idCell(int64(a.WarehouseID)) }},
	{"purpose_kind", ctCode, func(a dx.Account) cell { return strCell(string(a.PurposeKind)) }},
	{"purpose_id", ctID, func(a dx.Account) cell { return idCell(int64(a.PurposeID)) }},
	{"is_auto", ctBool, func(a dx.Account) cell { return flagCell(a.IsAuto) }},
	{"auto_code", ctCode, func(a dx.Account) cell { return strCell(string(a.AutoCode)) }},
	{"auto_name", ctName, func(a dx.Account) cell { return strCell(string(a.AutoName)) }},
	{"opened_on", ctDate, func(a dx.Account) cell { return dateCell(a.OpenedOn) }},
	{"closed_on", ctDate, func(a dx.Account) cell { return dateCell(a.ClosedOn) }},
	{"note", ctText, func(a dx.Account) cell { return strCell(string(a.Note)) }},
	{"created_at", ctDateTime, func(a dx.Account) cell { return dateTimeCell(a.CreatedAt) }},
	{"updated_at", ctDateTime, func(a dx.Account) cell { return dateTimeCell(a.UpdatedAt) }},
}

var commodityFields = []field[dx.Commodity]{
	{"id", ctID, func(c dx.Commodity) cell { return idCell(int64(c.ID)) }},
	{"code", ctCode, func(c dx.Commodity) cell { return strCell(string(c.Code)) }},
	{"name", ctName, func(c dx.Commodity) cell { return strCell(string(c.Name)) }},
	{"kind", ctCode, func(c dx.Commodity) cell { return strCell(string(c.Kind)) }},
	{"unit", ctCode, func(c dx.Commodity) cell { return strCell(string(c.Unit)) }},
	{"scale", ctID, func(c dx.Commodity) cell { return intCell(int64(c.Scale)) }},
	{"default_expense_account_id", ctID, func(c dx.Commodity) cell { return idCell(int64(c.DefaultExpenseAccountID)) }},
	{"is_active", ctBool, func(c dx.Commodity) cell { return flagCell(c.IsActive) }},
	{"note", ctText, func(c dx.Commodity) cell { return strCell(string(c.Note)) }},
	{"created_at", ctDateTime, func(c dx.Commodity) cell { return dateTimeCell(c.CreatedAt) }},
	{"updated_at", ctDateTime, func(c dx.Commodity) cell { return dateTimeCell(c.UpdatedAt) }},
}

var counterpartyFields = []field[dx.Counterparty]{
	{"id", ctID, func(c dx.Counterparty) cell { return idCell(int64(c.ID)) }},
	{"code", ctCode, func(c dx.Counterparty) cell { return strCell(string(c.Code)) }},
	{"name", ctName, func(c dx.Counterparty) cell { return strCell(string(c.Name)) }},
	{"kind_id", ctID, func(c dx.Counterparty) cell { return idCell(int64(c.KindID)) }},
	{"is_active", ctBool, func(c dx.Counterparty) cell { return flagCell(c.IsActive) }},
	{"note", ctText, func(c dx.Counterparty) cell { return strCell(string(c.Note)) }},
	{"created_at", ctDateTime, func(c dx.Counterparty) cell { return dateTimeCell(c.CreatedAt) }},
	{"updated_at", ctDateTime, func(c dx.Counterparty) cell { return dateTimeCell(c.UpdatedAt) }},
}

var warehouseFields = []field[dx.Warehouse]{
	{"id", ctID, func(w dx.Warehouse) cell { return idCell(int64(w.ID)) }},
	{"code", ctCode, func(w dx.Warehouse) cell { return strCell(string(w.Code)) }},
	{"name", ctName, func(w dx.Warehouse) cell { return strCell(string(w.Name)) }},
	{"is_active", ctBool, func(w dx.Warehouse) cell { return flagCell(w.IsActive) }},
	{"note", ctText, func(w dx.Warehouse) cell { return strCell(string(w.Note)) }},
	{"created_at", ctDateTime, func(w dx.Warehouse) cell { return dateTimeCell(w.CreatedAt) }},
	{"updated_at", ctDateTime, func(w dx.Warehouse) cell { return dateTimeCell(w.UpdatedAt) }},
}

var periodFields = []field[dx.Period]{
	{"id", ctID, func(p dx.Period) cell { return idCell(int64(p.ID)) }},
	{"date_from", ctDate, func(p dx.Period) cell { return dateCell(p.DateFrom) }},
	{"date_to", ctDate, func(p dx.Period) cell { return dateCell(p.DateTo) }},
	{"status", ctCode, func(p dx.Period) cell { return strCell(string(p.Status)) }},
	{"closed_at", ctDateTime, func(p dx.Period) cell { return dateTimeCell(p.ClosedAt) }},
	{"note", ctText, func(p dx.Period) cell { return strCell(string(p.Note)) }},
	{"closing_txn_id", ctID, func(p dx.Period) cell { return idCell(int64(p.ClosingTxnID)) }},
}

// opsColTypes — типы колонок листа операций (все Columns).
var opsColTypes = map[string]colType{
	"txn_id": ctID, "date": ctDate, "kind_code": ctCode, "kind_name": ctName,
	"operation_type_code": ctCode, "operation_type_name": ctName, "counterparty_code": ctCode,
	"counterparty_name": ctName, "counterparty_kind_name": ctName, "description": ctText, "reverses_txn_id": ctID,
	"is_draft": ctBool, "idempotency_key": ctCode, "created_at": ctDateTime, "updated_at": ctDateTime,
	"period_id": ctID, "period_date_from": ctDate, "period_date_to": ctDate, "period_status_code": ctCode,
	"period_status_name": ctName, "line_no": ctID, "account_id": ctID, "account_full_code": ctCode, "account_name": ctName,
	"account_type_code": ctCode, "account_type_name": ctName, "account_role_code": ctCode, "account_role_name": ctName,
	"commodity_code": ctCode, "commodity_name": ctName, "qty": ctNum, "value": ctNum,
	"posting_counterparty_code": ctCode, "posting_counterparty_name": ctName, "memo": ctText,
}

// opsLinks — связи листа операций со справочниками: ключевая колонка (проверка ввода по полю справочника)
// и колонка-расшифровка (формула INDEX/MATCH по ключу; "" — нет).
var opsLinks = []struct{ key, dict, field, name string }{
	{"kind_code", string(shared.TableTransactionKinds), "code", "kind_name"},
	{"operation_type_code", string(shared.TableOperationTypes), "code", "operation_type_name"},
	{"counterparty_code", dCounterparties, "code", "counterparty_name"},
	{"period_id", dPeriods, "id", ""},
	{"period_status_code", string(shared.TablePeriodStatuses), "code", "period_status_name"},
	{"account_id", dAccounts, "id", "account_name"},
	{"account_type_code", string(shared.TableAccountTypes), "code", "account_type_name"},
	{"account_role_code", string(shared.TableAccountRoles), "code", "account_role_name"},
	{"commodity_code", dCommodities, "code", "commodity_name"},
	{"posting_counterparty_code", dCounterparties, "code", "posting_counterparty_name"},
}
