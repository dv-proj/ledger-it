-- +goose Up
-- Остаток номенклатуры привязан к счету главной книги: ключ (номенклатура, место хранения, счет). Валюта
-- остается, но зависит от счета - составной внешний ключ (ledger_account_id, currency_id) как у ledger_trans:
-- валюту счета можно сменить, только пока по нему нет остатков. Существующие остатки не переносятся (данные
-- тестовые): таблица пересоздается, старые строки отбрасываются.
DROP TRIGGER item_type_service_update;
DROP TABLE item_stocks;

CREATE TABLE item_stocks (
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    location_id       INTEGER NOT NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет остатка: не виртуальный и не торговый (триггеры ниже).
    ledger_account_id INTEGER NOT NULL,
    -- Валюта остатка всегда равна валюте счета (составной внешний ключ).
    currency_id       TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL
        CHECK (qty >= 0),
    amount            INTEGER NOT NULL
        CHECK (amount >= 0),
    PRIMARY KEY (item_id, location_id, ledger_account_id),
    CHECK (NOT (qty = 0 AND amount > 0)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX item_stocks_ledger_account_id_idx ON item_stocks (ledger_account_id);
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

-- Счет остатка не виртуальный и не торговый.
-- +goose StatementBegin
CREATE TRIGGER item_stocks_account_insert BEFORE INSERT ON item_stocks
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock on a virtual or trading account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_stocks_account_update BEFORE UPDATE OF ledger_account_id ON item_stocks
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.ledger_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot hold stock on a virtual or trading account');
END;
-- +goose StatementEnd

-- Вид и признак виртуального счета с остатками не меняются: счет остатка не бывает виртуальным и торговым.
-- +goose StatementBegin
CREATE TRIGGER item_stocks_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND EXISTS (SELECT 1 FROM item_stocks WHERE ledger_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account holding stock virtual or trading');
END;
-- +goose StatementEnd

-- +goose Down
-- Остатки не переносятся: прежняя таблица (ключ - валюта) создается пустой.
DROP TRIGGER item_stocks_account_kind_update;
DROP TRIGGER item_type_service_update;
DROP TABLE item_stocks;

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

-- +goose StatementBegin
CREATE TRIGGER item_type_service_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM item_stocks WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item with stock a service');
END;
-- +goose StatementEnd
