-- +goose Up
-- Справочник ТМЦ и услуг (номенклатура) и остатки по местам хранения.

-- Места хранения. Строки по умолчанию добавляет код (название зависит от языка БД).
CREATE TABLE location (
    id   INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    code TEXT    NOT NULL UNIQUE
        CHECK (code <> '' AND instr(code, '~') = 0),
    name TEXT    NOT NULL UNIQUE
        CHECK (name <> '')
) STRICT;

-- Группы номенклатуры: вложенные множества (lft, rgt, level) на весь лес, как справочник контрагентов.
CREATE TABLE item_group (
    id        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft       INTEGER NOT NULL,
    rgt       INTEGER NOT NULL,
    -- Глубина вложенности: 0 у групп верхнего уровня.
    level     INTEGER NOT NULL,
    -- Сегмент кода группы.
    code      TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самой группы через '~'; поддерживается кодом приложения.
    full_code TEXT    NOT NULL UNIQUE,
    name      TEXT    NOT NULL
        CHECK (name <> ''),
    CHECK (lft >= 1 AND rgt > lft AND level >= 0)
) STRICT;

CREATE INDEX item_group_lft_idx ON item_group (lft);
CREATE INDEX item_group_rgt_idx ON item_group (rgt);

-- Типы номенклатуры ('item' - номенклатура, 'service' - услуга). Названия зависят от языка БД, поэтому
-- строки добавляет код (при создании и открытии БД). Порядок показа - sort_order с шагом 100.
CREATE TABLE item_type (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Единицы измерения. denom - число минимальных единиц в одной целой (1000 для кг - граммы);
-- количества остатков хранятся в минимальных единицах.
CREATE TABLE unit (
    id    INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    code  TEXT    NOT NULL UNIQUE
        CHECK (code <> ''),
    name  TEXT    NOT NULL UNIQUE
        CHECK (name <> ''),
    denom INTEGER NOT NULL
        CHECK (denom >= 1)
) STRICT;

-- Номенклатура. Пустой артикул хранится как NULL (код приложения); артикул уникален.
CREATE TABLE item (
    id            INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    item_group_id INTEGER NOT NULL
        REFERENCES item_group (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    sku           TEXT    NULL UNIQUE
        CHECK (sku IS NULL OR sku <> ''),
    name          TEXT    NOT NULL
        CHECK (name <> ''),
    item_type_id  TEXT    NOT NULL
        REFERENCES item_type (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    unit_id       INTEGER NOT NULL
        REFERENCES unit (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Индекс по item_group_id покрывается этим уникальным ограничением.
    UNIQUE (item_group_id, name)
) STRICT;

CREATE INDEX item_item_type_id_idx ON item (item_type_id);
CREATE INDEX item_unit_id_idx ON item (unit_id);

-- Остатки номенклатуры по местам хранения и валютам. Нет строки - ничего не хранится.
-- qty - в минимальных единицах единицы измерения номенклатуры (unit.denom), amount - в минимальных
-- единицах валюты (currency.denom). Ненулевая стоимость без количества невозможна.
CREATE TABLE item_stocks (
    item_id     INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    location_id INTEGER NOT NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    currency_id TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty         INTEGER NOT NULL
        CHECK (qty >= 0),
    amount      INTEGER NOT NULL
        CHECK (amount >= 0),
    PRIMARY KEY (item_id, location_id, currency_id),
    CHECK (NOT (qty = 0 AND amount > 0))
) STRICT;

CREATE INDEX item_stocks_location_id_idx ON item_stocks (location_id);
CREATE INDEX item_stocks_currency_id_idx ON item_stocks (currency_id);

-- Услуга не хранится: остатков по ней быть не может.
-- +goose StatementBegin
CREATE TRIGGER item_stocks_service_insert BEFORE INSERT ON item_stocks
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock of a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_stocks_service_update BEFORE UPDATE OF item_id ON item_stocks
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock of a service');
END;
-- +goose StatementEnd

-- Номенклатуру с остатками нельзя сделать услугой.
-- +goose StatementBegin
CREATE TRIGGER item_type_service_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM item_stocks WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item with stock a service');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER item_type_service_update;
DROP TRIGGER item_stocks_service_update;
DROP TRIGGER item_stocks_service_insert;
DROP TABLE item_stocks;
DROP TABLE item;
DROP TABLE unit;
DROP TABLE item_type;
DROP TABLE item_group;
DROP TABLE location;
