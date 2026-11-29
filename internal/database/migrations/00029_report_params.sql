-- +goose Up
-- Сохраненные параметры отчетов: по строке на отчет, параметры - плоский JSON-объект "ключ: значение" с кодами
-- (id, даты числами YYYYMMDD[hhmmss], флаги), а не с представлением. Данные других таблиц не меняются.
CREATE TABLE report_params (
    report TEXT NOT NULL PRIMARY KEY CHECK (report <> ''),
    params TEXT NOT NULL CHECK (json_valid(params) AND json_type(params) = 'object')
) STRICT;

-- +goose Down
DROP TABLE report_params;
