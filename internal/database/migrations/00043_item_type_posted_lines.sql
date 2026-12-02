-- +goose Up
-- Тип номенклатуры (товар/услуга) нельзя менять, если у номенклатуры есть проводки проведенных операций: от типа
-- зависит, считается ли проводка с местом хранения проводкой-ТМЦ (остаток item_stocks), и смена типа разошлась бы
-- остатки с историей. Данные не меняются.
-- +goose StatementBegin
CREATE TRIGGER item_type_posted_lines_update BEFORE UPDATE OF item_type_id ON item
WHEN NEW.item_type_id <> OLD.item_type_id AND EXISTS (
    SELECT 1 FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
    WHERE t.item_id = NEW.id AND b.posted = 1)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the type of item ' || NEW.id || ' with posted entries');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER item_type_posted_lines_update;
