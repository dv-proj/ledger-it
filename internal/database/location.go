package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrLocationNotFound - места хранения с заданным id нет.
var ErrLocationNotFound = errors.New("location not found")

// locationSelect - запрос столбцов места хранения; порядок столбцов - как в scanLocation.
const locationSelect = `SELECT l.id, l.code, l.name, EXISTS (SELECT 1 FROM item_stocks s WHERE s.location_id = l.id),
	        (EXISTS (SELECT 1 FROM ledger_trans x WHERE x.location_id = l.id)
	         OR EXISTS (SELECT 1 FROM invent_journal j WHERE j.from_location_id = l.id OR j.to_location_id = l.id)
	         OR EXISTS (SELECT 1 FROM purch_table pd WHERE pd.location_id = l.id)
	         OR EXISTS (SELECT 1 FROM sales_table sd WHERE sd.location_id = l.id)
	         OR EXISTS (SELECT 1 FROM contract_vendor cv WHERE cv.location_id = l.id)
	         OR EXISTS (SELECT 1 FROM contract_vendor_delivery vd WHERE vd.location_id = l.id)
	         OR EXISTS (SELECT 1 FROM contract_vendor_amend va WHERE va.new_location_id = l.id OR va.old_location_id = l.id)),
	        a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom
	FROM location l
	LEFT JOIN ledger_accounts a ON a.id = l.account_id
	LEFT JOIN currency c ON c.id = a.currency_id`

// scanLocation читает столбцы locationSelect.
func scanLocation(sc scanner, l *ledger.Location) error {
	var (
		accID, denom                        sql.NullInt64
		accCode, accName, curID, sym, cname sql.NullString
	)
	if err := sc.Scan(&l.ID, &l.Code, &l.Name, &l.HasStocks, &l.HasOperations, &accID, &accCode, &accName, &curID,
		&sym, &cname, &denom); err != nil {
		return err
	}
	l.Account = ledger.AccountRef{ID: ledger.AccountID(accID.Int64), FullCode: accCode.String, Name: accName.String}
	if curID.Valid {
		l.Currency = ledger.Currency{ID: ledger.CurrencyID(curID.String), Symbol: sym.String, Name: cname.String,
			Denom: ledger.Denom(denom.Int64)}
	}
	return nil
}

// ListLocations возвращает места хранения по коду с признаком "есть остатки".
func (s *Service) ListLocations(ctx context.Context) ([]ledger.Location, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, locationSelect+` ORDER BY l.code`)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.Location
	for rows.Next() {
		var l ledger.Location
		if err = scanLocation(rows, &l); err != nil {
			return nil, fmt.Errorf("scan location: %w", err)
		}
		res = append(res, l)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	return res, nil
}

// readLocation читает место хранения; неизвестный id - ErrLocationNotFound.
func readLocation(ctx context.Context, q queryer, id ledger.LocationID) (ledger.Location, error) {
	var l ledger.Location
	err := scanLocation(q.QueryRowContext(ctx, locationSelect+` WHERE l.id = ?`, int64(id)), &l)
	if errors.Is(err, sql.ErrNoRows) {
		return ledger.Location{}, fmt.Errorf("%w: id %d", ErrLocationNotFound, id)
	}
	if err != nil {
		return ledger.Location{}, fmt.Errorf("read location %d: %w", id, err)
	}
	return l, nil
}

// CreateLocation добавляет место хранения. При нарушениях (пустые или занятые код и название) возвращает все
// найденные и ничего не сохраняет.
func (s *Service) CreateLocation(ctx context.Context, in ledger.LocationInput) (ledger.Location, []ledger.Violation, error) {
	return s.saveLocation(ctx, 0, in)
}

// UpdateLocation изменяет код, название и счет места хранения (правила те же, что при создании; счет меняется, только
// пока у склада нет остатков). Неизвестный id - ErrLocationNotFound.
func (s *Service) UpdateLocation(ctx context.Context, id ledger.LocationID,
	in ledger.LocationInput) (ledger.Location, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Location{}, nil, fmt.Errorf("%w: id %d", ErrLocationNotFound, id)
	}
	return s.saveLocation(ctx, id, in)
}

