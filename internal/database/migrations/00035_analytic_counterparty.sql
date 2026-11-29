-- +goose Up
-- Таблица аналитик переименовывается в analytic_table (ссылки analytic_value на нее SQLite переписывает сам).
ALTER TABLE analytic RENAME TO analytic_table;

-- Переход от справочника контрагентов к аналитике COUNTERPARTY, шаг 1: рядом с каждой ссылкой на counterparty.id
-- появляется ссылка на набор аналитик. Заполняет ее процедура переноса при открытии БД
-- (migrateCounterpartiesToAnalytics); ссылки на контрагентов удаляются следующей миграцией.
ALTER TABLE ledger_accounts ADD COLUMN default_analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX ledger_accounts_default_analytic_set_id_idx ON ledger_accounts (default_analytic_set_id);

ALTER TABLE ledger_trans ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX ledger_trans_analytic_set_id_idx ON ledger_trans (analytic_set_id);

ALTER TABLE exchange_table ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX exchange_table_analytic_set_id_idx ON exchange_table (analytic_set_id);

ALTER TABLE invent_journal ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX invent_journal_analytic_set_id_idx ON invent_journal (analytic_set_id);

ALTER TABLE purch_table ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX purch_table_analytic_set_id_idx ON purch_table (analytic_set_id);

ALTER TABLE sales_table ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX sales_table_analytic_set_id_idx ON sales_table (analytic_set_id);

ALTER TABLE contract_table ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX contract_table_analytic_set_id_idx ON contract_table (analytic_set_id);

ALTER TABLE contract_trans ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX contract_trans_analytic_set_id_idx ON contract_trans (analytic_set_id);

ALTER TABLE contract_salary_account ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX contract_salary_account_analytic_set_id_idx ON contract_salary_account (analytic_set_id);

ALTER TABLE account_movement_trans ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX account_movement_trans_analytic_set_id_idx ON account_movement_trans (analytic_set_id);

-- +goose Down
DROP INDEX account_movement_trans_analytic_set_id_idx;
ALTER TABLE account_movement_trans DROP COLUMN analytic_set_id;
DROP INDEX contract_salary_account_analytic_set_id_idx;
ALTER TABLE contract_salary_account DROP COLUMN analytic_set_id;
DROP INDEX contract_trans_analytic_set_id_idx;
ALTER TABLE contract_trans DROP COLUMN analytic_set_id;
DROP INDEX contract_table_analytic_set_id_idx;
ALTER TABLE contract_table DROP COLUMN analytic_set_id;
DROP INDEX sales_table_analytic_set_id_idx;
ALTER TABLE sales_table DROP COLUMN analytic_set_id;
DROP INDEX purch_table_analytic_set_id_idx;
ALTER TABLE purch_table DROP COLUMN analytic_set_id;
DROP INDEX invent_journal_analytic_set_id_idx;
ALTER TABLE invent_journal DROP COLUMN analytic_set_id;
DROP INDEX exchange_table_analytic_set_id_idx;
ALTER TABLE exchange_table DROP COLUMN analytic_set_id;
DROP INDEX ledger_trans_analytic_set_id_idx;
ALTER TABLE ledger_trans DROP COLUMN analytic_set_id;
DROP INDEX ledger_accounts_default_analytic_set_id_idx;
ALTER TABLE ledger_accounts DROP COLUMN default_analytic_set_id;
ALTER TABLE analytic_table RENAME TO analytic;
