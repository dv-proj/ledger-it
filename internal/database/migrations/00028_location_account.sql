-- +goose Up
-- Остатки номенклатуры ведутся по складу (задание 031): ключ item_stocks - (номенклатура, склад), счет и валюта
-- остатка задаются счетом склада location.account_id (валюта - валюта счета; ее нельзя сменить, пока по счету есть
-- проводки). Счета строк документов не хранятся (вычисляются кодом), счет учета по умолчанию группы и счет "N/O"
-- складского журнала удалены. Счета расходов, дохода и себестоимости группы могут быть виртуальными (счет итога с
-- субсчетами валют). Остатки не переносятся (реальных остатков нет); счета строк черновиков теряются.

-- Триггеры, ссылающиеся на изменяемые таблицы и столбцы, снимаются и пересоздаются ниже.
DROP TRIGGER invent_account_kind_update;
DROP TRIGGER item_stocks_account_kind_update;
DROP TRIGGER item_type_service_update;
DROP TRIGGER item_type_service_invent_update;
DROP TRIGGER item_type_expensed_update;
DROP TRIGGER item_group_default_account_insert;
DROP TRIGGER item_group_default_account_update;
DROP TRIGGER item_group_expense_account_insert;
DROP TRIGGER item_group_expense_account_update;
DROP TRIGGER item_group_income_account_insert;
DROP TRIGGER item_group_income_account_update;
DROP TRIGGER item_group_cost_account_insert;
DROP TRIGGER item_group_cost_account_update;
DROP TRIGGER invent_journal_posted_update;
DROP TRIGGER purch_table_posted_update;
DROP TRIGGER sales_table_posted_update;

-- Счет склада: не виртуальный и не торговый; меняется, только пока у склада нет остатков.
ALTER TABLE location ADD COLUMN account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX location_account_id_idx ON location (account_id);

-- +goose StatementBegin
CREATE TRIGGER location_account_insert BEFORE INSERT ON location
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a location account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER location_account_update BEFORE UPDATE OF account_id ON location
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a location account');
END;
-- +goose StatementEnd

-- Обход - перенос ссылок при удалении счета (служебная строка ledger_auto_bypass): остатки уходят вместе со счетом.
-- +goose StatementBegin
CREATE TRIGGER location_account_locked BEFORE UPDATE OF account_id ON location
WHEN NEW.account_id IS NOT OLD.account_id AND EXISTS (SELECT 1 FROM item_stocks WHERE location_id = OLD.id)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the account of a location with stock');
END;
-- +goose StatementEnd

