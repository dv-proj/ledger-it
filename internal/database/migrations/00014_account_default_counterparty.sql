-- +goose Up
-- Контрагент по умолчанию у счета: подставляется в новую проводку при выборе счета; NULL - не задан.
-- Действующее значение - собственное либо ближайшего предка с заданным (считается запросом).
ALTER TABLE ledger_accounts ADD COLUMN default_counterparty_id INTEGER NULL
    REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX ledger_accounts_default_counterparty_id_idx ON ledger_accounts (default_counterparty_id);

-- +goose Down
DROP INDEX ledger_accounts_default_counterparty_id_idx;
ALTER TABLE ledger_accounts DROP COLUMN default_counterparty_id;
