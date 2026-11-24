-- +goose Up
-- Складской журнал: бизнес-операции с номенклатурой (пока "Поступление"), которые разносят (проводят) в главную
-- книгу автоматической операцией ledger_batch типа 'invent_income' тем же приемом, что обмен валюты
-- (признак обхода ledger_auto_bypass из 00018). Строки ledger_operation ('invent_income') и invent_operation
-- ('income') добавляет код при создании и открытии БД: названия зависят от языка БД.

-- Типы складских операций; структура как у ledger_operation. Порядок показа - sort_order с шагом 100.
CREATE TABLE invent_operation (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0,
    -- Знак количества и суммы строк (qty, amount) и суммы шапки (amount_sum) и его инверсия при записи и чтении:
    -- 'positive' - значения вводятся и хранятся неотрицательными как есть (поступление, перемещение);
    -- 'negative' - код вводит и показывает неотрицательные величины, а в БД они хранятся неположительными, то есть
    -- с инверсией знака при записи и чтении (списание); 'signed' - значения вводятся и хранятся со своим знаком, без
    -- инверсии (корректировка). Допустимые знаки проверяют триггеры ниже. Значение задает код при создании строки.
    sign_mode  TEXT    NOT NULL
        CHECK (sign_mode IN ('positive', 'negative', 'signed'))
) STRICT;

