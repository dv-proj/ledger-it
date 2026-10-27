-- 0001_init: полная схема Legder It (ТЗ §3) и начальные данные справочников.
-- Деньги и количества — INTEGER в минимальных единицах; даты — INTEGER YYYYMMDD;
-- дата-время — INTEGER YYYYMMDDhhmmss; флаги — INTEGER 0/1. Перечисления — справочные таблицы с текстовым PK.

-- ============================================================
-- Справочники перечислений (содержимое задаётся миграциями, через API не меняется)
-- ============================================================

-- Типы счетов (категории баланса).
CREATE TABLE account_types (
    type        TEXT PRIMARY KEY,                -- код типа: asset, liability, equity, income, expense
    name        TEXT NOT NULL,                   -- наименование
    normal_sign INTEGER NOT NULL,                -- нормальный остаток: +1 дебетовый, -1 кредитовый
    sort_order  INTEGER NOT NULL DEFAULT 0       -- порядок показа
);

-- Роли счетов; роль допустима только для своего типа.
CREATE TABLE account_roles (
    role        TEXT NOT NULL,                   -- код роли (group, cash, bank, ...)
    type        TEXT NOT NULL REFERENCES account_types(type), -- тип счёта, для которого роль допустима
    name        TEXT NOT NULL,                   -- наименование
    sort_order  INTEGER NOT NULL DEFAULT 0,      -- порядок показа
    PRIMARY KEY (role, type)
);

-- Виды единиц учёта (commodities).
CREATE TABLE commodity_kinds (
    kind        TEXT PRIMARY KEY,                -- код вида: currency, goods, property, security, other
    name        TEXT NOT NULL,                   -- наименование
    sort_order  INTEGER NOT NULL DEFAULT 0       -- порядок показа
);

-- Виды контрагентов.
CREATE TABLE counterparty_kinds (
    kind        TEXT PRIMARY KEY,                -- код вида: employer, bank, shop, person, broker, government, other
    name        TEXT NOT NULL,                   -- наименование
    sort_order  INTEGER NOT NULL DEFAULT 0       -- порядок показа
);

-- Виды операций (transactions.kind).
CREATE TABLE transaction_kinds (
    kind        TEXT PRIMARY KEY,                -- код вида: regular, opening, adjustment, revaluation, closing, reversal
    name        TEXT NOT NULL,                   -- наименование
    sort_order  INTEGER NOT NULL DEFAULT 0       -- порядок показа
);

-- Типы бизнес-операций (transactions.operation_type).
CREATE TABLE operation_types (
    operation_type TEXT PRIMARY KEY,             -- код типа операции (salary, transfer, ...)
    name           TEXT NOT NULL,                -- наименование
    kind           TEXT NOT NULL REFERENCES transaction_kinds(kind), -- вид операции по умолчанию
    sort_order     INTEGER NOT NULL DEFAULT 0    -- порядок показа
);

-- Статусы периодов.
CREATE TABLE period_statuses (
    status      TEXT PRIMARY KEY,                -- код статуса: open, closing, closed
    name        TEXT NOT NULL,                   -- наименование
    sort_order  INTEGER NOT NULL DEFAULT 0       -- порядок показа
);

-- Типы значений настроек.
CREATE TABLE setting_value_types (
    value_type  TEXT PRIMARY KEY,                -- код типа: string, int, bool, char, date, datetime, ref_commodity
    name        TEXT NOT NULL,                   -- наименование
    sort_order  INTEGER NOT NULL DEFAULT 0       -- порядок показа
);

-- Допустимые ключи настроек.
CREATE TABLE setting_keys (
    key            TEXT PRIMARY KEY,             -- ключ настройки
    name           TEXT NOT NULL,                -- наименование
    value_type     TEXT NOT NULL REFERENCES setting_value_types(value_type), -- тип значения
    default_value  TEXT,                         -- значение по умолчанию; NULL = задаётся системой
    is_readonly    INTEGER NOT NULL DEFAULT 0 CHECK (is_readonly IN (0,1)), -- 1 = меняет только System.Init
    sort_order     INTEGER NOT NULL DEFAULT 0    -- порядок показа
);

