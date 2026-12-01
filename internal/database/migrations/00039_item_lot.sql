-- +goose Up
-- Партионный учет FIFO: партии номенклатуры (item_lot), ссылка проводки на партию (ledger_trans.item_lot_id), остатки по
-- партиям (item_stocks.item_lot_id) и способ оценки группы номенклатуры (item_group.cost_method_id). Данные сохраняются:
-- существующие проводки получают item_lot_id NULL, остатки - item_lot_id 0 (средняя), группы - cost_method_id NULL (средняя).
--
-- ledger_trans и item_stocks пересоздаются (составной внешний ключ и новый первичный ключ ALTER TABLE не добавляет):
-- новая таблица, копирование, удаление старой, переименование. На время переименования включается
-- legacy_alter_table: иначе SQLite проверяет триггеры других таблиц, ссылающиеся на удаленную таблицу, и отказывает.

-- Способы оценки номенклатуры (перечисление 'average', 'fifo'): строки с названиями на языке БД добавляет код при
-- создании и открытии БД.
CREATE TABLE cost_method (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE UNIQUE INDEX cost_method_sort_order_uidx ON cost_method (sort_order);

-- Способ оценки номенклатуры группы: NULL - наследуется от ближайшего предка, без значения действует 'average'.
-- Действующее значение вычисляет код.
ALTER TABLE item_group ADD COLUMN cost_method_id TEXT NULL
    REFERENCES cost_method (id) ON UPDATE RESTRICT ON DELETE RESTRICT;

CREATE INDEX item_group_cost_method_id_idx ON item_group (cost_method_id);

-- Партия FIFO-номенклатуры. Создается до проведения: документ создает партии вместе со своими строками, у ручной
-- операции партию создает пользователь явным действием (ничего в строках не меняя); удаляется вместе с операцией-
-- источником или явно, пока на нее никто не ссылается; не меняется (триггер ниже). Склад и дата партии не хранятся:
-- дата партии - дата операции-источника (ledger_batch.date_time), остаток партии на складе - строка item_stocks.
CREATE TABLE item_lot (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    item_id         INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Операция главной книги, создавшая партию.
    ledger_batch_id INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    -- Цель составного внешнего ключа ledger_trans (item_lot_id, item_id).
    UNIQUE (id, item_id)
) STRICT;

-- Очередь FIFO номенклатуры - (дата операции-источника, id партии): дату берет JOIN с ledger_batch.
CREATE INDEX item_lot_item_id_idx ON item_lot (item_id);
CREATE INDEX item_lot_ledger_batch_id_idx ON item_lot (ledger_batch_id);

-- +goose StatementBegin
CREATE TRIGGER item_lot_no_update BEFORE UPDATE ON item_lot
BEGIN
    SELECT RAISE(ABORT, 'cannot update an item lot');
END;
-- +goose StatementEnd

-- Проводки: столбец item_lot_id и составной внешний ключ на партию той же номенклатуры. ON DELETE NO ACTION (а не
-- RESTRICT) проверяется в конце оператора: удаление операции-источника каскадом удаляет и ее строки, и партию, а
-- ссылки на партию из других операций дают отказ.
CREATE TABLE ledger_trans_new (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Набор аналитик проводки; NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта проводки; NULL только у строки без счета.
    currency_id       TEXT    NULL,
    -- Склад, номенклатура и количество строки: количество со знаком суммы (приход положителен, расход
    -- отрицателен); 0 - без движения количества (переоценка).
    location_id       INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    item_id           INTEGER NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL DEFAULT 0,
    -- Примечание проводки.
    note              TEXT    NOT NULL DEFAULT '',
    -- Партия строки FIFO-номенклатуры со складом; NULL - средняя или строка без номенклатуры.
    item_lot_id            INTEGER NULL,
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    -- Составной внешний ключ с NULL в item_id не проверяется: партия без номенклатуры запрещена явно.
    CHECK (item_lot_id IS NULL OR item_id IS NOT NULL),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (item_lot_id, item_id) REFERENCES item_lot (id, item_id)
        ON UPDATE RESTRICT ON DELETE NO ACTION
) STRICT;

-- Счетчик AUTOINCREMENT переносится: id удаленных проводок не выдаются повторно.
INSERT INTO sqlite_sequence (name, seq)
SELECT 'ledger_trans_new', seq FROM sqlite_sequence WHERE name = 'ledger_trans';

INSERT INTO ledger_trans_new (id, ledger_batch_id, ledger_account_id, amount, analytic_set_id, currency_id,
                              location_id, item_id, qty, note)
SELECT id, ledger_batch_id, ledger_account_id, amount, analytic_set_id, currency_id, location_id, item_id, qty, note
  FROM ledger_trans;

PRAGMA legacy_alter_table = ON;
DROP TABLE ledger_trans;
ALTER TABLE ledger_trans_new RENAME TO ledger_trans;
PRAGMA legacy_alter_table = OFF;

CREATE INDEX ledger_trans_analytic_set_id_idx ON ledger_trans (analytic_set_id);
CREATE INDEX ledger_trans_currency_id_idx ON ledger_trans (currency_id);
CREATE INDEX ledger_trans_item_id_idx ON ledger_trans (item_id);
CREATE INDEX ledger_trans_ledger_account_id_idx ON ledger_trans (ledger_account_id, currency_id);
CREATE INDEX ledger_trans_ledger_batch_id_idx ON ledger_trans (ledger_batch_id);
CREATE INDEX ledger_trans_location_id_idx ON ledger_trans (location_id);
CREATE INDEX ledger_trans_item_lot_id_idx ON ledger_trans (item_lot_id);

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

-- Строка проведенной операции защищена целиком, включая item_lot_id.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
      OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.ledger_batch_id IS NOT OLD.ledger_batch_id OR NEW.amount IS NOT OLD.amount
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.location_id IS NOT OLD.location_id OR NEW.item_id IS NOT OLD.item_id OR NEW.qty IS NOT OLD.qty
      OR NEW.note IS NOT OLD.note OR NEW.item_lot_id IS NOT OLD.item_lot_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- Остатки по партиям: item_lot_id 0 - строка средней (одна на номенклатуру и склад), иначе id партии FIFO (внешнего
-- ключа нет: 0 - не партия, целостность ведет код разноски).
CREATE TABLE item_stocks_new (
    item_id     INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    location_id INTEGER NOT NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    item_lot_id      INTEGER NOT NULL DEFAULT 0,
    -- Количество и стоимость в валюте счета склада.
    qty         INTEGER NOT NULL
        CHECK (qty >= 0),
    amount      INTEGER NOT NULL
        CHECK (amount >= 0),
    PRIMARY KEY (item_id, location_id, item_lot_id),
    CHECK (NOT (qty = 0 AND amount > 0))
) STRICT;

INSERT INTO item_stocks_new (item_id, location_id, item_lot_id, qty, amount)
SELECT item_id, location_id, 0, qty, amount FROM item_stocks;

PRAGMA legacy_alter_table = ON;
DROP TABLE item_stocks;
ALTER TABLE item_stocks_new RENAME TO item_stocks;
PRAGMA legacy_alter_table = OFF;

CREATE INDEX item_stocks_location_id_idx ON item_stocks (location_id);

-- +goose StatementBegin
CREATE TRIGGER item_stocks_service_insert BEFORE INSERT ON item_stocks
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock of a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_stocks_service_update BEFORE UPDATE OF item_id ON item_stocks
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock of a service');
END;
-- +goose StatementEnd

-- +goose Down
-- Остатки партий сворачиваются в строку средней по (номенклатура, склад), ссылки на партии и партии удаляются.
CREATE TABLE item_stocks_old (
    item_id     INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    location_id INTEGER NOT NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Количество и стоимость в валюте счета склада.
    qty         INTEGER NOT NULL
        CHECK (qty >= 0),
    amount      INTEGER NOT NULL
        CHECK (amount >= 0),
    PRIMARY KEY (item_id, location_id),
    CHECK (NOT (qty = 0 AND amount > 0))
) STRICT;

INSERT INTO item_stocks_old (item_id, location_id, qty, amount)
SELECT item_id, location_id, sum(qty), sum(amount) FROM item_stocks GROUP BY item_id, location_id;

PRAGMA legacy_alter_table = ON;
DROP TABLE item_stocks;
ALTER TABLE item_stocks_old RENAME TO item_stocks;
PRAGMA legacy_alter_table = OFF;

CREATE INDEX item_stocks_location_id_idx ON item_stocks (location_id);

-- +goose StatementBegin
CREATE TRIGGER item_stocks_service_insert BEFORE INSERT ON item_stocks
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock of a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_stocks_service_update BEFORE UPDATE OF item_id ON item_stocks
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock of a service');
END;
-- +goose StatementEnd

CREATE TABLE ledger_trans_old (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Набор аналитик проводки; NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта проводки; NULL только у строки без счета.
    currency_id       TEXT    NULL,
    -- Склад, номенклатура и количество строки: количество со знаком суммы (приход положителен, расход
    -- отрицателен); 0 - без движения количества (переоценка).
    location_id       INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    item_id           INTEGER NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL DEFAULT 0,
    -- Примечание проводки.
    note              TEXT    NOT NULL DEFAULT '',
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

INSERT INTO sqlite_sequence (name, seq)
SELECT 'ledger_trans_old', seq FROM sqlite_sequence WHERE name = 'ledger_trans';

INSERT INTO ledger_trans_old (id, ledger_batch_id, ledger_account_id, amount, analytic_set_id, currency_id,
                              location_id, item_id, qty, note)
SELECT id, ledger_batch_id, ledger_account_id, amount, analytic_set_id, currency_id, location_id, item_id, qty, note
  FROM ledger_trans;

PRAGMA legacy_alter_table = ON;
DROP TABLE ledger_trans;
ALTER TABLE ledger_trans_old RENAME TO ledger_trans;
PRAGMA legacy_alter_table = OFF;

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

DROP TABLE item_lot;
DROP INDEX item_group_cost_method_id_idx;
ALTER TABLE item_group DROP COLUMN cost_method_id;
DROP TABLE cost_method;
