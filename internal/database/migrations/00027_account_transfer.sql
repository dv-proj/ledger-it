-- +goose Up
-- Удаление использованного счета с переносом на другой счет: код переносит проводки и ссылки документов на целевой
-- счет, в том числе в проведенных документах и операциях. Защиты проведенных документов пропускают при действующем
-- признаке обхода (ledger_auto_bypass, 00018) только смену счета - остальные столбцы по-прежнему не меняются. Исключение
-- из 00023 сохраняется как было: прежние значения (old_*) изменений условий договора при обходе записывает разноска
-- (contract_amend.go), поэтому их ветка не сужается; новое здесь - только обход для счетов new_*. Триггеры
-- пересоздаются с тем же именем; данные не меняются.

-- Строки проведенной операции: при обходе меняется только счет (валюта та же - составной внешний ключ).
DROP TRIGGER ledger_trans_posted_update;
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN ((SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
      OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.ledger_batch_id IS NOT OLD.ledger_batch_id OR NEW.amount IS NOT OLD.amount
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.location_id IS NOT OLD.location_id OR NEW.item_id IS NOT OLD.item_id OR NEW.qty IS NOT OLD.qty
      OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd

-- Движение по счету: шапка и строки.
DROP TRIGGER account_movement_table_posted_update;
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

DROP TRIGGER account_movement_trans_posted_update;
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_update BEFORE UPDATE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id IN (OLD.batch_id, NEW.batch_id) AND ledger_batch_id IS NOT NULL)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.line_no IS NOT OLD.line_no
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount IS NOT OLD.amount
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.note IS NOT OLD.note)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted account movement');
END;
-- +goose StatementEnd

-- Операции договоров, их строки и изменения условий.
DROP TRIGGER contract_batch_posted_update;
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

DROP TRIGGER contract_trans_posted_update;
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_update BEFORE UPDATE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
 AND (NOT EXISTS (SELECT 1 FROM ledger_auto_bypass)
      OR NEW.id IS NOT OLD.id OR NEW.batch_id IS NOT OLD.batch_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.amount IS NOT OLD.amount
      OR NEW.line_no IS NOT OLD.line_no)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract operation');
END;
-- +goose StatementEnd

DROP TRIGGER contract_deposit_amend_posted_update;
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

DROP TRIGGER contract_work_amend_posted_update;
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

DROP TRIGGER contract_loan_amend_posted_update;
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

-- Обмен валюты.
DROP TRIGGER exchange_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_update BEFORE UPDATE ON exchange_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.note IS NOT OLD.note
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_amount IS NOT OLD.from_amount OR NEW.to_amount IS NOT OLD.to_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted exchange');
END;
-- +goose StatementEnd

-- Складской журнал (строки обходятся уже в 00020).
DROP TRIGGER invent_journal_posted_update;
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR ((NEW.from_account_id IS NOT OLD.from_account_id OR NEW.to_account_id IS NOT OLD.to_account_id)
          AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.from_currency_id IS NOT OLD.from_currency_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
END;
-- +goose StatementEnd

-- Закупка и продажа (строки обходятся уже в 00022).
DROP TRIGGER purch_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
END;
-- +goose StatementEnd

DROP TRIGGER sales_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR (NEW.account_id IS NOT OLD.account_id AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
      OR NEW.currency_id IS NOT OLD.currency_id OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER sales_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER sales_table_posted_update BEFORE UPDATE ON sales_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR NEW.account_id IS NOT OLD.account_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted sale');
END;
-- +goose StatementEnd

DROP TRIGGER purch_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER purch_table_posted_update BEFORE UPDATE ON purch_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.counterparty_id IS NOT OLD.counterparty_id OR NEW.location_id IS NOT OLD.location_id
      OR NEW.account_id IS NOT OLD.account_id OR NEW.currency_id IS NOT OLD.currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted purchase');
END;
-- +goose StatementEnd

DROP TRIGGER invent_journal_posted_update;
-- +goose StatementBegin
CREATE TRIGGER invent_journal_posted_update BEFORE UPDATE ON invent_journal
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.invent_operation_id IS NOT OLD.invent_operation_id OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.from_location_id IS NOT OLD.from_location_id OR NEW.to_location_id IS NOT OLD.to_location_id
      OR NEW.from_account_id IS NOT OLD.from_account_id OR NEW.from_currency_id IS NOT OLD.from_currency_id
      OR NEW.to_account_id IS NOT OLD.to_account_id OR NEW.to_currency_id IS NOT OLD.to_currency_id
      OR NEW.amount_sum IS NOT OLD.amount_sum)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted inventory journal');
END;
-- +goose StatementEnd

DROP TRIGGER exchange_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER exchange_table_posted_update BEFORE UPDATE ON exchange_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.counterparty_id IS NOT OLD.counterparty_id
      OR NEW.note IS NOT OLD.note OR NEW.from_account_id IS NOT OLD.from_account_id
      OR NEW.from_amount IS NOT OLD.from_amount OR NEW.to_account_id IS NOT OLD.to_account_id
      OR NEW.to_amount IS NOT OLD.to_amount)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted exchange');
