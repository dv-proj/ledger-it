-- +goose Up
-- Закрытие периода: операция закрытия (ledger_batch типа 'period_close', автоматическая; тип добавляет код) обнуляет
-- остатки счетов доходов и расходов на конец местного дня закрытия на счета капитала. Последнее закрытие задает запрет
-- изменений: операции с date_time не позже момента операции последнего закрытия не проводятся и не теряют проведения
-- (проверяет код; триггеры ниже - страховка). Существующие данные не меняются, таблицы создаются пустыми.

-- Выполненные закрытия.
CREATE TABLE period_close (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Местная дата закрытия, целое YYYYMMDD.
    close_date      INTEGER NOT NULL UNIQUE
        CHECK (close_date BETWEEN 10000101 AND 99991231),
    -- Проведенная операция закрытия; ее date_time - граница запрета изменений.
    ledger_batch_id INTEGER NOT NULL UNIQUE
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Момент выполнения закрытия в UTC, целое YYYYMMDDhhmmss.
    created_at      INTEGER NOT NULL,
    note            TEXT    NOT NULL DEFAULT ''
) STRICT;

-- Счета капитала закрытия по валютам: результат по доходам и результат по расходам; NULL - не задан. Счет - в валюте
-- строки (составные внешние ключи), вида equity и не виртуальный (триггеры ниже).
CREATE TABLE period_close_account (
    currency_id        TEXT    NOT NULL PRIMARY KEY
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    income_account_id  INTEGER NULL,
    expense_account_id INTEGER NULL,
    FOREIGN KEY (income_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (expense_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX period_close_account_income_idx ON period_close_account (income_account_id, currency_id);
CREATE INDEX period_close_account_expense_idx ON period_close_account (expense_account_id, currency_id);

-- Счета капитала закрытия - вида equity и не виртуальные.
-- +goose StatementBegin
CREATE TRIGGER period_close_account_kind_insert BEFORE INSERT ON period_close_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id, NEW.expense_account_id)
             AND (account_kind_id <> 'equity' OR is_virtual = 1))
BEGIN
    SELECT RAISE(ABORT, 'a period close account must be a non-virtual equity account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER period_close_account_kind_update BEFORE UPDATE ON period_close_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id, NEW.expense_account_id)
             AND (account_kind_id <> 'equity' OR is_virtual = 1))
BEGIN
    SELECT RAISE(ABORT, 'a period close account must be a non-virtual equity account');
END;
-- +goose StatementEnd

-- Страховка запрета изменений: без признака обхода (ledger_auto_bypass) нельзя вставить проведенную операцию и
-- сменить признак проведения операции с date_time не позже момента операции последнего закрытия (по close_date).
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_period_closed_insert BEFORE INSERT ON ledger_batch
WHEN NEW.posted = 1 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
 AND NEW.date_time <= (SELECT b.date_time FROM period_close p JOIN ledger_batch b ON b.id = p.ledger_batch_id
                       ORDER BY p.close_date DESC LIMIT 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted batch into a closed period');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_period_closed_update BEFORE UPDATE OF posted ON ledger_batch
WHEN NEW.posted IS NOT OLD.posted AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
 AND (SELECT b.date_time FROM period_close p JOIN ledger_batch b ON b.id = p.ledger_batch_id
      ORDER BY p.close_date DESC LIMIT 1) >= min(OLD.date_time, NEW.date_time)
BEGIN
    SELECT RAISE(ABORT, 'cannot post or unpost a batch in a closed period');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER ledger_batch_period_closed_update;
DROP TRIGGER ledger_batch_period_closed_insert;
DROP TRIGGER period_close_account_kind_update;
DROP TRIGGER period_close_account_kind_insert;
DROP INDEX period_close_account_expense_idx;
DROP INDEX period_close_account_income_idx;
DROP TABLE period_close_account;
DROP TABLE period_close;
