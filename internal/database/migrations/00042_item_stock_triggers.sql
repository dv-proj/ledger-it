-- +goose Up
-- Остатки номенклатуры (item_stocks) ведут триггеры, а не код приложения: строка остатка - сумма проводок-ТМЦ
-- проведенных операций по (номенклатура, место хранения, партия; 0 - строка средней). Проводка-ТМЦ - та, у которой
-- выбраны номенклатура-ТМЦ (не услуга), место хранения и счет (ledger.PostingLine.AffectsStock). Меняет эти суммы
-- только смена признака проведения операции: проводки проведенной операции не добавляются, не удаляются и не меняют
-- номенклатуру, место, партию, количество и сумму (ledger_trans_posted_*), а счет переносится только на другой счет
-- (объединение счетов; снятие или установку счета у проведенной проводки-ТМЦ запрещает ledger_trans_account_stock).
-- Прямая правка item_stocks запрещена, кроме правки при действующем обходе item_stocks_bypass (пересчет остатков).
-- Данные не меняются: остатки существующих БД уже согласованы с проводками (проверка и исправление - пересчет
-- остатков, RecountItemStocks).

-- Обход защиты остатков номенклатуры, отдельный от ledger_balance_bypass: обход остатков счетов не открывает правку
-- остатков номенклатуры и наоборот. Строка 'posting' живет только внутри тела триггера проведения ниже, строка
-- 'manual' - внутри транзакции кода, который пишет остатки сам (пересчет остатков); при строке 'manual' триггер
-- проведения остатки не меняет - их ведет сам этот код. Как у ledger_balance_bypass, строка не переживает фиксацию:
-- guard указывает на несуществующую строку через отложенный внешний ключ, и COMMIT с оставшейся строкой отклоняется.
CREATE TABLE item_stocks_bypass (
    id    TEXT NOT NULL PRIMARY KEY
        CHECK (id IN ('posting', 'manual')),
    guard TEXT NOT NULL DEFAULT ''
        REFERENCES item_stocks_bypass (id) ON UPDATE RESTRICT ON DELETE RESTRICT
        DEFERRABLE INITIALLY DEFERRED
) STRICT;

-- Строки остатков меняют только триггер проведения ниже и код под обходом.
-- +goose StatementBegin
CREATE TRIGGER item_stocks_guard_insert BEFORE INSERT ON item_stocks
WHEN NOT EXISTS (SELECT 1 FROM item_stocks_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the stock of item ' || NEW.item_id || ' in location ' || NEW.location_id ||
                        ' directly');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_stocks_guard_update BEFORE UPDATE ON item_stocks
WHEN NOT EXISTS (SELECT 1 FROM item_stocks_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the stock of item ' || OLD.item_id || ' in location ' || OLD.location_id ||
                        ' directly');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER item_stocks_guard_delete BEFORE DELETE ON item_stocks
WHEN NOT EXISTS (SELECT 1 FROM item_stocks_bypass)
BEGIN
    SELECT RAISE(ABORT, 'cannot change the stock of item ' || OLD.item_id || ' in location ' || OLD.location_id ||
                        ' directly');
END;
-- +goose StatementEnd

-- Проведение операции прибавляет к строкам остатков итоги ее проводок-ТМЦ по (номенклатура, место, партия), снятие
-- проведения - вычитает; ключи с нулевыми итогами количества и суммы пропускаются. Нет строки - создается (отдельной
-- вставкой после UPDATE: в UPSERT SQLite проверяет CHECK вставляемой строки с изменением до конфликта); строка
-- партии, ставшая 0/0, удаляется (запись item_lot остается), строка средней остается с нулями.
-- Перед правкой проверяется каждый ключ (отсутствующая строка - 0/0): переполнение количества или суммы - ошибка
-- 'item stock overflow', недопустимый итог (отрицательные количество или сумма, сумма без количества) - 'item stock
-- insufficient'; в тексте - id номенклатуры, места, партии и операции. Сообщается первый ключ в порядке: строки
-- средней, затем партии, по возрастанию ключа. Переполнение суммы проводок одного ключа в операции - ошибка sum()
-- 'integer overflow'. Код приложения сводит эти тексты к нарушениям операции.
-- Триггер создан позже ledger_batch_posted_balance и поэтому срабатывает раньше него (SQLite выполняет триггеры
-- одного события от последнего созданного): нарушение остатка сообщается раньше переполнения остатка счета.
-- +goose StatementBegin
CREATE TRIGGER ledger_batch_posted_stock AFTER UPDATE OF posted ON ledger_batch
WHEN NEW.posted IS NOT OLD.posted
 AND NOT EXISTS (SELECT 1 FROM item_stocks_bypass WHERE id = 'manual')
