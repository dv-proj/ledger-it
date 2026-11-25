package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// sortOrderStep - шаг sort_order у значений перечислений.
const sortOrderStep = 100

// execer - то, чем выполняют запрос без результата: *sql.DB или *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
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
			VALUES (?, ?, ?, ?)`, string(o), i18n.T(lang, o.NameKey()), (i+1)*sortOrderStep, auto); err != nil {
			return fmt.Errorf("seed ledger operation %q: %w", o, err)
		}
		if _, err := e.ExecContext(ctx, `UPDATE ledger_operation SET is_auto = ? WHERE id = ? AND is_auto <> ?`,
			auto, string(o), auto); err != nil {
			return fmt.Errorf("update ledger operation %q: %w", o, err)
		}
	}
	return nil
}

// seedContractLedgerOperations задает типы операций главной книги для операций договора по умолчанию: выплата вида
// «Работа» разносится операцией contract_work_payout; открытие и закрытие проводок не создают (NULL). Вызывается при
// создании БД после seedOperations: при открытии существующей БД связь не перезаписывается.
func seedContractLedgerOperations(ctx context.Context, e execer) error {
	if _, err := e.ExecContext(ctx, `UPDATE contract_kind_operation SET ledger_operation_id = ?
		WHERE kind_id = ? AND operation_id = ?`, string(ledger.ContractWorkPayout), string(ledger.ContractKindWork),
		string(ledger.ContractOpPayout)); err != nil {
		return fmt.Errorf("seed contract ledger operations: %w", err)
	}
	return nil
}

// seedInventOperations добавляет недостающие типы складских операций с названиями на языке lang; существующие
// строки не меняются, поэтому вызов идемпотентен. Порядок показа - ledger.InventOperationID.SortOrder, способ хранения знака - SignMode.
func seedInventOperations(ctx context.Context, e execer, lang i18n.Lang) error {
	for _, o := range ledger.InventOperations() {
		if _, err := e.ExecContext(ctx, `INSERT OR IGNORE INTO invent_operation (id, label, sort_order, sign_mode)
			VALUES (?, ?, ?, ?)`, string(o), i18n.T(lang, o.NameKey()), o.SortOrder(), string(o.SignMode())); err != nil {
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
			VALUES (?, ?, ?, ?)`, string(k), i18n.T(lang, k.NameKey()), (i+1)*sortOrderStep, k.InvertSign()); err != nil {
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
	seeds := []func(context.Context, execer, i18n.Lang) error{seedOperations, seedInventOperations, seedKinds, seedItemTypes}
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
