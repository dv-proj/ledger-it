package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений создания, изменения и удаления счета.
const (
	FieldAccountParent   = "parent_id"
	FieldAccountCode     = "code"
	FieldAccountName     = "name"
	FieldAccountCurrency = "currency_id"
	FieldAccountKind     = "kind_id"
	// FieldAccountID - поле нарушений удаления счета.
	FieldAccountID = "id"

	KeyAccountCodeInvalid     = "error.account_code_invalid"
	KeyAccountNameRequired    = "error.account_name_required"
	KeyAccountCodeDuplicate   = "error.account_code_duplicate"
	KeyAccountCurrencyUnknown = "error.account_currency_unknown"
	KeyAccountCurrencyLocked  = "error.account_currency_locked"
	KeyAccountKindUnknown     = "error.account_kind_unknown"
	KeyAccountKindMismatch    = "error.account_kind_mismatch"
	KeyAccountParentUnknown   = "error.account_parent_unknown"
	KeyAccountParentCycle     = "error.account_parent_cycle"
	KeyAccountTradingLocked   = "error.account_trading_locked"
	// KeyAccountTradingDuplicate - у валюты уже есть торговый счет; параметр {currency_id} - код валюты.
	KeyAccountTradingDuplicate = "error.account_trading_duplicate"
	KeyAccountHasChildren      = "error.account_has_children"
	KeyAccountHasOperations    = "error.account_has_operations"
	// KeyAccountKindReferenced - счет (или счет его поддерева) задан счетом по умолчанию контрагента или группы
	// номенклатуры: вид "торговый" задать нельзя.
	KeyAccountKindReferenced = "error.account_kind_referenced"
	// KeyAccountIncomeOfCounterparty - счет задан счетом источника поступлений контрагента; параметр {full_code}.
	KeyAccountIncomeOfCounterparty = "error.account_income_of_counterparty"
	// KeyAccountWriteoffOfCounterparty - счет задан счетом списания контрагента; параметр {full_code}.
	KeyAccountWriteoffOfCounterparty = "error.account_writeoff_of_counterparty"
	// KeyAccountDefaultOfItemGroup - счет задан счетом учета по умолчанию группы номенклатуры; параметр {full_code}.
	KeyAccountDefaultOfItemGroup = "error.account_default_of_item_group"
	// KeyAccountPeriodClose - счет задан счетом итога закрытия периода (period_close_setting).
	KeyAccountPeriodClose = "error.account_period_close"
	// KeyAccountKindPeriodClose - счет (или счет его поддерева) задан счетом итога закрытия периода: вид, отличный от
	// equity, задать нельзя.
	KeyAccountKindPeriodClose = "error.account_kind_period_close"
)

// AccountInput - значения счета при создании и изменении.
type AccountInput struct {
	// Parent - родитель; 0 - счет верхнего уровня.
	Parent AccountID
	Code   AccountCode
	Name   string
	// Currency - валюта счета.
	Currency CurrencyID
	// Kind - вид счета: нужен у счета верхнего уровня; у потомка пусто или равен виду родителя.
	Kind KindID
	// CounterpartyRequired - признак "вести по контрагентам"; у торгового счета значение "да" недопустимо.
	CounterpartyRequired InheritedFlag
	// MoneyAccount - признак "денежный счет" (касса, банковский счет, карта): приход в документе «Движение по
	// счету» с такого корр. счета недопустим.
	MoneyAccount InheritedFlag
	// DefaultCounterparty - контрагент по умолчанию; 0 - не задан. Наследуется от ближайшего предка с заданным значением.
	DefaultCounterparty CounterpartyID
}

// AccountInputViolations проверяет значения счета, не требующие БД: сегмент кода и название.
func AccountInputViolations(in AccountInput) []Violation {
	var vs []Violation
	if in.Code.Validate() != nil {
		vs = append(vs, AccountCodeInvalid(in.Code))
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, AccountNameRequired())
	}
	return vs
}

// AccountCodeInvalid создает нарушение "сегмент кода пуст, содержит '~' или краевые пробелы".
func AccountCodeInvalid(code AccountCode) Violation {
	return Violation{Field: FieldAccountCode, Key: KeyAccountCodeInvalid,
		Message: fmt.Sprintf("account code %q is invalid: %v", string(code), code.Validate())}
}

// AccountNameRequired создает нарушение "название счета пусто".
func AccountNameRequired() Violation {
	return Violation{Field: FieldAccountName, Key: KeyAccountNameRequired, Message: "account name is empty"}
}

// AccountCodeDuplicate создает нарушение "полный код уже занят другим счетом". Field - поле, изменение
// которого привело к конфликту (код или родитель).
func AccountCodeDuplicate(field, fullCode string) Violation {
	return Violation{Field: field, Key: KeyAccountCodeDuplicate, Params: map[string]string{ParamFullCode: fullCode},
		Message: fmt.Sprintf("account with full code %q already exists", fullCode)}
}

// AccountCurrencyUnknown создает нарушение "валюты счета нет в справочнике".
func AccountCurrencyUnknown(id CurrencyID) Violation {
	return Violation{Field: FieldAccountCurrency, Key: KeyAccountCurrencyUnknown, Params: map[string]string{"id": string(id)},
		Message: fmt.Sprintf("currency %q does not exist", string(id))}
}

