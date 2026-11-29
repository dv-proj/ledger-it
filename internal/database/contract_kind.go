package database

import (
	"context"
	"database/sql"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// contractKindStore - хранение реквизитов одного вида договора, о котором общий код договоров спрашивает вид, а не
// перебирает виды: таблица вида contract_<вид>, ее чтение и запись, проверки по БД и условия в изменении условий
// (таблица contract_<вид>_amend). Код вида - в файле contract_<вид>.go, вид регистрируется в contractKindStores.
// Функции блока реквизитов вида ничего не делают, если блока их вида нет (договор, значения или условия другого вида);
// необязательные поля - nil.
type contractKindStore struct {
	id ledger.ContractKindID
	// deleteSQL - запрос удаления строки реквизитов вида договора (параметр - id договора) при перезаписи договора.
	deleteSQL string
	// balanceSQL - слагаемое остатка договора (ledger.Contract.Balance) со знаком в contractSelect (таблица договора - d);
	// пусто - у вида остатка нет.
	balanceSQL string
	// load читает реквизиты вида договоров contracts (индекс по id - index), выбранных условием where, в их блоки.
	load func(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int, where string,
		args []any) error
	// write вставляет строку реквизитов вида договора id (вызывается для in.Kind).
	write func(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) error
	// inputViolations проверяет по БД реквизиты вида значений договора self (0 - новый; вызывается для in.Kind).
	inputViolations func(ctx context.Context, q queryer, self ledger.ContractID, in ledger.ContractInput) ([]ledger.Violation, error)
	// postViolations проверяет по БД проведение операции с суммой cur договора c (nil - проверок вида нет).
	postViolations func(ctx context.Context, q queryer, c ledger.Contract, cur ledger.ContractBatch) ([]ledger.Violation, error)
	// remindDraft создает черновик-копию операции вида sample договора c с моментом dateTime и примечанием note
	// (вызывается для вида договора; прочий платеж копирует общий код).
	remindDraft func(ctx context.Context, tx *sql.Tx, c ledger.Contract, sample ledger.ContractBatch, dateTime int64,
		note string) (ledger.ContractBatch, []ledger.Violation, error)

	// termsAccounts возвращает заданные счета условий вида t, которые проверяет изменение условий.
	termsAccounts func(t ledger.ContractTermsInput) []termsAccount
	// termsViolations проверяет по БД условия вида t изменения условий договора c, кроме счетов (nil - проверок нет).
	termsViolations func(ctx context.Context, q dbReader, c ledger.Contract, t ledger.ContractTermsInput) ([]ledger.Violation, error)
	// insertAmend вставляет новые условия вида t изменения условий id в валюте currency.
	insertAmend func(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, currency ledger.CurrencyID,
		t ledger.ContractTermsInput) error
	// setAmendOld записывает прежние условия вида old изменения условий id при проведении (nil - очищает при отмене).
	setAmendOld func(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, old *ledger.ContractTerms) error
	// applyTerms записывает условия вида t в договор id.
	applyTerms func(ctx context.Context, tx *sql.Tx, id ledger.ContractID, t ledger.ContractTerms) error
	// loadAmends читает значения изменений условий вида (условие in над contract_<вид>_amend x) в значения операций.
	loadAmends func(ctx context.Context, q rowsQueryer, in string, args []any, amend amendOf) error
}

// amendOf возвращает значения изменения условий операции id, уже прочитанные из contract_amend.
type amendOf = func(id ledger.ContractBatchID) (*ledger.ContractAmend, error)

// contractKindStores возвращает хранение видов договоров в порядке блоков реквизитов ledger.Contract: в нем общий код
// читает, удаляет и проверяет реквизиты. Это функция, а не переменная: функции видов сами читают договоры
// (loadContracts), и переменная зависела бы от себя при инициализации пакета.
func contractKindStores() []contractKindStore {
	return []contractKindStore{depositKindStore(), workKindStore(), loanKindStore(), vendorKindStore()}
}

// contractKindStoreOf возвращает хранение вида id; ok = false - вид неизвестен.
func contractKindStoreOf(id ledger.ContractKindID) (contractKindStore, bool) {
	for _, k := range contractKindStores() {
		if k.id == id {
			return k, true
		}
	}
	return contractKindStore{}, false
}

// contractBalanceSQL возвращает выражение остатка договора в contractSelect: сумму слагаемых видов (balanceSQL).
func contractBalanceSQL() string {
	var b strings.Builder
	b.WriteString("0")
	for _, k := range contractKindStores() {
		if k.balanceSQL != "" {
			b.WriteString("\n\t        " + k.balanceSQL)
		}
	}
	return b.String()
}
