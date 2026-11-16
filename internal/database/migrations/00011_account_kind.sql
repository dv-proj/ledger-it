-- +goose Up
-- Таблица видов счетов переименована: ledger_kind -> account_kind. SQLite сама обновляет ссылки внешних ключей.
ALTER TABLE ledger_kind RENAME TO account_kind;

-- +goose Down
ALTER TABLE account_kind RENAME TO ledger_kind;