-- Коды системных счетов, на которые опираются операции (привязка к счетам — таблица system_accounts).
CREATE TABLE system_account_codes (
    code        TEXT PRIMARY KEY,                -- код системного счёта (opening_equity, group_inventory, ...)
    name        TEXT NOT NULL,                   -- назначение
    role        TEXT NOT NULL,                   -- требуемая роль привязанного счёта
    type        TEXT NOT NULL,                   -- требуемый тип привязанного счёта
    is_group    INTEGER NOT NULL DEFAULT 0 CHECK (is_group IN (0,1)), -- 1 = привязывается группа
    FOREIGN KEY (role, type) REFERENCES account_roles(role, type)
);

-- Виды назначения счетов и шаблоны автосоздания (ТЗ §1.10).
CREATE TABLE account_purpose_kinds (
    purpose_kind         TEXT PRIMARY KEY,       -- код вида назначения: warehouse, debtor, creditor
    name                 TEXT NOT NULL,          -- наименование
    ref_table            TEXT NOT NULL,          -- таблица, на PK которой указывает accounts.purpose_id
    parent_system_code   TEXT NOT NULL REFERENCES system_account_codes(code), -- системная группа-родитель
    item_role            TEXT NOT NULL,          -- роль автосоздаваемых листьев
    item_type            TEXT NOT NULL,          -- тип автосоздаваемых листьев и групп
    group_code_template  TEXT,                   -- шаблон кода группы объекта; NULL = группа не создаётся
    group_name_template  TEXT,                   -- шаблон имени группы (NULL одновременно с кодом)
    item_code_template   TEXT NOT NULL,          -- шаблон кода листа
    item_name_template   TEXT NOT NULL,          -- шаблон имени листа
    sort_order           INTEGER NOT NULL DEFAULT 0, -- порядок показа
    updated_at           INTEGER,                -- момент последней смены шаблонов, YYYYMMDDhhmmss
    FOREIGN KEY (item_role, item_type) REFERENCES account_roles(role, type),
    CHECK ((group_code_template IS NULL) = (group_name_template IS NULL)),
    CHECK (instr(group_code_template, '|') = 0 AND instr(item_code_template, '|') = 0)
);

-- ============================================================
-- Основные таблицы
-- ============================================================

-- Единицы учёта: валюты, товары, имущество, ценные бумаги.
CREATE TABLE commodities (
    id                          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    code                        TEXT NOT NULL UNIQUE               -- символьный код: RUB, USD, COFFEE
                                CHECK (code <> '' AND code = trim(code) AND instr(code, '|') = 0 AND length(code) <= 64),
    name                        TEXT NOT NULL,                     -- наименование
    kind                        TEXT NOT NULL REFERENCES commodity_kinds(kind), -- вид
    unit                        TEXT NOT NULL,                     -- единица измерения: RUB, $, г, шт, л
    scale                       INTEGER NOT NULL DEFAULT 0 CHECK (scale BETWEEN 0 AND 9), -- знаков после запятой
    default_expense_account_id  INTEGER REFERENCES accounts(id),   -- счёт расхода по умолчанию (потребление)
    is_active                   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)), -- 0 = деактивирована
    note                        TEXT,                              -- примечание
    created_at                  INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at                  INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);

-- Настройки приложения: ключ -> значение (допустимые ключи — setting_keys).
CREATE TABLE settings (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    key         TEXT NOT NULL UNIQUE REFERENCES setting_keys(key), -- ключ
    value       TEXT NOT NULL,                     -- строковое представление по value_type
    updated_at  INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);

-- Склады: места хранения товаров и имущества.
CREATE TABLE warehouses (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    code        TEXT NOT NULL UNIQUE               -- символьный код: HOME
                CHECK (code <> '' AND code = trim(code) AND instr(code, '|') = 0 AND length(code) <= 64),
    name        TEXT NOT NULL UNIQUE,              -- наименование
    is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)), -- 0 = деактивирован
    note        TEXT,                              -- примечание
    created_at  INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at  INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);

-- Контрагенты: работодатели, банки, магазины, люди.
CREATE TABLE counterparties (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    code        TEXT NOT NULL UNIQUE               -- символьный код
                CHECK (code <> '' AND code = trim(code) AND instr(code, '|') = 0 AND length(code) <= 64),
    name        TEXT NOT NULL UNIQUE,              -- наименование
    kind        TEXT NOT NULL REFERENCES counterparty_kinds(kind), -- вид
    is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)), -- 0 = деактивирован
    note        TEXT,                              -- примечание
    created_at  INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at  INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);

