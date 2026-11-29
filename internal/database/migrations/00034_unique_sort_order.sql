-- +goose Up
-- sort_order перечислений уникален. В старых БД значения могли совпадать: строка, у которой sort_order совпадает со
-- строкой с меньшим id, переносится в конец (max(sort_order) + 100, + 200, ...); остальные значения не меняются.
-- Новые значения перечислений получают свободный sort_order (sortOrderValue в коде).
CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM account_kind) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM account_kind t WHERE EXISTS (SELECT 1 FROM account_kind o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE account_kind SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = account_kind.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX account_kind_sort_order_uidx ON account_kind (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM ledger_operation) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM ledger_operation t WHERE EXISTS (SELECT 1 FROM ledger_operation o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE ledger_operation SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = ledger_operation.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX ledger_operation_sort_order_uidx ON ledger_operation (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM item_type) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM item_type t WHERE EXISTS (SELECT 1 FROM item_type o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE item_type SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = item_type.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX item_type_sort_order_uidx ON item_type (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM invent_operation) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM invent_operation t WHERE EXISTS (SELECT 1 FROM invent_operation o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE invent_operation SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = invent_operation.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX invent_operation_sort_order_uidx ON invent_operation (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM contract_kind) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM contract_kind t WHERE EXISTS (SELECT 1 FROM contract_kind o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE contract_kind SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = contract_kind.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX contract_kind_sort_order_uidx ON contract_kind (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM contract_state) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM contract_state t WHERE EXISTS (SELECT 1 FROM contract_state o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE contract_state SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = contract_state.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX contract_state_sort_order_uidx ON contract_state (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM contract_operation) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM contract_operation t WHERE EXISTS (SELECT 1 FROM contract_operation o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE contract_operation SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = contract_operation.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
CREATE UNIQUE INDEX contract_operation_sort_order_uidx ON contract_operation (sort_order);

CREATE TEMP TABLE sort_order_fix AS SELECT t.id,
    (SELECT max(sort_order) FROM contract_repayment_kind) + 100 * row_number() OVER (ORDER BY t.sort_order, t.id) AS sort_order
    FROM contract_repayment_kind t WHERE EXISTS (SELECT 1 FROM contract_repayment_kind o WHERE o.sort_order = t.sort_order AND o.id < t.id);
UPDATE contract_repayment_kind SET sort_order = (SELECT f.sort_order FROM sort_order_fix f WHERE f.id = contract_repayment_kind.id)
    WHERE id IN (SELECT id FROM sort_order_fix);
DROP TABLE sort_order_fix;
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
