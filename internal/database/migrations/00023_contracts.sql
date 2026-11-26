-- +goose Up
-- Договоры (contract_table) видов «Работа», «Банковский вклад» и «Банковский кредит» и их операции (contract_batch):
-- открытие, закрытие, выплата (работа), пополнение, снятие и начисление процентов (вклад), получение кредита и платеж
-- (кредит), прочий платеж (вклад и кредит). Все операции - проводимые документы
-- (contract_batch.posted): проведение открытия и закрытия переводит состояние договора (код), но не создает проводок
-- главной книги; остальные операции со строками (contract_trans; у выплаты еще contract_salary_trans - расширение строки
-- зарплаты) разносятся в главную книгу автоматической операцией ledger_batch типа из contract_kind_operation.ledger_operation_id
-- тем же приемом, что закупки и продажи. Параметры вклада - contract_deposit (1:1 с договором), правила периодичности
-- напоминаний - contract_remind_rule. Признак posted и ledger_batch_id меняются только при проведении и его отмене (признак обхода
-- ledger_auto_bypass из 00018). Строку ledger_operation ('contract_work_payout') добавляет код при создании и открытии БД:
-- название зависит от языка БД. Виды, состояния и операции договора - перечисления по образцу invent_operation:
-- названия (label) зависят от языка БД, поэтому их строки и допустимые операции видов (contract_kind_operation) добавляет
-- код при создании и открытии БД.
-- Суммы - в минимальных единицах валюты договора. Правила содержания документа (состояние договора, баланс, нетто
-- выплаты) проверяет код; БД держит целостность: связи по составным внешним ключам (вид, валюта), проведенная
-- операция договора не меняется (триггеры), счета не виртуальные и не торговые (триггеры). Порядок дат договора и
-- согласованность счетов кредита (вид счета, выделенный счет возобновляемой линии) проверяет код: при сохранении это
-- предупреждения, при проведении открытия - строгая проверка.
-- Реквизиты трудового договора - contract_work (1:1 с договором), кредита - contract_loan (1:1 с договором; операции
-- «Получение кредита» и «Платеж», вид погашения - перечисление contract_repayment_kind, его строки добавляет код).
-- Изменение условий (операция 'amend') - шапка без строк и проводок; новые и прежние значения условий - в contract_amend
-- (общие) и в таблицах вида (contract_deposit_amend, contract_work_amend, contract_loan_amend). Новые значения вводит пользователь, прежние записывает код при проведении и очищает при его
-- отмене (признак обхода ledger_auto_bypass).

-- Вид договора: «Работа» (зарплата) и «Банковский вклад». Порядок показа - sort_order с шагом 100.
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

CREATE INDEX contract_kind_operation_operation_id_idx ON contract_kind_operation (operation_id);
CREATE INDEX contract_kind_operation_ledger_operation_id_idx ON contract_kind_operation (ledger_operation_id);