-- План счетов: дерево nested sets (лес). Ссылается на commodities, а commodities — на accounts.
CREATE TABLE accounts (
    id               INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    parent_id        INTEGER REFERENCES accounts(id),   -- родитель (вспомогательная ссылка), NULL = корень
    lft              INTEGER NOT NULL,                  -- левая граница nested sets
    rgt              INTEGER NOT NULL,                  -- правая граница nested sets
    depth            INTEGER NOT NULL,                  -- глубина, 0 = корень
    code             TEXT NOT NULL,                     -- код элемента, уникален внутри родителя
    full_code        TEXT NOT NULL UNIQUE,              -- коды от корня через '|'
    name             TEXT NOT NULL,                     -- наименование
    type             TEXT NOT NULL REFERENCES account_types(type), -- тип счёта
    role             TEXT NOT NULL,                     -- роль счёта
    is_group         INTEGER NOT NULL DEFAULT 0 CHECK (is_group IN (0,1)), -- 1 = группа (проводки запрещены)
    commodity_id     INTEGER REFERENCES commodities(id),   -- единица учёта (у листьев обязательна)
    counterparty_id  INTEGER REFERENCES counterparties(id), -- контрагент (долговые счета)
    warehouse_id     INTEGER REFERENCES warehouses(id),     -- склад (счета запасов)
    purpose_kind     TEXT REFERENCES account_purpose_kinds(purpose_kind), -- вид назначения (только группы)
    purpose_id       INTEGER,                           -- PK объекта в ref_table вида назначения, без FK
    is_auto          INTEGER NOT NULL DEFAULT 0 CHECK (is_auto IN (0,1)), -- 1 = создан системой
    auto_code        TEXT,                              -- последний код, сгенерированный по шаблону
    auto_name        TEXT,                              -- последнее имя, сгенерированное по шаблону
    opened_on        INTEGER,                           -- дата открытия, YYYYMMDD
    closed_on        INTEGER,                           -- дата закрытия, YYYYMMDD; NULL = открыт
    balance_qty      INTEGER NOT NULL DEFAULT 0,        -- текущий остаток количества (поддерживают триггеры)
    balance_value    INTEGER NOT NULL DEFAULT 0,        -- текущий остаток стоимости в базовой валюте
    note             TEXT,                              -- примечание
    created_at       INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at       INTEGER NOT NULL,                  -- момент изменения, YYYYMMDDhhmmss
    FOREIGN KEY (role, type) REFERENCES account_roles(role, type),
    CHECK (is_group = 1 OR commodity_id IS NOT NULL),
    CHECK (is_group = 0 OR (balance_qty = 0 AND balance_value = 0)),
    CHECK (code <> '' AND code = trim(code) AND instr(code, '|') = 0 AND length(code) <= 64),
    -- lft > 0 не требуется: при перемещении поддерево временно уходит в отрицательную область
    CHECK (lft < rgt),
    CHECK (depth >= 0 AND ((parent_id IS NULL) = (depth = 0)))
);
-- Код уникален среди детей одного родителя (для корней — среди корней).
CREATE UNIQUE INDEX ux_accounts_parent_code ON accounts(COALESCE(parent_id, 0), code);
-- lft/rgt намеренно не UNIQUE: сдвиги UPDATE временно нарушают уникальность.
-- Уникальность и непрерывность 1..2N проверяют System.CheckIntegrity и тесты.
CREATE INDEX ix_accounts_lft ON accounts(lft);
CREATE INDEX ix_accounts_rgt ON accounts(rgt);
-- Один счёт запасов на пару (склад, commodity).
CREATE UNIQUE INDEX ux_accounts_inventory ON accounts(warehouse_id, commodity_id)
    WHERE role = 'inventory' AND is_group = 0;
-- Один долговой счёт на тройку (роль, контрагент, commodity).
CREATE UNIQUE INDEX ux_accounts_debt ON accounts(role, counterparty_id, commodity_id)
    WHERE role IN ('receivable', 'payable') AND is_group = 0;
-- Одно назначение — одна группа.
CREATE UNIQUE INDEX ux_accounts_purpose ON accounts(purpose_kind, purpose_id)
    WHERE purpose_kind IS NOT NULL;

-- Привязка системных кодов к счетам.
CREATE TABLE system_accounts (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    code        TEXT NOT NULL UNIQUE REFERENCES system_account_codes(code), -- системный код
    account_id  INTEGER NOT NULL REFERENCES accounts(id) -- привязанный счёт
);

