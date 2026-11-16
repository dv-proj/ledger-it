-- +goose Up
-- План счетов главной книги: вложенные множества (lft, rgt, level) на весь лес счетов.
CREATE TABLE ledger_table (
    id             INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft            INTEGER NOT NULL,
    rgt            INTEGER NOT NULL,
    -- Глубина вложенности: 0 у счетов верхнего уровня.
    level          INTEGER NOT NULL,
    -- Сегмент кода счета.
    code           TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самого счета через '~'; поддерживается кодом приложения.
    full_code      TEXT    NOT NULL UNIQUE,
    name           TEXT    NOT NULL
        CHECK (name <> ''),
    currency_id    TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Остаток в минимальных единицах валюты; поддерживается кодом приложения.
    balance        INTEGER NOT NULL DEFAULT 0,
    ledger_kind_id TEXT    NOT NULL
        REFERENCES ledger_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (lft >= 1 AND rgt > lft AND level >= 0)
) STRICT;

CREATE INDEX ledger_table_lft_idx ON ledger_table (lft);
CREATE INDEX ledger_table_rgt_idx ON ledger_table (rgt);
CREATE INDEX ledger_table_currency_id_idx ON ledger_table (currency_id);
CREATE INDEX ledger_table_ledger_kind_id_idx ON ledger_table (ledger_kind_id);

-- +goose Down
DROP INDEX ledger_table_ledger_kind_id_idx;
DROP INDEX ledger_table_currency_id_idx;
DROP INDEX ledger_table_rgt_idx;
DROP INDEX ledger_table_lft_idx;
DROP TABLE ledger_table;
