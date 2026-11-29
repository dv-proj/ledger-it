-- +goose Up
-- Договор вида «С поставщиком» (задание 032). Реквизиты - contract_vendor (1:1 с договором), шаблон поставки -
-- contract_vendor_template (строки реквизитов). Операция «Поставка» ('delivery') - шапка contract_batch (account_id -
-- счет оплаты), склад получения - contract_vendor_delivery (1:1 с шапкой поставки), строки ТМЦ - contract_vendor_line;
-- проводки оплаты (Дт счет баланса / Кт счет оплаты) - строки contract_trans, как у операций с суммой; проводки строк
-- ТМЦ строит код при проведении. Изменение условий - contract_vendor_amend и строки шаблона contract_vendor_amend_line
-- (новые и прежние). Вид 'vendor', операции 'delivery' и 'refund', допустимые операции вида и типы операций главной
-- книги добавляет код при создании и открытии БД (названия на языке БД). Данные других таблиц не меняются.
-- Количество строк - в минимальных единицах единицы измерения номенклатуры, суммы - в минимальных единицах валюты
-- договора. Правила содержания (вид счетов, валюта счета склада, склад при товаре, баланс при закрытии) проверяет код;
-- БД держит целостность: составные внешние ключи (вид, валюта), счета не виртуальные и не торговые, у услуги нет
-- признака «сразу в расход», значения проведенной операции не меняются (триггеры).

-- Триггер, перечисляющий таблицы со счетами, пересоздается ниже со счетами договора с поставщиком.
DROP TRIGGER invent_account_kind_update;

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

CREATE INDEX contract_vendor_currency_id_idx ON contract_vendor (currency_id);
CREATE INDEX contract_vendor_balance_account_id_idx ON contract_vendor (balance_account_id);
CREATE INDEX contract_vendor_expense_account_id_idx ON contract_vendor (expense_account_id);
CREATE INDEX contract_vendor_location_id_idx ON contract_vendor (location_id);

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

CREATE INDEX contract_vendor_template_item_id_idx ON contract_vendor_template (item_id);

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

CREATE INDEX contract_vendor_delivery_location_id_idx ON contract_vendor_delivery (location_id);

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

CREATE INDEX contract_vendor_line_item_id_idx ON contract_vendor_line (item_id);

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

CREATE INDEX contract_vendor_amend_currency_id_idx ON contract_vendor_amend (currency_id);
CREATE INDEX contract_vendor_amend_new_expense_account_id_idx ON contract_vendor_amend (new_expense_account_id);
CREATE INDEX contract_vendor_amend_old_expense_account_id_idx ON contract_vendor_amend (old_expense_account_id);
CREATE INDEX contract_vendor_amend_new_location_id_idx ON contract_vendor_amend (new_location_id);
CREATE INDEX contract_vendor_amend_old_location_id_idx ON contract_vendor_amend (old_location_id);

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

CREATE INDEX contract_vendor_amend_line_item_id_idx ON contract_vendor_amend_line (item_id);

-- Счета реквизитов и изменения условий не виртуальные и не торговые.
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

-- Услугу нельзя списать «сразу в расход»: остатка у нее нет.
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

-- Склад и строки проведенной поставки не добавляются, не меняются и не удаляются (как строки contract_trans).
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

-- Значения изменения условий: у проведенной операции они не добавляются, не удаляются, а новые значения не меняются
-- (новый счет издержек меняет при обходе только перенос счета, как в 00027); прежние значения (old_*, строки side =
-- 'old') записывает и очищает только проведение и его отмена (признак обхода ledger_auto_bypass).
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

-- Счет, используемый в журналах, документах, договорах и складах, не становится виртуальным или торговым (триггер 00028
-- дополняется счетами договора с поставщиком).
-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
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

-- +goose Down
-- Таблицы удаляются вместе со своими триггерами и индексами; строки видов и операций, добавленные кодом, остаются.
DROP TRIGGER invent_account_kind_update;
DROP TRIGGER item_type_vendor_expensed_update;
DROP TABLE contract_vendor_amend_line;
DROP TABLE contract_vendor_amend;
DROP TABLE contract_vendor_line;
DROP TABLE contract_vendor_delivery;
DROP TABLE contract_vendor_template;
DROP TABLE contract_vendor;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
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
      OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in a journal, a document, a contract or as a default virtual or trading');
END;
-- +goose StatementEnd
