-- +goose Up
-- Составной индекс проводок по номенклатуре и складу: история ключа остатка (fifoChronology/readFIFOKeyHistory) иначе
-- читает все проводки склада по ledger_trans_location_id_idx, и проведение документов замедляется с ростом истории.
-- Данные не меняются.
CREATE INDEX ledger_trans_item_location_idx ON ledger_trans (item_id, location_id);

-- +goose Down
DROP INDEX ledger_trans_item_location_idx;
