-- +goose Up
-- Виды счетов. Строки добавляются кодом при создании БД: названия зависят от языка БД.
CREATE TABLE ledger_kind (
    id   TEXT NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    name TEXT NOT NULL UNIQUE
        CHECK (name <> '')
) STRICT;

-- +goose Down
DROP TABLE ledger_kind;
