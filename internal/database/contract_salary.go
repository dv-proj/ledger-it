package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// salaryAccountSelect - запрос видов начислений и удержаний; после него добавляется условие WHERE (или оно
// пропускается). Порядок столбцов - как в scanSalaryAccount.
const salaryAccountSelect = `SELECT s.id, s.name, a.id, a.full_code, a.name, c.id, c.symbol, c.name, c.denom, s.direction,
	        EXISTS (SELECT 1 FROM contract_salary_trans st WHERE st.salary_account_id = s.id),
	        cp.id, cp.full_code, cp.name
	FROM contract_salary_account s
	JOIN ledger_accounts a ON a.id = s.account_id
	JOIN currency c ON c.id = a.currency_id
	LEFT JOIN counterparty cp ON cp.id = s.counterparty_id`

// scanSalaryAccount читает столбцы salaryAccountSelect.
func scanSalaryAccount(sc scanner, s *ledger.SalaryAccount) error {
	var (
		direction string
		cp        nullCounterpartyRef
	)
	dst := []any{&s.ID, &s.Name, &s.Account.ID, &s.Account.FullCode, &s.Account.Name, &s.Account.Currency.ID,
		&s.Account.Currency.Symbol, &s.Account.Currency.Name, &s.Account.Currency.Denom, &direction, &s.InUse}
	if err := sc.Scan(append(dst, cp.dest()...)...); err != nil {
		return err
	}
	s.Direction, s.Counterparty = ledger.SalaryDirection(direction), cp.ref()
	return nil
}

// ListSalaryAccounts возвращает справочник «Начисления и удержания по зарплате» по порядку создания (id).
func (s *Service) ListSalaryAccounts(ctx context.Context) ([]ledger.SalaryAccount, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	rows, err := db.QueryContext(ctx, salaryAccountSelect+` ORDER BY s.id`)
	if err != nil {
		return nil, fmt.Errorf("list salary accounts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []ledger.SalaryAccount
	for rows.Next() {
		var sa ledger.SalaryAccount
		if err = scanSalaryAccount(rows, &sa); err != nil {
			return nil, fmt.Errorf("scan salary account: %w", err)
		}
		res = append(res, sa)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list salary accounts: %w", err)
	}
	return res, nil
}

// getSalaryAccount читает вид начисления или удержания; неизвестный id - ErrSalaryAccountNotFound.
func getSalaryAccount(ctx context.Context, q queryer, id ledger.SalaryAccountID) (ledger.SalaryAccount, error) {
	var sa ledger.SalaryAccount
	err := scanSalaryAccount(q.QueryRowContext(ctx, salaryAccountSelect+` WHERE s.id = ?`, int64(id)), &sa)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ledger.SalaryAccount{}, fmt.Errorf("%w: id %d", ErrSalaryAccountNotFound, id)
	case err != nil:
		return ledger.SalaryAccount{}, fmt.Errorf("read salary account %d: %w", id, err)
	}
	return sa, nil
}

// GetSalaryAccount возвращает вид начисления или удержания; неизвестный id - ErrSalaryAccountNotFound.
func (s *Service) GetSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) (ledger.SalaryAccount, error) {
	db := s.DB()
	if db == nil {
		return ledger.SalaryAccount{}, ErrNoDatabase
	}
	return getSalaryAccount(ctx, db, id)
}

// CreateSalaryAccount добавляет вид начисления или удержания. Проверяет название (непустое, уникальное), счет (есть,
// не виртуальный и не торговый), направление и необязательного контрагента по умолчанию (есть в справочнике); при
// нарушениях возвращает их и ничего не сохраняет.
func (s *Service) CreateSalaryAccount(ctx context.Context, in ledger.SalaryAccountInput) (ledger.SalaryAccount,
	[]ledger.Violation, error) {
	return s.saveSalaryAccount(ctx, 0, in)
}

// UpdateSalaryAccount изменяет вид начисления или удержания (правила - как при создании). Существующие строки
// выплат не меняются: счет и контрагент копируются в строку при ее сохранении. Неизвестный id - ErrSalaryAccountNotFound.
func (s *Service) UpdateSalaryAccount(ctx context.Context, id ledger.SalaryAccountID,
	in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.SalaryAccount{}, nil, fmt.Errorf("%w: id %d", ErrSalaryAccountNotFound, id)
	}
	return s.saveSalaryAccount(ctx, id, in)
}