// AccountCurrencyLocked создает нарушение "у счета есть проводки, валюту менять нельзя".
func AccountCurrencyLocked(id AccountID) Violation {
	return Violation{Field: FieldAccountCurrency, Key: KeyAccountCurrencyLocked,
		Message: fmt.Sprintf("currency of account %d cannot be changed: it has operations", id)}
}

// AccountKindUnknown создает нарушение "вида счета нет".
func AccountKindUnknown(id KindID) Violation {
	return Violation{Field: FieldAccountKind, Key: KeyAccountKindUnknown, Params: map[string]string{"id": string(id)},
		Message: fmt.Sprintf("account kind %q does not exist", string(id))}
}

// AccountKindMismatch создает нарушение "вид счета не совпадает с видом родителя (или менять его нельзя)".
func AccountKindMismatch(have, want KindID) Violation {
	return Violation{Field: FieldAccountKind, Key: KeyAccountKindMismatch,
		Message: fmt.Sprintf("account kind %q does not match required kind %q", string(have), string(want))}
}

// AccountParentUnknown создает нарушение "родителя нет".
func AccountParentUnknown(id AccountID) Violation {
	return Violation{Field: FieldAccountParent, Key: KeyAccountParentUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("parent account %d does not exist", id)}
}

// AccountParentCycle создает нарушение "родитель - сам счет или его потомок".
func AccountParentCycle(id, parent AccountID) Violation {
	return Violation{Field: FieldAccountParent, Key: KeyAccountParentCycle,
		Message: fmt.Sprintf("account %d cannot be moved under its own subtree (account %d)", id, parent)}
}

// AccountTradingLocked создает нарушение "у торгового счета нельзя менять поле" (код, валюту, родителя).
func AccountTradingLocked(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyAccountTradingLocked,
		Message: fmt.Sprintf("field %s of trading account %d cannot be changed", field, id)}
}

// AccountTradingDuplicate создает нарушение "у валюты уже есть торговый счет": счет вида trading (не
// виртуальный) - торговый счет своей валюты, а их не более одного на валюту.
func AccountTradingDuplicate(field string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyAccountTradingDuplicate, Params: map[string]string{ParamCurrencyID: string(currency)},
		Message: fmt.Sprintf("currency %s already has a trading account", currency)}
}

// AccountHasChildren создает нарушение "у счета есть субсчета, удалить нельзя".
func AccountHasChildren(id AccountID) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountHasChildren,
		Message: fmt.Sprintf("account %d has subaccounts", id)}
}

// AccountHasOperations создает нарушение "у счета есть проводки, удалить нельзя".
func AccountHasOperations(id AccountID) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountHasOperations,
		Message: fmt.Sprintf("account %d has operations", id)}
}

// AccountIncomeOfCounterparty создает нарушение "счет задан счетом источника поступлений контрагента, удалить
// нельзя"; counterpartyFullCode - полный код первого такого контрагента.
func AccountIncomeOfCounterparty(id AccountID, counterpartyFullCode string) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountIncomeOfCounterparty,
		Params:  map[string]string{ParamFullCode: counterpartyFullCode},
		Message: fmt.Sprintf("account %d is the income account of counterparty %q", id, counterpartyFullCode)}
}

// AccountWriteoffOfCounterparty создает нарушение "счет задан счетом списания контрагента, удалить нельзя";
// counterpartyFullCode - полный код первого такого контрагента.
func AccountWriteoffOfCounterparty(id AccountID, counterpartyFullCode string) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountWriteoffOfCounterparty,
		Params:  map[string]string{ParamFullCode: counterpartyFullCode},
		Message: fmt.Sprintf("account %d is the writeoff account of counterparty %q", id, counterpartyFullCode)}
}

// AccountDefaultOfItemGroup создает нарушение "счет задан счетом учета по умолчанию группы номенклатуры, удалить
// нельзя"; groupFullCode - полный код первой такой группы.
func AccountDefaultOfItemGroup(id AccountID, groupFullCode string) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountDefaultOfItemGroup,
		Params:  map[string]string{ParamFullCode: groupFullCode},
		Message: fmt.Sprintf("account %d is the default account of item group %q", id, groupFullCode)}
}

// AccountPeriodClose создает нарушение "счет задан счетом итога закрытия периода, удалить нельзя".
func AccountPeriodClose(id AccountID) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountPeriodClose,
		Message: fmt.Sprintf("account %d is a period close total account", id)}
}

// AccountKindPeriodClose создает нарушение "счет поддерева задан счетом итога закрытия периода, вид должен остаться
// equity".
func AccountKindPeriodClose(id AccountID) Violation {
	return Violation{Field: FieldAccountKind, Key: KeyAccountKindPeriodClose,
		Message: fmt.Sprintf("account %d or its subaccount is a period close total account and must stay equity", id)}
}

// AccountKindReferenced создает нарушение "счет задан счетом по умолчанию, торговым его сделать нельзя".
func AccountKindReferenced(id AccountID) Violation {
	return Violation{Field: FieldAccountKind, Key: KeyAccountKindReferenced,
		Message: fmt.Sprintf("account %d is used as an income, writeoff or default account and cannot become a trading account", id)}
}
