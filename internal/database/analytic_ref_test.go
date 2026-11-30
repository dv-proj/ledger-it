package database

import (
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Полные коды значений аналитики COUNTERPARTY тестовых данных (ledger.TestCounterpartyValues).
var (
	cpPartners = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyPartners)
	cpLandlord = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyPartners, ledger.TestCounterpartyLandlord)
	cpFriend   = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyPartners, ledger.TestCounterpartyFriend)
	cpEmployer = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyEmployer)
	cpTax      = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyTax)
	cpUnion    = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyUnion)
	cpBank     = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyBank)
)

// violationPairs возвращает нарушения как пары "поле, ключ".
func violationPairs(vs []ledger.Violation) [][2]string {
	res := make([][2]string, len(vs))
	for i, v := range vs {
		res[i] = [2]string{v.Field, v.Key}
	}
	return res
}

// analyticSetID возвращает id набора аналитик из одного значения с полным кодом fullCode; код без префикса аналитики -
// значение аналитики COUNTERPARTY (как у newAnalyticSet).
func (e *testEnv) analyticSetID(fullCode string) ledger.AnalyticSetID {
	e.t.Helper()
	if prefix := string(ledger.CounterpartyAnalyticCode) + ledger.FullCodeSeparator; !strings.HasPrefix(fullCode, prefix) {
		fullCode = prefix + fullCode
	}
	id := e.queryInt(`SELECT i.set_id FROM analytic_set_item i JOIN analytic_value v ON v.id = i.value_id
	  WHERE v.full_code = ? AND (SELECT count(*) FROM analytic_set_item c WHERE c.set_id = i.set_id) = 1`, fullCode)
	return ledger.AnalyticSetID(id)
}

// counterpartyAnalytic возвращает id аналитики COUNTERPARTY.
func (e *testEnv) counterpartyAnalytic() ledger.AnalyticID {
	e.t.Helper()
	return ledger.AnalyticID(e.queryInt(`SELECT id FROM analytic_table WHERE code = ?`, string(ledger.CounterpartyAnalyticCode)))
}

// newAnalyticSet создает значение аналитики COUNTERPARTY с кодом code (верхнего уровня) и набор из него; возвращает
// id набора.
func (e *testEnv) newAnalyticSet(code string) ledger.AnalyticSetID {
	e.t.Helper()
	analytic := e.counterpartyAnalytic()
	v, vs, err := e.svc.CreateAnalyticValue(e.ctx, ledger.AnalyticValueInput{Analytic: analytic,
		Code: ledger.AnalyticValueCode(code), Name: "Name " + code})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create analytic value %q: violations = %+v, err = %v", code, vs, err)
	}
	set, _, vs, err := e.svc.AddAnalyticSet(e.ctx, []ledger.AnalyticPair{{Analytic: analytic, Value: v.ID}})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("add analytic set of %q: violations = %+v, err = %v", code, vs, err)
	}
	return set.ID
}

