package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// sortOrderStep - шаг sort_order у значений перечислений.
const sortOrderStep = 100

// execer - то, чем выполняют запрос без результата: *sql.DB или *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// sortOrderValue - выражение SQL для sort_order новой строки перечисления table: следующий после наибольшего в
// таблице (в пустой таблице - sortOrderStep). Строки заполняются в порядке показа из кода, поэтому новая БД получает
// 100, 200, 300...; в существующей БД новая строка встает последней, порядок существующих строк не меняется.
func sortOrderValue(table string) string {
	return `(SELECT coalesce(max(sort_order), 0) + ` + strconv.Itoa(sortOrderStep) + ` FROM ` + table + `)`
}

// seedLabelAttempts - число попыток добавить строку перечисления, если ее название из кода занято другой строкой.
const seedLabelAttempts = 10

// seedCol - дополнительный столбец новой строки перечисления и его значение.
type seedCol struct {
	name  string
	value any
}

// seedEnumRow добавляет строку id перечисления code с порядком sortOrderValue, если строки с таким id еще нет:
// наличие строки определяется только id, существующая строка не меняется. Если название из кода уже занято другой
// строкой (например, его дал ей пользователь), строка все равно добавляется: к названию дописывается случайное
// число, попыток - seedLabelAttempts. Неудачная попытка откатывает только свой оператор, транзакция остается
// пригодной.
func seedEnumRow(ctx context.Context, e execer, code ledger.EnumCode, id, label string, extra ...seedCol) error {
	t, err := lookupEnum(code)
	if err != nil {
		return err
	}
	cols, vals := []string{"id", t.label, "sort_order"}, []string{"?", "?", sortOrderValue(t.table)}
	extraArgs := make([]any, len(extra))
	for i, c := range extra {
		cols = append(cols, c.name)
		vals = append(vals, "?")
		extraArgs[i] = c.value
	}
	query := `INSERT INTO ` + t.table + ` (` + strings.Join(cols, ", ") + `) VALUES (` + strings.Join(vals, ", ") +
		`) ON CONFLICT (id) DO NOTHING`
	try := label
	for attempt := 1; ; attempt++ {
		_, err = e.ExecContext(ctx, query, append([]any{id, try}, extraArgs...)...)
		if err == nil || !t.labelTaken(err) {
			return err
		}
		if attempt == seedLabelAttempts {
			return fmt.Errorf("no free label for %s %q after %d attempts: %w", t.table, id, attempt, err)
		}
		try = label + " " + strconv.Itoa(rand.IntN(10000)) //nolint:gosec // число лишь различает названия
	}
}

// seedOperations добавляет недостающие типы операций с названиями на языке lang и признаком автоматической
// операции (is_auto); у существующих строк название и порядок не меняются, а is_auto приводится к значению
// типа в коде (строки, созданные до появления столбца, получили 0), поэтому вызов идемпотентен.
func seedOperations(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, o := range ledger.Operations() {
		auto := 0
		if o.IsAuto() {
			auto = 1
		}
		if err := seedEnumRow(ctx, e, "ledger_operation", string(o), i18n.T(lang, o.NameKey()),
			seedCol{"is_auto", auto}); err != nil {
			return fmt.Errorf("seed ledger operation %q: %w", o, err)
		}
		if _, err := e.ExecContext(ctx, `UPDATE ledger_operation SET is_auto = ? WHERE id = ? AND is_auto <> ?`,
			auto, string(o), auto); err != nil {
			return fmt.Errorf("update ledger operation %q: %w", o, err)
		}
	}
	return nil
}

