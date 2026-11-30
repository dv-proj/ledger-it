-- +goose Up
-- Аналитика строки закупки и строки складского журнала (у журнала - только поступление и списание; это проверяет
-- код): NULL - не задана. При разноске проводки строки получают объединение набора шапки и набора строки. Строки
-- разнесенных документов защищены прежними триггерами (*_posted_update - на любой столбец). Данные не меняются:
-- существующие строки получают NULL.
ALTER TABLE purch_line ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
ALTER TABLE invent_trans ADD COLUMN analytic_set_id INTEGER NULL
    REFERENCES analytic_set (id) ON UPDATE RESTRICT ON DELETE RESTRICT;
CREATE INDEX purch_line_analytic_set_id_idx ON purch_line (analytic_set_id);
CREATE INDEX invent_trans_analytic_set_id_idx ON invent_trans (analytic_set_id);

-- +goose Down
DROP INDEX invent_trans_analytic_set_id_idx;
DROP INDEX purch_line_analytic_set_id_idx;
ALTER TABLE invent_trans DROP COLUMN analytic_set_id;
ALTER TABLE purch_line DROP COLUMN analytic_set_id;
