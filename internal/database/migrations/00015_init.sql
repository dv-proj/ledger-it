-- +goose Up
-- Начальная схема БД. Номер 15 больше номеров миграций предварительных версий (1-14, сведены в эту):
-- файл такой версии не принимается за БД новой схемы и при открытии отклоняется (UnsupportedSchemaError).

-- Справочник валют. Код валюты (id) не изменяется кодом приложения, пока на валюту есть ссылки.
CREATE TABLE currency (
    id     TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> '' AND id GLOB '[A-Z]*' AND id NOT GLOB '*[^A-Z0-9]*'),
    symbol TEXT
        CHECK (symbol IS NULL OR symbol <> ''),
    name   TEXT    NOT NULL UNIQUE
        CHECK (name <> ''),
    -- Число минимальных единиц в одной целой (100 - копейки).
    denom  INTEGER NOT NULL DEFAULT 100
        CHECK (denom >= 1)
) STRICT;

-- Параметры БД: единственная строка с id = 1.
CREATE TABLE settings (
    id                  INTEGER NOT NULL PRIMARY KEY
        CHECK (id = 1),
    -- Дата и время создания в UTC, целое YYYYMMDDhhmmss.
    created_at          INTEGER NOT NULL,
    title               TEXT    NOT NULL
        CHECK (title <> ''),
    default_currency_id TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    language            TEXT    NOT NULL
        CHECK (language <> ''),
    -- Разделитель кодов счетов при отображении (внутренний разделитель full_code - '~').
    code_separator      TEXT    NOT NULL
        CHECK (length(code_separator) = 1 AND code_separator <> '~'),
    date_format         TEXT    NOT NULL
        CHECK (date_format <> ''),
    time_format         TEXT    NOT NULL
        CHECK (time_format <> ''),
    decimal_separator   TEXT    NOT NULL
        CHECK (length(decimal_separator) = 1)
) STRICT;

CREATE INDEX settings_default_currency_id_idx ON settings (default_currency_id);

-- Виды счетов. Названия зависят от языка БД, поэтому строки добавляет код (при создании и открытии БД).
-- Порядок показа - sort_order с шагом 100; invert_sign = 1 - остатки показываются с обратным знаком.
CREATE TABLE account_kind (
    id          TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    name        TEXT    NOT NULL UNIQUE
        CHECK (name <> ''),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    invert_sign INTEGER NOT NULL DEFAULT 0
        CHECK (invert_sign IN (0, 1))
) STRICT;

-- Курсы валют: from_amount единиц from_currency_id в обмен на to_amount единиц to_currency_id.
-- Пара хранится в одном порядке (from_currency_id < to_currency_id), суммы сокращены кодом приложения.
CREATE TABLE exchange_rates (
    id               INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss.
    date_time        INTEGER NOT NULL,
    from_currency_id TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_currency_id   TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Суммы в минимальных единицах валют (currency.denom).
    from_amount      INTEGER NOT NULL
        CHECK (from_amount > 0),
    to_amount        INTEGER NOT NULL
        CHECK (to_amount > 0),
    -- Порядок кодов также гарантирует, что валюты различны.
    CHECK (from_currency_id < to_currency_id),
    UNIQUE (date_time, from_currency_id, to_currency_id)
) STRICT;

CREATE INDEX exchange_rates_from_currency_id_idx ON exchange_rates (from_currency_id);
CREATE INDEX exchange_rates_to_currency_id_idx ON exchange_rates (to_currency_id);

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

-- План счетов главной книги: вложенные множества (lft, rgt, level) на весь лес счетов.
-- Торговый счет валюты - счет вида trading с is_virtual = 0, его валюта - currency_id (не более одного
-- на валюту, уникальный индекс ниже). Виртуальный счет (группа торговых счетов) в проводках не используется.
CREATE TABLE ledger_accounts (
    id                      INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lft                     INTEGER NOT NULL,
    rgt                     INTEGER NOT NULL,
    -- Глубина вложенности: 0 у счетов верхнего уровня.
    level                   INTEGER NOT NULL,
    -- Сегмент кода счета.
    code                    TEXT    NOT NULL
        CHECK (code <> '' AND instr(code, '~') = 0),
    -- Коды предков и самого счета через '~'; поддерживается кодом приложения.
    full_code               TEXT    NOT NULL UNIQUE,
    name                    TEXT    NOT NULL
        CHECK (name <> ''),
    -- Удаление валюты удаляет ее торговый счет; остальные счета удаление валюты запрещают (триггер ниже),
    -- проводки по торговому счету - составной внешний ключ ledger_trans.
    currency_id             TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    -- Остаток в минимальных единицах валюты; поддерживается кодом приложения.
    balance                 INTEGER NOT NULL DEFAULT 0,
    account_kind_id         TEXT    NOT NULL
        REFERENCES account_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Признак "вести по контрагентам": 1 - да, 0 - нет, NULL - наследовать от ближайшего предка с заданным
    -- значением (если такого нет - "нет"). Действующее значение в БД не хранится.
    counterparty_required   INTEGER NULL
        CHECK (counterparty_required IN (0, 1)),
    -- Контрагент по умолчанию: подставляется в новую проводку при выборе счета; NULL - не задан.
    -- Действующее значение - собственное либо ближайшего предка с заданным (считается запросом).
    default_counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Виртуальный счет: в проводках не используется (триггеры ниже).
    is_virtual              INTEGER NOT NULL DEFAULT 0
        CHECK (is_virtual IN (0, 1)),
    CHECK (lft >= 1 AND rgt > lft AND level >= 0),
    -- Цель составного внешнего ключа ledger_trans (ledger_account_id, currency_id).
    UNIQUE (id, currency_id)
) STRICT;

