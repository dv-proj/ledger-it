package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// readDocAnalytics читает аналитику документа для разноски (ledger.DocAnalytics): набор шапки header, собственные
// наборы строк lines (nil - у строк аналитики нет), счета accounts с действующими наборами по умолчанию (нулевые и
// повторы пропускаются) и аналитики с флагом «проверять иерархию».
func readDocAnalytics(ctx context.Context, tx *sql.Tx, m *analyticSetMerger, header ledger.AnalyticSetID,
	lines []ledger.AnalyticSetID, accounts []ledger.AccountID) (a ledger.DocAnalytics, err error) {
	if a.Header, err = m.read(ctx, header); err != nil {
		return a, err
	}
	if lines != nil {
		a.Lines = make([]ledger.AnalyticSet, len(lines))
		for i, id := range lines {
			if a.Lines[i], err = m.read(ctx, id); err != nil {
				return a, err
			}
		}
	}
	a.Accounts = map[ledger.AccountID]ledger.DocAccount{}
	for _, id := range accounts {
		if _, ok := a.Accounts[id]; ok || id == 0 {
			continue
		}
		acc := ledger.DocAccount{AccountRef: ledger.AccountRef{ID: id}}
		var set int64
		if err = tx.QueryRowContext(ctx, `SELECT a.full_code, ifnull(`+effectiveDefaultAnalyticSetID+`, 0)
		  FROM ledger_accounts a WHERE a.id = ?`, int64(id)).Scan(&acc.FullCode, &set); err != nil {
			return a, fmt.Errorf("read default analytic set of account %d: %w", id, err)
		}
		if acc.Set, err = m.read(ctx, ledger.AnalyticSetID(set)); err != nil {
			return a, err
		}
		a.Accounts[id] = acc
	}
	a.CheckHierarchy, err = readCheckHierarchy(ctx, tx)
	return a, err
}

// readCheckHierarchy возвращает аналитики, значения которых в проводках проверяются по набору счета
// (analytic_table.check_hierarchy).
func readCheckHierarchy(ctx context.Context, tx *sql.Tx) (map[ledger.AnalyticID]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM analytic_table WHERE check_hierarchy = 1`)
	if err != nil {
		return nil, fmt.Errorf("read analytics with hierarchy check: %w", err)
	}
	defer rows.Close()
	res := map[ledger.AnalyticID]bool{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan analytic with hierarchy check: %w", err)
		}
		res[ledger.AnalyticID(id)] = true
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read analytics with hierarchy check: %w", err)
	}
	return res, nil
}

// setEntryAnalytics ставит каждой проводке lines набор с составом sets[k] (итоговая аналитика проводки, см.
// ledger.PurchPostPlan.EntryAnalytics, ledger.InventEntryAnalytics): набор находится по сигнатуре или создается;
// пустой состав - без набора.
func setEntryAnalytics(ctx context.Context, m *analyticSetMerger, lines []ledger.BatchLineInput,
	sets [][]ledger.AnalyticPair) error {
	for k := range lines {
		id, err := m.find(ctx, sets[k])
		if err != nil {
			return err
		}
		lines[k].AnalyticSetID = id
	}
	return nil
}
