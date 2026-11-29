package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений мест хранения.
const (
	FieldLocationCode = "code"
	FieldLocationName = "name"
	// FieldLocationAccount - поле нарушений счета склада.
	FieldLocationAccount = "account_id"
	// FieldLocationID - поле нарушений удаления места хранения.
	FieldLocationID = "id"

	KeyLocationCodeInvalid   = "error.location_code_invalid"
	KeyLocationCodeDuplicate = "error.location_code_duplicate"
	KeyLocationNameRequired  = "error.location_name_required"
	KeyLocationNameDuplicate = "error.location_name_duplicate"
	KeyLocationHasStocks     = "error.location_has_stocks"
	// KeyLocationHasOperations - место хранения есть в проводках (проведенных или черновых): удалить нельзя.
	KeyLocationHasOperations = "error.location_has_operations"
	// KeyLocationAccountUnknown - счета склада нет в справочнике.
	KeyLocationAccountUnknown = "error.location_account_unknown"
	// KeyLocationAccountInvalid - счет склада виртуальный или торговый.
	KeyLocationAccountInvalid = "error.location_account_invalid"
	// KeyLocationAccountLocked - счет склада меняется при остатках на складе.
	KeyLocationAccountLocked = "error.location_account_locked"
	// KeyLocationAccountRequired - у склада документа нет счета (при разноске документа).
	KeyLocationAccountRequired = "error.location_account_required"
)

// DefaultLocationCode - код места хранения по умолчанию, которое добавляется в новую БД.
const DefaultLocationCode = "MAIN"

// DefaultLocationNameKey - ключ перевода названия места хранения по умолчанию.
const DefaultLocationNameKey = "location.main"

// LocationID - идентификатор места хранения (location.id).
type LocationID int64

// Location - место хранения.
type Location struct {
	ID   LocationID
	Code string
	Name string
	// HasStocks - есть остатки номенклатуры в этом месте.
	HasStocks bool
	// HasOperations - место хранения есть в проводках (ledger_trans), проведенных или черновых.
	HasOperations bool
	// Account - счет учета остатков склада; нулевой ID - не задан. Currency - его валюта (валюта остатков).
	Account  AccountRef
	Currency Currency
}

// LocationInput - значения места хранения при создании и изменении.
type LocationInput struct {
	Code string
	Name string
	// Account - счет учета остатков (не виртуальный и не торговый); 0 - не задан.
	Account AccountID
}

// validateTrimmedCode проверяет код без запретного символа '~': непустой, без краевых пробелов.
func validateTrimmedCode(what, s string, forbidSeparator bool) error {
	switch {
	case s == "":
		return fmt.Errorf("%s code is empty", what)
	case forbidSeparator && strings.Contains(s, FullCodeSeparator):
		return fmt.Errorf("%s code contains the full code separator", what)
	case strings.TrimSpace(s) != s:
		return fmt.Errorf("%s code has leading or trailing spaces", what)
	}
	return nil
}

// LocationInputViolations проверяет значения места хранения, не требующие БД: код и название.
func LocationInputViolations(in LocationInput) []Violation {
	var vs []Violation
	if err := validateTrimmedCode("location", in.Code, true); err != nil {
		vs = append(vs, Violation{Field: FieldLocationCode, Key: KeyLocationCodeInvalid,
			Message: fmt.Sprintf("location code %q is invalid: %v", in.Code, err)})
	}
	if strings.TrimSpace(in.Name) == "" {
		vs = append(vs, Violation{Field: FieldLocationName, Key: KeyLocationNameRequired, Message: "location name is empty"})
	}
	return vs
}

// LocationCodeDuplicate создает нарушение "код уже занят другим местом хранения".
func LocationCodeDuplicate(code string) Violation {
	return Violation{Field: FieldLocationCode, Key: KeyLocationCodeDuplicate, Params: map[string]string{"code": code},
		Message: fmt.Sprintf("location with code %q already exists", code)}
}

// LocationNameDuplicate создает нарушение "название уже занято другим местом хранения".
func LocationNameDuplicate(name string) Violation {
	return Violation{Field: FieldLocationName, Key: KeyLocationNameDuplicate, Params: map[string]string{ParamName: name},
		Message: fmt.Sprintf("location with name %q already exists", name)}
}

// LocationHasStocks создает нарушение "в месте хранения есть остатки, удалить нельзя".
func LocationHasStocks(id LocationID) Violation {
	return Violation{Field: FieldLocationID, Key: KeyLocationHasStocks,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("location %d has stock balances", id)}
}

// LocationHasOperations создает нарушение "место хранения есть в проводках, удалить нельзя".
func LocationHasOperations(id LocationID) Violation {
	return Violation{Field: FieldLocationID, Key: KeyLocationHasOperations,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("location %d is used in batch lines", id)}
}

// LocationAccountUnknown создает нарушение "счета склада нет в справочнике".
func LocationAccountUnknown(id AccountID) Violation {
	return Violation{Field: FieldLocationAccount, Key: KeyLocationAccountUnknown,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("location account %d does not exist", id)}
}

// LocationAccountInvalid создает нарушение "счет склада виртуальный или торговый".
func LocationAccountInvalid(id AccountID) Violation {
	return Violation{Field: FieldLocationAccount, Key: KeyLocationAccountInvalid,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("location account %d is virtual or trading", id)}
}

// LocationAccountLocked создает нарушение "у склада есть остатки: счет не меняется".
func LocationAccountLocked() Violation {
	return Violation{Field: FieldLocationAccount, Key: KeyLocationAccountLocked,
		Message: "cannot change the account of a location with stock"}
}

// LocationAccountRequired создает нарушение "у склада документа (поле field) нет счета"; location - код склада.
func LocationAccountRequired(field, location string) Violation {
	return Violation{Field: field, Key: KeyLocationAccountRequired, Params: map[string]string{"location": location},
		Message: fmt.Sprintf("location %q has no account", location)}
}