// salaryAccountDBViolations проверяет значения вида id (0 - новый), не требующие чтения счета: ввод без БД, уникальность
// названия и существование контрагента по умолчанию.
func salaryAccountDBViolations(ctx context.Context, q queryer, id ledger.SalaryAccountID,
	in ledger.SalaryAccountInput) ([]ledger.Violation, error) {
	vs := ledger.SalaryAccountInputViolations(in)
	if in.Name != "" {
		dup, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM contract_salary_account WHERE name = ? AND id <> ?)`,
			in.Name, int64(id))
		if err != nil {
			return nil, err
		}
		if dup {
			vs = append(vs, ledger.SalaryAccountNameDuplicate(in.Name))
		}
	}
	if in.CounterpartyID != 0 {
		known, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.CounterpartyID))
		if err != nil {
			return nil, err
		}
		if !known {
			vs = append(vs, ledger.SalaryAccountCounterpartyUnknown(in.CounterpartyID))
		}
	}
	return vs, nil
}

// saveSalaryAccount создает (id == 0) или изменяет вид в одной транзакции и читает результат.
func (s *Service) saveSalaryAccount(ctx context.Context, id ledger.SalaryAccountID,
	in ledger.SalaryAccountInput) (ledger.SalaryAccount, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.SalaryAccount{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.SalaryAccount{}, nil, fmt.Errorf("begin salary account save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	if id != 0 {
		if _, err = getSalaryAccount(ctx, tx, id); err != nil {
			return ledger.SalaryAccount{}, nil, err
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	vs, err := salaryAccountDBViolations(ctx, tx, id, in)
	if err != nil {
		return ledger.SalaryAccount{}, nil, err
	}
	acc, accVs, err := checkedDocAccount(ctx, tx, ledger.FieldSalaryAccountAccount, in.AccountID,
		func(_ string, a ledger.AccountID) ledger.Violation { return ledger.SalaryAccountAccountUnknown(a) },
		func(_ string, a ledger.AccountID) ledger.Violation { return ledger.SalaryAccountAccountInvalid(a) })
	if err != nil {
		return ledger.SalaryAccount{}, nil, err
	}
	if vs = append(vs, accVs...); len(vs) > 0 {
		return ledger.SalaryAccount{}, vs, nil
	}
	if id == 0 {
		var res sql.Result
		if res, err = tx.ExecContext(ctx, `INSERT INTO contract_salary_account (name, account_id, currency_id, direction,
		  counterparty_id) VALUES (?, ?, ?, ?, ?)`, in.Name, int64(acc.ID), string(acc.Currency.ID), string(in.Direction),
			nullableID(int64(in.CounterpartyID))); err != nil {
			return ledger.SalaryAccount{}, nil, fmt.Errorf("insert salary account: %w", err)
		}
		var n int64
		if n, err = res.LastInsertId(); err != nil {
			return ledger.SalaryAccount{}, nil, fmt.Errorf("get salary account id: %w", err)
		}
		id = ledger.SalaryAccountID(n)
	} else if _, err = tx.ExecContext(ctx, `UPDATE contract_salary_account SET name = ?, account_id = ?, currency_id = ?,
	  direction = ?, counterparty_id = ? WHERE id = ?`, in.Name, int64(acc.ID), string(acc.Currency.ID), string(in.Direction),
		nullableID(int64(in.CounterpartyID)), int64(id)); err != nil {
		return ledger.SalaryAccount{}, nil, fmt.Errorf("update salary account %d: %w", id, err)
	}
	saved, err := getSalaryAccount(ctx, tx, id)
	if err != nil {
		return ledger.SalaryAccount{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.SalaryAccount{}, nil, fmt.Errorf("commit salary account save: %w", err)
	}
	return saved, nil, nil
}

// DeleteSalaryAccount удаляет вид начисления или удержания, на который не ссылаются строки выплат. Иначе - нарушение
// error.contract_salary_account_in_use, ничего не меняется; неизвестный id - ErrSalaryAccountNotFound.
func (s *Service) DeleteSalaryAccount(ctx context.Context, id ledger.SalaryAccountID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin salary account delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := getSalaryAccount(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if cur.InUse {
		return []ledger.Violation{ledger.SalaryAccountInUse(id)}, nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM contract_salary_account WHERE id = ?`, int64(id)); err != nil {
		return nil, fmt.Errorf("delete salary account %d: %w", id, err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit salary account delete: %w", err)
	}
	return nil, nil
}
