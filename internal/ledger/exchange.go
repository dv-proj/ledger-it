package ledger

import (
	"fmt"
	"strconv"
	"strings"
)

// Пути полей и ключи переводов нарушений обмена валюты.
const (
	FieldExchangeID           = "id"
	FieldExchangeDateTime     = "date_time"
	FieldExchangeCounterparty = "counterparty_id"
	FieldExchangeFromAccount  = "from_account_id"
	FieldExchangeFromAmount   = "from_amount"
	FieldExchangeToAccount    = "to_account_id"
	FieldExchangeToAmount     = "to_amount"

	KeyExchangeDateInvalid         = "error.exchange_date_invalid"
	KeyExchangeAccountRequired     = "error.exchange_account_required"
	KeyExchangeAccountUnknown      = "error.exchange_account_unknown"
	KeyExchangeAccountInvalid      = "error.exchange_account_invalid"
	KeyExchangeAccountsSame        = "error.exchange_accounts_same"
	KeyExchangeSameCurrency        = "error.exchange_same_currency"
	KeyExchangeAmountInvalid       = "error.exchange_amount_invalid"
	KeyExchangeCounterpartyUnknown = "error.exchange_counterparty_unknown"
	KeyExchangePosted              = "error.exchange_posted"
	KeyExchangeAlreadyPosted       = "error.exchange_already_posted"
	KeyExchangeNotPosted           = "error.exchange_not_posted"
	// KeyExchangeTradingAccountMissing - у валюты нет торгового счета, разноска невозможна; параметр {currency_id}.
	KeyExchangeTradingAccountMissing = "error.exchange_trading_account_missing"
	// KeyAccountHasExchange - счет участвует в обмене валюты: удалить нельзя.
	KeyAccountHasExchange = "error.account_has_exchange"
	// KeyCounterpartyHasExchange - контрагент задан в обмене валюты: удалить нельзя.
	KeyCounterpartyHasExchange = "error.counterparty_has_exchange"

	// paramExchangeCurrency - параметр нарушений обмена: код валюты.
	paramExchangeCurrency = "currency_id"

	// ParamExchangeField - параметр нарушения разноски: поле обмена, которое нужно исправить (если оно известно),
	// при пути поля самой проводки (lines[i]...) в Violation.Field.
	ParamExchangeField = "exchange_field"
)

// ExchangeID - идентификатор обмена валюты (exchange_table.id).
type ExchangeID int64

// ExchangeAccountRef - счет обмена: полный код, название и валюта.
type ExchangeAccountRef struct {
	ID       AccountID
	FullCode string
	Name     string
	Currency Currency
}

// Exchange - обмен валюты: отдать FromAmount со счета FromAccount и получить ToAmount на счет ToAccount.
// Суммы - в минимальных единицах валюты своего счета (Currency.Denom).
type Exchange struct {
	ID       ExchangeID
	DateTime int64
	// Counterparty - контрагент обмена; нулевой ID - не задан.
	Counterparty CounterpartyRef
	Note         string
	// BatchID - операция главной книги, созданная разноской; 0 - обмен не разнесен.
	BatchID BatchID
	// Posted - обмен разнесен (BatchID != 0).
	Posted      bool
	FromAccount ExchangeAccountRef
	FromAmount  Amount
	ToAccount   ExchangeAccountRef
	ToAmount    Amount
}

// ExchangeFilter - фильтр списка обменов.
type ExchangeFilter struct {
	// DateFrom и DateTo - границы date_time включительно (YYYYMMDDhhmmss); 0 - без ограничения.
	DateFrom, DateTo int64
	// Number - подстрока номера (id) документа; пусто - без ограничения (см. DocNumberFilter).
	Number string
}

// ExchangeInput - значения обмена при создании и изменении. Нулевой DateTime заменяется текущим моментом.
type ExchangeInput struct {
	DateTime int64
	// CounterpartyID - контрагент обмена; 0 - не задан.
	CounterpartyID CounterpartyID
	Note           string
	FromAccountID  AccountID
	FromAmount     Amount
	ToAccountID    AccountID
	ToAmount       Amount
}