-- Остатки: ключ (номенклатура, склад).
DROP TABLE item_stocks;
CREATE TABLE item_stocks (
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

-- Группа номенклатуры: без счета учета по умолчанию; счета расходов, дохода и себестоимости - не торговые.
DROP INDEX item_group_default_ledger_account_id_idx;
ALTER TABLE item_group DROP COLUMN default_ledger_account_id;
-- +goose StatementBegin
CREATE TRIGGER item_group_expense_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.expense_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group expense account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_expense_account_update BEFORE UPDATE OF expense_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.expense_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group expense account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_income_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group income account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_income_account_update BEFORE UPDATE OF income_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group income account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_cost_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.cost_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group cost account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_group_cost_account_update BEFORE UPDATE OF cost_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.cost_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group cost account');
END;
-- +goose StatementEnd

-- purch_line: без счета строки.
CREATE TABLE purch_line_new (
    id             INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    purch_table_id INTEGER NOT NULL
        REFERENCES purch_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id        INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty            INTEGER NOT NULL
        CHECK (qty >= 0),
    -- Сумма строки в валюте счета шапки.
    amount         INTEGER NOT NULL DEFAULT 0
        CHECK (amount >= 0),
    expensed       INTEGER NOT NULL DEFAULT 0
        CHECK (expensed IN (0, 1))
) STRICT;
INSERT INTO purch_line_new (id, purch_table_id, item_id, qty, amount, expensed)
    SELECT id, purch_table_id, item_id, qty, amount, expensed FROM purch_line;
DROP TABLE purch_line;
ALTER TABLE purch_line_new RENAME TO purch_line;
CREATE INDEX purch_line_purch_table_id_idx ON purch_line (purch_table_id);
CREATE INDEX purch_line_item_id_idx ON purch_line (item_id);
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

-- sales_line: без счета строки.
CREATE TABLE sales_line_new (
    id             INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    sales_table_id INTEGER NOT NULL
        REFERENCES sales_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id        INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty            INTEGER NOT NULL
        CHECK (qty >= 0),
    -- Выручка в валюте счета шапки.
    amount         INTEGER NOT NULL DEFAULT 0
        CHECK (amount >= 0),
    -- Себестоимость товара в валюте счета склада: вычисляется разноской, до разноски и у услуги 0.
    cost           INTEGER NOT NULL DEFAULT 0
        CHECK (cost >= 0)
) STRICT;
INSERT INTO sales_line_new (id, sales_table_id, item_id, qty, amount, cost)
    SELECT id, sales_table_id, item_id, qty, amount, cost FROM sales_line;
DROP TABLE sales_line;
ALTER TABLE sales_line_new RENAME TO sales_line;
CREATE INDEX sales_line_sales_table_id_idx ON sales_line (sales_table_id);
CREATE INDEX sales_line_item_id_idx ON sales_line (item_id);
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

-- invent_trans: без счета строки.
CREATE TABLE invent_trans_new (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    invent_journal_id INTEGER NOT NULL
        REFERENCES invent_journal (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL,
    -- Сумма строки в валюте журнала.
    amount            INTEGER NOT NULL DEFAULT 0,
    CHECK (NOT ((qty > 0 AND amount < 0) OR (qty < 0 AND amount > 0)))
) STRICT;
INSERT INTO invent_trans_new (id, invent_journal_id, item_id, qty, amount)
    SELECT id, invent_journal_id, item_id, qty, amount FROM invent_trans;
DROP TABLE invent_trans;
ALTER TABLE invent_trans_new RENAME TO invent_trans;
CREATE INDEX invent_trans_invent_journal_id_idx ON invent_trans (invent_journal_id);
CREATE INDEX invent_trans_item_id_idx ON invent_trans (item_id);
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

-- Сумма документа в валюте счета склада.
ALTER TABLE purch_table ADD COLUMN location_amount INTEGER NOT NULL DEFAULT 0 CHECK (location_amount >= 0);
ALTER TABLE sales_table ADD COLUMN location_amount INTEGER NOT NULL DEFAULT 0 CHECK (location_amount >= 0);
UPDATE purch_table SET location_amount = amount_sum;
UPDATE sales_table SET location_amount = amount_sum;

-- Валюта журнала (валюта сумм строк); NULL - определяется складом. Счета "N/O" и счета перемещения обнуляются.
ALTER TABLE invent_journal ADD COLUMN currency_id TEXT NULL
    REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX invent_journal_currency_id_idx ON invent_journal (currency_id);
UPDATE invent_journal SET currency_id = COALESCE(to_currency_id, from_currency_id),
                          to_account_id = NULL, to_currency_id = NULL
WHERE invent_operation_id = 'income';
UPDATE invent_journal SET from_account_id = NULL, from_currency_id = NULL WHERE invent_operation_id = 'writeoff';
UPDATE invent_journal SET from_account_id = NULL, from_currency_id = NULL, to_account_id = NULL, to_currency_id = NULL
WHERE invent_operation_id = 'transfer';

-- +goose StatementBegin
CREATE TRIGGER item_type_service_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM item_stocks WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item with stock a service');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_type_service_invent_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM invent_trans WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item used in an inventory journal a service');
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
-- Счет, используемый в журналах, документах, договорах и складах, не становится виртуальным или торговым.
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
      OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in a journal, a document, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd
-- Счет группы номенклатуры не становится торговым (виртуальным - может: счет итога с субсчетами валют).
-- +goose StatementBegin
CREATE TRIGGER item_group_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id = 'trading'
 AND EXISTS (SELECT 1 FROM item_group WHERE expense_account_id = OLD.id OR income_account_id = OLD.id
                                       OR cost_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item group account a trading account');
END;
-- +goose StatementEnd

-- +goose Down
-- Прежняя схема: счета строк и счет учета по умолчанию группы возвращаются пустыми, остатки не переносятся.
DROP TRIGGER item_group_account_kind_update;
DROP TRIGGER invent_account_kind_update;
DROP TRIGGER invent_journal_posted_update;
DROP TRIGGER purch_table_posted_update;
DROP TRIGGER sales_table_posted_update;
DROP TRIGGER item_type_service_update;
DROP TRIGGER item_type_service_invent_update;
DROP TRIGGER item_type_expensed_update;
DROP TRIGGER location_account_insert;
DROP TRIGGER location_account_update;
DROP TRIGGER location_account_locked;
DROP TRIGGER item_group_expense_account_insert;
DROP TRIGGER item_group_expense_account_update;
DROP TRIGGER item_group_income_account_insert;
DROP TRIGGER item_group_income_account_update;
DROP TRIGGER item_group_cost_account_insert;
DROP TRIGGER item_group_cost_account_update;

DROP INDEX invent_journal_currency_id_idx;
ALTER TABLE invent_journal DROP COLUMN currency_id;
ALTER TABLE purch_table DROP COLUMN location_amount;
ALTER TABLE sales_table DROP COLUMN location_amount;

CREATE TABLE purch_line_old (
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
INSERT INTO purch_line_old (id, purch_table_id, item_id, qty, amount, expensed) SELECT id, purch_table_id, item_id, qty, amount, expensed FROM purch_line;
DROP TABLE purch_line;
ALTER TABLE purch_line_old RENAME TO purch_line;
CREATE INDEX purch_line_currency_id_idx ON purch_line (currency_id);
CREATE INDEX purch_line_item_id_idx ON purch_line (item_id);
CREATE INDEX purch_line_ledger_account_id_idx ON purch_line (ledger_account_id);
CREATE INDEX purch_line_purch_table_id_idx ON purch_line (purch_table_id);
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

CREATE TABLE sales_line_old (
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
INSERT INTO sales_line_old (id, sales_table_id, item_id, qty, amount, cost) SELECT id, sales_table_id, item_id, qty, amount, cost FROM sales_line;
DROP TABLE sales_line;
ALTER TABLE sales_line_old RENAME TO sales_line;
CREATE INDEX sales_line_currency_id_idx ON sales_line (currency_id);
CREATE INDEX sales_line_item_id_idx ON sales_line (item_id);
CREATE INDEX sales_line_ledger_account_id_idx ON sales_line (ledger_account_id);
CREATE INDEX sales_line_sales_table_id_idx ON sales_line (sales_table_id);
CREATE INDEX sales_line_stock_account_id_idx ON sales_line (stock_account_id);
CREATE INDEX sales_line_stock_currency_id_idx ON sales_line (stock_currency_id);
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

CREATE TABLE invent_trans_old (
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
INSERT INTO invent_trans_old (id, invent_journal_id, item_id, qty, amount) SELECT id, invent_journal_id, item_id, qty, amount FROM invent_trans;
DROP TABLE invent_trans;
ALTER TABLE invent_trans_old RENAME TO invent_trans;
CREATE INDEX invent_trans_currency_id_idx ON invent_trans (currency_id);
CREATE INDEX invent_trans_invent_journal_id_idx ON invent_trans (invent_journal_id);
CREATE INDEX invent_trans_item_id_idx ON invent_trans (item_id);
CREATE INDEX invent_trans_ledger_account_id_idx ON invent_trans (ledger_account_id);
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

ALTER TABLE item_group ADD COLUMN default_ledger_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX item_group_default_ledger_account_id_idx ON item_group (default_ledger_account_id);

DROP TABLE item_stocks;
CREATE TABLE item_stocks (
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    location_id       INTEGER NOT NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет остатка: не виртуальный и не торговый (триггеры ниже).
    ledger_account_id INTEGER NOT NULL,
    -- Валюта остатка всегда равна валюте счета (составной внешний ключ).
    currency_id       TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL
        CHECK (qty >= 0),
    amount            INTEGER NOT NULL
        CHECK (amount >= 0),
    PRIMARY KEY (item_id, location_id, ledger_account_id),
    CHECK (NOT (qty = 0 AND amount > 0)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;
CREATE INDEX item_stocks_currency_id_idx ON item_stocks (currency_id);
CREATE INDEX item_stocks_ledger_account_id_idx ON item_stocks (ledger_account_id);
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
-- +goose StatementBegin
CREATE TRIGGER item_stocks_account_insert BEFORE INSERT ON item_stocks
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock on a virtual or trading account');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_stocks_account_update BEFORE UPDATE OF ledger_account_id ON item_stocks
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock on a virtual or trading account');
END;
-- +goose StatementEnd

DROP INDEX location_account_id_idx;
ALTER TABLE location DROP COLUMN account_id;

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
-- +goose StatementBegin
CREATE TRIGGER item_stocks_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND EXISTS (SELECT 1 FROM item_stocks WHERE ledger_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account holding stock virtual or trading');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_type_service_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM item_stocks WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item with stock a service');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER item_type_service_invent_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM invent_trans WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item used in an inventory journal a service');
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
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_currency_id IS NOT OLD.from_currency_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
END;
-- +goose StatementEnd