CREATE INDEX ledger_accounts_lft_idx ON ledger_accounts (lft);
CREATE INDEX ledger_accounts_rgt_idx ON ledger_accounts (rgt);
CREATE INDEX ledger_accounts_currency_id_idx ON ledger_accounts (currency_id);
CREATE INDEX ledger_accounts_account_kind_id_idx ON ledger_accounts (account_kind_id);
CREATE INDEX ledger_accounts_default_counterparty_id_idx ON ledger_accounts (default_counterparty_id);
-- Не более одного торгового счета на валюту.
CREATE UNIQUE INDEX ledger_accounts_trading_uidx ON ledger_accounts (currency_id)
    WHERE account_kind_id = 'trading' AND is_virtual = 0;

-- Типы операций главной книги. Строки добавляются кодом (при создании БД и при открытии
-- существующей): названия зависят от языка БД. Порядок показа - sort_order с шагом 100.
CREATE TABLE ledger_operation (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Операции (заголовки): дата и время UTC, целое YYYYMMDDhhmmss; posted = 1 - операция проведена
-- и не меняется (защищено триггерами ниже).
CREATE TABLE ledger_batch (
    id                  INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    date_time           INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    notes               TEXT    NOT NULL DEFAULT '',
    ledger_operation_id TEXT    NOT NULL
        REFERENCES ledger_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    posted              INTEGER NOT NULL DEFAULT 0
        CHECK (posted IN (0, 1))
) STRICT;

CREATE INDEX ledger_batch_date_time_idx ON ledger_batch (date_time);
CREATE INDEX ledger_batch_ledger_operation_id_idx ON ledger_batch (ledger_operation_id);

-- Проводки операций. amount со знаком: дебет +, кредит -, в минимальных единицах валюты счета.
-- NULL в ledger_account_id - черновая строка без счета. Валюта строки всегда равна валюте счета
-- (составной внешний ключ), поэтому строка по счету запрещает удалять счет и его валюту, а валюту счета
-- можно сменить, только пока по нему нет строк.
CREATE TABLE ledger_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Контрагент проводки; NULL - не выбран (допустим и контрагент-группа).
    counterparty_id   INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта проводки; NULL только у строки без счета.
    currency_id       TEXT    NULL,
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX ledger_trans_ledger_batch_id_idx ON ledger_trans (ledger_batch_id);
CREATE INDEX ledger_trans_ledger_account_id_idx ON ledger_trans (ledger_account_id, currency_id);
CREATE INDEX ledger_trans_counterparty_id_idx ON ledger_trans (counterparty_id);
CREATE INDEX ledger_trans_currency_id_idx ON ledger_trans (currency_id);

-- Проведенную операцию нельзя менять: ни проводки, ни заголовок (кроме признака posted), ни удалять.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
  OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_delete BEFORE DELETE ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_delete BEFORE DELETE ON ledger_batch
WHEN OLD.posted = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted batch');
END;
-- +goose StatementEnd

-- Проведение (0 -> 1) и снятие проведения (1 -> 0) меняют только posted.
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_update BEFORE UPDATE ON ledger_batch
WHEN OLD.posted = 1
  AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.notes IS NOT OLD.notes
       OR NEW.ledger_operation_id IS NOT OLD.ledger_operation_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted batch');
END;
-- +goose StatementEnd

-- Виртуальный счет в проводках не используется.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_virtual_insert BEFORE INSERT ON ledger_trans
WHEN NEW.ledger_account_id IS NOT NULL
 AND (SELECT is_virtual FROM ledger_accounts WHERE id = NEW.ledger_account_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual account in a line');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_virtual_update BEFORE UPDATE OF ledger_account_id ON ledger_trans
WHEN NEW.ledger_account_id IS NOT NULL
 AND (SELECT is_virtual FROM ledger_accounts WHERE id = NEW.ledger_account_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual account in a line');
END;
-- +goose StatementEnd

-- Счет с проводками нельзя сделать виртуальным.
-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_virtual_update BEFORE UPDATE OF is_virtual ON ledger_accounts
WHEN NEW.is_virtual = 1 AND EXISTS (SELECT 1 FROM ledger_trans WHERE ledger_account_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account with lines virtual');
END;
-- +goose StatementEnd

-- Валюту можно удалить, только если из счетов на нее ссылается лишь ее торговый счет (он удаляется
-- каскадно); ссылки из settings и exchange_rates запрещают удаление внешними ключами.
-- +goose StatementBegin
CREATE TRIGGER currency_delete_accounts BEFORE DELETE ON currency
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE currency_id = OLD.id
             AND NOT (account_kind_id = 'trading' AND is_virtual = 0))
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a currency used by accounts');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER currency_delete_accounts;
DROP TRIGGER ledger_accounts_virtual_update;
DROP TRIGGER ledger_trans_virtual_update;
DROP TRIGGER ledger_trans_virtual_insert;
DROP TRIGGER ledger_batch_posted_update;
DROP TRIGGER ledger_batch_posted_delete;
DROP TRIGGER ledger_trans_posted_delete;
DROP TRIGGER ledger_trans_posted_update;
DROP TRIGGER ledger_trans_posted_insert;
DROP TABLE ledger_trans;
DROP TABLE ledger_batch;
DROP TABLE ledger_operation;
DROP TABLE ledger_accounts;
DROP TABLE counterparty;
DROP TABLE exchange_rates;
DROP TABLE account_kind;
DROP TABLE settings;
DROP TABLE currency;
