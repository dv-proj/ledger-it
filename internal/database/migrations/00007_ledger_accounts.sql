-- +goose Up
-- Переименование таблицы счетов главной книги: ledger_table -> ledger_accounts (вместе с индексами).
ALTER TABLE ledger_table RENAME TO ledger_accounts;

DROP INDEX ledger_table_lft_idx;
DROP INDEX ledger_table_rgt_idx;
DROP INDEX ledger_table_currency_id_idx;
DROP INDEX ledger_table_ledger_kind_id_idx;
CREATE INDEX ledger_accounts_lft_idx ON ledger_accounts (lft);
CREATE INDEX ledger_accounts_rgt_idx ON ledger_accounts (rgt);
CREATE INDEX ledger_accounts_currency_id_idx ON ledger_accounts (currency_id);
CREATE INDEX ledger_accounts_ledger_kind_id_idx ON ledger_accounts (ledger_kind_id);

-- +goose Down
DROP INDEX ledger_accounts_ledger_kind_id_idx;
DROP INDEX ledger_accounts_currency_id_idx;
DROP INDEX ledger_accounts_rgt_idx;
DROP INDEX ledger_accounts_lft_idx;
ALTER TABLE ledger_accounts RENAME TO ledger_table;
CREATE INDEX ledger_table_lft_idx ON ledger_table (lft);
CREATE INDEX ledger_table_rgt_idx ON ledger_table (rgt);
CREATE INDEX ledger_table_currency_id_idx ON ledger_table (currency_id);
CREATE INDEX ledger_table_ledger_kind_id_idx ON ledger_table (ledger_kind_id);
