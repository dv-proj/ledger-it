package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// lineSetFixture - наборы аналитик для тестов аналитики строк: hdr - {COUNTERPARTY: SUP} (набор шапки), over -
// {COUNTERPARTY: OTHER} (заменяет значение шапки), add - {PROJECT: P1} (добавляет аналитику), merged - ожидаемое
// объединение hdr и add (еще не создано).
type lineSetFixture struct {
	hdr, over, add ledger.AnalyticSetID
	p1             ledger.AnalyticValueID
	merged         []ledger.AnalyticPair
}

// newLineSetFixture создает наборы lineSetFixture; hdr - существующий набор шапки (значение COUNTERPARTY).
func (e *testEnv) newLineSetFixture(hdr ledger.AnalyticSetID) lineSetFixture {
	e.t.Helper()
	f := lineSetFixture{hdr: hdr, over: e.newAnalyticSet("OTHER")}
	project := e.createAnalytic("LINEPRJ", "Line project")
	f.p1 = e.createValue(project.ID, 0, "P1").ID
	add, _ := e.addSet(ledger.AnalyticPair{Analytic: project.ID, Value: f.p1})
	f.add = add.ID
	sup := ledger.AnalyticValueID(e.queryInt(`SELECT value_id FROM analytic_set_item WHERE set_id = ?`, int64(hdr)))
	f.merged = []ledger.AnalyticPair{{Analytic: e.counterpartyAnalytic(), Value: sup}, {Analytic: project.ID, Value: f.p1}}
	return f
}

// mergedSet возвращает id набора с составом pairs (0 - его нет).
func (e *testEnv) mergedSet(pairs []ledger.AnalyticPair) ledger.AnalyticSetID {
	e.t.Helper()
	return ledger.AnalyticSetID(e.queryInt(`SELECT ifnull((SELECT id FROM analytic_set WHERE signature = ?), 0)`,
		ledger.AnalyticSignature(pairs)))
}

