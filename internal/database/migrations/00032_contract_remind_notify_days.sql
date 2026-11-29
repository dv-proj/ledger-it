-- +goose Up
-- Диапазон уведомления правила напоминаний: за сколько дней (0-366) до даты операции по правилу показывать ее в списке
-- договоров; NULL - не показывать (в отчет ближайших операций дата попадает). Это не условие договора: меняется и после
-- открытия. Существующие правила получают 3 дня (значение по умолчанию); остальные данные не меняются.
ALTER TABLE contract_remind_rule ADD COLUMN notify_days INTEGER DEFAULT 3
    CHECK (notify_days IS NULL OR notify_days BETWEEN 0 AND 366);

-- +goose Down
ALTER TABLE contract_remind_rule DROP COLUMN notify_days;
