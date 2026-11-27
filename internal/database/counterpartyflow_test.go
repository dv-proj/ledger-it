package database

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Полные коды счетов тестового плана с признаком "вести по контрагентам": группа housing - "да"
// (rent наследует, utilities - "нет"), loans - "да".
var (
	cHousing   = tc("expenses", "housing")
	cUtilities = tc("expenses", "housing", "utilities")
	cLoans     = tc("liabilities", "loans")
)

// lineWith создает проводку по счету fullCode с контрагентом cp (0 - без контрагента).
func (e *testEnv) lineWith(fullCode string, amount ledger.Amount, cp ledger.CounterpartyID) ledger.BatchLineInput {
	e.t.Helper()
	l := e.line(fullCode, amount)
	l.CounterpartyID = cp
	return l
}

// effective возвращает собственное и действующее значения признака счета с полным кодом fullCode.
func (e *testEnv) effective(fullCode string) (own ledger.CounterpartyRequirement, eff bool) {
	e.t.Helper()
	a, ok := e.accounts()[fullCode]
	if !ok {
		e.t.Fatalf("account %q not found", fullCode)
	}
	return a.CounterpartyRequired, a.CounterpartyRequiredEffective
}

func TestTestDataCounterpartyFlags(t *testing.T) {
	env := accountEnv(t)
	for _, tt := range []struct {
		code string
		own  ledger.CounterpartyRequirement
		eff  bool
	}{
		{cAssets, ledger.RequirementInherit, false},
		{cChecking, ledger.RequirementInherit, false},
		{cHousing, ledger.RequirementYes, true},
		{cRent, ledger.RequirementInherit, true},
		{cUtilities, ledger.RequirementNo, false},
		{cLoans, ledger.RequirementYes, true},
		{cCreditCard, ledger.RequirementInherit, false},
	} {
		if own, eff := env.effective(tt.code); own != tt.own || eff != tt.eff {
			t.Errorf("%s: own = %v, effective = %v, want %v, %v", tt.code, own, eff, tt.own, tt.eff)
		}
	}
}

// Действующее значение: корень NULL, группа "да", субсчета "нет"/наследовать на нескольких уровнях.
func TestEffectiveCounterpartyRequirement(t *testing.T) {
	env := accountEnv(t)
	mk := func(parent ledger.AccountID, code string, r ledger.CounterpartyRequirement) ledger.Account {
		in := ledger.AccountInput{Parent: parent, Code: ledger.AccountCode(code), Name: code, Currency: "USD",
			Kind: ledger.KindAssets, CounterpartyRequired: r}
		return env.createOK(in)
	}
	root := mk(0, "R", ledger.RequirementInherit)
	group := mk(root.ID, "G", ledger.RequirementYes)
	no := mk(group.ID, "N", ledger.RequirementNo)
	inherit := mk(group.ID, "I", ledger.RequirementInherit)
	underNo := mk(no.ID, "NI", ledger.RequirementInherit)
	mk(inherit.ID, "II", ledger.RequirementInherit)
	mk(underNo.ID, "NIY", ledger.RequirementYes)
	for _, tt := range []struct {
		code string
		own  ledger.CounterpartyRequirement
		eff  bool
	}{
		{"R", ledger.RequirementInherit, false}, {"R~G", ledger.RequirementYes, true},
		{"R~G~N", ledger.RequirementNo, false}, {"R~G~I", ledger.RequirementInherit, true},
		{"R~G~N~NI", ledger.RequirementInherit, false}, {"R~G~I~II", ledger.RequirementInherit, true},
		{"R~G~N~NI~NIY", ledger.RequirementYes, true},
	} {
		if own, eff := env.effective(tt.code); own != tt.own || eff != tt.eff {
			t.Errorf("%s: own = %v, effective = %v, want %v, %v", tt.code, own, eff, tt.own, tt.eff)
		}
	}
	// Изменение признака группы пересчитывает действующее значение потомков, которые наследуют.
	in := env.input("R~G")
	in.CounterpartyRequired = ledger.RequirementNo
	got := env.updateOK(group.ID, in)
	if got.CounterpartyRequired != ledger.RequirementNo || got.CounterpartyRequiredEffective {
		t.Errorf("updated group = %+v", got)
	}
	if _, eff := env.effective("R~G~I~II"); eff {
		t.Error("descendant must follow the group")
	}
	if _, eff := env.effective("R~G~N~NI~NIY"); !eff {
		t.Error("explicit value must not follow the group")
	}
	// Сброс в "наследовать" - снова "нет" по умолчанию.
	in.CounterpartyRequired = ledger.RequirementInherit
	if got = env.updateOK(group.ID, in); got.CounterpartyRequired != ledger.RequirementInherit || got.CounterpartyRequiredEffective {
		t.Errorf("reset group = %+v", got)
	}
	if v := env.queryStr(`SELECT ifnull(counterparty_required, 'NULL') FROM ledger_accounts WHERE full_code = 'R~G'`); v != "NULL" {
		t.Errorf("stored value = %q, want NULL", v)
	}
	// Перенос поддерева меняет предка, у которого наследуется значение.
	in2 := env.input("R~G~I")
	in2.Parent = 0
	env.updateOK(inherit.ID, in2)
	if _, eff := env.effective("I~II"); eff {
		t.Error("moved subtree must not inherit from the old group")
	}
}