// batchSets возвращает наборы аналитик проводок операции по порядку (0 - не задан).
func (e *testEnv) batchSets(id ledger.BatchID) []ledger.AnalyticSetID {
	e.t.Helper()
	var res []ledger.AnalyticSetID
	err := scanRows(e.ctx, e.svc.DB(), `SELECT ifnull(analytic_set_id, 0) FROM ledger_trans WHERE ledger_batch_id = ? ORDER BY id`,
		[]any{int64(id)}, func(scan func(...any) error) error {
			var s ledger.AnalyticSetID
			if err := scan(&s); err != nil {
				return err
			}
			res = append(res, s)
			return nil
		})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

// Аналитика строк закупки: сохраняется и читается, неизвестный набор - нарушение; при разноске проводки строки (в том
// числе расходы и списание товара «сразу в расход») получают объединение набора закупки и набора строки, проводка
// шапки - набор закупки. Объединенный набор создается один раз и делает значения аналитик используемыми.
func TestPurchLineAnalyticSets(t *testing.T) {
	env := newDocEnv(t)
	f := env.newLineSetFixture(env.cp)

	bad := env.in(env.goodsLine(1, 10))
	bad.Lines[0].AnalyticSetID = 999999
	if _, vs, err := env.svc.CreatePurchTable(env.ctx, bad); err != nil ||
		!reflect.DeepEqual(violationPairs(vs), [][2]string{{"lines[0].analytic_set_id", ledger.KeyPurchLineAnalyticSetUnknown}}) {
		t.Errorf("unknown line set: %v, %v", vs, err)
	}

	if used, err := analyticValueInUse(env.ctx, env.svc.DB(), f.p1); err != nil || used {
		t.Fatalf("P1 in use before the purchase: %v, %v", used, err)
	}
	over, add, expensed := env.goodsLine(1, 10), env.goodsLine(1, 20), env.goodsLine(1, 30)
	over.AnalyticSetID, add.AnalyticSetID = f.over, f.add
	expensed.AnalyticSetID, expensed.Expensed = f.add, true
	p := env.newP(env.in(env.goodsLine(1, 5), over, add, expensed))
	if got := []ledger.AnalyticSetID{p.Lines[0].AnalyticSet.ID, p.Lines[1].AnalyticSet.ID, p.Lines[2].AnalyticSet.ID,
		p.Lines[3].AnalyticSet.ID}; !reflect.DeepEqual(got, []ledger.AnalyticSetID{0, f.over, f.add, f.add}) ||
		p.Lines[1].AnalyticSet.Code == "" || p.Lines[1].AnalyticSet.Name == "" {
		t.Errorf("saved line sets = %v (%+v)", got, p.Lines[1].AnalyticSet)
	}
	if used, err := analyticValueInUse(env.ctx, env.svc.DB(), f.p1); err != nil || !used {
		t.Errorf("P1 in use by a purchase line: %v, %v", used, err)
	}
	if env.mergedSet(f.merged) != 0 {
		t.Fatal("the merged set exists before posting")
	}

	p = env.postP(p.ID)
	merged := env.mergedSet(f.merged)
	if merged == 0 {
		t.Fatal("the merged set was not created")
	}
	// Шапка; строки: без набора, замена значения (набор строки), добавление аналитики (объединение) дважды; расходы и
	// списание строки «сразу в расход».
	want := []ledger.AnalyticSetID{env.cp, env.cp, f.over, merged, merged, merged, merged}
	if got := env.batchSets(p.BatchID); !reflect.DeepEqual(got, want) {
		t.Errorf("posted sets = %v, want %v", got, want)
	}
	sets := env.queryInt(`SELECT count(*) FROM analytic_set`)
	env.unpostP(p.ID)
	p = env.postP(p.ID)
	if got := env.batchSets(p.BatchID); !reflect.DeepEqual(got, want) || env.queryInt(`SELECT count(*) FROM analytic_set`) != sets {
		t.Errorf("reposted sets = %v, analytic sets %d -> %d", got, sets, env.queryInt(`SELECT count(*) FROM analytic_set`))
	}

	// Разнесенную строку не поменять в обход API.
	env.wantErr("posted line set", "posted purchase", `UPDATE purch_line SET analytic_set_id = NULL WHERE purch_table_id = ?`,
		int64(p.ID))
}

// Аналитика строк складского журнала: у поступления, списания и корректировки сохраняется и читается, неизвестный
// набор - нарушение; проводки строки (по счету склада и парная) получают объединение набора журнала и набора строки
// (без набора журнала - набор строки как есть). У перемещения аналитика строки - неиспользуемое поле.
func TestInventLineAnalyticSets(t *testing.T) {
	env := newJournalEnv(t)
	f := env.newLineSetFixture(env.newAnalyticSet("SUP"))

	bad := env.in(env.ln(1, 10))
	bad.Lines[0].AnalyticSetID = 999999
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, bad); err != nil ||
		!reflect.DeepEqual(violationPairs(vs), [][2]string{{"lines[0].analytic_set_id", ledger.KeyInventLineAnalyticSetUnknown}}) {
		t.Errorf("unknown line set: %v, %v", vs, err)
	}
	tr := ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventTransferOperation, FromLocationID: env.main,
		ToLocationID: env.main, Lines: []ledger.InventLineInput{env.ln(1, 10)}}
	tr.Lines[0].AnalyticSetID = f.add
	if _, vs, err := env.svc.CreateInventJournal(env.ctx, tr); err != nil ||
		!reflect.DeepEqual(violationPairs(vs), [][2]string{{"lines[0].analytic_set_id", ledger.KeyInventFieldUnused}}) {
		t.Errorf("transfer line set: %v, %v", vs, err)
	}

	withSet := func(l ledger.InventLineInput, set ledger.AnalyticSetID) ledger.InventLineInput {
		l.AnalyticSetID = set
		return l
	}
	// Поступление с набором журнала: без набора строки, замена значения, добавление аналитики.
	in := env.in(env.ln(1, 10), withSet(env.ln(2, 20), f.over), withSet(env.ln(3, 30), f.add))
	in.AnalyticSetID = f.hdr
	j := env.newJ(in)
	if got := []ledger.AnalyticSetID{j.Lines[0].AnalyticSet.ID, j.Lines[1].AnalyticSet.ID, j.Lines[2].AnalyticSet.ID}; !reflect.DeepEqual(got,
		[]ledger.AnalyticSetID{0, f.over, f.add}) || j.Lines[2].AnalyticSet.Code == "" {
		t.Errorf("saved line sets = %v (%+v)", got, j.Lines[2].AnalyticSet)
	}
	j = env.postJ(j.ID)
	merged := env.mergedSet(f.merged)
	if merged == 0 {
		t.Fatal("the merged set was not created")
	}
	// Парные проводки строк, затем проводки склада.
	if got, want := env.batchSets(j.BatchID), []ledger.AnalyticSetID{f.hdr, f.over, merged, f.hdr, f.over, merged}; !reflect.DeepEqual(got, want) {
		t.Errorf("income sets = %v, want %v", got, want)
	}

	// Поступление без набора журнала: строки - свой набор как есть.
	j = env.postJ(env.newJ(env.in(env.ln(1, 10), withSet(env.ln(1, 10), f.add))).ID)
	if got, want := env.batchSets(j.BatchID), []ledger.AnalyticSetID{0, f.add, 0, f.add}; !reflect.DeepEqual(got, want) {
		t.Errorf("income without a journal set = %v, want %v", got, want)
	}

	// Списание с набором журнала: строка с добавленной аналитикой получает тот же объединенный набор.
	sets := env.queryInt(`SELECT count(*) FROM analytic_set`)
	wo := env.wo(withSet(env.ln(1, 5), f.add), env.ln(1, 5))
	wo.AnalyticSetID = f.hdr
	j = env.postJ(env.newJ(wo).ID)
	if got, want := env.batchSets(j.BatchID), []ledger.AnalyticSetID{merged, f.hdr, merged, f.hdr}; !reflect.DeepEqual(got, want) {
		t.Errorf("writeoff sets = %v, want %v", got, want)
	}
	if env.queryInt(`SELECT count(*) FROM analytic_set`) != sets {
		t.Error("the merged set was created twice")
	}

	// Корректировка: набор строки сохраняется и читается, при разноске - в проводке склада и парной проводке строки.
	cor := ledger.InventInput{DateTime: inventDT + 300, OperationID: ledger.InventCorrectionOperation, FromLocationID: env.main,
		FromAccountID: env.usd, ToAccountID: env.usd, AnalyticSetID: f.hdr,
		Lines: []ledger.InventLineInput{withSet(env.ln(1, 10), f.add), withSet(env.ln(-1, -5), f.over), env.ln(0, 0)}}
	j = env.newJ(cor)
	if got := []ledger.AnalyticSetID{j.Lines[0].AnalyticSet.ID, j.Lines[1].AnalyticSet.ID, j.Lines[2].AnalyticSet.ID}; !reflect.DeepEqual(got,
		[]ledger.AnalyticSetID{f.add, f.over, 0}) || j.Lines[0].AnalyticSet.Code == "" {
		t.Errorf("saved correction line sets = %v (%+v)", got, j.Lines[0].AnalyticSet)
	}
	j = env.postJ(j.ID)
	// Проводки склада строк 0 и 1, парные строк 0 и 1 (нулевая строка не действует).
	if got, want := env.batchSets(j.BatchID), []ledger.AnalyticSetID{merged, f.over, merged, f.over}; !reflect.DeepEqual(got, want) {
		t.Errorf("correction sets = %v, want %v", got, want)
	}
}

