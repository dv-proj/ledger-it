package ledger

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений аналитик, их значений и наборов.
const (
	FieldAnalyticCode = "code"
	FieldAnalyticName = "name"
	// FieldAnalyticID - поле нарушений изменения и удаления аналитики, изменения и удаления значения.
	FieldAnalyticID = "id"
	// FieldAnalyticValueAnalytic - поле аналитики значения.
	FieldAnalyticValueAnalytic = "analytic_id"
	FieldAnalyticValueParent   = "parent_id"
	FieldAnalyticValueCode     = "code"
	FieldAnalyticValueName     = "name"
	// FieldAnalyticSetItems - поле нарушений состава набора.
	FieldAnalyticSetItems = "items"

	KeyAnalyticCodeInvalid   = "error.analytic_code_invalid"
	KeyAnalyticCodeDuplicate = "error.analytic_code_duplicate"
	KeyAnalyticNameRequired  = "error.analytic_name_required"
	KeyAnalyticUnknown       = "error.analytic_unknown"

	KeyAnalyticValueUnknown             = "error.analytic_value_unknown"
	KeyAnalyticValueAnalyticChange      = "error.analytic_value_analytic_change"
	KeyAnalyticValueCodeInvalid         = "error.analytic_value_code_invalid"
	KeyAnalyticValueCodeDuplicate       = "error.analytic_value_code_duplicate"
	KeyAnalyticValueNameRequired        = "error.analytic_value_name_required"
	KeyAnalyticValueParentUnknown       = "error.analytic_value_parent_unknown"
	KeyAnalyticValueParentOtherAnalytic = "error.analytic_value_parent_other_analytic"
	KeyAnalyticValueParentCycle         = "error.analytic_value_parent_cycle"
	KeyAnalyticValueHasChildren         = "error.analytic_value_has_children"
	KeyAnalyticValueOtherAnalytic       = "error.analytic_value_other_analytic"

	KeyAnalyticSetEmpty             = "error.analytic_set_empty"
	KeyAnalyticSetDuplicateAnalytic = "error.analytic_set_duplicate_analytic"
)

// ParamCode - параметр нарушения: код.
const ParamCode = "code"

// AnalyticSortStep - шаг sort_order: новая аналитика встает последней с max(sort_order) + AnalyticSortStep.
const AnalyticSortStep = 100

// AnalyticID - идентификатор аналитики (analytic.id).
type AnalyticID int64

// AnalyticCode - код аналитики: первый сегмент полных кодов ее значений.
type AnalyticCode string

// Validate проверяет код аналитики (правила те же, что у сегмента кода счета).
func (c AnalyticCode) Validate() error { return validateCodeSegment("analytic", string(c)) }

// Analytic - вид аналитики.
type Analytic struct {
	ID   AnalyticID
	Code AnalyticCode
	Name string
	// SortOrder - приоритет: чем меньше, тем выше.
	SortOrder int64
	// CheckHierarchy - проверять иерархию: значение аналитики в проводках документа должно совпадать со значением
	// набора по умолчанию счета проводки или лежать ниже него. По умолчанию выключено.
	CheckHierarchy bool
}

// AnalyticInput - значения аналитики при создании и изменении.
type AnalyticInput struct {
	Code AnalyticCode
	Name string
	// CheckHierarchy - см. Analytic.CheckHierarchy.
	CheckHierarchy bool
}

// AnalyticInputViolations проверяет значения аналитики, не требующие БД: код и название.
func AnalyticInputViolations(in AnalyticInput) []Violation {
	var vs []Violation
	if err := in.Code.Validate(); err != nil {
		vs = append(vs, Violation{Field: FieldAnalyticCode, Key: KeyAnalyticCodeInvalid,
			Message: fmt.Sprintf("analytic code %q is invalid: %v", string(in.Code), err)})
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, Violation{Field: FieldAnalyticName, Key: KeyAnalyticNameRequired, Message: "analytic name is empty"})
	}
	return vs
}

// AnalyticCodeDuplicate создает нарушение "код занят другой аналитикой".
func AnalyticCodeDuplicate(code AnalyticCode) Violation {
	return Violation{Field: FieldAnalyticCode, Key: KeyAnalyticCodeDuplicate, Params: map[string]string{ParamCode: string(code)},
		Message: fmt.Sprintf("analytic with code %q already exists", string(code))}
}

