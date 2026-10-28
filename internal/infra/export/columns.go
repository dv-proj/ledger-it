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

// Columns — колонки таблицы операций (CSV и листы ODS) в фиксированном порядке: операция, период, проводка.
var Columns = []string{
	// Операция
	"txn_id", "date", "kind_code", "kind_name", "operation_type_code", "operation_type_name",
	"counterparty_code", "counterparty_name", "counterparty_kind_name", "description", "reverses_txn_id",
	"is_draft", "idempotency_key", "created_at", "updated_at",
	// Период
	"period_id", "period_date_from", "period_date_to", "period_status_code", "period_status_name",
	// Проводка
	"line_no", "account_id", "account_full_code", "account_name", "account_type_code", "account_type_name",
	"account_role_code", "account_role_name", "commodity_code", "commodity_name", "qty", "value",
	"posting_counterparty_code", "posting_counterparty_name", "memo",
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