// Аналитика счетов при разноске складского журнала: проводка получает набор по умолчанию своего счета ниже по
// приоритету, чем значения журнала и строки; у аналитики с флагом «проверять иерархию» значение вне поддерева значения
// счета - нарушение на поле набора, где оно задано (строки или журнала), и ничего не создается. Проводки перемещения
// получают только наборы своих счетов.
func TestInventAccountAnalyticSets(t *testing.T) {
	env := newJournalEnv(t)
	prj := env.createAnalytic("INVPRJ", "Project")
	root := env.createValue(prj.ID, 0, "ROOT").ID
	child := env.createValue(prj.ID, root, "CHILD").ID
	other := env.createValue(prj.ID, 0, "OTHER").ID
	dep := env.createAnalytic("INVDEP", "Department")
	d1 := env.createValue(dep.ID, 0, "D1").ID
	if err := env.exec(`UPDATE analytic_table SET check_hierarchy = 1 WHERE id = ?`, int64(prj.ID)); err != nil {
		t.Fatal(err)
	}
	pair := func(a ledger.AnalyticID, v ledger.AnalyticValueID) ledger.AnalyticPair {
		return ledger.AnalyticPair{Analytic: a, Value: v}
	}
	set := func(pairs ...ledger.AnalyticPair) ledger.AnalyticSetID {
		s, _ := env.addSet(pairs...)
		return s.ID
	}
	setDefault := func(acc ledger.AccountID, s ledger.AnalyticSetID) {
		t.Helper()
		if err := env.exec(`UPDATE ledger_accounts SET default_analytic_set_id = ? WHERE id = ?`, int64(s), int64(acc)); err != nil {
			t.Fatal(err)
		}
	}
	// Счет склада MAIN - проект ROOT, парный счет - подразделение D1.
	setDefault(env.usd2, set(pair(prj.ID, root)))
	setDefault(env.usd, set(pair(dep.ID, d1)))

	// Значение строки вне области счета склада - на поле набора строки, значение журнала - на поле набора журнала.
	in := env.in(env.ln(1, 10), env.ln(1, 20))
	in.Lines[0].AnalyticSetID = set(pair(prj.ID, other))
	j := env.newJ(in)
	if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, [][2]string{{"lines[0].analytic_set_id", ledger.KeyAccountAnalyticConflict}}) {
		t.Errorf("line conflict: %v", got)
	}
	in.Lines[0].AnalyticSetID, in.AnalyticSetID = 0, set(pair(prj.ID, other))
	j = env.newJ(in)
	if got := env.postRejectedJ(j.ID); !reflect.DeepEqual(got, [][2]string{{"analytic_set_id", ledger.KeyAccountAnalyticConflict}}) {
		t.Errorf("header conflict: %v", got)
	}

	// Значение строки ниже значения счета подходит; без значения в документе берется значение счета.
	in = env.in(env.ln(2, 10), env.ln(3, 20))
	in.Lines[0].AnalyticSetID = set(pair(prj.ID, child))
	j = env.postJ(env.newJ(in).ID)
	withDepChild := env.mergedSet([]ledger.AnalyticPair{pair(dep.ID, d1), pair(prj.ID, child)})
	dep1, prjRoot, prjChild := env.mergedSet([]ledger.AnalyticPair{pair(dep.ID, d1)}),
		env.mergedSet([]ledger.AnalyticPair{pair(prj.ID, root)}), env.mergedSet([]ledger.AnalyticPair{pair(prj.ID, child)})
	if withDepChild == 0 || dep1 == 0 || prjRoot == 0 || prjChild == 0 {
		t.Fatalf("sets were not created: %d %d %d %d", withDepChild, dep1, prjRoot, prjChild)
	}
	// Парные проводки строк 0 и 1, проводки склада строк 0 и 1.
	if got, want := env.batchSets(j.BatchID), []ledger.AnalyticSetID{withDepChild, dep1, prjChild, prjRoot}; !reflect.DeepEqual(got, want) {
		t.Errorf("income sets = %v, want %v", got, want)
	}

	// Перемещение: только наборы счетов складов (у склада-получателя набора нет).
	wh2 := env.newLocation("WH2", env.postableOK(ledger.AccountInput{Code: "STOCK2", Name: "STOCK2", Currency: "USD",
		Kind: ledger.KindAssets}).ID)
	j = env.postJ(env.newJ(env.tr(env.main, wh2, env.ln(1, 5))).ID)
	if got, want := env.batchSets(j.BatchID), []ledger.AnalyticSetID{prjRoot, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("transfer sets = %v, want %v", got, want)
	}
}

