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
	FieldAccountVirtual  = "is_virtual"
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
	// KeyAccountTopLevelMove - счет верхнего уровня нельзя сделать субсчетом, а субсчет - счетом верхнего уровня.
	KeyAccountTopLevelMove  = "error.account_top_level_move"
	KeyAccountTradingLocked = "error.account_trading_locked"
	// KeyAccountVirtualHasOperations - счету с операциями нельзя установить признак "виртуальный".
	KeyAccountVirtualHasOperations = "error.account_virtual_has_operations"
	// KeyAccountTradingDuplicate - у валюты уже есть торговый счет; параметр {currency_id} - код валюты.
	KeyAccountTradingDuplicate = "error.account_trading_duplicate"
	// KeyAccountKindReferenced - счет (или счет его поддерева) задан счетом по умолчанию группы номенклатуры: вид "торговый" задать нельзя.
	KeyAccountKindReferenced = "error.account_kind_referenced"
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
	// MoneyAccount - признак "денежный счет" (касса, банковский счет, карта): приход в документе «Движение по
	// счету» с такого корр. счета недопустим.
	MoneyAccount InheritedFlag
	// Virtual - виртуальный счет: в проводках не используется. У счета верхнего уровня всегда true.
	Virtual bool
	// DefaultAnalyticSet - набор аналитик по умолчанию; 0 - не задан. Наследуется от ближайшего предка с заданным
	// значением.
	DefaultAnalyticSet AnalyticSetID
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

// AccountTopLevelMove возвращает нарушение, если смена родителя переносит счет на верхний уровень или с него
// (cur и next - текущий и новый родитель, 0 - верхний уровень); иначе nil.
func AccountTopLevelMove(id, cur, next AccountID) []Violation {
	if (cur == 0) == (next == 0) {
		return nil
	}
	return []Violation{{Field: FieldAccountParent, Key: KeyAccountTopLevelMove,
		Message: fmt.Sprintf("account %d cannot be moved to or from the top level", id)}}
}

// IsTopLevelVirtual сообщает, виртуален ли новый счет с родителем parent: счет верхнего уровня всегда виртуальный.
func IsTopLevelVirtual(parent AccountID) bool { return parent == 0 }

// AccountTradingLocked создает нарушение "у торгового счета нельзя менять поле" (код, валюту, родителя).
func AccountTradingLocked(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyAccountTradingLocked,
		Message: fmt.Sprintf("field %s of trading account %d cannot be changed", field, id)}
}

// AccountVirtualHasOperations создает нарушение "по счету есть операции, виртуальным его сделать нельзя".
func AccountVirtualHasOperations(id AccountID) Violation {
	return Violation{Field: FieldAccountVirtual, Key: KeyAccountVirtualHasOperations,
		Message: fmt.Sprintf("account %d has operations and cannot be made virtual", id)}
}

// AccountTradingDuplicate создает нарушение "у валюты уже есть торговый счет": счет вида trading (не
// виртуальный) - торговый счет своей валюты, а их не более одного на валюту.
func AccountTradingDuplicate(field string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyAccountTradingDuplicate, Params: map[string]string{ParamCurrencyID: string(currency)},
		Message: fmt.Sprintf("currency %s already has a trading account", currency)}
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