-- Складской журнал (заголовок). Суммы - в минимальных единицах валюты. Поля from_* и to_* зависят от типа операции
-- (какие используются и что означают, проверяет код; БД держит только целостность): у поступления to_location - склад
-- поступления, from_account - парный (балансирующий) счет, to_account - "N/O" счет остатка; у списания
-- from_location - склад, from_account - "N/O" счет остатка, to_account - парный счет; у перемещения from_location и
-- from_account - источник, to_location и to_account - получатель (amount_sum - в валюте получателя), counterparty_id и
-- счета строк пусты; неиспользуемые поля - NULL.
-- "N/O": пусто - игнорируется, значение - действующий счет всех строк при разноске (счет самой строки не меняется).
-- Счет и валюта каждой пары связаны составным внешним ключом (account, currency) как у ledger_trans: на черновике
-- счет может быть пуст. ledger_batch_id - операция главной книги, созданная разноской; NULL - журнал не разнесен.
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
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((from_account_id IS NULL) = (from_currency_id IS NULL)),
    CHECK ((to_account_id IS NULL) = (to_currency_id IS NULL)),
    FOREIGN KEY (from_account_id, from_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (to_account_id, to_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX invent_journal_date_time_idx ON invent_journal (date_time);
CREATE INDEX invent_journal_invent_operation_id_idx ON invent_journal (invent_operation_id);
CREATE INDEX invent_journal_counterparty_id_idx ON invent_journal (counterparty_id);
CREATE INDEX invent_journal_from_location_id_idx ON invent_journal (from_location_id);
CREATE INDEX invent_journal_to_location_id_idx ON invent_journal (to_location_id);
CREATE INDEX invent_journal_from_account_id_idx ON invent_journal (from_account_id);
CREATE INDEX invent_journal_to_account_id_idx ON invent_journal (to_account_id);
CREATE INDEX invent_journal_from_currency_id_idx ON invent_journal (from_currency_id);
CREATE INDEX invent_journal_to_currency_id_idx ON invent_journal (to_currency_id);
-- Операция главной книги принадлежит не более чем одному журналу.
CREATE UNIQUE INDEX invent_journal_ledger_batch_id_uidx ON invent_journal (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;

-- Строка журнала. Количество - в минимальных единицах единицы измерения номенклатуры (unit.denom), сумма - в
-- валюте счета строки; знак - по sign_mode типа операции журнала (триггеры ниже), количество и сумма строки не
-- бывают разных знаков. Счет строки может быть пуст (черновик); он связан с валютой составным внешним ключом.
CREATE TABLE invent_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    invent_journal_id INTEGER NOT NULL
        REFERENCES invent_journal (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Счет учета: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    ledger_account_id INTEGER NULL,
    currency_id       TEXT    NULL,
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    CHECK (NOT ((qty > 0 AND amount < 0) OR (qty < 0 AND amount > 0))),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX invent_trans_invent_journal_id_idx ON invent_trans (invent_journal_id);
CREATE INDEX invent_trans_item_id_idx ON invent_trans (item_id);
CREATE INDEX invent_trans_ledger_account_id_idx ON invent_trans (ledger_account_id);
CREATE INDEX invent_trans_currency_id_idx ON invent_trans (currency_id);

-- Счет источника поступлений контрагента и счет учета по умолчанию группы номенклатуры. Значение NULL - не
-- задано (действует значение ближайшего предка, вычисляется кодом). Счет - не виртуальный и не торговый.
ALTER TABLE counterparty ADD COLUMN income_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
ALTER TABLE item_group ADD COLUMN default_ledger_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;

CREATE INDEX counterparty_income_account_id_idx ON counterparty (income_account_id);
CREATE INDEX item_group_default_ledger_account_id_idx ON item_group (default_ledger_account_id);

-- Счета журнала и значений по умолчанию не виртуальные и не торговые.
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
CREATE TRIGGER invent_trans_account_insert BEFORE INSERT ON invent_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_account_update BEFORE UPDATE OF ledger_account_id ON invent_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd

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
CREATE TRIGGER item_group_default_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.default_ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a default account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_default_account_update BEFORE UPDATE OF default_ledger_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.default_ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a default account');
END;
-- +goose StatementEnd

-- Вид и признак виртуального счета, указанного в журнале, у контрагента или у группы, не меняются: такой счет
-- не бывает виртуальным и торговым.
-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal or as a default virtual or trading');
END;
-- +goose StatementEnd

-- Услуга не хранится: в строке журнала только товар или материал.
-- +goose StatementBegin
CREATE TRIGGER invent_trans_service_insert BEFORE INSERT ON invent_trans
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot use a service in an inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_service_update BEFORE UPDATE OF item_id ON invent_trans
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot use a service in an inventory journal');
END;
-- +goose StatementEnd

-- Номенклатуру из строки журнала нельзя сделать услугой.
-- +goose StatementBegin
CREATE TRIGGER item_type_service_invent_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM invent_trans WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item used in an inventory journal a service');
END;
-- +goose StatementEnd

-- Разнесенный журнал (ledger_batch_id не NULL) не меняется и не удаляется, его строки не добавляются, не
-- меняются и не удаляются. Проставить и снять ledger_batch_id, а также менять строки можно только при
-- разноске и ее отмене (признак обхода ledger_auto_bypass), и ledger_batch_id - только отдельно от других полей.
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_insert BEFORE INSERT ON invent_journal
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR NEW.from_account_id IS NOT OLD.from_account_id OR NEW.from_currency_id IS NOT OLD.from_currency_id
      OR NEW.to_account_id IS NOT OLD.to_account_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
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
CREATE TRIGGER invent_trans_posted_insert BEFORE INSERT ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal WHERE id = NEW.invent_journal_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_posted_update BEFORE UPDATE ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal WHERE id IN (OLD.invent_journal_id, NEW.invent_journal_id)
             AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_posted_delete BEFORE DELETE ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal WHERE id = OLD.invent_journal_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted inventory journal');
END;
-- +goose StatementEnd

-- Знак значений по sign_mode типа операции журнала: 'positive' - количество, сумма строки и сумма шапки
-- неотрицательны, 'negative' - неположительны, 'signed' - любые. Сумму шапки проверяют вставка журнала и смена
-- типа или суммы; строки журнала при смене типа не проверяются (их заменяет код).
-- +goose StatementBegin
CREATE TRIGGER invent_trans_sign_insert BEFORE INSERT ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal j JOIN invent_operation o ON o.id = j.invent_operation_id
             WHERE j.id = NEW.invent_journal_id
               AND ((o.sign_mode = 'positive' AND (NEW.qty < 0 OR NEW.amount < 0))
                    OR (o.sign_mode = 'negative' AND (NEW.qty > 0 OR NEW.amount > 0))))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory line does not match the operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_sign_update BEFORE UPDATE OF qty, amount, invent_journal_id ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal j JOIN invent_operation o ON o.id = j.invent_operation_id
             WHERE j.id = NEW.invent_journal_id
               AND ((o.sign_mode = 'positive' AND (NEW.qty < 0 OR NEW.amount < 0))
                    OR (o.sign_mode = 'negative' AND (NEW.qty > 0 OR NEW.amount > 0))))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory line does not match the operation');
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

-- +goose Down
DROP TRIGGER invent_journal_sign_update;
DROP TRIGGER invent_journal_sign_insert;
DROP TRIGGER invent_trans_sign_update;
DROP TRIGGER invent_trans_sign_insert;
DROP TRIGGER invent_trans_posted_delete;
DROP TRIGGER invent_trans_posted_update;
DROP TRIGGER invent_trans_posted_insert;
DROP TRIGGER invent_journal_posted_delete;
DROP TRIGGER invent_journal_batch_update;
DROP TRIGGER invent_journal_posted_update;
DROP TRIGGER invent_journal_posted_insert;
DROP TRIGGER item_type_service_invent_update;
DROP TRIGGER invent_trans_service_update;
DROP TRIGGER invent_trans_service_insert;
DROP TRIGGER invent_account_kind_update;
DROP TRIGGER item_group_default_account_update;
DROP TRIGGER item_group_default_account_insert;
DROP TRIGGER counterparty_income_account_update;
DROP TRIGGER counterparty_income_account_insert;
DROP TRIGGER invent_trans_account_update;
DROP TRIGGER invent_trans_account_insert;
DROP TRIGGER invent_journal_account_update;
DROP TRIGGER invent_journal_account_insert;
DROP INDEX item_group_default_ledger_account_id_idx;
DROP INDEX counterparty_income_account_id_idx;
ALTER TABLE item_group DROP COLUMN default_ledger_account_id;
ALTER TABLE counterparty DROP COLUMN income_account_id;
DROP TABLE invent_trans;
DROP TABLE invent_journal;
DROP TABLE invent_operation;