// Миграция 37 на БД версии 36 с данными: столбцы analytic_set_id строк закупки и журнала добавляются пустыми (с
// внешними ключами на analytic_set), строки сохраняются; откат удаляет столбцы.
func TestMigrationLineAnalyticSet(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	path := env.createPlain("m37.ledgerit", p, Options{})
	purchLines, inventLines := env.queryInt(`SELECT count(*) FROM purch_line`), env.queryInt(`SELECT count(*) FROM invent_trans`)
	if purchLines == 0 || inventLines == 0 {
		t.Fatalf("test data has %d purchase lines and %d journal lines", purchLines, inventLines)
	}
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	prov, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prov.DownTo(env.ctx, initialSchemaVersion); err != nil {
		t.Fatal(err)
	}
	const cols = `SELECT count(*) FROM pragma_table_info(?) WHERE name = 'analytic_set_id'`
	if queryInt(t, db, cols, "purch_line") != 0 || queryInt(t, db, cols, "invent_trans") != 0 {
		t.Fatal("the columns are left after Down")
	}
	mustExecDB(t, env, db, "PRAGMA user_version = "+itoa(initialSchemaVersion))
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	for _, table := range []string{"purch_line", "invent_trans"} {
		if env.queryInt(`SELECT count(*) FROM pragma_foreign_key_list(?) WHERE "from" = 'analytic_set_id' AND "table" = 'analytic_set'
		  AND on_update = 'RESTRICT' AND on_delete = 'RESTRICT'`, table) != 1 {
			t.Errorf("%s: no foreign key to analytic_set", table)
		}
		if env.queryInt(`SELECT count(*) FROM `+table+` WHERE analytic_set_id IS NOT NULL`) != 0 {
			t.Errorf("%s: line sets are filled", table)
		}
	}
	if env.queryInt(`SELECT count(*) FROM purch_line`) != purchLines || env.queryInt(`SELECT count(*) FROM invent_trans`) != inventLines {
		t.Error("lines were lost")
	}
}

