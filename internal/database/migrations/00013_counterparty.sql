-- +goose Up
-- Справочник контрагентов: вложенные множества (lft, rgt, level) на весь лес, как план счетов.
CREATE TABLE counterparty (
    id        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft       INTEGER NOT NULL,
    rgt       INTEGER NOT NULL,
    -- Глубина вложенности: 0 у контрагентов верхнего уровня.
    level     INTEGER NOT NULL,
    -- Сегмент кода контрагента.
    code      TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самого контрагента через '~'; поддерживается кодом приложения.
    full_code TEXT    NOT NULL UNIQUE,
    name      TEXT    NOT NULL
        CHECK (name <> ''),
    CHECK (lft >= 1 AND rgt > lft AND level >= 0)
) STRICT;

CREATE INDEX counterparty_lft_idx ON counterparty (lft);
CREATE INDEX counterparty_rgt_idx ON counterparty (rgt);

-- Контрагент проводки; NULL - не выбран. Менять проведенные проводки запрещают триггеры
-- ledger_trans_posted_*, отдельных триггеров не нужно.
ALTER TABLE ledger_trans ADD COLUMN counterparty_id INTEGER NULL
    REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX ledger_trans_counterparty_id_idx ON ledger_trans (counterparty_id);

-- Признак счета "вести по контрагентам": 1 - да, 0 - нет, NULL - наследовать от ближайшего предка
-- с заданным значением (если такого нет - "нет"). Действующее значение в БД не хранится.
ALTER TABLE ledger_accounts ADD COLUMN counterparty_required INTEGER NULL
    CHECK (counterparty_required IN (0, 1));

-- +goose Down
ALTER TABLE ledger_accounts DROP COLUMN counterparty_required;
DROP INDEX ledger_trans_counterparty_id_idx;
ALTER TABLE ledger_trans DROP COLUMN counterparty_id;
DROP INDEX counterparty_rgt_idx;
DROP INDEX counterparty_lft_idx;
DROP TABLE counterparty;
