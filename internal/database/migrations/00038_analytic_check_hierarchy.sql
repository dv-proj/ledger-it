-- +goose Up
-- Признак аналитики "проверять иерархию": значение аналитики в проводках документа должно совпадать со значением
-- набора по умолчанию счета проводки или лежать ниже него. Данные не меняются: существующие аналитики получают 0
-- (не проверять).
ALTER TABLE analytic_table ADD COLUMN check_hierarchy INTEGER NOT NULL DEFAULT 0
    CHECK (check_hierarchy IN (0, 1));

-- +goose Down
ALTER TABLE analytic_table DROP COLUMN check_hierarchy;
