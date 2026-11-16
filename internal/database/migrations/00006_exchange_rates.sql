-- +goose Up
-- Курсы валют: from_amount единиц from_currency_id в обмен на to_amount единиц to_currency_id.
-- Пара хранится в одном порядке (from_currency_id < to_currency_id), суммы сокращены кодом приложения.
CREATE TABLE exchange_rates (
    id               INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss.
    date_time        INTEGER NOT NULL,
    from_currency_id TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_currency_id   TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Суммы в минимальных единицах валют (currency.denom).
    from_amount      INTEGER NOT NULL
        CHECK (from_amount > 0),
    to_amount        INTEGER NOT NULL
        CHECK (to_amount > 0),
    -- Порядок кодов также гарантирует, что валюты различны.
    CHECK (from_currency_id < to_currency_id),
    UNIQUE (date_time, from_currency_id, to_currency_id)
) STRICT;

CREATE INDEX exchange_rates_from_currency_id_idx ON exchange_rates (from_currency_id);
CREATE INDEX exchange_rates_to_currency_id_idx ON exchange_rates (to_currency_id);

-- +goose Down
DROP INDEX exchange_rates_to_currency_id_idx;
DROP INDEX exchange_rates_from_currency_id_idx;
DROP TABLE exchange_rates;