// seedContractDictionaries добавляет недостающие виды, состояния и операции договоров и виды погашения кредита с
// названиями на языке lang (строки добавляются в порядке ledger.ContractKinds/ContractStates/ContractOperations/
// ContractRepaymentKinds, порядок показа - sortOrderValue) и допустимые
// операции видов (ContractKindID.Operations) с типом операции главной книги по умолчанию (ledger.ContractLedgerLinks;
// у открытия и закрытия - NULL). Существующие строки не меняются, поэтому вызов идемпотентен; вызывается после
// seedOperations: связь ссылается на ledger_operation.
func seedContractDictionaries(ctx context.Context, e execer, lang i18n.Lang) error {
	type row struct{ id, key string }
	tables := []struct {
		table string
		rows  []row
	}{{table: "contract_kind"}, {table: "contract_state"}, {table: "contract_operation"}, {table: "contract_repayment_kind"}}
	for _, k := range ledger.ContractKinds() {
		tables[0].rows = append(tables[0].rows, row{string(k), k.NameKey()})
	}
	for _, st := range ledger.ContractStates() {
		tables[1].rows = append(tables[1].rows, row{string(st), st.NameKey()})
	}
	for _, o := range ledger.ContractOperations() {
		tables[2].rows = append(tables[2].rows, row{string(o), o.NameKey()})
	}
	for _, k := range ledger.ContractRepaymentKinds() {
		tables[3].rows = append(tables[3].rows, row{string(k), k.NameKey()})
	}
	for _, t := range tables {
		for _, r := range t.rows {
			if err := seedEnumRow(ctx, e, ledger.EnumCode(t.table), r.id, i18n.T(lang, r.key)); err != nil {
				return fmt.Errorf("seed %s %q: %w", t.table, r.id, err)
			}
		}
	}
	links := map[[2]string]string{}
	for _, l := range ledger.ContractLedgerLinks() {
		links[[2]string{string(l.Kind), string(l.Operation)}] = string(l.Ledger)
	}
	for _, k := range ledger.ContractKinds() {
		for _, o := range k.Operations() {
			var ledgerOp any
			if id, ok := links[[2]string{string(k), string(o)}]; ok {
				ledgerOp = id
			}
			if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO contract_kind_operation (kind_id, operation_id, ledger_operation_id)
				VALUES (?, ?, ?)`, string(k), string(o), ledgerOp); err != nil {
				return fmt.Errorf("seed contract kind operation %s/%s: %w", k, o, err)
			}
		}
	}
	return nil
}

// seedInventOperations добавляет недостающие типы складских операций с названиями на языке lang; существующие
// строки не меняются, поэтому вызов идемпотентен. Строки добавляются в порядке ledger.InventOperationID.SortOrder
// (порядок показа - sortOrderValue), способ хранения знака - SignMode.
func seedInventOperations(ctx context.Context, e execer, lang i18n.Lang) error {
	ops := slices.SortedStableFunc(slices.Values(ledger.InventOperations()), func(a, b ledger.InventOperationID) int {
		return cmp.Compare(a.SortOrder(), b.SortOrder())
	})
	for _, o := range ops {
		if err := seedEnumRow(ctx, e, "invent_operation", string(o), i18n.T(lang, o.NameKey()),
			seedCol{"sign_mode", string(o.SignMode())}); err != nil {
			return fmt.Errorf("seed invent operation %q: %w", o, err)
		}
	}
	return nil
}

// seedKinds добавляет недостающие виды счетов с названиями на языке lang; существующие строки не
// меняются, поэтому вызов идемпотентен. Строки добавляются в порядке ledger.Kinds() (порядок показа - sortOrderValue).
func seedKinds(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, k := range ledger.Kinds() {
		if err := seedEnumRow(ctx, e, "account_kind", string(k), i18n.T(lang, k.NameKey()),
			seedCol{"invert_sign", k.InvertSign()}); err != nil {
			return fmt.Errorf("seed ledger kind %q: %w", k, err)
		}
	}
	return nil
}

// seedEnums добавляет недостающие строки всех перечислений на языке lang (типы операций главной книги, договорные
// перечисления, типы складских операций, виды счетов, типы номенклатуры, способы оценки); существующие строки не
// меняются. Ошибка оборачивается в ErrDictionaryFill.
func seedEnums(ctx context.Context, e execer, lang i18n.Lang) error {
	seeds := []func(context.Context, execer, i18n.Lang) error{seedOperations, seedContractDictionaries, seedInventOperations, seedKinds,
		seedItemTypes, seedCostMethods}
	for _, seedFn := range seeds {
		if err := seedFn(ctx, e, lang); err != nil {
			return fmt.Errorf("%w: %w", ErrDictionaryFill, err)
		}
	}
	return nil
}

// fillDictionaries добавляет недостающие строки перечислений (seedEnums) в уже существующую БД (после миграций) на
// языке settings.language: их названия зависят от языка, поэтому в миграциях их нет. Если настроек еще нет (пустая
// БД, создаваемая при открытии), ничего не делает. Ошибка заполнения оборачивается в ErrDictionaryFill.
func fillDictionaries(ctx context.Context, db *sql.DB) error {
	var lang string
	if err := db.QueryRowContext(ctx, `SELECT language FROM settings WHERE id = 1`).Scan(&lang); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("read database language: %w", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: begin: %w", ErrDictionaryFill, err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if err = seedEnums(ctx, tx, i18n.Lang(lang)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("%w: commit: %w", ErrDictionaryFill, err)
	}
	return nil
}
