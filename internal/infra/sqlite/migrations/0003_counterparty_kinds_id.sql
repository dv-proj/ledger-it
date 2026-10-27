-- Виды контрагентов: суррогатный ключ id (AUTOINCREMENT) вместо текстового kind; поле kind переименовано в name,
-- контрагенты ссылаются на вид по kind_id. Таблицы пересоздаются (внешние ключи на время миграции отключает раннер);
-- строки переносятся INSERT … SELECT — это перенос данных существующих БД, не наполнение справочника.

-- Виды контрагентов.
CREATE TABLE counterparty_kinds_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    name        TEXT NOT NULL UNIQUE               -- наименование вида (уникально)
                CHECK (name <> '' AND name = trim(name))
);

INSERT INTO counterparty_kinds_new (name) SELECT kind FROM counterparty_kinds ORDER BY rowid;

-- Контрагенты: работодатели, банки, магазины, люди.
CREATE TABLE counterparties_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    code        TEXT NOT NULL UNIQUE               -- символьный код
                CHECK (code <> '' AND code = trim(code) AND instr(code, '|') = 0 AND length(code) <= 64),
    name        TEXT NOT NULL UNIQUE,              -- наименование
    kind_id     INTEGER NOT NULL REFERENCES counterparty_kinds(id), -- вид
    is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)), -- 0 = деактивирован
    note        TEXT,                              -- примечание
    created_at  INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at  INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);

INSERT INTO counterparties_new (id, code, name, kind_id, is_active, note, created_at, updated_at)
SELECT c.id, c.code, c.name, k.id, c.is_active, c.note, c.created_at, c.updated_at
  FROM counterparties c JOIN counterparty_kinds_new k ON k.name = c.kind;

-- счётчик AUTOINCREMENT переносится, чтобы идентификаторы не переиспользовались
UPDATE sqlite_sequence SET seq = (SELECT seq FROM sqlite_sequence WHERE name = 'counterparties')
 WHERE name = 'counterparties_new' AND EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'counterparties');

DROP TABLE counterparties;
DROP TABLE counterparty_kinds;
ALTER TABLE counterparty_kinds_new RENAME TO counterparty_kinds;
ALTER TABLE counterparties_new RENAME TO counterparties;
