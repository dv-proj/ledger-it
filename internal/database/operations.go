package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// sortOrderStep - шаг sort_order у значений перечислений.
const sortOrderStep = 100

// execer - то, чем выполняют запрос без результата: *sql.DB или *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// sortOrderValue - выражение SQL для sort_order новой строки перечисления table: порядок кода (параметр, передается
// дважды), а если он уже занят (sort_order уникален) - следующий после наибольшего. Порядок существующих строк не
// меняется.
func sortOrderValue(table string) string {
	return `CASE WHEN EXISTS (SELECT 1 FROM ` + table + ` WHERE sort_order = ?) THEN (SELECT max(sort_order) FROM ` + table +
		`) + ` + strconv.Itoa(sortOrderStep) + ` ELSE ? END`
}

// seedOperations добавляет недостающие типы операций с названиями на языке lang и признаком автоматической
// операции (is_auto); у существующих строк название и порядок не меняются, а is_auto приводится к значению
// типа в коде (строки, созданные до появления столбца, получили 0), поэтому вызов идемпотентен.
func seedOperations(ctx context.Context, e execer, lang i18n.Lang) error {
	for i, o := range ledger.Operations() {
		auto := 0
		if o.IsAuto() {
			auto = 1
		}
		if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO ledger_operation (id, label, sort_order, is_auto)
			VALUES (?, ?, `+sortOrderValue("ledger_operation")+`, ?)`, string(o), i18n.T(lang, o.NameKey()), (i+1)*sortOrderStep,
			(i+1)*sortOrderStep, auto); err != nil {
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
// названиями на языке lang (порядок показа - позиция в ledger.ContractKinds/ContractStates/ContractOperations/
// ContractRepaymentKinds с шагом sortOrderStep) и допустимые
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
		for i, r := range t.rows {
			if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO `+t.table+` (id, label, sort_order) VALUES (?, ?, `+sortOrderValue(t.table)+`)`,
				r.id, i18n.T(lang, r.key), (i+1)*sortOrderStep, (i+1)*sortOrderStep); err != nil {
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
// строки не меняются, поэтому вызов идемпотентен. Порядок показа - ledger.InventOperationID.SortOrder, способ хранения знака - SignMode.
func seedInventOperations(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, o := range ledger.InventOperations() {
		if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO invent_operation (id, label, sort_order, sign_mode)
			VALUES (?, ?, `+sortOrderValue("invent_operation")+`, ?)`, string(o), i18n.T(lang, o.NameKey()), o.SortOrder(), o.SortOrder(),
			string(o.SignMode())); err != nil {
			return fmt.Errorf("seed invent operation %q: %w", o, err)
		}
	}
	return nil
}

// seedKinds добавляет недостающие виды счетов с названиями на языке lang; существующие строки не
// меняются, поэтому вызов идемпотентен. Порядок показа - позиция вида в ledger.Kinds() с шагом sortOrderStep.
func seedKinds(ctx context.Context, e execer, lang i18n.Lang) error {
	for i, k := range ledger.Kinds() {
		if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO account_kind (id, name, sort_order, invert_sign)
			VALUES (?, ?, `+sortOrderValue("account_kind")+`, ?)`, string(k), i18n.T(lang, k.NameKey()), (i+1)*sortOrderStep,
			(i+1)*sortOrderStep, k.InvertSign()); err != nil {
			return fmt.Errorf("seed ledger kind %q: %w", k, err)
		}
	}
	return nil
}

// fillDictionaries добавляет недостающие типы операций (главной книги и складских), виды счетов и типы номенклатуры в уже существующую БД
// (после миграций) на языке settings.language: их названия зависят от языка, поэтому в миграциях их нет.
// Если seedCatalogs, добавляет еще места хранения и единицы измерения по умолчанию (справочники
// пользователя: см. seedItemCatalogs). Если настроек еще нет (пустая БД, создаваемая при открытии),
// ничего не делает.
func fillDictionaries(ctx context.Context, db *sql.DB, seedCatalogs bool) error {
	var lang string
	if err := db.QueryRowContext(ctx, `SELECT language FROM settings WHERE id = 1`).Scan(&lang); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("read database language: %w", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin dictionaries fill: %w", err)
	}
	seeds := []func(context.Context, execer, i18n.Lang) error{seedOperations, seedContractDictionaries, seedInventOperations, seedKinds,
		seedItemTypes}
	if seedCatalogs {
		seeds = append(seeds, seedItemCatalogs)
	}
	for _, seedFn := range seeds {
		if err = seedFn(ctx, tx, i18n.Lang(lang)); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit dictionaries fill: %w", err)
	}
	return nil
}
