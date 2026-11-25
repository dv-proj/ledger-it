-- +goose Up
-- Документы закупок (purch_table, purch_line) и продаж (sales_table, sales_line) по образцу складского журнала
-- (00020): заголовок и строки, разноска в главную книгу автоматической операцией ledger_batch типа 'purch' или
-- 'sales' тем же приемом, что у складского журнала (признак обхода ledger_auto_bypass из 00018). Строки
-- ledger_operation ('purch', 'sales') добавляет код при создании и открытии БД: названия зависят от языка БД.
-- Суммы - в минимальных единицах валюты, количества - в минимальных единицах единицы измерения номенклатуры;
-- нулевые значения допустимы, отрицательные - нет (знак "как введено"). Услуга допустима в строках обоих документов.
-- Правила содержания документа (что обязательно при разноске, валюты, суммы) проверяет код; БД держит только
-- целостность. Счета документов не виртуальные и не торговые (триггеры ниже).

-- Шапка закупки. Закупка: счет шапки - кредит (чем платим, кому должны). Счет строки - счет остатка у товара и
-- счет расходов у услуги.
-- Счет и валюта связаны составным внешним ключом (account, currency) как у ledger_trans: на черновике счет, контрагент и
-- склад могут быть пусты. amount_sum - сумма документа в валюте счета шапки. ledger_batch_id - операция главной книги,
-- созданная разноской; NULL - документ не разнесен.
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
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX purch_table_date_time_idx ON purch_table (date_time);
CREATE INDEX purch_table_counterparty_id_idx ON purch_table (counterparty_id);
CREATE INDEX purch_table_location_id_idx ON purch_table (location_id);
CREATE INDEX purch_table_account_id_idx ON purch_table (account_id);
CREATE INDEX purch_table_currency_id_idx ON purch_table (currency_id);
-- Операция главной книги принадлежит не более чем одному документу.
CREATE UNIQUE INDEX purch_table_ledger_batch_id_uidx ON purch_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;