BEGIN
    INSERT INTO item_stocks_bypass (id) VALUES ('posting');
    SELECT RAISE(ABORT, msg) FROM (
        SELECT CASE WHEN typeof(ifnull(s.qty, 0) + d.qty) <> 'integer' OR typeof(ifnull(s.amount, 0) + d.amount) <> 'integer'
                    THEN 'item stock overflow' ELSE 'item stock insufficient' END ||
               ': item ' || d.item_id || ', location ' || d.location_id || ', lot ' || d.lot || ', batch ' || NEW.id AS msg
          FROM (SELECT t.item_id, t.location_id, ifnull(t.item_lot_id, 0) AS lot,
                       CASE WHEN NEW.posted = 1 THEN sum(t.qty) ELSE -sum(t.qty) END AS qty,
                       CASE WHEN NEW.posted = 1 THEN sum(t.amount) ELSE -sum(t.amount) END AS amount
                  FROM ledger_trans t JOIN item i ON i.id = t.item_id
                 WHERE t.ledger_batch_id = NEW.id AND i.item_type_id = 'item'
                   AND t.location_id IS NOT NULL AND t.ledger_account_id IS NOT NULL
                 GROUP BY t.item_id, t.location_id, ifnull(t.item_lot_id, 0)
                HAVING sum(t.qty) <> 0 OR sum(t.amount) <> 0) AS d
          LEFT JOIN item_stocks s ON s.item_id = d.item_id AND s.location_id = d.location_id AND s.item_lot_id = d.lot
         WHERE typeof(ifnull(s.qty, 0) + d.qty) <> 'integer' OR typeof(ifnull(s.amount, 0) + d.amount) <> 'integer'
            OR ifnull(s.qty, 0) + d.qty < 0 OR ifnull(s.amount, 0) + d.amount < 0
            OR (ifnull(s.qty, 0) + d.qty = 0 AND ifnull(s.amount, 0) + d.amount > 0)
         ORDER BY d.lot <> 0, d.item_id, d.location_id, d.lot
         LIMIT 1);
    UPDATE item_stocks SET qty = item_stocks.qty + d.qty, amount = item_stocks.amount + d.amount
      FROM (SELECT t.item_id, t.location_id, ifnull(t.item_lot_id, 0) AS lot,
                 CASE WHEN NEW.posted = 1 THEN sum(t.qty) ELSE -sum(t.qty) END AS qty,
                 CASE WHEN NEW.posted = 1 THEN sum(t.amount) ELSE -sum(t.amount) END AS amount
            FROM ledger_trans t JOIN item i ON i.id = t.item_id
           WHERE t.ledger_batch_id = NEW.id AND i.item_type_id = 'item'
             AND t.location_id IS NOT NULL AND t.ledger_account_id IS NOT NULL
           GROUP BY t.item_id, t.location_id, ifnull(t.item_lot_id, 0)
          HAVING sum(t.qty) <> 0 OR sum(t.amount) <> 0) AS d
     WHERE item_stocks.item_id = d.item_id AND item_stocks.location_id = d.location_id
       AND item_stocks.item_lot_id = d.lot;
    INSERT INTO item_stocks (item_id, location_id, item_lot_id, qty, amount)
    SELECT d.item_id, d.location_id, d.lot, d.qty, d.amount
      FROM (SELECT t.item_id, t.location_id, ifnull(t.item_lot_id, 0) AS lot,
                 CASE WHEN NEW.posted = 1 THEN sum(t.qty) ELSE -sum(t.qty) END AS qty,
                 CASE WHEN NEW.posted = 1 THEN sum(t.amount) ELSE -sum(t.amount) END AS amount
            FROM ledger_trans t JOIN item i ON i.id = t.item_id
           WHERE t.ledger_batch_id = NEW.id AND i.item_type_id = 'item'
             AND t.location_id IS NOT NULL AND t.ledger_account_id IS NOT NULL
           GROUP BY t.item_id, t.location_id, ifnull(t.item_lot_id, 0)
          HAVING sum(t.qty) <> 0 OR sum(t.amount) <> 0) AS d
     WHERE NOT EXISTS (SELECT 1 FROM item_stocks s
                        WHERE s.item_id = d.item_id AND s.location_id = d.location_id AND s.item_lot_id = d.lot);
    DELETE FROM item_stocks
     WHERE item_lot_id <> 0 AND qty = 0 AND amount = 0
       AND (item_id, location_id, item_lot_id) IN (
           SELECT t.item_id, t.location_id, t.item_lot_id FROM ledger_trans t
            WHERE t.ledger_batch_id = NEW.id AND t.item_lot_id IS NOT NULL);
    DELETE FROM item_stocks_bypass WHERE id = 'posting';
END;
-- +goose StatementEnd

-- Счет проведенной проводки-ТМЦ переносится только на другой счет (объединение счетов): снятие или установка счета
-- изменили бы ее участие в остатках номенклатуры.
-- +goose StatementBegin
CREATE TRIGGER ledger_trans_account_stock BEFORE UPDATE OF ledger_account_id ON ledger_trans
WHEN (OLD.ledger_account_id IS NULL) <> (NEW.ledger_account_id IS NULL)
 AND OLD.location_id IS NOT NULL
 AND (SELECT item_type_id FROM item WHERE id = OLD.item_id) = 'item'
 AND (SELECT posted FROM ledger_batch WHERE id = OLD.ledger_batch_id) = 1
BEGIN
    SELECT RAISE(ABORT, 'cannot set or clear the account of posted stock line ' || OLD.id);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER ledger_trans_account_stock;
DROP TRIGGER ledger_batch_posted_stock;
DROP TRIGGER item_stocks_guard_delete;
DROP TRIGGER item_stocks_guard_update;
DROP TRIGGER item_stocks_guard_insert;
DROP TABLE item_stocks_bypass;
