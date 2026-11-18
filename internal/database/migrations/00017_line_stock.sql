-- +goose Up
-- Номенклатура, место хранения и количество в проводках. Колонки необязательны: проводка без номенклатуры
-- (и черновая) остается прежней. qty - в минимальных единицах единицы измерения номенклатуры (unit.denom),
-- со знаком суммы: приход (дебет) положителен, расход (кредит) отрицателен; 0 - без движения количества
-- (переоценка). Существующие триггеры ledger_trans (защита проведенных операций, виртуальный счет) срабатывают
-- на строки целиком и новых колонок не касаются.
ALTER TABLE ledger_trans ADD COLUMN location_id INTEGER NULL
    REFERENCES location (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
ALTER TABLE ledger_trans ADD COLUMN item_id INTEGER NULL
    REFERENCES item (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
ALTER TABLE ledger_trans ADD COLUMN qty INTEGER NOT NULL DEFAULT 0;

CREATE INDEX ledger_trans_location_id_idx ON ledger_trans (location_id);
CREATE INDEX ledger_trans_item_id_idx ON ledger_trans (item_id);

-- +goose Down
DROP INDEX ledger_trans_item_id_idx;
DROP INDEX ledger_trans_location_id_idx;
ALTER TABLE ledger_trans DROP COLUMN qty;
ALTER TABLE ledger_trans DROP COLUMN item_id;
ALTER TABLE ledger_trans DROP COLUMN location_id;
