-- +goose Up
-- Обмен валюты: бизнес-операция "обменять сумму в одной валюте на сумму в другой", которую разносят
-- (проводят) в главную книгу автоматической операцией ledger_batch типа 'currency_exchange'.

-- Признак автоматической операции: ее проводки создает и снимает только код приложения (разноска и отмена
-- разноски бизнес-операции), обычное редактирование, снятие проведения и удаление запрещены (триггеры ниже).
-- 'general' - 0, остальные типы добавляет код при создании и открытии БД (is_auto задается там же).
ALTER TABLE ledger_operation ADD COLUMN is_auto INTEGER NOT NULL DEFAULT 0
    CHECK (is_auto IN (0, 1));

-- Обмен валюты. Суммы - в минимальных единицах валюты своего счета (currency.denom). ledger_batch_id -
-- операция главной книги, созданная разноской; NULL - обмен не разнесен. Счета - обычные: не виртуальные
-- и не торговые, в разных валютах (триггеры ниже; валюта счета берется из ledger_accounts).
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
        CHECK (to_amount > 0),
    CHECK (from_account_id <> to_account_id)
) STRICT;

CREATE INDEX exchange_table_date_time_idx ON exchange_table (date_time);
CREATE INDEX exchange_table_counterparty_id_idx ON exchange_table (counterparty_id);
CREATE INDEX exchange_table_from_account_id_idx ON exchange_table (from_account_id);
CREATE INDEX exchange_table_to_account_id_idx ON exchange_table (to_account_id);
-- Операция главной книги принадлежит не более чем одному обмену.
CREATE UNIQUE INDEX exchange_table_ledger_batch_id_uidx ON exchange_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;

-- Обход защиты автоматических операций. Строка (id = 1) есть только внутри транзакции разноски и отмены
-- разноски: код вставляет ее в начале и удаляет в конце, триггеры ниже при ее наличии пропускают правки.
-- Таблица обычная (триггеры основной схемы не видят временных таблиц), строка не переживает фиксацию:
-- guard указывает на несуществующую строку через отложенный внешний ключ, и COMMIT с оставшейся строкой
-- отклоняется. Откат транзакции убирает строку сам.
CREATE TABLE ledger_auto_bypass (
    id    INTEGER NOT NULL PRIMARY KEY
        CHECK (id = 1),
    guard INTEGER NOT NULL DEFAULT 0
        REFERENCES ledger_auto_bypass (id) ON UPDATE RESTRICT ON DELETE RESTRICT
        DEFERRABLE INITIALLY DEFERRED
) STRICT;

-- Счета обмена не виртуальные и не торговые.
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

-- Валюты счетов обмена различны.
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

-- Разнесенный обмен (ledger_batch_id не NULL) не меняется и не удаляется. Проставить и снять
-- ledger_batch_id можно только при разноске и ее отмене (признак обхода), и только вместе ни с какими
-- другими изменениями.
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_insert BEFORE INSERT ON exchange_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_update BEFORE UPDATE ON exchange_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.note IS NOT OLD.note OR NEW.from_account_id IS NOT OLD.from_account_id
      OR NEW.from_amount IS NOT OLD.from_amount OR NEW.to_account_id IS NOT OLD.to_account_id
      OR NEW.to_amount IS NOT OLD.to_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted exchange');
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

-- Валюта и вид счета с обменами не меняются: составного внешнего ключа, как у проводок, у обмена нет
-- (валюты в нем не хранятся), поэтому защищают триггеры.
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

-- Автоматическая операция (ledger_operation.is_auto = 1): создается, меняется, теряет проведение и удаляется
-- только при наличии признака обхода (разноска и отмена разноски обмена). Проведение (0 -> 1) допустимо всегда.
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_auto_insert BEFORE INSERT ON ledger_batch
WHEN (SELECT is_auto FROM ledger_operation WHERE id = NEW.ledger_operation_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot create a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_auto_update BEFORE UPDATE ON ledger_batch
WHEN NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
 AND (((SELECT is_auto FROM ledger_operation WHERE id = OLD.ledger_operation_id) = 1
       AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.notes IS NOT OLD.notes
            OR NEW.ledger_operation_id IS NOT OLD.ledger_operation_id OR NEW.posted IS NOT OLD.posted
            AND NOT (OLD.posted = 0 AND NEW.posted = 1)))
      OR ((SELECT is_auto FROM ledger_operation WHERE id = NEW.ledger_operation_id) = 1
          AND NEW.ledger_operation_id IS NOT OLD.ledger_operation_id))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_auto_delete BEFORE DELETE ON ledger_batch
WHEN (SELECT is_auto FROM ledger_operation WHERE id = OLD.ledger_operation_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a batch of an automatic operation');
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

-- +goose Down
DROP TRIGGER ledger_trans_auto_delete;
DROP TRIGGER ledger_trans_auto_update;
DROP TRIGGER ledger_trans_auto_insert;
DROP TRIGGER ledger_batch_auto_delete;
DROP TRIGGER ledger_batch_auto_update;
DROP TRIGGER ledger_batch_auto_insert;
DROP TRIGGER exchange_table_account_kind_update;
DROP TRIGGER exchange_table_account_currency_update;
DROP TRIGGER exchange_table_posted_delete;
DROP TRIGGER exchange_table_batch_update;
DROP TRIGGER exchange_table_posted_update;
DROP TRIGGER exchange_table_posted_insert;
DROP TRIGGER exchange_table_currencies_update;
DROP TRIGGER exchange_table_currencies_insert;
DROP TRIGGER exchange_table_accounts_update;
DROP TRIGGER exchange_table_accounts_insert;
DROP TABLE ledger_auto_bypass;
DROP TABLE exchange_table;
ALTER TABLE ledger_operation DROP COLUMN is_auto;