// AnalyticUnknown создает нарушение "аналитики нет" в поле field.
func AnalyticUnknown(field string, id AnalyticID) Violation {
	return Violation{Field: field, Key: KeyAnalyticUnknown, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("analytic %d does not exist", id)}
}

// AnalyticValueID - идентификатор значения аналитики (analytic_value.id).
type AnalyticValueID int64

// AnalyticValueCode - сегмент кода значения аналитики.
type AnalyticValueCode string

// Validate проверяет сегмент кода значения.
func (c AnalyticValueCode) Validate() error { return validateCodeSegment("analytic value", string(c)) }

// AnalyticValueFullCode склеивает код аналитики и сегменты кодов значений во внутренний полный код.
func AnalyticValueFullCode(analytic AnalyticCode, segments ...AnalyticValueCode) string {
	parts := make([]string, 0, len(segments)+1)
	parts = append(parts, string(analytic))
	for _, s := range segments {
		parts = append(parts, string(s))
	}
	return strings.Join(parts, FullCodeSeparator)
}

// AnalyticValueRow - строка таблицы значений аналитик (вложенные множества).
type AnalyticValueRow struct {
	ID       AnalyticValueID
	Analytic AnalyticID
	Lft, Rgt int64
	// Level - глубина вложенности: 0 у значений верхнего уровня аналитики.
	Level int32
	Code  AnalyticValueCode
	// FullCode - код аналитики, коды предков и самого значения через FullCodeSeparator.
	FullCode string
	Name     string
}

// AnalyticValue - значение аналитики в дереве с вычисленным родителем.
type AnalyticValue struct {
	AnalyticValueRow
	// ParentID - ближайший предок; 0 у значений верхнего уровня.
	ParentID    AnalyticValueID
	HasChildren bool
}

// BuildAnalyticValueTree вычисляет родителя и признак наличия потомков у строк, упорядоченных по lft
// (обход в глубину).
func BuildAnalyticValueTree(rows []AnalyticValueRow) []AnalyticValue {
	parents := treeParents(len(rows), func(i int) int64 { return rows[i].Lft }, func(i int) int64 { return rows[i].Rgt })
	res := make([]AnalyticValue, len(rows))
	for i, r := range rows {
		res[i] = AnalyticValue{AnalyticValueRow: r, HasChildren: r.Rgt-r.Lft > 1}
		if parents[i] >= 0 {
			res[i].ParentID = rows[parents[i]].ID
		}
	}
	return res
}

// AnalyticValueInput - значения значения аналитики при создании и изменении.
type AnalyticValueInput struct {
	// Analytic - аналитика значения; при изменении совпадает с текущей.
	Analytic AnalyticID
	// Parent - родитель той же аналитики; 0 - верхний уровень аналитики.
	Parent AnalyticValueID
	Code   AnalyticValueCode
	Name   string
}

// AnalyticValueInputViolations проверяет значения, не требующие БД: сегмент кода и название.
func AnalyticValueInputViolations(in AnalyticValueInput) []Violation {
	var vs []Violation
	if err := in.Code.Validate(); err != nil {
		vs = append(vs, Violation{Field: FieldAnalyticValueCode, Key: KeyAnalyticValueCodeInvalid,
			Message: fmt.Sprintf("analytic value code %q is invalid: %v", string(in.Code), err)})
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, Violation{Field: FieldAnalyticValueName, Key: KeyAnalyticValueNameRequired,
			Message: "analytic value name is empty"})
	}
	return vs
}

// AnalyticValueUnknown создает нарушение "значения нет" в поле field.
func AnalyticValueUnknown(field string, id AnalyticValueID) Violation {
	return Violation{Field: field, Key: KeyAnalyticValueUnknown, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("analytic value %d does not exist", id)}
}

// AnalyticValueAnalyticChange создает нарушение "значение нельзя перенести в другую аналитику".
func AnalyticValueAnalyticChange(id AnalyticValueID) Violation {
	return Violation{Field: FieldAnalyticValueAnalytic, Key: KeyAnalyticValueAnalyticChange,
		Message: fmt.Sprintf("analytic value %d cannot be moved to another analytic", id)}
}