func TestAccountCounterpartyStoredValues(t *testing.T) {
	env := accountEnv(t)
	for r, want := range map[ledger.CounterpartyRequirement]string{ledger.RequirementYes: "1", ledger.RequirementNo: "0",
		ledger.RequirementInherit: "NULL"} {
		a := env.createOK(ledger.AccountInput{Code: ledger.AccountCode("S" + want), Name: "n", Currency: "USD",
			Kind: ledger.KindAssets, CounterpartyRequired: r})
		got := env.queryStr(`SELECT ifnull(counterparty_required, 'NULL') FROM ledger_accounts WHERE id = ?`, int64(a.ID))
		if got != want {
			t.Errorf("requirement %v stored as %q, want %q", r, got, want)
		}
	}
}

func TestTradingAccountCounterpartyRequired(t *testing.T) {
	env := postEnv(t)
	env.post(env.newBatch(env.line(cChecking, 700), env.line(cTradingOf("USD"), -700),
		env.line(cReceivables, -1000), env.line(cTradingOf("JPY"), 1000)))
	trading := cTradingOf("JPY")
	acc := env.accounts()[trading]
	if !acc.IsTrading {
		t.Fatalf("%s is not trading", trading)
	}
	before := env.accountDump()
	in := env.input(trading)
	in.CounterpartyRequired = ledger.RequirementYes
	vs := env.updateRejected(acc.ID, in)
	if got, want := violationPairs(vs), [][2]string{{"counterparty_required", "error.account_counterparty_trading"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if env.accountDump() != before {
		t.Error("accounts changed")
	}
	// Все нарушения вместе: смена кода торгового счета и значение "да".
	in.Code = "OTHER"
	vs = env.updateRejected(acc.ID, in)
	if got := violationPairs(vs); len(got) != 2 {
		t.Errorf("violations = %v, want 2", got)
	}
	// "Нет" и "наследовать" допустимы; группа торговых счетов (не торговый счет) может быть "да".
	for _, r := range []ledger.CounterpartyRequirement{ledger.RequirementNo, ledger.RequirementInherit} {
		in = env.input(trading)
		in.CounterpartyRequired = r
		env.updateOK(acc.ID, in)
	}
	group := env.accounts()[cTrading]
	gin := env.input(cTrading)
	gin.CounterpartyRequired = ledger.RequirementYes
	if got := env.updateOK(group.ID, gin); !got.CounterpartyRequiredEffective {
		t.Errorf("trading group = %+v", got)
	}
}

func TestSaveBatchCounterparty(t *testing.T) {
	env := batchEnv(t)
	landlord, partners := env.counterpartyID(cpLandlord), env.counterpartyID(cpPartners)
	b := env.saveBatch(ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		env.lineWith(cRent, 100, landlord), env.lineWith(cChecking, -100, 0), env.lineWith(cCash, 5, partners)}})
	if len(b.Lines) != 3 {
		t.Fatalf("lines = %+v", b.Lines)
	}
	if got := b.Lines[0].Counterparty; got.ID != landlord || got.FullCode != cpLandlord || got.Name == "" {
		t.Errorf("line 0 counterparty = %+v", got)
	}
	if got := b.Lines[1].Counterparty; got != (ledger.CounterpartyRef{}) {
		t.Errorf("line 1 counterparty = %+v, want empty", got)
	}
	if got := b.Lines[2].Counterparty; got.ID != partners || got.FullCode != cpPartners {
		t.Errorf("line 2 (a group) counterparty = %+v", got)
	}
	// Повторное сохранение заменяет строки целиком; контрагент без счета сохраняется в черновой строке.
	b = env.saveBatch(ledger.BatchInput{ID: b.ID, DateTime: postDT, Lines: []ledger.BatchLineInput{
		{Amount: 7, CounterpartyID: landlord}}})
	if len(b.Lines) != 1 || b.Lines[0].AccountID != 0 || b.Lines[0].Counterparty.ID != landlord {
		t.Errorf("draft line = %+v", b.Lines)
	}
	// Список операций возвращает контрагента проводок.
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if got := findBatch(t, list, b.ID).Lines[0].Counterparty.FullCode; got != cpLandlord {
		t.Errorf("listed counterparty = %q", got)
	}
}