// ExchangeInputViolations проверяет значения обмена, не требующие БД: дату, выбор и различие счетов, суммы.
// Существование и пригодность счетов, их валюты и контрагента проверяет слой БД. Возвращает все нарушения.
func ExchangeInputViolations(in ExchangeInput) []Violation {
	var vs []Violation
	if !ValidDateTime(in.DateTime) {
		vs = append(vs, ExchangeDateInvalid(in.DateTime))
	}
	if in.FromAccountID == 0 {
		vs = append(vs, ExchangeAccountRequired(FieldExchangeFromAccount))
	}
	if in.ToAccountID == 0 {
		vs = append(vs, ExchangeAccountRequired(FieldExchangeToAccount))
	}
	if in.FromAccountID != 0 && in.FromAccountID == in.ToAccountID {
		vs = append(vs, ExchangeAccountsSame(in.FromAccountID))
	}
	if in.FromAmount <= 0 {
		vs = append(vs, ExchangeAmountInvalid(FieldExchangeFromAmount, in.FromAmount))
	}
	if in.ToAmount <= 0 {
		vs = append(vs, ExchangeAmountInvalid(FieldExchangeToAmount, in.ToAmount))
	}
	return vs
}

// ExchangeDateInvalid создает нарушение "некорректные дата и время обмена".
func ExchangeDateInvalid(v int64) Violation {
	return Violation{Field: FieldExchangeDateTime, Key: KeyExchangeDateInvalid,
		Message: fmt.Sprintf("invalid exchange date-time %d, want YYYYMMDDhhmmss", v)}
}

// ExchangeAccountRequired создает нарушение "счет обмена не выбран" (field - from_account_id или to_account_id).
func ExchangeAccountRequired(field string) Violation {
	return Violation{Field: field, Key: KeyExchangeAccountRequired, Message: fmt.Sprintf("exchange field %s is required", field)}
}

// ExchangeAccountUnknown создает нарушение "счета обмена нет в БД".
func ExchangeAccountUnknown(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyExchangeAccountUnknown, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("unknown exchange account %d", id)}
}

// ExchangeAccountInvalid создает нарушение "виртуальный или торговый счет в обмене не используется".
func ExchangeAccountInvalid(field string, id AccountID) Violation {
	return Violation{Field: field, Key: KeyExchangeAccountInvalid, Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("exchange account %d is virtual or trading", id)}
}

// ExchangeAccountsSame создает нарушение "счета обмена совпадают".
func ExchangeAccountsSame(id AccountID) Violation {
	return Violation{Field: FieldExchangeToAccount, Key: KeyExchangeAccountsSame,
		Params:  map[string]string{"id": strconv.FormatInt(int64(id), 10)},
		Message: fmt.Sprintf("exchange accounts must differ, both are %d", id)}
}

// ExchangeSameCurrency создает нарушение "валюты счетов обмена совпадают".
func ExchangeSameCurrency(currency CurrencyID) Violation {
	return Violation{Field: FieldExchangeToAccount, Key: KeyExchangeSameCurrency,
		Params:  map[string]string{paramExchangeCurrency: string(currency)},
		Message: fmt.Sprintf("exchange accounts must have different currencies, both are %s", currency)}
}

// ExchangeAmountInvalid создает нарушение "сумма обмена должна быть положительной" (field - from_amount или to_amount).
func ExchangeAmountInvalid(field string, v Amount) Violation {
	return Violation{Field: field, Key: KeyExchangeAmountInvalid,
		Message: fmt.Sprintf("exchange amount %d must be positive", v)}
}

// ExchangeCounterpartyUnknown создает нарушение "контрагента обмена нет в БД".
func ExchangeCounterpartyUnknown(id CounterpartyID) Violation {
	return Violation{Field: FieldExchangeCounterparty, Key: KeyExchangeCounterpartyUnknown,
		Params: map[string]string{"id": strconv.FormatInt(int64(id), 10)}, Message: fmt.Sprintf("unknown counterparty %d", id)}
}

// ExchangePosted создает нарушение "обмен разнесен, менять и удалять нельзя".
func ExchangePosted(id ExchangeID) Violation {
	return Violation{Field: FieldExchangeID, Key: KeyExchangePosted,
		Message: fmt.Sprintf("exchange %d is posted: cancel the posting first", id)}
}