-- Периоды учёта: идут подряд, без пересечений и разрывов.
CREATE TABLE periods (
    id              INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    date_from       INTEGER NOT NULL UNIQUE,           -- первый день периода, YYYYMMDD
    date_to         INTEGER NOT NULL UNIQUE,           -- последний день периода, YYYYMMDD
    status          TEXT NOT NULL DEFAULT 'open' REFERENCES period_statuses(status), -- статус
    closed_at       INTEGER,                           -- момент закрытия, YYYYMMDDhhmmss
    note            TEXT,                              -- примечание
    CHECK (date_from <= date_to)
);

-- Операции: шапка документа; состав — в postings.
CREATE TABLE transactions (
    id               INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    date             INTEGER NOT NULL,                  -- дата операции, YYYYMMDD
    kind             TEXT NOT NULL REFERENCES transaction_kinds(kind), -- вид операции
    operation_type   TEXT NOT NULL REFERENCES operation_types(operation_type), -- тип бизнес-операции
    counterparty_id  INTEGER REFERENCES counterparties(id), -- контрагент операции
    description      TEXT,                              -- описание
    reverses_txn_id  INTEGER UNIQUE REFERENCES transactions(id), -- сторнируемая операция (один раз)
    period_id        INTEGER REFERENCES periods(id),    -- период; только для kind = 'closing'
    idempotency_key  TEXT UNIQUE,                       -- ключ идемпотентности клиента
    created_at       INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at       INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);
CREATE INDEX ix_transactions_date ON transactions(date, id);
CREATE INDEX ix_transactions_cp   ON transactions(counterparty_id, date);

-- Проводки: строки операций; SUM(value) по операции равна 0.
CREATE TABLE postings (
    id               INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    txn_id           INTEGER NOT NULL REFERENCES transactions(id) ON DELETE CASCADE, -- операция
    line_no          INTEGER NOT NULL,                  -- номер строки в операции с 1
    date             INTEGER NOT NULL,                  -- копия transactions.date для индексов
    account_id       INTEGER NOT NULL REFERENCES accounts(id), -- счёт
    commodity_id     INTEGER NOT NULL REFERENCES commodities(id), -- = accounts.commodity_id
    qty              INTEGER NOT NULL,                  -- количество в мин. ед. commodity, со знаком
    value            INTEGER NOT NULL,                  -- стоимость в мин. ед. базовой валюты, со знаком
    counterparty_id  INTEGER REFERENCES counterparties(id), -- контрагент строки
    memo             TEXT,                              -- примечание
    UNIQUE (txn_id, line_no)
);
CREATE INDEX ix_postings_account ON postings(account_id, date, txn_id);
CREATE INDEX ix_postings_cp      ON postings(counterparty_id, date);

-- Курсы и цены: qty мин. единиц commodity стоят value мин. единиц базовой валюты.
CREATE TABLE prices (
    id            INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    commodity_id  INTEGER NOT NULL REFERENCES commodities(id), -- единица учёта
    date          INTEGER NOT NULL,                  -- дата курса, YYYYMMDD
    qty           INTEGER NOT NULL CHECK (qty > 0),  -- за столько мин. ед. commodity
    value         INTEGER NOT NULL CHECK (value >= 0), -- столько мин. ед. базовой валюты
    source        TEXT,                              -- источник курса
    created_at    INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    UNIQUE (commodity_id, date)
);

-- Снимки остатков на конец периода.
CREATE TABLE balance_snapshots (
    id            INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    period_id     INTEGER NOT NULL REFERENCES periods(id) ON DELETE CASCADE, -- период
    account_id    INTEGER NOT NULL REFERENCES accounts(id), -- счёт
    qty           INTEGER NOT NULL,                  -- остаток количества
    value         INTEGER NOT NULL,                  -- остаток стоимости
    UNIQUE (period_id, account_id)
);

-- ============================================================
-- Триггеры
-- ============================================================

-- Остатки в accounts растут вместе с проводками.
CREATE TRIGGER trg_postings_ai AFTER INSERT ON postings BEGIN
    UPDATE accounts
       SET balance_qty = balance_qty + NEW.qty,
           balance_value = balance_value + NEW.value
     WHERE id = NEW.account_id;
END;

-- ... и уменьшаются при удалении.
CREATE TRIGGER trg_postings_ad AFTER DELETE ON postings BEGIN
    UPDATE accounts
       SET balance_qty = balance_qty - OLD.qty,
           balance_value = balance_value - OLD.value
     WHERE id = OLD.account_id;
