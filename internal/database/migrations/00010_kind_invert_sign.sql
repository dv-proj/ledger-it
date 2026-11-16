-- +goose Up
-- Признак показа остатков счетов вида с обратным знаком (пассивы, капитал, доходы). В БД остатки всегда
-- хранятся в учетном знаке (дебет +, кредит -): инверсия - только отображение.
ALTER TABLE ledger_kind ADD COLUMN invert_sign INTEGER NOT NULL DEFAULT 0
    CHECK (invert_sign IN (0, 1));

UPDATE ledger_kind SET invert_sign = CASE id
    WHEN 'liabilities' THEN 1
    WHEN 'equity' THEN 1
    WHEN 'income' THEN 1
    ELSE 0 END;

-- +goose Down
ALTER TABLE ledger_kind DROP COLUMN invert_sign;
