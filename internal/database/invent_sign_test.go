package database

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// newSignEnv добавляет к среде журнала тип операции со знаком (signed): корректировку код пока не создает.
func newSignEnv(t *testing.T) *inventEnv {
	t.Helper()
	env := newInventEnv(t)
	if err := env.exec(`INSERT INTO invent_operation (id, label, sort_order, sign_mode) VALUES ('adj', 'Adjustment', 900, 'signed')`); err != nil {
		t.Fatal(err)
	}
	return env
}

// journalOf вставляет журнал типа op и возвращает его id.
func (e *inventEnv) journalOf(op string) int64 {
	e.t.Helper()
	if err := e.exec(`INSERT INTO invent_journal (invent_operation_id, to_location_id) VALUES (?, ?)`, op, e.loc); err != nil {
		e.t.Fatal(err)
	}
	return e.queryInt(`SELECT max(id) FROM invent_journal`)
}

// journalByID читает журнал по id через список журналов.
func (e *inventEnv) journalByID(id ledger.InventJournalID) (ledger.InventJournal, error) {
	list, err := e.svc.ListInventJournals(e.ctx, ledger.InventFilter{})
	for _, j := range list {
		if j.ID == id {
			return j, err
		}
	}
	return ledger.InventJournal{}, err
}

// Столбец sign_mode: тип, обязательность, допустимые значения, значения строк, которые добавляет код, на любом языке.
func TestInventOperationSignMode(t *testing.T) {
	env := newInventEnv(t)
	if n := env.queryInt(`SELECT count(*) FROM pragma_table_info('invent_operation') WHERE name = 'sign_mode' AND type = 'TEXT' AND "notnull" = 1`); n != 1 {
		t.Error("invent_operation.sign_mode must be a NOT NULL TEXT column")
	}
	if got := env.queryStr(`SELECT group_concat(id || '=' || sign_mode, ';') FROM (SELECT * FROM invent_operation ORDER BY sort_order)`); got != "income=positive;transfer=positive;correction=signed;writeoff=negative" {
		t.Errorf("sign modes = %q", got)
	}
	for _, m := range []string{"positive", "negative", "signed"} {
		if err := env.exec(`INSERT INTO invent_operation (id, label, sort_order, sign_mode) VALUES (?, ?, 1, ?)`, "t_"+m, "T "+m, m); err != nil {
			t.Errorf("mode %s: %v", m, err)
		}
	}
	env.wantErr("unknown mode", "CHECK", `INSERT INTO invent_operation (id, label, sort_order, sign_mode) VALUES ('x', 'X', 1, 'abs')`)
	env.wantErr("no mode", "NOT NULL", `INSERT INTO invent_operation (id, label, sort_order) VALUES ('y', 'Y', 1)`)
	// Дескриптор кода совпадает со строками БД.
	for _, o := range ledger.InventOperations() {
		if got := env.queryStr(`SELECT sign_mode FROM invent_operation WHERE id = ?`, string(o)); got != string(o.SignMode()) {
			t.Errorf("%s: sign_mode = %q, descriptor %q", o, got, o.SignMode())
		}
	}
	if ledger.InventSignNegative.Factor() != -1 || ledger.InventSignPositive.Factor() != 1 || ledger.InventSignSigned.Factor() != 1 {
		t.Error("unexpected sign factors")
	}
}

