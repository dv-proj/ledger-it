package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// docAccountAnalytics - аналитика документа для разноски (ledger.DocAnalytics) и id действующих наборов по умолчанию
// счетов его проводок (0 - не задан).
type docAccountAnalytics struct {
	ledger.DocAnalytics
	accSets map[ledger.AccountID]ledger.AnalyticSetID
}

// readDocAnalytics читает наборы аналитик документа для разноски: шапки header, собственные наборы строк lines (nil -
// у строк аналитики нет) и действующие наборы по умолчанию счетов accounts (нулевые и повторы пропускаются).
func readDocAnalytics(ctx context.Context, tx *sql.Tx, m *analyticSetMerger, header ledger.AnalyticSetID,
	lines []ledger.AnalyticSetID, accounts []ledger.AccountID) (a docAccountAnalytics, err error) {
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
	a.accSets = map[ledger.AccountID]ledger.AnalyticSetID{}
	a.Accounts = map[ledger.AccountID]ledger.AnalyticSet{}
	for _, id := range accounts {
		if _, ok := a.accSets[id]; ok || id == 0 {
			continue
		}
		var set int64
		if err = tx.QueryRowContext(ctx, `SELECT ifnull(`+effectiveDefaultAnalyticSetID+`, 0) FROM ledger_accounts a
		  WHERE a.id = ?`, int64(id)).Scan(&set); err != nil {
			return a, fmt.Errorf("read default analytic set of account %d: %w", id, err)
		}
		a.accSets[id] = ledger.AnalyticSetID(set)
		if a.Accounts[id], err = m.read(ctx, ledger.AnalyticSetID(set)); err != nil {
			return a, err
		}
	}
	return a, nil
}

// mergeAccountAnalytics добавляет в каждую проводку lines, для которой use(k) истинно, действующий набор по умолчанию
// ее счета с низшим приоритетом: значения документа (уже стоящие в проводке) его перекрывают.
func (a docAccountAnalytics) mergeAccountAnalytics(ctx context.Context, m *analyticSetMerger, lines []ledger.BatchLineInput,
	use func(k int) bool) error {
	for k := range lines {
		if !use(k) {
			continue
		}
		id, err := m.merge(ctx, a.accSets[lines[k].AccountID], lines[k].AnalyticSetID)
		if err != nil {
			return err
		}
		lines[k].AnalyticSetID = id
	}
	return nil
}
