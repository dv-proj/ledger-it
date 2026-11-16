-- +goose Up
-- Столбец вида счета переименован: ledger_kind_id -> account_kind_id (вместе с индексом).
ALTER TABLE ledger_accounts RENAME COLUMN ledger_kind_id TO account_kind_id;
DROP INDEX ledger_accounts_ledger_kind_id_idx;
CREATE INDEX ledger_accounts_account_kind_id_idx ON ledger_accounts (account_kind_id);

-- +goose Down
ALTER TABLE ledger_accounts RENAME COLUMN account_kind_id TO ledger_kind_id;
DROP INDEX ledger_accounts_account_kind_id_idx;
CREATE INDEX ledger_accounts_ledger_kind_id_idx ON ledger_accounts (ledger_kind_id);
