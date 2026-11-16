-- +goose Up
-- Порядок показа значений перечислений: шаг 100, чтобы можно было вставлять значения между ними.
ALTER TABLE ledger_kind ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;
ALTER TABLE ledger_operation ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;

UPDATE ledger_kind SET sort_order = CASE id
    WHEN 'assets' THEN 100
    WHEN 'liabilities' THEN 200
    WHEN 'equity' THEN 300
    WHEN 'income' THEN 400
    WHEN 'expenses' THEN 500
    ELSE 0 END;
UPDATE ledger_operation SET sort_order = 100 WHERE id = 'money_move';

-- +goose Down
ALTER TABLE ledger_operation DROP COLUMN sort_order;
ALTER TABLE ledger_kind DROP COLUMN sort_order;
