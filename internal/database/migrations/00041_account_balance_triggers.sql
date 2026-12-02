-- +goose Up
-- Остаток счета (ledger_accounts.balance) ведут триггеры, а не код приложения: остаток - сумма проводок проведенных
-- операций по счету. Меняют сумму проводок счета только два действия: смена признака проведения операции (проводки
-- проведенной операции не добавляются, не удаляются и не меняют сумму - триггеры ledger_trans_posted_*) и перенос
-- проводки проведенной операции на другой счет (объединение счетов при удалении, под обходом ledger_auto_bypass).
-- Прямая правка остатка запрещена, кроме правки при действующем обходе ledger_balance_bypass (пересчет остатков).
-- Данные не меняются: остатки существующих БД уже согласованы с проводками (проверка и исправление - пересчет
-- остатков, RecountAccountBalances).

-- Обход защиты остатка счета. Строка 'posting' живет только внутри тела триггеров ниже (вставляется перед правкой
-- остатка и удаляется после нее), строка 'manual' - внутри транзакции кода, который пишет остаток сам (пересчет
-- остатков); разные строки не мешают друг другу. Как у ledger_auto_bypass, строка не переживает фиксацию: guard
-- указывает на несуществующую строку через отложенный внешний ключ, и COMMIT с оставшейся строкой отклоняется.
CREATE TABLE ledger_balance_bypass (
    id    TEXT NOT NULL PRIMARY KEY
        CHECK (id IN ('posting', 'manual')),
    guard TEXT NOT NULL DEFAULT ''
        REFERENCES ledger_balance_bypass (id) ON UPDATE RESTRICT ON DELETE RESTRICT
        DEFERRABLE INITIALLY DEFERRED
) STRICT;

-- Новый счет создается с нулевым остатком.
-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_balance_insert BEFORE INSERT ON ledger_accounts
WHEN NEW.balance <> 0 AND NOT EXISTS (SELECT 1 FROM ledger_balance_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot create account ' || NEW.full_code || ' with a nonzero balance');
END;
-- +goose StatementEnd

-- Остаток меняют только триггеры проведения ниже и код под обходом.
-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_balance_update BEFORE UPDATE OF balance ON ledger_accounts
WHEN NEW.balance IS NOT OLD.balance AND NOT EXISTS (SELECT 1 FROM ledger_balance_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the balance of account ' || OLD.id || ' directly');
END;
-- +goose StatementEnd

-- Проведение операции прибавляет к остатку каждого ее счета сумму его проводок, снятие проведения - вычитает.
-- Переполнение остатка - ошибка 'account balance overflow' с id счета и операции (без этой проверки STRICT-столбец
-- тоже отклонит значение, но без указания счета); переполнение суммы проводок одного счета в операции - ошибка
-- sum() 'integer overflow'. Код приложения сводит оба текста к ledger.ErrAmountOverflow.
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_balance AFTER UPDATE OF posted ON ledger_batch
WHEN NEW.posted IS NOT OLD.posted
BEGIN
    INSERT INTO ledger_balance_bypass (id) VALUES ('posting');
    SELECT RAISE(ABORT, 'account balance overflow: account ' || a.id || ', batch ' || NEW.id)
      FROM ledger_accounts a
      JOIN (SELECT ledger_account_id AS id, sum(amount) AS s FROM ledger_trans
            WHERE ledger_batch_id = NEW.id AND ledger_account_id IS NOT NULL GROUP BY ledger_account_id) d ON d.id = a.id
     WHERE typeof(a.balance + CASE WHEN NEW.posted = 1 THEN d.s ELSE -d.s END) <> 'integer';
    UPDATE ledger_accounts SET balance = balance + CASE WHEN NEW.posted = 1 THEN d.s ELSE -d.s END
      FROM (SELECT ledger_account_id AS id, sum(amount) AS s FROM ledger_trans
            WHERE ledger_batch_id = NEW.id AND ledger_account_id IS NOT NULL GROUP BY ledger_account_id) AS d
     WHERE ledger_accounts.id = d.id;
    DELETE FROM ledger_balance_bypass WHERE id = 'posting';
END;
-- +goose StatementEnd

-- Перенос проводки проведенной операции на другой счет переносит ее сумму между остатками счетов. Сумма, операция и
-- валюта такой проводки не меняются (ledger_trans_posted_update), поэтому OLD.amount = NEW.amount.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_account_balance AFTER UPDATE OF ledger_account_id ON ledger_trans
WHEN NEW.ledger_account_id IS NOT OLD.ledger_account_id
 AND (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    INSERT INTO ledger_balance_bypass (id) VALUES ('posting');
    SELECT RAISE(ABORT, 'account balance overflow: account ' || id || ', line ' || NEW.id)
      FROM ledger_accounts
     WHERE (id = OLD.ledger_account_id AND typeof(balance - OLD.amount) <> 'integer')
        OR (id = NEW.ledger_account_id AND typeof(balance + NEW.amount) <> 'integer');
    UPDATE ledger_accounts SET balance = balance - OLD.amount WHERE id = OLD.ledger_account_id;
    UPDATE ledger_accounts SET balance = balance + NEW.amount WHERE id = NEW.ledger_account_id;
    DELETE FROM ledger_balance_bypass WHERE id = 'posting';
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER ledger_trans_account_balance;
DROP TRIGGER ledger_batch_posted_balance;
DROP TRIGGER ledger_accounts_balance_update;
DROP TRIGGER ledger_accounts_balance_insert;
DROP TABLE ledger_balance_bypass;
