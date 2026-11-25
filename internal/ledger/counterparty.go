package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений создания, изменения и удаления контрагента.
const (
	FieldCounterpartyParent = "parent_id"
	FieldCounterpartyCode   = "code"
	FieldCounterpartyName   = "name"
	// FieldCounterpartyID - поле нарушений удаления контрагента.
	FieldCounterpartyID = "id"
	// FieldCounterpartyIncomeAccount - поле нарушений счета источника поступлений.
	FieldCounterpartyIncomeAccount = "income_account_id"
	// FieldCounterpartyWriteoffAccount - поле нарушений счета списания.
	FieldCounterpartyWriteoffAccount = "writeoff_account_id"

	KeyCounterpartyCodeInvalid   = "error.counterparty_code_invalid"
	KeyCounterpartyCodeDuplicate = "error.counterparty_code_duplicate"
	KeyCounterpartyNameRequired  = "error.counterparty_name_required"
	KeyCounterpartyParentUnknown = "error.counterparty_parent_unknown"
	KeyCounterpartyParentCycle   = "error.counterparty_parent_cycle"
	KeyCounterpartyHasChildren   = "error.counterparty_has_children"
	KeyCounterpartyHasOperations = "error.counterparty_has_operations"
	// KeyCounterpartyDefaultOfAccount - контрагент задан контрагентом по умолчанию у счета.
	KeyCounterpartyDefaultOfAccount = "error.counterparty_default_of_account"
	// KeyCounterpartyDefaultOfSalaryAccount - контрагент задан по умолчанию у вида начисления или удержания по зарплате.
	KeyCounterpartyDefaultOfSalaryAccount = "error.counterparty_default_of_salary_account"
	// KeyCounterpartyIncomeAccountUnknown - счета источника поступлений нет в справочнике.
	KeyCounterpartyIncomeAccountUnknown = "error.counterparty_income_account_unknown"
	// KeyCounterpartyIncomeAccountInvalid - счет источника поступлений виртуальный или торговый.
	KeyCounterpartyIncomeAccountInvalid = "error.counterparty_income_account_invalid"
	// KeyCounterpartyWriteoffAccountUnknown - счета списания нет в справочнике.
	KeyCounterpartyWriteoffAccountUnknown = "error.counterparty_writeoff_account_unknown"
	// KeyCounterpartyWriteoffAccountInvalid - счет списания виртуальный или торговый.
	KeyCounterpartyWriteoffAccountInvalid = "error.counterparty_writeoff_account_invalid"
)

// Имена параметров нарушений.
const (
	// ParamFullCode - полный код.
	ParamFullCode = "full_code"
	// ParamName - название.
	ParamName = "name"
)

// CounterpartyID - идентификатор контрагента (counterparty.id).
type CounterpartyID int64

// CounterpartyCode - один сегмент кода контрагента; правила те же, что у кода счета.
type CounterpartyCode string

// Validate проверяет сегмент кода.
func (c CounterpartyCode) Validate() error { return validateCodeSegment("counterparty", string(c)) }

// CounterpartyFullCode склеивает сегменты во внутренний полный код (разделитель тот же, что у счетов).
func CounterpartyFullCode(segments ...CounterpartyCode) string {
	parts := make([]string, len(segments))
	for i, s := range segments {
		parts[i] = string(s)
	}
	return strings.Join(parts, FullCodeSeparator)
}

// CounterpartyRef - краткие сведения о контрагенте в проводке; нулевой ID - контрагент не выбран.
type CounterpartyRef struct {
	ID       CounterpartyID
	FullCode string
	Name     string
}

// CounterpartyRow - строка таблицы контрагентов (вложенные множества).
type CounterpartyRow struct {
	ID       CounterpartyID
	Lft, Rgt int64
	// Level - глубина вложенности: 0 у контрагентов верхнего уровня.
	Level int32
	Code  CounterpartyCode
	// FullCode - коды предков и самого контрагента через FullCodeSeparator.
	FullCode string
	Name     string
	// HasOperations - есть проводки с контрагентом (в том числе в непроведенных операциях) или он задан в обмене валюты.
	HasOperations bool
	// IncomeAccount - собственный счет источника поступлений; нулевой ID - не задан.
	IncomeAccount AccountRef
	// IncomeAccountEffective - действующий счет: собственный либо ближайшего предка с заданным; нулевой ID - нет.
	IncomeAccountEffective AccountRef
	// WriteoffAccount - собственный счет списания; нулевой ID - не задан.
	WriteoffAccount AccountRef
	// WriteoffAccountEffective - действующий счет списания: собственный либо ближайшего предка с заданным; нулевой ID - нет.
	WriteoffAccountEffective AccountRef
}

// Counterparty - контрагент в дереве с вычисленным родителем.
type Counterparty struct {
	CounterpartyRow
	// ParentID - ближайший предок; 0 у контрагентов верхнего уровня.
	ParentID    CounterpartyID
	HasChildren bool
}