// AnalyticValueCodeDuplicate создает нарушение "полный код занят другим значением". Field - поле, изменение
// которого привело к конфликту (код или родитель).
func AnalyticValueCodeDuplicate(field, fullCode string) Violation {
	return Violation{Field: field, Key: KeyAnalyticValueCodeDuplicate, Params: map[string]string{ParamFullCode: fullCode},
		Message: fmt.Sprintf("analytic value with full code %q already exists", fullCode)}
}

// AnalyticValueParentUnknown создает нарушение "родителя нет".
func AnalyticValueParentUnknown(id AnalyticValueID) Violation {
	return Violation{Field: FieldAnalyticValueParent, Key: KeyAnalyticValueParentUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("parent analytic value %d does not exist", id)}
}

// AnalyticValueParentOtherAnalytic создает нарушение "родитель принадлежит другой аналитике".
func AnalyticValueParentOtherAnalytic(parent AnalyticValueID, analytic AnalyticID) Violation {
	return Violation{Field: FieldAnalyticValueParent, Key: KeyAnalyticValueParentOtherAnalytic,
		Message: fmt.Sprintf("parent analytic value %d does not belong to analytic %d", parent, analytic)}
}

// AnalyticValueParentCycle создает нарушение "родитель - само значение или его потомок".
func AnalyticValueParentCycle(id, parent AnalyticValueID) Violation {
	return Violation{Field: FieldAnalyticValueParent, Key: KeyAnalyticValueParentCycle,
		Message: fmt.Sprintf("analytic value %d cannot be moved under its own subtree (value %d)", id, parent)}
}

// AnalyticValueHasChildren создает нарушение "у значения есть потомки, удалить нельзя".
func AnalyticValueHasChildren(id AnalyticValueID) Violation {
	return Violation{Field: FieldAnalyticID, Key: KeyAnalyticValueHasChildren,
		Message: fmt.Sprintf("analytic value %d has children", id)}
}

// AnalyticValueOtherAnalytic создает нарушение состава набора "значение принадлежит другой аналитике".
func AnalyticValueOtherAnalytic(id AnalyticValueID, analytic AnalyticID) Violation {
	return Violation{Field: FieldAnalyticSetItems, Key: KeyAnalyticValueOtherAnalytic,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("analytic value %d does not belong to analytic %d", id, analytic)}
}

// AnalyticSetID - идентификатор набора значений аналитик (analytic_set.id).
type AnalyticSetID int64

// AnalyticPair - пара "аналитика = значение": элемент состава набора или условие фильтра наборов.
type AnalyticPair struct {
	Analytic AnalyticID
	Value    AnalyticValueID
}

// AnalyticSignature строит сигнатуру набора: пары "analytic_id:value_id" по возрастанию analytic_id через "|".
// Порядок по id аналитики, не по приоритету: перестановка аналитик сигнатуру не меняет.
func AnalyticSignature(pairs []AnalyticPair) string {
	sorted := slices.Clone(pairs)
	slices.SortFunc(sorted, func(a, b AnalyticPair) int {
		if c := cmp.Compare(a.Analytic, b.Analytic); c != 0 {
			return c
		}
		return cmp.Compare(a.Value, b.Value)
	})
	parts := make([]string, len(sorted))
	for i, p := range sorted {
		parts[i] = strconv.FormatInt(int64(p.Analytic), 10) + ":" + strconv.FormatInt(int64(p.Value), 10)
	}
	return strings.Join(parts, "|")
}

// AnalyticSetPairsViolations проверяет состав набора без БД: он не пуст и в нем не более одного значения каждой
// аналитики.
func AnalyticSetPairsViolations(pairs []AnalyticPair) []Violation {
	if len(pairs) == 0 {
		return []Violation{{Field: FieldAnalyticSetItems, Key: KeyAnalyticSetEmpty, Message: "analytic set is empty"}}
	}
	var vs []Violation
	seen := map[AnalyticID]bool{}
	reported := map[AnalyticID]bool{}
	for _, p := range pairs {
		if seen[p.Analytic] && !reported[p.Analytic] {
			reported[p.Analytic] = true
			vs = append(vs, Violation{Field: FieldAnalyticSetItems, Key: KeyAnalyticSetDuplicateAnalytic,
				Params:  map[string]string{"id": strconv.FormatInt(int64(p.Analytic), 10)},
				Message: fmt.Sprintf("analytic %d occurs in the set more than once", p.Analytic)})
		}
		seen[p.Analytic] = true
	}
	return vs
}