// Знак количества и суммы строк по sign_mode операции: вставка и изменение, парность знаков в 'signed'.
func TestInventLineSignTriggers(t *testing.T) {
	env := newSignEnv(t)
	item := itoa(int64(env.item))
	ins := func(j int64, qty, amount int) string {
		return `INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount) VALUES (` + itoa(j) + `, ` + item + `, ` + itoa(int64(qty)) + `, ` + itoa(int64(amount)) + `)`
	}
	const trig = "sign of an inventory line"
	pos, neg, sgn := env.journalOf("income"), env.journalOf("writeoff"), env.journalOf("adj")
	for _, tc := range []struct {
		name    string
		j       int64
		q, a    int
		wantErr string
	}{
		{"positive ok", pos, 3, 100, ""}, {"positive zero amount", pos, 3, 0, ""}, {"positive zero qty", pos, 0, 0, ""},
		{"positive negative qty", pos, -1, 0, trig}, {"positive negative amount", pos, 1, -1, trig},
		{"positive both negative", pos, -1, -1, trig},
		{"negative ok", neg, -3, -100, ""}, {"negative zero amount", neg, -3, 0, ""}, {"negative zero qty", neg, 0, 0, ""},
		{"negative positive qty", neg, 1, 0, trig}, {"negative positive amount", neg, -1, 1, trig},
		{"negative both positive", neg, 1, 1, trig},
		{"signed positive", sgn, 3, 100, ""}, {"signed negative", sgn, -3, -100, ""}, {"signed zero amount", sgn, -3, 0, ""},
		{"signed zero qty", sgn, 0, 0, ""}, {"signed zero qty negative amount", sgn, 0, -5, ""},
		{"signed mixed 1", sgn, 3, -100, "CHECK"}, {"signed mixed 2", sgn, -3, 100, "CHECK"},
	} {
		if tc.wantErr == "" {
			if err := env.exec(ins(tc.j, tc.q, tc.a)); err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
			continue
		}
		env.wantErr(tc.name, tc.wantErr, ins(tc.j, tc.q, tc.a))
	}
	// Изменение значений строки проверяется тем же правилом.
	pl := env.queryInt(`SELECT min(id) FROM invent_trans WHERE invent_journal_id = ?`, pos)
	nl := env.queryInt(`SELECT min(id) FROM invent_trans WHERE invent_journal_id = ?`, neg)
	sl := env.queryInt(`SELECT min(id) FROM invent_trans WHERE invent_journal_id = ?`, sgn)
	env.wantErr("update positive qty", trig, `UPDATE invent_trans SET qty = -1, amount = 0 WHERE id = ?`, pl)
	env.wantErr("update positive amount", trig, `UPDATE invent_trans SET amount = -1 WHERE id = ?`, pl)
	env.wantErr("update negative qty", trig, `UPDATE invent_trans SET qty = 1, amount = 0 WHERE id = ?`, nl)
	env.wantErr("update negative amount", trig, `UPDATE invent_trans SET amount = 1 WHERE id = ?`, nl)
	env.wantErr("update signed mixed", "CHECK", `UPDATE invent_trans SET qty = 5, amount = -5 WHERE id = ?`, sl)
	env.wantErr("move to other journal", trig, `UPDATE invent_trans SET invent_journal_id = ? WHERE id = ?`, pos, nl)
	for name, q := range map[string]string{
		"update positive": `UPDATE invent_trans SET qty = 7, amount = 70 WHERE id = ` + itoa(pl),
		"update negative": `UPDATE invent_trans SET qty = -7, amount = -70 WHERE id = ` + itoa(nl),
		"update signed":   `UPDATE invent_trans SET qty = -7, amount = -70 WHERE id = ` + itoa(sl),
	} {
		if err := env.exec(q); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Знак суммы шапки по sign_mode операции: вставка, смена суммы и смена типа операции.
func TestInventJournalSignTriggers(t *testing.T) {
	env := newSignEnv(t)
	const trig = "sign of an inventory journal amount"
	insert := func(op string, amount int) error {
		return env.exec(`INSERT INTO invent_journal (invent_operation_id, to_location_id, amount_sum) VALUES (?, ?, ?)`, op, env.loc, amount)
	}
	for _, tc := range []struct {
		op      string
		amount  int
		wantErr bool
	}{
		{"income", 5, false}, {"income", 0, false}, {"income", -5, true},
		{"writeoff", -5, false}, {"writeoff", 0, false}, {"writeoff", 5, true},
		{"adj", 5, false}, {"adj", -5, false}, {"adj", 0, false},
	} {
		err := insert(tc.op, tc.amount)
		if (err != nil) != tc.wantErr {
			t.Errorf("insert %s %d: err = %v", tc.op, tc.amount, err)
		}
	}
	pos, neg, sgn := env.journalOf("income"), env.journalOf("writeoff"), env.journalOf("adj")
	env.wantErr("update positive", trig, `UPDATE invent_journal SET amount_sum = -1 WHERE id = ?`, pos)
	env.wantErr("update negative", trig, `UPDATE invent_journal SET amount_sum = 1 WHERE id = ?`, neg)
	if err := env.exec(`UPDATE invent_journal SET amount_sum = -9 WHERE id = ?`, sgn); err != nil {
		t.Errorf("update signed: %v", err)
	}
	// Смена типа: накопленная сумма должна подходить новому типу.
	env.wantErr("signed negative to positive", trig, `UPDATE invent_journal SET invent_operation_id = 'income' WHERE id = ?`, sgn)
	if err := env.exec(`UPDATE invent_journal SET invent_operation_id = 'writeoff' WHERE id = ?`, sgn); err != nil {
		t.Errorf("signed negative to negative: %v", err)
	}
	if err := env.exec(`UPDATE invent_journal SET amount_sum = -3 WHERE id = ?`, neg); err != nil {
		t.Errorf("update negative: %v", err)
	}
	if err := env.exec(`UPDATE invent_journal SET amount_sum = 3 WHERE id = ?`, pos); err != nil {
		t.Errorf("update positive: %v", err)
	}
}

// Списание хранится в БД с неположительными qty, amount и amount_sum (и до, и после разноски, и после отмены), а
// домен и API получают неотрицательные величины; поступление хранится как есть.
func TestWriteoffStoresNegativeValues(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	in := env.wo(env.ln(2, 600, env.usd2), env.ln(1, 0, env.usd2))
	j := env.newJ(in)
	checkStored := func(stage string, wantSum int64) {
		t.Helper()
		if got := env.queryInt(`SELECT amount_sum FROM invent_journal WHERE id = ?`, int64(j.ID)); got != wantSum {
			t.Errorf("%s: stored amount_sum = %d, want %d", stage, got, wantSum)
		}
		if got := env.queryStr(`SELECT group_concat(qty || '/' || amount, ';') FROM (SELECT * FROM invent_trans
		  WHERE invent_journal_id = ? ORDER BY id)`, int64(j.ID)); got != "-2/-600;-1/0" {
			t.Errorf("%s: stored lines = %q", stage, got)
		}
		cur, err := env.journalByID(j.ID)
		if err != nil || cur.AmountSum != ledger.Amount(-wantSum) || len(cur.Lines) != 2 || cur.Lines[0].Qty != 2 ||
			cur.Lines[0].Amount != 600 || cur.Lines[1].Qty != 1 || cur.Lines[1].Amount != 0 {
			t.Errorf("%s: journal = %+v, err = %v", stage, cur, err)
		}
	}
	if j.AmountSum != 600 || j.Lines[0].Qty != 2 || j.Lines[0].Amount != 600 {
		t.Errorf("created journal = %+v", j)
	}
	checkStored("draft", -600)
	posted := env.postJ(j.ID)
	if posted.AmountSum != 600 || posted.Lines[0].Qty != 2 {
		t.Errorf("posted journal = %+v", posted)
	}
	checkStored("posted", -600)
	env.unpostJ(j.ID)
	checkStored("unposted", -600)
	// Изменение черновика заменяет строки с тем же знаком в БД.
	in.Lines = in.Lines[:1]
	in.Lines[0].Qty, in.Lines[0].Amount = 3, 900
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || len(vs) > 0 {
		t.Fatalf("update: violations = %v, err = %v", vs, err)
	}
	if got := env.queryStr(`SELECT group_concat(qty || '/' || amount, ';') FROM invent_trans WHERE invent_journal_id = ?`, int64(j.ID)); got != "-3/-900" {
		t.Errorf("stored lines after update = %q", got)
	}
	// Поступление хранится как есть.
	if got := env.queryStr(`SELECT group_concat(qty || '/' || amount, ';') FROM invent_trans t JOIN invent_journal j ON j.id = t.invent_journal_id
	  WHERE j.invent_operation_id = 'income'`); got != "5/1500" {
		t.Errorf("stored income lines = %q", got)
	}
	if got := env.queryInt(`SELECT amount_sum FROM invent_journal WHERE invent_operation_id = 'income'`); got != 1500 {
		t.Errorf("stored income amount_sum = %d", got)
	}
}

// Отрицательные величины при сохранении журнала поступления и списания - нарушения (знак в БД ставит код).
func TestInventSaveRejectsNegativeInput(t *testing.T) {
	env := newInventEnv(t)
	for name, in := range map[string]ledger.InventInput{
		"income qty":    env.in(env.ln(-1, 10, env.usd2)),
		"income amount": env.in(env.ln(1, -10, env.usd2)),
		"writeoff qty":  env.wo(env.ln(-1, 10, env.usd2)),
		"writeoff amnt": env.wo(env.ln(1, -10, env.usd2)),
	} {
		if _, vs, err := env.svc.CreateInventJournal(env.ctx, in); err != nil || len(vs) != 1 {
			t.Errorf("%s: violations = %v, err = %v", name, vs, err)
		}
	}
	in := env.wo(env.ln(1, 10, env.usd2))
	in.AmountSum = -1
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, in); err != nil || len(vs) != 1 || vs[0].Field != ledger.FieldInventAmountSum {
		t.Errorf("amount_sum: violations = %v, err = %v", vs, err)
	}
}

// Низкоуровневые функции записи и чтения знака не знают: пишут и читают ровно переданные значения, а сервис переводит
// доменные значения в хранимые и обратно.
func TestInventLowLevelStoresAsGiven(t *testing.T) {
	env := newInventEnv(t)
	db := env.svc.DB()
	in := env.wo(env.ln(-3, -100, env.usd))
	in.DateTime = inventDT
	resolved, vs, err := resolveInventInput(env.ctx, db, in)
	if err != nil || len(vs) > 0 {
		t.Fatalf("resolve: %v, %+v", err, vs)
	}
	resolved.amountSum = -100
	tx, err := db.BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// Значения уже хранимые (неположительные у списания): запись и чтение не меняют их.
	id, err := insertInventJournal(env.ctx, tx, in, resolved)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := readInventJournal(env.ctx, tx, id)
	if err != nil {
		t.Fatal(err)
	}
	if raw.AmountSum != -100 || len(raw.Lines) != 1 || raw.Lines[0].Qty != -3 || raw.Lines[0].Amount != -100 {
		t.Errorf("raw read = %d, %+v", raw.AmountSum, raw.Lines)
	}
	if err = setInventAmountSum(env.ctx, tx, id, -50); err != nil {
		t.Fatal(err)
	}
	var sum, qty, amount int64
	if err = tx.QueryRowContext(env.ctx, `SELECT j.amount_sum, t.qty, t.amount FROM invent_journal j
	  JOIN invent_trans t ON t.invent_journal_id = j.id WHERE j.id = ?`, int64(id)).Scan(&sum, &qty, &amount); err != nil {
		t.Fatal(err)
	}
	if sum != -50 || qty != -3 || amount != -100 {
		t.Errorf("stored = %d, %d, %d", sum, qty, amount)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Сервис: домен - неотрицательные, в БД - неположительные.
	j := env.newJ(env.wo(env.ln(4, 80, env.usd)))
	if j.AmountSum != 80 || j.Lines[0].Qty != 4 || j.Lines[0].Amount != 80 {
		t.Errorf("service result = %d, %+v", j.AmountSum, j.Lines)
	}
	if got := env.queryInt(`SELECT amount_sum FROM invent_journal WHERE id = ?`, int64(j.ID)); got != -80 {
		t.Errorf("stored amount_sum = %d", got)
	}
	if got := env.queryInt(`SELECT qty FROM invent_trans WHERE invent_journal_id = ?`, int64(j.ID)); got != -4 {
		t.Errorf("stored qty = %d", got)
	}
}
