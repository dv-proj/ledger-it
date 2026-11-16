-- +goose Up
-- Типы операций главной книги. Строки добавляются кодом (при создании БД и при открытии
-- существующей): названия зависят от языка БД.
CREATE TABLE ledger_operation (
    id    TEXT NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label TEXT NOT NULL UNIQUE
        CHECK (label <> '')
) STRICT;

-- Операции (заголовки): дата и время UTC, целое YYYYMMDDhhmmss; posted = 1 - операция проведена
-- и не меняется (защищено триггерами ниже).
CREATE TABLE ledger_batch (
    id                  INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    date_time           INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    notes               TEXT    NOT NULL DEFAULT '',
    ledger_operation_id TEXT    NOT NULL
        REFERENCES ledger_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    posted              INTEGER NOT NULL DEFAULT 0
        CHECK (posted IN (0, 1))
) STRICT;

CREATE INDEX ledger_batch_date_time_idx ON ledger_batch (date_time);
CREATE INDEX ledger_batch_ledger_operation_id_idx ON ledger_batch (ledger_operation_id);

-- Проводки операций. amount со знаком: дебет +, кредит -, в минимальных единицах валюты счета.
-- NULL в ledger_account_id - черновая строка без счета.
CREATE TABLE ledger_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    amount            INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX ledger_trans_ledger_batch_id_idx ON ledger_trans (ledger_batch_id);
CREATE INDEX ledger_trans_ledger_account_id_idx ON ledger_trans (ledger_account_id);

-- Признак торгового счета валюты (используется при проведении): не более одного счета на валюту.
ALTER TABLE ledger_accounts ADD COLUMN trading_currency_id TEXT NULL
    REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE UNIQUE INDEX ledger_accounts_trading_currency_id_uidx ON ledger_accounts (trading_currency_id)
    WHERE trading_currency_id IS NOT NULL;
CREATE INDEX ledger_accounts_trading_currency_id_idx ON ledger_accounts (trading_currency_id);

-- Проведенную операцию нельзя менять: ни проводки, ни заголовок (кроме признака posted), ни удалять.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
  OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_delete BEFORE DELETE ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_delete BEFORE DELETE ON ledger_batch
WHEN OLD.posted = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted batch');
END;
-- +goose StatementEnd

-- Проведение (0 -> 1) и снятие проведения (1 -> 0) меняют только posted.
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_update BEFORE UPDATE ON ledger_batch
WHEN OLD.posted = 1
  AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.notes IS NOT OLD.notes
       OR NEW.ledger_operation_id IS NOT OLD.ledger_operation_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted batch');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER ledger_batch_posted_update;
DROP TRIGGER ledger_batch_posted_delete;
DROP TRIGGER ledger_trans_posted_delete;
DROP TRIGGER ledger_trans_posted_update;
DROP TRIGGER ledger_trans_posted_insert;
DROP INDEX ledger_accounts_trading_currency_id_idx;
DROP INDEX ledger_accounts_trading_currency_id_uidx;
ALTER TABLE ledger_accounts DROP COLUMN trading_currency_id;
DROP INDEX ledger_trans_ledger_account_id_idx;
DROP INDEX ledger_trans_ledger_batch_id_idx;
DROP TABLE ledger_trans;
DROP INDEX ledger_batch_ledger_operation_id_idx;
DROP INDEX ledger_batch_date_time_idx;
DROP TABLE ledger_batch;
DROP TABLE ledger_operation;