// BuildCounterpartyTree вычисляет родителя и признак наличия потомков у строк, упорядоченных по lft
// (обход в глубину).
func BuildCounterpartyTree(rows []CounterpartyRow) []Counterparty {
	parents := treeParents(len(rows), func(i int) int64 { return rows[i].Lft }, func(i int) int64 { return rows[i].Rgt })
	res := make([]Counterparty, len(rows))
	for i, r := range rows {
		res[i] = Counterparty{CounterpartyRow: r, HasChildren: r.Rgt-r.Lft > 1}
		if parents[i] >= 0 {
			res[i].ParentID = rows[parents[i]].ID
		}
	}
	return res
}

// CounterpartyInput - значения контрагента при создании и изменении.
type CounterpartyInput struct {
	// Parent - родитель; 0 - контрагент верхнего уровня.
	Parent CounterpartyID
	Code   CounterpartyCode
	Name   string
	// IncomeAccount - счет источника поступлений (не виртуальный и не торговый); 0 - не задан.
	IncomeAccount AccountID
	// WriteoffAccount - счет списания (не виртуальный и не торговый); 0 - не задан.
	WriteoffAccount AccountID
}

// CounterpartyInputViolations проверяет значения контрагента, не требующие БД: сегмент кода и название.
func CounterpartyInputViolations(in CounterpartyInput) []Violation {
	var vs []Violation
	if in.Code.Validate() != nil {
		vs = append(vs, CounterpartyCodeInvalid(in.Code))
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, CounterpartyNameRequired())
	}
	return vs
}

// CounterpartyCodeInvalid создает нарушение "сегмент кода пуст, содержит '~' или краевые пробелы".
func CounterpartyCodeInvalid(code CounterpartyCode) Violation {
	return Violation{Field: FieldCounterpartyCode, Key: KeyCounterpartyCodeInvalid,
		Message: fmt.Sprintf("counterparty code %q is invalid: %v", string(code), code.Validate())}
}

// CounterpartyNameRequired создает нарушение "название контрагента пусто".
func CounterpartyNameRequired() Violation {
	return Violation{Field: FieldCounterpartyName, Key: KeyCounterpartyNameRequired, Message: "counterparty name is empty"}
}

// CounterpartyCodeDuplicate создает нарушение "полный код уже занят другим контрагентом". Field - поле,
// изменение которого привело к конфликту (код или родитель).
func CounterpartyCodeDuplicate(field, fullCode string) Violation {
	return Violation{Field: field, Key: KeyCounterpartyCodeDuplicate, Params: map[string]string{ParamFullCode: fullCode},
		Message: fmt.Sprintf("counterparty with full code %q already exists", fullCode)}
}

// CounterpartyParentUnknown создает нарушение "родителя нет".
func CounterpartyParentUnknown(id CounterpartyID) Violation {
	return Violation{Field: FieldCounterpartyParent, Key: KeyCounterpartyParentUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("parent counterparty %d does not exist", id)}
}

// CounterpartyParentCycle создает нарушение "родитель - сам контрагент или его потомок".
func CounterpartyParentCycle(id, parent CounterpartyID) Violation {
	return Violation{Field: FieldCounterpartyParent, Key: KeyCounterpartyParentCycle,
		Message: fmt.Sprintf("counterparty %d cannot be moved under its own subtree (counterparty %d)", id, parent)}
}

// CounterpartyHasChildren создает нарушение "у контрагента есть потомки, удалить нельзя".
func CounterpartyHasChildren(id CounterpartyID) Violation {
	return Violation{Field: FieldCounterpartyID, Key: KeyCounterpartyHasChildren,
		Message: fmt.Sprintf("counterparty %d has children", id)}
}

// CounterpartyHasOperations создает нарушение "у контрагента есть проводки, удалить нельзя".
func CounterpartyHasOperations(id CounterpartyID) Violation {
	return Violation{Field: FieldCounterpartyID, Key: KeyCounterpartyHasOperations,
		Message: fmt.Sprintf("counterparty %d has operations", id)}
}

// CounterpartyDefaultOfAccount создает нарушение "контрагент задан по умолчанию у счета, удалить нельзя";
// accountFullCode - полный код первого такого счета.
func CounterpartyDefaultOfAccount(id CounterpartyID, accountFullCode string) Violation {
	return Violation{Field: FieldCounterpartyID, Key: KeyCounterpartyDefaultOfAccount,
		Params:  map[string]string{ParamFullCode: accountFullCode},
		Message: fmt.Sprintf("counterparty %d is the default counterparty of account %q", id, accountFullCode)}
}

// CounterpartyDefaultOfSalaryAccount создает нарушение "контрагент задан по умолчанию у вида начисления или удержания,
// удалить нельзя"; name - название первого такого вида.
func CounterpartyDefaultOfSalaryAccount(id CounterpartyID, name string) Violation {
	return Violation{Field: FieldCounterpartyID, Key: KeyCounterpartyDefaultOfSalaryAccount,
		Params:  map[string]string{"name": name},
		Message: fmt.Sprintf("counterparty %d is the default counterparty of salary account %q", id, name)}
}