// Тестовые данные: значения аналитики COUNTERPARTY с прежней иерархией контрагентов, у каждого - набор из одного
// значения; счета и документы ссылаются на эти наборы.
func TestTestDataCounterpartyValues(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("td.ledgerit", p, Options{})
	tree := env.queryStr(`SELECT group_concat(v.level || ':' || v.full_code || ':' || v.name, ',' ORDER BY v.lft)
	  FROM analytic_value v JOIN analytic_table a ON a.id = v.analytic_id WHERE a.code = ?`,
		string(ledger.CounterpartyAnalyticCode))
	lang := env.params().Language
	// Значения идут по коду у каждого родителя: BANK, EMPLOYER, MAIN (значение по умолчанию), PARTNERS с потомками
	// FRIEND и LANDLORD, TAX, UNION.
	var want []string
	for _, c := range []struct {
		level    int
		fullCode string
		key      string
	}{{0, cpBank, "counterparty.bank"}, {0, cpEmployer, "counterparty.employer"},
		{0, ledger.TestCounterpartyFullCode(ledger.DefaultAnalyticValueCode), ledger.DefaultAnalyticValueNameKey},
		{0, cpPartners, "counterparty.partners"}, {1, cpFriend, "counterparty.friend"}, {1, cpLandlord, "counterparty.landlord"},
		{0, cpTax, "counterparty.tax"}, {0, cpUnion, "counterparty.union"}} {
		want = append(want, strings.Join([]string{string(rune('0' + c.level)), c.fullCode, i18n.T(lang, c.key)}, ":"))
	}
	if got := strings.Join(want, ","); tree != got {
		t.Errorf("values = %s, want %s", tree, got)
	}
	for _, code := range []string{cpPartners, cpLandlord, cpFriend, cpEmployer, cpTax, cpUnion, cpBank} {
		if env.analyticSetID(code) == 0 {
			t.Errorf("no single-value set for %s", code)
		}
	}
	// Набор по умолчанию задан группе housing (арендодатель); документы и проводки ссылаются на наборы.
	landlord := int64(env.analyticSetID(cpLandlord))
	if n := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE default_analytic_set_id = ?`, landlord); n != 1 {
		t.Errorf("accounts with the landlord default set = %d, want 1", n)
	}
	for _, q := range []string{`SELECT count(*) FROM ledger_trans WHERE analytic_set_id IS NOT NULL`,
		`SELECT count(*) FROM contract_table WHERE analytic_set_id = ` + itoa(int64(env.analyticSetID(cpEmployer))),
		`SELECT count(*) FROM contract_table WHERE analytic_set_id = ` + itoa(int64(env.analyticSetID(cpBank))),
		`SELECT count(*) FROM purch_table WHERE analytic_set_id = ` + itoa(int64(env.analyticSetID(cpFriend))),
		`SELECT count(*) FROM sales_table WHERE analytic_set_id = ` + itoa(int64(env.analyticSetID(cpFriend))),
		`SELECT count(*) FROM invent_journal WHERE analytic_set_id = ` + itoa(int64(env.analyticSetID(cpFriend))),
		`SELECT count(*) FROM contract_salary_account WHERE analytic_set_id IS NOT NULL`} {
		if env.queryInt(q) == 0 {
			t.Errorf("%s: no rows", q)
		}
	}
}

// Код и название набора - полные коды и названия значений в порядке приоритета аналитик через "; "; у набора без
// значений аналитик и у NULL - пусто.
func TestAnalyticSetRefFormatting(t *testing.T) {
	env := newTestEnv(t)
	env.create("ref.ledgerit", env.params(), Options{})
	db := env.svc.DB()
	analytics, err := env.svc.ListAnalytics(env.ctx)
	if err != nil || len(analytics) < 3 {
		t.Fatalf("analytics = %+v, err = %v", analytics, err)
	}
	// Значения MAIN первой (PROJECT) и последней (COUNTERPARTY) аналитик; порядок пар в запросе не важен.
	values := map[ledger.AnalyticID]ledger.AnalyticValue{}
	for _, a := range []ledger.Analytic{analytics[0], analytics[len(analytics)-1]} {
		list, lerr := env.svc.ListAnalyticValues(env.ctx, a.ID)
		if lerr != nil || len(list) == 0 {
			t.Fatalf("values of %s = %+v, err = %v", a.Code, list, lerr)
		}
		values[a.ID] = list[0]
	}
	last, first := analytics[len(analytics)-1], analytics[0]
	set, _, vs, err := env.svc.AddAnalyticSet(env.ctx, []ledger.AnalyticPair{{Analytic: last.ID, Value: values[last.ID].ID},
		{Analytic: first.ID, Value: values[first.ID].ID}})
	if err != nil || len(vs) > 0 {
		t.Fatalf("add set: violations = %+v, err = %v", vs, err)
	}
	got, err := readAnalyticSetRef(env.ctx, db, set.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := ledger.AnalyticSetRef{ID: set.ID,
		Code: values[first.ID].FullCode + "; " + values[last.ID].FullCode,
		Name: values[first.ID].Name + "; " + values[last.ID].Name}
	if got != want || set.Ref() != want {
		t.Errorf("ref = %+v, domain ref = %+v, want %+v", got, set.Ref(), want)
	}
	// Перестановка аналитик меняет порядок кодов: COUNTERPARTY поднимается на первое место.
	for range len(analytics) - 1 {
		if _, err = env.svc.MoveAnalytic(env.ctx, last.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	if got, err = readAnalyticSetRef(env.ctx, db, set.ID); err != nil {
		t.Fatal(err)
	}
	if want.Code = values[last.ID].FullCode + "; " + values[first.ID].FullCode; got.Code != want.Code {
		t.Errorf("after move: code = %q, want %q", got.Code, want.Code)
	}
	if none, rerr := readAnalyticSetRef(env.ctx, db, 0); rerr != nil || none != (ledger.AnalyticSetRef{}) {
		t.Errorf("unknown set = %+v, err = %v", none, rerr)
	}
}

// analyticSetValue возвращает значение набора аналитик из одного значения.
func (e *testEnv) analyticSetValue(set ledger.AnalyticSetID) ledger.AnalyticValueID {
	e.t.Helper()
	return ledger.AnalyticValueID(e.queryInt(`SELECT value_id FROM analytic_set_item WHERE set_id = ?`, int64(set)))
}

// assertAnalyticSetInUse проверяет, что значение набора set не удаляется (нарушение error.analytic_value_in_use), а
// набор не удаляется в обход кода (внешний ключ).
func (e *testEnv) assertAnalyticSetInUse(set ledger.AnalyticSetID) {
	e.t.Helper()
	vs, err := e.svc.DeleteAnalyticValue(e.ctx, e.analyticSetValue(set))
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyAnalyticValueInUse || vs[0].Field != "id" {
		e.t.Errorf("delete the value of used set %d: violations = %+v, err = %v", set, vs, err)
	}
	if err = e.exec(`DELETE FROM analytic_set WHERE id = ?`, int64(set)); err == nil {
		e.t.Errorf("used analytic set %d deleted directly", set)
	}
}

// coveredSets создает наборы, которые подходят под фильтр по набору base из одного значения (analyticSetCoversCond):
// wider - значение base плюс значение новой аналитики, child - дочернее значение base; code делает коды уникальными.
func (e *testEnv) coveredSets(base ledger.AnalyticSetID, code string) (wider, child ledger.AnalyticSetID) {
	e.t.Helper()
	analytic := ledger.AnalyticID(e.queryInt(`SELECT analytic_id FROM analytic_set_item WHERE set_id = ?`, int64(base)))
	value := ledger.AnalyticValueID(e.queryInt(`SELECT value_id FROM analytic_set_item WHERE set_id = ?`, int64(base)))
	extra := e.createAnalytic("X"+code, "Extra "+code)
	w, _ := e.addSet(ledger.AnalyticPair{Analytic: analytic, Value: value},
		ledger.AnalyticPair{Analytic: extra.ID, Value: e.createValue(extra.ID, 0, "V"+code).ID})
	c, _ := e.addSet(ledger.AnalyticPair{Analytic: analytic, Value: e.createValue(analytic, value, "C"+code).ID})
	return w.ID, c.ID
}
