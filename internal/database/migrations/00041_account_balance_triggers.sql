-- +goose Up
-- Остаток счета (ledger_accounts.balance) ведут триггеры, а не код приложения: остаток - сумма проводок проведенных
-- операций по счету. Меняют сумму проводок счета только два действия: смена признака проведения операции (проводки
-- проведенной операции не добавляются, не удаляются и не меняют сумму - триггеры ledger_trans_posted_*) и перенос
-- проводки проведенной операции на другой счет (объединение счетов при удалении, под обходом ledger_auto_bypass).
-- Прямая правка остатка не блокируется: расхождение с проводками находит и исправляет пересчет остатков
-- (RecountAccountBalances).
-- Данные не меняются: остатки существующих БД уже согласованы с проводками.

-- Проведение операции прибавляет к остатку каждого ее счета сумму его проводок, снятие проведения - вычитает.
-- Переполнение остатка - ошибка 'account balance overflow' с id счета и операции (без этой проверки STRICT-столбец
-- тоже отклонит значение, но без указания счета); переполнение суммы проводок одного счета в операции - ошибка
-- sum() 'integer overflow'. Код приложения сводит оба текста к ledger.ErrAmountOverflow.
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_balance AFTER UPDATE OF posted ON ledger_batch
WHEN NEW.posted IS NOT OLD.posted
BEGIN
    SELECT RAISE(ABORT, 'account balance overflow: account ' || a.id || ', batch ' || NEW.id)
      FROM ledger_accounts a
      JOIN (SELECT ledger_account_id AS id, sum(amount) AS s FROM ledger_trans
            WHERE ledger_batch_id = NEW.id AND ledger_account_id IS NOT NULL GROUP BY ledger_account_id) d ON d.id = a.id
     WHERE typeof(a.balance + CASE WHEN NEW.posted = 1 THEN d.s ELSE -d.s END) <> 'integer';
    UPDATE ledger_accounts SET balance = balance + CASE WHEN NEW.posted = 1 THEN d.s ELSE -d.s END
      FROM (SELECT ledger_account_id AS id, sum(amount) AS s FROM ledger_trans
            WHERE ledger_batch_id = NEW.id AND ledger_account_id IS NOT NULL GROUP BY ledger_account_id) AS d
     WHERE ledger_accounts.id = d.id;
END;
-- +goose StatementEnd

-- Перенос проводки проведенной операции на другой счет переносит ее сумму между остатками счетов. Сумма, операция и
-- валюта такой проводки не меняются (ledger_trans_posted_update), поэтому OLD.amount = NEW.amount.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_account_balance AFTER UPDATE OF ledger_account_id ON ledger_trans
WHEN NEW.ledger_account_id IS NOT OLD.ledger_account_id
 AND (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'account balance overflow: account ' || id || ', line ' || NEW.id)
      FROM ledger_accounts
     WHERE (id = OLD.ledger_account_id AND typeof(balance - OLD.amount) <> 'integer')
        OR (id = NEW.ledger_account_id AND typeof(balance + NEW.amount) <> 'integer');
    UPDATE ledger_accounts SET balance = balance - OLD.amount WHERE id = OLD.ledger_account_id;
    UPDATE ledger_accounts SET balance = balance + NEW.amount WHERE id = NEW.ledger_account_id;
END;
-- +goose StatementEnd

-- Новый счет создается только с нулевым остатком: остаток появляется лишь от проводок проведенных операций.
-- +goose StatementBegin
CREATE TRIGGER ledger_accounts_balance_insert BEFORE INSERT ON ledger_accounts
WHEN NEW.balance <> 0
BEGIN
    SELECT RAISE(ABORT, 'cannot create account ' || NEW.full_code || ' with a nonzero balance');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER ledger_accounts_balance_insert;
DROP TRIGGER ledger_trans_account_balance;
DROP TRIGGER ledger_batch_posted_balance;
