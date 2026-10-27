-- Виды контрагентов становятся редактируемым списком: один столбец kind (первичный ключ и значение вместе),
-- без кода, наименования и порядка (порядок показа — по алфавиту). Значение вида = прежнее наименование.
-- Таблицы пересоздаются (внешние ключи на время миграции отключает раннер); строки переносятся INSERT … SELECT —
-- это перенос данных существующих БД, не наполнение справочника (наполнение делает код System.Init).

-- Виды контрагентов.
CREATE TABLE counterparty_kinds_new (
    kind        TEXT PRIMARY KEY                 -- вид контрагента (одновременно ключ и отображаемое значение)
                CHECK (kind <> '' AND kind = trim(kind))
);

INSERT INTO counterparty_kinds_new (kind) SELECT name FROM counterparty_kinds;

-- Контрагенты: работодатели, банки, магазины, люди.
CREATE TABLE counterparties_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT, -- идентификатор
    code        TEXT NOT NULL UNIQUE               -- символьный код
                CHECK (code <> '' AND code = trim(code) AND instr(code, '|') = 0 AND length(code) <= 64),
    name        TEXT NOT NULL UNIQUE,              -- наименование
    kind        TEXT NOT NULL REFERENCES counterparty_kinds(kind) ON UPDATE CASCADE, -- вид (переименование вида переносится сюда)
    is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)), -- 0 = деактивирован
    note        TEXT,                              -- примечание
    created_at  INTEGER NOT NULL,                  -- момент создания, YYYYMMDDhhmmss
    updated_at  INTEGER NOT NULL                   -- момент изменения, YYYYMMDDhhmmss
);

INSERT INTO counterparties_new (id, code, name, kind, is_active, note, created_at, updated_at)
SELECT c.id, c.code, c.name, k.name, c.is_active, c.note, c.created_at, c.updated_at
  FROM counterparties c JOIN counterparty_kinds k ON k.kind = c.kind;

-- счётчик AUTOINCREMENT переносится, чтобы идентификаторы не переиспользовались
UPDATE sqlite_sequence SET seq = (SELECT seq FROM sqlite_sequence WHERE name = 'counterparties')
 WHERE name = 'counterparties_new' AND EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'counterparties');

DROP TABLE counterparties;
DROP TABLE counterparty_kinds;
ALTER TABLE counterparty_kinds_new RENAME TO counterparty_kinds;
ALTER TABLE counterparties_new RENAME TO counterparties;
