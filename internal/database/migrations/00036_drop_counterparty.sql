-- +goose NO TRANSACTION
-- +goose Up
-- Переход от справочника контрагентов к аналитике COUNTERPARTY, шаг 2: ссылки на контрагентов (counterparty_id,
-- default_counterparty_id), признак счета counterparty_required и таблица counterparty удаляются; вместо них
-- действуют ссылки на наборы аналитик (00035), заполненные процедурой переноса при открытии БД.
--
-- Столбцы во внешних ключах ALTER TABLE DROP COLUMN не удаляет, поэтому таблицы пересобираются (порядок SQLite
-- "12 шагов"): на многие из них ссылаются внешние ключи других таблиц, и DROP TABLE при включенных внешних ключах
-- выполнил бы неявный DELETE (RESTRICT и CASCADE). PRAGMA foreign_keys внутри транзакции не действует, поэтому
-- миграция идет без транзакции goose: внешние ключи выключаются, вся пересборка - в одной явной транзакции, в ее
-- конце - проверка внешних ключей. legacy_alter_table: переименование таблицы не переписывает ссылки на нее в
-- триггерах и внешних ключах других таблиц (они указывают на новую таблицу с тем же именем). id и счетчики
-- AUTOINCREMENT (sqlite_sequence) сохраняются. Индексы и триггеры пересобранных таблиц пересоздаются по схеме
-- 00035; в защитах проведенных строк counterparty_id заменен на analytic_set_id. contract_table.analytic_set_id
-- становится NOT NULL (у договора всегда был контрагент).

-- Защита от потери данных: если хоть у одной строки есть контрагент, но нет набора аналитик (перенос не выполнен),
-- миграция прерывается до каких-либо изменений.
DROP TABLE IF EXISTS temp.counterparty_guard;
CREATE TEMP TABLE counterparty_guard (unmigrated INTEGER NOT NULL CHECK (unmigrated = 0));
INSERT INTO counterparty_guard (unmigrated) SELECT
      (SELECT count(*) FROM ledger_accounts WHERE default_counterparty_id IS NOT NULL AND default_analytic_set_id IS NULL)
    + (SELECT count(*) FROM ledger_trans WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM exchange_table WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM invent_journal WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM purch_table WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM sales_table WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM contract_table WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM contract_trans WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM contract_salary_account WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL)
    + (SELECT count(*) FROM account_movement_trans WHERE counterparty_id IS NOT NULL AND analytic_set_id IS NULL);
DROP TABLE temp.counterparty_guard;

PRAGMA foreign_keys = OFF;
PRAGMA legacy_alter_table = ON;
BEGIN IMMEDIATE;

-- ledger_accounts
ALTER TABLE ledger_accounts RENAME TO ledger_accounts_old;
CREATE TABLE ledger_accounts (
    id                      INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft                     INTEGER NOT NULL,
    rgt                     INTEGER NOT NULL,
    -- Глубина вложенности: 0 у счетов верхнего уровня.
    level                   INTEGER NOT NULL,
    -- Сегмент кода счета.
    code                    TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самого счета через '~'; поддерживается кодом приложения.
    full_code               TEXT    NOT NULL UNIQUE,
    name                    TEXT    NOT NULL
        CHECK (name <> ''),
    -- Удаление валюты удаляет ее торговый счет; остальные счета удаление валюты запрещают (триггер ниже),
    -- проводки по торговому счету - составной внешний ключ ledger_trans.
    currency_id             TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    -- Остаток в минимальных единицах валюты; поддерживается кодом приложения.
    balance                 INTEGER NOT NULL DEFAULT 0,
    account_kind_id         TEXT    NOT NULL
        REFERENCES account_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Набор аналитик по умолчанию: подставляется в новую проводку при выборе счета; NULL - не задан.
    -- Действующее значение - собственное либо ближайшего предка с заданным (считается запросом).
    default_analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Виртуальный счет: в проводках не используется (триггеры ниже).
    is_virtual              INTEGER NOT NULL DEFAULT 0
        CHECK (is_virtual IN (0, 1)), money_account INTEGER NULL
    CHECK (money_account IN (0, 1)),
    CHECK (lft >= 1 AND rgt > lft AND level >= 0),
    -- Цель составного внешнего ключа ledger_trans (ledger_account_id, currency_id).
    UNIQUE (id, currency_id)
) STRICT;
INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id, is_virtual, money_account, default_analytic_set_id)
    SELECT id, lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id, is_virtual, money_account, default_analytic_set_id FROM ledger_accounts_old;
DELETE FROM sqlite_sequence WHERE name = 'ledger_accounts';
UPDATE sqlite_sequence SET name = 'ledger_accounts' WHERE name = 'ledger_accounts_old';
DROP TABLE ledger_accounts_old;

-- ledger_trans
ALTER TABLE ledger_trans RENAME TO ledger_trans_old;
CREATE TABLE ledger_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Набор аналитик проводки; NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта проводки; NULL только у строки без счета.
    currency_id       TEXT    NULL, location_id INTEGER NULL
    REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT, item_id INTEGER NULL
    REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT, qty INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '',
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO ledger_trans (id, ledger_batch_id, ledger_account_id, amount, currency_id, location_id, item_id, qty, note, analytic_set_id)
    SELECT id, ledger_batch_id, ledger_account_id, amount, currency_id, location_id, item_id, qty, note, analytic_set_id FROM ledger_trans_old;
DELETE FROM sqlite_sequence WHERE name = 'ledger_trans';
UPDATE sqlite_sequence SET name = 'ledger_trans' WHERE name = 'ledger_trans_old';
DROP TABLE ledger_trans_old;

-- exchange_table
ALTER TABLE exchange_table RENAME TO exchange_table_old;
CREATE TABLE exchange_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    -- Набор аналитик обмена (ставится во все проводки операции); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    note            TEXT    NOT NULL DEFAULT '',
    -- Операция главной книги; NULL - не разнесена. Ставится и снимается только разноской и ее отменой.
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    from_account_id INTEGER NOT NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    from_amount     INTEGER NOT NULL
        CHECK (from_amount > 0),
    to_account_id   INTEGER NOT NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_amount       INTEGER NOT NULL
        CHECK (to_amount > 0),
    CHECK (from_account_id <> to_account_id)
) STRICT;
INSERT INTO exchange_table (id, date_time, note, ledger_batch_id, from_account_id, from_amount, to_account_id, to_amount, analytic_set_id)
    SELECT id, date_time, note, ledger_batch_id, from_account_id, from_amount, to_account_id, to_amount, analytic_set_id FROM exchange_table_old;
DELETE FROM sqlite_sequence WHERE name = 'exchange_table';
UPDATE sqlite_sequence SET name = 'exchange_table' WHERE name = 'exchange_table_old';
DROP TABLE exchange_table_old;

