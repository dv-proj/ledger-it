-- Черновики операций: операция с отменённым проведением (или записанная без проведения) остаётся в журнале
-- без проводок и хранит исходные параметры документа, чтобы его можно было исправить и провести снова.

-- 1 = черновик: проводок нет, остатки и отчёты операцию не видят.
ALTER TABLE transactions ADD COLUMN is_draft INTEGER NOT NULL DEFAULT 0 CHECK (is_draft IN (0,1));
-- Исходные параметры документа: JSON {"method": "<Service>.<Rpc>", "params": {…}}; NULL — не сохранены.
ALTER TABLE transactions ADD COLUMN params TEXT;

-- Проведённую операцию менять нельзя (кроме шапки); у черновика и при проведении/отмене проведения
-- дата, вид и тип меняются. Дата не может уйти в закрытый период.
DROP TRIGGER trg_txn_bu;
CREATE TRIGGER trg_txn_bu BEFORE UPDATE ON transactions BEGIN
    SELECT RAISE(ABORT, 'PERIOD_CLOSED')
     WHERE MIN(OLD.date, NEW.date) <= COALESCE((SELECT MAX(date_to) FROM periods WHERE status = 'closed'), 0);
    SELECT RAISE(ABORT, 'TXN_DATE_IMMUTABLE') WHERE NEW.date <> OLD.date AND OLD.is_draft = 0 AND NEW.is_draft = 0;
    SELECT RAISE(ABORT, 'TXN_KIND_IMMUTABLE')
     WHERE (NEW.kind <> OLD.kind OR NEW.operation_type <> OLD.operation_type) AND OLD.is_draft = 0 AND NEW.is_draft = 0;
    SELECT RAISE(ABORT, 'DRAFT_HAS_POSTINGS')
     WHERE NEW.is_draft = 1 AND EXISTS (SELECT 1 FROM postings WHERE txn_id = NEW.id);
END;

-- У черновика нет проводок.
CREATE TRIGGER trg_postings_draft_bi BEFORE INSERT ON postings BEGIN
    SELECT RAISE(ABORT, 'TXN_IS_DRAFT')
     WHERE (SELECT is_draft FROM transactions WHERE id = NEW.txn_id) = 1;
END;
