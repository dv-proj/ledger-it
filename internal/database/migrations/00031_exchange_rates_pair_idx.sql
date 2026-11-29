-- +goose Up
-- Поиск курса пары на дату (последний курс from -> to с date_time <= момента) идет по составному индексу (пара, дата).
-- Данные не меняются.
CREATE INDEX exchange_rates_pair_date_idx ON exchange_rates (from_currency_id, to_currency_id, date_time);

-- +goose Down
DROP INDEX exchange_rates_pair_date_idx;
