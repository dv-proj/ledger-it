-- +goose Up
-- Параметры БД: единственная строка с id = 1.
CREATE TABLE settings (
    id                  INTEGER NOT NULL PRIMARY KEY
        CHECK (id = 1),
    -- Дата и время создания в UTC, целое YYYYMMDDhhmmss.
    created_at          INTEGER NOT NULL,
    title               TEXT    NOT NULL
        CHECK (title <> ''),
    default_currency_id TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    language            TEXT    NOT NULL
        CHECK (language <> ''),
    separator           TEXT    NOT NULL
        CHECK (length(separator) = 1 AND separator <> '~')
) STRICT;

CREATE INDEX settings_default_currency_id_idx ON settings (default_currency_id);

-- +goose Down
DROP INDEX settings_default_currency_id_idx;
DROP TABLE settings;