// Аналитика счетов при разноске закупки: проводка получает набор по умолчанию своего счета ниже по приоритету, чем
// значения документа (строка, затем шапка); у аналитики с флагом «проверять иерархию» значение документа вне поддерева
// значения счета - нарушение на поле набора, где оно задано, и ничего не создается; без флага - не проверяется.
func TestPurchAccountAnalyticSets(t *testing.T) {
	env := newDocEnv(t)
	prj := env.createAnalytic("ACCPRJ", "Project")
	root := env.createValue(prj.ID, 0, "ROOT").ID
	child := env.createValue(prj.ID, root, "CHILD").ID
	other := env.createValue(prj.ID, 0, "OTHER").ID
	if err := env.exec(`UPDATE analytic_table SET check_hierarchy = 1 WHERE id = ?`, int64(prj.ID)); err != nil {
		t.Fatal(err)
	}
	dep := env.createAnalytic("ACCDEP", "Department")
	d1 := env.createValue(dep.ID, 0, "D1").ID
	set := func(pairs ...ledger.AnalyticPair) ledger.AnalyticSetID {
		s, _ := env.addSet(pairs...)
		return s.ID
	}
	pair := func(a ledger.AnalyticID, v ledger.AnalyticValueID) ledger.AnalyticPair {
		return ledger.AnalyticPair{Analytic: a, Value: v}
	}
	if err := env.exec(`UPDATE ledger_accounts SET default_analytic_set_id = ? WHERE id = ?`,
		int64(set(pair(prj.ID, root))), int64(env.stock)); err != nil {
		t.Fatal(err)
	}
	if err := env.exec(`UPDATE ledger_accounts SET default_analytic_set_id = ? WHERE id = ?`,
		int64(set(pair(dep.ID, d1))), int64(env.exp)); err != nil {
		t.Fatal(err)
	}
	sup := pair(env.counterpartyAnalytic(),
		ledger.AnalyticValueID(env.queryInt(`SELECT value_id FROM analytic_set_item WHERE set_id = ?`, int64(env.cp))))

	// Значение строки вне области счета склада - нарушение на поле набора строки.
	bad := env.goodsLine(1, 10)
	bad.AnalyticSetID = set(pair(prj.ID, other))
	p := env.newP(env.in(env.goodsLine(1, 5), bad))
	if vs := env.postPViolations(p.ID); !reflect.DeepEqual(violationPairs(vs),
		[][2]string{{"lines[1].analytic_set_id", ledger.KeyAccountAnalyticConflict}}) {
		t.Errorf("conflict: %+v", vs)
	}
	// Без флага «проверять иерархию» то же значение проходит.
	if err := env.exec(`UPDATE analytic_table SET check_hierarchy = 0 WHERE id = ?`, int64(prj.ID)); err != nil {
		t.Fatal(err)
	}
	env.postP(env.newP(env.in(bad)).ID)
	if err := env.exec(`UPDATE analytic_table SET check_hierarchy = 1 WHERE id = ?`, int64(prj.ID)); err != nil {
		t.Fatal(err)
	}

	// Значение ниже значения счета подходит; без значения в документе берется значение счета.
	inside, expensed := env.goodsLine(1, 10), env.goodsLine(1, 20)
	inside.AnalyticSetID, expensed.Expensed = set(pair(prj.ID, child)), true
	p = env.postP(env.newP(env.in(inside, expensed)).ID)
	withChild := env.mergedSet([]ledger.AnalyticPair{sup, pair(prj.ID, child)})
	withRoot := env.mergedSet([]ledger.AnalyticPair{sup, pair(prj.ID, root)})
	withDep := env.mergedSet([]ledger.AnalyticPair{sup, pair(dep.ID, d1)})
	if withChild == 0 || withRoot == 0 || withDep == 0 {
		t.Fatalf("merged sets were not created: %d %d %d", withChild, withRoot, withDep)
	}
	// Шапка (у счета оплаты набора нет); строки; расходы и списание строки «сразу в расход».
	want := []ledger.AnalyticSetID{env.cp, withChild, withRoot, withDep, withRoot}
	if got := env.batchSets(p.BatchID); !reflect.DeepEqual(got, want) {
		t.Errorf("posted sets = %v, want %v", got, want)
	}
}