// saveLocation создает (id == 0) или изменяет место хранения в одной транзакции и читает результат.
func (s *Service) saveLocation(ctx context.Context, id ledger.LocationID,
	in ledger.LocationInput) (ledger.Location, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Location{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Location{}, nil, fmt.Errorf("begin location save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	var cur ledger.Location
	if id != 0 {
		if cur, err = readLocation(ctx, tx, id); err != nil {
			return ledger.Location{}, nil, err
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	vs := ledger.LocationInputViolations(in)
	dups, err := locationDuplicates(ctx, tx, id, in)
	if err != nil {
		return ledger.Location{}, nil, err
	}
	vs = append(vs, dups...)
	known, plain, err := plainAccount(ctx, tx, in.Account)
	switch {
	case err != nil:
		return ledger.Location{}, nil, err
	case !known:
		vs = append(vs, ledger.LocationAccountUnknown(in.Account))
	case !plain:
		vs = append(vs, ledger.LocationAccountInvalid(in.Account))
	case id != 0 && cur.HasStocks && in.Account != cur.Account.ID:
		vs = append(vs, ledger.LocationAccountLocked())
	}
	if len(vs) > 0 {
		return ledger.Location{}, vs, nil
	}
	if id == 0 {
		var res sql.Result
		if res, err = tx.ExecContext(ctx, `INSERT INTO location (code, name, account_id) VALUES (?, ?, ?)`, in.Code, in.Name,
			nullableID(int64(in.Account))); err != nil {
			return ledger.Location{}, nil, fmt.Errorf("insert location %q: %w", in.Code, err)
		}
		var newID int64
		if newID, err = res.LastInsertId(); err != nil {
			return ledger.Location{}, nil, fmt.Errorf("get location id: %w", err)
		}
		id = ledger.LocationID(newID)
	} else if _, err = tx.ExecContext(ctx, `UPDATE location SET code = ?, name = ?, account_id = ? WHERE id = ?`, in.Code,
		in.Name, nullableID(int64(in.Account)), int64(id)); err != nil {
		return ledger.Location{}, nil, fmt.Errorf("update location %d: %w", id, err)
	}
	l, err := readLocation(ctx, tx, id)
	if err != nil {
		return ledger.Location{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Location{}, nil, fmt.Errorf("commit location save: %w", err)
	}
	return l, nil, nil
}

// locationDuplicates возвращает нарушения "код занят" и "название занято" другим местом хранения (не id).
// Пустые код и название не проверяются: их отклоняют правила предметной области.
func locationDuplicates(ctx context.Context, q queryer, id ledger.LocationID, in ledger.LocationInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	if in.Code != "" {
		taken, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM location WHERE code = ? AND id <> ?)`, in.Code, int64(id))
		if err != nil {
			return nil, err
		}
		if taken {
			vs = append(vs, ledger.LocationCodeDuplicate(in.Code))
		}
	}
	if in.Name != "" {
		taken, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM location WHERE name = ? AND id <> ?)`, in.Name, int64(id))
		if err != nil {
			return nil, err
		}
		if taken {
			vs = append(vs, ledger.LocationNameDuplicate(in.Name))
		}
	}
	return vs, nil
}

// DeleteLocation удаляет место хранения, если по нему нет остатков и проводок; иначе возвращает нарушение (поле "id") и
// ничего не меняет. Неизвестный id - ErrLocationNotFound.
func (s *Service) DeleteLocation(ctx context.Context, id ledger.LocationID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin location delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	l, err := readLocation(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if l.HasOperations {
		return []ledger.Violation{ledger.LocationHasOperations(id)}, nil
	}
	if l.HasStocks {
		return []ledger.Violation{ledger.LocationHasStocks(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM location WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete location %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit location delete: %w", err)
	}
	return nil, nil
}
