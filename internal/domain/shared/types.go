package shared

type (
	// AccountID и далее — идентификаторы.
	AccountID      int64
	CommodityID    int64
	CounterpartyID int64
	// CounterpartyKindID — идентификатор вида контрагента.
	CounterpartyKindID int64
	WarehouseID        int64
	TransactionID      int64
	PostingID          int64
	PeriodID           int64
	PriceID            int64
	// PurposeID — id объекта назначения счёта (PK в account_purpose_kinds.ref_table), без FK.
	PurposeID int64

	// Quantity — количество в мин. ед. commodity счёта (для денег — сумма в валюте счёта); postings.qty.
	Quantity int64
	// Amount — сумма в мин. ед. базовой валюты (балансовая стоимость); postings.value.
	Amount int64
	// Scale — знаков после запятой, 0..9.
	Scale uint8
	// LineNo — номер строки операции.
	LineNo int32

	// Name и далее — тексты.
	Name           string
	Description    string
	Memo           string
	Note           string
	Unit           string
	IdempotencyKey string
	Warning        string
	// SettingValue — строковое представление значения настройки.
	SettingValue string
	// DisplayCode — полный код с разделителем отображения.
	DisplayCode string
	// TemplateText — текст шаблона кода/имени автосчёта.
	TemplateText string
	// OperationParams — исходные параметры документа (непрозрачный JSON адаптера API) для правки черновика.
	OperationParams string

	// AccountType и далее — перечисления (значения = ключи справочных таблиц).
	AccountType       string
	AccountRole       string
	CommodityKind     string
	TransactionKind   string
	OperationType     string
	PeriodStatus      string
	SystemAccountCode string
	SettingKey        string
	SettingValueType  string
	PurposeKind       string
	// RefTable — таблица, на которую указывает purpose_id.
	RefTable string
)

// NestedSet — положение узла в nested sets.
type NestedSet struct {
	Left, Right int64
	Depth       int32
}

// IsLeaf — у листа rgt = lft + 1.
func (s NestedSet) IsLeaf() bool { return s.Right == s.Left+1 }

// Descendants — число потомков.
func (s NestedSet) Descendants() int64 { return (s.Right - s.Left - 1) / 2 }

// Contains — лежит ли узел o в поддереве s (включая сам s).
func (s NestedSet) Contains(o NestedSet) bool { return o.Left >= s.Left && o.Right <= s.Right }

// NewScale проверяет число знаков после запятой (0..9).
func NewScale(n int32) (Scale, error) {
	if n < 0 || n > 9 {
		return 0, Validation("scale", "scale must be in 0..9").Reason("SCALE_OUT_OF_RANGE")
	}
	return Scale(n), nil
}
