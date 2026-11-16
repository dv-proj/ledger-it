-- +goose Up
-- Справочник валют. Код валюты (id) не изменяется кодом приложения.
CREATE TABLE currency (
    id     TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> '' AND id GLOB '[A-Z]*' AND id NOT GLOB '*[^A-Z0-9]*'),
    symbol TEXT
        CHECK (symbol IS NULL OR symbol <> ''),
    name   TEXT    NOT NULL UNIQUE
        CHECK (name <> ''),
    denom  INTEGER NOT NULL DEFAULT 100
        CHECK (denom >= 1)
) STRICT;

-- +goose Down
DROP TABLE currency;