-- invent_journal
ALTER TABLE invent_journal RENAME TO invent_journal_old;
CREATE TABLE invent_journal (
    id                  INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time           INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note                TEXT    NOT NULL DEFAULT '',
    invent_operation_id TEXT    NOT NULL
        REFERENCES invent_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Набор аналитик журнала (ставится во все проводки разноски); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Места хранения: источник и получатель; NULL - не используется или не выбрано.
    from_location_id    INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_location_id      INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счета и их валюты: не виртуальные и не торговые (триггеры ниже); NULL - не используется или не выбран.
    from_account_id     INTEGER NULL,
    from_currency_id    TEXT    NULL,
    to_account_id       INTEGER NULL,
    to_currency_id      TEXT    NULL,
    -- Сумма шапки в валюте парного счета.
    -- Знак зависит от sign_mode типа операции (триггеры ниже).
    amount_sum          INTEGER NOT NULL DEFAULT 0,
    -- Операция главной книги; NULL - не разнесен. Ставится и снимается только разноской и ее отменой.
    ledger_batch_id     INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT, currency_id TEXT NULL
    REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((from_account_id IS NULL) = (from_currency_id IS NULL)),
    CHECK ((to_account_id IS NULL) = (to_currency_id IS NULL)),
    FOREIGN KEY (from_account_id, from_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (to_account_id, to_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO invent_journal (id, date_time, note, invent_operation_id, from_location_id, to_location_id, from_account_id, from_currency_id, to_account_id, to_currency_id, amount_sum, ledger_batch_id, currency_id, analytic_set_id)
    SELECT id, date_time, note, invent_operation_id, from_location_id, to_location_id, from_account_id, from_currency_id, to_account_id, to_currency_id, amount_sum, ledger_batch_id, currency_id, analytic_set_id FROM invent_journal_old;
DELETE FROM sqlite_sequence WHERE name = 'invent_journal';
UPDATE sqlite_sequence SET name = 'invent_journal' WHERE name = 'invent_journal_old';
DROP TABLE invent_journal_old;

-- purch_table
ALTER TABLE purch_table RENAME TO purch_table_old;
CREATE TABLE purch_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    -- Набор аналитик закупки (поставщик и др.; ставится во все проводки); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Склад (место хранения); NULL - не выбран.
    location_id     INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет расчетов и его валюта: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    account_id      INTEGER NULL,
    currency_id     TEXT    NULL,
    amount_sum      INTEGER NOT NULL DEFAULT 0
        CHECK (amount_sum >= 0),
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT, location_amount INTEGER NOT NULL DEFAULT 0 CHECK (location_amount >= 0),
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO purch_table (id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id)
    SELECT id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id FROM purch_table_old;
DELETE FROM sqlite_sequence WHERE name = 'purch_table';
UPDATE sqlite_sequence SET name = 'purch_table' WHERE name = 'purch_table_old';
DROP TABLE purch_table_old;

-- sales_table
ALTER TABLE sales_table RENAME TO sales_table_old;
CREATE TABLE sales_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    -- Набор аналитик продажи (покупатель и др.; ставится во все проводки); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Склад (место хранения); NULL - не выбран.
    location_id     INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет расчетов и его валюта: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    account_id      INTEGER NULL,
    currency_id     TEXT    NULL,
    amount_sum      INTEGER NOT NULL DEFAULT 0
        CHECK (amount_sum >= 0),
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT, location_amount INTEGER NOT NULL DEFAULT 0 CHECK (location_amount >= 0),
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO sales_table (id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id)
    SELECT id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id FROM sales_table_old;
DELETE FROM sqlite_sequence WHERE name = 'sales_table';
UPDATE sqlite_sequence SET name = 'sales_table' WHERE name = 'sales_table_old';
DROP TABLE sales_table_old;

-- contract_table
ALTER TABLE contract_table RENAME TO contract_table_old;
CREATE TABLE contract_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Набор аналитик договора (контрагент и др.).
    analytic_set_id INTEGER NOT NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    kind_id         TEXT    NOT NULL
        REFERENCES contract_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    state_id        TEXT    NOT NULL DEFAULT 'draft'
        REFERENCES contract_state (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    currency_id     TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    date_start      INTEGER NULL CHECK (date_start BETWEEN 10000101 AND 99991231),
    date_end        INTEGER NULL CHECK (date_end BETWEEN 10000101 AND 99991231),
    note            TEXT    NOT NULL DEFAULT '',
    UNIQUE (id, kind_id),
    UNIQUE (id, currency_id)
) STRICT;
INSERT INTO contract_table (id, kind_id, state_id, currency_id, date_start, date_end, note, analytic_set_id)
    SELECT id, kind_id, state_id, currency_id, date_start, date_end, note, analytic_set_id FROM contract_table_old;
DELETE FROM sqlite_sequence WHERE name = 'contract_table';
UPDATE sqlite_sequence SET name = 'contract_table' WHERE name = 'contract_table_old';
DROP TABLE contract_table_old;

-- contract_trans
ALTER TABLE contract_trans RENAME TO contract_trans_old;
CREATE TABLE contract_trans (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id    INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    account_id  INTEGER NOT NULL,
    -- Набор аналитик строки, выбранный при сохранении (заданный в строке, иначе набор вида начисления,
    -- иначе набор договора); ставится в проводки строки. NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    amount      INTEGER NOT NULL CHECK (amount <> 0),
    line_no     INTEGER NOT NULL CHECK (line_no >= 0),
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES contract_batch (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO contract_trans (id, batch_id, currency_id, account_id, amount, line_no, analytic_set_id)
    SELECT id, batch_id, currency_id, account_id, amount, line_no, analytic_set_id FROM contract_trans_old;
DELETE FROM sqlite_sequence WHERE name = 'contract_trans';
UPDATE sqlite_sequence SET name = 'contract_trans' WHERE name = 'contract_trans_old';
DROP TABLE contract_trans_old;

-- contract_salary_account
ALTER TABLE contract_salary_account RENAME TO contract_salary_account_old;
CREATE TABLE contract_salary_account (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE CHECK (name <> ''),
    account_id  INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    direction   TEXT    NOT NULL CHECK (direction IN ('accrual', 'deduction')),
    -- Набор аналитик по умолчанию для строк выплаты; NULL - не задан (берется набор договора).
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO contract_salary_account (id, name, account_id, currency_id, direction, analytic_set_id)
    SELECT id, name, account_id, currency_id, direction, analytic_set_id FROM contract_salary_account_old;
DELETE FROM sqlite_sequence WHERE name = 'contract_salary_account';
UPDATE sqlite_sequence SET name = 'contract_salary_account' WHERE name = 'contract_salary_account_old';
DROP TABLE contract_salary_account_old;

-- account_movement_trans
ALTER TABLE account_movement_trans RENAME TO account_movement_trans_old;
CREATE TABLE account_movement_trans (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id        INTEGER NOT NULL,
    line_no         INTEGER NOT NULL
        CHECK (line_no >= 1),
    account_id      INTEGER NULL,
    currency_id     TEXT    NOT NULL,
    amount          INTEGER NOT NULL
        CHECK (amount <> 0),
    -- Набор аналитик строки (ставится в обе проводки пары); NULL - не выбран.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    note            TEXT    NOT NULL DEFAULT '',
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES account_movement_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO account_movement_trans (id, batch_id, line_no, account_id, currency_id, amount, note, analytic_set_id)
    SELECT id, batch_id, line_no, account_id, currency_id, amount, note, analytic_set_id FROM account_movement_trans_old;
DELETE FROM sqlite_sequence WHERE name = 'account_movement_trans';
UPDATE sqlite_sequence SET name = 'account_movement_trans' WHERE name = 'account_movement_trans_old';
DROP TABLE account_movement_trans_old;

-- Справочник контрагентов: индексы и триггеры удаляются вместе с таблицей.
DROP TABLE counterparty;

-- Индексы и триггеры ledger_accounts.
CREATE INDEX ledger_accounts_account_kind_id_idx ON ledger_accounts (account_kind_id);
CREATE INDEX ledger_accounts_currency_id_idx ON ledger_accounts (currency_id);
CREATE INDEX ledger_accounts_default_analytic_set_id_idx ON ledger_accounts (default_analytic_set_id);
CREATE INDEX ledger_accounts_lft_idx ON ledger_accounts (lft);
CREATE INDEX ledger_accounts_rgt_idx ON ledger_accounts (rgt);
CREATE UNIQUE INDEX ledger_accounts_trading_uidx ON ledger_accounts (currency_id)
    WHERE account_kind_id = 'trading' AND is_virtual = 0;
-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_virtual_update BEFORE UPDATE OF is_virtual ON ledger_accounts
WHEN NEW.is_virtual = 1 AND EXISTS (SELECT 1 FROM ledger_trans WHERE ledger_account_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account with lines virtual');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_account_currency_update BEFORE UPDATE OF currency_id ON ledger_accounts
WHEN NEW.currency_id <> OLD.currency_id
 AND EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the currency of an account used in an exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an exchange virtual or trading');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER period_close_setting_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id <> 'equity'
 AND EXISTS (SELECT 1 FROM period_close_setting WHERE NEW.id IN (income_account_id, expense_account_id))
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must stay an equity account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id = 'trading'
 AND EXISTS (SELECT 1 FROM item_group WHERE expense_account_id = OLD.id OR income_account_id = OLD.id
                                       OR cost_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item group account a trading account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM location WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_batch WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_trans WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_salary_account WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_deposit WHERE deposit_account_id = OLD.id OR interest_account_id = OLD.id
                                                  OR payout_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_work WHERE income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_deposit_amend WHERE new_interest_account_id = OLD.id OR old_interest_account_id = OLD.id
                                                        OR new_payout_account_id = OLD.id OR old_payout_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_work_amend WHERE new_income_account_id = OLD.id OR old_income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_loan WHERE loan_account_id = OLD.id OR interest_account_id = OLD.id
                                               OR payment_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_loan_amend WHERE new_interest_account_id = OLD.id OR old_interest_account_id = OLD.id
                                                     OR new_payment_account_id = OLD.id OR old_payment_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_vendor WHERE balance_account_id = OLD.id OR expense_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_vendor_amend WHERE new_expense_account_id = OLD.id OR old_expense_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in a journal, a document, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd

-- Индексы и триггеры ledger_trans.
CREATE INDEX ledger_trans_analytic_set_id_idx ON ledger_trans (analytic_set_id);
CREATE INDEX ledger_trans_currency_id_idx ON ledger_trans (currency_id);
CREATE INDEX ledger_trans_item_id_idx ON ledger_trans (item_id);
CREATE INDEX ledger_trans_ledger_account_id_idx ON ledger_trans (ledger_account_id, currency_id);
CREATE INDEX ledger_trans_ledger_batch_id_idx ON ledger_trans (ledger_batch_id);
CREATE INDEX ledger_trans_location_id_idx ON ledger_trans (location_id);
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted batch');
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
CREATE TRIGGER ledger_trans_virtual_insert BEFORE INSERT ON ledger_trans
WHEN NEW.ledger_account_id IS NOT NULL
 AND (SELECT is_virtual FROM ledger_accounts WHERE id = NEW.ledger_account_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual account in a line');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_virtual_update BEFORE UPDATE OF ledger_account_id ON ledger_trans
WHEN NEW.ledger_account_id IS NOT NULL
 AND (SELECT is_virtual FROM ledger_accounts WHERE id = NEW.ledger_account_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual account in a line');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
      WHERE b.id = NEW.ledger_batch_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a batch of an automatic operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
       WHERE b.id = OLD.ledger_batch_id) = 1
      OR (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
          WHERE b.id = NEW.ledger_batch_id) = 1)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a batch of an automatic operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_delete BEFORE DELETE ON ledger_trans
WHEN (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
      WHERE b.id = OLD.ledger_batch_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a batch of an automatic operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
      OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.ledger_batch_id IS NOT OLD.ledger_batch_id OR NEW.amount IS NOT OLD.amount
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.location_id IS NOT OLD.location_id OR NEW.item_id IS NOT OLD.item_id OR NEW.qty IS NOT OLD.qty
      OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- Индексы и триггеры exchange_table.
CREATE INDEX exchange_table_analytic_set_id_idx ON exchange_table (analytic_set_id);
CREATE INDEX exchange_table_date_time_idx ON exchange_table (date_time);
CREATE INDEX exchange_table_from_account_id_idx ON exchange_table (from_account_id);
CREATE UNIQUE INDEX exchange_table_ledger_batch_id_uidx ON exchange_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX exchange_table_to_account_id_idx ON exchange_table (to_account_id);
-- +goose StatementBegin
CREATE TRIGGER exchange_table_accounts_insert BEFORE INSERT ON exchange_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_accounts_update BEFORE UPDATE OF from_account_id, to_account_id ON exchange_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_currencies_insert BEFORE INSERT ON exchange_table
WHEN (SELECT currency_id FROM ledger_accounts WHERE id = NEW.from_account_id)
   = (SELECT currency_id FROM ledger_accounts WHERE id = NEW.to_account_id)
BEGIN
    SELECT RAISE(ABORT, 'exchange accounts must have different currencies');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_currencies_update BEFORE UPDATE OF from_account_id, to_account_id ON exchange_table
WHEN (SELECT currency_id FROM ledger_accounts WHERE id = NEW.from_account_id)
   = (SELECT currency_id FROM ledger_accounts WHERE id = NEW.to_account_id)
BEGIN
    SELECT RAISE(ABORT, 'exchange accounts must have different currencies');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_insert BEFORE INSERT ON exchange_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_batch_update BEFORE UPDATE OF ledger_batch_id ON exchange_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an exchange is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_delete BEFORE DELETE ON exchange_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_update BEFORE UPDATE ON exchange_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.analytic_set_id IS NOT OLD.analytic_set_id
      OR NEW.note IS NOT OLD.note
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_amount IS NOT OLD.from_amount OR NEW.to_amount IS NOT OLD.to_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted exchange');
END;
-- +goose StatementEnd

-- Индексы и триггеры invent_journal.
CREATE INDEX invent_journal_analytic_set_id_idx ON invent_journal (analytic_set_id);
CREATE INDEX invent_journal_currency_id_idx ON invent_journal (currency_id);
CREATE INDEX invent_journal_date_time_idx ON invent_journal (date_time);
CREATE INDEX invent_journal_from_account_id_idx ON invent_journal (from_account_id);
CREATE INDEX invent_journal_from_currency_id_idx ON invent_journal (from_currency_id);
CREATE INDEX invent_journal_from_location_id_idx ON invent_journal (from_location_id);
CREATE INDEX invent_journal_invent_operation_id_idx ON invent_journal (invent_operation_id);
CREATE UNIQUE INDEX invent_journal_ledger_batch_id_uidx ON invent_journal (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX invent_journal_to_account_id_idx ON invent_journal (to_account_id);
CREATE INDEX invent_journal_to_currency_id_idx ON invent_journal (to_currency_id);
CREATE INDEX invent_journal_to_location_id_idx ON invent_journal (to_location_id);
-- +goose StatementBegin
CREATE TRIGGER invent_journal_account_insert BEFORE INSERT ON invent_journal
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_account_update BEFORE UPDATE OF from_account_id, to_account_id ON invent_journal
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_insert BEFORE INSERT ON invent_journal
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_batch_update BEFORE UPDATE OF ledger_batch_id ON invent_journal
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an inventory journal is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_delete BEFORE DELETE ON invent_journal
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_sign_insert BEFORE INSERT ON invent_journal
WHEN EXISTS (SELECT 1 FROM invent_operation o WHERE o.id = NEW.invent_operation_id
             AND ((o.sign_mode = 'positive' AND NEW.amount_sum < 0)
                  OR (o.sign_mode = 'negative' AND NEW.amount_sum > 0)))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory journal amount does not match the operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_sign_update BEFORE UPDATE OF invent_operation_id, amount_sum ON invent_journal
WHEN EXISTS (SELECT 1 FROM invent_operation o WHERE o.id = NEW.invent_operation_id
             AND ((o.sign_mode = 'positive' AND NEW.amount_sum < 0)
                  OR (o.sign_mode = 'negative' AND NEW.amount_sum > 0)))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory journal amount does not match the operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.analytic_set_id IS NOT OLD.analytic_set_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_currency_id IS NOT OLD.from_currency_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.currency_id IS NOT OLD.currency_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
END;
-- +goose StatementEnd

-- Индексы и триггеры purch_table.
CREATE INDEX purch_table_account_id_idx ON purch_table (account_id);
CREATE INDEX purch_table_analytic_set_id_idx ON purch_table (analytic_set_id);
CREATE INDEX purch_table_currency_id_idx ON purch_table (currency_id);
CREATE INDEX purch_table_date_time_idx ON purch_table (date_time);
CREATE UNIQUE INDEX purch_table_ledger_batch_id_uidx ON purch_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX purch_table_location_id_idx ON purch_table (location_id);
-- +goose StatementBegin
CREATE TRIGGER purch_table_account_insert BEFORE INSERT ON purch_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_account_update BEFORE UPDATE OF account_id ON purch_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_insert BEFORE INSERT ON purch_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_batch_update BEFORE UPDATE OF ledger_batch_id ON purch_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a purchase is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_delete BEFORE DELETE ON purch_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.location_amount IS NOT OLD.location_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
END;
-- +goose StatementEnd

-- Индексы и триггеры sales_table.
CREATE INDEX sales_table_account_id_idx ON sales_table (account_id);
CREATE INDEX sales_table_analytic_set_id_idx ON sales_table (analytic_set_id);
CREATE INDEX sales_table_currency_id_idx ON sales_table (currency_id);
CREATE INDEX sales_table_date_time_idx ON sales_table (date_time);
CREATE UNIQUE INDEX sales_table_ledger_batch_id_uidx ON sales_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX sales_table_location_id_idx ON sales_table (location_id);
-- +goose StatementBegin
CREATE TRIGGER sales_table_account_insert BEFORE INSERT ON sales_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_account_update BEFORE UPDATE OF account_id ON sales_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_insert BEFORE INSERT ON sales_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_batch_update BEFORE UPDATE OF ledger_batch_id ON sales_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a sale is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_delete BEFORE DELETE ON sales_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.location_amount IS NOT OLD.location_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
END;
-- +goose StatementEnd

-- Индексы и триггеры contract_table.
CREATE INDEX contract_table_analytic_set_id_idx ON contract_table (analytic_set_id);
CREATE INDEX contract_table_currency_id_idx ON contract_table (currency_id);
CREATE INDEX contract_table_kind_id_idx ON contract_table (kind_id);
CREATE INDEX contract_table_state_id_idx ON contract_table (state_id);

-- Индексы и триггеры contract_trans.
CREATE INDEX contract_trans_account_id_idx ON contract_trans (account_id);
CREATE INDEX contract_trans_analytic_set_id_idx ON contract_trans (analytic_set_id);
CREATE INDEX contract_trans_currency_id_idx ON contract_trans (currency_id);
-- +goose StatementBegin
CREATE TRIGGER contract_trans_account_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_account_update BEFORE UPDATE OF account_id ON contract_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_lines_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND operation_id IN ('open', 'close', 'amend'))
BEGIN
    SELECT RAISE(ABORT, 'an opening, a closing or an amendment has no lines');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted contract operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_delete BEFORE DELETE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted contract operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_update BEFORE UPDATE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.amount IS NOT OLD.amount
      OR NEW.line_no IS NOT OLD.line_no)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract operation');
END;
-- +goose StatementEnd

-- Индексы и триггеры contract_salary_account.
CREATE INDEX contract_salary_account_account_id_idx ON contract_salary_account (account_id);
CREATE INDEX contract_salary_account_analytic_set_id_idx ON contract_salary_account (analytic_set_id);
CREATE INDEX contract_salary_account_currency_id_idx ON contract_salary_account (currency_id);
-- +goose StatementBegin
CREATE TRIGGER contract_salary_account_account_insert BEFORE INSERT ON contract_salary_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a salary account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_salary_account_account_update BEFORE UPDATE OF account_id ON contract_salary_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a salary account');
END;
-- +goose StatementEnd

-- Индексы и триггеры account_movement_trans.
CREATE INDEX account_movement_trans_account_id_idx ON account_movement_trans (account_id, currency_id);
CREATE INDEX account_movement_trans_analytic_set_id_idx ON account_movement_trans (analytic_set_id);
CREATE INDEX account_movement_trans_batch_id_idx ON account_movement_trans (batch_id, currency_id);
CREATE INDEX account_movement_trans_currency_id_idx ON account_movement_trans (currency_id);
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_account_insert BEFORE INSERT ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_account_update BEFORE UPDATE OF account_id ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_same_insert BEFORE INSERT ON account_movement_trans
WHEN NEW.account_id = (SELECT account_id FROM account_movement_table WHERE id = NEW.batch_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_same_update BEFORE UPDATE OF account_id, batch_id ON account_movement_trans
WHEN NEW.account_id = (SELECT account_id FROM account_movement_table WHERE id = NEW.batch_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_insert BEFORE INSERT ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = NEW.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_delete BEFORE DELETE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = OLD.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_update BEFORE UPDATE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id IN (OLD.batch_id, NEW.batch_id) AND ledger_batch_id IS NOT NULL)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.line_no IS NOT OLD.line_no
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount IS NOT OLD.amount
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted account movement');
END;
-- +goose StatementEnd

-- Внешние ключи после пересборки: любое нарушение прерывает миграцию (транзакция не фиксируется).
DROP TABLE IF EXISTS temp.foreign_key_guard;
CREATE TEMP TABLE foreign_key_guard (violations INTEGER NOT NULL CHECK (violations = 0));
INSERT INTO foreign_key_guard (violations) SELECT count(*) FROM pragma_foreign_key_check;
DROP TABLE temp.foreign_key_guard;

COMMIT;
PRAGMA legacy_alter_table = OFF;
PRAGMA foreign_keys = ON;

-- +goose Down
-- Схема 00035 восстанавливается: контрагенты - из значений аналитики COUNTERPARTY, ссылка на контрагента - значение
-- COUNTERPARTY набора аналитик (нет такого значения - NULL), признак counterparty_required и счета поступлений и
-- списания контрагентов - NULL. Договор, в наборе которого нет значения COUNTERPARTY, не восстановить: откат
-- прерывается (contract_table.counterparty_id NOT NULL).
PRAGMA foreign_keys = OFF;
PRAGMA legacy_alter_table = ON;
BEGIN IMMEDIATE;

CREATE TABLE counterparty (
    id        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft       INTEGER NOT NULL,
    rgt       INTEGER NOT NULL,
    -- Глубина вложенности: 0 у контрагентов верхнего уровня.
    level     INTEGER NOT NULL,
    -- Сегмент кода контрагента.
    code      TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самого контрагента через '~'; поддерживается кодом приложения.
    full_code TEXT    NOT NULL UNIQUE,
    name      TEXT    NOT NULL
        CHECK (name <> ''), income_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT, writeoff_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (lft >= 1 AND rgt > lft AND level >= 0)
) STRICT;
-- Контрагенты восстанавливаются из значений аналитики COUNTERPARTY (id, границы и уровень значения; полный код - без
-- кода аналитики), счета поступлений и списания не задаются.
INSERT INTO counterparty (id, lft, rgt, level, code, full_code, name)
    SELECT v.id, v.lft, v.rgt, v.level, v.code, substr(v.full_code, length(a.code) + 2), v.name
    FROM analytic_value v JOIN analytic_table a ON a.id = v.analytic_id
    WHERE a.code = 'COUNTERPARTY';
CREATE INDEX counterparty_income_account_id_idx ON counterparty (income_account_id);
CREATE INDEX counterparty_lft_idx ON counterparty (lft);
CREATE INDEX counterparty_rgt_idx ON counterparty (rgt);
CREATE INDEX counterparty_writeoff_account_id_idx ON counterparty (writeoff_account_id);
-- +goose StatementBegin
CREATE TRIGGER counterparty_income_account_insert BEFORE INSERT ON counterparty
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as an income account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER counterparty_income_account_update BEFORE UPDATE OF income_account_id ON counterparty
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as an income account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER counterparty_writeoff_account_insert BEFORE INSERT ON counterparty
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.writeoff_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a writeoff account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER counterparty_writeoff_account_update BEFORE UPDATE OF writeoff_account_id ON counterparty
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.writeoff_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a writeoff account');
END;
-- +goose StatementEnd

-- ledger_accounts
ALTER TABLE ledger_accounts RENAME TO ledger_accounts_old;
CREATE TABLE ledger_accounts (
    id                      INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft                     INTEGER NOT NULL,
    rgt                     INTEGER NOT NULL,
    -- Глубина вложенности: 0 у счетов верхнего уровня.
    level                   INTEGER NOT NULL,
    -- Сегмент кода счета.
    code                    TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самого счета через '~'; поддерживается кодом приложения.
    full_code               TEXT    NOT NULL UNIQUE,
    name                    TEXT    NOT NULL
        CHECK (name <> ''),
    -- Удаление валюты удаляет ее торговый счет; остальные счета удаление валюты запрещают (триггер ниже),
    -- проводки по торговому счету - составной внешний ключ ledger_trans.
    currency_id             TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    -- Остаток в минимальных единицах валюты; поддерживается кодом приложения.
    balance                 INTEGER NOT NULL DEFAULT 0,
    account_kind_id         TEXT    NOT NULL
        REFERENCES account_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Признак "вести по контрагентам": 1 - да, 0 - нет, NULL - наследовать от ближайшего предка с заданным
    -- значением (если такого нет - "нет"). Действующее значение в БД не хранится.
    counterparty_required   INTEGER NULL
        CHECK (counterparty_required IN (0, 1)),
    -- Контрагент по умолчанию: подставляется в новую проводку при выборе счета; NULL - не задан.
    -- Действующее значение - собственное либо ближайшего предка с заданным (считается запросом).
    default_counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Виртуальный счет: в проводках не используется (триггеры ниже).
    is_virtual              INTEGER NOT NULL DEFAULT 0
        CHECK (is_virtual IN (0, 1)), money_account INTEGER NULL
    CHECK (money_account IN (0, 1)), default_analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (lft >= 1 AND rgt > lft AND level >= 0),
    -- Цель составного внешнего ключа ledger_trans (ledger_account_id, currency_id).
    UNIQUE (id, currency_id)
) STRICT;
INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id, is_virtual, money_account, default_analytic_set_id, default_counterparty_id)
    SELECT id, lft, rgt, level, code, full_code, name, currency_id, balance, account_kind_id, is_virtual, money_account, default_analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = ledger_accounts_old.default_analytic_set_id) FROM ledger_accounts_old;
DELETE FROM sqlite_sequence WHERE name = 'ledger_accounts';
UPDATE sqlite_sequence SET name = 'ledger_accounts' WHERE name = 'ledger_accounts_old';
DROP TABLE ledger_accounts_old;

-- ledger_trans
ALTER TABLE ledger_trans RENAME TO ledger_trans_old;
CREATE TABLE ledger_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Контрагент проводки; NULL - не выбран (допустим и контрагент-группа).
    counterparty_id   INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта проводки; NULL только у строки без счета.
    currency_id       TEXT    NULL, location_id INTEGER NULL
    REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT, item_id INTEGER NULL
    REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT, qty INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO ledger_trans (id, ledger_batch_id, ledger_account_id, amount, currency_id, location_id, item_id, qty, note, analytic_set_id, counterparty_id)
    SELECT id, ledger_batch_id, ledger_account_id, amount, currency_id, location_id, item_id, qty, note, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = ledger_trans_old.analytic_set_id) FROM ledger_trans_old;
DELETE FROM sqlite_sequence WHERE name = 'ledger_trans';
UPDATE sqlite_sequence SET name = 'ledger_trans' WHERE name = 'ledger_trans_old';
DROP TABLE ledger_trans_old;

-- exchange_table
ALTER TABLE exchange_table RENAME TO exchange_table_old;
CREATE TABLE exchange_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    -- Контрагент обмена; NULL - не задан.
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    note            TEXT    NOT NULL DEFAULT '',
    -- Операция главной книги; NULL - не разнесена. Ставится и снимается только разноской и ее отменой.
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    from_account_id INTEGER NOT NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    from_amount     INTEGER NOT NULL
        CHECK (from_amount > 0),
    to_account_id   INTEGER NOT NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_amount       INTEGER NOT NULL
        CHECK (to_amount > 0), analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (from_account_id <> to_account_id)
) STRICT;
INSERT INTO exchange_table (id, date_time, note, ledger_batch_id, from_account_id, from_amount, to_account_id, to_amount, analytic_set_id, counterparty_id)
    SELECT id, date_time, note, ledger_batch_id, from_account_id, from_amount, to_account_id, to_amount, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = exchange_table_old.analytic_set_id) FROM exchange_table_old;
DELETE FROM sqlite_sequence WHERE name = 'exchange_table';
UPDATE sqlite_sequence SET name = 'exchange_table' WHERE name = 'exchange_table_old';
DROP TABLE exchange_table_old;

-- invent_journal
ALTER TABLE invent_journal RENAME TO invent_journal_old;
CREATE TABLE invent_journal (
    id                  INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time           INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note                TEXT    NOT NULL DEFAULT '',
    invent_operation_id TEXT    NOT NULL
        REFERENCES invent_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Контрагент журнала; NULL - не задан.
    counterparty_id     INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Места хранения: источник и получатель; NULL - не используется или не выбрано.
    from_location_id    INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_location_id      INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счета и их валюты: не виртуальные и не торговые (триггеры ниже); NULL - не используется или не выбран.
    from_account_id     INTEGER NULL,
    from_currency_id    TEXT    NULL,
    to_account_id       INTEGER NULL,
    to_currency_id      TEXT    NULL,
    -- Сумма шапки в валюте парного счета.
    -- Знак зависит от sign_mode типа операции (триггеры ниже).
    amount_sum          INTEGER NOT NULL DEFAULT 0,
    -- Операция главной книги; NULL - не разнесен. Ставится и снимается только разноской и ее отменой.
    ledger_batch_id     INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT, currency_id TEXT NULL
    REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT, analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((from_account_id IS NULL) = (from_currency_id IS NULL)),
    CHECK ((to_account_id IS NULL) = (to_currency_id IS NULL)),
    FOREIGN KEY (from_account_id, from_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (to_account_id, to_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO invent_journal (id, date_time, note, invent_operation_id, from_location_id, to_location_id, from_account_id, from_currency_id, to_account_id, to_currency_id, amount_sum, ledger_batch_id, currency_id, analytic_set_id, counterparty_id)
    SELECT id, date_time, note, invent_operation_id, from_location_id, to_location_id, from_account_id, from_currency_id, to_account_id, to_currency_id, amount_sum, ledger_batch_id, currency_id, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = invent_journal_old.analytic_set_id) FROM invent_journal_old;
DELETE FROM sqlite_sequence WHERE name = 'invent_journal';
UPDATE sqlite_sequence SET name = 'invent_journal' WHERE name = 'invent_journal_old';
DROP TABLE invent_journal_old;

-- purch_table
ALTER TABLE purch_table RENAME TO purch_table_old;
CREATE TABLE purch_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Склад (место хранения); NULL - не выбран.
    location_id     INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет расчетов и его валюта: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    account_id      INTEGER NULL,
    currency_id     TEXT    NULL,
    amount_sum      INTEGER NOT NULL DEFAULT 0
        CHECK (amount_sum >= 0),
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT, location_amount INTEGER NOT NULL DEFAULT 0 CHECK (location_amount >= 0), analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO purch_table (id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id, counterparty_id)
    SELECT id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = purch_table_old.analytic_set_id) FROM purch_table_old;
DELETE FROM sqlite_sequence WHERE name = 'purch_table';
UPDATE sqlite_sequence SET name = 'purch_table' WHERE name = 'purch_table_old';
DROP TABLE purch_table_old;

-- sales_table
ALTER TABLE sales_table RENAME TO sales_table_old;
CREATE TABLE sales_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Склад (место хранения); NULL - не выбран.
    location_id     INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет расчетов и его валюта: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    account_id      INTEGER NULL,
    currency_id     TEXT    NULL,
    amount_sum      INTEGER NOT NULL DEFAULT 0
        CHECK (amount_sum >= 0),
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT, location_amount INTEGER NOT NULL DEFAULT 0 CHECK (location_amount >= 0), analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO sales_table (id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id, counterparty_id)
    SELECT id, date_time, note, location_id, account_id, currency_id, amount_sum, ledger_batch_id, location_amount, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = sales_table_old.analytic_set_id) FROM sales_table_old;
DELETE FROM sqlite_sequence WHERE name = 'sales_table';
UPDATE sqlite_sequence SET name = 'sales_table' WHERE name = 'sales_table_old';
DROP TABLE sales_table_old;

-- contract_table
ALTER TABLE contract_table RENAME TO contract_table_old;
CREATE TABLE contract_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    counterparty_id INTEGER NOT NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    kind_id         TEXT    NOT NULL
        REFERENCES contract_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    state_id        TEXT    NOT NULL DEFAULT 'draft'
        REFERENCES contract_state (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    currency_id     TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    date_start      INTEGER NULL CHECK (date_start BETWEEN 10000101 AND 99991231),
    date_end        INTEGER NULL CHECK (date_end BETWEEN 10000101 AND 99991231),
    note            TEXT    NOT NULL DEFAULT '', analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    UNIQUE (id, kind_id),
    UNIQUE (id, currency_id)
) STRICT;
INSERT INTO contract_table (id, kind_id, state_id, currency_id, date_start, date_end, note, analytic_set_id, counterparty_id)
    SELECT id, kind_id, state_id, currency_id, date_start, date_end, note, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = contract_table_old.analytic_set_id) FROM contract_table_old;
DELETE FROM sqlite_sequence WHERE name = 'contract_table';
UPDATE sqlite_sequence SET name = 'contract_table' WHERE name = 'contract_table_old';
DROP TABLE contract_table_old;

-- contract_trans
ALTER TABLE contract_trans RENAME TO contract_trans_old;
CREATE TABLE contract_trans (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id    INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    account_id  INTEGER NOT NULL,
    -- Контрагент строки: копия значения, выбранного при сохранении (заданное в строке, иначе контрагент вида
    -- начисления, иначе контрагент договора); в проводку попадает только по счету, который ведется по контрагентам.
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    amount      INTEGER NOT NULL CHECK (amount <> 0),
    line_no     INTEGER NOT NULL CHECK (line_no >= 0), analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES contract_batch (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO contract_trans (id, batch_id, currency_id, account_id, amount, line_no, analytic_set_id, counterparty_id)
    SELECT id, batch_id, currency_id, account_id, amount, line_no, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = contract_trans_old.analytic_set_id) FROM contract_trans_old;
DELETE FROM sqlite_sequence WHERE name = 'contract_trans';
UPDATE sqlite_sequence SET name = 'contract_trans' WHERE name = 'contract_trans_old';
DROP TABLE contract_trans_old;

-- contract_salary_account
ALTER TABLE contract_salary_account RENAME TO contract_salary_account_old;
CREATE TABLE contract_salary_account (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE CHECK (name <> ''),
    account_id  INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    direction   TEXT    NOT NULL CHECK (direction IN ('accrual', 'deduction')),
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT, analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO contract_salary_account (id, name, account_id, currency_id, direction, analytic_set_id, counterparty_id)
    SELECT id, name, account_id, currency_id, direction, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = contract_salary_account_old.analytic_set_id) FROM contract_salary_account_old;
DELETE FROM sqlite_sequence WHERE name = 'contract_salary_account';
UPDATE sqlite_sequence SET name = 'contract_salary_account' WHERE name = 'contract_salary_account_old';
DROP TABLE contract_salary_account_old;

-- account_movement_trans
ALTER TABLE account_movement_trans RENAME TO account_movement_trans_old;
CREATE TABLE account_movement_trans (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id        INTEGER NOT NULL,
    line_no         INTEGER NOT NULL
        CHECK (line_no >= 1),
    account_id      INTEGER NULL,
    currency_id     TEXT    NOT NULL,
    amount          INTEGER NOT NULL
        CHECK (amount <> 0),
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    note            TEXT    NOT NULL DEFAULT '', analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES account_movement_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
INSERT INTO account_movement_trans (id, batch_id, line_no, account_id, currency_id, amount, note, analytic_set_id, counterparty_id)
    SELECT id, batch_id, line_no, account_id, currency_id, amount, note, analytic_set_id, (SELECT i.value_id FROM analytic_set_item i JOIN analytic_table a ON a.id = i.analytic_id
        WHERE a.code = 'COUNTERPARTY' AND i.set_id = account_movement_trans_old.analytic_set_id) FROM account_movement_trans_old;
DELETE FROM sqlite_sequence WHERE name = 'account_movement_trans';
UPDATE sqlite_sequence SET name = 'account_movement_trans' WHERE name = 'account_movement_trans_old';
DROP TABLE account_movement_trans_old;

-- Индексы и триггеры ledger_accounts.
CREATE INDEX ledger_accounts_account_kind_id_idx ON ledger_accounts (account_kind_id);
CREATE INDEX ledger_accounts_currency_id_idx ON ledger_accounts (currency_id);
CREATE INDEX ledger_accounts_default_analytic_set_id_idx ON ledger_accounts (default_analytic_set_id);
CREATE INDEX ledger_accounts_default_counterparty_id_idx ON ledger_accounts (default_counterparty_id);
CREATE INDEX ledger_accounts_lft_idx ON ledger_accounts (lft);
CREATE INDEX ledger_accounts_rgt_idx ON ledger_accounts (rgt);
CREATE UNIQUE INDEX ledger_accounts_trading_uidx ON ledger_accounts (currency_id)
    WHERE account_kind_id = 'trading' AND is_virtual = 0;
-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_virtual_update BEFORE UPDATE OF is_virtual ON ledger_accounts
WHEN NEW.is_virtual = 1 AND EXISTS (SELECT 1 FROM ledger_trans WHERE ledger_account_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account with lines virtual');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_account_currency_update BEFORE UPDATE OF currency_id ON ledger_accounts
WHEN NEW.currency_id <> OLD.currency_id
 AND EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the currency of an account used in an exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an exchange virtual or trading');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER period_close_setting_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id <> 'equity'
 AND EXISTS (SELECT 1 FROM period_close_setting WHERE NEW.id IN (income_account_id, expense_account_id))
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must stay an equity account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id = 'trading'
 AND EXISTS (SELECT 1 FROM item_group WHERE expense_account_id = OLD.id OR income_account_id = OLD.id
                                       OR cost_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item group account a trading account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM location WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_batch WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_trans WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_salary_account WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_deposit WHERE deposit_account_id = OLD.id OR interest_account_id = OLD.id
                                                  OR payout_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_work WHERE income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_deposit_amend WHERE new_interest_account_id = OLD.id OR old_interest_account_id = OLD.id
                                                        OR new_payout_account_id = OLD.id OR old_payout_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_work_amend WHERE new_income_account_id = OLD.id OR old_income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_loan WHERE loan_account_id = OLD.id OR interest_account_id = OLD.id
                                               OR payment_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_loan_amend WHERE new_interest_account_id = OLD.id OR old_interest_account_id = OLD.id
                                                     OR new_payment_account_id = OLD.id OR old_payment_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_vendor WHERE balance_account_id = OLD.id OR expense_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_vendor_amend WHERE new_expense_account_id = OLD.id OR old_expense_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in a journal, a document, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd

-- Индексы и триггеры ledger_trans.
CREATE INDEX ledger_trans_analytic_set_id_idx ON ledger_trans (analytic_set_id);
CREATE INDEX ledger_trans_counterparty_id_idx ON ledger_trans (counterparty_id);
CREATE INDEX ledger_trans_currency_id_idx ON ledger_trans (currency_id);
CREATE INDEX ledger_trans_item_id_idx ON ledger_trans (item_id);
CREATE INDEX ledger_trans_ledger_account_id_idx ON ledger_trans (ledger_account_id, currency_id);
CREATE INDEX ledger_trans_ledger_batch_id_idx ON ledger_trans (ledger_batch_id);
CREATE INDEX ledger_trans_location_id_idx ON ledger_trans (location_id);
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted batch');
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
CREATE TRIGGER ledger_trans_virtual_insert BEFORE INSERT ON ledger_trans
WHEN NEW.ledger_account_id IS NOT NULL
 AND (SELECT is_virtual FROM ledger_accounts WHERE id = NEW.ledger_account_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual account in a line');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_virtual_update BEFORE UPDATE OF ledger_account_id ON ledger_trans
WHEN NEW.ledger_account_id IS NOT NULL
 AND (SELECT is_virtual FROM ledger_accounts WHERE id = NEW.ledger_account_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual account in a line');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
      WHERE b.id = NEW.ledger_batch_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a batch of an automatic operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
       WHERE b.id = OLD.ledger_batch_id) = 1
      OR (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
          WHERE b.id = NEW.ledger_batch_id) = 1)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a batch of an automatic operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_delete BEFORE DELETE ON ledger_trans
WHEN (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
      WHERE b.id = OLD.ledger_batch_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a batch of an automatic operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
      OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.ledger_batch_id IS NOT OLD.ledger_batch_id OR NEW.amount IS NOT OLD.amount
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.location_id IS NOT OLD.location_id OR NEW.item_id IS NOT OLD.item_id OR NEW.qty IS NOT OLD.qty
      OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- Индексы и триггеры exchange_table.
CREATE INDEX exchange_table_analytic_set_id_idx ON exchange_table (analytic_set_id);
CREATE INDEX exchange_table_counterparty_id_idx ON exchange_table (counterparty_id);
CREATE INDEX exchange_table_date_time_idx ON exchange_table (date_time);
CREATE INDEX exchange_table_from_account_id_idx ON exchange_table (from_account_id);
CREATE UNIQUE INDEX exchange_table_ledger_batch_id_uidx ON exchange_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX exchange_table_to_account_id_idx ON exchange_table (to_account_id);
-- +goose StatementBegin
CREATE TRIGGER exchange_table_accounts_insert BEFORE INSERT ON exchange_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_accounts_update BEFORE UPDATE OF from_account_id, to_account_id ON exchange_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_currencies_insert BEFORE INSERT ON exchange_table
WHEN (SELECT currency_id FROM ledger_accounts WHERE id = NEW.from_account_id)
   = (SELECT currency_id FROM ledger_accounts WHERE id = NEW.to_account_id)
BEGIN
    SELECT RAISE(ABORT, 'exchange accounts must have different currencies');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_currencies_update BEFORE UPDATE OF from_account_id, to_account_id ON exchange_table
WHEN (SELECT currency_id FROM ledger_accounts WHERE id = NEW.from_account_id)
   = (SELECT currency_id FROM ledger_accounts WHERE id = NEW.to_account_id)
BEGIN
    SELECT RAISE(ABORT, 'exchange accounts must have different currencies');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_insert BEFORE INSERT ON exchange_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_batch_update BEFORE UPDATE OF ledger_batch_id ON exchange_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an exchange is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_delete BEFORE DELETE ON exchange_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted exchange');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_update BEFORE UPDATE ON exchange_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.note IS NOT OLD.note
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_amount IS NOT OLD.from_amount OR NEW.to_amount IS NOT OLD.to_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted exchange');
END;
-- +goose StatementEnd

-- Индексы и триггеры invent_journal.
CREATE INDEX invent_journal_analytic_set_id_idx ON invent_journal (analytic_set_id);
CREATE INDEX invent_journal_counterparty_id_idx ON invent_journal (counterparty_id);
CREATE INDEX invent_journal_currency_id_idx ON invent_journal (currency_id);
CREATE INDEX invent_journal_date_time_idx ON invent_journal (date_time);
CREATE INDEX invent_journal_from_account_id_idx ON invent_journal (from_account_id);
CREATE INDEX invent_journal_from_currency_id_idx ON invent_journal (from_currency_id);
CREATE INDEX invent_journal_from_location_id_idx ON invent_journal (from_location_id);
CREATE INDEX invent_journal_invent_operation_id_idx ON invent_journal (invent_operation_id);
CREATE UNIQUE INDEX invent_journal_ledger_batch_id_uidx ON invent_journal (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX invent_journal_to_account_id_idx ON invent_journal (to_account_id);
CREATE INDEX invent_journal_to_currency_id_idx ON invent_journal (to_currency_id);
CREATE INDEX invent_journal_to_location_id_idx ON invent_journal (to_location_id);
-- +goose StatementBegin
CREATE TRIGGER invent_journal_account_insert BEFORE INSERT ON invent_journal
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_account_update BEFORE UPDATE OF from_account_id, to_account_id ON invent_journal
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_insert BEFORE INSERT ON invent_journal
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_batch_update BEFORE UPDATE OF ledger_batch_id ON invent_journal
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an inventory journal is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_delete BEFORE DELETE ON invent_journal
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_sign_insert BEFORE INSERT ON invent_journal
WHEN EXISTS (SELECT 1 FROM invent_operation o WHERE o.id = NEW.invent_operation_id
             AND ((o.sign_mode = 'positive' AND NEW.amount_sum < 0)
                  OR (o.sign_mode = 'negative' AND NEW.amount_sum > 0)))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory journal amount does not match the operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_sign_update BEFORE UPDATE OF invent_operation_id, amount_sum ON invent_journal
WHEN EXISTS (SELECT 1 FROM invent_operation o WHERE o.id = NEW.invent_operation_id
             AND ((o.sign_mode = 'positive' AND NEW.amount_sum < 0)
                  OR (o.sign_mode = 'negative' AND NEW.amount_sum > 0)))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory journal amount does not match the operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_currency_id IS NOT OLD.from_currency_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.currency_id IS NOT OLD.currency_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
END;
-- +goose StatementEnd

-- Индексы и триггеры purch_table.
CREATE INDEX purch_table_account_id_idx ON purch_table (account_id);
CREATE INDEX purch_table_analytic_set_id_idx ON purch_table (analytic_set_id);
CREATE INDEX purch_table_counterparty_id_idx ON purch_table (counterparty_id);
CREATE INDEX purch_table_currency_id_idx ON purch_table (currency_id);
CREATE INDEX purch_table_date_time_idx ON purch_table (date_time);
CREATE UNIQUE INDEX purch_table_ledger_batch_id_uidx ON purch_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX purch_table_location_id_idx ON purch_table (location_id);
-- +goose StatementBegin
CREATE TRIGGER purch_table_account_insert BEFORE INSERT ON purch_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_account_update BEFORE UPDATE OF account_id ON purch_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_insert BEFORE INSERT ON purch_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_batch_update BEFORE UPDATE OF ledger_batch_id ON purch_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a purchase is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_delete BEFORE DELETE ON purch_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.location_amount IS NOT OLD.location_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
END;
-- +goose StatementEnd

-- Индексы и триггеры sales_table.
CREATE INDEX sales_table_account_id_idx ON sales_table (account_id);
CREATE INDEX sales_table_analytic_set_id_idx ON sales_table (analytic_set_id);
CREATE INDEX sales_table_counterparty_id_idx ON sales_table (counterparty_id);
CREATE INDEX sales_table_currency_id_idx ON sales_table (currency_id);
CREATE INDEX sales_table_date_time_idx ON sales_table (date_time);
CREATE UNIQUE INDEX sales_table_ledger_batch_id_uidx ON sales_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX sales_table_location_id_idx ON sales_table (location_id);
-- +goose StatementBegin
CREATE TRIGGER sales_table_account_insert BEFORE INSERT ON sales_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_account_update BEFORE UPDATE OF account_id ON sales_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_insert BEFORE INSERT ON sales_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_batch_update BEFORE UPDATE OF ledger_batch_id ON sales_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a sale is set and cleared only by posting');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_delete BEFORE DELETE ON sales_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted sale');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.location_amount IS NOT OLD.location_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
END;
-- +goose StatementEnd

-- Индексы и триггеры contract_table.
CREATE INDEX contract_table_analytic_set_id_idx ON contract_table (analytic_set_id);
CREATE INDEX contract_table_counterparty_id_idx ON contract_table (counterparty_id);
CREATE INDEX contract_table_currency_id_idx ON contract_table (currency_id);
CREATE INDEX contract_table_kind_id_idx ON contract_table (kind_id);
CREATE INDEX contract_table_state_id_idx ON contract_table (state_id);

-- Индексы и триггеры contract_trans.
CREATE INDEX contract_trans_account_id_idx ON contract_trans (account_id);
CREATE INDEX contract_trans_analytic_set_id_idx ON contract_trans (analytic_set_id);
CREATE INDEX contract_trans_counterparty_id_idx ON contract_trans (counterparty_id);
CREATE INDEX contract_trans_currency_id_idx ON contract_trans (currency_id);
-- +goose StatementBegin
CREATE TRIGGER contract_trans_account_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_account_update BEFORE UPDATE OF account_id ON contract_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_lines_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND operation_id IN ('open', 'close', 'amend'))
BEGIN
    SELECT RAISE(ABORT, 'an opening, a closing or an amendment has no lines');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted contract operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_delete BEFORE DELETE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted contract operation');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_update BEFORE UPDATE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.amount IS NOT OLD.amount
      OR NEW.line_no IS NOT OLD.line_no)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract operation');
END;
-- +goose StatementEnd

-- Индексы и триггеры contract_salary_account.
CREATE INDEX contract_salary_account_account_id_idx ON contract_salary_account (account_id);
CREATE INDEX contract_salary_account_analytic_set_id_idx ON contract_salary_account (analytic_set_id);
CREATE INDEX contract_salary_account_counterparty_id_idx ON contract_salary_account (counterparty_id);
CREATE INDEX contract_salary_account_currency_id_idx ON contract_salary_account (currency_id);
-- +goose StatementBegin
CREATE TRIGGER contract_salary_account_account_insert BEFORE INSERT ON contract_salary_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a salary account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER contract_salary_account_account_update BEFORE UPDATE OF account_id ON contract_salary_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a salary account');
END;
-- +goose StatementEnd

-- Индексы и триггеры account_movement_trans.
CREATE INDEX account_movement_trans_account_id_idx ON account_movement_trans (account_id, currency_id);
CREATE INDEX account_movement_trans_analytic_set_id_idx ON account_movement_trans (analytic_set_id);
CREATE INDEX account_movement_trans_batch_id_idx ON account_movement_trans (batch_id, currency_id);
CREATE INDEX account_movement_trans_counterparty_id_idx ON account_movement_trans (counterparty_id);
CREATE INDEX account_movement_trans_currency_id_idx ON account_movement_trans (currency_id);
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_account_insert BEFORE INSERT ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_account_update BEFORE UPDATE OF account_id ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_same_insert BEFORE INSERT ON account_movement_trans
WHEN NEW.account_id = (SELECT account_id FROM account_movement_table WHERE id = NEW.batch_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_same_update BEFORE UPDATE OF account_id, batch_id ON account_movement_trans
WHEN NEW.account_id = (SELECT account_id FROM account_movement_table WHERE id = NEW.batch_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_insert BEFORE INSERT ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = NEW.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_delete BEFORE DELETE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = OLD.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted account movement');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_update BEFORE UPDATE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id IN (OLD.batch_id, NEW.batch_id) AND ledger_batch_id IS NOT NULL)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.line_no IS NOT OLD.line_no
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount IS NOT OLD.amount
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted account movement');
END;
-- +goose StatementEnd

-- Внешние ключи после пересборки: любое нарушение прерывает миграцию (транзакция не фиксируется).
DROP TABLE IF EXISTS temp.foreign_key_guard;
CREATE TEMP TABLE foreign_key_guard (violations INTEGER NOT NULL CHECK (violations = 0));
INSERT INTO foreign_key_guard (violations) SELECT count(*) FROM pragma_foreign_key_check;
DROP TABLE temp.foreign_key_guard;

COMMIT;
PRAGMA legacy_alter_table = OFF;
PRAGMA foreign_keys = ON;
