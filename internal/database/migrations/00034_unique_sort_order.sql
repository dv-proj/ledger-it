-- +goose Up
-- sort_order перечислений уникален. Существующие значения перенумеровываются с шагом 100 с сохранением порядка
-- показа (sort_order, id): в старых БД значения могли совпадать. Новые значения получают свободный sort_order (sortOrderValue).
UPDATE account_kind SET sort_order = 100 * (1 + (SELECT count(*) FROM account_kind o
    WHERE o.sort_order < account_kind.sort_order OR (o.sort_order = account_kind.sort_order AND o.id < account_kind.id)));
UPDATE ledger_operation SET sort_order = 100 * (1 + (SELECT count(*) FROM ledger_operation o
    WHERE o.sort_order < ledger_operation.sort_order OR (o.sort_order = ledger_operation.sort_order AND o.id < ledger_operation.id)));
UPDATE item_type SET sort_order = 100 * (1 + (SELECT count(*) FROM item_type o
    WHERE o.sort_order < item_type.sort_order OR (o.sort_order = item_type.sort_order AND o.id < item_type.id)));
UPDATE invent_operation SET sort_order = 100 * (1 + (SELECT count(*) FROM invent_operation o
    WHERE o.sort_order < invent_operation.sort_order OR (o.sort_order = invent_operation.sort_order AND o.id < invent_operation.id)));
UPDATE contract_kind SET sort_order = 100 * (1 + (SELECT count(*) FROM contract_kind o
    WHERE o.sort_order < contract_kind.sort_order OR (o.sort_order = contract_kind.sort_order AND o.id < contract_kind.id)));
UPDATE contract_state SET sort_order = 100 * (1 + (SELECT count(*) FROM contract_state o
    WHERE o.sort_order < contract_state.sort_order OR (o.sort_order = contract_state.sort_order AND o.id < contract_state.id)));
UPDATE contract_operation SET sort_order = 100 * (1 + (SELECT count(*) FROM contract_operation o
    WHERE o.sort_order < contract_operation.sort_order OR (o.sort_order = contract_operation.sort_order AND o.id < contract_operation.id)));
UPDATE contract_repayment_kind SET sort_order = 100 * (1 + (SELECT count(*) FROM contract_repayment_kind o
    WHERE o.sort_order < contract_repayment_kind.sort_order
       OR (o.sort_order = contract_repayment_kind.sort_order AND o.id < contract_repayment_kind.id)));

CREATE UNIQUE INDEX account_kind_sort_order_uidx ON account_kind (sort_order);
CREATE UNIQUE INDEX ledger_operation_sort_order_uidx ON ledger_operation (sort_order);
CREATE UNIQUE INDEX item_type_sort_order_uidx ON item_type (sort_order);
CREATE UNIQUE INDEX invent_operation_sort_order_uidx ON invent_operation (sort_order);
CREATE UNIQUE INDEX contract_kind_sort_order_uidx ON contract_kind (sort_order);
CREATE UNIQUE INDEX contract_state_sort_order_uidx ON contract_state (sort_order);
CREATE UNIQUE INDEX contract_operation_sort_order_uidx ON contract_operation (sort_order);
CREATE UNIQUE INDEX contract_repayment_kind_sort_order_uidx ON contract_repayment_kind (sort_order);

-- +goose Down
DROP INDEX contract_repayment_kind_sort_order_uidx;
DROP INDEX contract_operation_sort_order_uidx;
DROP INDEX contract_state_sort_order_uidx;
DROP INDEX contract_kind_sort_order_uidx;
DROP INDEX invent_operation_sort_order_uidx;
DROP INDEX item_type_sort_order_uidx;
DROP INDEX ledger_operation_sort_order_uidx;
DROP INDEX account_kind_sort_order_uidx;