// ExchangeAlreadyPosted создает нарушение "обмен уже разнесен".
func ExchangeAlreadyPosted(id ExchangeID) Violation {
	return Violation{Field: FieldExchangeID, Key: KeyExchangeAlreadyPosted, Message: fmt.Sprintf("exchange %d is already posted", id)}
}

// ExchangeNotPosted создает нарушение "обмен не разнесен".
func ExchangeNotPosted(id ExchangeID) Violation {
	return Violation{Field: FieldExchangeID, Key: KeyExchangeNotPosted, Message: fmt.Sprintf("exchange %d is not posted", id)}
}

// ExchangeTradingAccountMissing создает нарушение "у валюты нет торгового счета" (field - from_account_id или
// to_account_id: счет, валюты которого торгового счета нет).
func ExchangeTradingAccountMissing(field string, currency CurrencyID) Violation {
	return Violation{Field: field, Key: KeyExchangeTradingAccountMissing, Params: map[string]string{paramExchangeCurrency: string(currency)},
		Message: fmt.Sprintf("currency %s has no trading account", currency)}
}

// AccountHasExchange создает нарушение "счет есть в обмене валюты, удалить нельзя".
func AccountHasExchange(id AccountID) Violation {
	return Violation{Field: FieldAccountID, Key: KeyAccountHasExchange, Message: fmt.Sprintf("account %d is used in a currency exchange", id)}
}

// CounterpartyHasExchange создает нарушение "контрагент есть в обмене валюты, удалить нельзя".
func CounterpartyHasExchange(id CounterpartyID) Violation {
	return Violation{Field: FieldCounterpartyID, Key: KeyCounterpartyHasExchange,
		Message: fmt.Sprintf("counterparty %d is used in a currency exchange", id)}
}

// ExchangeLines строит проводки операции главной книги для разноски обмена: кредит счета "отдаю" на from, дебет
// торгового счета его валюты, дебет счета "получаю" на to, кредит торгового счета ее валюты. Порядок проводок
// фиксирован (индексы ExchangeLine*): по нему строятся пути полей нарушений проведения. fromCounterparty и
// toCounterparty - контрагенты строк счетов; торговые строки контрагента не получают.
func ExchangeLines(ex ExchangeFullInput) []BatchLineInput {
	return []BatchLineInput{
		{AccountID: ex.FromAccount, Amount: -ex.FromAmount, CounterpartyID: ex.FromCounterparty},
		{AccountID: ex.FromTrading, Amount: ex.FromAmount},
		{AccountID: ex.ToAccount, Amount: ex.ToAmount, CounterpartyID: ex.ToCounterparty},
		{AccountID: ex.ToTrading, Amount: -ex.ToAmount},
	}
}

// Номера проводок разнесенного обмена (см. ExchangeLines).
const (
	ExchangeLineFrom = iota
	ExchangeLineFromTrading
	ExchangeLineTo
	ExchangeLineToTrading
)

// ExchangeFullInput - значения, из которых строятся проводки разноски обмена.
type ExchangeFullInput struct {
	FromAccount, ToAccount, FromTrading, ToTrading AccountID
	FromAmount, ToAmount                           Amount
	// FromCounterparty и ToCounterparty - контрагенты проводок по счетам "отдаю" и "получаю"; 0 - нет.
	FromCounterparty, ToCounterparty CounterpartyID
}

// ExchangeFieldOf возвращает поле обмена, которое нужно исправить при нарушении проведения v: по пути поля
// проводки ("lines[i].xxx", i - номер из ExchangeLines). Нарушение контрагента проводки "получаю" относится к
// контрагенту обмена. Пусто, если поле неизвестно (нарушение операции в целом).
func ExchangeFieldOf(v Violation) string {
	rest, ok := strings.CutPrefix(v.Field, "lines[")
	if !ok {
		return ""
	}
	num, suffix, ok := strings.Cut(rest, "].")
	if !ok {
		return ""
	}
	line, err := strconv.Atoi(num)
	if err != nil {
		return ""
	}
	switch line {
	case ExchangeLineFrom, ExchangeLineFromTrading:
		return FieldExchangeFromAccount
	case ExchangeLineTo:
		if suffix == "counterparty_id" {
			return FieldExchangeCounterparty
		}
		return FieldExchangeToAccount
	case ExchangeLineToTrading:
		return FieldExchangeToAccount
	}
	return ""
}
