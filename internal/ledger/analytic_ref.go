package ledger

import (
	"fmt"
	"strconv"
)

// Имена параметров нарушений.
const (
	// ParamFullCode - полный код.
	ParamFullCode = "full_code"
	// ParamName - название.
	ParamName = "name"
)

// AnalyticSetRefSeparator - разделитель кодов и названий значений в AnalyticSetRef.
const AnalyticSetRefSeparator = "; "

// AnalyticSetRef - краткие сведения о наборе аналитик в проводке или документе; нулевой ID - набор не задан. Code и
// Name - полные коды и названия значений набора в порядке приоритета аналитик через AnalyticSetRefSeparator.
type AnalyticSetRef struct {
	ID   AnalyticSetID
	Code string
	Name string
}

// Ref возвращает краткие сведения о наборе: коды и названия его значений (Items - в порядке приоритета аналитик).
func (s AnalyticSet) Ref() AnalyticSetRef {
	ref := AnalyticSetRef{ID: s.ID}
	for i, it := range s.Items {
		if i > 0 {
			ref.Code += AnalyticSetRefSeparator
			ref.Name += AnalyticSetRefSeparator
		}
		ref.Code += it.Value.FullCode
		ref.Name += it.Value.Name
	}
	return ref
}

// Ключи переводов и пути полей нарушений ссылок на наборы аналитик.
const (
	KeyBatchAnalyticSetUnknown = "error.batch_analytic_set_unknown"

	// FieldAccountDefaultAnalyticSet - поле нарушений набора аналитик по умолчанию счета.
	FieldAccountDefaultAnalyticSet      = "default_analytic_set_id"
	KeyAccountDefaultAnalyticSetUnknown = "error.account_default_analytic_set_unknown"

	// KeyAnalyticInUse - наборы со значениями аналитики используются: удалить аналитику нельзя.
	KeyAnalyticInUse = "error.analytic_in_use"
	// KeyAnalyticValueInUse - наборы со значением (или его потомком) используются: удалить значение нельзя.
	KeyAnalyticValueInUse = "error.analytic_value_in_use"
)

// LineAnalyticSetField возвращает путь поля набора аналитик строки с номером i.
func LineAnalyticSetField(i int) string { return "lines[" + strconv.Itoa(i) + "].analytic_set_id" }

// UnknownBatchAnalyticSet создает нарушение "набора аналитик проводки с номером index нет в БД".
func UnknownBatchAnalyticSet(index int, id AnalyticSetID) Violation {
	return idViolation(LineAnalyticSetField(index), KeyBatchAnalyticSetUnknown, int64(id), fmt.Sprintf("unknown analytic set %d", id))
}

// AccountDefaultAnalyticSetUnknown создает нарушение "набора аналитик по умолчанию нет в БД".
func AccountDefaultAnalyticSetUnknown(id AnalyticSetID) Violation {
	return idViolation(FieldAccountDefaultAnalyticSet, KeyAccountDefaultAnalyticSetUnknown, int64(id),
		fmt.Sprintf("default analytic set %d does not exist", id))
}

// AnalyticInUse создает нарушение "наборы со значениями аналитики используются, удалить нельзя".
func AnalyticInUse(id AnalyticID) Violation {
	return Violation{Field: FieldAnalyticID, Key: KeyAnalyticInUse,
		Message: fmt.Sprintf("values of analytic %d are used in analytic sets that are referenced", id)}
}

// AnalyticValueInUse создает нарушение "наборы со значением или его потомком используются, удалить нельзя".
func AnalyticValueInUse(id AnalyticValueID) Violation {
	return Violation{Field: FieldAnalyticID, Key: KeyAnalyticValueInUse,
		Message: fmt.Sprintf("analytic value %d or its descendants are used in analytic sets that are referenced", id)}
}