// Аналитика счетов при разноске продажи: каждая неторговая проводка получает набор по умолчанию своего счета ниже по
// приоритету, чем набор шапки; у аналитики с флагом «проверять иерархию» значение шапки вне области счета оплаты или
// счета склада - нарушение на поле набора шапки (по одному на счет), и ничего не создается.
func TestSalesAccountAnalyticSets(t *testing.T) {
	env := newDocEnv(t)
	env.receive(4, 40)
	prj := env.createAnalytic("SALEPRJ", "Project")
	retail := env.createValue(prj.ID, 0, "RETAIL").ID
	stockPrj := env.createValue(prj.ID, 0, "STOCK").ID
	other := env.createValue(prj.ID, 0, "OTHER").ID
	if err := env.exec(`UPDATE analytic_table SET check_hierarchy = 1 WHERE id = ?`, int64(prj.ID)); err != nil {
		t.Fatal(err)
	}
	pair := func(a ledger.AnalyticID, v ledger.AnalyticValueID) ledger.AnalyticPair {
		return ledger.AnalyticPair{Analytic: a, Value: v}
	}
	set := func(pairs ...ledger.AnalyticPair) ledger.AnalyticSetID {
		s, _ := env.addSet(pairs...)
		return s.ID
	}
	for acc, v := range map[ledger.AccountID]ledger.AnalyticValueID{env.bank: retail, env.stock: stockPrj} {
		if err := env.exec(`UPDATE ledger_accounts SET default_analytic_set_id = ? WHERE id = ?`,
			int64(set(pair(prj.ID, v))), int64(acc)); err != nil {
			t.Fatal(err)
		}
	}
	sup := pair(env.counterpartyAnalytic(),
		ledger.AnalyticValueID(env.queryInt(`SELECT value_id FROM analytic_set_item WHERE set_id = ?`, int64(env.cp))))

	bad := env.sin(env.goodsSale(1, 15))
	bad.AnalyticSetID = set(sup, pair(prj.ID, other))
	s := env.newS(bad)
	conflict := [2]string{ledger.FieldSalesAnalyticSet, ledger.KeyAccountAnalyticConflict}
	if vs := env.postSViolations(s.ID); !reflect.DeepEqual(violationPairs(vs), [][2]string{conflict, conflict}) {
		t.Errorf("conflict: %+v", vs)
	}

	s = env.postS(env.newS(env.sin(env.goodsSale(2, 30))).ID)
	withRetail := env.mergedSet([]ledger.AnalyticPair{sup, pair(prj.ID, retail)})
	withStock := env.mergedSet([]ledger.AnalyticPair{sup, pair(prj.ID, stockPrj)})
	if withRetail == 0 || withStock == 0 {
		t.Fatalf("merged sets were not created: %d %d", withRetail, withStock)
	}
	// Оплата; доход (у счета набора нет); себестоимость; списание со склада.
	want := []ledger.AnalyticSetID{withRetail, env.cp, env.cp, withStock}
	if got := env.batchSets(s.BatchID); !reflect.DeepEqual(got, want) {
		t.Errorf("posted sets = %v, want %v", got, want)
	}
}
