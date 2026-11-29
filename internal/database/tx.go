package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// inTx выполняет fn в одной транзакции открытой БД и фиксирует ее, только если fn вернула результат без ошибки и
// нарушений; иначе транзакция откатывается и возвращаются нарушения или ошибка fn. what - действие для текстов ошибок
// ("purchase post" -> "begin purchase post", "commit purchase post"). БД не открыта - ErrNoDatabase.
func inTx[T any](ctx context.Context, s *Service, what string,
	fn func(tx *sql.Tx) (T, []ledger.Violation, error)) (T, []ledger.Violation, error) {
	var zero T
	db := s.DB()
	if db == nil {
		return zero, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return zero, nil, fmt.Errorf("begin %s: %w", what, err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	res, vs, err := fn(tx)
	if err != nil || len(vs) > 0 {
		return zero, vs, err
	}
	if err = tx.Commit(); err != nil {
		return zero, nil, fmt.Errorf("commit %s: %w", what, err)
	}
	return res, nil, nil
}

// inTxVs - inTx для действия без результата (удаление и т. п.): возвращает только нарушения и ошибку.
func inTxVs(ctx context.Context, s *Service, what string, fn func(tx *sql.Tx) ([]ledger.Violation, error)) ([]ledger.Violation, error) {
	_, vs, err := inTx(ctx, s, what, func(tx *sql.Tx) (struct{}, []ledger.Violation, error) {
		vs, err := fn(tx)
		return struct{}{}, vs, err
	})
	return vs, err
}

// readAfter возвращает fn для inTx, которая выполняет change и, если нарушений нет, читает результат read в той же
// транзакции (до фиксации): так документ после разноски или сохранения возвращается в том виде, в каком он записан.
func readAfter[T any](change func(tx *sql.Tx) ([]ledger.Violation, error),
	read func(tx *sql.Tx) (T, error)) func(tx *sql.Tx) (T, []ledger.Violation, error) {
	return func(tx *sql.Tx) (T, []ledger.Violation, error) {
		var zero T
		vs, err := change(tx)
		if err != nil || len(vs) > 0 {
			return zero, vs, err
		}
		res, err := read(tx)
		return res, nil, err
	}
}

// deleteUnposted удаляет в одной транзакции документ id из таблицы table (строки документа удаляются каскадом), если он
// не разнесен: posted читает документ (неизвестный - ошибка) и сообщает, разнесен ли он; разнесенный не удаляется -
// нарушение postedV. what - название документа для текстов ошибок.
func (s *Service) deleteUnposted(ctx context.Context, what, table string, id int64, postedV ledger.Violation,
	posted func(tx *sql.Tx) (bool, error)) ([]ledger.Violation, error) {
	return inTxVs(ctx, s, what+" delete", func(tx *sql.Tx) ([]ledger.Violation, error) {
		isPosted, err := posted(tx)
		if err != nil {
			return nil, err
		}
		if isPosted {
			return []ledger.Violation{postedV}, nil
		}
		//nolint:gosec // table - константа вызывающего
		if _, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id); err != nil {
			return nil, fmt.Errorf("delete %s %d: %w", what, id, err)
		}
		return nil, nil
	})
}