-- Вид погашения тела кредита: 'equal' - равными долями, 'annuity' - аннуитет. Строки (название на языке БД) добавляет
-- код при создании и открытии БД. Порядок показа - sort_order с шагом 100.
CREATE TABLE contract_repayment_kind (
    id         TEXT    NOT NULL PRIMARY KEY
        CHECK (id <> ''),
    label      TEXT    NOT NULL UNIQUE
        CHECK (label <> ''),
    sort_order INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Договор. Контрагент, вид, состояние и валюта обязательны; даты начала и окончания необязательны (целое YYYYMMDD;
-- порядок дат проверяет код: черновик хранится и с концом раньше начала). Вид и валюта договора не меняются, когда есть его операции: на них ссылаются составные
-- внешние ключи (id, kind_id) и (id, currency_id) операций.
CREATE TABLE contract_table (
    id              INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    counterparty_id INTEGER NOT NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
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

CREATE INDEX contract_table_counterparty_id_idx ON contract_table (counterparty_id);
CREATE INDEX contract_table_kind_id_idx ON contract_table (kind_id);
CREATE INDEX contract_table_state_id_idx ON contract_table (state_id);
CREATE INDEX contract_table_currency_id_idx ON contract_table (currency_id);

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

CREATE INDEX contract_batch_contract_id_idx ON contract_batch (contract_id);
CREATE INDEX contract_batch_date_time_idx ON contract_batch (date_time);
CREATE INDEX contract_batch_kind_operation_idx ON contract_batch (kind_id, operation_id);
CREATE INDEX contract_batch_account_id_idx ON contract_batch (account_id);
CREATE INDEX contract_batch_currency_id_idx ON contract_batch (currency_id);
-- Операция главной книги принадлежит не более чем одной операции договора.
CREATE UNIQUE INDEX contract_batch_ledger_batch_id_uidx ON contract_batch (ledger_batch_id)
    WHERE ledger_batch_id IS NOT NULL;

-- Строка операции со строками (выплаты, операций вклада и кредита, прочего платежа). amount - знаковая, как сторона проводки: дебет положителен, кредит отрицателен (начисление -,
-- удержание +), не равна 0. Валюта строки равна валюте операции и договора (составной внешний ключ
-- (batch_id, currency_id)), счет строки - в той же валюте (составной внешний ключ (account_id, currency_id)).
CREATE TABLE contract_trans (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    batch_id    INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    account_id  INTEGER NOT NULL,
    -- Контрагент строки: копия значения, выбранного при сохранении (заданное в строке, иначе контрагент вида
    -- начисления, иначе контрагент договора); в проводку попадает только по счету, который ведется по контрагентам.
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    amount      INTEGER NOT NULL CHECK (amount <> 0),
    line_no     INTEGER NOT NULL CHECK (line_no >= 0),
    UNIQUE (batch_id, line_no),
    FOREIGN KEY (batch_id, currency_id) REFERENCES contract_batch (id, currency_id)
        ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX contract_trans_account_id_idx ON contract_trans (account_id);
CREATE INDEX contract_trans_currency_id_idx ON contract_trans (currency_id);
CREATE INDEX contract_trans_counterparty_id_idx ON contract_trans (counterparty_id);

-- Справочник «Начисления и удержания по зарплате»: название (уникально), счет по умолчанию (не виртуальный и не
-- торговый) и направление: accrual - начисление (кредит дохода), deduction - удержание (дебет расхода или налога).
-- Контрагент по умолчанию (необязателен) подставляется в строку выплаты, если в ней контрагент не задан.
-- Изменение справочника существующие строки выплат не меняет: счет и контрагент копируются в contract_trans при сохранении.
CREATE TABLE contract_salary_account (
    id          INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE CHECK (name <> ''),
    account_id  INTEGER NOT NULL,
    currency_id TEXT    NOT NULL,
    direction   TEXT    NOT NULL CHECK (direction IN ('accrual', 'deduction')),
    counterparty_id INTEGER NULL
        REFERENCES counterparty (id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (account_id, currency_id) REFERENCES ledger_accounts (id, currency_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX contract_salary_account_account_id_idx ON contract_salary_account (account_id);
CREATE INDEX contract_salary_account_currency_id_idx ON contract_salary_account (currency_id);
CREATE INDEX contract_salary_account_counterparty_id_idx ON contract_salary_account (counterparty_id);

-- Расширение строки выплаты: вид начисления или удержания. Пока на запись есть ссылки, ее не удалить.
CREATE TABLE contract_salary_trans (
    trans_id          INTEGER NOT NULL PRIMARY KEY
        REFERENCES contract_trans (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    salary_account_id INTEGER NOT NULL
        REFERENCES contract_salary_account (id) ON UPDATE RESTRICT ON DELETE RESTRICT
) STRICT;

CREATE INDEX contract_salary_trans_salary_account_id_idx ON contract_salary_trans (salary_account_id);

-- Счета операций договора и справочника не виртуальные и не торговые.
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

-- Строк нет у открытия, закрытия и изменения условий; строки зарплаты (расширение) есть только у выплаты, знак строки зарплаты
-- соответствует направлению ее вида (начисление - отрицательная сумма, удержание - положительная).
-- +goose StatementBegin
CREATE TRIGGER contract_trans_lines_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND operation_id IN ('open', 'close', 'amend'))
BEGIN
    SELECT RAISE(ABORT, 'an opening, a closing or an amendment has no lines');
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

-- Параметры договора вида «Банковский вклад» (1:1 с договором). Ставка годовых - целое в сотых долях процента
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

CREATE INDEX contract_deposit_deposit_account_id_idx ON contract_deposit (deposit_account_id);
CREATE INDEX contract_deposit_interest_account_id_idx ON contract_deposit (interest_account_id);
CREATE INDEX contract_deposit_payout_account_id_idx ON contract_deposit (payout_account_id);
CREATE INDEX contract_deposit_currency_id_idx ON contract_deposit (currency_id);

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

CREATE INDEX contract_remind_rule_kind_operation_idx ON contract_remind_rule (kind_id, operation_id);
-- Правило days - одно на договор и операцию.
CREATE UNIQUE INDEX contract_remind_rule_days_uidx ON contract_remind_rule (contract_id, operation_id)
    WHERE period_kind = 'days';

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

CREATE INDEX contract_work_income_account_id_idx ON contract_work (income_account_id);
CREATE INDEX contract_work_currency_id_idx ON contract_work (currency_id);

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

-- Реквизиты договора вида «Банковский кредит» (1:1 с договором). Ставка годовых - целое в сотых долях процента, не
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

CREATE INDEX contract_loan_currency_id_idx ON contract_loan (currency_id);
CREATE INDEX contract_loan_repayment_kind_id_idx ON contract_loan (repayment_kind_id);
CREATE INDEX contract_loan_loan_account_id_idx ON contract_loan (loan_account_id);
CREATE INDEX contract_loan_interest_account_id_idx ON contract_loan (interest_account_id);
CREATE INDEX contract_loan_payment_account_id_idx ON contract_loan (payment_account_id);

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

-- Изменение условий договора вида «Банковский вклад»: пары «новое / прежнее» ставки, капитализации, счета дохода по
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

CREATE INDEX contract_deposit_amend_currency_id_idx ON contract_deposit_amend (currency_id);
CREATE INDEX contract_deposit_amend_new_interest_account_id_idx ON contract_deposit_amend (new_interest_account_id);
CREATE INDEX contract_deposit_amend_old_interest_account_id_idx ON contract_deposit_amend (old_interest_account_id);
CREATE INDEX contract_deposit_amend_new_payout_account_id_idx ON contract_deposit_amend (new_payout_account_id);
CREATE INDEX contract_deposit_amend_old_payout_account_id_idx ON contract_deposit_amend (old_payout_account_id);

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

CREATE INDEX contract_work_amend_currency_id_idx ON contract_work_amend (currency_id);
CREATE INDEX contract_work_amend_new_income_account_id_idx ON contract_work_amend (new_income_account_id);
CREATE INDEX contract_work_amend_old_income_account_id_idx ON contract_work_amend (old_income_account_id);

-- Изменение условий договора вида «Банковский кредит»: пары «новое / прежнее» ставки, суммы, числа платежей, вида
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

CREATE INDEX contract_loan_amend_currency_id_idx ON contract_loan_amend (currency_id);
CREATE INDEX contract_loan_amend_new_repayment_kind_id_idx ON contract_loan_amend (new_repayment_kind_id);
CREATE INDEX contract_loan_amend_old_repayment_kind_id_idx ON contract_loan_amend (old_repayment_kind_id);
CREATE INDEX contract_loan_amend_new_interest_account_id_idx ON contract_loan_amend (new_interest_account_id);
CREATE INDEX contract_loan_amend_old_interest_account_id_idx ON contract_loan_amend (old_interest_account_id);
CREATE INDEX contract_loan_amend_new_payment_account_id_idx ON contract_loan_amend (new_payment_account_id);
CREATE INDEX contract_loan_amend_old_payment_account_id_idx ON contract_loan_amend (old_payment_account_id);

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

-- Значения изменения условий: у проведенной операции они не добавляются, не удаляются, а новые значения не меняются;
-- прежние значения (old_*) записывает и очищает только проведение и его отмена (признак обхода ledger_auto_bypass).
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
CREATE TRIGGER contract_deposit_amend_posted_update BEFORE UPDATE ON contract_deposit_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id OR NEW.new_rate IS NOT OLD.new_rate OR NEW.new_capitalization IS NOT OLD.new_capitalization OR NEW.new_interest_account_id IS NOT OLD.new_interest_account_id OR NEW.new_payout_account_id IS NOT OLD.new_payout_account_id))
  OR ((NEW.old_rate IS NOT OLD.old_rate OR NEW.old_capitalization IS NOT OLD.old_capitalization OR NEW.old_interest_account_id IS NOT OLD.old_interest_account_id OR NEW.old_payout_account_id IS NOT OLD.old_payout_account_id) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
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
CREATE TRIGGER contract_work_amend_posted_update BEFORE UPDATE ON contract_work_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id OR NEW.new_salary IS NOT OLD.new_salary OR NEW.new_income_account_id IS NOT OLD.new_income_account_id))
  OR ((NEW.old_salary IS NOT OLD.old_salary OR NEW.old_income_account_id IS NOT OLD.old_income_account_id) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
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
CREATE TRIGGER contract_loan_amend_posted_update BEFORE UPDATE ON contract_loan_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id OR NEW.new_rate IS NOT OLD.new_rate OR NEW.new_amount IS NOT OLD.new_amount OR NEW.new_payments_count IS NOT OLD.new_payments_count OR NEW.new_repayment_kind_id IS NOT OLD.new_repayment_kind_id OR NEW.new_interest_account_id IS NOT OLD.new_interest_account_id OR NEW.new_payment_account_id IS NOT OLD.new_payment_account_id OR NEW.new_period_kind IS NOT OLD.new_period_kind OR NEW.new_day_no IS NOT OLD.new_day_no))
  OR ((NEW.old_rate IS NOT OLD.old_rate OR NEW.old_amount IS NOT OLD.old_amount OR NEW.old_payments_count IS NOT OLD.old_payments_count OR NEW.old_repayment_kind_id IS NOT OLD.old_repayment_kind_id OR NEW.old_interest_account_id IS NOT OLD.old_interest_account_id OR NEW.old_payment_account_id IS NOT OLD.old_payment_account_id OR NEW.old_period_kind IS NOT OLD.old_period_kind OR NEW.old_day_no IS NOT OLD.old_day_no) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_posted_delete BEFORE DELETE ON contract_loan_amend
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = OLD.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot delete values of a posted contract amendment');
END;
-- +goose StatementEnd

-- Вид и признак виртуального счета, указанного в журнале, документах закупок и продаж, договорах, справочнике зарплаты,
-- у контрагента или у группы, не меняются: такой счет не бывает виртуальным и торговым (триггер 00022 дополняется
-- счетами договоров).
DROP TRIGGER invent_account_kind_update;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id OR expense_account_id = OLD.id
                                          OR income_account_id = OLD.id OR cost_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_line WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_line WHERE ledger_account_id = OLD.id OR stock_account_id = OLD.id)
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
                                                     OR new_payment_account_id = OLD.id OR old_payment_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal, a purchase, a sale, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd

-- Проведенная операция договора (posted = 1) не меняется и не удаляется, строки проведенной операции не добавляются, не
-- меняются и не удаляются. Проставить и снять posted и ledger_batch_id можно только при проведении и его отмене
-- (признак обхода ledger_auto_bypass), и только отдельно от других полей; ledger_batch_id операции со строками при этом
-- ставится и снимается вместе с posted (CHECK).
-- +goose StatementBegin
CREATE TRIGGER contract_batch_posted_insert BEFORE INSERT ON contract_batch
WHEN (NEW.posted = 1 OR NEW.ledger_batch_id IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_batch_posted_update BEFORE UPDATE ON contract_batch
WHEN (OLD.posted = 1 OR NEW.posted = 1)
 AND (NEW.id IS NOT OLD.id OR NEW.contract_id IS NOT OLD.contract_id OR NEW.kind_id IS NOT OLD.kind_id
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.operation_id IS NOT OLD.operation_id
      OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note OR NEW.account_id IS NOT OLD.account_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract operation');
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
CREATE TRIGGER contract_trans_posted_insert BEFORE INSERT ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id = NEW.batch_id AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot insert a line into a posted contract operation');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_update BEFORE UPDATE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract operation');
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

-- +goose Down
-- Триггеры и индексы таблиц удаляются вместе с таблицами.
DROP TABLE contract_loan_amend;
DROP TABLE contract_work_amend;
DROP TABLE contract_deposit_amend;
DROP TABLE contract_amend;
DROP TABLE contract_work;
DROP TABLE contract_loan;
DROP TRIGGER contract_deposit_account_update;
DROP TRIGGER contract_deposit_account_insert;
DROP TABLE contract_remind_rule;
DROP TABLE contract_deposit;
DROP TRIGGER contract_salary_trans_posted_delete;
DROP TRIGGER contract_salary_trans_posted_update;
DROP TRIGGER contract_salary_trans_posted_insert;
DROP TRIGGER contract_trans_posted_delete;
DROP TRIGGER contract_trans_posted_update;
DROP TRIGGER contract_trans_posted_insert;
DROP TRIGGER contract_batch_posted_delete;
DROP TRIGGER contract_batch_batch_update;
DROP TRIGGER contract_batch_posted_flag_update;
DROP TRIGGER contract_batch_posted_update;
DROP TRIGGER contract_batch_posted_insert;
DROP TRIGGER invent_account_kind_update;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id OR expense_account_id = OLD.id
                                          OR income_account_id = OLD.id OR cost_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM purch_line WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM sales_line WHERE ledger_account_id = OLD.id OR stock_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal, a purchase, a sale or as a default virtual or trading');
END;
-- +goose StatementEnd

DROP TRIGGER contract_salary_trans_sign_update;
DROP TRIGGER contract_salary_trans_sign_insert;
DROP TRIGGER contract_salary_trans_payout_insert;
DROP TRIGGER contract_trans_lines_insert;
DROP TRIGGER contract_salary_account_account_update;
DROP TRIGGER contract_salary_account_account_insert;
DROP TRIGGER contract_trans_account_update;
DROP TRIGGER contract_trans_account_insert;
DROP TRIGGER contract_batch_account_update;
DROP TRIGGER contract_batch_account_insert;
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
