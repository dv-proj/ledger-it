-- Настройки приложения: одна строка, каждая настройка — отдельное поле (вместо пар ключ → значение).
-- Таблица пересоздаётся (внешние ключи на время миграции отключает раннер); строка переносится INSERT … SELECT —
-- это перенос данных существующих БД, не наполнение справочника. Триггеры, читающие settings, пересоздаются.

DROP TRIGGER trg_accounts_code_bi;
DROP TRIGGER trg_accounts_code_bu;

-- Настройки приложения (ровно одна строка, id = 1; колонка = ключ настройки, см. dict.SettingKeys).
CREATE TABLE settings_new (
    id                 INTEGER NOT NULL PRIMARY KEY CHECK (id = 1), -- единственная строка
    account_separator  TEXT NOT NULL,              -- разделитель отображения кодов счетов (один символ)
    base_commodity_id  INTEGER REFERENCES commodities(id), -- базовая валюта; NULL до System.Init
    initialized_at     INTEGER,                    -- момент System.Init, YYYYMMDDhhmmss; NULL до System.Init
    data_language      TEXT NOT NULL,              -- язык начальных данных БД: RU_ru, EN_us
    date_format        TEXT NOT NULL CHECK (date_format <> ''), -- шаблон показа и ввода даты, например DD.MM.YYYY
    time_format        TEXT NOT NULL CHECK (time_format <> ''), -- шаблон показа и ввода времени, например HH:mm:ss
    updated_at         INTEGER NOT NULL            -- момент изменения, YYYYMMDDhhmmss
);

INSERT INTO settings_new (id, account_separator, base_commodity_id, initialized_at, data_language, date_format,
                          time_format, updated_at)
SELECT 1,
       COALESCE(MAX(CASE WHEN key = 'account_separator' THEN value END), ':'),
       CAST(MAX(CASE WHEN key = 'base_commodity_id' THEN value END) AS INTEGER),
       CAST(MAX(CASE WHEN key = 'initialized_at' THEN value END) AS INTEGER),
       COALESCE(MAX(CASE WHEN key = 'data_language' THEN value END), 'RU_ru'),
       COALESCE(MAX(CASE WHEN key = 'date_format' THEN value END), 'DD.MM.YYYY'),
       COALESCE(MAX(CASE WHEN key = 'time_format' THEN value END), 'HH:mm:ss'),
       MAX(updated_at)
  FROM settings
HAVING COUNT(*) > 0;

DROP TABLE settings;
ALTER TABLE settings_new RENAME TO settings;

-- Перечисления ключей и типов настроек больше не нужны: ключи — колонки settings, типы и умолчания — в Go.
DROP TABLE setting_keys;
DROP TABLE setting_value_types;

-- Разделитель отображения: один символ, не '|', не пробельный, не встречается в кодах счетов.
CREATE TRIGGER trg_settings_separator_bi BEFORE INSERT ON settings BEGIN
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE length(NEW.account_separator) <> 1
        OR NEW.account_separator = '|'
        OR NEW.account_separator IN (' ', char(9), char(10), char(13));
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE EXISTS (SELECT 1 FROM accounts WHERE instr(code, NEW.account_separator) > 0);
END;

CREATE TRIGGER trg_settings_separator_bu BEFORE UPDATE OF account_separator ON settings BEGIN
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE length(NEW.account_separator) <> 1
        OR NEW.account_separator = '|'
        OR NEW.account_separator IN (' ', char(9), char(10), char(13));
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE EXISTS (SELECT 1 FROM accounts WHERE instr(code, NEW.account_separator) > 0);
END;

-- Код счёта не должен содержать текущий разделитель отображения.
CREATE TRIGGER trg_accounts_code_bi BEFORE INSERT ON accounts BEGIN
    SELECT RAISE(ABORT, 'INVALID_CODE')
     WHERE instr(NEW.code, (SELECT account_separator FROM settings)) > 0;
END;

CREATE TRIGGER trg_accounts_code_bu BEFORE UPDATE OF code ON accounts BEGIN
    SELECT RAISE(ABORT, 'INVALID_CODE')
     WHERE instr(NEW.code, (SELECT account_separator FROM settings)) > 0;
END;