// CounterpartyIncomeAccountUnknown создает нарушение "счета источника поступлений нет в справочнике".
func CounterpartyIncomeAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldCounterpartyIncomeAccount, Key: KeyCounterpartyIncomeAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("income account %d does not exist", id)}
}

// CounterpartyIncomeAccountInvalid создает нарушение "счет источника поступлений виртуальный или торговый".
func CounterpartyIncomeAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldCounterpartyIncomeAccount, Key: KeyCounterpartyIncomeAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("income account %d is virtual or trading", id)}
}

// CounterpartyWriteoffAccountUnknown создает нарушение "счета списания нет в справочнике".
func CounterpartyWriteoffAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldCounterpartyWriteoffAccount, Key: KeyCounterpartyWriteoffAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("writeoff account %d does not exist", id)}
}

// CounterpartyWriteoffAccountInvalid создает нарушение "счет списания виртуальный или торговый".
func CounterpartyWriteoffAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldCounterpartyWriteoffAccount, Key: KeyCounterpartyWriteoffAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("writeoff account %d is virtual or trading", id)}
}

// CounterpartyRequirement - признак счета "проводки требуют контрагента".
type CounterpartyRequirement int

const (
	// RequirementInherit - значение берется у ближайшего предка с заданным значением (иначе "нет"); в БД NULL.
	RequirementInherit CounterpartyRequirement = iota
	// RequirementYes - строки проводок по счету требуют контрагента; в БД 1.
	RequirementYes
	// RequirementNo - строки по счету не должны иметь контрагента; в БД 0.
	RequirementNo
)

// Valid сообщает, что значение одно из трех известных.
func (r CounterpartyRequirement) Valid() bool { return r >= RequirementInherit && r <= RequirementNo }

// DBValue возвращает значение для столбца counterparty_required: nil, 1 или 0.
func (r CounterpartyRequirement) DBValue() any {
	switch r {
	case RequirementYes:
		return 1
	case RequirementNo:
		return 0
	}
	return nil
}

// RequirementFromDB переводит значение столбца counterparty_required (null - NULL) в признак.
func RequirementFromDB(value int64, null bool) CounterpartyRequirement {
	switch {
	case null:
		return RequirementInherit
	case value == 1:
		return RequirementYes
	}
	return RequirementNo
}

// Пути поля и ключ перевода нарушения признака счета.
const (
	FieldAccountCounterpartyRequired = "counterparty_required"

	// FieldAccountDefaultCounterparty - поле нарушений контрагента по умолчанию.
	FieldAccountDefaultCounterparty = "default_counterparty_id"

	KeyAccountCounterpartyTrading        = "error.account_counterparty_trading"
	KeyAccountDefaultCounterpartyUnknown = "error.account_default_counterparty_unknown"
)

// AccountDefaultCounterpartyUnknown создает нарушение "контрагента по умолчанию нет в справочнике".
func AccountDefaultCounterpartyUnknown(id CounterpartyID) Violation {
	return Violation{Field: FieldAccountDefaultCounterparty, Key: KeyAccountDefaultCounterpartyUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("default counterparty %d does not exist", id)}
}

// AccountCounterpartyTrading создает нарушение "у торгового счета нельзя требовать контрагента".
func AccountCounterpartyTrading(id AccountID) Violation {
	return Violation{Field: FieldAccountCounterpartyRequired, Key: KeyAccountCounterpartyTrading,
		Message: fmt.Sprintf("trading account %d cannot require a counterparty", id)}
}

// Ключи переводов нарушений контрагента в проводках.
const (
	KeyBatchCounterpartyUnknown   = "error.batch_counterparty_unknown"
	KeyBatchCounterpartyRequired  = "error.batch_counterparty_required"
	KeyBatchCounterpartyForbidden = "error.batch_counterparty_forbidden"
)

// LineCounterpartyField возвращает путь поля контрагента проводки с номером i.
func LineCounterpartyField(i int) string { return "lines[" + strconv.Itoa(i) + "].counterparty_id" }

// UnknownBatchCounterparty создает нарушение "контрагента проводки с номером index нет в БД".
func UnknownBatchCounterparty(index int, id CounterpartyID) Violation {
	return Violation{Field: LineCounterpartyField(index), Key: KeyBatchCounterpartyUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("unknown counterparty %d", id)}
}

// BatchCounterpartyRequired создает нарушение "счет проводки требует контрагента, а он не выбран".
func BatchCounterpartyRequired(index int) Violation {
	return Violation{Field: LineCounterpartyField(index), Key: KeyBatchCounterpartyRequired,
		Message: fmt.Sprintf("line %d requires a counterparty", index)}
}

// BatchCounterpartyForbidden создает нарушение "счет проводки не допускает контрагента, а он выбран".
func BatchCounterpartyForbidden(index int) Violation {
	return Violation{Field: LineCounterpartyField(index), Key: KeyBatchCounterpartyForbidden,
		Message: fmt.Sprintf("line %d must not have a counterparty", index)}
}
