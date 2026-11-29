-- +goose Up
-- Аналитики: произвольные виды аналитического учета. sort_order - приоритет (чем меньше, тем выше); порядок показа -
-- sort_order, id. Новая аналитика получает max(sort_order) + 100 (код приложения).
CREATE TABLE analytic (
    id         INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    code       TEXT    NOT NULL UNIQUE
        CHECK (code <> '' AND instr(code, '~') = 0),
    name       TEXT    NOT NULL
        CHECK (name <> ''),
    sort_order INTEGER NOT NULL UNIQUE
) STRICT;

-- Значения аналитик: вложенные множества (lft, rgt, level) на весь лес значений всех аналитик. Значение и все его
-- предки принадлежат одной аналитике (код приложения). level = 0 у значений верхнего уровня аналитики.
CREATE TABLE analytic_value (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    analytic_id INTEGER NOT NULL
        REFERENCES analytic (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    lft         INTEGER NOT NULL,
    rgt         INTEGER NOT NULL,
    level       INTEGER NOT NULL,
    -- Сегмент кода значения.
    code        TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Код аналитики, коды предков и самого значения через '~'; поддерживается кодом приложения. Префикс аналитики
    -- делает уникальность глобальной.
    full_code   TEXT    NOT NULL UNIQUE,
    name        TEXT    NOT NULL
        CHECK (name <> ''),
    CHECK (lft >= 1 AND rgt > lft AND level >= 0),
    -- Цель составного внешнего ключа состава набора: значение принадлежит указанной аналитике.
    UNIQUE (id, analytic_id)
) STRICT;

CREATE INDEX analytic_value_analytic_idx ON analytic_value (analytic_id, lft);
CREATE INDEX analytic_value_lft_idx ON analytic_value (lft);
CREATE INDEX analytic_value_rgt_idx ON analytic_value (rgt);

-- Наборы (комбинации) значений аналитик. signature - пары "analytic_id:value_id" по возрастанию analytic_id через
-- '|': одинаковый состав дает тот же набор. Набор неизменяем; пустого набора нет.
CREATE TABLE analytic_set (
    id        INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    signature TEXT    NOT NULL UNIQUE
        CHECK (signature <> '')
) STRICT;

-- Состав набора: не более одного значения каждой аналитики.
CREATE TABLE analytic_set_item (
    set_id      INTEGER NOT NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    analytic_id INTEGER NOT NULL,
    value_id    INTEGER NOT NULL,
    PRIMARY KEY (set_id, analytic_id),
    FOREIGN KEY (value_id, analytic_id) REFERENCES analytic_value (id, analytic_id)
        ON UPDATE RESTRICT ON DELETE CASCADE
) STRICT;

CREATE INDEX analytic_set_item_analytic_idx ON analytic_set_item (analytic_id, value_id);
CREATE INDEX analytic_set_item_value_idx ON analytic_set_item (value_id);

-- Состав набора неизменяем: пишется только при создании набора.
-- +goose StatementBegin
CREATE TRIGGER analytic_set_item_update BEFORE UPDATE ON analytic_set_item
BEGIN
    SELECT RAISE(ABORT, 'cannot update an analytic set item');
END;
-- +goose StatementEnd

-- Удаление строки состава (каскадом от значения или аналитики) удаляет весь набор: набор с неполным составом не
-- соответствовал бы своей сигнатуре. Остальные строки состава удаляет каскад от analytic_set.
-- +goose StatementBegin
CREATE TRIGGER analytic_set_item_delete AFTER DELETE ON analytic_set_item
BEGIN
    DELETE FROM analytic_set WHERE id = OLD.set_id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER analytic_set_item_delete;
DROP TRIGGER analytic_set_item_update;
DROP TABLE analytic_set_item;
DROP TABLE analytic_set;
DROP TABLE analytic_value;
DROP TABLE analytic;
