-- +goose Up
-- Документ «Движение по счету» (account_movement_table, account_movement_trans): движения по одному счету (шапка) с
-- корреспондирующими счетами строк, разноска в главную книгу автоматической операцией ledger_batch типа
-- 'account_movement' тем же приемом, что у закупок (признак обхода ledger_auto_bypass из 00018). Строку
-- ledger_operation ('account_movement') добавляет код при создании и открытии БД: название зависит от языка БД.
-- Все счета документа - в валюте счета шапки (составные внешние ключи). Правила содержания (что обязательно при
-- разноске, контрагенты) проверяет код; БД держит целостность. Счета документа не виртуальные и не торговые, счет
-- строки не равен счету шапки (триггеры ниже). Еще - примечание проводки главной книги (ledger_trans.note).
-- Существующие таблицы не перестраиваются: только ADD COLUMN и пересоздание триггера.

-- Примечание проводки; у существующих проводок - пустое.
ALTER TABLE ledger_trans ADD COLUMN note TEXT NOT NULL DEFAULT '';

-- Шапка документа: счет движения и его валюта (= валюта документа), связанные составным внешним ключом.
-- ledger_batch_id - операция главной книги, созданная разноской; NULL - документ не разнесен.
CREATE TABLE account_movement_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    account_id      INTEGER NOT NULL,
    currency_id     TEXT    NOT NULL,
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Цель составного внешнего ключа строк (account_movement_trans.batch_id, currency_id).
    UNIQUE (id, currency_id)
) STRICT;

CREATE INDEX account_movement_table_date_time_idx ON account_movement_table (date_time);
CREATE INDEX account_movement_table_account_id_idx ON account_movement_table (account_id, currency_id);
CREATE INDEX account_movement_table_currency_id_idx ON account_movement_table (currency_id);
-- Операция главной книги принадлежит не более чем одному документу.
CREATE UNIQUE INDEX account_movement_table_ledger_batch_id_uidx ON account_movement_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;

-- Строка документа: корр. счет (NULL - не задан, черновик) в валюте документа: (batch_id, currency_id) ссылается на
-- шапку, (account_id, currency_id) - на счет. amount - со знаком относительно счета шапки: приход (дебет счета шапки)
-- положителен, расход отрицателен. line_no - порядок строк (с 1).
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
    note            TEXT    NOT NULL DEFAULT '',
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES account_movement_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX account_movement_trans_batch_id_idx ON account_movement_trans (batch_id, currency_id);
CREATE INDEX account_movement_trans_account_id_idx ON account_movement_trans (account_id, currency_id);
CREATE INDEX account_movement_trans_currency_id_idx ON account_movement_trans (currency_id);
CREATE INDEX account_movement_trans_counterparty_id_idx ON account_movement_trans (counterparty_id);

-- Счета документа не виртуальные и не торговые.
-- +goose StatementBegin
CREATE TRIGGER account_movement_table_account_insert BEFORE INSERT ON account_movement_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_account_update BEFORE UPDATE OF account_id ON account_movement_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd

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

-- Счет строки не равен счету шапки.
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
CREATE TRIGGER account_movement_table_same_update BEFORE UPDATE OF account_id ON account_movement_table
WHEN EXISTS (SELECT 1 FROM account_movement_trans WHERE batch_id = NEW.id AND account_id = NEW.account_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd

-- Вид и признак виртуального счета, указанного в журнале, документах, договорах, справочнике зарплаты, у контрагента
-- или у группы, не меняются: такой счет не бывает виртуальным и торговым (триггер 00023 дополняется счетами
-- документа «Движение по счету»).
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
      OR EXISTS (SELECT 1 FROM sales_line WHERE ledger_account_id = OLD.id OR stock_account_id = OLD.id)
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
      OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in a journal, a document, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd

-- Разнесенный документ (ledger_batch_id не NULL) не меняется и не удаляется, его строки не добавляются, не
-- меняются и не удаляются. Проставить и снять ledger_batch_id можно только при разноске и ее отмене (признак обхода
-- ledger_auto_bypass), и только отдельно от других полей.
-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_insert BEFORE INSERT ON account_movement_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_update BEFORE UPDATE ON account_movement_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.account_id IS NOT OLD.account_id OR NEW.currency_id IS NOT OLD.currency_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_batch_update BEFORE UPDATE OF ledger_batch_id ON account_movement_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an account movement is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_delete BEFORE DELETE ON account_movement_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted account movement');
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
CREATE TRIGGER account_movement_trans_posted_update BEFORE UPDATE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id IN (OLD.batch_id, NEW.batch_id) AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_delete BEFORE DELETE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = OLD.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted account movement');
END;
-- +goose StatementEnd

-- +goose Down
-- Триггеры и индексы таблиц удаляются вместе с таблицами; строки ledger_operation и проводки операций
-- 'account_movement' остаются (тип - строка справочника, его добавляет код).
DROP TABLE account_movement_trans;
DROP TABLE account_movement_table;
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
      OR EXISTS (SELECT 1 FROM sales_line WHERE ledger_account_id = OLD.id OR stock_account_id = OLD.id)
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
                                                     OR new_payment_account_id = OLD.id OR old_payment_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal, a purchase, a sale, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd

ALTER TABLE ledger_trans DROP COLUMN note;
