package settings

import (
	"context"
	"slices"
	"strconv"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Entry — настройка: описание ключа и сохранённое значение (HasValue == false → действует Default).
type Entry struct {
	Key        shared.SettingKey
	ValueType  shared.SettingValueType
	Value      shared.SettingValue
	HasValue   bool
	Default    shared.SettingValue
	HasDefault bool
	ReadOnly   bool
}

// Effective возвращает действующее значение: сохранённое или по умолчанию.
func (e Entry) Effective() (shared.SettingValue, bool) {
	if e.HasValue {
		return e.Value, true
	}
	return e.Default, e.HasDefault
}

// Settings — агрегат настроек приложения.
type Settings struct {
	entries []Entry
	changed []shared.SettingKey
}

// Restore собирает агрегат из описаний ключей (в порядке показа).
func Restore(entries []Entry) *Settings { return &Settings{entries: slices.Clone(entries)} }

// Entries возвращает все настройки.
func (s *Settings) Entries() []Entry { return slices.Clone(s.entries) }

// Changed возвращает настройки, изменённые после загрузки (для сохранения).
func (s *Settings) Changed() []Entry {
	var res []Entry
	for _, k := range s.changed {
		res = append(res, s.entries[s.index(k)])
	}
	return res
}

func (s *Settings) index(k shared.SettingKey) int {
	return slices.IndexFunc(s.entries, func(e Entry) bool { return e.Key == k })
}

// Get возвращает настройку по ключу или NOT_FOUND.
func (s *Settings) Get(k shared.SettingKey) (Entry, error) {
	i := s.index(k)
	if i < 0 {
		return Entry{}, shared.NotFound("setting", k)
	}
	return s.entries[i], nil
}

func (s *Settings) value(k shared.SettingKey) (shared.SettingValue, bool) {
	if e, err := s.Get(k); err == nil {
		return e.Effective()
	}
	return "", false
}

// Separator — разделитель отображения кодов счетов.
func (s *Settings) Separator() shared.Separator {
	v, ok := s.value(shared.SettingAccountSeparator)
	if !ok {
		return ":"
	}
	return shared.Separator(v)
}

// BaseCommodity — базовая валюта (false до System.Init).
func (s *Settings) BaseCommodity() (shared.CommodityID, bool) {
	v, ok := s.value(shared.SettingBaseCommodityID)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(string(v), 10, 64)
	return shared.CommodityID(id), err == nil && id > 0
}

// InitializedAt — момент инициализации (false до System.Init).
func (s *Settings) InitializedAt() (shared.DateTime, bool) {
	v, ok := s.value(shared.SettingInitializedAt)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(string(v), 10, 64)
	return shared.DateTime(n), err == nil
}

// Language — язык данных БД (RU_ru, если не задан).
func (s *Settings) Language() shared.DataLanguage {
	v, _ := s.value(shared.SettingDataLanguage)
	return shared.NormalizeLanguage(shared.DataLanguage(v))
}

// IsInitialized — выполнен ли System.Init.
func (s *Settings) IsInitialized() bool {
	_, ok := s.InitializedAt()
	return ok
}

// normalize проверяет значение по типу и возвращает каноническую запись.
func normalize(k shared.SettingKey, t shared.SettingValueType, v shared.SettingValue) (shared.SettingValue, error) {
	switch t {
	case shared.ValueString:
		if (k == shared.SettingDateFormat && !ValidDateFormat(string(v))) ||
			(k == shared.SettingTimeFormat && !ValidTimeFormat(string(v))) {
			return "", badValue("invalid format pattern", "INVALID_FORMAT_PATTERN")
		}
		return v, nil
	case shared.ValueChar:
		return normalizeChar(k, v)
	case shared.ValueInt, shared.ValueRefCommodity:
		n, err := strconv.ParseInt(string(v), 10, 64)
		if err != nil || (t == shared.ValueRefCommodity && n <= 0) {
			return "", badValue("value must be an integer", "MUST_BE_INTEGER")
		}
		return shared.SettingValue(strconv.FormatInt(n, 10)), nil
	case shared.ValueBool:
		if v != "true" && v != "false" {
			return "", badValue(`value must be "true" or "false"`, "MUST_BE_BOOL")
		}
		return v, nil
	case shared.ValueDate:
		return normalizeDate(v)
	case shared.ValueDateTime:
		return normalizeDateTime(v)
	}
	return "", badValue("unsupported value type "+string(t), "UNSUPPORTED_VALUE_TYPE")
}

func badValue(msg, reason string) error { return shared.Validation("value", msg).Reason(reason) }

// normalizeDate проверяет значение типа date (YYYYMMDD).
func normalizeDate(v shared.SettingValue) (shared.SettingValue, error) {
	n, err := strconv.ParseInt(string(v), 10, 32)
	if err == nil {
		_, err = shared.ParseDate(int32(n))
	}
	if err != nil {
		return "", badValue("value must be a date YYYYMMDD", "INVALID_DATE")
	}
	return v, nil
}

// normalizeDateTime проверяет значение типа datetime (YYYYMMDDhhmmss).
func normalizeDateTime(v shared.SettingValue) (shared.SettingValue, error) {
	n, err := strconv.ParseInt(string(v), 10, 64)
	if err == nil {
		_, err = shared.ParseDateTime(n)
	}
	if err != nil {
		return "", badValue("value must be a datetime YYYYMMDDhhmmss", "INVALID_DATETIME")
	}
	return v, nil
}

// normalizeChar проверяет значение типа char (для разделителя счетов — по правилам разделителя).
func normalizeChar(k shared.SettingKey, v shared.SettingValue) (shared.SettingValue, error) {
	if k == shared.SettingAccountSeparator {
		sep, err := shared.NewSeparator(string(v))
		return shared.SettingValue(sep), err
	}
	if len([]rune(string(v))) != 1 {
		return "", badValue("value must be exactly one character", "MUST_BE_ONE_CHAR")
	}
	return v, nil
}

func (s *Settings) set(k shared.SettingKey, v shared.SettingValue, internal bool) (Entry, error) {
	i := s.index(k)
	if i < 0 {
		return Entry{}, shared.NotFound("setting", k)
	}
	e := s.entries[i]
	if e.ReadOnly && !internal {
		return Entry{}, shared.NewError(shared.NameImmutable, "setting %s is read-only", k).With("key", string(k)).Reason("SETTING_READONLY")
	}
	nv, err := normalize(k, e.ValueType, v)
	if err != nil {
		return Entry{}, err
	}
	e.Value, e.HasValue = nv, true
	s.entries[i] = e
	if !slices.Contains(s.changed, k) {
		s.changed = append(s.changed, k)
	}
	return e, nil
}

// Set меняет настройку пользователем: readonly → IMMUTABLE, значение проверяется по типу ключа.
// Дополнительные правила разделителя (коды счетов, шаблоны) проверяет сценарий и триггеры БД.
func (s *Settings) Set(k shared.SettingKey, v shared.SettingValue) (Entry, error) {
	return s.set(k, v, false)
}

// Initialize фиксирует результат System.Init: базовую валюту и момент инициализации (readonly-настройки).
func (s *Settings) Initialize(base shared.CommodityID, at shared.DateTime) error {
	if s.IsInitialized() {
		return shared.Conflict("the system is already initialized").Reason("ALREADY_INITIALIZED")
	}
	if _, err := s.set(shared.SettingBaseCommodityID, shared.SettingValue(strconv.FormatInt(int64(base), 10)), true); err != nil {
		return err
	}
	_, err := s.set(shared.SettingInitializedAt, shared.SettingValue(strconv.FormatInt(int64(at), 10)), true)
	return err
}

// SetLanguage фиксирует язык данных при System.Init (readonly-настройка).
func (s *Settings) SetLanguage(l shared.DataLanguage) error {
	_, err := s.set(shared.SettingDataLanguage, shared.SettingValue(shared.NormalizeLanguage(l)), true)
	return err
}

// Repository — репозиторий агрегата Settings.
type Repository interface {
	// Load читает описания ключей и сохранённые значения.
	Load(ctx context.Context) (*Settings, error)
	// Save записывает изменённые настройки.
	Save(ctx context.Context, s *Settings, now shared.DateTime) error
}
