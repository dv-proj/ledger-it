-- +goose Up
-- Счет списания контрагента (кому списываем номенклатуру): дебет парного счета журнала "Списание" (to_account_id). Значение NULL - не
-- задано (действует значение ближайшего предка, вычисляется кодом). Счет - не виртуальный и не торговый, как у
-- income_account_id (00020). Строки ledger_operation ('invent_writeoff') и invent_operation ('writeoff') добавляет код
-- при создании и открытии БД: названия зависят от языка БД.
ALTER TABLE counterparty ADD COLUMN writeoff_account_id INTEGER NULL
    REFERENCES ledger_accounts (id) ON UPDATE RESTRICT ON DELETE RESTRICT;

CREATE INDEX counterparty_writeoff_account_id_idx ON counterparty (writeoff_account_id);

-- +goose StatementBegin
CREATE TRIGGER counterparty_writeoff_account_insert BEFORE INSERT ON counterparty
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.writeoff_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a writeoff account');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER counterparty_writeoff_account_update BEFORE UPDATE OF writeoff_account_id ON counterparty
WHEN EXISTS (SELECT 1 FROM ledger_accounts WHERE id = NEW.writeoff_account_id
             AND (is_virtual = 1 OR account_kind_id = 'trading'))
BEGIN
    SELECT RAISE(ABORT, 'cannot use a virtual or trading account as a writeoff account');
END;
-- +goose StatementEnd

-- Вид и признак виртуального счета, указанного в журнале, у контрагента или у группы, не меняются: такой счет
-- не бывает виртуальным и торговым (триггер 00020 дополняется счетом списания контрагента).
DROP TRIGGER invent_account_kind_update;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id OR writeoff_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal or as a default virtual or trading');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER invent_account_kind_update;

-- +goose StatementBegin
CREATE TRIGGER invent_account_kind_update BEFORE UPDATE OF account_kind_id, is_virtual ON ledger_accounts
WHEN (NEW.is_virtual = 1 OR NEW.account_kind_id = 'trading')
 AND (EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = OLD.id OR to_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM counterparty WHERE income_account_id = OLD.id)
      OR EXISTS (SELECT 1 FROM item_group WHERE default_ledger_account_id = OLD.id))
BEGIN
    SELECT RAISE(ABORT, 'cannot make an account used in an inventory journal or as a default virtual or trading');
END;
-- +goose StatementEnd

DROP TRIGGER counterparty_writeoff_account_update;
DROP TRIGGER counterparty_writeoff_account_insert;
DROP INDEX counterparty_writeoff_account_id_idx;
ALTER TABLE counterparty DROP COLUMN writeoff_account_id;