-- Строка закупки: счет строки (остаток у товара, расходы у услуги) и его валюта связаны составным внешним
-- ключом; NULL - счет не выбран (черновик или наследуется от группы при сохранении). expensed - товар строки при
-- разноске сразу списывается в расход (счет расходов - действующий счет расходов группы); у услуги не бывает 1
-- (триггеры ниже).
CREATE TABLE purch_line (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    purch_table_id INTEGER NOT NULL
        REFERENCES purch_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL
        CHECK (qty >= 0),
    amount            INTEGER NOT NULL DEFAULT 0
        CHECK (amount >= 0),
    ledger_account_id INTEGER NULL,
    currency_id       TEXT    NULL,
    expensed          INTEGER NOT NULL DEFAULT 0
        CHECK (expensed IN (0, 1)),
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX purch_line_purch_table_id_idx ON purch_line (purch_table_id);
CREATE INDEX purch_line_item_id_idx ON purch_line (item_id);
CREATE INDEX purch_line_ledger_account_id_idx ON purch_line (ledger_account_id);
CREATE INDEX purch_line_currency_id_idx ON purch_line (currency_id);

-- Шапка продажи. Продажа: счет шапки - дебет (откуда получаем, кто должен). Счет строки - счет дохода (кредит).
-- Счет и валюта связаны составным внешним ключом (account, currency) как у ledger_trans: на черновике счет, контрагент и
-- склад могут быть пусты. amount_sum - сумма документа в валюте счета шапки. ledger_batch_id - операция главной книги,
-- созданная разноской; NULL - документ не разнесен.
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
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX sales_table_date_time_idx ON sales_table (date_time);
CREATE INDEX sales_table_counterparty_id_idx ON sales_table (counterparty_id);
CREATE INDEX sales_table_location_id_idx ON sales_table (location_id);
CREATE INDEX sales_table_account_id_idx ON sales_table (account_id);
CREATE INDEX sales_table_currency_id_idx ON sales_table (currency_id);
-- Операция главной книги принадлежит не более чем одному документу.
CREATE UNIQUE INDEX sales_table_ledger_batch_id_uidx ON sales_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;

-- Строка продажи: счет строки - счет дохода (кредит) и его валюта (составной внешний ключ); amount - выручка.
CREATE TABLE sales_line (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    sales_table_id INTEGER NOT NULL
        REFERENCES sales_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL
        CHECK (qty >= 0),
    amount            INTEGER NOT NULL DEFAULT 0
        CHECK (amount >= 0),
    -- Себестоимость товара (в валюте счета остатка) и счет остатка, с которого он списывается; у услуги - 0 и NULL.
    cost              INTEGER NOT NULL DEFAULT 0
        CHECK (cost >= 0),
    stock_account_id  INTEGER NULL,
    stock_currency_id TEXT    NULL,
    ledger_account_id INTEGER NULL,
    currency_id       TEXT    NULL,
    CHECK ((stock_account_id IS NULL) = (stock_currency_id IS NULL)),
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (stock_account_id, stock_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX sales_line_sales_table_id_idx ON sales_line (sales_table_id);
CREATE INDEX sales_line_item_id_idx ON sales_line (item_id);
CREATE INDEX sales_line_ledger_account_id_idx ON sales_line (ledger_account_id);
CREATE INDEX sales_line_currency_id_idx ON sales_line (currency_id);

CREATE INDEX sales_line_stock_account_id_idx ON sales_line (stock_account_id);
CREATE INDEX sales_line_stock_currency_id_idx ON sales_line (stock_currency_id);

-- Признак группы номенклатуры "сразу в расход" при закупке (0/1; NULL - наследуется от ближайшего предка, у корня без
-- значения действует 0), счет расходов группы, счет дохода группы и счет себестоимости продаж группы (NULL -
-- наследуется; не виртуальные и не торговые).
-- Действующие значения вычисляет код.
ALTER TABLE item_group ADD COLUMN expense_on_purchase INTEGER NULL
    CHECK (expense_on_purchase IN (0, 1));
ALTER TABLE item_group ADD COLUMN expense_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
ALTER TABLE item_group ADD COLUMN income_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
ALTER TABLE item_group ADD COLUMN cost_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;

CREATE INDEX item_group_expense_account_id_idx ON item_group (expense_account_id);
CREATE INDEX item_group_income_account_id_idx ON item_group (income_account_id);
CREATE INDEX item_group_cost_account_id_idx ON item_group (cost_account_id);

-- Счета документов, счет расходов, счет дохода и счет себестоимости группы не виртуальные и не торговые.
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
CREATE TRIGGER purch_line_account_insert BEFORE INSERT ON purch_line
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_account_update BEFORE UPDATE OF ledger_account_id ON purch_line
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd

-- Услугу в расход при закупке не списывают: у ее строки expensed = 0 (как нет остатка у услуги).
-- +goose StatementBegin
CREATE TRIGGER purch_line_expensed_insert BEFORE INSERT ON purch_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service on purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_expensed_update BEFORE UPDATE OF expensed, item_id ON purch_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service on purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_type_expensed_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM purch_line WHERE item_id = NEW.id AND expensed = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item expensed on purchase a service');
END;
-- +goose StatementEnd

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
CREATE TRIGGER sales_line_account_insert BEFORE INSERT ON sales_line
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_account_update BEFORE UPDATE OF ledger_account_id ON sales_line
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_stock_account_insert BEFORE INSERT ON sales_line
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.stock_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_stock_account_update BEFORE UPDATE OF stock_account_id ON sales_line
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.stock_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_expense_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.expense_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as an expense account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_expense_account_update BEFORE UPDATE OF expense_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.expense_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as an expense account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_income_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as an income account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_income_account_update BEFORE UPDATE OF income_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as an income account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_cost_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.cost_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a cost of sales account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_cost_account_update BEFORE UPDATE OF cost_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.cost_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a cost of sales account');
END;
-- +goose StatementEnd

-- Вид и признак виртуального счета, указанного в журнале, документах закупок и продаж, у контрагента или у группы,
-- не меняются: такой счет не бывает виртуальным и торговым (триггер 00021 дополняется счетами документов и группы).
DROP TRIGGER invent_account_kind_update;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id OR expense_account_id = OLD.id
                                          OR income_account_id = OLD.id OR cost_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_line WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_line WHERE ledger_account_id = OLD.id OR stock_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal, a purchase, a sale or as a default virtual or trading');
END;
-- +goose StatementEnd

-- Разнесенный документ (ledger_batch_id не NULL) не меняется и не удаляется, его строки не добавляются, не
-- меняются и не удаляются. Проставить и снять ledger_batch_id, а также менять строки можно только при
-- разноске и ее отмене (признак обхода ledger_auto_bypass), и ledger_batch_id - только отдельно от других полей.
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_insert BEFORE INSERT ON purch_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR NEW.account_id IS NOT OLD.account_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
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
CREATE TRIGGER purch_line_posted_insert BEFORE INSERT ON purch_line
WHEN EXISTS (SELECT 1 FROM purch_table WHERE id = NEW.purch_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_posted_update BEFORE UPDATE ON purch_line
WHEN EXISTS (SELECT 1 FROM purch_table WHERE id IN (OLD.purch_table_id, NEW.purch_table_id) AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_posted_delete BEFORE DELETE ON purch_line
WHEN EXISTS (SELECT 1 FROM purch_table WHERE id = OLD.purch_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted purchase');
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
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR NEW.account_id IS NOT OLD.account_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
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
CREATE TRIGGER sales_line_posted_insert BEFORE INSERT ON sales_line
WHEN EXISTS (SELECT 1 FROM sales_table WHERE id = NEW.sales_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_posted_update BEFORE UPDATE ON sales_line
WHEN EXISTS (SELECT 1 FROM sales_table WHERE id IN (OLD.sales_table_id, NEW.sales_table_id) AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_posted_delete BEFORE DELETE ON sales_line
WHEN EXISTS (SELECT 1 FROM sales_table WHERE id = OLD.sales_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted sale');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER sales_line_posted_delete;
DROP TRIGGER sales_line_posted_update;
DROP TRIGGER sales_line_posted_insert;
DROP TRIGGER sales_table_posted_delete;
DROP TRIGGER sales_table_batch_update;
DROP TRIGGER sales_table_posted_update;
DROP TRIGGER sales_table_posted_insert;
DROP TRIGGER purch_line_posted_delete;
DROP TRIGGER purch_line_posted_update;
DROP TRIGGER purch_line_posted_insert;
DROP TRIGGER purch_table_posted_delete;
DROP TRIGGER purch_table_batch_update;
DROP TRIGGER purch_table_posted_update;
DROP TRIGGER purch_table_posted_insert;
DROP TRIGGER invent_account_kind_update;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal or as a default virtual or trading');
END;
-- +goose StatementEnd

DROP TRIGGER item_type_expensed_update;
DROP TRIGGER purch_line_expensed_update;
DROP TRIGGER purch_line_expensed_insert;
DROP TRIGGER item_group_cost_account_update;
DROP TRIGGER item_group_cost_account_insert;
DROP TRIGGER item_group_income_account_update;
DROP TRIGGER item_group_income_account_insert;
DROP TRIGGER item_group_expense_account_update;
DROP TRIGGER item_group_expense_account_insert;
DROP TRIGGER sales_line_stock_account_update;
DROP TRIGGER sales_line_stock_account_insert;
DROP TRIGGER sales_line_account_update;
DROP TRIGGER sales_line_account_insert;
DROP TRIGGER sales_table_account_update;
DROP TRIGGER sales_table_account_insert;
DROP TRIGGER purch_line_account_update;
DROP TRIGGER purch_line_account_insert;
DROP TRIGGER purch_table_account_update;
DROP TRIGGER purch_table_account_insert;
DROP INDEX item_group_cost_account_id_idx;
DROP INDEX item_group_income_account_id_idx;
DROP INDEX item_group_expense_account_id_idx;
ALTER TABLE item_group DROP COLUMN cost_account_id;
ALTER TABLE item_group DROP COLUMN income_account_id;
ALTER TABLE item_group DROP COLUMN expense_account_id;
ALTER TABLE item_group DROP COLUMN expense_on_purchase;
DROP TABLE sales_line;
DROP TABLE sales_table;
DROP TABLE purch_line;
DROP TABLE purch_table;
