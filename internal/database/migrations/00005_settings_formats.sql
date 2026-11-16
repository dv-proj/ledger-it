-- +goose Up
-- Расширенные настройки: separator переименован в code_separator (CHECK при переименовании сохраняется),
-- добавлены форматы даты и времени и разделитель дробной части.
ALTER TABLE settings RENAME COLUMN separator TO code_separator;

-- У существующих строк значения по умолчанию: ALTER ADD COLUMN NOT NULL требует DEFAULT.
ALTER TABLE settings ADD COLUMN date_format TEXT NOT NULL DEFAULT 'YYYY-MM-DD'
    CHECK (date_format <> '');
ALTER TABLE settings ADD COLUMN time_format TEXT NOT NULL DEFAULT 'hh:mm:ss'
    CHECK (time_format <> '');
ALTER TABLE settings ADD COLUMN decimal_separator TEXT NOT NULL DEFAULT '.'
    CHECK (length(decimal_separator) = 1);

-- +goose Down
ALTER TABLE settings DROP COLUMN decimal_separator;
ALTER TABLE settings DROP COLUMN time_format;
ALTER TABLE settings DROP COLUMN date_format;
ALTER TABLE settings RENAME COLUMN code_separator TO separator;