END;
-- +goose StatementEnd

DROP TRIGGER contract_loan_amend_posted_update;
-- +goose StatementBegin
CREATE TRIGGER contract_loan_amend_posted_update BEFORE UPDATE ON contract_loan_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id OR NEW.new_rate IS NOT OLD.new_rate OR NEW.new_amount IS NOT OLD.new_amount OR NEW.new_payments_count IS NOT OLD.new_payments_count OR NEW.new_repayment_kind_id IS NOT OLD.new_repayment_kind_id OR NEW.new_interest_account_id IS NOT OLD.new_interest_account_id OR NEW.new_payment_account_id IS NOT OLD.new_payment_account_id OR NEW.new_period_kind IS NOT OLD.new_period_kind OR NEW.new_day_no IS NOT OLD.new_day_no))
  OR ((NEW.old_rate IS NOT OLD.old_rate OR NEW.old_amount IS NOT OLD.old_amount OR NEW.old_payments_count IS NOT OLD.old_payments_count OR NEW.old_repayment_kind_id IS NOT OLD.old_repayment_kind_id OR NEW.old_interest_account_id IS NOT OLD.old_interest_account_id OR NEW.old_payment_account_id IS NOT OLD.old_payment_account_id OR NEW.old_period_kind IS NOT OLD.old_period_kind OR NEW.old_day_no IS NOT OLD.old_day_no) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

DROP TRIGGER contract_work_amend_posted_update;
-- +goose StatementBegin
CREATE TRIGGER contract_work_amend_posted_update BEFORE UPDATE ON contract_work_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id OR NEW.new_salary IS NOT OLD.new_salary OR NEW.new_income_account_id IS NOT OLD.new_income_account_id))
  OR ((NEW.old_salary IS NOT OLD.old_salary OR NEW.old_income_account_id IS NOT OLD.old_income_account_id) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

DROP TRIGGER contract_deposit_amend_posted_update;
-- +goose StatementBegin
CREATE TRIGGER contract_deposit_amend_posted_update BEFORE UPDATE ON contract_deposit_amend
WHEN (EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
      AND (NEW.batch_id IS NOT OLD.batch_id OR NEW.kind_id IS NOT OLD.kind_id OR NEW.currency_id IS NOT OLD.currency_id OR NEW.new_rate IS NOT OLD.new_rate OR NEW.new_capitalization IS NOT OLD.new_capitalization OR NEW.new_interest_account_id IS NOT OLD.new_interest_account_id OR NEW.new_payout_account_id IS NOT OLD.new_payout_account_id))
  OR ((NEW.old_rate IS NOT OLD.old_rate OR NEW.old_capitalization IS NOT OLD.old_capitalization OR NEW.old_interest_account_id IS NOT OLD.old_interest_account_id OR NEW.old_payout_account_id IS NOT OLD.old_payout_account_id) AND NOT EXISTS (SELECT 1 FROM ledger_auto_bypass))
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted contract amendment; previous values are set and cleared only by posting');
END;
-- +goose StatementEnd

DROP TRIGGER contract_trans_posted_update;
-- +goose StatementBegin
CREATE TRIGGER contract_trans_posted_update BEFORE UPDATE ON contract_trans
WHEN EXISTS (SELECT 1 FROM contract_batch WHERE id IN (OLD.batch_id, NEW.batch_id) AND posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted contract operation');
END;
-- +goose StatementEnd

DROP TRIGGER contract_batch_posted_update;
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

DROP TRIGGER account_movement_trans_posted_update;
-- +goose StatementBegin
CREATE TRIGGER account_movement_trans_posted_update BEFORE UPDATE ON account_movement_trans
WHEN EXISTS (SELECT 1 FROM account_movement_table WHERE id IN (OLD.batch_id, NEW.batch_id) AND ledger_batch_id IS NOT NULL)
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted account movement');
END;
-- +goose StatementEnd

DROP TRIGGER account_movement_table_posted_update;
-- +goose StatementBegin
CREATE TRIGGER account_movement_table_posted_update BEFORE UPDATE ON account_movement_table
WHEN (OLD.ledger_batch_id IS NOT NULL OR NEW.ledger_batch_id IS NOT NULL)
 AND (NEW.id IS NOT OLD.id OR NEW.date_time IS NOT OLD.date_time OR NEW.note IS NOT OLD.note
      OR NEW.account_id IS NOT OLD.account_id OR NEW.currency_id IS NOT OLD.currency_id)
BEGIN
    SELECT RAISE(ABORT, 'cannot change a posted account movement');
END;
-- +goose StatementEnd

DROP TRIGGER ledger_trans_posted_update;
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_posted_update BEFORE UPDATE ON ledger_trans
WHEN (SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
  OR (SELECT posted FROM ledger_batch WHERE id = NEW.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot update a line of a posted batch');
END;
-- +goose StatementEnd