func TestSaveBatchUnknownCounterparty(t *testing.T) {
	env := batchEnv(t)
	before := env.dump()
	// Строка 0 без счета и суммы не сохраняется, но номера в путях остаются как во входном списке.
	_, vs, err := env.svc.SaveBatch(env.ctx, ledger.BatchInput{DateTime: postDT, Lines: []ledger.BatchLineInput{
		{}, env.lineWith(cCash, 5, 9999), env.lineWith(cChecking, -5, 8888)}})
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"lines[1].counterparty_id", "error.batch_counterparty_unknown"},
		{"lines[2].counterparty_id", "error.batch_counterparty_unknown"}}
	if got := violationPairs(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if vs[0].Params["id"] != "9999" {
		t.Errorf("params = %v", vs[0].Params)
	}
	if env.dump() != before {
		t.Error("database changed after a rejected save")
	}
}

func TestListBatchesCounterpartyFilter(t *testing.T) {
	env := batchEnv(t)
	ids := func(f ledger.BatchFilter) map[ledger.BatchID]bool {
		list, err := env.svc.ListBatches(env.ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		res := map[ledger.BatchID]bool{}
		for _, b := range list {
			res[b.ID] = true
			if f.Counterparty != 0 && len(b.Lines) < 2 {
				t.Errorf("batch %d returned with %d lines, want it whole", b.ID, len(b.Lines))
			}
		}
		return res
	}
	landlord, friend, partners := env.counterpartyID(cpLandlord), env.counterpartyID(cpFriend), env.counterpartyID(cpPartners)
	rent := ids(ledger.BatchFilter{Counterparty: landlord})
	loans := ids(ledger.BatchFilter{Counterparty: friend})
	// Арендодатель: 3 платежа аренды и аренда в движении по карте; друг: 3 по займам, обмен валюты с другом, поступление и
	// списание (черновик) склада, 3 закупки и 2 продажи.
	if len(rent) != 4 || len(loans) != 11 {
		t.Fatalf("landlord batches = %d, friend batches = %d, want 4 and 11", len(rent), len(loans))
	}
	// Группа включает потомков; операция не дублируется.
	group := ids(ledger.BatchFilter{Counterparty: partners})
	if len(group) != 15 {
		t.Errorf("partners batches = %d, want 15", len(group))
	}
	for id := range rent {
		if !group[id] {
			t.Errorf("batch %d of a child is missing in the group", id)
		}
	}
	// Работодатель используется в проводках зарплаты (3 операции) и выплат по договору (2 операции); неизвестный
	// контрагент дает пустое множество.
	if got := ids(ledger.BatchFilter{Counterparty: env.counterpartyID(cpEmployer)}); len(got) != 5 {
		t.Errorf("employer batches = %d, want 5", len(got))
	}
	if got := ids(ledger.BatchFilter{Counterparty: 9999}); len(got) != 0 {
		t.Errorf("unknown counterparty batches = %d, want 0", len(got))
	}
	// Фильтры складываются, как и фильтр по счету: контрагент и счет операции; контрагент и чужой счет.
	if got := ids(ledger.BatchFilter{Counterparty: landlord, Account: env.accountID(cRent)}); !reflect.DeepEqual(got, rent) {
		t.Errorf("landlord + rent = %v, want %v", got, rent)
	}
	if got := ids(ledger.BatchFilter{Counterparty: landlord, Account: env.accountID(cLoans)}); len(got) != 0 {
		t.Errorf("landlord + loans = %v, want none", got)
	}
	// Без фильтра по контрагенту - все операции; операции без контрагента попадают только туда.
	if all := ids(ledger.BatchFilter{}); int64(len(all)) != env.batchCount() {
		t.Errorf("all batches = %d, want %d", len(all), env.batchCount())
	}
	// Поведение совпадает с фильтром по счету-группе: операция показывается целиком, потомки учитываются.
	if got := ids(ledger.BatchFilter{Account: env.accountID(cHousing)}); len(got) < 3 {
		t.Errorf("housing group batches = %d, want at least 3", len(got))
	}
}

func TestPostCounterpartyRules(t *testing.T) {
	env := postEnv(t)
	landlord, partners := env.counterpartyID(cpLandlord), env.counterpartyID(cpPartners)
	// Счет с унаследованным "да": без контрагента нельзя; с контрагентом и с группой контрагентов можно.
	vs := env.postViolations(env.newBatch(env.line(cRent, 100), env.line(cChecking, -100)))
	if got, want := violationPairs(vs), [][2]string{{"lines[0].counterparty_id", "error.batch_counterparty_required"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("required: violations = %v, want %v", got, want)
	}
	b0 := env.snapshot()
	env.post(env.newBatch(env.lineWith(cRent, 100, landlord), env.line(cChecking, -100)))
	env.post(env.newBatch(env.lineWith(cRent, 10, partners), env.line(cChecking, -10)))
	if env.moved(b0, cRent) != 110 {
		t.Errorf("rent moved by %d", env.moved(b0, cRent))
	}
	// Счет с "нет" (явным и по умолчанию): контрагента указывать можно (запрет только у торговых счетов).
	env.post(env.newBatch(env.lineWith(cUtilities, 5, landlord), env.lineWith(cChecking, -5, landlord)))
	// Нарушения контрагента возвращаются вместе с остальными структурными: нулевая сумма и строка без счета.
	vs = env.postViolations(env.newBatch(env.line(cRent, 5), env.line(cChecking, -5),
		ledger.BatchLineInput{Amount: 1, CounterpartyID: landlord}, env.lineWith(cCash, 0, 0)))
	got := violationPairs(vs)
	for _, w := range [][2]string{{"lines[0].counterparty_id", "error.batch_counterparty_required"},
		{"lines[2].account_id", "error.batch_account_required"}} {
		if !containsPair(got, w) {
			t.Errorf("violations = %v, missing %v", got, w)
		}
	}
	// Строка без счета проверке контрагента не подлежит.
	if containsPair(got, [2]string{"lines[2].counterparty_id", "error.batch_counterparty_forbidden"}) {
		t.Errorf("a line without an account must not be checked: %v", got)
	}
}

// Признак изменили после сохранения: правила применяются только при проведении, проведенное не пересматривается.
func TestPostCounterpartyRulesAtPostingOnly(t *testing.T) {
	env := postEnv(t)
	landlord := env.counterpartyID(cpLandlord)
	id := env.newBatch(env.lineWith(cRent, 100, landlord), env.line(cChecking, -100))
	posted := env.post(id)
	// Признак "нет" на группе после проведения: операция остается проведенной с контрагентом.
	rentAcc := env.accounts()[cRent]
	in := env.input(cRent)
	in.CounterpartyRequired = ledger.RequirementNo
	env.updateOK(rentAcc.ID, in)
	list, err := env.svc.ListBatches(env.ctx, ledger.BatchFilter{Counterparty: landlord})
	if err != nil {
		t.Fatal(err)
	}
	if b := findBatch(t, list, id); !b.Posted || b.Lines[0].Counterparty.ID != landlord || len(b.Lines) != len(posted.Lines) {
		t.Errorf("posted batch = %+v", b)
	}
	// Признак "нет" контрагента не запрещает: повторное проведение проходит.
	env.unpost(id)
	env.post(id)
}

// Строки торговых счетов подчиняются тому же правилу контрагента, что и остальные: признак "да" на группе
// торговых счетов наследуется счетами валют, и тогда контрагент у их строк обязателен.
func TestPostTradingLinesFollowCounterpartyRule(t *testing.T) {
	env := postEnv(t)
	friend := env.counterpartyID(cpFriend)
	lines := func(cp ledger.CounterpartyID) []ledger.BatchLineInput {
		return []ledger.BatchLineInput{env.line(cChecking, 700), env.lineWith(cTradingOf("USD"), -700, cp),
			env.line(cReceivables, -1000), env.lineWith(cTradingOf("JPY"), 1000, cp)}
	}
	id := env.newBatch(lines(0)...)
	env.post(id)
	group := env.accounts()[cTrading]
	in := env.input(cTrading)
	in.CounterpartyRequired = ledger.RequirementYes // торговые счета валют наследуют "да"
	env.updateOK(group.ID, in)
	if !env.accounts()[cTradingOf("JPY")].CounterpartyRequiredEffective {
		t.Fatal("trading account must inherit the group value")
	}
	env.unpost(id)
	vs := env.postViolations(id)
	want := [][2]string{{"lines[1].counterparty_id", "error.batch_counterparty_required"},
		{"lines[3].counterparty_id", "error.batch_counterparty_required"}}
	if got := violationPairs(vs); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	env.saveBatch(ledger.BatchInput{ID: id, DateTime: postDT, Lines: lines(friend)})
	env.post(id)
	// Обычная строка по-прежнему проверяется: счет с "да" и без контрагента.
	vs = env.postViolations(env.newBatch(env.line(cChecking, 700), env.line(cLoans, -700)))
	if got := violationPairs(vs); len(got) == 0 || got[0][1] != "error.batch_counterparty_required" {
		t.Errorf("violations = %v", got)
	}
}

func TestPostedLinesImmutableCounterparty(t *testing.T) {
	env := postEnv(t)
	landlord, friend := env.counterpartyID(cpLandlord), env.counterpartyID(cpFriend)
	id := env.post(env.newBatch(env.lineWith(cRent, 100, landlord), env.line(cChecking, -100))).ID
	for _, q := range []string{
		`UPDATE ledger_trans SET counterparty_id = ` + itoa(int64(friend)) + ` WHERE ledger_batch_id = ?`,
		`UPDATE ledger_trans SET counterparty_id = NULL WHERE ledger_batch_id = ?`,
		`DELETE FROM ledger_trans WHERE ledger_batch_id = ?`,
	} {
		if err := env.exec(q, int64(id)); err == nil || !strings.Contains(err.Error(), "posted batch") {
			t.Errorf("%s: err = %v, want a posted batch error", q, err)
		}
	}
	if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id, amount, counterparty_id) VALUES (?, 1, ?)`,
		int64(id), int64(friend)); err == nil || !strings.Contains(err.Error(), "posted batch") {
		t.Errorf("insert: err = %v", err)
	}
	if got := env.queryInt(`SELECT counterparty_id FROM ledger_trans WHERE ledger_batch_id = ? AND amount = 100`, int64(id)); got != int64(landlord) {
		t.Errorf("counterparty_id = %d, want %d", got, landlord)
	}
	// Снятие проведения возвращает возможность править черновик.
	env.unpost(id)
	if err := env.exec(`UPDATE ledger_trans SET counterparty_id = ? WHERE ledger_batch_id = ? AND amount = 100`, int64(friend), int64(id)); err != nil {
		t.Errorf("update of an unposted line: %v", err)
	}
}

func TestCounterpartyForeignKeyRestrict(t *testing.T) {
	env := batchEnv(t)
	// Прямое удаление использованного контрагента запрещено внешним ключом (кроме проверки приложения).
	if err := env.exec(`DELETE FROM counterparty WHERE full_code = ?`, cpLandlord); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("delete of a used counterparty: err = %v", err)
	}
	if err := env.exec(`INSERT INTO ledger_trans (ledger_batch_id, amount, counterparty_id)
	  SELECT id, 1, 9999 FROM ledger_batch WHERE posted = 0 LIMIT 1`); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("unknown counterparty_id: err = %v", err)
	}
}

// containsPair сообщает, есть ли пара в списке пар "поле, ключ".
func containsPair(pairs [][2]string, want [2]string) bool {
	for _, p := range pairs {
		if p == want {
			return true
		}
	}
	return false
}

// Справочник тестовых данных не зависит от языка БД по кодам, названия берутся из переводов; проведенные
// тестовые операции используют контрагентов по правилам признака счета.
func TestTestDataCounterparties(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, lang := range []i18n.Lang{"en_US", "ru_RU"} {
		t.Run(string(lang), func(t *testing.T) {
			env := testDataEnv(t, at, lang, 100)
			want := []string{cpPartners, ind(1, cpLandlord), ind(1, cpFriend), cpEmployer, cpTax, cpUnion, cpBank}
			if got := env.counterpartyTree(); !reflect.DeepEqual(got, want) {
				t.Fatalf("tree = %v, want %v", got, want)
			}
			assertNestedSetOf(t, env, tableCounterparties)
			for code, c := range env.counterparties() {
				if c.Name == "" {
					t.Errorf("%s: empty name", code)
				}
			}
			// 3 платежа аренды, 3 операции по займам, обмен валюты, поступление и списание склада с другом (проведены), а также
			// по одной строке шапки у 3 закупок и 2 продаж, 3 строки доходов продаж на счете зарплаты (он ведется по контрагентам),
			// 3 зарплаты с работодателем и 2 выплаты по договору (по 4 строки: 2 начисления с работодателем, налог с налоговой
			// службой и взнос с профсоюзом; строка банковского счета без контрагента), 2 начисления процентов по вкладу
			// (строка счета дохода по процентам вкладов с банком), прочий платеж по вкладу (строка счета налогов с банком), 2
			// платежа по кредиту (строка процентов с банком), пени по кредиту (строка счета процентов с банком) и платеж по
			// кредитной карте (строка процентов с банком), оплата аренды движением по карте (строка счета аренды с
			// контрагентом по умолчанию счета).
			if got := env.queryInt(`SELECT count(*) FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
			  WHERE t.counterparty_id IS NOT NULL AND b.posted = 1`); got != 36 {
				t.Errorf("posted lines with a counterparty = %d, want 36", got)
			}
		})
	}
}
