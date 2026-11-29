-- +goose Up
-- Схема БД: итоговые таблицы, индексы и триггеры (миграции 15-36 сведены в эту). Номер 36 совпадает с последней
-- сведенной миграцией: БД этой версии открывается без изменений, БД более ранних версий не поддерживаются и при
-- открытии отклоняются (UnsupportedSchemaError).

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

-- Типы операций главной книги. Строки добавляются кодом (при создании БД и при открытии
-- существующей): названия зависят от языка БД. Порядок показа - sort_order с шагом 100.
CREATE TABLE ledger_operation (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0,
    -- Признак автоматической операции: ее проводки создает и снимает только код приложения (разноска и отмена
    -- разноски бизнес-операции), обычное редактирование, снятие проведения и удаление запрещены (триггеры ниже).
    is_auto    INTEGER NOT NULL DEFAULT 0
        CHECK (is_auto IN (0, 1))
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

-- Места хранения. Строки по умолчанию добавляет код (название зависит от языка БД).
CREATE TABLE location (
    id   INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    code TEXT    NOT NULL UNIQUE
        CHECK (code <> '' AND instr(code, '~') = 0),
    name TEXT    NOT NULL UNIQUE
        CHECK (name <> ''),
    -- Счет склада: не виртуальный и не торговый; меняется, только пока у склада нет остатков.
    account_id INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Группы номенклатуры: вложенные множества (lft, rgt, level) на весь лес.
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
    -- Списывать в расходы при закупке (NULL - наследуется, без значения действует 0), счет расходов, счет дохода и
    -- счет себестоимости продаж группы (NULL - наследуется; не виртуальные и не торговые). Действующие значения
    -- вычисляет код.
    expense_on_purchase INTEGER NULL
        CHECK (expense_on_purchase IN (0, 1)),
    expense_account_id  INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    income_account_id   INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    cost_account_id     INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (lft >= 1 AND rgt > lft AND level >= 0)
) STRICT;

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

-- Обход защиты автоматических операций. Строка (id = 1) есть только внутри транзакции разноски и отмены
-- разноски: код вставляет ее в начале и удаляет в конце, триггеры ниже при ее наличии пропускают правки.
-- Таблица обычная (триггеры основной схемы не видят временных таблиц), строка не переживает фиксацию:
-- guard указывает на несуществующую строку через отложенный внешний ключ, и COMMIT с оставшейся строкой
-- отклоняется. Откат транзакции убирает строку сам.
CREATE TABLE ledger_auto_bypass (
    id    INTEGER NOT NULL PRIMARY KEY
        CHECK (id = 1),
    guard INTEGER NOT NULL DEFAULT 0
        REFERENCES ledger_auto_bypass (id) ON UPDATE RESTRICT ON DELETE RESTRICT
        DEFERRABLE INITIALLY DEFERRED
) STRICT;

-- Типы складских операций; структура как у ledger_operation. Порядок показа - sort_order с шагом 100.
CREATE TABLE invent_operation (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0,
    -- Знак количества и суммы строк (qty, amount) и суммы шапки (amount_sum) и его инверсия при записи и чтении:
    -- 'positive' - значения вводятся и хранятся неотрицательными как есть (поступление, перемещение);
    -- 'negative' - код вводит и показывает неотрицательные величины, а в БД они хранятся неположительными, то есть
    -- с инверсией знака при записи и чтении (списание); 'signed' - значения вводятся и хранятся со своим знаком, без
    -- инверсии (корректировка). Допустимые знаки проверяют триггеры ниже. Значение задает код при создании строки.
    sign_mode  TEXT    NOT NULL
        CHECK (sign_mode IN ('positive', 'negative', 'signed'))
) STRICT;

-- Вид договора: «Работа» (зарплата) и «Вклад». Порядок показа - sort_order с шагом 100.
CREATE TABLE contract_kind (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Состояние договора: черновик, открыт, закрыт. Переходы между состояниями проверяет код. Порядок показа - sort_order с шагом 100.
CREATE TABLE contract_state (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Операция договора: открыть, закрыть, изменение условий (все виды), выплата (работа), пополнение, снятие, начисление
-- процентов (вклад), получение кредита и платеж (кредит), прочий платеж (вклад и кредит). Порядок показа - sort_order с шагом 100.
CREATE TABLE contract_operation (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Допустимые операции вида договора.
CREATE TABLE contract_kind_operation (
    kind_id      TEXT NOT NULL
        REFERENCES contract_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    operation_id TEXT NOT NULL
        REFERENCES contract_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Тип операции главной книги, которым разносится операция договора; NULL - проводок не создает (открытие, закрытие).
    ledger_operation_id TEXT NULL
        REFERENCES ledger_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    PRIMARY KEY (kind_id, operation_id)
) STRICT;

-- Вид погашения тела кредита: 'equal' - равными долями, 'annuity' - аннуитет. Строки (название на языке БД) добавляет
-- код при создании и открытии БД. Порядок показа - sort_order с шагом 100.
CREATE TABLE contract_repayment_kind (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Операция договора (шапка). currency_id - копия валюты договора. Операции 'open', 'close' и 'amend' - шапки без строк,
-- счета и проводки главной книги (ledger_batch_id всегда NULL); остальные (выплата, пополнение, снятие, проценты, получение
-- кредита, платеж, прочий платеж) - шапки со строками. account_id - счет операции (у выплаты - счет выплаты, на черновике может
-- быть пуст; у операций вклада - счет-корреспондент; у операций кредита и прочего платежа - счет оплаты); счет и валюта связаны составным внешним ключом. posted - операция проведена; у операций со
-- строками posted = 1 тогда и только тогда, когда есть ledger_batch_id - операция главной книги, созданная разноской.
CREATE TABLE contract_batch (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    contract_id     INTEGER NOT NULL,
    kind_id         TEXT    NOT NULL,
    currency_id     TEXT    NOT NULL,
    operation_id    TEXT    NOT NULL,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    account_id      INTEGER NULL,
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    posted          INTEGER NOT NULL DEFAULT 0 CHECK (posted IN (0, 1)),
    CHECK (operation_id NOT IN ('open', 'close', 'amend') OR (account_id IS NULL AND ledger_batch_id IS NULL)),
    CHECK (operation_id IN ('open', 'close', 'amend') OR posted = (ledger_batch_id IS NOT NULL)),
    UNIQUE (id, currency_id),
    UNIQUE (id, operation_id),
    UNIQUE (id, kind_id, currency_id),
    FOREIGN KEY (contract_id, kind_id) REFERENCES contract_table (id, kind_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (contract_id, currency_id) REFERENCES contract_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (kind_id, operation_id) REFERENCES contract_kind_operation (kind_id, operation_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Расширение строки выплаты: вид начисления или удержания. Пока на запись есть ссылки, ее не удалить.
CREATE TABLE contract_salary_trans (
    trans_id          INTEGER NOT NULL PRIMARY KEY
        REFERENCES contract_trans (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    salary_account_id INTEGER NOT NULL
        REFERENCES contract_salary_account (id) ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Параметры договора вида «Вклад» (1:1 с договором). Ставка годовых - целое в сотых долях процента
-- (10,25 % = 1025), не меньше 0; capitalization - проценты капитализируются (0/1). Три счета обязательны, не виртуальные и не
-- торговые, в валюте договора (составные внешние ключи): deposit_account_id - счет вклада, interest_account_id - счет
-- дохода по процентам, payout_account_id - счет зачисления (проценты без капитализации, снятия). Вид и валюта - копии
-- значений договора, связанные с ним составными внешними ключами. Изменение условий проведенные операции не меняет:
-- счета копируются в строки операции при ее сохранении. Строки удаляются вместе с договором.
CREATE TABLE contract_deposit (
    contract_id         INTEGER NOT NULL PRIMARY KEY,
    kind_id             TEXT    NOT NULL DEFAULT 'deposit' CHECK (kind_id = 'deposit'),
    currency_id         TEXT    NOT NULL,
    rate                INTEGER NOT NULL CHECK (rate >= 0),
    capitalization      INTEGER NOT NULL CHECK (capitalization IN (0, 1)),
    deposit_account_id  INTEGER NOT NULL,
    interest_account_id INTEGER NOT NULL,
    payout_account_id   INTEGER NOT NULL,
    FOREIGN KEY (contract_id, kind_id) REFERENCES contract_table (id, kind_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (contract_id, currency_id) REFERENCES contract_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (deposit_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (interest_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (payout_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Правило периодичности напоминаний договора: что планировать (operation_id - операция вида договора, но не открытие,
-- не закрытие и не изменение условий) и когда. period_kind и смысл day_no: days - раз в day_no дней (отсчет от date_start договора), week - день
-- недели (1 - понедельник), month - день месяца, quarter - день квартала, half_year - день полугодия, year - день года;
-- диапазон day_no зависит от вида (CHECK). Для days допускается одна строка на (договор, операция). Правила удаляются
-- вместе с договором. Даты по правилам вычисляет код.
CREATE TABLE contract_remind_rule (
    id           INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    contract_id  INTEGER NOT NULL,
    kind_id      TEXT    NOT NULL,
    operation_id TEXT    NOT NULL CHECK (operation_id NOT IN ('open', 'close', 'amend')),
    period_kind  TEXT    NOT NULL,
    day_no       INTEGER NOT NULL,
    -- Диапазон уведомления: за сколько дней (0-366) до даты операции по правилу показывать ее в списке договоров;
    -- NULL - не показывать. Это не условие договора: меняется и после открытия.
    notify_days  INTEGER DEFAULT 3
        CHECK (notify_days IS NULL OR notify_days BETWEEN 0 AND 366),
    CHECK ((period_kind = 'days' AND day_no >= 1)
        OR (period_kind = 'week' AND day_no BETWEEN 1 AND 7)
        OR (period_kind = 'month' AND day_no BETWEEN 1 AND 31)
        OR (period_kind = 'quarter' AND day_no BETWEEN 1 AND 92)
        OR (period_kind = 'half_year' AND day_no BETWEEN 1 AND 184)
        OR (period_kind = 'year' AND day_no BETWEEN 1 AND 366)),
    UNIQUE (contract_id, operation_id, period_kind, day_no),
    FOREIGN KEY (contract_id, kind_id) REFERENCES contract_table (id, kind_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (kind_id, operation_id) REFERENCES contract_kind_operation (kind_id, operation_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Реквизиты договора вида «Работа» (1:1 с договором; строка есть у каждого такого договора). salary - оклад: чистая
-- сумма в месяц («на руки») в минимальных единицах валюты договора, не меньше 0, NULL - не задан; только для сведения, в
-- расчетах не участвует. income_account_id - счет доходов по договору (необязателен, не виртуальный и не торговый, в
-- валюте договора): подставляется в строку выплаты с видом-начислением, если счет строки не задан. Вид и валюта - копии
-- значений договора, связанные с ним составными внешними ключами. Строка удаляется вместе с договором.
CREATE TABLE contract_work (
    contract_id       INTEGER NOT NULL PRIMARY KEY,
    kind_id           TEXT    NOT NULL DEFAULT 'work' CHECK (kind_id = 'work'),
    currency_id       TEXT    NOT NULL,
    salary            INTEGER NULL CHECK (salary >= 0),
    income_account_id INTEGER NULL,
    FOREIGN KEY (contract_id, kind_id) REFERENCES contract_table (id, kind_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (contract_id, currency_id) REFERENCES contract_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (income_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Реквизиты договора вида «Кредит» (1:1 с договором). Ставка годовых - целое в сотых долях процента, не
-- меньше 0; amount - сумма кредита в минимальных единицах валюты договора, больше 0; payments_count - число платежей,
-- больше 0; repayment_kind_id - вид погашения тела. Три счета обязательны, не виртуальные и не торговые, в валюте
-- договора (составные внешние ключи): loan_account_id - счет кредита (обязательства; вид счета и его неизменность после
-- первой операции проверяет код), interest_account_id - счет расходов на проценты, payment_account_id - счет оплаты
-- (получение кредита и платежи). revolving = 1 - возобновляемая линия (кредитная карта, овердрафт): amount - лимит
-- долга, долг - остаток счета кредита по всем проведенным проводкам главной книги; ее счет кредита выделенный (не
-- используется другими договорами; проверяет код).
-- Периодичность платежей - правило напоминаний договора для операции 'payment'. Вид и валюта - копии значений договора,
-- связанные с ним составными внешними ключами. Строка удаляется вместе с договором.
CREATE TABLE contract_loan (
    contract_id         INTEGER NOT NULL PRIMARY KEY,
    kind_id             TEXT    NOT NULL DEFAULT 'loan' CHECK (kind_id = 'loan'),
    currency_id         TEXT    NOT NULL,
    rate                INTEGER NOT NULL CHECK (rate >= 0),
    amount              INTEGER NOT NULL CHECK (amount > 0),
    payments_count      INTEGER NOT NULL CHECK (payments_count > 0),
    repayment_kind_id   TEXT    NOT NULL
        REFERENCES contract_repayment_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    loan_account_id     INTEGER NOT NULL,
    interest_account_id INTEGER NOT NULL,
    payment_account_id  INTEGER NOT NULL,
    revolving           INTEGER NOT NULL DEFAULT 0 CHECK (revolving IN (0, 1)),
    FOREIGN KEY (contract_id, kind_id) REFERENCES contract_table (id, kind_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (contract_id, currency_id) REFERENCES contract_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (loan_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (interest_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (payment_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Изменение условий договора (операция 'amend'): общие для всех видов значения. new_date_end - новая дата окончания
-- (NULL - без окончания), вводит пользователь; old_date_end - дата окончания договора до проведения, записывается при
-- проведении и очищается при его отмене (смысл имеет только у проведенной операции). Связь с шапкой - составной внешний
-- ключ (batch_id, operation_id): строка есть только у операции 'amend'.
CREATE TABLE contract_amend (
    batch_id     INTEGER NOT NULL PRIMARY KEY,
    operation_id TEXT    NOT NULL DEFAULT 'amend' CHECK (operation_id = 'amend'),
    new_date_end INTEGER NULL CHECK (new_date_end BETWEEN 10000101 AND 99991231),
    old_date_end INTEGER NULL CHECK (old_date_end BETWEEN 10000101 AND 99991231),
    FOREIGN KEY (batch_id, operation_id) REFERENCES contract_batch (id, operation_id)
        ON UPDATE RESTRICT ON DELETE CASCADE
) STRICT;

-- Изменение условий договора вида «Вклад»: пары «новое / прежнее» ставки, капитализации, счета дохода по
-- процентам и счета зачисления. Новые значения обязательны; прежние заданы все вместе (у проведенной операции) или все
-- пусты. Счета - в валюте договора (составные внешние ключи), новые не виртуальные и не торговые (триггеры).
CREATE TABLE contract_deposit_amend (
    batch_id                INTEGER NOT NULL PRIMARY KEY
        REFERENCES contract_amend (batch_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    kind_id                 TEXT    NOT NULL DEFAULT 'deposit' CHECK (kind_id = 'deposit'),
    currency_id             TEXT    NOT NULL,
    new_rate                INTEGER NOT NULL CHECK (new_rate >= 0),
    old_rate                INTEGER NULL CHECK (old_rate >= 0),
    new_capitalization      INTEGER NOT NULL CHECK (new_capitalization IN (0, 1)),
    old_capitalization      INTEGER NULL CHECK (old_capitalization IN (0, 1)),
    new_interest_account_id INTEGER NOT NULL,
    old_interest_account_id INTEGER NULL,
    new_payout_account_id   INTEGER NOT NULL,
    old_payout_account_id   INTEGER NULL,
    CHECK ((old_rate IS NULL) = (old_capitalization IS NULL)
       AND (old_rate IS NULL) = (old_interest_account_id IS NULL)
       AND (old_rate IS NULL) = (old_payout_account_id IS NULL)),
    FOREIGN KEY (batch_id, kind_id, currency_id) REFERENCES contract_batch (id, kind_id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (new_interest_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (old_interest_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (new_payout_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (old_payout_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Изменение условий договора вида «Работа»: пары «новое / прежнее» оклада и счета доходов (оба необязательны, NULL - не
-- задан; прежние значения имеют смысл только у проведенной операции). Счета - в валюте договора, новый не виртуальный
-- и не торговый (триггеры).
CREATE TABLE contract_work_amend (
    batch_id              INTEGER NOT NULL PRIMARY KEY
        REFERENCES contract_amend (batch_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    kind_id               TEXT    NOT NULL DEFAULT 'work' CHECK (kind_id = 'work'),
    currency_id           TEXT    NOT NULL,
    new_salary            INTEGER NULL CHECK (new_salary >= 0),
    old_salary            INTEGER NULL CHECK (old_salary >= 0),
    new_income_account_id INTEGER NULL,
    old_income_account_id INTEGER NULL,
    FOREIGN KEY (batch_id, kind_id, currency_id) REFERENCES contract_batch (id, kind_id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (new_income_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (old_income_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Изменение условий договора вида «Кредит»: пары «новое / прежнее» ставки, суммы, числа платежей, вида
-- погашения, счета расходов на проценты, счета оплаты и периодичности платежей (вид периода и число - как в
-- contract_remind_rule). Новые значения обязательны; прежние заданы все вместе (у проведенной операции) или все пусты.
-- Счета - в валюте договора (составные внешние ключи), новые не виртуальные и не торговые (триггеры).
CREATE TABLE contract_loan_amend (
    batch_id                INTEGER NOT NULL PRIMARY KEY
        REFERENCES contract_amend (batch_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    kind_id                 TEXT    NOT NULL DEFAULT 'loan' CHECK (kind_id = 'loan'),
    currency_id             TEXT    NOT NULL,
    new_rate                INTEGER NOT NULL CHECK (new_rate >= 0),
    old_rate                INTEGER NULL CHECK (old_rate >= 0),
    new_amount              INTEGER NOT NULL CHECK (new_amount > 0),
    old_amount              INTEGER NULL CHECK (old_amount > 0),
    new_payments_count      INTEGER NOT NULL CHECK (new_payments_count > 0),
    old_payments_count      INTEGER NULL CHECK (old_payments_count > 0),
    new_repayment_kind_id   TEXT    NOT NULL
        REFERENCES contract_repayment_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    old_repayment_kind_id   TEXT    NULL
        REFERENCES contract_repayment_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    new_interest_account_id INTEGER NOT NULL,
    old_interest_account_id INTEGER NULL,
    new_payment_account_id  INTEGER NOT NULL,
    old_payment_account_id  INTEGER NULL,
    new_period_kind         TEXT    NOT NULL,
    new_day_no              INTEGER NOT NULL,
    old_period_kind         TEXT    NULL,
    old_day_no              INTEGER NULL,
    CHECK ((new_period_kind = 'days' AND new_day_no >= 1)
        OR (new_period_kind = 'week' AND new_day_no BETWEEN 1 AND 7)
        OR (new_period_kind = 'month' AND new_day_no BETWEEN 1 AND 31)
        OR (new_period_kind = 'quarter' AND new_day_no BETWEEN 1 AND 92)
        OR (new_period_kind = 'half_year' AND new_day_no BETWEEN 1 AND 184)
        OR (new_period_kind = 'year' AND new_day_no BETWEEN 1 AND 366)),
    CHECK (old_period_kind IS NULL
        OR (old_period_kind = 'days' AND old_day_no >= 1)
        OR (old_period_kind = 'week' AND old_day_no BETWEEN 1 AND 7)
        OR (old_period_kind = 'month' AND old_day_no BETWEEN 1 AND 31)
        OR (old_period_kind = 'quarter' AND old_day_no BETWEEN 1 AND 92)
        OR (old_period_kind = 'half_year' AND old_day_no BETWEEN 1 AND 184)
        OR (old_period_kind = 'year' AND old_day_no BETWEEN 1 AND 366)),
    CHECK ((old_rate IS NULL) = (old_amount IS NULL)
       AND (old_rate IS NULL) = (old_payments_count IS NULL)
       AND (old_rate IS NULL) = (old_repayment_kind_id IS NULL)
       AND (old_rate IS NULL) = (old_interest_account_id IS NULL)
       AND (old_rate IS NULL) = (old_payment_account_id IS NULL)
       AND (old_rate IS NULL) = (old_period_kind IS NULL)
       AND (old_rate IS NULL) = (old_day_no IS NULL)),
    FOREIGN KEY (batch_id, kind_id, currency_id) REFERENCES contract_batch (id, kind_id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (new_interest_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (old_interest_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (new_payment_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (old_payment_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Шапка документа: счет движения и его валюта (= валюта документа), связанные составным внешним ключом.
-- ledger_batch_id - операция главной книги, созданная разноской; NULL - документ не разнесен.
CREATE TABLE account_movement_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    account_id      INTEGER NOT NULL,
    currency_id     TEXT    NOT NULL,
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Цель составного внешнего ключа строк (account_movement_trans.batch_id, currency_id).
    UNIQUE (id, currency_id)
) STRICT;

-- Выполненные закрытия.
CREATE TABLE period_close (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Местная дата закрытия, целое YYYYMMDD.
    close_date      INTEGER NOT NULL UNIQUE
        CHECK (close_date BETWEEN 10000101 AND 99991231),
    -- Проведенная операция закрытия; ее date_time - граница запрета изменений.
    ledger_batch_id INTEGER NOT NULL UNIQUE
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Момент выполнения закрытия в UTC, целое YYYYMMDDhhmmss.
    created_at      INTEGER NOT NULL,
    note            TEXT    NOT NULL DEFAULT ''
) STRICT;

-- Счета итога закрытия (как «Закрыть книгу» GnuCash): доходов и расходов (может быть один счет); суммы каждой валюты
-- закрытие проводит на субсчета валют этих счетов (создает их само). Единственная строка (id = 1); NULL - не задан.
-- Счет - вида equity (триггеры ниже), может быть виртуальным и в любой валюте.
CREATE TABLE period_close_setting (
    id                 INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
    income_account_id  INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    expense_account_id INTEGER NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE item_stocks (
    item_id     INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    location_id INTEGER NOT NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Количество и стоимость в валюте счета склада.
    qty         INTEGER NOT NULL
        CHECK (qty >= 0),
    amount      INTEGER NOT NULL
        CHECK (amount >= 0),
    PRIMARY KEY (item_id, location_id),
    CHECK (NOT (qty = 0 AND amount > 0))
) STRICT;

-- purch_line: без счета строки.
CREATE TABLE purch_line (
    id             INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    purch_table_id INTEGER NOT NULL
        REFERENCES purch_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id        INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty            INTEGER NOT NULL
        CHECK (qty >= 0),
    -- Сумма строки в валюте счета шапки.
    amount         INTEGER NOT NULL DEFAULT 0
        CHECK (amount >= 0),
    expensed       INTEGER NOT NULL DEFAULT 0
        CHECK (expensed IN (0, 1))
) STRICT;

-- sales_line: без счета строки.
CREATE TABLE sales_line (
    id             INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    sales_table_id INTEGER NOT NULL
        REFERENCES sales_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id        INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty            INTEGER NOT NULL
        CHECK (qty >= 0),
    -- Выручка в валюте счета шапки.
    amount         INTEGER NOT NULL DEFAULT 0
        CHECK (amount >= 0),
    -- Себестоимость товара в валюте счета склада: вычисляется разноской, до разноски и у услуги 0.
    cost           INTEGER NOT NULL DEFAULT 0
        CHECK (cost >= 0)
) STRICT;

-- invent_trans: без счета строки.
CREATE TABLE invent_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    invent_journal_id INTEGER NOT NULL
        REFERENCES invent_journal (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    item_id           INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL,
    -- Сумма строки в валюте журнала.
    amount            INTEGER NOT NULL DEFAULT 0,
    CHECK (NOT ((qty > 0 AND amount < 0) OR (qty < 0 AND amount > 0)))
) STRICT;

-- Сохраненные параметры отчетов: по строке на отчет, параметры - плоский JSON-объект "ключ: значение" с кодами
-- (id, даты числами YYYYMMDD[hhmmss], флаги), а не с представлением. Данные других таблиц не меняются.
CREATE TABLE report_params (
    report TEXT NOT NULL PRIMARY KEY CHECK (report <> ''),
    params TEXT NOT NULL CHECK (json_valid(params) AND json_type(params) = 'object')
) STRICT;

-- Реквизиты договора вида «С поставщиком» (1:1 с договором). Счета обязательны, не виртуальные и не торговые, в валюте
-- договора (составные внешние ключи): balance_account_id - счет баланса (расчеты с поставщиком; вид счета и его
-- неизменность при операциях проверяет код), expense_account_id - счет издержек (расходы услуг и товаров «сразу в
-- расход», счет расхода прочего платежа по умолчанию). location_id - склад получения по умолчанию (NULL - не задан;
-- валюту его счета проверяет код). Вид и валюта - копии значений договора. Строка удаляется вместе с договором.
CREATE TABLE contract_vendor (
    contract_id        INTEGER NOT NULL PRIMARY KEY,
    kind_id            TEXT    NOT NULL DEFAULT 'vendor' CHECK (kind_id = 'vendor'),
    currency_id        TEXT    NOT NULL,
    balance_account_id INTEGER NOT NULL,
    expense_account_id INTEGER NOT NULL,
    location_id        INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (contract_id, kind_id) REFERENCES contract_table (id, kind_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (contract_id, currency_id) REFERENCES contract_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (balance_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (expense_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Строка шаблона поставки (по порядку line_no): номенклатура, количество и сумма не меньше 0, expensed - товар сразу
-- списывается в расход (у услуги - нет, триггер). Строки удаляются вместе с реквизитами.
CREATE TABLE contract_vendor_template (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    contract_id INTEGER NOT NULL
        REFERENCES contract_vendor (contract_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    line_no     INTEGER NOT NULL CHECK (line_no >= 0),
    item_id     INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty         INTEGER NOT NULL CHECK (qty >= 0),
    amount      INTEGER NOT NULL CHECK (amount >= 0),
    expensed    INTEGER NOT NULL DEFAULT 0 CHECK (expensed IN (0, 1)),
    UNIQUE (contract_id, line_no)
) STRICT;

-- Склад получения поставки (1:1 с операцией 'delivery'; NULL - не выбран: допустимо, если в строках нет товара).
-- Строка удаляется вместе с операцией.
CREATE TABLE contract_vendor_delivery (
    batch_id     INTEGER NOT NULL PRIMARY KEY,
    operation_id TEXT    NOT NULL DEFAULT 'delivery' CHECK (operation_id = 'delivery'),
    location_id  INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (batch_id, operation_id) REFERENCES contract_batch (id, operation_id)
        ON UPDATE RESTRICT ON DELETE CASCADE
) STRICT;

-- Строка поставки (по порядку line_no): как строка шаблона. Строки удаляются вместе с операцией.
CREATE TABLE contract_vendor_line (
    id       INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id INTEGER NOT NULL
        REFERENCES contract_vendor_delivery (batch_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    line_no  INTEGER NOT NULL CHECK (line_no >= 0),
    item_id  INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty      INTEGER NOT NULL CHECK (qty >= 0),
    amount   INTEGER NOT NULL CHECK (amount >= 0),
    expensed INTEGER NOT NULL DEFAULT 0 CHECK (expensed IN (0, 1)),
    UNIQUE (batch_id, line_no)
) STRICT;

-- Изменение условий договора вида «С поставщиком»: пары «новое / прежнее» счета издержек и склада получения (строки
-- шаблона - в contract_vendor_amend_line). Новый счет обязателен; прежние значения записывает проведение: признак их
-- наличия - old_expense_account_id (прежний склад может быть не задан). Счета - в валюте договора, новый не
-- виртуальный и не торговый (триггеры).
CREATE TABLE contract_vendor_amend (
    batch_id               INTEGER NOT NULL PRIMARY KEY
        REFERENCES contract_amend (batch_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    kind_id                TEXT    NOT NULL DEFAULT 'vendor' CHECK (kind_id = 'vendor'),
    currency_id            TEXT    NOT NULL,
    new_expense_account_id INTEGER NOT NULL,
    old_expense_account_id INTEGER NULL,
    new_location_id        INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    old_location_id        INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (old_location_id IS NULL OR old_expense_account_id IS NOT NULL),
    FOREIGN KEY (batch_id, kind_id, currency_id) REFERENCES contract_batch (id, kind_id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (new_expense_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (old_expense_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

-- Строка шаблона поставки изменения условий: side 'new' - новый шаблон (вводит пользователь), 'old' - шаблон договора до
-- проведения (записывает проведение, удаляет его отмена). Поля - как в contract_vendor_template.
CREATE TABLE contract_vendor_amend_line (
    id       INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id INTEGER NOT NULL
        REFERENCES contract_vendor_amend (batch_id) ON UPDATE RESTRICT ON DELETE CASCADE,
    side     TEXT    NOT NULL CHECK (side IN ('new', 'old')),
    line_no  INTEGER NOT NULL CHECK (line_no >= 0),
    item_id  INTEGER NOT NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty      INTEGER NOT NULL CHECK (qty >= 0),
    amount   INTEGER NOT NULL CHECK (amount >= 0),
    expensed INTEGER NOT NULL DEFAULT 0 CHECK (expensed IN (0, 1)),
    UNIQUE (batch_id, side, line_no)
) STRICT;

-- Аналитики: произвольные виды аналитического учета. sort_order - приоритет (чем меньше, тем выше); порядок показа -
-- sort_order, id. Новая аналитика получает max(sort_order) + 100 (код приложения).
CREATE TABLE analytic_table (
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
        REFERENCES analytic_table (id) ON UPDATE RESTRICT ON DELETE CASCADE,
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
    -- Набор аналитик по умолчанию: подставляется в новую проводку при выборе счета; NULL - не задан.
    -- Действующее значение - собственное либо ближайшего предка с заданным (считается запросом).
    default_analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Виртуальный счет: в проводках не используется (триггеры ниже).
    is_virtual              INTEGER NOT NULL DEFAULT 0
        CHECK (is_virtual IN (0, 1)),
    -- Признак "денежный счет": NULL - наследуется от ближайшего предка с заданным значением (нет такого - "нет").
    -- Действующее значение считает запрос.
    money_account           INTEGER NULL
        CHECK (money_account IN (0, 1)),
    CHECK (lft >= 1 AND rgt > lft AND level >= 0),
    -- Цель составного внешнего ключа ledger_trans (ledger_account_id, currency_id).
    UNIQUE (id, currency_id)
) STRICT;

CREATE TABLE ledger_trans (
    id                INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    ledger_batch_id   INTEGER NOT NULL
        REFERENCES ledger_batch (id) ON DELETE CASCADE,
    ledger_account_id INTEGER NULL,
    amount            INTEGER NOT NULL DEFAULT 0,
    -- Набор аналитик проводки; NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта проводки; NULL только у строки без счета.
    currency_id       TEXT    NULL,
    -- Склад, номенклатура и количество строки: количество со знаком суммы (приход положителен, расход
    -- отрицателен); 0 - без движения количества (переоценка).
    location_id       INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    item_id           INTEGER NULL
        REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    qty               INTEGER NOT NULL DEFAULT 0,
    -- Примечание проводки.
    note              TEXT    NOT NULL DEFAULT '',
    CHECK ((ledger_account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (ledger_account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE exchange_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    -- Набор аналитик обмена (ставится во все проводки операции); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    note            TEXT    NOT NULL DEFAULT '',
    -- Операция главной книги; NULL - не разнесена. Ставится и снимается только разноской и ее отменой.
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    from_account_id INTEGER NOT NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    from_amount     INTEGER NOT NULL
        CHECK (from_amount > 0),
    to_account_id   INTEGER NOT NULL
        REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_amount       INTEGER NOT NULL
        CHECK (to_amount > 0),
    CHECK (from_account_id <> to_account_id)
) STRICT;

CREATE TABLE invent_journal (
    id                  INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time           INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note                TEXT    NOT NULL DEFAULT '',
    invent_operation_id TEXT    NOT NULL
        REFERENCES invent_operation (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Набор аналитик журнала (ставится во все проводки разноски); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Места хранения: источник и получатель; NULL - не используется или не выбрано.
    from_location_id    INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    to_location_id      INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счета и их валюты: не виртуальные и не торговые (триггеры ниже); NULL - не используется или не выбран.
    from_account_id     INTEGER NULL,
    from_currency_id    TEXT    NULL,
    to_account_id       INTEGER NULL,
    to_currency_id      TEXT    NULL,
    -- Сумма шапки в валюте парного счета.
    -- Знак зависит от sign_mode типа операции (триггеры ниже).
    amount_sum          INTEGER NOT NULL DEFAULT 0,
    -- Операция главной книги; NULL - не разнесен. Ставится и снимается только разноской и ее отменой.
    ledger_batch_id     INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Валюта журнала (валюта сумм строк); NULL - определяется складом.
    currency_id         TEXT    NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK ((from_account_id IS NULL) = (from_currency_id IS NULL)),
    CHECK ((to_account_id IS NULL) = (to_currency_id IS NULL)),
    FOREIGN KEY (from_account_id, from_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (to_account_id, to_currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE purch_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    -- Набор аналитик закупки (поставщик и др.; ставится во все проводки); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Склад (место хранения); NULL - не выбран.
    location_id     INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет расчетов и его валюта: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    account_id      INTEGER NULL,
    currency_id     TEXT    NULL,
    amount_sum      INTEGER NOT NULL DEFAULT 0
        CHECK (amount_sum >= 0),
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Сумма документа в валюте счета склада.
    location_amount INTEGER NOT NULL DEFAULT 0
        CHECK (location_amount >= 0),
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE sales_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Дата и время в UTC, целое YYYYMMDDhhmmss (как ledger_batch.date_time).
    date_time       INTEGER NOT NULL
        DEFAULT (CAST(strftime('%Y%m%d%H%M%S', 'now') AS INTEGER)),
    note            TEXT    NOT NULL DEFAULT '',
    -- Набор аналитик продажи (покупатель и др.; ставится во все проводки); NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Склад (место хранения); NULL - не выбран.
    location_id     INTEGER NULL
        REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Счет расчетов и его валюта: не виртуальный и не торговый (триггеры ниже); NULL - не выбран.
    account_id      INTEGER NULL,
    currency_id     TEXT    NULL,
    amount_sum      INTEGER NOT NULL DEFAULT 0
        CHECK (amount_sum >= 0),
    ledger_batch_id INTEGER NULL
        REFERENCES ledger_batch (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    -- Сумма документа в валюте счета склада.
    location_amount INTEGER NOT NULL DEFAULT 0
        CHECK (location_amount >= 0),
    CHECK ((account_id IS NULL) = (currency_id IS NULL)),
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE contract_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    -- Набор аналитик договора (контрагент и др.).
    analytic_set_id INTEGER NOT NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    kind_id         TEXT    NOT NULL
        REFERENCES contract_kind (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    state_id        TEXT    NOT NULL DEFAULT 'draft'
        REFERENCES contract_state (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    currency_id     TEXT    NOT NULL
        REFERENCES currency (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    date_start      INTEGER NULL CHECK (date_start BETWEEN 10000101 AND 99991231),
    date_end        INTEGER NULL CHECK (date_end BETWEEN 10000101 AND 99991231),
    note            TEXT    NOT NULL DEFAULT '',
    UNIQUE (id, kind_id),
    UNIQUE (id, currency_id)
) STRICT;

CREATE TABLE contract_trans (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id    INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    account_id  INTEGER NOT NULL,
    -- Набор аналитик строки, выбранный при сохранении (заданный в строке, иначе набор вида начисления,
    -- иначе набор договора); ставится в проводки строки. NULL - не задан.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    amount      INTEGER NOT NULL CHECK (amount <> 0),
    line_no     INTEGER NOT NULL CHECK (line_no >= 0),
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES contract_batch (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE contract_salary_account (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE CHECK (name <> ''),
    account_id  INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    direction   TEXT    NOT NULL CHECK (direction IN ('accrual', 'deduction')),
    -- Набор аналитик по умолчанию для строк выплаты; NULL - не задан (берется набор договора).
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE TABLE account_movement_trans (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id        INTEGER NOT NULL,
    line_no         INTEGER NOT NULL
        CHECK (line_no >= 1),
    account_id      INTEGER NULL,
    currency_id     TEXT    NOT NULL,
    amount          INTEGER NOT NULL
        CHECK (amount <> 0),
    -- Набор аналитик строки (ставится в обе проводки пары); NULL - не выбран.
    analytic_set_id INTEGER NULL
        REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    note            TEXT    NOT NULL DEFAULT '',
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES account_movement_table (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE UNIQUE INDEX account_kind_sort_order_uidx ON account_kind (sort_order);
CREATE INDEX account_movement_table_date_time_idx ON account_movement_table (date_time);
CREATE INDEX account_movement_table_account_id_idx ON account_movement_table (account_id, currency_id);
CREATE INDEX account_movement_table_currency_id_idx ON account_movement_table (currency_id);
-- Операция главной книги принадлежит не более чем одному документу.
CREATE UNIQUE INDEX account_movement_table_ledger_batch_id_uidx ON account_movement_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
-- Индексы и триггеры account_movement_trans.
CREATE INDEX account_movement_trans_account_id_idx ON account_movement_trans (account_id, currency_id);
CREATE INDEX account_movement_trans_analytic_set_id_idx ON account_movement_trans (analytic_set_id);
CREATE INDEX account_movement_trans_batch_id_idx ON account_movement_trans (batch_id, currency_id);
CREATE INDEX account_movement_trans_currency_id_idx ON account_movement_trans (currency_id);
CREATE INDEX analytic_set_item_analytic_idx ON analytic_set_item (analytic_id, value_id);
CREATE INDEX analytic_set_item_value_idx ON analytic_set_item (value_id);
CREATE INDEX analytic_value_analytic_idx ON analytic_value (analytic_id, lft);
CREATE INDEX analytic_value_lft_idx ON analytic_value (lft);
CREATE INDEX analytic_value_rgt_idx ON analytic_value (rgt);
CREATE INDEX contract_batch_contract_id_idx ON contract_batch (contract_id);
CREATE INDEX contract_batch_date_time_idx ON contract_batch (date_time);
CREATE INDEX contract_batch_kind_operation_idx ON contract_batch (kind_id, operation_id);
CREATE INDEX contract_batch_account_id_idx ON contract_batch (account_id);
CREATE INDEX contract_batch_currency_id_idx ON contract_batch (currency_id);
-- Операция главной книги принадлежит не более чем одной операции договора.
CREATE UNIQUE INDEX contract_batch_ledger_batch_id_uidx ON contract_batch (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX contract_deposit_deposit_account_id_idx ON contract_deposit (deposit_account_id);
CREATE INDEX contract_deposit_interest_account_id_idx ON contract_deposit (interest_account_id);
CREATE INDEX contract_deposit_payout_account_id_idx ON contract_deposit (payout_account_id);
CREATE INDEX contract_deposit_currency_id_idx ON contract_deposit (currency_id);
CREATE INDEX contract_deposit_amend_currency_id_idx ON contract_deposit_amend (currency_id);
CREATE INDEX contract_deposit_amend_new_interest_account_id_idx ON contract_deposit_amend (new_interest_account_id);
CREATE INDEX contract_deposit_amend_old_interest_account_id_idx ON contract_deposit_amend (old_interest_account_id);
CREATE INDEX contract_deposit_amend_new_payout_account_id_idx ON contract_deposit_amend (new_payout_account_id);
CREATE INDEX contract_deposit_amend_old_payout_account_id_idx ON contract_deposit_amend (old_payout_account_id);
CREATE UNIQUE INDEX contract_kind_sort_order_uidx ON contract_kind (sort_order);
CREATE INDEX contract_kind_operation_operation_id_idx ON contract_kind_operation (operation_id);
CREATE INDEX contract_kind_operation_ledger_operation_id_idx ON contract_kind_operation (ledger_operation_id);
CREATE INDEX contract_loan_currency_id_idx ON contract_loan (currency_id);
CREATE INDEX contract_loan_repayment_kind_id_idx ON contract_loan (repayment_kind_id);
CREATE INDEX contract_loan_loan_account_id_idx ON contract_loan (loan_account_id);
CREATE INDEX contract_loan_interest_account_id_idx ON contract_loan (interest_account_id);
CREATE INDEX contract_loan_payment_account_id_idx ON contract_loan (payment_account_id);
CREATE INDEX contract_loan_amend_currency_id_idx ON contract_loan_amend (currency_id);
CREATE INDEX contract_loan_amend_new_repayment_kind_id_idx ON contract_loan_amend (new_repayment_kind_id);
CREATE INDEX contract_loan_amend_old_repayment_kind_id_idx ON contract_loan_amend (old_repayment_kind_id);
CREATE INDEX contract_loan_amend_new_interest_account_id_idx ON contract_loan_amend (new_interest_account_id);
CREATE INDEX contract_loan_amend_old_interest_account_id_idx ON contract_loan_amend (old_interest_account_id);
CREATE INDEX contract_loan_amend_new_payment_account_id_idx ON contract_loan_amend (new_payment_account_id);
CREATE INDEX contract_loan_amend_old_payment_account_id_idx ON contract_loan_amend (old_payment_account_id);
CREATE UNIQUE INDEX contract_operation_sort_order_uidx ON contract_operation (sort_order);
CREATE INDEX contract_remind_rule_kind_operation_idx ON contract_remind_rule (kind_id, operation_id);
-- Правило days - одно на договор и операцию.
CREATE UNIQUE INDEX contract_remind_rule_days_uidx ON contract_remind_rule (contract_id, operation_id)
    WHERE period_kind = 'days';
CREATE UNIQUE INDEX contract_repayment_kind_sort_order_uidx ON contract_repayment_kind (sort_order);
-- Индексы и триггеры contract_salary_account.
CREATE INDEX contract_salary_account_account_id_idx ON contract_salary_account (account_id);
CREATE INDEX contract_salary_account_analytic_set_id_idx ON contract_salary_account (analytic_set_id);
CREATE INDEX contract_salary_account_currency_id_idx ON contract_salary_account (currency_id);
CREATE INDEX contract_salary_trans_salary_account_id_idx ON contract_salary_trans (salary_account_id);
CREATE UNIQUE INDEX contract_state_sort_order_uidx ON contract_state (sort_order);
-- Индексы и триггеры contract_table.
CREATE INDEX contract_table_analytic_set_id_idx ON contract_table (analytic_set_id);
CREATE INDEX contract_table_currency_id_idx ON contract_table (currency_id);
CREATE INDEX contract_table_kind_id_idx ON contract_table (kind_id);
CREATE INDEX contract_table_state_id_idx ON contract_table (state_id);
-- Индексы и триггеры contract_trans.
CREATE INDEX contract_trans_account_id_idx ON contract_trans (account_id);
CREATE INDEX contract_trans_analytic_set_id_idx ON contract_trans (analytic_set_id);
CREATE INDEX contract_trans_currency_id_idx ON contract_trans (currency_id);
CREATE INDEX contract_vendor_currency_id_idx ON contract_vendor (currency_id);
CREATE INDEX contract_vendor_balance_account_id_idx ON contract_vendor (balance_account_id);
CREATE INDEX contract_vendor_expense_account_id_idx ON contract_vendor (expense_account_id);
CREATE INDEX contract_vendor_location_id_idx ON contract_vendor (location_id);
CREATE INDEX contract_vendor_amend_currency_id_idx ON contract_vendor_amend (currency_id);
CREATE INDEX contract_vendor_amend_new_expense_account_id_idx ON contract_vendor_amend (new_expense_account_id);
CREATE INDEX contract_vendor_amend_old_expense_account_id_idx ON contract_vendor_amend (old_expense_account_id);
CREATE INDEX contract_vendor_amend_new_location_id_idx ON contract_vendor_amend (new_location_id);
CREATE INDEX contract_vendor_amend_old_location_id_idx ON contract_vendor_amend (old_location_id);
CREATE INDEX contract_vendor_amend_line_item_id_idx ON contract_vendor_amend_line (item_id);
CREATE INDEX contract_vendor_delivery_location_id_idx ON contract_vendor_delivery (location_id);
CREATE INDEX contract_vendor_line_item_id_idx ON contract_vendor_line (item_id);
CREATE INDEX contract_vendor_template_item_id_idx ON contract_vendor_template (item_id);
CREATE INDEX contract_work_income_account_id_idx ON contract_work (income_account_id);
CREATE INDEX contract_work_currency_id_idx ON contract_work (currency_id);
CREATE INDEX contract_work_amend_currency_id_idx ON contract_work_amend (currency_id);
CREATE INDEX contract_work_amend_new_income_account_id_idx ON contract_work_amend (new_income_account_id);
CREATE INDEX contract_work_amend_old_income_account_id_idx ON contract_work_amend (old_income_account_id);
CREATE INDEX exchange_rates_from_currency_id_idx ON exchange_rates (from_currency_id);
CREATE INDEX exchange_rates_to_currency_id_idx ON exchange_rates (to_currency_id);
-- Поиск курса пары на дату (последний курс from -> to с date_time <= момента) идет по составному индексу (пара, дата).
-- Данные не меняются.
CREATE INDEX exchange_rates_pair_date_idx ON exchange_rates (from_currency_id, to_currency_id, date_time);
-- Индексы и триггеры exchange_table.
CREATE INDEX exchange_table_analytic_set_id_idx ON exchange_table (analytic_set_id);
CREATE INDEX exchange_table_date_time_idx ON exchange_table (date_time);
CREATE INDEX exchange_table_from_account_id_idx ON exchange_table (from_account_id);
CREATE UNIQUE INDEX exchange_table_ledger_batch_id_uidx ON exchange_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX exchange_table_to_account_id_idx ON exchange_table (to_account_id);
-- Индексы и триггеры invent_journal.
CREATE INDEX invent_journal_analytic_set_id_idx ON invent_journal (analytic_set_id);
CREATE INDEX invent_journal_currency_id_idx ON invent_journal (currency_id);
CREATE INDEX invent_journal_date_time_idx ON invent_journal (date_time);
CREATE INDEX invent_journal_from_account_id_idx ON invent_journal (from_account_id);
CREATE INDEX invent_journal_from_currency_id_idx ON invent_journal (from_currency_id);
CREATE INDEX invent_journal_from_location_id_idx ON invent_journal (from_location_id);
CREATE INDEX invent_journal_invent_operation_id_idx ON invent_journal (invent_operation_id);
CREATE UNIQUE INDEX invent_journal_ledger_batch_id_uidx ON invent_journal (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX invent_journal_to_account_id_idx ON invent_journal (to_account_id);
CREATE INDEX invent_journal_to_currency_id_idx ON invent_journal (to_currency_id);
CREATE INDEX invent_journal_to_location_id_idx ON invent_journal (to_location_id);
CREATE UNIQUE INDEX invent_operation_sort_order_uidx ON invent_operation (sort_order);
CREATE INDEX invent_trans_invent_journal_id_idx ON invent_trans (invent_journal_id);
CREATE INDEX invent_trans_item_id_idx ON invent_trans (item_id);
CREATE INDEX item_item_type_id_idx ON item (item_type_id);
CREATE INDEX item_unit_id_idx ON item (unit_id);
CREATE INDEX item_group_lft_idx ON item_group (lft);
CREATE INDEX item_group_rgt_idx ON item_group (rgt);
CREATE INDEX item_group_expense_account_id_idx ON item_group (expense_account_id);
CREATE INDEX item_group_income_account_id_idx ON item_group (income_account_id);
CREATE INDEX item_group_cost_account_id_idx ON item_group (cost_account_id);
CREATE INDEX item_stocks_location_id_idx ON item_stocks (location_id);
CREATE UNIQUE INDEX item_type_sort_order_uidx ON item_type (sort_order);
-- Индексы и триггеры ledger_accounts.
CREATE INDEX ledger_accounts_account_kind_id_idx ON ledger_accounts (account_kind_id);
CREATE INDEX ledger_accounts_currency_id_idx ON ledger_accounts (currency_id);
CREATE INDEX ledger_accounts_default_analytic_set_id_idx ON ledger_accounts (default_analytic_set_id);
CREATE INDEX ledger_accounts_lft_idx ON ledger_accounts (lft);
CREATE INDEX ledger_accounts_rgt_idx ON ledger_accounts (rgt);
CREATE UNIQUE INDEX ledger_accounts_trading_uidx ON ledger_accounts (currency_id)
    WHERE account_kind_id = 'trading' AND is_virtual = 0;
CREATE INDEX ledger_batch_date_time_idx ON ledger_batch (date_time);
CREATE INDEX ledger_batch_ledger_operation_id_idx ON ledger_batch (ledger_operation_id);
CREATE UNIQUE INDEX ledger_operation_sort_order_uidx ON ledger_operation (sort_order);
-- Индексы и триггеры ledger_trans.
CREATE INDEX ledger_trans_analytic_set_id_idx ON ledger_trans (analytic_set_id);
CREATE INDEX ledger_trans_currency_id_idx ON ledger_trans (currency_id);
CREATE INDEX ledger_trans_item_id_idx ON ledger_trans (item_id);
CREATE INDEX ledger_trans_ledger_account_id_idx ON ledger_trans (ledger_account_id, currency_id);
CREATE INDEX ledger_trans_ledger_batch_id_idx ON ledger_trans (ledger_batch_id);
CREATE INDEX ledger_trans_location_id_idx ON ledger_trans (location_id);
CREATE INDEX location_account_id_idx ON location (account_id);
CREATE INDEX period_close_setting_income_idx ON period_close_setting (income_account_id);
CREATE INDEX period_close_setting_expense_idx ON period_close_setting (expense_account_id);
CREATE INDEX purch_line_purch_table_id_idx ON purch_line (purch_table_id);
CREATE INDEX purch_line_item_id_idx ON purch_line (item_id);
-- Индексы и триггеры purch_table.
CREATE INDEX purch_table_account_id_idx ON purch_table (account_id);
CREATE INDEX purch_table_analytic_set_id_idx ON purch_table (analytic_set_id);
CREATE INDEX purch_table_currency_id_idx ON purch_table (currency_id);
CREATE INDEX purch_table_date_time_idx ON purch_table (date_time);
CREATE UNIQUE INDEX purch_table_ledger_batch_id_uidx ON purch_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX purch_table_location_id_idx ON purch_table (location_id);
CREATE INDEX sales_line_sales_table_id_idx ON sales_line (sales_table_id);
CREATE INDEX sales_line_item_id_idx ON sales_line (item_id);
-- Индексы и триггеры sales_table.
CREATE INDEX sales_table_account_id_idx ON sales_table (account_id);
CREATE INDEX sales_table_analytic_set_id_idx ON sales_table (analytic_set_id);
CREATE INDEX sales_table_currency_id_idx ON sales_table (currency_id);
CREATE INDEX sales_table_date_time_idx ON sales_table (date_time);
CREATE UNIQUE INDEX sales_table_ledger_batch_id_uidx ON sales_table (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;
CREATE INDEX sales_table_location_id_idx ON sales_table (location_id);
CREATE INDEX settings_default_currency_id_idx ON settings (default_currency_id);

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_delete BEFORE DELETE ON ledger_batch
WHEN OLD.posted = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_update BEFORE UPDATE ON ledger_batch
WHEN OLD.posted = 1
  AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.notes IS NOT OLD.notes
       OR NEW.ledger_operation_id IS NOT OLD.ledger_operation_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER currency_delete_accounts BEFORE DELETE ON currency
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE currency_id = OLD.id
             AND NOT (account_kind_id = 'trading' AND is_virtual = 0))
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a currency used by accounts');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_auto_insert BEFORE INSERT ON ledger_batch
WHEN (SELECT is_auto FROM ledger_operation WHERE id = NEW.ledger_operation_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot create a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_auto_update BEFORE UPDATE ON ledger_batch
WHEN NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
 AND (((SELECT is_auto FROM ledger_operation WHERE id = OLD.ledger_operation_id) = 1
       AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.notes IS NOT OLD.notes
            OR NEW.ledger_operation_id IS NOT OLD.ledger_operation_id OR NEW.posted IS NOT OLD.posted
            AND NOT (OLD.posted = 0 AND NEW.posted = 1)))
      OR ((SELECT is_auto FROM ledger_operation WHERE id = NEW.ledger_operation_id) = 1
          AND NEW.ledger_operation_id IS NOT OLD.ledger_operation_id))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_auto_delete BEFORE DELETE ON ledger_batch
WHEN (SELECT is_auto FROM ledger_operation WHERE id = OLD.ledger_operation_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_account_insert BEFORE INSERT ON contract_batch
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_account_update BEFORE UPDATE OF account_id ON contract_batch
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_trans_payout_insert BEFORE INSERT ON contract_salary_trans
WHEN EXISTS (SELECT 1 FROM contract_trans t JOIN contract_batch b ON b.id = t.batch_id
             WHERE t.id = NEW.trans_id AND b.operation_id <> 'payout')
BEGIN
    SELECT RAISE(ABORT, 'only a payout has salary lines');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_trans_sign_insert BEFORE INSERT ON contract_salary_trans
WHEN EXISTS (SELECT 1 FROM contract_trans t JOIN contract_salary_account s ON s.id = NEW.salary_account_id
             WHERE t.id = NEW.trans_id
               AND ((s.direction = 'accrual' AND t.amount > 0) OR (s.direction = 'deduction' AND t.amount < 0)))
BEGIN
    SELECT RAISE(ABORT, 'the amount sign of a salary line does not match the direction of its salary account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_trans_sign_update BEFORE UPDATE OF trans_id, salary_account_id ON contract_salary_trans
WHEN EXISTS (SELECT 1 FROM contract_trans t JOIN contract_salary_account s ON s.id = NEW.salary_account_id
             WHERE t.id = NEW.trans_id
               AND ((s.direction = 'accrual' AND t.amount > 0) OR (s.direction = 'deduction' AND t.amount < 0)))
BEGIN
    SELECT RAISE(ABORT, 'the amount sign of a salary line does not match the direction of its salary account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_account_insert BEFORE INSERT ON contract_deposit
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.deposit_account_id, NEW.interest_account_id, NEW.payout_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a deposit contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_account_update BEFORE UPDATE OF deposit_account_id, interest_account_id, payout_account_id
ON contract_deposit
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.deposit_account_id, NEW.interest_account_id, NEW.payout_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a deposit contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_account_insert BEFORE INSERT ON contract_work
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a work contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_account_update BEFORE UPDATE OF income_account_id ON contract_work
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a work contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_account_insert BEFORE INSERT ON contract_loan
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.loan_account_id, NEW.interest_account_id, NEW.payment_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a loan contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_account_update BEFORE UPDATE OF loan_account_id, interest_account_id, payment_account_id
ON contract_loan
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.loan_account_id, NEW.interest_account_id, NEW.payment_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a loan contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_amend_account_insert BEFORE INSERT ON contract_deposit_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.new_interest_account_id, NEW.new_payout_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a deposit amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_amend_account_update BEFORE UPDATE OF new_interest_account_id, new_payout_account_id ON contract_deposit_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.new_interest_account_id, NEW.new_payout_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a deposit amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_amend_account_insert BEFORE INSERT ON contract_work_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.new_income_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a work amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_amend_account_update BEFORE UPDATE OF new_income_account_id ON contract_work_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.new_income_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a work amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_account_insert BEFORE INSERT ON contract_loan_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.new_interest_account_id, NEW.new_payment_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a loan amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_account_update BEFORE UPDATE OF new_interest_account_id, new_payment_account_id ON contract_loan_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.new_interest_account_id, NEW.new_payment_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a loan amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_amend_posted_insert BEFORE INSERT ON contract_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
  OR ((NEW.old_date_end IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract amendment or its previous values');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_amend_posted_update BEFORE UPDATE ON contract_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.new_date_end IS NOT OLD.new_date_end))
  OR ((NEW.old_date_end IS NOT OLD.old_date_end) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_amend_posted_delete BEFORE DELETE ON contract_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_amend_posted_insert BEFORE INSERT ON contract_deposit_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
  OR ((NEW.old_rate IS NOT NULL OR NEW.old_capitalization IS NOT NULL OR NEW.old_interest_account_id IS NOT NULL OR NEW.old_payout_account_id IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract amendment or its previous values');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_amend_posted_delete BEFORE DELETE ON contract_deposit_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_amend_posted_insert BEFORE INSERT ON contract_work_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
  OR ((NEW.old_salary IS NOT NULL OR NEW.old_income_account_id IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract amendment or its previous values');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_amend_posted_delete BEFORE DELETE ON contract_work_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_posted_insert BEFORE INSERT ON contract_loan_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
  OR ((NEW.old_rate IS NOT NULL OR NEW.old_amount IS NOT NULL OR NEW.old_payments_count IS NOT NULL OR NEW.old_repayment_kind_id IS NOT NULL OR NEW.old_interest_account_id IS NOT NULL OR NEW.old_payment_account_id IS NOT NULL OR NEW.old_period_kind IS NOT NULL OR NEW.old_day_no IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract amendment or its previous values');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_posted_delete BEFORE DELETE ON contract_loan_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_posted_insert BEFORE INSERT ON contract_batch
WHEN (NEW.posted = 1 OR NEW.ledger_batch_id IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_posted_flag_update BEFORE UPDATE OF posted ON contract_batch
WHEN NEW.posted IS NOT OLD.posted AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'posted flag of a contract operation is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_batch_update BEFORE UPDATE OF ledger_batch_id ON contract_batch
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a contract operation is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_posted_delete BEFORE DELETE ON contract_batch
WHEN OLD.posted = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_trans_posted_insert BEFORE INSERT ON contract_salary_trans
WHEN EXISTS (SELECT 1 FROM contract_trans t JOIN contract_batch b ON b.id = t.batch_id
             WHERE t.id = NEW.trans_id AND b.posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a salary line into a posted contract payout');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_trans_posted_update BEFORE UPDATE ON contract_salary_trans
WHEN EXISTS (SELECT 1 FROM contract_trans t JOIN contract_batch b ON b.id = t.batch_id
             WHERE t.id IN (OLD.trans_id, NEW.trans_id) AND b.posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a salary line of a posted contract payout');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_trans_posted_delete BEFORE DELETE ON contract_salary_trans
WHEN EXISTS (SELECT 1 FROM contract_trans t JOIN contract_batch b ON b.id = t.batch_id
             WHERE t.id = OLD.trans_id AND b.posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a salary line of a posted contract payout');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_account_insert BEFORE INSERT ON account_movement_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_account_update BEFORE UPDATE OF account_id ON account_movement_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_same_update BEFORE UPDATE OF account_id ON account_movement_table
WHEN EXISTS (SELECT 1 FROM account_movement_trans WHERE batch_id = NEW.id AND account_id = NEW.account_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_insert BEFORE INSERT ON account_movement_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_batch_update BEFORE UPDATE OF ledger_batch_id ON account_movement_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an account movement is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_delete BEFORE DELETE ON account_movement_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER period_close_setting_kind_insert BEFORE INSERT ON period_close_setting
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id, NEW.expense_account_id)
             AND account_kind_id <> 'equity')
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must be an equity account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER period_close_setting_kind_update BEFORE UPDATE ON period_close_setting
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.income_account_id, NEW.expense_account_id)
             AND account_kind_id <> 'equity')
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must be an equity account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_period_closed_insert BEFORE INSERT ON ledger_batch
WHEN NEW.posted = 1 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
 AND NEW.date_time <= (SELECT b.date_time FROM period_close p JOIN ledger_batch b ON b.id = p.ledger_batch_id
                       ORDER BY p.close_date DESC LIMIT 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted batch into a closed period');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_batch_period_closed_update BEFORE UPDATE OF posted ON ledger_batch
WHEN NEW.posted IS NOT OLD.posted AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
 AND (SELECT b.date_time FROM period_close p JOIN ledger_batch b ON b.id = p.ledger_batch_id
      ORDER BY p.close_date DESC LIMIT 1) >= min(OLD.date_time, NEW.date_time)
BEGIN
    SELECT RAISE(ABORT, 'cannot post or unpost a batch in a closed period');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_update BEFORE UPDATE ON account_movement_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_posted_update BEFORE UPDATE ON contract_batch
WHEN (OLD.posted = 1 OR NEW.posted = 1)
 AND (NEW.id IS NOT OLD.id OR NEW.contract_id IS NOT OLD.contract_id OR NEW.kind_id IS NOT OLD.kind_id
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.operation_id IS NOT OLD.operation_id
      OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_deposit_amend_posted_update BEFORE UPDATE ON contract_deposit_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id
           OR NEW.new_rate IS NOT OLD.new_rate OR NEW.new_capitalization IS NOT OLD.new_capitalization
           OR ((NEW.new_interest_account_id IS NOT OLD.new_interest_account_id
                OR NEW.new_payout_account_id IS NOT OLD.new_payout_account_id)
               AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))))
  OR ((NEW.old_rate IS NOT OLD.old_rate OR NEW.old_capitalization IS NOT OLD.old_capitalization
       OR NEW.old_interest_account_id IS NOT OLD.old_interest_account_id
       OR NEW.old_payout_account_id IS NOT OLD.old_payout_account_id)
      AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_work_amend_posted_update BEFORE UPDATE ON contract_work_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id
           OR NEW.new_salary IS NOT OLD.new_salary
           OR (NEW.new_income_account_id IS NOT OLD.new_income_account_id
               AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))))
  OR ((NEW.old_salary IS NOT OLD.old_salary OR NEW.old_income_account_id IS NOT OLD.old_income_account_id)
      AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_posted_update BEFORE UPDATE ON contract_loan_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id
           OR NEW.new_rate IS NOT OLD.new_rate OR NEW.new_amount IS NOT OLD.new_amount
           OR NEW.new_payments_count IS NOT OLD.new_payments_count
           OR NEW.new_repayment_kind_id IS NOT OLD.new_repayment_kind_id
           OR ((NEW.new_interest_account_id IS NOT OLD.new_interest_account_id
                OR NEW.new_payment_account_id IS NOT OLD.new_payment_account_id)
               AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
           OR NEW.new_period_kind IS NOT OLD.new_period_kind OR NEW.new_day_no IS NOT OLD.new_day_no))
  OR ((NEW.old_rate IS NOT OLD.old_rate OR NEW.old_amount IS NOT OLD.old_amount
       OR NEW.old_payments_count IS NOT OLD.old_payments_count
       OR NEW.old_repayment_kind_id IS NOT OLD.old_repayment_kind_id
       OR NEW.old_interest_account_id IS NOT OLD.old_interest_account_id
       OR NEW.old_payment_account_id IS NOT OLD.old_payment_account_id
       OR NEW.old_period_kind IS NOT OLD.old_period_kind OR NEW.old_day_no IS NOT OLD.old_day_no)
      AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER location_account_insert BEFORE INSERT ON location
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a location account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER location_account_update BEFORE UPDATE OF account_id ON location
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a location account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER location_account_locked BEFORE UPDATE OF account_id ON location
WHEN NEW.account_id IS NOT OLD.account_id AND EXISTS (SELECT 1 FROM item_stocks WHERE location_id = OLD.id)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the account of a location with stock');
END;
-- +goose StatementEnd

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
CREATE TRIGGER item_group_expense_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.expense_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group expense account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_expense_account_update BEFORE UPDATE OF expense_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.expense_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group expense account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_income_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group income account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_income_account_update BEFORE UPDATE OF income_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.income_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group income account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_cost_account_insert BEFORE INSERT ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.cost_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group cost account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_cost_account_update BEFORE UPDATE OF cost_account_id ON item_group
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.cost_account_id AND account_kind_id = 'trading')
BEGIN
    SELECT RAISE(ABORT, 'cannot use a trading account as an item group cost account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_posted_insert BEFORE INSERT ON purch_line
WHEN EXISTS (SELECT 1 FROM purch_table WHERE id = NEW.purch_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_posted_update BEFORE UPDATE ON purch_line
WHEN EXISTS (SELECT 1 FROM purch_table WHERE id IN (OLD.purch_table_id, NEW.purch_table_id) AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_posted_delete BEFORE DELETE ON purch_line
WHEN EXISTS (SELECT 1 FROM purch_table WHERE id = OLD.purch_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_expensed_insert BEFORE INSERT ON purch_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service on purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_line_expensed_update BEFORE UPDATE OF expensed, item_id ON purch_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service on purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_posted_insert BEFORE INSERT ON sales_line
WHEN EXISTS (SELECT 1 FROM sales_table WHERE id = NEW.sales_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_posted_update BEFORE UPDATE ON sales_line
WHEN EXISTS (SELECT 1 FROM sales_table WHERE id IN (OLD.sales_table_id, NEW.sales_table_id) AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_line_posted_delete BEFORE DELETE ON sales_line
WHEN EXISTS (SELECT 1 FROM sales_table WHERE id = OLD.sales_table_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_service_insert BEFORE INSERT ON invent_trans
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot use a service in an inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_service_update BEFORE UPDATE OF item_id ON invent_trans
WHEN (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot use a service in an inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_posted_insert BEFORE INSERT ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal WHERE id = NEW.invent_journal_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_posted_update BEFORE UPDATE ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal WHERE id IN (OLD.invent_journal_id, NEW.invent_journal_id)
             AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_posted_delete BEFORE DELETE ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal WHERE id = OLD.invent_journal_id AND ledger_batch_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_sign_insert BEFORE INSERT ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal j JOIN invent_operation o ON o.id = j.invent_operation_id
             WHERE j.id = NEW.invent_journal_id
               AND ((o.sign_mode = 'positive' AND (NEW.qty < 0 OR NEW.amount < 0))
                    OR (o.sign_mode = 'negative' AND (NEW.qty > 0 OR NEW.amount > 0))))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory line does not match the operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_trans_sign_update BEFORE UPDATE OF qty, amount, invent_journal_id ON invent_trans
WHEN EXISTS (SELECT 1 FROM invent_journal j JOIN invent_operation o ON o.id = j.invent_operation_id
             WHERE j.id = NEW.invent_journal_id
               AND ((o.sign_mode = 'positive' AND (NEW.qty < 0 OR NEW.amount < 0))
                    OR (o.sign_mode = 'negative' AND (NEW.qty > 0 OR NEW.amount > 0))))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory line does not match the operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_type_service_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM item_stocks WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item with stock a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_type_service_invent_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM invent_trans WHERE item_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item used in an inventory journal a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_type_expensed_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service' AND EXISTS (SELECT 1 FROM purch_line WHERE item_id = NEW.id AND expensed = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item expensed on purchase a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_account_insert BEFORE INSERT ON contract_vendor
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.balance_account_id, NEW.expense_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_account_update BEFORE UPDATE OF balance_account_id, expense_account_id ON contract_vendor
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.balance_account_id, NEW.expense_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_account_insert BEFORE INSERT ON contract_vendor_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.new_expense_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a vendor amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_account_update BEFORE UPDATE OF new_expense_account_id ON contract_vendor_amend
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.new_expense_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a vendor amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_template_expensed_insert BEFORE INSERT ON contract_vendor_template
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_template_expensed_update BEFORE UPDATE OF expensed, item_id ON contract_vendor_template
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_line_expensed_insert BEFORE INSERT ON contract_vendor_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_line_expensed_update BEFORE UPDATE OF expensed, item_id ON contract_vendor_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_line_expensed_insert BEFORE INSERT ON contract_vendor_amend_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_line_expensed_update BEFORE UPDATE OF expensed, item_id ON contract_vendor_amend_line
WHEN NEW.expensed = 1 AND (SELECT item_type_id FROM item WHERE id = NEW.item_id) = 'service'
BEGIN
    SELECT RAISE(ABORT, 'cannot expense a service in a vendor contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_type_vendor_expensed_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id = 'service'
 AND (EXISTS (SELECT 1 FROM contract_vendor_template WHERE item_id = NEW.id AND expensed = 1)
      OR EXISTS (SELECT 1 FROM contract_vendor_line WHERE item_id = NEW.id AND expensed = 1)
      OR EXISTS (SELECT 1 FROM contract_vendor_amend_line WHERE item_id = NEW.id AND expensed = 1))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item expensed in a vendor contract a service');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_delivery_posted_insert BEFORE INSERT ON contract_vendor_delivery
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract delivery');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_delivery_posted_update BEFORE UPDATE ON contract_vendor_delivery
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot change values of a posted contract delivery');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_delivery_posted_delete BEFORE DELETE ON contract_vendor_delivery
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract delivery');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_line_posted_insert BEFORE INSERT ON contract_vendor_line
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted contract delivery');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_line_posted_update BEFORE UPDATE ON contract_vendor_line
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract delivery');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_line_posted_delete BEFORE DELETE ON contract_vendor_line
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted contract delivery');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_posted_insert BEFORE INSERT ON contract_vendor_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
  OR ((NEW.old_expense_account_id IS NOT NULL OR NEW.old_location_id IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract amendment or its previous values');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_posted_update BEFORE UPDATE ON contract_vendor_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id
           OR NEW.new_location_id IS NOT OLD.new_location_id
           OR (NEW.new_expense_account_id IS NOT OLD.new_expense_account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))))
  OR ((NEW.old_expense_account_id IS NOT OLD.old_expense_account_id OR NEW.old_location_id IS NOT OLD.old_location_id)
      AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_posted_delete BEFORE DELETE ON contract_vendor_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_line_posted_insert BEFORE INSERT ON contract_vendor_amend_line
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
  OR (NEW.side = 'old' AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot insert values of a posted contract amendment or its previous values');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_line_posted_update BEFORE UPDATE ON contract_vendor_amend_line
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
  OR ((OLD.side = 'old' OR NEW.side = 'old') AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_vendor_amend_line_posted_delete BEFORE DELETE ON contract_vendor_amend_line
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
 AND (OLD.side = 'new' OR NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER analytic_set_item_update BEFORE UPDATE ON analytic_set_item
BEGIN
    SELECT RAISE(ABORT, 'cannot update an analytic set item');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER analytic_set_item_delete AFTER DELETE ON analytic_set_item
BEGIN
    DELETE FROM analytic_set WHERE id = OLD.set_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_virtual_update BEFORE UPDATE OF is_virtual ON ledger_accounts
WHEN NEW.is_virtual = 1 AND EXISTS (SELECT 1 FROM ledger_trans WHERE ledger_account_id = NEW.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account with lines virtual');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_account_currency_update BEFORE UPDATE OF currency_id ON ledger_accounts
WHEN NEW.currency_id <> OLD.currency_id
 AND EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the currency of an account used in an exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an exchange virtual or trading');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER period_close_setting_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id <> 'equity'
 AND EXISTS (SELECT 1 FROM period_close_setting WHERE NEW.id IN (income_account_id, expense_account_id))
BEGIN
    SELECT RAISE(ABORT, 'a period close total account must stay an equity account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_group_account_kind_update BEFORE UPDATE OF account_kind_id ON ledger_accounts
WHEN NEW.account_kind_id = 'trading'
 AND EXISTS (SELECT 1 FROM item_group WHERE expense_account_id = OLD.id OR income_account_id = OLD.id
                                       OR cost_account_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'cannot make an item group account a trading account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM location WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_batch WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_trans WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_salary_account WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_deposit WHERE deposit_account_id = OLD.id OR interest_account_id = OLD.id
                                                  OR payout_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_work WHERE income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_deposit_amend WHERE new_interest_account_id = OLD.id OR old_interest_account_id = OLD.id
                                                        OR new_payout_account_id = OLD.id OR old_payout_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_work_amend WHERE new_income_account_id = OLD.id OR old_income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_loan WHERE loan_account_id = OLD.id OR interest_account_id = OLD.id
                                               OR payment_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_loan_amend WHERE new_interest_account_id = OLD.id OR old_interest_account_id = OLD.id
                                                     OR new_payment_account_id = OLD.id OR old_payment_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_vendor WHERE balance_account_id = OLD.id OR expense_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM contract_vendor_amend WHERE new_expense_account_id = OLD.id OR old_expense_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in a journal, a document, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted batch');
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

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_insert BEFORE INSERT ON ledger_trans
WHEN (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
      WHERE b.id = NEW.ledger_batch_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
       WHERE b.id = OLD.ledger_batch_id) = 1
      OR (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
          WHERE b.id = NEW.ledger_batch_id) = 1)
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_auto_delete BEFORE DELETE ON ledger_trans
WHEN (SELECT o.is_auto FROM ledger_batch b JOIN ledger_operation o ON o.id = b.ledger_operation_id
      WHERE b.id = OLD.ledger_batch_id) = 1
 AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a batch of an automatic operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
      OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.ledger_batch_id IS NOT OLD.ledger_batch_id OR NEW.amount IS NOT OLD.amount
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.location_id IS NOT OLD.location_id OR NEW.item_id IS NOT OLD.item_id OR NEW.qty IS NOT OLD.qty
      OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_accounts_insert BEFORE INSERT ON exchange_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_accounts_update BEFORE UPDATE OF from_account_id, to_account_id ON exchange_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_currencies_insert BEFORE INSERT ON exchange_table
WHEN (SELECT currency_id FROM ledger_accounts WHERE id = NEW.from_account_id)
   = (SELECT currency_id FROM ledger_accounts WHERE id = NEW.to_account_id)
BEGIN
    SELECT RAISE(ABORT, 'exchange accounts must have different currencies');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_currencies_update BEFORE UPDATE OF from_account_id, to_account_id ON exchange_table
WHEN (SELECT currency_id FROM ledger_accounts WHERE id = NEW.from_account_id)
   = (SELECT currency_id FROM ledger_accounts WHERE id = NEW.to_account_id)
BEGIN
    SELECT RAISE(ABORT, 'exchange accounts must have different currencies');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_insert BEFORE INSERT ON exchange_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_batch_update BEFORE UPDATE OF ledger_batch_id ON exchange_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an exchange is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_delete BEFORE DELETE ON exchange_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_update BEFORE UPDATE ON exchange_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.analytic_set_id IS NOT OLD.analytic_set_id
      OR NEW.note IS NOT OLD.note
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_amount IS NOT OLD.from_amount OR NEW.to_amount IS NOT OLD.to_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted exchange');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_account_insert BEFORE INSERT ON invent_journal
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_account_update BEFORE UPDATE OF from_account_id, to_account_id ON invent_journal
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id IN (NEW.from_account_id, NEW.to_account_id)
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_insert BEFORE INSERT ON invent_journal
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_batch_update BEFORE UPDATE OF ledger_batch_id ON invent_journal
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of an inventory journal is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_delete BEFORE DELETE ON invent_journal
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_sign_insert BEFORE INSERT ON invent_journal
WHEN EXISTS (SELECT 1 FROM invent_operation o WHERE o.id = NEW.invent_operation_id
             AND ((o.sign_mode = 'positive' AND NEW.amount_sum < 0)
                  OR (o.sign_mode = 'negative' AND NEW.amount_sum > 0)))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory journal amount does not match the operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_sign_update BEFORE UPDATE OF invent_operation_id, amount_sum ON invent_journal
WHEN EXISTS (SELECT 1 FROM invent_operation o WHERE o.id = NEW.invent_operation_id
             AND ((o.sign_mode = 'positive' AND NEW.amount_sum < 0)
                  OR (o.sign_mode = 'negative' AND NEW.amount_sum > 0)))
BEGIN
    SELECT RAISE(ABORT, 'sign of an inventory journal amount does not match the operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.analytic_set_id IS NOT OLD.analytic_set_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_currency_id IS NOT OLD.from_currency_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.currency_id IS NOT OLD.currency_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_account_insert BEFORE INSERT ON purch_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_account_update BEFORE UPDATE OF account_id ON purch_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_insert BEFORE INSERT ON purch_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_batch_update BEFORE UPDATE OF ledger_batch_id ON purch_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a purchase is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_delete BEFORE DELETE ON purch_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.location_amount IS NOT OLD.location_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_table_account_insert BEFORE INSERT ON sales_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_table_account_update BEFORE UPDATE OF account_id ON sales_table
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_insert BEFORE INSERT ON sales_table
WHEN NEW.ledger_batch_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_table_batch_update BEFORE UPDATE OF ledger_batch_id ON sales_table
WHEN NEW.ledger_batch_id IS NOT OLD.ledger_batch_id
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR (OLD.ledger_batch_id IS NOT NULL AND NEW.ledger_batch_id IS NOT NULL))
BEGIN
    SELECT RAISE(ABORT, 'ledger_batch_id of a sale is set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_delete BEFORE DELETE ON sales_table
WHEN OLD.ledger_batch_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum
      OR NEW.location_amount IS NOT OLD.location_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_account_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_account_update BEFORE UPDATE OF account_id ON contract_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in a contract');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_lines_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND operation_id IN ('open', 'close', 'amend'))
BEGIN
    SELECT RAISE(ABORT, 'an opening, a closing or an amendment has no lines');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_delete BEFORE DELETE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_update BEFORE UPDATE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.amount IS NOT OLD.amount
      OR NEW.line_no IS NOT OLD.line_no)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_account_account_insert BEFORE INSERT ON contract_salary_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a salary account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_salary_account_account_update BEFORE UPDATE OF account_id ON contract_salary_account
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a salary account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_account_insert BEFORE INSERT ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_account_update BEFORE UPDATE OF account_id ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account in an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_same_insert BEFORE INSERT ON account_movement_trans
WHEN NEW.account_id = (SELECT account_id FROM account_movement_table WHERE id = NEW.batch_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_same_update BEFORE UPDATE OF account_id, batch_id ON account_movement_trans
WHEN NEW.account_id = (SELECT account_id FROM account_movement_table WHERE id = NEW.batch_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot use the header account in a line of an account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_insert BEFORE INSERT ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = NEW.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_delete BEFORE DELETE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id = OLD.batch_id AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete a line of a posted account movement');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_update BEFORE UPDATE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id IN (OLD.batch_id, NEW.batch_id) AND ledger_batch_id IS NOT NULL)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.line_no IS NOT OLD.line_no
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount IS NOT OLD.amount
      OR NEW.analytic_set_id IS NOT OLD.analytic_set_id OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted account movement');
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE account_movement_trans;
DROP TABLE exchange_table;
DROP TABLE ledger_trans;
DROP TABLE analytic_set_item;
DROP TABLE analytic_value;
DROP TABLE analytic_table;
DROP TABLE contract_vendor_amend_line;
DROP TABLE contract_vendor_amend;
DROP TABLE contract_vendor_line;
DROP TABLE contract_vendor_delivery;
DROP TABLE contract_vendor_template;
DROP TABLE contract_vendor;
DROP TABLE report_params;
DROP TABLE invent_trans;
DROP TABLE invent_journal;
DROP TABLE sales_line;
DROP TABLE sales_table;
DROP TABLE purch_line;
DROP TABLE purch_table;
DROP TABLE item_stocks;
DROP TABLE period_close_setting;
DROP TABLE period_close;
DROP TABLE account_movement_table;
DROP TABLE contract_loan_amend;
DROP TABLE contract_work_amend;
DROP TABLE contract_deposit_amend;
DROP TABLE contract_amend;
DROP TABLE contract_loan;
DROP TABLE contract_work;
DROP TABLE contract_remind_rule;
DROP TABLE contract_deposit;
DROP TABLE contract_salary_trans;
DROP TABLE contract_salary_account;
DROP TABLE contract_trans;
DROP TABLE contract_batch;
DROP TABLE contract_table;
DROP TABLE contract_repayment_kind;
DROP TABLE contract_kind_operation;
DROP TABLE contract_operation;
DROP TABLE contract_state;
DROP TABLE contract_kind;
DROP TABLE invent_operation;
DROP TABLE ledger_auto_bypass;
DROP TABLE item;
DROP TABLE unit;
DROP TABLE item_type;
DROP TABLE item_group;
DROP TABLE location;
DROP TABLE ledger_accounts;
DROP TABLE analytic_set;
DROP TABLE ledger_batch;
DROP TABLE ledger_operation;
DROP TABLE exchange_rates;
DROP TABLE account_kind;
DROP TABLE settings;
DROP TABLE currency;