END;

-- Проводки неизменяемы: изменение = удаление операции + создание новой.
CREATE TRIGGER trg_postings_bu BEFORE UPDATE ON postings BEGIN
    SELECT RAISE(ABORT, 'POSTING_IMMUTABLE');
END;

-- Проверки при вставке проводки.
CREATE TRIGGER trg_postings_bi BEFORE INSERT ON postings BEGIN
    SELECT RAISE(ABORT, 'ACCOUNT_IS_GROUP')
     WHERE (SELECT is_group FROM accounts WHERE id = NEW.account_id) = 1;
    SELECT RAISE(ABORT, 'COMMODITY_MISMATCH')
     WHERE NEW.commodity_id <> (SELECT commodity_id FROM accounts WHERE id = NEW.account_id);
    SELECT RAISE(ABORT, 'DATE_MISMATCH')
     WHERE NEW.date <> (SELECT date FROM transactions WHERE id = NEW.txn_id);
    SELECT RAISE(ABORT, 'ACCOUNT_CLOSED')
     WHERE (SELECT closed_on FROM accounts WHERE id = NEW.account_id) < NEW.date;
    SELECT RAISE(ABORT, 'PERIOD_CLOSED')
     WHERE NEW.date <= COALESCE((SELECT MAX(date_to) FROM periods WHERE status = 'closed'), 0);
END;

-- Закрытые периоды: операции нельзя создавать, менять, удалять.
CREATE TRIGGER trg_txn_bi BEFORE INSERT ON transactions BEGIN
    SELECT RAISE(ABORT, 'PERIOD_CLOSED')
     WHERE NEW.date <= COALESCE((SELECT MAX(date_to) FROM periods WHERE status = 'closed'), 0);
END;

CREATE TRIGGER trg_txn_bu BEFORE UPDATE ON transactions BEGIN
    SELECT RAISE(ABORT, 'PERIOD_CLOSED')
     WHERE OLD.date <= COALESCE((SELECT MAX(date_to) FROM periods WHERE status = 'closed'), 0);
    SELECT RAISE(ABORT, 'TXN_DATE_IMMUTABLE') WHERE NEW.date <> OLD.date;
    SELECT RAISE(ABORT, 'TXN_KIND_IMMUTABLE')
     WHERE NEW.kind <> OLD.kind OR NEW.operation_type <> OLD.operation_type;
END;

CREATE TRIGGER trg_txn_bd BEFORE DELETE ON transactions BEGIN
    SELECT RAISE(ABORT, 'PERIOD_CLOSED')
     WHERE OLD.date <= COALESCE((SELECT MAX(date_to) FROM periods WHERE status = 'closed'), 0);
END;

-- Разделитель отображения: один символ, не '|', не пробельный, не встречается в кодах счетов.
CREATE TRIGGER trg_settings_separator_bi BEFORE INSERT ON settings
WHEN NEW.key = 'account_separator' BEGIN
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE length(NEW.value) <> 1
        OR NEW.value = '|'
        OR NEW.value IN (' ', char(9), char(10), char(13));
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE EXISTS (SELECT 1 FROM accounts WHERE instr(code, NEW.value) > 0);
END;

CREATE TRIGGER trg_settings_separator_bu BEFORE UPDATE OF value ON settings
WHEN NEW.key = 'account_separator' BEGIN
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE length(NEW.value) <> 1
        OR NEW.value = '|'
        OR NEW.value IN (' ', char(9), char(10), char(13));
    SELECT RAISE(ABORT, 'INVALID_SEPARATOR')
     WHERE EXISTS (SELECT 1 FROM accounts WHERE instr(code, NEW.value) > 0);
END;

-- Код счёта не должен содержать текущий разделитель отображения.
CREATE TRIGGER trg_accounts_code_bi BEFORE INSERT ON accounts BEGIN
    SELECT RAISE(ABORT, 'INVALID_CODE')
     WHERE instr(NEW.code, (SELECT value FROM settings WHERE key = 'account_separator')) > 0;
END;

CREATE TRIGGER trg_accounts_code_bu BEFORE UPDATE OF code ON accounts BEGIN
    SELECT RAISE(ABORT, 'INVALID_CODE')
     WHERE instr(NEW.code, (SELECT value FROM settings WHERE key = 'account_separator')) > 0;
END;
