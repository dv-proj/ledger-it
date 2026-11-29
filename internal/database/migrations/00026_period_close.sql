-- +goose Up
-- Закрытие периода: операция закрытия (ledger_batch типа 'period_close', автоматическая; тип добавляет код) обнуляет
-- остатки счетов доходов и расходов на конец местного дня закрытия на субсчета валют счетов итога (капитала).
-- Последнее закрытие задает запрет изменений: операции с date_time не позже момента операции последнего закрытия не проводятся и не теряют проведения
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

-- Счета итога закрытия (как «Закрыть книгу» GnuCash): доходов и расходов (может быть один счет); суммы каждой валюты
-- закрытие проводит на субсчета валют этих счетов (создает их само). Единственная строка (id = 1); NULL - не задан.
-- Счет - вида equity (триггеры ниже), может быть виртуальным и в любой валюте.
CREATE TABLE period_close_setting (
    id                 INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
    income_account_id  INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    expense_account_id INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX period_close_setting_income_idx ON period_close_setting (income_account_id);
CREATE INDEX period_close_setting_expense_idx ON period_close_setting (expense_account_id);

-- Счета итога закрытия - вида equity.
-- +goose StatementBegin
CREATE TRIGGER period_close_setting_kind_insert BEFORE INSERT ON period_close_setting
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id, NEW.expense_account_id)
             AND account_kind_id <> 'equity')
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must be an equity account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER period_close_setting_kind_update BEFORE UPDATE ON period_close_setting
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id, NEW.expense_account_id)
             AND account_kind_id <> 'equity')
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must be an equity account');
END;
-- +goose StatementEnd

-- Вид счета итога закрытия не меняется на отличный от equity.
-- +goose StatementBegin
CREATE TRIGGER period_close_setting_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id <> 'equity'
 AND EXISTS (SELECT 1 FROM period_close_setting WHERE NEW.id IN (income_account_id, expense_account_id))
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must stay an equity account');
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
DROP TRIGGER period_close_setting_account_kind_update;
DROP TRIGGER period_close_setting_kind_update;
DROP TRIGGER period_close_setting_kind_insert;
DROP INDEX period_close_setting_expense_idx;
DROP INDEX period_close_setting_income_idx;
DROP TABLE period_close_setting;
DROP TABLE period_close;
