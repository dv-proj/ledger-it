package export

import "github.com/dv-proj/ledger-it/internal/i18n"

// Translate переводит ключ интерфейса на язык UI (см. NewTranslate). Общий механизм писателей CSV и ODS:
// заголовки колонок — ключи ColumnKeyPrefix+<имя колонки>; значения справочников не переводятся.
type Translate func(key string) string

// ColumnKeyPrefix — префикс ключей заголовков колонок в internal/i18n/locales/<код>.json.
const ColumnKeyPrefix = "export.col."

// NewTranslate возвращает переводчик на язык UI lang (неизвестный → i18n.Default; нет ключа → сам ключ).
func NewTranslate(lang string) Translate {
	return func(key string) string { return i18n.T(lang, key) }
}

// Имена колонок и полей, встречающиеся в нескольких местах.
const (
	colAccountID        = "account_id"
	colCode             = "code"
	colCommodityCode    = "commodity_code"
	colCpCode           = "counterparty_code"
	colCpName           = "counterparty_name"
	colCreatedAt        = "created_at"
	colDateFrom         = "date_from"
	colDateTo           = "date_to"
	colIsActive         = "is_active"
	colKindCode         = "kind_code"
	colName             = "name"
	colNote             = "note"
	colPeriodID         = "period_id"
	colPostingCpCode    = "posting_counterparty_code"
	colRoleCode         = "account_role_code"
	colUpdatedAt        = "updated_at"
	colKindName         = "kind_name"
	colPeriodStatusCode = "period_status_code"
	colAccountName      = "account_name"
	colRoleName         = "account_role_name"
	colPostingCpName    = "posting_counterparty_name"
	colOpTypeCode       = "operation_type_code"
	colCommodityName    = "commodity_name"
	colOpTypeName       = "operation_type_name"
	colPeriodStatusName = "period_status_name"
	colTypeCode         = "account_type_code"
	colTypeName         = "account_type_name"
)

// Columns — колонки таблицы операций (CSV и листы ODS) в фиксированном порядке: операция, период, проводка.
var Columns = []string{
	// Операция
	"txn_id", "date", colKindCode, colKindName, colOpTypeCode, colOpTypeName,
	colCpCode, colCpName, "counterparty_kind_name", "description", "reverses_txn_id",
	"is_draft", "idempotency_key", colCreatedAt, colUpdatedAt,
	// Период
	colPeriodID, "period_date_from", "period_date_to", colPeriodStatusCode, colPeriodStatusName,
	// Проводка
	"line_no", colAccountID, "account_full_code", colAccountName, colTypeCode, colTypeName,
	colRoleCode, colRoleName, colCommodityCode, colCommodityName, "qty", "value",
	colPostingCpCode, colPostingCpName, "memo",
}

// Индексы групп в Columns: операция [0,OpCols), период [OpCols,PostingFrom), проводка [PostingFrom,len).
const (
	OpCols      = 15
	PostingFrom = 20
)

// ColumnTitle — заголовок колонки name на языке переводчика.
func (t Translate) ColumnTitle(name string) string { return t(ColumnKeyPrefix + name) }

// Header — заголовки всех колонок Columns.
func (t Translate) Header() []string {
	h := make([]string, len(Columns))
	for i, c := range Columns {
		h[i] = t.ColumnTitle(c)
	}
	return h
}