// AnalyticSetItem - значение аналитики в наборе.
type AnalyticSetItem struct {
	Analytic AnalyticID
	Value    AnalyticValue
}

// AnalyticSet - набор значений аналитик; Items - в порядке приоритета аналитик.
type AnalyticSet struct {
	ID        AnalyticSetID
	Signature string
	Items     []AnalyticSetItem
}

// Pairs возвращает состав набора парами "аналитика = значение" в порядке Items.
func (s AnalyticSet) Pairs() []AnalyticPair {
	pairs := make([]AnalyticPair, len(s.Items))
	for i, it := range s.Items {
		pairs[i] = AnalyticPair{Analytic: it.Analytic, Value: it.Value.ID}
	}
	return pairs
}

// MergeAnalyticSets объединяет набор шапки документа header и набор строки line для проводок строки. Пустой набор
// строки - id набора шапки как есть, пустая шапка (или тот же набор) - id набора строки, оба пусты - 0; в этих случаях
// pairs = nil. Иначе id = 0, а pairs - состав объединенного набора (его находят по сигнатуре или создают): пары шапки,
// значения аналитик, заданных и в строке, заменяются значениями строки, аналитики только строки добавляются в конце.
func MergeAnalyticSets(header, line AnalyticSet) (id AnalyticSetID, pairs []AnalyticPair) {
	switch {
	case line.ID == 0:
		return header.ID, nil
	case header.ID == 0 || header.ID == line.ID:
		return line.ID, nil
	}
	return 0, MergeAnalyticPairs(header.Pairs(), line.Pairs())
}

// MergeAnalyticPairs возвращает объединение составов: пары header, у аналитик, заданных и в line, - значение из line;
// затем пары line с аналитиками, которых нет в header.
func MergeAnalyticPairs(header, line []AnalyticPair) []AnalyticPair {
	res := slices.Clone(header)
	for _, p := range line {
		if i := slices.IndexFunc(res, func(h AnalyticPair) bool { return h.Analytic == p.Analytic }); i >= 0 {
			res[i].Value = p.Value
			continue
		}
		res = append(res, p)
	}
	return res
}

// AnalyticSetFilter - отбор наборов: условия через И; значение-группа включает своих потомков.
type AnalyticSetFilter struct {
	Conditions []AnalyticPair
}

// DefaultAnalytic - аналитика, создаваемая в новой БД, с одним значением верхнего уровня.
type DefaultAnalytic struct {
	Code AnalyticCode
	// NameKey - ключ перевода названия аналитики.
	NameKey string
	// ValueCode и ValueNameKey - код и ключ перевода названия значения верхнего уровня.
	ValueCode    AnalyticValueCode
	ValueNameKey string
}

// Код и ключ перевода значения, которое получает каждая аналитика новой БД.
const (
	DefaultAnalyticValueCode    AnalyticValueCode = "MAIN"
	DefaultAnalyticValueNameKey string            = "seed.analytic_value.main"
)

// CounterpartyAnalyticCode - код аналитики контрагентов: она заменяет справочник контрагентов.
const CounterpartyAnalyticCode AnalyticCode = "COUNTERPARTY"

// DefaultAnalytics возвращает аналитики новой БД в порядке приоритета.
func DefaultAnalytics() []DefaultAnalytic {
	return []DefaultAnalytic{
		{Code: "PROJECT", NameKey: "seed.analytic.project",
			ValueCode: DefaultAnalyticValueCode, ValueNameKey: DefaultAnalyticValueNameKey},
		{Code: "COST_CENTER", NameKey: "seed.analytic.cost_center",
			ValueCode: DefaultAnalyticValueCode, ValueNameKey: DefaultAnalyticValueNameKey},
		{Code: CounterpartyAnalyticCode, NameKey: "seed.analytic.counterparty",
			ValueCode: DefaultAnalyticValueCode, ValueNameKey: DefaultAnalyticValueNameKey},
	}
}
